package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ygmrs/skillwire/internal/profile"
	"github.com/ygmrs/skillwire/internal/testutil"
)

func runCLI(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errout bytes.Buffer
	code := ExecuteWithInput(context.Background(), args, strings.NewReader(stdin), &out, &errout)
	return code, out.String(), errout.String()
}

func cliFixture(name string) string {
	return filepath.Join("..", "..", "testdata", "repositories", name)
}

func TestProjectLifecycleAndNonExecutingCheck(t *testing.T) {
	root := testutil.CopyTree(t, cliFixture("node-pnpm-workspace"))
	code, out, errout := runCLI(t, "", "init", "--root", root)
	if code != 0 {
		t.Fatalf("init code=%d out=%s err=%s", code, out, errout)
	}
	lockPath := filepath.Join(root, ".skillwire", "capabilities.lock.json")
	before, err := os.ReadFile(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	beforeHash := sha256.Sum256(before)

	code, out, errout = runCLI(t, "", "inspect", "--root", root)
	if code != 0 || !strings.Contains(out, "No files were written.") {
		t.Fatalf("inspect code=%d out=%s err=%s", code, out, errout)
	}
	after, _ := os.ReadFile(lockPath)
	afterHash := sha256.Sum256(after)
	if beforeHash != afterHash {
		t.Fatal("inspect modified capabilities lock")
	}

	code, out, errout = runCLI(t, "", "resolve", "test.all", "--component", "@acme/orders", "--environment", "ci", "--root", root)
	if code != 0 || !strings.Contains(out, `pnpm","--filter","@acme/orders","test:unit`) {
		t.Fatalf("resolve code=%d out=%s err=%s", code, out, errout)
	}

	code, out, errout = runCLI(t, "", "explain", "test.all", "--component", "@acme/orders", "--environment", "ci", "--root", root)
	if code != 0 || !strings.Contains(out, "lower authority") || !strings.Contains(out, "not requested component") {
		t.Fatalf("explain code=%d out=%s err=%s", code, out, errout)
	}

	code, out, errout = runCLI(t, "", "check", "--root", root)
	if code != 0 || !strings.Contains(out, "No repository commands were executed.") {
		t.Fatalf("check code=%d out=%s err=%s", code, out, errout)
	}
}

func TestOverrideAndExportLifecycle(t *testing.T) {
	root := testutil.CopyTree(t, cliFixture("python-uv-basic"))
	if err := os.WriteFile(filepath.Join(root, "AGENTS.md"), []byte("# Existing agent guidance\n\nKeep this user-authored text.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out, errout := runCLI(t, "", "init", "--root", root); code != 0 {
		t.Fatalf("init %d %s %s", code, out, errout)
	}
	code, out, errout := runCLI(t, "", "override", "set", "test.all", "--component", "python-uv-basic", "--cwd", ".", "--root", root, "--", "uv", "run", "pytest", "-c", "custom.ini")
	if code != 0 {
		t.Fatalf("override code=%d out=%s err=%s", code, out, errout)
	}
	code, out, errout = runCLI(t, "", "resolve", "test.all", "--component", "python-uv-basic", "--root", root)
	if code != 0 || !strings.Contains(out, "explicit-override") || !strings.Contains(out, "custom.ini") {
		t.Fatalf("resolve override code=%d out=%s err=%s", code, out, errout)
	}
	code, out, errout = runCLI(t, "", "refresh", "--root", root)
	if code != 0 {
		t.Fatalf("refresh code=%d out=%s err=%s", code, out, errout)
	}

	code, out, errout = runCLI(t, "", "export", "--target", "agents-md", "--write", "--root", root)
	if code != 0 {
		t.Fatalf("export code=%d out=%s err=%s", code, out, errout)
	}
	agentPath := filepath.Join(root, "AGENTS.md")
	agentData, err := os.ReadFile(agentPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(agentData), "Keep this user-authored text.") || !strings.Contains(string(agentData), "skillwire:capabilities:start") {
		t.Fatalf("default export did not install a managed AGENTS.md block while preserving content:\n%s", agentData)
	}
	code, out, errout = runCLI(t, "", "export", "--target", "agents-md", "--write", "--root", root)
	if code != 0 {
		t.Fatalf("second export code=%d out=%s err=%s", code, out, errout)
	}
	agentData, _ = os.ReadFile(agentPath)
	if strings.Count(string(agentData), "<!-- skillwire:capabilities:start -->") != 1 {
		t.Fatalf("managed export duplicated its block:\n%s", agentData)
	}
	code, out, errout = runCLI(t, "", "check", "--root", root)
	if code != 0 || !strings.Contains(out, "OK — capability state matches") || strings.Contains(out, "REPOSITORY-EVIDENCE-CHANGED") {
		t.Fatalf("check after export code=%d out=%s err=%s", code, out, errout)
	}
}

func TestVerificationSafetyGatesBeforeExecution(t *testing.T) {
	root := testutil.CopyTree(t, cliFixture("python-uv-basic"))
	if code, out, errout := runCLI(t, "", "init", "--root", root); code != 0 {
		t.Fatalf("init %d %s %s", code, out, errout)
	}
	code, _, errout := runCLI(t, "", "verify", "test.all", "--component", "python-uv-basic", "--environment", "ci", "--yes", "--root", root)
	if code == 0 || !strings.Contains(errout, "requires --allow-ci-context") {
		t.Fatalf("CI gate code=%d err=%s", code, errout)
	}
	code, _, errout = runCLI(t, "", "verify", "deps.install", "--component", "python-uv-basic", "--yes", "--root", root)
	if code == 0 || !strings.Contains(errout, "requires --allow-install") {
		t.Fatalf("install gate code=%d err=%s", code, errout)
	}
}

func TestProfileEnableExplicitDirectoryAndValidate(t *testing.T) {
	root := testutil.CopyTree(t, cliFixture("python-uv-basic"))
	if code, out, errout := runCLI(t, "", "init", "--root", root); code != 0 {
		t.Fatalf("init %d %s %s", code, out, errout)
	}
	skillRoot := filepath.Join(root, "installed-skills")
	for _, def := range profile.Builtins {
		dir := filepath.Join(skillRoot, def.SkillName)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("---\nname: "+def.SkillName+"\n---\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	code, out, errout := runCLI(t, "", "profile", "enable", "--root", root, "--skill-dir", skillRoot)
	if code != 0 || !strings.Contains(out, "Enabled 3") {
		t.Fatalf("enable code=%d out=%s err=%s", code, out, errout)
	}
	code, out, errout = runCLI(t, "", "profile", "validate", "--root", root)
	if code != 0 || strings.Contains(errout, "profile issue") {
		t.Fatalf("validate code=%d out=%s err=%s", code, out, errout)
	}
}

func TestVerifyRefusesUnrefreshedResolutionDrift(t *testing.T) {
	root := testutil.CopyTree(t, cliFixture("python-uv-basic"))
	if code, out, errout := runCLI(t, "", "init", "--root", root); code != 0 {
		t.Fatalf("init %d %s %s", code, out, errout)
	}
	// The explicit override immediately changes the current resolver result, but
	// the committed lock still contains the pre-override resolution. Verification
	// must refuse this state instead of executing and silently accepting drift.
	if code, out, errout := runCLI(t, "", "override", "set", "lint", "--component", "python-uv-basic", "--cwd", ".", "--root", root, "--", "skillwire-this-executable-must-not-run"); code != 0 {
		t.Fatalf("override %d %s %s", code, out, errout)
	}
	code, _, errout := runCLI(t, "", "verify", "lint", "--component", "python-uv-basic", "--yes", "--root", root)
	if code == 0 || !strings.Contains(errout, "differs from the committed lock") {
		t.Fatalf("verify drift code=%d err=%s", code, errout)
	}
	if strings.Contains(errout, "executable") && !strings.Contains(errout, "committed lock") {
		t.Fatalf("verification appears to have reached execution: %s", errout)
	}
}

func TestOverrideSetValidatesRepositoryComponentAndWorkingDirectory(t *testing.T) {
	root := testutil.CopyTree(t, cliFixture("python-uv-basic"))
	if code, out, errout := runCLI(t, "", "init", "--root", root); code != 0 {
		t.Fatalf("init %d %s %s", code, out, errout)
	}
	code, _, errout := runCLI(t, "", "override", "set", "test.all", "--component", "missing-component", "--cwd", ".", "--root", root, "--", "go", "test", "./...")
	if code == 0 || !strings.Contains(errout, "component \"missing-component\" not found") {
		t.Fatalf("missing component code=%d err=%s", code, errout)
	}
	code, _, errout = runCLI(t, "", "override", "set", "test.all", "--component", "python-uv-basic", "--cwd", "missing-dir", "--root", root, "--", "go", "test", "./...")
	if code == 0 || !strings.Contains(errout, "working directory") {
		t.Fatalf("missing cwd code=%d err=%s", code, errout)
	}
}

func TestCheckVerifyRefusesEvenNonFailingStaticEvidenceDrift(t *testing.T) {
	root := testutil.CopyTree(t, cliFixture("python-uv-basic"))
	if code, out, errout := runCLI(t, "", "init", "--root", root); code != 0 {
		t.Fatalf("init %d %s %s", code, out, errout)
	}
	// uv.lock is repository evidence for the project fingerprint, but changing
	// its contents does not necessarily alter a selected capability command.
	// Default failOn does not include repository-evidence-changed, so ordinary
	// check may remain exit 0; check --verify must still refuse execution until
	// the new evidence state is explicitly refreshed.
	lockPath := filepath.Join(root, "uv.lock")
	data, err := os.ReadFile(lockPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lockPath, append(data, []byte("\n# drift\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errout := runCLI(t, "", "check", "--verify", "--yes", "--root", root)
	if code == 0 || !strings.Contains(out, "REPOSITORY-EVIDENCE-CHANGED") || !strings.Contains(errout, "all static drift") {
		t.Fatalf("check --verify code=%d out=%s err=%s", code, out, errout)
	}
}

func TestResolveCarriesMatchingPersistedVerificationStatus(t *testing.T) {
	root := testutil.CopyTree(t, cliFixture("python-uv-basic"))
	if code, out, errout := runCLI(t, "", "init", "--root", root); code != 0 {
		t.Fatalf("init %d %s %s", code, out, errout)
	}
	if code, out, errout := runCLI(t, "", "override", "set", "test.all", "--component", "python-uv-basic", "--cwd", ".", "--root", root, "--", "go", "env", "GOVERSION"); code != 0 {
		t.Fatalf("override %d %s %s", code, out, errout)
	}
	if code, out, errout := runCLI(t, "", "refresh", "--root", root); code != 0 {
		t.Fatalf("refresh %d %s %s", code, out, errout)
	}
	if code, out, errout := runCLI(t, "", "verify", "test.all", "--component", "python-uv-basic", "--yes", "--root", root); code != 0 {
		t.Fatalf("verify %d %s %s", code, out, errout)
	}
	code, out, errout := runCLI(t, "", "resolve", "test.all", "--component", "python-uv-basic", "--root", root)
	if code != 0 || !strings.Contains(out, "RESOLVED — verified") {
		t.Fatalf("resolve code=%d out=%s err=%s", code, out, errout)
	}
}

func TestExportWriteUsesRepositoryNativeConsumerPaths(t *testing.T) {
	root := testutil.CopyTree(t, cliFixture("python-uv-basic"))
	if code, out, errout := runCLI(t, "", "init", "--root", root); code != 0 {
		t.Fatalf("init %d %s %s", code, out, errout)
	}
	cases := []struct {
		target string
		path   string
	}{
		{"claude", "CLAUDE.md"},
		{"cursor", filepath.Join(".cursor", "rules", "skillwire.mdc")},
		{"agents-md", "AGENTS.md"},
	}
	for _, tc := range cases {
		code, out, errout := runCLI(t, "", "export", "--target", tc.target, "--write", "--root", root)
		if code != 0 {
			t.Fatalf("export %s code=%d out=%s err=%s", tc.target, code, out, errout)
		}
		if _, err := os.Stat(filepath.Join(root, tc.path)); err != nil {
			t.Fatalf("target %s was not installed at %s: %v", tc.target, tc.path, err)
		}
	}
	if code, out, errout := runCLI(t, "", "check", "--root", root); code != 0 || !strings.Contains(out, "OK — capability state matches") || strings.Contains(out, "REPOSITORY-EVIDENCE-CHANGED") {
		t.Fatalf("check after native exports code=%d out=%s err=%s", code, out, errout)
	}
}

func TestInspectRejectsUnknownProjectConfigKeys(t *testing.T) {
	root := testutil.CopyTree(t, cliFixture("python-uv-basic"))
	if code, out, errout := runCLI(t, "", "init", "--root", root); code != 0 {
		t.Fatalf("init %d %s %s", code, out, errout)
	}
	bad := "apiVersion: skillwire.dev/v1\nproject:\n  defaultEnvironmnt: local\nunknownSection:\n  value: true\n"
	if err := os.WriteFile(filepath.Join(root, ".skillwire", "skillwire.yaml"), []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errout := runCLI(t, "", "inspect", "--root", root)
	if code == 0 || (!strings.Contains(errout, "unknown field") && !strings.Contains(errout, "unknown top-level field")) {
		t.Fatalf("inspect accepted misspelled/unknown config: code=%d err=%s", code, errout)
	}
}

func TestExplicitOverrideFixturePrecedenceAndRestoration(t *testing.T) {
	root := testutil.CopyTree(t, cliFixture("explicit-override"))
	if code, out, errout := runCLI(t, "", "init", "--root", root); code != 0 {
		t.Fatalf("init %d %s %s", code, out, errout)
	}

	code, out, errout := runCLI(t, "", "resolve", "test.all", "--component", "explicit-override", "--root", root)
	if code != 0 || !strings.Contains(out, `"npm","test"`) || strings.Contains(out, "explicit-override") && strings.Contains(out, `"authority":"explicit-override"`) {
		t.Fatalf("automatic resolution code=%d out=%s err=%s", code, out, errout)
	}

	code, out, errout = runCLI(t, "", "override", "set", "test.all", "--component", "explicit-override", "--cwd", ".", "--root", root, "--", "npm", "run", "test:contract")
	if code != 0 {
		t.Fatalf("override set code=%d out=%s err=%s", code, out, errout)
	}
	code, out, errout = runCLI(t, "", "resolve", "test.all", "--component", "explicit-override", "--root", root)
	if code != 0 || !strings.Contains(out, "explicit-override") || !strings.Contains(out, `"npm","run","test:contract"`) {
		t.Fatalf("override resolution code=%d out=%s err=%s", code, out, errout)
	}

	code, out, errout = runCLI(t, "", "override", "remove", "test.all", "--component", "explicit-override", "--root", root)
	if code != 0 {
		t.Fatalf("override remove code=%d out=%s err=%s", code, out, errout)
	}
	code, out, errout = runCLI(t, "", "resolve", "test.all", "--component", "explicit-override", "--root", root)
	if code != 0 || !strings.Contains(out, `"npm","test"`) || strings.Contains(out, `"authority":"explicit-override"`) {
		t.Fatalf("restored automatic resolution code=%d out=%s err=%s", code, out, errout)
	}
}
