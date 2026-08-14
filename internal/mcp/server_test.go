package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ygmrs/skillwire/internal/discovery"
	"github.com/ygmrs/skillwire/internal/state"
	"github.com/ygmrs/skillwire/internal/testutil"
)

func TestMCPToolsAreReadOnlyAndContainNoExecutionTool(t *testing.T) {
	root := testutil.CopyTree(t, filepath.Join("..", "..", "testdata", "repositories", "python-uv-basic"))
	analysis, err := discovery.NewAnalyzer().Analyze(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := state.New(root).Initialize(analysis); err != nil {
		t.Fatal(err)
	}

	input := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}` + "\n" +
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"resolve_capability","arguments":{"capability":"test.all","component":"python-uv-basic","environment":"local"}}}` + "\n")
	var out bytes.Buffer
	if err := New(root).Serve(context.Background(), input, &out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("responses=%d: %s", len(lines), out.String())
	}
	var first map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &first); err != nil {
		t.Fatal(err)
	}
	result := first["result"].(map[string]any)
	toolsList := result["tools"].([]any)
	got := map[string]bool{}
	for _, raw := range toolsList {
		tool := raw.(map[string]any)
		name := tool["name"].(string)
		got[name] = true
		if strings.Contains(name, "execute") || strings.Contains(name, "run") || strings.Contains(name, "verify") {
			t.Fatalf("unexpected execution-like MCP tool %q", name)
		}
		annotations := tool["annotations"].(map[string]any)
		if annotations["readOnlyHint"] != true {
			t.Fatalf("tool %q not marked read-only", name)
		}
	}
	for _, name := range []string{"list_components", "list_capabilities", "resolve_capability", "explain_capability", "get_capability_status"} {
		if !got[name] {
			t.Errorf("missing tool %s", name)
		}
	}
	if !strings.Contains(lines[1], `"status":"resolved"`) {
		t.Fatalf("resolve response missing resolved status: %s", lines[1])
	}
}

func TestInitializeSupportsCurrentProtocolMetadata(t *testing.T) {
	var out bytes.Buffer
	input := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"` + ProtocolVersion + `"}}` + "\n")
	if err := New(t.TempDir()).Serve(context.Background(), input, &out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), ProtocolVersion) {
		t.Fatalf("response=%s", out.String())
	}
}

func TestServerDiscoverAdvertisesCurrentProtocolAndReadOnlyToolsCapability(t *testing.T) {
	var out bytes.Buffer
	input := strings.NewReader(`{"jsonrpc":"2.0","id":"discover-1","method":"server/discover","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"` + ProtocolVersion + `"}}}` + "\n")
	if err := New(t.TempDir()).Serve(context.Background(), input, &out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}

	var got struct {
		Result struct {
			ResultType        string         `json:"resultType"`
			SupportedVersions []string       `json:"supportedVersions"`
			Capabilities      map[string]any `json:"capabilities"`
			Meta              map[string]any `json:"_meta"`
			TTL               int            `json:"ttlMs"`
			CacheScope        string         `json:"cacheScope"`
		} `json:"result"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &got); err != nil {
		t.Fatal(err)
	}
	if got.Result.ResultType != "complete" {
		t.Fatalf("resultType=%q", got.Result.ResultType)
	}
	if len(got.Result.SupportedVersions) != 1 || got.Result.SupportedVersions[0] != ProtocolVersion {
		t.Fatalf("supportedVersions=%v", got.Result.SupportedVersions)
	}
	if _, ok := got.Result.Capabilities["tools"]; !ok {
		t.Fatalf("missing tools capability: %#v", got.Result.Capabilities)
	}
	if got.Result.TTL <= 0 || got.Result.CacheScope == "" {
		t.Fatalf("invalid cache metadata ttl=%d scope=%q", got.Result.TTL, got.Result.CacheScope)
	}
	if _, ok := got.Result.Meta["io.modelcontextprotocol/serverInfo"]; !ok {
		t.Fatalf("missing serverInfo metadata: %#v", got.Result.Meta)
	}
}

func TestToolsListUsesCurrentCacheableResultShape(t *testing.T) {
	var out bytes.Buffer
	input := strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}` + "\n")
	if err := New(t.TempDir()).Serve(context.Background(), input, &out, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Result struct {
			ResultType string `json:"resultType"`
			TTL        int    `json:"ttlMs"`
			CacheScope string `json:"cacheScope"`
			Tools      []any  `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &got); err != nil {
		t.Fatal(err)
	}
	if got.Result.ResultType != "complete" || got.Result.TTL <= 0 || got.Result.CacheScope == "" {
		t.Fatalf("unexpected list result: %+v", got.Result)
	}
	if len(got.Result.Tools) != 5 {
		t.Fatalf("tools=%d", len(got.Result.Tools))
	}
}
