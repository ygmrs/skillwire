package render

import (
	"bytes"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/ygmrs/skillwire/internal/discovery"
	"github.com/ygmrs/skillwire/internal/domain"
	"github.com/ygmrs/skillwire/internal/state"
)

func TestRenderIsDeterministicAndWarnsAgainstGuessing(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "testdata", "repositories", "node-pnpm-workspace"))
	if err != nil {
		t.Fatal(err)
	}
	a, err := discovery.NewAnalyzer().Analyze(root)
	if err != nil {
		t.Fatal(err)
	}
	lock := state.BuildLock(a, nil, nil)
	first, err := Render(TargetAgentsMD, lock)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Render(TargetAgentsMD, lock)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("render output is nondeterministic")
	}
	if !bytes.Contains(first, []byte("instead of guessing commands")) {
		t.Fatalf("missing reliability instruction:\n%s", first)
	}
	if !bytes.Contains(first, []byte("@acme/orders")) {
		t.Fatal("missing component in export")
	}
}

func TestRenderIncludesWorkingDirectoryAndAmbiguityWithoutUnsupportedNoise(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "testdata", "repositories", "node-pnpm-workspace"))
	if err != nil {
		t.Fatal(err)
	}
	analysis, err := discovery.NewAnalyzer().Analyze(root)
	if err != nil {
		t.Fatal(err)
	}
	lock := state.BuildLock(analysis, nil, nil)
	data, err := Render(TargetAgentsMD, lock)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte("cwd `services/orders`")) {
		t.Fatalf("resolved export missing cwd:\n%s", data)
	}
	if bytes.Contains(data, []byte("UNSUPPORTED")) {
		t.Fatalf("unsupported tuples should stay compact and omitted:\n%s", data)
	}

	ambiguousRoot, err := filepath.Abs(filepath.Join("..", "..", "testdata", "repositories", "ambiguous-ci"))
	if err != nil {
		t.Fatal(err)
	}
	ambiguousAnalysis, err := discovery.NewAnalyzer().Analyze(ambiguousRoot)
	if err != nil {
		t.Fatal(err)
	}
	ambiguousLock := state.BuildLock(ambiguousAnalysis, nil, nil)
	ambiguousData, err := Render(TargetAgentsMD, ambiguousLock)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(ambiguousData, []byte("**AMBIGUOUS**")) {
		t.Fatalf("ambiguous capability must be visible to agents:\n%s", ambiguousData)
	}
}

func TestManagedDocumentUpdatePreservesUserContentAndIsIdempotent(t *testing.T) {
	generated := []byte("# Generated\n\n- command\n")
	existing := []byte("# User guidance\n\nDo not remove.\n")
	first, err := UpdateManagedDocument(existing, generated)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(first, []byte("Do not remove.")) || !bytes.Contains(first, []byte(ManagedStart)) {
		t.Fatalf("managed update lost user content or marker:\n%s", first)
	}
	second, err := UpdateManagedDocument(first, generated)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(second, []byte(ManagedStart)) != 1 {
		t.Fatalf("managed block duplicated:\n%s", second)
	}
	payload, ok := ExtractManagedDocument(second)
	if !ok || !bytes.Equal(payload, generated) {
		t.Fatalf("extracted payload=%q ok=%v want=%q", payload, ok, generated)
	}
}

func TestRenderBoundsStaticInstructionsAtMonorepoScale(t *testing.T) {
	lock := domain.CapabilitiesLock{SchemaVersion: domain.CapabilitiesSchemaV1, RepositoryFingerprint: domain.Fingerprint{Algorithm: "sha256", Value: "fixture"}}
	for i := 0; i < 200; i++ {
		component := fmt.Sprintf("package-%03d", i)
		for _, env := range []domain.EnvironmentID{domain.EnvironmentLocal, domain.EnvironmentCI} {
			for _, id := range []domain.CapabilityID{domain.CapabilityTestAll, domain.CapabilityLint, domain.CapabilityBuild} {
				cmd := domain.ResolvedCommand{WorkingDirectory: "packages/" + component, Command: domain.Command{Executable: "pnpm", Arguments: []string{"--filter", component, string(id)}}}
				lock.Capabilities = append(lock.Capabilities, domain.RepositoryCapability{
					APIVersion:   domain.APIVersionV1,
					Kind:         domain.KindRepositoryCapability,
					Metadata:     domain.CapabilityMetadata{ID: id, Component: component, Environment: env},
					Resolution:   domain.Resolution{Status: domain.ResolutionResolved, Selected: &cmd, Authority: domain.AuthorityPackageScript, Reason: "fixture"},
					Provenance:   domain.Provenance{Authority: domain.AuthorityPackageScript},
					Execution:    domain.ExecutionPolicy{Mode: domain.ExecutionApprovalRequired, Backend: "local", TimeoutSeconds: 120},
					Verification: domain.VerificationRecord{Status: domain.VerificationUnverified},
				})
			}
		}
	}
	data, err := Render(TargetAgentsMD, lock)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) > maxStaticExportBytes+1024 {
		t.Fatalf("bounded export grew to %d bytes", len(data))
	}
	if !bytes.Contains(data, []byte("additional component(s) are intentionally omitted")) {
		t.Fatalf("bounded export does not explain scope:\n%s", data[len(data)-1000:])
	}
	if !bytes.Contains(data, []byte("skillwire resolve")) {
		t.Fatal("bounded export omitted the static CLI fallback")
	}
}
