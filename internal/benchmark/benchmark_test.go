package benchmark

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ygmrs/skillwire/internal/domain"
	"github.com/ygmrs/skillwire/internal/testutil"
)

func TestManifestRejectsUnpinnedRepositories(t *testing.T) {
	m := Manifest{Repositories: []RepositorySpec{{Name: "x", URL: "https://example.test/x", Commit: "PIN_BEFORE_RUN"}}}
	if err := ValidateManifest(m); err == nil {
		t.Fatal("expected placeholder commit rejected")
	}
}

func TestManifestRequiresFullGitSHA(t *testing.T) {
	m := Manifest{Repositories: []RepositorySpec{{Name: "x", URL: "https://example.test/x", Commit: "deadbeef"}}}
	if err := ValidateManifest(m); err == nil || !strings.Contains(err.Error(), "40-character") {
		t.Fatalf("expected full-SHA validation error, got %v", err)
	}
}

func TestResolutionOnlyBenchmarkAgainstFixture(t *testing.T) {
	path, sha := gitRepoFromFixture(t, "python-uv-basic")
	m := Manifest{Repositories: []RepositorySpec{{Name: "fixture", URL: "https://example.test/fixture", Commit: sha, Path: path, Expectations: []Expectation{{Capability: domain.CapabilityTestAll, Component: "python-uv-basic", Environment: domain.EnvironmentLocal, Status: domain.ResolutionResolved, Command: []string{"uv", "run", "pytest"}}}}}}
	result, err := Run(context.Background(), m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Summary.Expectations != 1 || result.Summary.Correct != 1 || result.Summary.ResolutionAccuracy != 1 {
		t.Fatalf("summary=%+v repos=%+v", result.Summary, result.Repositories)
	}
	if len(result.Repositories[0].Executions) != 0 {
		t.Fatal("resolution-only benchmark executed commands")
	}
	if result.Repositories[0].Error != "" {
		t.Fatalf("unexpected repository error: %s", result.Repositories[0].Error)
	}
}

func TestBenchmarkRejectsNonGitDirectoryEvenWithManifestCommit(t *testing.T) {
	path := t.TempDir()
	if err := os.WriteFile(filepath.Join(path, "package.json"), []byte(`{"name":"not-git"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	m := Manifest{Repositories: []RepositorySpec{{Name: "not-git", URL: "https://example.test/not-git", Commit: strings.Repeat("a", 40), Path: path}}}
	result, err := Run(context.Background(), m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Summary.Errors != 1 || !strings.Contains(result.Repositories[0].Error, "resolve Git HEAD") {
		t.Fatalf("non-Git benchmark was not fatal: %+v", result.Repositories[0])
	}
}

func TestBenchmarkRequiresExactResolvedCommitSHA(t *testing.T) {
	path, _ := gitRepoFromFixture(t, "python-uv-basic")
	m := Manifest{Repositories: []RepositorySpec{{Name: "fixture", URL: "https://example.test/fixture", Commit: strings.Repeat("b", 40), Path: path}}}
	result, err := Run(context.Background(), m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Summary.Errors != 1 || !strings.Contains(result.Repositories[0].Error, "commit mismatch") {
		t.Fatalf("commit mismatch was not fatal: %+v", result.Repositories[0])
	}
}

func TestBenchmarkExecutionSkipsParameterizedCapabilities(t *testing.T) {
	path := t.TempDir()
	if err := os.WriteFile(filepath.Join(path, "package.json"), []byte(`{"name":"parameterized","scripts":{"test":"vitest run"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(path, "package-lock.json"), []byte(`{"lockfileVersion":3}`), 0o644); err != nil {
		t.Fatal(err)
	}
	sha := initGitRepository(t, path)
	m := Manifest{Repositories: []RepositorySpec{{Name: "parameterized", URL: "https://example.test/parameterized", Commit: sha, Path: path}}}
	result, err := Run(context.Background(), m, Options{Execute: true})
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, e := range result.Repositories[0].Executions {
		if e.Capability == domain.CapabilityTestFocused && e.Environment == domain.EnvironmentLocal {
			found = true
			if e.Classification != "input_required" {
				t.Fatalf("focused benchmark classification=%q reason=%q", e.Classification, e.Reason)
			}
		}
	}
	if !found {
		t.Fatal("parameterized focused capability was not reported")
	}
}

func gitRepoFromFixture(t *testing.T, name string) (string, string) {
	t.Helper()
	path := testutil.CopyTree(t, filepath.Join("..", "..", "testdata", "repositories", name))
	return path, initGitRepository(t, path)
}

func initGitRepository(t *testing.T, path string) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable")
	}
	runGit := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = path
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	runGit("init", "-q")
	runGit("add", ".")
	runGit("-c", "user.name=SkillWire Test", "-c", "user.email=skillwire@example.test", "commit", "-q", "-m", "fixture")
	sha := runGit("rev-parse", "HEAD")
	if len(sha) != 40 {
		t.Fatalf("unexpected git SHA %q", sha)
	}
	return sha
}

func TestBenchmarkRejectsDirtyPinnedCheckout(t *testing.T) {
	path, sha := gitRepoFromFixture(t, "python-uv-basic")
	pyproject := filepath.Join(path, "pyproject.toml")
	data, err := os.ReadFile(pyproject)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pyproject, append(data, []byte("\n# benchmark mutation\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	m := Manifest{Repositories: []RepositorySpec{{Name: "dirty", URL: "https://example.test/dirty", Commit: sha, Path: path}}}
	result, err := Run(context.Background(), m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Summary.Errors != 1 || !strings.Contains(result.Repositories[0].Error, "dirty at pinned commit") {
		t.Fatalf("dirty checkout was not rejected: %+v", result.Repositories[0])
	}
}

func TestBenchmarkRejectsRefWithoutCommitObject(t *testing.T) {
	path := t.TempDir()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable")
	}
	cmd := exec.Command("git", "init", "-q")
	cmd.Dir = path
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	fake := strings.Repeat("a", 40)
	cmd = exec.Command("git", "symbolic-ref", "HEAD", "refs/heads/main")
	cmd.Dir = path
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git symbolic-ref: %v\n%s", err, out)
	}
	ref := filepath.Join(path, ".git", "refs", "heads", "main")
	if err := os.MkdirAll(filepath.Dir(ref), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ref, []byte(fake+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := Manifest{Repositories: []RepositorySpec{{Name: "fake-ref", URL: "https://example.test/fake-ref", Commit: fake, Path: path}}}
	result, err := Run(context.Background(), m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Summary.Errors != 1 || !strings.Contains(result.Repositories[0].Error, "HEAD^{commit}") {
		t.Fatalf("missing commit object was not rejected: %+v", result.Repositories[0])
	}
}

func TestBenchmarkHeadlineMetrics(t *testing.T) {
	four := int64(4)
	ten := int64(10)
	twenty := int64(20)
	result := Result{Repositories: []RepositoryResult{
		{
			ResolutionCounts: map[string]int{
				string(domain.ResolutionResolved):    3,
				string(domain.ResolutionAmbiguous):   1,
				string(domain.ResolutionUnsupported): 2,
			},
			TimeToFirstUsefulCapabilityMilliseconds: &four,
			Expectations: []ExpectationResult{
				{Expectation: Expectation{Status: domain.ResolutionResolved}, ActualStatus: domain.ResolutionResolved, Correct: true},
				{Expectation: Expectation{Status: domain.ResolutionResolved}, ActualStatus: domain.ResolutionAmbiguous, Correct: false, OverrideRequired: true},
				{Expectation: Expectation{Status: domain.ResolutionAmbiguous}, ActualStatus: domain.ResolutionAmbiguous, Correct: true},
			},
		},
		{ResolutionCounts: map[string]int{}, TimeToFirstUsefulCapabilityMilliseconds: &ten},
		{ResolutionCounts: map[string]int{}, TimeToFirstUsefulCapabilityMilliseconds: &twenty},
	}}
	summarize(&result)
	if result.Summary.Capabilities != 6 {
		t.Fatalf("capabilities=%d", result.Summary.Capabilities)
	}
	if got, want := result.Summary.CapabilityAmbiguityRate, 1.0/6.0; got != want {
		t.Fatalf("capabilityAmbiguityRate=%v want=%v", got, want)
	}
	if got, want := result.Summary.AmbiguityRate, 2.0/3.0; got != want {
		t.Fatalf("reviewed ambiguityRate=%v want=%v", got, want)
	}
	if got, want := result.Summary.OverrideRequirementRate, 0.5; got != want {
		t.Fatalf("overrideRequirementRate=%v want=%v", got, want)
	}
	if result.Summary.OverrideRequired != 1 || result.Summary.ReviewedResolvedExpectations != 2 {
		t.Fatalf("override summary=%+v", result.Summary)
	}
	if result.Summary.TimeToFirstUsefulCapabilitySamples != 3 || result.Summary.TimeToFirstUsefulCapabilityP50Milliseconds != 10 || result.Summary.TimeToFirstUsefulCapabilityP95Milliseconds != 20 {
		t.Fatalf("time-to-first summary=%+v", result.Summary)
	}
	if got, want := result.Summary.TimeToFirstUsefulCapabilityMeanMilliseconds, 34.0/3.0; got != want {
		t.Fatalf("time-to-first mean=%v want=%v", got, want)
	}
}

func TestBenchmarkMarksWrongReviewedResolutionAsOverrideRequired(t *testing.T) {
	path, sha := gitRepoFromFixture(t, "python-uv-basic")
	m := Manifest{Repositories: []RepositorySpec{{
		Name:   "fixture",
		URL:    "https://example.test/fixture",
		Commit: sha,
		Path:   path,
		Expectations: []Expectation{{
			Capability:  domain.CapabilityTestAll,
			Component:   "python-uv-basic",
			Environment: domain.EnvironmentLocal,
			Status:      domain.ResolutionResolved,
			Command:     []string{"python", "-m", "unittest"},
		}},
	}}}
	result, err := Run(context.Background(), m, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Repositories[0].Expectations) != 1 || !result.Repositories[0].Expectations[0].OverrideRequired {
		t.Fatalf("wrong reviewed resolution did not require override: %+v", result.Repositories[0].Expectations)
	}
	if result.Summary.OverrideRequired != 1 || result.Summary.OverrideRequirementRate != 1 {
		t.Fatalf("override metric=%+v", result.Summary)
	}
}

func TestManifestRejectsDuplicateExpectationTuple(t *testing.T) {
	sha := strings.Repeat("a", 40)
	e := Expectation{Capability: domain.CapabilityTestAll, Component: "root", Environment: domain.EnvironmentLocal, Status: domain.ResolutionResolved}
	m := Manifest{Repositories: []RepositorySpec{{Name: "x", URL: "https://example.test/x", Commit: sha, Expectations: []Expectation{e, e}}}}
	if err := ValidateManifest(m); err == nil || !strings.Contains(err.Error(), "duplicate expectation tuple") {
		t.Fatalf("expected duplicate expectation error, got %v", err)
	}
}

func TestManifestRequiresExpectationStatusAndComponent(t *testing.T) {
	sha := strings.Repeat("a", 40)
	m := Manifest{Repositories: []RepositorySpec{{Name: "x", URL: "https://example.test/x", Commit: sha, Expectations: []Expectation{{Capability: domain.CapabilityTestAll, Environment: domain.EnvironmentLocal, Status: domain.ResolutionResolved}}}}}
	if err := ValidateManifest(m); err == nil || !strings.Contains(err.Error(), "component is required") {
		t.Fatalf("expected component validation error, got %v", err)
	}
	m.Repositories[0].Expectations[0].Component = "root"
	m.Repositories[0].Expectations[0].Status = ""
	if err := ValidateManifest(m); err == nil || !strings.Contains(err.Error(), "resolution status") {
		t.Fatalf("expected status validation error, got %v", err)
	}
}

func TestLoadManifestRejectsUnknownFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "manifest.json")
	data := `{"repositories":[{"name":"x","url":"https://example.test/x","commit":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","commmit":"typo"}]}`
	if err := os.WriteFile(path, []byte(data), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadManifest(path); err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("expected unknown-field error, got %v", err)
	}
}

func TestPrepareRepositoriesPinsCommitAndRefusesOverwrite(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable")
	}
	source := testutil.CopyTree(t, filepath.Join("..", "..", "testdata", "repositories", "python-uv-basic"))
	sha := initGitRepository(t, source)
	manifest := Manifest{Repositories: []RepositorySpec{{Name: "fixture", URL: source, Commit: sha}}}
	reposDir := filepath.Join(t.TempDir(), "repos")
	if err := PrepareRepositories(context.Background(), manifest, reposDir); err != nil {
		t.Fatal(err)
	}
	prepared := filepath.Join(reposDir, "fixture")
	got, err := gitHead(prepared)
	if err != nil {
		t.Fatal(err)
	}
	if got != sha {
		t.Fatalf("prepared SHA=%s want=%s", got, sha)
	}
	if err := requireCleanWorktree(prepared); err != nil {
		t.Fatal(err)
	}
	if err := PrepareRepositories(context.Background(), manifest, reposDir); err == nil || !strings.Contains(err.Error(), "refuses to overwrite") {
		t.Fatalf("expected overwrite refusal, got %v", err)
	}
}

func TestPublicBenchmarkManifestIsPinnedAndReviewed(t *testing.T) {
	manifest, err := LoadManifest(filepath.Join("..", "..", "benchmark", "public-repositories.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(manifest.Repositories) != 20 {
		t.Fatalf("public benchmark repositories=%d want=20", len(manifest.Repositories))
	}
	var expectations int
	for _, repo := range manifest.Repositories {
		expectations += len(repo.Expectations)
	}
	if expectations < 40 {
		t.Fatalf("public benchmark expectations=%d want at least 40", expectations)
	}
}
