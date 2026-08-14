package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ygmrs/skillwire/internal/discovery"
	"github.com/ygmrs/skillwire/internal/domain"
	"github.com/ygmrs/skillwire/internal/state"
)

func TestVersion(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Execute(context.Background(), []string{"version"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "skillwire") || !strings.Contains(stdout.String(), runtime.Version()) {
		t.Fatalf("unexpected output: %s", stdout.String())
	}
}

func TestSchemaList(t *testing.T) {
	var stdout, stderr bytes.Buffer
	code := Execute(context.Background(), []string{"schema", "list"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "repository-capability") {
		t.Fatalf("schema missing: %s", stdout.String())
	}
}

func TestValidateCapability(t *testing.T) {
	path := filepath.Join("..", "..", "testdata", "contracts", "valid-capability.json")
	var stdout, stderr bytes.Buffer
	code := Execute(context.Background(), []string{"validate", "capability", path}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("code=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), `"valid":true`) {
		t.Fatalf("unexpected output: %s", stdout.String())
	}
}

func TestValidateInvalidCapability(t *testing.T) {
	path := filepath.Join("..", "..", "testdata", "contracts", "invalid-capability.json")
	var stdout, stderr bytes.Buffer
	code := Execute(context.Background(), []string{"validate", "capability", path}, &stdout, &stderr)
	if code == 0 {
		t.Fatalf("expected failure, stdout=%s", stdout.String())
	}
	if !strings.Contains(stderr.String(), "must not escape") {
		t.Fatalf("unexpected error: %s", stderr.String())
	}
}

func TestPersistVerificationDoesNotReplaceLockedResolution(t *testing.T) {
	root := t.TempDir()
	store := state.New(root)
	if err := os.MkdirAll(store.Layout.Directory, 0o755); err != nil {
		t.Fatal(err)
	}
	locked := domain.RepositoryCapability{
		APIVersion: domain.APIVersionV1,
		Kind:       domain.KindRepositoryCapability,
		Metadata: domain.CapabilityMetadata{
			ID:          domain.CapabilityTestFocused,
			Component:   "component-a",
			Environment: domain.EnvironmentLocal,
		},
		Resolution: domain.Resolution{
			Status:    domain.ResolutionResolved,
			Authority: domain.AuthorityExplicitOverride,
			Selected: &domain.ResolvedCommand{
				WorkingDirectory: ".",
				Command:          domain.Command{Executable: "go", Arguments: []string{"test", "{{testPath}}"}},
			},
		},
		Provenance:   domain.Provenance{Authority: domain.AuthorityExplicitOverride},
		Execution:    domain.ExecutionPolicy{Mode: domain.ExecutionApprovalRequired, Backend: "local", TimeoutSeconds: 120},
		Verification: domain.VerificationRecord{Status: domain.VerificationUnverified},
	}
	lock := domain.CapabilitiesLock{
		SchemaVersion:         domain.CapabilitiesSchemaV1,
		RepositoryFingerprint: domain.Fingerprint{Algorithm: "sha256", Value: strings.Repeat("a", 64)},
		Capabilities:          []domain.RepositoryCapability{locked},
	}
	if err := store.WriteLock(lock); err != nil {
		t.Fatal(err)
	}

	verified := locked
	verified.Resolution.Selected = &domain.ResolvedCommand{
		WorkingDirectory: ".",
		Command:          domain.Command{Executable: "go", Arguments: []string{"test", "./internal/foo"}},
	}
	verified.Verification = domain.VerificationRecord{Status: domain.VerificationVerified, Backend: "local"}
	if err := persistVerification(store, discovery.Analysis{}, verified); err != nil {
		t.Fatal(err)
	}
	got, err := store.LoadLock()
	if err != nil {
		t.Fatal(err)
	}
	args := got.Capabilities[0].Resolution.Selected.Command.Arguments
	if len(args) != 2 || args[1] != "{{testPath}}" {
		t.Fatalf("persisted resolution was mutated by verification: %v", args)
	}
	if got.Capabilities[0].Verification.Status != domain.VerificationVerified {
		t.Fatalf("verification status=%s", got.Capabilities[0].Verification.Status)
	}
}
