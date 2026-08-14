package execution

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ygmrs/skillwire/internal/domain"
)

func TestLocalBackendIsExplicitlyNonIsolatedAndFiltersUnknownEnvironment(t *testing.T) {
	root := t.TempDir()
	t.Setenv("SKILLWIRE_TEST_SECRET", "must-not-pass")
	env, err := (LocalBackend{}).Prepare(context.Background(), Request{RepositoryRoot: root, WorkingDir: "."})
	if err != nil {
		t.Fatal(err)
	}
	if env.Metadata["isolation"] != "none" {
		t.Fatalf("isolation=%q", env.Metadata["isolation"])
	}
	if _, ok := env.Variables["SKILLWIRE_TEST_SECRET"]; ok {
		t.Fatal("unknown environment variable leaked into child environment")
	}
}

func TestLocalBackendRejectsEscapingWorkingDirectory(t *testing.T) {
	_, err := (LocalBackend{}).Prepare(context.Background(), Request{RepositoryRoot: t.TempDir(), WorkingDir: "../outside"})
	if err == nil {
		t.Fatal("expected traversal rejection")
	}
}

func TestVerifyExecutesArgumentVectorWithoutShell(t *testing.T) {
	root := t.TempDir()
	cap := domain.RepositoryCapability{
		Metadata:   domain.CapabilityMetadata{ID: domain.CapabilityBuild, Component: "fixture", Environment: domain.EnvironmentLocal},
		Resolution: domain.Resolution{Status: domain.ResolutionResolved, Selected: &domain.ResolvedCommand{WorkingDirectory: ".", Command: domain.Command{Executable: "go", Arguments: []string{"env", "GOVERSION"}}}},
		Execution:  domain.ExecutionPolicy{Mode: domain.ExecutionApprovalRequired, Backend: "local", TimeoutSeconds: 30},
	}
	result, err := Verify(context.Background(), LocalBackend{}, root, cap)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != domain.VerificationVerified || result.ExitCode != 0 {
		t.Fatalf("result=%+v", result)
	}
	if !strings.Contains(result.Stdout, "go1.") {
		t.Fatalf("unexpected stdout %q", result.Stdout)
	}
	// The test intentionally does not use a shell command or shell metacharacter.
	_ = os.Getenv("PATH")
}

func TestVerifyTimeoutIsBoundedWhenDescendantKeepsOutputPipeOpen(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix shell regression fixture")
	}
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh unavailable")
	}
	root := t.TempDir()
	cap := domain.RepositoryCapability{
		Metadata: domain.CapabilityMetadata{ID: domain.CapabilityBuild, Component: "fixture", Environment: domain.EnvironmentLocal},
		Resolution: domain.Resolution{
			Status: domain.ResolutionResolved,
			Selected: &domain.ResolvedCommand{
				WorkingDirectory: ".",
				Command: domain.Command{
					Executable: "sh",
					Arguments:  []string{"-c", "sleep 5 & wait"},
				},
			},
		},
		Execution: domain.ExecutionPolicy{Mode: domain.ExecutionApprovalRequired, Backend: "local", TimeoutSeconds: 1},
	}

	started := time.Now()
	result, err := Verify(context.Background(), LocalBackend{}, root, cap)
	if err != nil {
		t.Fatal(err)
	}
	elapsed := time.Since(started)
	if elapsed >= 3*time.Second {
		t.Fatalf("verification exceeded bounded timeout: %s", elapsed)
	}
	if result.Status == domain.VerificationVerified {
		t.Fatalf("timed-out command unexpectedly verified: %+v", result)
	}
}

func TestLocalBackendRejectsSymlinkedWorkingDirectoryOutsideRepository(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink behavior varies by Windows test privileges")
	}
	root := t.TempDir()
	outside := t.TempDir()
	link := filepath.Join(root, "linked-outside")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	_, err := (LocalBackend{}).Prepare(context.Background(), Request{RepositoryRoot: root, WorkingDir: "linked-outside"})
	if err == nil || !strings.Contains(err.Error(), "after resolving symlinks") {
		t.Fatalf("expected symlink escape rejection, got %v", err)
	}
}

func TestVerifyBoundsNoisyCommandOutputAndReportsTruncation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix shell regression fixture")
	}
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("sh unavailable")
	}
	root := t.TempDir()
	cap := domain.RepositoryCapability{
		Metadata: domain.CapabilityMetadata{ID: domain.CapabilityBuild, Component: "fixture", Environment: domain.EnvironmentLocal},
		Resolution: domain.Resolution{Status: domain.ResolutionResolved, Selected: &domain.ResolvedCommand{
			WorkingDirectory: ".",
			Command:          domain.Command{Executable: "sh", Arguments: []string{"-c", "yes 0123456789abcdef | head -c 2097152"}},
		}},
		Execution: domain.ExecutionPolicy{Mode: domain.ExecutionApprovalRequired, Backend: "local", TimeoutSeconds: 30},
	}
	result, err := Verify(context.Background(), LocalBackend{}, root, cap)
	if err != nil {
		t.Fatal(err)
	}
	if result.Status != domain.VerificationVerified {
		t.Fatalf("result=%+v", result)
	}
	if !result.StdoutTruncated {
		t.Fatalf("expected stdout truncation metadata: %+v", result)
	}
	if len(result.Stdout) != localCaptureLimit {
		t.Fatalf("captured stdout=%d want=%d", len(result.Stdout), localCaptureLimit)
	}
	if result.StdoutTotalBytes < 2*1024*1024 {
		t.Fatalf("stdout total bytes=%d", result.StdoutTotalBytes)
	}
}

func TestVerifyRefusesUnboundRequiredInputPlaceholder(t *testing.T) {
	root := t.TempDir()
	cap := domain.RepositoryCapability{
		Metadata: domain.CapabilityMetadata{ID: domain.CapabilityTestFocused, Component: "fixture", Environment: domain.EnvironmentLocal},
		Inputs:   map[string]domain.CapabilityInput{"testPath": {Type: "path", Required: true}},
		Resolution: domain.Resolution{Status: domain.ResolutionResolved, Selected: &domain.ResolvedCommand{
			WorkingDirectory: ".",
			Command:          domain.Command{Executable: "go", Arguments: []string{"test", "{{testPath}}"}},
		}},
		Execution: domain.ExecutionPolicy{Mode: domain.ExecutionApprovalRequired, Backend: "local", TimeoutSeconds: 30},
	}
	_, err := Verify(context.Background(), LocalBackend{}, root, cap)
	if err == nil || !strings.Contains(err.Error(), "requires concrete inputs") {
		t.Fatalf("expected input refusal, got %v", err)
	}
}
