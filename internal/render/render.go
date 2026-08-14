package render

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"

	"github.com/ygmrs/skillwire/internal/domain"
)

type Target string

const (
	TargetClaude   Target = "claude"
	TargetCursor   Target = "cursor"
	TargetAgentsMD Target = "agents-md"

	ManagedStart = "<!-- skillwire:capabilities:start -->"
	ManagedEnd   = "<!-- skillwire:capabilities:end -->"

	// Agent instruction files are intentionally bounded. Large monorepos retain
	// an immediately useful static subset plus exact CLI fallback instructions.
	maxStaticExportBytes = 64 * 1024
)

func (t Target) Validate() error {
	switch t {
	case TargetClaude, TargetCursor, TargetAgentsMD:
		return nil
	default:
		return fmt.Errorf("unsupported export target %q", t)
	}
}

func DefaultInstallPath(target Target) (string, error) {
	if err := target.Validate(); err != nil {
		return "", err
	}
	switch target {
	case TargetClaude:
		return "CLAUDE.md", nil
	case TargetCursor:
		return ".cursor/rules/skillwire.mdc", nil
	case TargetAgentsMD:
		return "AGENTS.md", nil
	default:
		return "", fmt.Errorf("unsupported export target %q", target)
	}
}

func UsesManagedBlock(target Target) bool {
	return target == TargetClaude || target == TargetAgentsMD
}

func ManagedBlock(data []byte) []byte {
	var b strings.Builder
	b.WriteString(ManagedStart)
	b.WriteByte('\n')
	b.Write(data)
	if len(data) == 0 || data[len(data)-1] != '\n' {
		b.WriteByte('\n')
	}
	b.WriteString(ManagedEnd)
	b.WriteByte('\n')
	return []byte(b.String())
}

// UpdateManagedDocument installs or refreshes only SkillWire's marked block,
// preserving user-authored content elsewhere in CLAUDE.md/AGENTS.md.
func UpdateManagedDocument(existing, generated []byte) ([]byte, error) {
	block := ManagedBlock(generated)
	start := strings.Index(string(existing), ManagedStart)
	end := strings.Index(string(existing), ManagedEnd)
	if start >= 0 || end >= 0 {
		if start < 0 || end < 0 || end < start {
			return nil, fmt.Errorf("existing SkillWire managed block is malformed")
		}
		end += len(ManagedEnd)
		if end < len(existing) && existing[end] == '\n' {
			end++
		}
		out := make([]byte, 0, len(existing)-end+start+len(block))
		out = append(out, existing[:start]...)
		out = append(out, block...)
		out = append(out, existing[end:]...)
		return out, nil
	}
	if len(existing) == 0 {
		return block, nil
	}
	out := append([]byte(nil), existing...)
	if out[len(out)-1] != '\n' {
		out = append(out, '\n')
	}
	out = append(out, '\n')
	out = append(out, block...)
	return out, nil
}

func ExtractManagedDocument(existing []byte) ([]byte, bool) {
	text := string(existing)
	start := strings.Index(text, ManagedStart)
	end := strings.Index(text, ManagedEnd)
	if start < 0 || end < 0 || end < start {
		return nil, false
	}
	start += len(ManagedStart)
	if start < len(text) && text[start] == '\n' {
		start++
	}
	payload := text[start:end]
	if strings.HasSuffix(payload, "\n") {
		// Render output itself ends in one newline; keep exactly one.
		return []byte(payload), true
	}
	return []byte(payload), true
}

func Render(target Target, lock domain.CapabilitiesLock) ([]byte, error) {
	if err := target.Validate(); err != nil {
		return nil, err
	}
	caps := append([]domain.RepositoryCapability(nil), lock.Capabilities...)
	sort.Slice(caps, func(i, j int) bool {
		a, b := caps[i].Metadata, caps[j].Metadata
		if a.Component != b.Component {
			return a.Component < b.Component
		}
		if a.Environment != b.Environment {
			return a.Environment < b.Environment
		}
		return a.ID < b.ID
	})

	var b strings.Builder
	if target == TargetCursor {
		b.WriteString("---\ndescription: SkillWire repository capabilities\nalwaysApply: true\n---\n\n")
	}
	b.WriteString("# SkillWire repository capabilities\n\n")
	b.WriteString("Use these repository-native operations instead of guessing commands. If a capability/component is not shown, query the checked-in SkillWire state with `skillwire components`, `skillwire resolve <capability> --component <id>`, or `skillwire explain ...`; do not invent a replacement. Ambiguous capabilities must be reviewed before execution.\n\n")
	b.WriteString("Repository capability fingerprint: `" + lock.RepositoryFingerprint.Value + "`\n\n")

	type group struct {
		component string
		text      string
	}
	var groups []group
	current := ""
	var gb strings.Builder
	flush := func() {
		if current == "" {
			return
		}
		groups = append(groups, group{component: current, text: gb.String()})
		gb.Reset()
	}
	for _, c := range caps {
		if c.Resolution.Status == domain.ResolutionUnsupported {
			continue
		}
		if c.Metadata.Component != current {
			flush()
			current = c.Metadata.Component
			fmt.Fprintf(&gb, "## %s\n\n", current)
		}
		switch c.Resolution.Status {
		case domain.ResolutionResolved:
			if c.Resolution.Selected == nil {
				continue
			}
			fmt.Fprintf(&gb, "- `%s`/%s: cwd `%s`; `%s` (%s)\n", c.Metadata.ID, c.Metadata.Environment, c.Resolution.Selected.WorkingDirectory, markdownCommand(c.Resolution.Selected.Command.Vector()), c.Resolution.Authority)
		case domain.ResolutionAmbiguous:
			fmt.Fprintf(&gb, "- `%s`/%s: **AMBIGUOUS** — %s; inspect with `skillwire explain`.\n", c.Metadata.ID, c.Metadata.Environment, c.Resolution.Reason)
		}
	}
	flush()

	footer := "\nGenerated by SkillWire. Do not edit generated command entries manually; use `skillwire override set` and regenerate instead.\n"
	omitted := 0
	for i, g := range groups {
		reserve := len(footer) + 280
		if b.Len()+len(g.text)+reserve > maxStaticExportBytes && i > 0 {
			omitted = len(groups) - i
			break
		}
		b.WriteString(g.text)
		b.WriteByte('\n')
	}
	if omitted > 0 {
		fmt.Fprintf(&b, "## Scope note\n\n%d additional component(s) are intentionally omitted to keep agent instructions bounded. Their commands remain available from the checked-in lock through `skillwire components` plus `skillwire resolve`/`skillwire explain`.\n\n", omitted)
	}
	b.WriteString(footer)
	return []byte(b.String()), nil
}

func markdownCommand(v []string) string {
	parts := make([]string, len(v))
	for i, p := range v {
		if strings.ContainsAny(p, " \t`\"") {
			parts[i] = fmt.Sprintf("%q", p)
		} else {
			parts[i] = p
		}
	}
	return strings.Join(parts, " ")
}

func Fingerprint(data []byte) domain.Fingerprint {
	h := sha256.Sum256(data)
	return domain.Fingerprint{Algorithm: "sha256", Value: hex.EncodeToString(h[:])}
}
