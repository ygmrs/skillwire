package domain

import (
	"strings"
	"testing"
)

func validCapability() RepositoryCapability {
	selected := ResolvedCommand{
		WorkingDirectory: "services/orders-api",
		Command:          Command{Executable: "uv", Arguments: []string{"run", "pytest"}},
	}
	return RepositoryCapability{
		APIVersion: APIVersionV1,
		Kind:       KindRepositoryCapability,
		Metadata: CapabilityMetadata{
			ID:          CapabilityTestAll,
			Component:   "orders-api",
			Environment: EnvironmentLocal,
		},
		Resolution: Resolution{
			Status:    ResolutionResolved,
			Selected:  &selected,
			Authority: AuthorityActiveCIWorkflow,
		},
		Provenance: Provenance{Authority: AuthorityActiveCIWorkflow},
		Execution: ExecutionPolicy{
			Mode:           ExecutionApprovalRequired,
			Backend:        "local",
			TimeoutSeconds: 120,
		},
		Verification: VerificationRecord{Status: VerificationUnverified},
	}
}

func TestCommandVector(t *testing.T) {
	command := Command{Executable: "uv", Arguments: []string{"run", "pytest"}}
	got := command.Vector()
	want := []string{"uv", "run", "pytest"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestRepositoryCapabilityValidate(t *testing.T) {
	capability := validCapability()
	if err := capability.Validate(); err != nil {
		t.Fatalf("valid capability rejected: %v", err)
	}
}

func TestRepositoryCapabilityRejectsEscapingWorkingDirectory(t *testing.T) {
	capability := validCapability()
	capability.Resolution.Selected.WorkingDirectory = "../../outside"
	err := capability.Validate()
	if err == nil || !strings.Contains(err.Error(), "must not escape") {
		t.Fatalf("expected path escape error, got %v", err)
	}
}

func TestAmbiguousResolutionRequiresCandidates(t *testing.T) {
	capability := validCapability()
	capability.Resolution = Resolution{
		Status: ResolutionAmbiguous,
		Reason: "two active workflows disagree",
	}
	err := capability.Validate()
	if err == nil || !strings.Contains(err.Error(), "at least two candidates") {
		t.Fatalf("expected candidates error, got %v", err)
	}
}

func TestCapabilitiesLockRejectsDuplicateTuple(t *testing.T) {
	capability := validCapability()
	lock := CapabilitiesLock{
		SchemaVersion:         CapabilitiesSchemaV1,
		RepositoryFingerprint: Fingerprint{Algorithm: "sha256", Value: "abc"},
		Capabilities:          []RepositoryCapability{capability, capability},
	}
	err := lock.Validate()
	if err == nil || !strings.Contains(err.Error(), "duplicates") {
		t.Fatalf("expected duplicate error, got %v", err)
	}
}

func TestOverrideRejectsEmptyComponent(t *testing.T) {
	override := Override{
		Capability:  CapabilityTestAll,
		Environment: EnvironmentLocal,
		Resolution: ResolvedCommand{
			WorkingDirectory: ".",
			Command: Command{
				Executable: "go",
				Arguments:  []string{"test", "./..."},
			},
		},
	}

	err := override.Validate()
	if err == nil || !strings.Contains(err.Error(), "component: must not be empty") {
		t.Fatalf("expected empty component error, got %v", err)
	}
}

func TestWorkingDirectoryValidationIsPlatformNeutral(t *testing.T) {
	tests := []struct {
		name string
		path string
	}{
		{"posix escape", "../../etc"},
		{"windows escape", `..\..\etc`},
		{"windows absolute backslashes", `C:\Windows\System32`},
		{"windows absolute forward slashes", `C:/Windows/System32`},
		{"posix absolute", "/etc"},
		{"unc path", `\\server\share`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			capability := validCapability()
			capability.Resolution.Selected.WorkingDirectory = tt.path

			if err := capability.Validate(); err == nil {
				t.Fatalf("expected %q to be rejected", tt.path)
			}
		})
	}
}

func TestOverrideFileRejectsDuplicateTuples(t *testing.T) {
	o := Override{
		Capability:  CapabilityTestAll,
		Component:   "component-a",
		Environment: EnvironmentLocal,
		Resolution:  ResolvedCommand{WorkingDirectory: ".", Command: Command{Executable: "go", Arguments: []string{"test", "./..."}}},
	}
	file := OverrideFile{APIVersion: APIVersionV1, Overrides: []Override{o, o}}
	if err := file.Validate(); err == nil || !strings.Contains(err.Error(), "duplicates capability/component/environment tuple") {
		t.Fatalf("expected duplicate override error, got %v", err)
	}
}

func TestCommandRejectsNULExecutable(t *testing.T) {
	capability := validCapability()
	capability.Resolution.Selected.Command.Executable = "go\x00evil"
	if err := capability.Validate(); err == nil || !strings.Contains(err.Error(), "must not contain NUL bytes") {
		t.Fatalf("expected NUL executable error, got %v", err)
	}
}
