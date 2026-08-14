package state

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ygmrs/skillwire/internal/discovery"
	"github.com/ygmrs/skillwire/internal/domain"
	"github.com/ygmrs/skillwire/internal/testutil"
)

func fixturePath(name string) string {
	return filepath.Join("..", "..", "testdata", "repositories", name)
}

func TestInitializeCreatesReviewableState(t *testing.T) {
	root := testutil.CopyTree(t, fixturePath("python-uv-basic"))
	analysis, err := discovery.NewAnalyzer().Analyze(root)
	if err != nil {
		t.Fatal(err)
	}
	store := New(root)
	lock, err := store.Initialize(analysis)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{store.Layout.Config, store.Layout.Overrides, store.Layout.CapabilitiesLock, store.Layout.ProfilesLock} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("missing %s: %v", p, err)
		}
	}
	if len(lock.Capabilities) == 0 {
		t.Fatal("expected generated capabilities")
	}
	gitignore, err := os.ReadFile(filepath.Join(store.Layout.Directory, ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	if string(gitignore) != "runs/\ncache/\n" {
		t.Fatalf("unexpected .gitignore %q", gitignore)
	}
}

func TestRefreshMarksVerificationStaleWhenEvidenceChanges(t *testing.T) {
	root := testutil.CopyTree(t, fixturePath("python-uv-basic"))
	analyzer := discovery.NewAnalyzer()
	analysis, err := analyzer.Analyze(root)
	if err != nil {
		t.Fatal(err)
	}
	store := New(root)
	lock, err := store.Initialize(analysis)
	if err != nil {
		t.Fatal(err)
	}
	var idx = -1
	for i := range lock.Capabilities {
		c := &lock.Capabilities[i]
		if c.Metadata.ID == domain.CapabilityTestAll && c.Metadata.Environment == domain.EnvironmentLocal && c.Resolution.Status == domain.ResolutionResolved {
			idx = i
			now := time.Now().UTC()
			fp := analysis.Repository.Fingerprint
			exit := 0
			c.Verification = domain.VerificationRecord{Status: domain.VerificationVerified, RepositoryFingerprint: &fp, VerifiedAt: &now, Backend: "local", ExitCode: &exit}
			break
		}
	}
	if idx < 0 {
		t.Fatal("test capability not found")
	}
	if err := store.WriteLock(lock); err != nil {
		t.Fatal(err)
	}
	pyproject := filepath.Join(root, "pyproject.toml")
	f, err := os.OpenFile(pyproject, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("\n# evidence change\n")
	_ = f.Close()
	updatedAnalysis, err := analyzer.Analyze(root)
	if err != nil {
		t.Fatal(err)
	}
	updated, err := store.Refresh(updatedAnalysis)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range updated.Capabilities {
		if c.Metadata == lock.Capabilities[idx].Metadata {
			if c.Verification.Status != domain.VerificationStale {
				t.Fatalf("verification=%s, want stale", c.Verification.Status)
			}
			return
		}
	}
	t.Fatal("refreshed tuple missing")
}

func TestAmbiguousCapabilitySurvivesCompactLockReload(t *testing.T) {
	root := testutil.CopyTree(t, fixturePath("ambiguous-ci"))
	analysis, err := discovery.NewAnalyzer().Analyze(root)
	if err != nil {
		t.Fatal(err)
	}
	store := New(root)
	initialized, err := store.Initialize(analysis)
	if err != nil {
		t.Fatal(err)
	}
	var want domain.RepositoryCapability
	for _, c := range initialized.Capabilities {
		if c.Resolution.Status == domain.ResolutionAmbiguous {
			want = c
			break
		}
	}
	if want.Metadata.ID == "" {
		t.Fatal("fixture did not produce an ambiguous capability")
	}
	loaded, err := store.LoadLock()
	if err != nil {
		t.Fatalf("reload compact ambiguous lock: %v", err)
	}
	for _, c := range loaded.Capabilities {
		if c.Metadata == want.Metadata {
			if c.Provenance.Authority != want.Provenance.Authority {
				t.Fatalf("provenance authority lost: got %q want %q", c.Provenance.Authority, want.Provenance.Authority)
			}
			if c.Resolution.Status != domain.ResolutionAmbiguous || len(c.Resolution.Candidates) < 2 {
				t.Fatalf("ambiguous state lost: %+v", c.Resolution)
			}
			return
		}
	}
	t.Fatal("ambiguous capability missing after reload")
}

func TestBuildLockCompactsUnsupportedTuplesAndTransientCandidates(t *testing.T) {
	const componentCount = 40
	analysis := syntheticMonorepoAnalysis(componentCount)
	lock := BuildLock(analysis, nil, nil)
	if len(lock.Capabilities) != componentCount {
		t.Fatalf("persisted capabilities=%d want=%d resolved tuples only", len(lock.Capabilities), componentCount)
	}
	for _, c := range lock.Capabilities {
		if c.Resolution.Status == domain.ResolutionUnsupported {
			t.Fatalf("unsupported tuple persisted: %+v", c.Metadata)
		}
		if len(c.Resolution.Candidates) != 0 {
			t.Fatalf("explanation candidates should remain transient: %+v", c.Metadata)
		}
	}
}

func TestBuildLockRemainsReviewableAtMonorepoScale(t *testing.T) {
	analysis := syntheticDenseMonorepoAnalysis(200)
	lock := BuildLock(analysis, nil, nil)
	data, err := json.MarshalIndent(lock, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if len(data) > 1_000_000 {
		t.Fatalf("200-component compact lock is still too large for PR review: %d bytes", len(data))
	}
}

func syntheticMonorepoAnalysis(componentCount int) discovery.Analysis {
	analysis := discovery.Analysis{Repository: domain.Repository{Fingerprint: domain.Fingerprint{Algorithm: "sha256", Value: "fixture"}}}
	for i := 0; i < componentCount; i++ {
		id := fmt.Sprintf("pkg-%03d", i)
		component := discovery.Component{Domain: domain.Component{ID: id, Path: id, Ecosystem: "node", PackageManager: "pnpm"}}
		analysis.Components = append(analysis.Components, component)
		analysis.Repository.Components = append(analysis.Repository.Components, component.Domain)
		analysis.Candidates = append(analysis.Candidates, discovery.Candidate{
			Capability:  domain.CapabilityTestAll,
			Component:   id,
			Environment: domain.EnvironmentLocal,
			Resolution: domain.ResolvedCommand{
				WorkingDirectory: id,
				Command:          domain.Command{Executable: "pnpm", Arguments: []string{"--filter", id, "test"}},
			},
			Authority: domain.AuthorityPackageScript,
			Reason:    "package script",
		})
	}
	return analysis
}

func syntheticDenseMonorepoAnalysis(componentCount int) discovery.Analysis {
	analysis := discovery.Analysis{Repository: domain.Repository{Fingerprint: domain.Fingerprint{Algorithm: "sha256", Value: "fixture"}}}
	for i := 0; i < componentCount; i++ {
		id := fmt.Sprintf("pkg-%03d", i)
		path := "packages/" + id
		evidence := domain.Evidence{Path: path + "/package.json", Fingerprint: domain.Fingerprint{Algorithm: "sha256", Value: fmt.Sprintf("%064x", i+1)}}
		component := discovery.Component{Domain: domain.Component{ID: id, Path: path, Ecosystem: "node", PackageManager: "pnpm"}}
		analysis.Components = append(analysis.Components, component)
		analysis.Repository.Components = append(analysis.Repository.Components, component.Domain)
		for _, env := range []domain.EnvironmentID{domain.EnvironmentLocal, domain.EnvironmentCI} {
			for _, capID := range domain.AllCapabilities() {
				args := []string{string(capID)}
				authority := domain.AuthorityPackageScript
				var inputs map[string]domain.CapabilityInput
				if capID == domain.CapabilityDepsInstall {
					authority = domain.AuthorityConvention
					args = []string{"install"}
					if env == domain.EnvironmentCI {
						args = append(args, "--frozen-lockfile")
					}
				}
				if capID == domain.CapabilityTestFocused {
					args = []string{"test", "--", "{{testPath}}"}
					inputs = map[string]domain.CapabilityInput{"testPath": {Type: "path", Required: true, Description: "test file or test path"}}
				}
				analysis.Candidates = append(analysis.Candidates, discovery.Candidate{
					Capability: capID, Component: id, Environment: env,
					Resolution: domain.ResolvedCommand{WorkingDirectory: path, Command: domain.Command{Executable: "pnpm", Arguments: args}},
					Authority:  authority, Evidence: []domain.Evidence{evidence}, Reason: "synthetic dense monorepo candidate", Inputs: inputs,
				})
			}
		}
	}
	return analysis
}
