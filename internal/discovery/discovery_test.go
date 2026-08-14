package discovery

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ygmrs/skillwire/internal/domain"
	"github.com/ygmrs/skillwire/internal/testutil"
)

func fixture(t *testing.T, name string) string {
	t.Helper()
	p, err := filepath.Abs(filepath.Join("..", "..", "testdata", "repositories", name))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestParseSimpleCommandRejectsShellComposition(t *testing.T) {
	bad := []string{"npm test && rm -rf x", "pytest | tee out", "echo $(whoami)", "a; b"}
	for _, in := range bad {
		t.Run(in, func(t *testing.T) {
			if _, err := ParseSimpleCommand(in); err == nil {
				t.Fatalf("expected %q rejected", in)
			}
		})
	}
	got, err := ParseSimpleCommand(`pnpm --filter "@acme/orders" test:unit`)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"pnpm", "--filter", "@acme/orders", "test:unit"}
	if strings.Join(got, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("got %#v want %#v", got, want)
	}
}

func TestAnalyzerDetectsPNPMWorkspaceAndCICandidate(t *testing.T) {
	a, err := NewAnalyzer().Analyze(fixture(t, "node-pnpm-workspace"))
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Components) != 3 {
		t.Fatalf("components=%d, want 3", len(a.Components))
	}
	var found bool
	for _, c := range a.Candidates {
		if c.Capability == domain.CapabilityTestAll && c.Component == "@acme/orders" && c.Environment == domain.EnvironmentCI && c.Authority == domain.AuthorityActiveCIWorkflow {
			if strings.Join(c.Resolution.Command.Vector(), " ") != "pnpm --filter @acme/orders test:unit" {
				t.Fatalf("unexpected command %#v", c.Resolution.Command.Vector())
			}
			found = true
		}
	}
	if !found {
		t.Fatal("orders CI test candidate not discovered")
	}
}

func TestAnalyzerRecognizesExternalPythonConfigs(t *testing.T) {
	a, err := NewAnalyzer().Analyze(fixture(t, "python-external-config"))
	if err != nil {
		t.Fatal(err)
	}
	wanted := map[domain.CapabilityID]bool{domain.CapabilityTestAll: false, domain.CapabilityLint: false, domain.CapabilityTypecheck: false}
	for _, c := range a.Candidates {
		if c.Component == "external-config" && c.Environment == domain.EnvironmentLocal && c.Authority == domain.AuthorityBuildConfig {
			if _, ok := wanted[c.Capability]; ok {
				wanted[c.Capability] = true
			}
		}
	}
	for id, ok := range wanted {
		if !ok {
			t.Errorf("missing %s from external config", id)
		}
	}
}

func TestAnalyzerRecognizesNodeConfigFallbacks(t *testing.T) {
	a, err := NewAnalyzer().Analyze(fixture(t, "node-npm-config"))
	if err != nil {
		t.Fatal(err)
	}
	wanted := map[domain.CapabilityID]bool{domain.CapabilityTestAll: false, domain.CapabilityTestFocused: false, domain.CapabilityLint: false, domain.CapabilityTypecheck: false}
	for _, c := range a.Candidates {
		if c.Component == "node-npm-config" && c.Environment == domain.EnvironmentLocal && c.Authority == domain.AuthorityBuildConfig {
			if _, ok := wanted[c.Capability]; ok {
				wanted[c.Capability] = true
			}
		}
	}
	for id, ok := range wanted {
		if !ok {
			t.Errorf("missing %s config fallback", id)
		}
	}
}

