package profile

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ygmrs/skillwire/internal/domain"
)

const BuiltinPack = "addyosmani/agent-skills"

type Definition struct {
	Name      string
	SkillName string
	Required  []domain.CapabilityID
	Optional  []domain.CapabilityID
}

var Builtins = []Definition{
	{Name: "test-driven-development", SkillName: "test-driven-development", Required: []domain.CapabilityID{domain.CapabilityTestFocused, domain.CapabilityTestAll}, Optional: []domain.CapabilityID{domain.CapabilityDepsInstall, domain.CapabilityLint}},
	{Name: "debugging-and-error-recovery", SkillName: "debugging-and-error-recovery", Required: []domain.CapabilityID{domain.CapabilityTestFocused}, Optional: []domain.CapabilityID{domain.CapabilityTestAll, domain.CapabilityLint, domain.CapabilityTypecheck, domain.CapabilityBuild}},
	{Name: "ci-cd-and-automation", SkillName: "ci-cd-and-automation", Required: []domain.CapabilityID{domain.CapabilityTestAll, domain.CapabilityLint, domain.CapabilityBuild}, Optional: []domain.CapabilityID{domain.CapabilityTypecheck, domain.CapabilityDepsInstall}},
}

type Installation struct {
	SkillName  string   `json:"skillName"`
	SourceURL  string   `json:"sourceURL,omitempty"`
	Scope      string   `json:"scope,omitempty"`
	Version    string   `json:"version,omitempty"`
	Pinned     bool     `json:"pinned,omitempty"`
	Path       string   `json:"path"`
	AgentHosts []string `json:"agentHosts,omitempty"`
	Locator    string   `json:"locator"`
	GHVersion  string   `json:"ghVersion,omitempty"`
}

var ErrUnsupportedGitHubShape = errors.New("unsupported gh skill JSON shape")

type Locator interface {
	Locate(context.Context, string, string) ([]Installation, error)
}

type ExplicitLocator struct{}

func (ExplicitLocator) Locate(ctx context.Context, root, dir string) ([]Installation, error) {
	_ = ctx
	if dir == "" {
		return nil, nil
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(root, dir)
	}
	return scanSkillDirectory(dir, "explicit")
}

type GitHubCLILocator struct{}

func (GitHubCLILocator) Locate(ctx context.Context, root, _ string) ([]Installation, error) {
	gh, err := exec.LookPath("gh")
	if err != nil {
		return nil, err
	}
	versionData, _ := exec.CommandContext(ctx, gh, "--version").Output()
	versionLine := strings.Split(strings.TrimSpace(string(versionData)), "\n")[0]
	cmd := exec.CommandContext(ctx, gh, "skill", "list", "--json", "skillName,sourceURL,scope,version,pinned,path,agentHosts")
	cmd.Dir = root
	data, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	return parseGitHubSkillJSON(data, root, versionLine)
}

func parseGitHubSkillJSON(data []byte, root, versionLine string) ([]Installation, error) {
	var rows []map[string]json.RawMessage
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, ErrUnsupportedGitHubShape
	}
	var out []Installation
	recognized := false
	for _, row := range rows {
		var item Installation
		decodeString(row, "skillName", &item.SkillName)
		decodeString(row, "sourceURL", &item.SourceURL)
		decodeString(row, "scope", &item.Scope)
		decodeString(row, "version", &item.Version)
		decodeString(row, "path", &item.Path)
		_ = json.Unmarshal(row["pinned"], &item.Pinned)
		_ = json.Unmarshal(row["agentHosts"], &item.AgentHosts)
		if item.SkillName != "" || item.Path != "" {
			recognized = true
		}
		if item.Path == "" || item.SkillName == "" {
			continue
		}
		if !filepath.IsAbs(item.Path) {
			item.Path = filepath.Join(root, item.Path)
		}
		item.Locator = "gh-skill"
		item.GHVersion = versionLine
		out = append(out, item)
	}
	if len(rows) > 0 && !recognized {
		return nil, ErrUnsupportedGitHubShape
	}
	return out, nil
}
func decodeString(row map[string]json.RawMessage, key string, dest *string) {
	raw, ok := row[key]
	if !ok {
		return
	}
	_ = json.Unmarshal(raw, dest)
}

