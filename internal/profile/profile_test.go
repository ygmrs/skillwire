package profile

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func writeSkill(t *testing.T, root, name string) string {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	data := []byte("---\nname: " + name + "\n---\n# " + name + "\n")
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestExplicitLocatorAndBuiltinProfileValidation(t *testing.T) {
	root := t.TempDir()
	skills := filepath.Join(root, "skills")
	for _, def := range Builtins {
		writeSkill(t, skills, def.SkillName)
	}
	installs, err := (ExplicitLocator{}).Locate(context.Background(), root, skills)
	if err != nil {
		t.Fatal(err)
	}
	locked, err := BuildLockedProfiles(root, installs)
	if err != nil {
		t.Fatal(err)
	}
	if len(locked) != 3 {
		t.Fatalf("profiles=%d", len(locked))
	}
	validated, issues := ValidateLocked(root, locked)
	if len(issues) != 0 {
		t.Fatalf("issues=%v", issues)
	}
	for _, p := range validated {
		if !p.Compatible {
			t.Fatalf("profile %s incompatible", p.Name)
		}
	}

	changed := filepath.Join(skills, Builtins[0].SkillName, "SKILL.md")
	if err := os.WriteFile(changed, []byte("---\nname: "+Builtins[0].SkillName+"\n---\nchanged\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	validated, issues = ValidateLocked(root, locked)
	if len(issues) == 0 || validated[0].Compatible {
		t.Fatal("expected fingerprint drift to invalidate profile")
	}
}

func TestGitHubSkillJSONParserIsDefensive(t *testing.T) {
	root := t.TempDir()
	data := []byte(`[{"skillName":"test-driven-development","path":".agents/skills/test-driven-development","scope":"project","agentHosts":["cursor"],"newPreviewField":{"anything":true}}]`)
	got, err := parseGitHubSkillJSON(data, root, "gh version 2.x")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("got=%d", len(got))
	}
	if got[0].SkillName != "test-driven-development" || !filepath.IsAbs(got[0].Path) {
		t.Fatalf("unexpected %+v", got[0])
	}

	_, err = parseGitHubSkillJSON([]byte(`[{"renamedSkill":"x","location":"y"}]`), root, "gh preview")
	if !errors.Is(err, ErrUnsupportedGitHubShape) {
		t.Fatalf("err=%v, want unsupported shape", err)
	}
}

func TestBuiltinMatchRejectsSameNamedSkillFromDifferentGHSource(t *testing.T) {
	def := Builtins[0]
	_, ok := MatchBuiltin([]Installation{{SkillName: def.SkillName, SourceURL: "https://github.com/other/project", Path: "/tmp/skill", Locator: "gh-skill"}}, def)
	if ok {
		t.Fatal("same-named skill from unrelated gh source must not satisfy built-in profile")
	}
}

func TestBuiltinSourceMatcherRequiresGitHubOriginOrExactPackName(t *testing.T) {
	accepted := []string{
		"addyosmani/agent-skills",
		"https://github.com/addyosmani/agent-skills",
		"https://github.com/addyosmani/agent-skills.git",
		"https://github.com/addyosmani/agent-skills/tree/main/skills/test-driven-development",
	}
	for _, source := range accepted {
		if !sourceMatchesBuiltinPack(source) {
			t.Errorf("expected %q to match", source)
		}
	}
	for _, source := range []string{
		"https://example.com/addyosmani/agent-skills",
		"https://github.com/not-addyosmani/agent-skills",
		"https://github.com/addyosmani/agent-skills-evil",
	} {
		if sourceMatchesBuiltinPack(source) {
			t.Errorf("expected %q not to match", source)
		}
	}
}
