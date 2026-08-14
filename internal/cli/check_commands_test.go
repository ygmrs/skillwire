package cli

import (
	"testing"

	"github.com/ygmrs/skillwire/internal/domain"
)

func TestBulkVerificationSkipsCapabilitiesRequiringInputs(t *testing.T) {
	focused := domain.RepositoryCapability{
		Metadata: domain.CapabilityMetadata{ID: domain.CapabilityTestFocused, Component: "app", Environment: domain.EnvironmentLocal},
		Inputs:   map[string]domain.CapabilityInput{"testPath": {Type: "path", Required: true}},
		Resolution: domain.Resolution{Status: domain.ResolutionResolved, Selected: &domain.ResolvedCommand{
			WorkingDirectory: ".",
			Command:          domain.Command{Executable: "npm", Arguments: []string{"test", "--", "{{testPath}}"}},
		}},
	}
	build := domain.RepositoryCapability{
		Metadata: domain.CapabilityMetadata{ID: domain.CapabilityBuild, Component: "app", Environment: domain.EnvironmentLocal},
		Resolution: domain.Resolution{Status: domain.ResolutionResolved, Selected: &domain.ResolvedCommand{
			WorkingDirectory: ".",
			Command:          domain.Command{Executable: "npm", Arguments: []string{"run", "build"}},
		}},
	}
	eligible := verificationEligible([]domain.RepositoryCapability{focused, build}, false, false)
	if len(eligible) != 1 || eligible[0].Metadata.ID != domain.CapabilityBuild {
		t.Fatalf("bulk eligible=%+v", eligible)
	}
	if got := countParameterizedBulkSkips([]domain.RepositoryCapability{focused, build}, false, false); got != 1 {
		t.Fatalf("parameterized skipped=%d want=1", got)
	}
}