type KnownDirectoryLocator struct{}

func (KnownDirectoryLocator) Locate(ctx context.Context, root, _ string) ([]Installation, error) {
	_ = ctx
	home, _ := os.UserHomeDir()
	dirs := []string{filepath.Join(root, ".agents", "skills"), filepath.Join(root, ".claude", "skills"), filepath.Join(root, ".cursor", "skills"), filepath.Join(root, ".codex", "skills"), filepath.Join(root, ".gemini", "skills")}
	if home != "" {
		dirs = append(dirs, filepath.Join(home, ".agents", "skills"), filepath.Join(home, ".claude", "skills"), filepath.Join(home, ".cursor", "skills"), filepath.Join(home, ".codex", "skills"), filepath.Join(home, ".gemini", "skills"))
	}
	var out []Installation
	for _, dir := range dirs {
		items, _ := scanSkillDirectory(dir, "known-directory")
		out = append(out, items...)
	}
	return out, nil
}

func Locate(ctx context.Context, root, explicitDir string) ([]Installation, []string) {
	locators := []Locator{ExplicitLocator{}, GitHubCLILocator{}, KnownDirectoryLocator{}}
	var diagnostics []string
	seen := map[string]bool{}
	var all []Installation
	for _, locator := range locators {
		items, err := locator.Locate(ctx, root, explicitDir)
		if err != nil {
			diagnostics = append(diagnostics, fmt.Sprintf("%T: %v", locator, err))
			continue
		}
		for _, item := range items {
			k := item.SkillName + "\x00" + item.Path
			if !seen[k] {
				seen[k] = true
				all = append(all, item)
			}
		}
	}
	sort.Slice(all, func(i, j int) bool {
		if all[i].SkillName != all[j].SkillName {
			return all[i].SkillName < all[j].SkillName
		}
		return all[i].Path < all[j].Path
	})
	return all, diagnostics
}

func scanSkillDirectory(dir, locator string) ([]Installation, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", dir)
	}
	var out []Installation
	err = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			rel, _ := filepath.Rel(dir, path)
			if rel != "." && strings.Count(filepath.ToSlash(rel), "/") > 5 {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Name() != "SKILL.md" {
			return nil
		}
		name := skillNameFromFile(path)
		if name == "" {
			name = filepath.Base(filepath.Dir(path))
		}
		out = append(out, Installation{SkillName: name, Path: filepath.Dir(path), Locator: locator})
		return nil
	})
	return out, err
}

func skillNameFromFile(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	scanner := bytes.NewBuffer(data)
	for i := 0; i < 40; i++ {
		line, err := scanner.ReadString('\n')
		if err != nil && line == "" {
			break
		}
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "name:") {
			return strings.Trim(strings.TrimSpace(strings.TrimPrefix(trim, "name:")), "'\"")
		}
	}
	return ""
}

func MatchBuiltin(installations []Installation, def Definition) (Installation, bool) {
	var matches []Installation
	for _, i := range installations {
		if i.SkillName != def.SkillName {
			continue
		}
		// gh skill metadata can identify the originating pack. Do not bind a
		// same-named skill from a different source. Explicit/known-directory
		// discovery has no reliable source metadata and remains user-reviewed.
		if i.SourceURL != "" && !sourceMatchesBuiltinPack(i.SourceURL) {
			continue
		}
		matches = append(matches, i)
	}
	if len(matches) == 0 {
		return Installation{}, false
	}
	rank := func(locator string) int {
		switch locator {
		case "explicit":
			return 0
		case "gh-skill":
			return 1
		default:
			return 2
		}
	}
	sort.SliceStable(matches, func(i, j int) bool { return rank(matches[i].Locator) < rank(matches[j].Locator) })
	return matches[0], true
}

