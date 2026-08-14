package domain

import "fmt"

type EnvironmentID string

const (
	EnvironmentLocal EnvironmentID = "local"
	EnvironmentCI    EnvironmentID = "ci"
)

func (v EnvironmentID) Validate() error {
	switch v {
	case EnvironmentLocal, EnvironmentCI:
		return nil
	default:
		return fmt.Errorf("unsupported environment %q", v)
	}
}

type ResolutionStatus string

const (
	ResolutionResolved    ResolutionStatus = "resolved"
	ResolutionAmbiguous   ResolutionStatus = "ambiguous"
	ResolutionUnsupported ResolutionStatus = "unsupported"
)

func (v ResolutionStatus) Validate() error {
	switch v {
	case ResolutionResolved, ResolutionAmbiguous, ResolutionUnsupported:
		return nil
	default:
		return fmt.Errorf("unsupported resolution status %q", v)
	}
}

type VerificationStatus string

const (
	VerificationUnverified VerificationStatus = "unverified"
	VerificationVerified   VerificationStatus = "verified"
	VerificationFailed     VerificationStatus = "failed"
	VerificationStale      VerificationStatus = "stale"
)

func (v VerificationStatus) Validate() error {
	switch v {
	case VerificationUnverified, VerificationVerified, VerificationFailed, VerificationStale:
		return nil
	default:
		return fmt.Errorf("unsupported verification status %q", v)
	}
}

type Authority string

const (
	AuthorityExplicitOverride Authority = "explicit-override"
	AuthorityActiveCIWorkflow Authority = "active-ci-workflow"
	AuthorityTaskRunner       Authority = "task-runner"
	AuthorityPackageScript    Authority = "package-script"
	AuthorityBuildConfig      Authority = "build-configuration"
	AuthorityDocumentation    Authority = "documentation"
	AuthorityConvention       Authority = "convention"
	AuthorityHeuristic        Authority = "heuristic"
)

func (v Authority) Validate() error {
	switch v {
	case AuthorityExplicitOverride,
		AuthorityActiveCIWorkflow,
		AuthorityTaskRunner,
		AuthorityPackageScript,
		AuthorityBuildConfig,
		AuthorityDocumentation,
		AuthorityConvention,
		AuthorityHeuristic:
		return nil
	default:
		return fmt.Errorf("unsupported authority %q", v)
	}
}

type ExecutionMode string

const (
	ExecutionAutomatic        ExecutionMode = "automatic"
	ExecutionApprovalRequired ExecutionMode = "approval-required"
	ExecutionResolveOnly      ExecutionMode = "resolve-only"
	ExecutionProhibited       ExecutionMode = "prohibited"
)

func (v ExecutionMode) Validate() error {
	switch v {
	case ExecutionAutomatic, ExecutionApprovalRequired, ExecutionResolveOnly, ExecutionProhibited:
		return nil
	default:
		return fmt.Errorf("unsupported execution mode %q", v)
	}
}

type CapabilityID string

const (
	CapabilityDepsInstall CapabilityID = "deps.install"
	CapabilityTestAll     CapabilityID = "test.all"
	CapabilityTestFocused CapabilityID = "test.focused"
	CapabilityLint        CapabilityID = "lint"
	CapabilityTypecheck   CapabilityID = "typecheck"
	CapabilityBuild       CapabilityID = "build"
)

func (v CapabilityID) Validate() error {
	switch v {
	case CapabilityDepsInstall,
		CapabilityTestAll,
		CapabilityTestFocused,
		CapabilityLint,
		CapabilityTypecheck,
		CapabilityBuild:
		return nil
	default:
		return fmt.Errorf("unsupported capability %q", v)
	}
}

func AllCapabilities() []CapabilityID {
	return []CapabilityID{
		CapabilityDepsInstall,
		CapabilityTestAll,
		CapabilityTestFocused,
		CapabilityLint,
		CapabilityTypecheck,
		CapabilityBuild,
	}
}
