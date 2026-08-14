package configio

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/ygmrs/skillwire/internal/domain"
)

func quote(value string) string { return strconv.Quote(value) }

func WriteProjectConfig(path string, cfg domain.ProjectConfig) error {
	var b strings.Builder
	fmt.Fprintf(&b, "apiVersion: %s\n", cfg.APIVersion)
	b.WriteString("project:\n")
	fmt.Fprintf(&b, "  defaultEnvironment: %s\n", cfg.Project.DefaultEnvironment)
	if cfg.Components != nil {
		b.WriteString("components:\n")
		writeList(&b, "  include", cfg.Components.Include, 4)
		writeList(&b, "  exclude", cfg.Components.Exclude, 4)
	}
	if cfg.Check != nil {
		b.WriteString("check:\n")
		writeList(&b, "  failOn", cfg.Check.FailOn, 4)
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

func ReadProjectConfig(path string) (domain.ProjectConfig, error) {
	file, err := os.Open(path)
	if err != nil {
		return domain.ProjectConfig{}, err
	}
	defer file.Close()
	cfg := domain.ProjectConfig{APIVersion: domain.APIVersionV1, Project: domain.ProjectOptions{DefaultEnvironment: domain.EnvironmentLocal}}
	section, list := "", ""
	seen := map[string]bool{}
	s := bufio.NewScanner(file)
	lineNo := 0
	for s.Scan() {
		lineNo++
		raw := strings.TrimRight(s.Text(), " \t\r")
		trim := strings.TrimSpace(raw)
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		indent := len(raw) - len(strings.TrimLeft(raw, " \t"))
		if indent == 0 {
			list = ""
			if strings.HasSuffix(trim, ":") {
				section = strings.TrimSuffix(trim, ":")
				switch section {
				case "project", "components", "check":
					if seen[section] {
						return cfg, fmt.Errorf("config line %d: duplicate field %q", lineNo, section)
					}
					seen[section] = true
					continue
				default:
					return cfg, fmt.Errorf("config line %d: unknown top-level field %q", lineNo, section)
				}
			}
			k, v, ok := splitYAMLKV(trim)
			if !ok {
				return cfg, fmt.Errorf("config line %d: invalid config line %q", lineNo, trim)
			}
			if k != "apiVersion" {
				return cfg, fmt.Errorf("config line %d: unknown top-level field %q", lineNo, k)
			}
			if v == "" {
				return cfg, fmt.Errorf("config line %d: apiVersion requires a value", lineNo)
			}
			if seen[k] {
				return cfg, fmt.Errorf("config line %d: duplicate field %q", lineNo, k)
			}
			seen[k] = true
			cfg.APIVersion = parseScalar(v)
			section = ""
			continue
		}

		if section == "" {
			return cfg, fmt.Errorf("config line %d: nested field appears outside a known section", lineNo)
		}
		if strings.HasPrefix(trim, "-") {
			if list == "" {
				return cfg, fmt.Errorf("config line %d: list item appears outside a declared list", lineNo)
			}
			value := parseScalar(strings.TrimSpace(strings.TrimPrefix(trim, "-")))
			if value == "" {
				return cfg, fmt.Errorf("config line %d: empty list item for %s.%s", lineNo, section, list)
			}
			switch section + "." + list {
			case "components.include":
				ensureComponents(&cfg)
				cfg.Components.Include = append(cfg.Components.Include, value)
			case "components.exclude":
				ensureComponents(&cfg)
				cfg.Components.Exclude = append(cfg.Components.Exclude, value)
			case "check.failOn":
				ensureCheck(&cfg)
				cfg.Check.FailOn = append(cfg.Check.FailOn, value)
			default:
				return cfg, fmt.Errorf("config line %d: unknown list field %s.%s", lineNo, section, list)
			}
			continue
		}

		k, v, ok := splitYAMLKV(trim)
		if !ok {
			return cfg, fmt.Errorf("config line %d: invalid field %q", lineNo, trim)
		}
		fullKey := section + "." + k
		switch fullKey {
		case "project.defaultEnvironment":
			if v == "" {
				return cfg, fmt.Errorf("config line %d: %s requires a value", lineNo, fullKey)
			}
			if seen[fullKey] {
				return cfg, fmt.Errorf("config line %d: duplicate field %q", lineNo, fullKey)
			}
			seen[fullKey] = true
			cfg.Project.DefaultEnvironment = domain.EnvironmentID(parseScalar(v))
			list = ""
		case "components.include", "components.exclude", "check.failOn":
			if v != "" {
				return cfg, fmt.Errorf("config line %d: %s must be a YAML list", lineNo, fullKey)
			}
			if seen[fullKey] {
				return cfg, fmt.Errorf("config line %d: duplicate field %q", lineNo, fullKey)
			}
			seen[fullKey] = true
			list = k
			if section == "components" {
				ensureComponents(&cfg)
			} else {
				ensureCheck(&cfg)
			}
		default:
			return cfg, fmt.Errorf("config line %d: unknown field %q", lineNo, fullKey)
		}
	}
	if err := s.Err(); err != nil {
		return cfg, err
	}
	if cfg.APIVersion != domain.APIVersionV1 {
		return cfg, fmt.Errorf("apiVersion must equal %q", domain.APIVersionV1)
	}
	if err := cfg.Project.DefaultEnvironment.Validate(); err != nil {
		return cfg, err
	}
	return cfg, nil
}

func WriteOverrides(path string, file domain.OverrideFile) error {
	if err := file.Validate(); err != nil {
		return err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "apiVersion: %s\n", file.APIVersion)
	b.WriteString("overrides:\n")
	for _, o := range file.Overrides {
		fmt.Fprintf(&b, "  - capability: %s\n", o.Capability)
		fmt.Fprintf(&b, "    component: %s\n", quote(o.Component))
		fmt.Fprintf(&b, "    environment: %s\n", o.Environment)
		b.WriteString("    resolution:\n")
		fmt.Fprintf(&b, "      workingDirectory: %s\n", quote(o.Resolution.WorkingDirectory))
		b.WriteString("      command:\n")
		fmt.Fprintf(&b, "        executable: %s\n", quote(o.Resolution.Command.Executable))
		b.WriteString("        arguments:\n")
		for _, arg := range o.Resolution.Command.Arguments {
			fmt.Fprintf(&b, "          - %s\n", quote(arg))
		}
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

func ReadOverrides(path string) (domain.OverrideFile, error) {
	file, err := os.Open(path)
	if err != nil {
		return domain.OverrideFile{}, err
	}
	defer file.Close()
	result := domain.OverrideFile{APIVersion: domain.APIVersionV1}
	var current *domain.Override
	inArgs := false
	s := bufio.NewScanner(file)
	for s.Scan() {
		raw := s.Text()
		trim := strings.TrimSpace(raw)
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		if strings.HasPrefix(trim, "apiVersion:") {
			result.APIVersion = parseScalar(strings.TrimSpace(strings.TrimPrefix(trim, "apiVersion:")))
			continue
		}
		if strings.HasPrefix(trim, "- capability:") {
			if current != nil {
				result.Overrides = append(result.Overrides, *current)
			}
			current = &domain.Override{Capability: domain.CapabilityID(parseScalar(strings.TrimSpace(strings.TrimPrefix(trim, "- capability:"))))}
			inArgs = false
			continue
		}
		if current == nil {
			continue
		}
		if strings.HasPrefix(trim, "component:") {
			current.Component = parseScalar(strings.TrimSpace(strings.TrimPrefix(trim, "component:")))
			continue
		}
		if strings.HasPrefix(trim, "environment:") {
			current.Environment = domain.EnvironmentID(parseScalar(strings.TrimSpace(strings.TrimPrefix(trim, "environment:"))))
			continue
		}
		if strings.HasPrefix(trim, "workingDirectory:") {
			current.Resolution.WorkingDirectory = parseScalar(strings.TrimSpace(strings.TrimPrefix(trim, "workingDirectory:")))
			continue
		}
		if strings.HasPrefix(trim, "executable:") {
			current.Resolution.Command.Executable = parseScalar(strings.TrimSpace(strings.TrimPrefix(trim, "executable:")))
			continue
		}
		if trim == "arguments:" {
			inArgs = true
			continue
		}
		if inArgs && strings.HasPrefix(trim, "-") {
			current.Resolution.Command.Arguments = append(current.Resolution.Command.Arguments, parseScalar(strings.TrimSpace(strings.TrimPrefix(trim, "-"))))
			continue
		}
	}
	if current != nil {
		result.Overrides = append(result.Overrides, *current)
	}
	if err := s.Err(); err != nil {
		return result, err
	}
	if err := result.Validate(); err != nil {
		return result, err
	}
	return result, nil
}

func writeList(b *strings.Builder, key string, values []string, indent int) {
	if len(values) == 0 {
		return
	}
	fmt.Fprintf(b, "%s:\n", key)
	padding := strings.Repeat(" ", indent)
	for _, v := range values {
		fmt.Fprintf(b, "%s- %s\n", padding, quote(v))
	}
}
func splitYAMLKV(line string) (string, string, bool) {
	idx := strings.Index(line, ":")
	if idx < 0 {
		return "", "", false
	}
	return strings.TrimSpace(line[:idx]), strings.TrimSpace(line[idx+1:]), true
}
func parseScalar(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 2 && v[0] == '"' {
		if u, err := strconv.Unquote(v); err == nil {
			return u
		}
	}
	return strings.Trim(v, "'\"")
}
func ensureComponents(c *domain.ProjectConfig) {
	if c.Components == nil {
		c.Components = &domain.ComponentRules{}
	}
}
func ensureCheck(c *domain.ProjectConfig) {
	if c.Check == nil {
		c.Check = &domain.CheckOptions{}
	}
}
