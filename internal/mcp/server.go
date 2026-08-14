package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/ygmrs/skillwire/internal/buildinfo"
	"github.com/ygmrs/skillwire/internal/capability"
	"github.com/ygmrs/skillwire/internal/discovery"
	"github.com/ygmrs/skillwire/internal/domain"
	"github.com/ygmrs/skillwire/internal/state"
)

const ProtocolVersion = "2026-07-28"

type Server struct{ Root string }

func New(root string) *Server { return &Server{Root: root} }

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
	Meta    map[string]any  `json:"_meta,omitempty"`
}
type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}
type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	Annotations map[string]any `json:"annotations,omitempty"`
}

type callParams struct {
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments"`
}

func (s *Server) Serve(ctx context.Context, in io.Reader, out io.Writer, log io.Writer) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	for scanner.Scan() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		line := scanner.Bytes()
		if len(strings.TrimSpace(string(line))) == 0 {
			continue
		}
		var req request
		if err := json.Unmarshal(line, &req); err != nil {
			_ = enc.Encode(response{JSONRPC: "2.0", Error: &rpcError{Code: -32700, Message: "parse error"}})
			continue
		}
		if len(req.ID) == 0 {
			continue
		}
		resp := s.handle(ctx, req)
		if err := enc.Encode(resp); err != nil {
			return err
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	_ = log
	return nil
}

func (s *Server) handle(ctx context.Context, req request) response {
	base := response{JSONRPC: "2.0", ID: req.ID}
	switch req.Method {
	case "server/discover":
		base.Result = map[string]any{
			"resultType":        "complete",
			"supportedVersions": []string{ProtocolVersion},
			"capabilities":      map[string]any{"tools": map[string]any{}},
			"_meta":             map[string]any{"io.modelcontextprotocol/serverInfo": serverInfo()},
			"instructions":      "SkillWire exposes read-only repository capability discovery, resolution, explanation, and persisted status. It never executes repository commands through MCP.",
			"ttlMs":             300000,
			"cacheScope":        "private",
		}
		return base
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		version := p.ProtocolVersion
		if version == "" {
			version = "2025-11-25"
		}
		base.Result = map[string]any{"protocolVersion": version, "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": serverInfo()}
		return base
	case "tools/list":
		base.Result = map[string]any{
			"resultType": "complete",
			"tools":      tools(),
			"ttlMs":      300000,
			"cacheScope": "private",
			"_meta":      serverMeta(),
		}
		return base
	case "tools/call":
		var p callParams
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return errorResponse(base, -32602, "invalid tools/call params", err.Error())
		}
		result, err := s.call(ctx, p)
		if err != nil {
			base.Result = toolResult(map[string]any{"error": err.Error()}, true)
			return base
		}
		base.Result = toolResult(result, false)
		return base
	default:
		return errorResponse(base, -32601, "method not found", req.Method)
	}
}

func tools() []tool {
	return []tool{
		{Name: "list_components", Description: "List repository components discovered by SkillWire.", InputSchema: objectSchema(nil, nil), Annotations: readOnlyAnnotations()},
		{Name: "list_capabilities", Description: "List resolved, ambiguous, and unsupported capability states.", InputSchema: objectSchema(map[string]any{"component": map[string]any{"type": "string"}, "environment": map[string]any{"type": "string", "enum": []string{"local", "ci"}}}, nil), Annotations: readOnlyAnnotations()},
		{Name: "resolve_capability", Description: "Resolve a repository capability for a component and environment.", InputSchema: capabilityInputSchema(), Annotations: readOnlyAnnotations()},
		{Name: "explain_capability", Description: "Explain capability provenance, authority, and rejected alternatives.", InputSchema: capabilityInputSchema(), Annotations: readOnlyAnnotations()},
		{Name: "get_capability_status", Description: "Get the persisted resolution and verification status for a capability.", InputSchema: capabilityInputSchema(), Annotations: readOnlyAnnotations()},
	}
}
func readOnlyAnnotations() map[string]any {
	return map[string]any{"readOnlyHint": true, "destructiveHint": false, "openWorldHint": false}
}
func capabilityInputSchema() map[string]any {
	return objectSchema(map[string]any{"capability": map[string]any{"type": "string", "enum": []string{"deps.install", "test.all", "test.focused", "lint", "typecheck", "build"}}, "component": map[string]any{"type": "string"}, "environment": map[string]any{"type": "string", "enum": []string{"local", "ci"}}}, []string{"capability", "component"})
}
func objectSchema(props map[string]any, required []string) map[string]any {
	if props == nil {
		props = map[string]any{}
	}
	m := map[string]any{"type": "object", "properties": props, "additionalProperties": false}
	if len(required) > 0 {
		m["required"] = required
	}
	return m
}