func sourceMatchesBuiltinPack(source string) bool {
	s := strings.TrimSpace(source)
	if strings.EqualFold(strings.TrimSuffix(strings.TrimSuffix(s, "/"), ".git"), BuiltinPack) {
		return true
	}
	u, err := url.Parse(s)
	if err != nil || !strings.EqualFold(u.Hostname(), "github.com") {
		return false
	}
	path := strings.Trim(strings.ToLower(u.Path), "/")
	path = strings.TrimSuffix(path, ".git")
	return path == BuiltinPack || strings.HasPrefix(path, BuiltinPack+"/")
}

func BuildLockedProfiles(root string, installations []Installation) ([]domain.LockedProfile, error) {
	var profiles []domain.LockedProfile
	for _, def := range Builtins {
		inst, ok := MatchBuiltin(installations, def)
		if !ok {
			return nil, fmt.Errorf("required installed skill %q not found; install %s with gh skill or provide --skill-dir", def.SkillName, BuiltinPack)
		}
		skillPath := filepath.Join(inst.Path, "SKILL.md")
		fp, _ := fingerprintFile(skillPath)
		profiles = append(profiles, domain.LockedProfile{Name: def.Name, Target: domain.SkillProfileTarget{PackSource: BuiltinPack, SkillName: def.SkillName, Path: portablePath(root, inst.Path), Version: inst.Version, Scope: inst.Scope, AgentHosts: inst.AgentHosts, Fingerprint: fp}, RequiredCapabilities: def.Required, OptionalCapabilities: def.Optional, Compatible: true})
	}
	return profiles, nil
}

func ValidateLocked(root string, profiles []domain.LockedProfile) ([]domain.LockedProfile, []string) {
	out := append([]domain.LockedProfile(nil), profiles...)
	var issues []string
	for i := range out {
		p := &out[i]
		skillFile := filepath.Join(expandPortablePath(root, p.Target.Path), "SKILL.md")
		name := skillNameFromFile(skillFile)
		if name == "" {
			p.Compatible = false
			p.Reason = "SKILL.md not found or unreadable"
			issues = append(issues, p.Name+": "+p.Reason)
			continue
		}
		if name != p.Target.SkillName && filepath.Base(filepath.Dir(skillFile)) != p.Target.SkillName {
			p.Compatible = false
			p.Reason = fmt.Sprintf("expected skill %q, found %q", p.Target.SkillName, name)
			issues = append(issues, p.Name+": "+p.Reason)
			continue
		}
		if p.Target.Fingerprint != nil {
			current, err := fingerprintFile(skillFile)
			if err != nil || current == nil || current.Value != p.Target.Fingerprint.Value {
				p.Compatible = false
				p.Reason = "installed SKILL.md changed since profile enable; re-enable after review"
				issues = append(issues, p.Name+": "+p.Reason)
				continue
			}
		}
		p.Compatible = true
		p.Reason = ""
	}
	return out, issues
}

func portablePath(root, value string) string {
	abs, err := filepath.Abs(value)
	if err != nil {
		return filepath.ToSlash(value)
	}
	rootAbs, _ := filepath.Abs(root)
	if rel, err := filepath.Rel(rootAbs, abs); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return filepath.ToSlash(rel)
	}
	if home, err := os.UserHomeDir(); err == nil {
		if rel, err := filepath.Rel(home, abs); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return "~/" + filepath.ToSlash(rel)
		}
	}
	return filepath.ToSlash(abs)
}

func expandPortablePath(root, value string) string {
	if strings.HasPrefix(value, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, filepath.FromSlash(strings.TrimPrefix(value, "~/")))
		}
	}
	if filepath.IsAbs(filepath.FromSlash(value)) {
		return filepath.FromSlash(value)
	}
	return filepath.Join(root, filepath.FromSlash(value))
}

func fingerprintFile(path string) (*domain.Fingerprint, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	h := sha256.Sum256(data)
	return &domain.Fingerprint{Algorithm: "sha256", Value: hex.EncodeToString(h[:])}, nil
}
