package discovery

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

type packageJSON struct {
	Name           string            `json:"name"`
	PackageManager string            `json:"packageManager"`
	Scripts        map[string]string `json:"scripts"`
	Workspaces     any               `json:"workspaces"`
	DevDeps        map[string]string `json:"devDependencies"`
	Deps           map[string]string `json:"dependencies"`
}

func readPackageJSON(path string) (packageJSON, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return packageJSON{}, err
	}
	var pkg packageJSON
	if err := json.Unmarshal(data, &pkg); err != nil {
		return packageJSON{}, err
	}
	if pkg.Scripts == nil {
		pkg.Scripts = map[string]string{}
	}
	return pkg, nil
}

type pyprojectInfo struct {
	Name        string
	Sections    map[string]bool
	BuildSystem bool
}

func readPyproject(path string) (pyprojectInfo, error) {
	file, err := os.Open(path)
	if err != nil {
		return pyprojectInfo{}, err
	}
	defer file.Close()
	info := pyprojectInfo{Sections: map[string]bool{}}
	section := ""
	s := bufio.NewScanner(file)
	for s.Scan() {
		line := strings.TrimSpace(stripTomlComment(s.Text()))
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			section = strings.Trim(strings.TrimSpace(line), "[]")
			info.Sections[section] = true
			if section == "build-system" {
				info.BuildSystem = true
			}
			continue
		}
		if info.Name == "" && (section == "project" || section == "tool.poetry") {
			if key, value, ok := splitAssignment(line); ok && key == "name" {
				info.Name = unquote(value)
			}
		}
	}
	return info, s.Err()
}

func stripTomlComment(line string) string {
	var quote rune
	escaped := false
	for i, r := range line {
		if escaped {
			escaped = false
			continue
		}
		if r == '\\' && quote == '"' {
			escaped = true
			continue
		}
		if r == '\'' || r == '"' {
			if quote == 0 {
				quote = r
			} else if quote == r {
				quote = 0
			}
			continue
		}
		if r == '#' && quote == 0 {
			return line[:i]
		}
	}
	return line
}

func splitAssignment(line string) (string, string, bool) {
	idx := strings.IndexRune(line, '=')
	if idx < 0 {
		return "", "", false
	}
	return strings.TrimSpace(line[:idx]), strings.TrimSpace(line[idx+1:]), true
}

func unquote(value string) string {
	value = strings.TrimSpace(value)
	if len(value) >= 2 && ((value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'')) {
		return value[1 : len(value)-1]
	}
	return value
}

func workspacePatterns(root string, pkg packageJSON) []string {
	var patterns []string
	switch v := pkg.Workspaces.(type) {
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok {
				patterns = append(patterns, s)
			}
		}
	case map[string]any:
		if packages, ok := v["packages"].([]any); ok {
			for _, item := range packages {
				if s, ok := item.(string); ok {
					patterns = append(patterns, s)
				}
			}
		}
	}
	_ = root
	return patterns
}

func readPnpmWorkspace(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var patterns []string
	inPackages := false
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "packages:") {
			inPackages = true
			continue
		}
		if inPackages && strings.HasPrefix(line, "-") {
			v := strings.TrimSpace(strings.TrimPrefix(line, "-"))
			v = strings.Trim(v, "'\"")
			if v != "" {
				patterns = append(patterns, v)
			}
			continue
		}
		if inPackages && line != "" && !strings.HasPrefix(line, "#") && !strings.HasPrefix(line, "-") {
			break
		}
	}
	return patterns, nil
}

func matchesAnyWorkspace(rel string, patterns []string) bool {
	if len(patterns) == 0 {
		return true
	}
	rel = strings.Trim(strings.TrimSpace(filepath.ToSlash(rel)), "/")
	matched := false
	for _, raw := range patterns {
		pattern := filepath.ToSlash(strings.TrimSpace(raw))
		if pattern == "" {
			continue
		}
		negated := strings.HasPrefix(pattern, "!")
		if negated {
			pattern = strings.TrimPrefix(pattern, "!")
		}
		pattern = strings.Trim(strings.TrimPrefix(pattern, "./"), "/")
		if workspacePatternMatch(rel, pattern) {
			matched = !negated
		}
	}
	return matched
}

func workspacePatternMatch(rel, pattern string) bool {
	if pattern == "" {
		return false
	}
	if pattern == "**" {
		return rel != ""
	}
	if strings.HasSuffix(pattern, "/**") {
		prefix := strings.TrimSuffix(pattern, "/**")
		return rel == prefix || strings.HasPrefix(rel, prefix+"/")
	}
	if strings.HasSuffix(pattern, "/*") {
		prefix := strings.TrimSuffix(pattern, "/*") + "/"
		rest := strings.TrimPrefix(rel, prefix)
		return strings.HasPrefix(rel, prefix) && rest != "" && !strings.Contains(rest, "/")
	}
	ok, _ := filepath.Match(filepath.FromSlash(pattern), filepath.FromSlash(rel))
	return ok
}

func containsUnsafeShellSyntax(input string) bool {
	if strings.Contains(input, "$(") || strings.ContainsRune(input, '`') || strings.ContainsAny(input, "\n\r") {
		return true
	}
	var quote rune
	escaped := false
	for _, r := range input {
		if escaped {
			escaped = false
			continue
		}
		if r == '\\' && quote != '\'' {
			escaped = true
			continue
		}
		if r == '\'' || r == '"' {
			if quote == 0 {
				quote = r
			} else if quote == r {
				quote = 0
			}
			continue
		}
		if quote == 0 && strings.ContainsRune("|;&<>", r) {
			return true
		}
	}
	return false
}

func ParseSimpleCommand(input string) ([]string, error) {
	input = strings.TrimSpace(input)
	if input == "" {
		return nil, fmt.Errorf("empty command")
	}
	if containsUnsafeShellSyntax(input) {
		return nil, fmt.Errorf("compound shell syntax is not representable as a SkillWire command vector")
	}
	var args []string
	var b strings.Builder
	var quote rune
	escaped := false
	flush := func() {
		if b.Len() > 0 {
			args = append(args, b.String())
			b.Reset()
		}
	}
	for _, r := range input {
		if escaped {
			b.WriteRune(r)
			escaped = false
			continue
		}
		if r == '\\' && quote != '\'' {
			escaped = true
			continue
		}
		if r == '\'' || r == '"' {
			if quote == 0 {
				quote = r
				continue
			}
			if quote == r {
				quote = 0
				continue
			}
		}
		if unicode.IsSpace(r) && quote == 0 {
			flush()
			continue
		}
		b.WriteRune(r)
	}
	if escaped || quote != 0 {
		return nil, fmt.Errorf("unterminated quote or escape")
	}
	flush()
	if len(args) == 0 {
		return nil, fmt.Errorf("empty command")
	}
	return args, nil
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