func (s *Server) call(ctx context.Context, p callParams) (any, error) {
	store := state.New(s.Root)
	cfg, err := store.LoadConfig()
	if err != nil {
		return nil, err
	}
	analysis, err := discovery.NewAnalyzer().AnalyzeWithRules(s.Root, cfg.Components)
	if err != nil {
		return nil, err
	}
	overrides, err := store.LoadOverrides()
	if err != nil {
		return nil, err
	}
	resolver := capability.NewResolver(overrides)
	switch p.Name {
	case "list_components":
		return analysis.Repository.Components, nil
	case "list_capabilities":
		caps := resolver.ResolveAll(analysis)
		component, _ := p.Arguments["component"].(string)
		env, _ := p.Arguments["environment"].(string)
		var filtered []domain.RepositoryCapability
		for _, c := range caps {
			if component != "" && c.Metadata.Component != component {
				continue
			}
			if env != "" && string(c.Metadata.Environment) != env {
				continue
			}
			filtered = append(filtered, c)
		}
		return filtered, nil
	case "resolve_capability":
		id, component, env, err := parseCapabilityArgs(p.Arguments)
		if err != nil {
			return nil, err
		}
		return resolver.Resolve(analysis, id, component, env), nil
	case "explain_capability":
		id, component, env, err := parseCapabilityArgs(p.Arguments)
		if err != nil {
			return nil, err
		}
		return resolver.ResolveDetailed(analysis, id, component, env), nil
	case "get_capability_status":
		id, component, env, err := parseCapabilityArgs(p.Arguments)
		if err != nil {
			return nil, err
		}
		lock, err := store.LoadLock()
		if err != nil {
			return nil, err
		}
		for _, c := range lock.Capabilities {
			if c.Metadata.ID == id && c.Metadata.Component == component && c.Metadata.Environment == env {
				return map[string]any{"metadata": c.Metadata, "resolutionStatus": c.Resolution.Status, "verification": c.Verification, "authority": c.Resolution.Authority}, nil
			}
		}
		// Compact locks intentionally omit unsupported tuples. Resolve the current
		// state so omission is distinguishable from an actually stale lock.
		current := resolver.Resolve(analysis, id, component, env)
		if current.Resolution.Status == domain.ResolutionUnsupported {
			return map[string]any{"metadata": current.Metadata, "resolutionStatus": current.Resolution.Status, "verification": current.Verification, "authority": current.Resolution.Authority}, nil
		}
		return nil, fmt.Errorf("capability not present in persisted lock; run skillwire refresh")
	default:
		return nil, fmt.Errorf("unknown tool %q", p.Name)
	}
}
func parseCapabilityArgs(args map[string]any) (domain.CapabilityID, string, domain.EnvironmentID, error) {
	id := domain.CapabilityID(stringArg(args, "capability"))
	if err := id.Validate(); err != nil {
		return "", "", "", err
	}
	component := stringArg(args, "component")
	if component == "" {
		return "", "", "", fmt.Errorf("component is required")
	}
	env := domain.EnvironmentLocal
	if v := stringArg(args, "environment"); v != "" {
		env = domain.EnvironmentID(v)
	}
	if err := env.Validate(); err != nil {
		return "", "", "", err
	}
	return id, component, env, nil
}
func stringArg(args map[string]any, key string) string {
	if args == nil {
		return ""
	}
	v, _ := args[key].(string)
	return v
}
func toolResult(payload any, isError bool) map[string]any {
	data, _ := json.MarshalIndent(payload, "", "  ")
	return map[string]any{"resultType": "complete", "content": []map[string]any{{"type": "text", "text": string(data)}}, "structuredContent": payload, "isError": isError, "_meta": serverMeta()}
}
func serverInfo() map[string]any {
	info := buildinfo.Current()
	return map[string]any{"name": "skillwire", "version": info.Version}
}
func serverMeta() map[string]any {
	return map[string]any{"io.modelcontextprotocol/protocolVersion": ProtocolVersion, "io.modelcontextprotocol/serverInfo": serverInfo()}
}
func errorResponse(base response, code int, message string, data any) response {
	base.Error = &rpcError{Code: code, Message: message, Data: data}
	return base
}
