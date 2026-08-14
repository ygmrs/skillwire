package capability

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ygmrs/skillwire/internal/discovery"
	"github.com/ygmrs/skillwire/internal/domain"
)

func repoFixture(t *testing.T, name string) string {
	t.Helper()
	p, err := filepath.Abs(filepath.Join("..", "..", "testdata", "repositories", name))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestResolverPrefersScopedActiveCIAndExplainsAlternatives(t *testing.T) {
	a, err := discovery.NewAnalyzer().Analyze(repoFixture(t, "node-pnpm-workspace"))
	if err != nil {
		t.Fatal(err)
	}
	got := NewResolver(nil).ResolveDetailed(a, domain.CapabilityTestAll, "@acme/orders", domain.EnvironmentCI)
	if got.Resolution.Status != domain.ResolutionResolved {
		t.Fatalf("status=%s", got.Resolution.Status)
	}
	if got.Resolution.Authority != domain.AuthorityActiveCIWorkflow {
		t.Fatalf("authority=%s", got.Resolution.Authority)
	}
	want := "pnpm --filter @acme/orders test:unit"
	if v := strings.Join(got.Resolution.Selected.Command.Vector(), " "); v != want {
		t.Fatalf("command=%q want=%q", v, want)
	}
	var packageRejected, otherComponentRejected bool
	for _, c := range got.Resolution.Candidates {
		if c.Authority == domain.AuthorityPackageScript && strings.Contains(c.Reason, "lower authority") {
			packageRejected = true
		}
		if strings.Contains(c.Reason, "not requested component") {
			otherComponentRejected = true
		}
	}
	if !packageRejected {
		t.Error("expected package-script rejected alternative")
	}
	if !otherComponentRejected {
		t.Error("expected cross-component rejected alternative")
	}
}

func TestResolveOmitsCrossComponentCandidatesForPersistence(t *testing.T) {
	a, err := discovery.NewAnalyzer().Analyze(repoFixture(t, "node-pnpm-workspace"))
	if err != nil {
		t.Fatal(err)
	}
	got := NewResolver(nil).Resolve(a, domain.CapabilityTestAll, "@acme/orders", domain.EnvironmentCI)
	for _, c := range got.Resolution.Candidates {
		if strings.Contains(c.Reason, "not requested component") {
			t.Fatalf("compact resolution persisted cross-component candidate: %+v", c)
		}
	}

	detailed := NewResolver(nil).ResolveDetailed(a, domain.CapabilityTestAll, "@acme/orders", domain.EnvironmentCI)
	var found bool
	for _, c := range detailed.Resolution.Candidates {
		if strings.Contains(c.Reason, "not requested component") {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("detailed resolution should retain cross-component candidates for explanation")
	}
}

func TestResolverReturnsAmbiguousForEqualAuthorityCICommands(t *testing.T) {
	a, err := discovery.NewAnalyzer().Analyze(repoFixture(t, "ambiguous-ci"))
	if err != nil {
		t.Fatal(err)
	}
	got := NewResolver(nil).Resolve(a, domain.CapabilityTestAll, "ambiguous-ci", domain.EnvironmentCI)
	if got.Resolution.Status != domain.ResolutionAmbiguous {
		t.Fatalf("status=%s, want ambiguous; candidates=%#v", got.Resolution.Status, got.Resolution.Candidates)
	}
	if len(got.Resolution.Candidates) < 2 {
		t.Fatalf("candidates=%d", len(got.Resolution.Candidates))
	}
	if strings.TrimSpace(got.Resolution.Reason) == "" {
		t.Fatal("ambiguous result missing reason")
	}
}

func TestOverrideWinsWithoutImplyingVerification(t *testing.T) {
	a, err := discovery.NewAnalyzer().Analyze(repoFixture(t, "python-uv-basic"))
	if err != nil {
		t.Fatal(err)
	}
	override := domain.Override{Capability: domain.CapabilityTestAll, Component: "python-uv-basic", Environment: domain.EnvironmentLocal, Resolution: domain.ResolvedCommand{WorkingDirectory: ".", Command: domain.Command{Executable: "uv", Arguments: []string{"run", "pytest", "-c", "custom.ini"}}}}
	got := NewResolver([]domain.Override{override}).Resolve(a, domain.CapabilityTestAll, "python-uv-basic", domain.EnvironmentLocal)
	if got.Resolution.Authority != domain.AuthorityExplicitOverride {
		t.Fatalf("authority=%s", got.Resolution.Authority)
	}
	if got.Verification.Status != domain.VerificationUnverified {
		t.Fatalf("verification=%s", got.Verification.Status)
	}
}