func TestDocumentationCandidateRequiresExplicitPromptLine(t *testing.T) {
	a, err := NewAnalyzer().Analyze(fixture(t, "documented-command"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range a.Candidates {
		if c.Capability == domain.CapabilityLint && c.Authority == domain.AuthorityDocumentation {
			if strings.Join(c.Resolution.Command.Vector(), " ") != "npm run lint" {
				t.Fatalf("unexpected command %#v", c.Resolution.Command.Vector())
			}
			return
		}
	}
	t.Fatal("documented lint candidate not found")
}

func TestAnalyzerComponentRulesFilterMonorepo(t *testing.T) {
	rules := &domain.ComponentRules{Include: []string{"services/**"}}
	a, err := NewAnalyzer().AnalyzeWithRules(fixture(t, "node-pnpm-workspace"), rules)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Components) != 1 || a.Components[0].Domain.ID != "@acme/orders" {
		t.Fatalf("components=%+v", a.Repository.Components)
	}
	for _, c := range a.Candidates {
		if c.Component != "@acme/orders" {
			t.Fatalf("candidate escaped include rules: %+v", c)
		}
	}
}

func TestPythonWithoutUVOrPoetryDoesNotInventDependencyInstallOrBuild(t *testing.T) {
	root := testutil.CopyTree(t, filepath.Join("..", "..", "testdata", "repositories", "python-external-config"))
	if err := os.Remove(filepath.Join(root, "uv.lock")); err != nil {
		t.Fatal(err)
	}
	analysis, err := NewAnalyzer().Analyze(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(analysis.Components) != 1 {
		t.Fatalf("components=%d", len(analysis.Components))
	}
	if analysis.Components[0].Domain.PackageManager != "" {
		t.Fatalf("unexpected package manager %q", analysis.Components[0].Domain.PackageManager)
	}
	for _, candidate := range analysis.Candidates {
		if candidate.Component != analysis.Components[0].Domain.ID {
			continue
		}
		if candidate.Capability == domain.CapabilityDepsInstall || candidate.Capability == domain.CapabilityBuild {
			t.Fatalf("invented unsupported Python capability %s: %v", candidate.Capability, candidate.Resolution.Command.Vector())
		}
	}
}

func TestCIClassifierRejectsUnrelatedEchoTestCommand(t *testing.T) {
	root := t.TempDir()
	mustWrite := func(rel, data string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite("package.json", `{"name":"classifier-fixture","scripts":{"test":"vitest run"}}`)
	mustWrite("package-lock.json", `{"lockfileVersion":3}`)
	mustWrite(".github/workflows/ci.yml", "name: ci\non: [push]\njobs:\n  test:\n    runs-on: ubuntu-latest\n    steps:\n      - run: echo test\n")

	analysis, err := NewAnalyzer().Analyze(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range analysis.Candidates {
		if c.Authority == domain.AuthorityActiveCIWorkflow && strings.Join(c.Resolution.Command.Vector(), " ") == "echo test" {
			t.Fatalf("unrelated command was classified as authoritative capability: %+v", c)
		}
	}
	var fallback bool
	for _, c := range analysis.Candidates {
		if c.Capability == domain.CapabilityTestAll && c.Component == "classifier-fixture" && c.Environment == domain.EnvironmentCI && c.Authority == domain.AuthorityPackageScript && strings.Join(c.Resolution.Command.Vector(), " ") == "npm test" {
			fallback = true
		}
	}
	if !fallback {
		t.Fatal("real npm test package-script fallback was not preserved")
	}
}

func TestUnsupportedNodePackageManagerDoesNotFabricateNPM(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "package.json"), []byte(`{"name":"yarn-app","packageManager":"yarn@4.5.0","scripts":{"test":"vitest run"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "yarn.lock"), []byte("# yarn lock\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	analysis, err := NewAnalyzer().Analyze(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(analysis.Components) != 1 {
		t.Fatalf("components=%d", len(analysis.Components))
	}
	if got := analysis.Components[0].Domain.PackageManager; got != "" {
		t.Fatalf("unsupported Yarn was converted to %q", got)
	}
	for _, c := range analysis.Candidates {
		if c.Component == "yarn-app" && (c.Authority == domain.AuthorityPackageScript || c.Authority == domain.AuthorityConvention || c.Authority == domain.AuthorityBuildConfig) {
			t.Fatalf("unsupported package manager produced executable candidate: %+v", c)
		}
	}
}

func TestWorkspaceMemberInheritsUnsupportedRootPackageManager(t *testing.T) {
	root := t.TempDir()
	mustWrite := func(rel, data string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite("package.json", `{"name":"root","private":true,"packageManager":"yarn@4.5.0","workspaces":["packages/*"]}`)
	mustWrite("packages/app/package.json", `{"name":"app","scripts":{"test":"vitest run"}}`)
	analysis, err := NewAnalyzer().Analyze(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, component := range analysis.Components {
		if component.Domain.ID == "app" && component.Domain.PackageManager != "" {
			t.Fatalf("workspace member inherited fabricated manager %q", component.Domain.PackageManager)
		}
	}
	for _, candidate := range analysis.Candidates {
		if candidate.Component == "app" && (candidate.Authority == domain.AuthorityPackageScript || candidate.Authority == domain.AuthorityConvention) {
			t.Fatalf("unsupported inherited manager produced candidate: %+v", candidate)
		}
	}
}

func TestCICommandDirectoryOptionScopesComponent(t *testing.T) {
	root := t.TempDir()
	mustWrite := func(rel, data string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite("package.json", `{"name":"root","workspaces":["packages/*"]}`)
	mustWrite("package-lock.json", `{"lockfileVersion":3}`)
	mustWrite("packages/app/package.json", `{"name":"app","scripts":{"test":"vitest run"}}`)
	mustWrite(".github/workflows/ci.yml", "name: ci\non: [push]\njobs:\n  test:\n    runs-on: ubuntu-latest\n    steps:\n      - run: npm --prefix packages/app test\n")
	analysis, err := NewAnalyzer().Analyze(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, candidate := range analysis.Candidates {
		if candidate.Authority == domain.AuthorityActiveCIWorkflow && candidate.Capability == domain.CapabilityTestAll && candidate.Component == "app" {
			return
		}
	}
	t.Fatal("directory-scoped CI command was not bound to workspace component")
}

func TestWorkspaceScopingRootCIAndDuplicateComponentIDs(t *testing.T) {
	root := t.TempDir()
	mustWrite := func(rel, data string) {
		t.Helper()
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite("package.json", `{"name":"workspace-root","workspaces":["packages/*"],"scripts":{"test":"npm run test:root","test:root":"node root-test.js"}}`)
	mustWrite("package-lock.json", `{"lockfileVersion":3}`)
	mustWrite("packages/a/package.json", `{"name":"same","scripts":{"test":"node test.js"}}`)
	mustWrite("packages/b/package.json", `{"name":"same","scripts":{"test":"node test.js"}}`)
	mustWrite("packages/c/package.json", `{"name":"same","scripts":{"test":"node test.js"}}`)
	mustWrite("rogue/package.json", `{"name":"rogue","workspaces":["children/*"],"scripts":{"test":"node test.js"}}`)
	mustWrite("rogue/children/x/package.json", `{"name":"rogue-child","scripts":{"test":"node test.js"}}`)
	mustWrite(".github/workflows/ci.yml", "name: ci\non: [push]\njobs:\n  test:\n    runs-on: ubuntu-latest\n    steps:\n      - run: npm test\n")

	analysis, err := NewAnalyzer().Analyze(root)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(analysis.Components))
	for _, c := range analysis.Components {
		ids = append(ids, c.Domain.ID)
		if c.Domain.ID == "rogue" || c.Domain.ID == "rogue-child" || strings.HasPrefix(c.Domain.Path, "rogue") {
			t.Fatalf("package outside declared workspace became a component: %+v", c.Domain)
		}
	}
	wantIDs := []string{"same", "same-2", "same-3", "workspace-root"}
	for _, want := range wantIDs {
		found := false
		for _, got := range ids {
			if got == want {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("missing component id %q; got %v", want, ids)
		}
	}
	if len(ids) != len(wantIDs) {
		t.Fatalf("components=%v", ids)
	}
	var rootCI bool
	for _, c := range analysis.Candidates {
		if c.Authority == domain.AuthorityActiveCIWorkflow && c.Component == "workspace-root" && c.Resolution.WorkingDirectory == "." && strings.Join(c.Resolution.Command.Vector(), " ") == "npm test" {
			rootCI = true
		}
	}
	if !rootCI {
		t.Fatal("repository-root CI command was not associated with root component")
	}
}

func TestPoetryFixtureExercisesSupportedPythonCapabilities(t *testing.T) {
	analysis, err := NewAnalyzer().Analyze(fixture(t, "python-poetry-basic"))
	if err != nil {
		t.Fatal(err)
	}
	if len(analysis.Components) != 1 {
		t.Fatalf("components=%d, want 1", len(analysis.Components))
	}
	component := analysis.Components[0].Domain
	if component.ID != "python-poetry-basic" || component.Ecosystem != "python" || component.PackageManager != "poetry" || component.Path != "." {
		t.Fatalf("unexpected Poetry component: %+v", component)
	}

	want := map[domain.CapabilityID]string{
		domain.CapabilityDepsInstall: "poetry install",
		domain.CapabilityTestAll:     "poetry run pytest",
		domain.CapabilityTestFocused: "poetry run pytest {{testPath}}",
		domain.CapabilityLint:        "poetry run ruff check .",
		domain.CapabilityTypecheck:   "poetry run mypy .",
		domain.CapabilityBuild:       "poetry build",
	}
	assertLocalFixtureCandidates(t, analysis, "python-poetry-basic", want)
}

func TestNodeNPMBasicFixtureExercisesAllCapabilityTypes(t *testing.T) {
	analysis, err := NewAnalyzer().Analyze(fixture(t, "node-npm-basic"))
	if err != nil {
		t.Fatal(err)
	}
	if len(analysis.Components) != 1 {
		t.Fatalf("components=%d, want 1", len(analysis.Components))
	}
	component := analysis.Components[0].Domain
	if component.ID != "node-npm-basic" || component.Ecosystem != "node" || component.PackageManager != "npm" || component.Path != "." {
		t.Fatalf("unexpected npm component: %+v", component)
	}

	want := map[domain.CapabilityID]string{
		domain.CapabilityDepsInstall: "npm install",
		domain.CapabilityTestAll:     "npm test",
		domain.CapabilityTestFocused: "npm test -- {{testPath}}",
		domain.CapabilityLint:        "npm run lint",
		domain.CapabilityTypecheck:   "npm run typecheck",
		domain.CapabilityBuild:       "npm run build",
	}
	assertLocalFixtureCandidates(t, analysis, "node-npm-basic", want)
}

func TestMixedMonorepoFixtureSeparatesPythonUVAndNodeNPM(t *testing.T) {
	analysis, err := NewAnalyzer().Analyze(fixture(t, "mixed-monorepo"))
	if err != nil {
		t.Fatal(err)
	}
	if len(analysis.Components) != 2 {
		t.Fatalf("components=%d, want 2: %+v", len(analysis.Components), analysis.Repository.Components)
	}
	components := map[string]domain.Component{}
	for _, component := range analysis.Repository.Components {
		components[component.ID] = component
	}
	api, ok := components["api"]
	if !ok || api.Path != "api" || api.Ecosystem != "python" || api.PackageManager != "uv" {
		t.Fatalf("unexpected api component: %+v", api)
	}
	web, ok := components["web"]
	if !ok || web.Path != "web" || web.Ecosystem != "node" || web.PackageManager != "npm" {
		t.Fatalf("unexpected web component: %+v", web)
	}

	assertLocalFixtureCandidates(t, analysis, "api", map[domain.CapabilityID]string{
		domain.CapabilityDepsInstall: "uv sync",
		domain.CapabilityTestAll:     "uv run pytest",
		domain.CapabilityTestFocused: "uv run pytest {{testPath}}",
		domain.CapabilityLint:        "uv run ruff check .",
		domain.CapabilityBuild:       "uv build",
	})
	assertLocalFixtureCandidates(t, analysis, "web", map[domain.CapabilityID]string{
		domain.CapabilityDepsInstall: "npm install",
		domain.CapabilityTestAll:     "npm test",
		domain.CapabilityTestFocused: "npm test -- {{testPath}}",
		domain.CapabilityBuild:       "npm run build",
	})

	for _, candidate := range analysis.Candidates {
		switch candidate.Component {
		case "api":
			if candidate.Resolution.WorkingDirectory != "api" {
				t.Fatalf("api candidate escaped component cwd: %+v", candidate)
			}
		case "web":
			if candidate.Resolution.WorkingDirectory != "web" {
				t.Fatalf("web candidate escaped component cwd: %+v", candidate)
			}
		default:
			t.Fatalf("unexpected mixed-monorepo candidate component %q", candidate.Component)
		}
	}
}

func assertLocalFixtureCandidates(t *testing.T, analysis Analysis, component string, want map[domain.CapabilityID]string) {
	t.Helper()
	found := map[domain.CapabilityID]bool{}
	for _, candidate := range analysis.Candidates {
		if candidate.Component != component || candidate.Environment != domain.EnvironmentLocal {
			continue
		}
		wantCommand, ok := want[candidate.Capability]
		if !ok || found[candidate.Capability] {
			continue
		}
		got := strings.Join(candidate.Resolution.Command.Vector(), " ")
		if got == wantCommand {
			found[candidate.Capability] = true
		}
	}
	for capability, command := range want {
		if !found[capability] {
			t.Errorf("missing %s candidate %q for component %q", capability, command, component)
		}
	}
}
