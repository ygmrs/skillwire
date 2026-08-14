package discovery

import (
	"github.com/ygmrs/skillwire/internal/domain"
)

type Component struct {
	Domain         domain.Component
	Manifest       string
	PackageName    string
	Scripts        map[string]string
	Configs        map[string]bool
	ConfigEvidence map[string]domain.Evidence
	Evidence       []domain.Evidence
	WorkspaceRoot  string
}

type Candidate struct {
	Capability  domain.CapabilityID
	Component   string
	Environment domain.EnvironmentID
	Resolution  domain.ResolvedCommand
	Authority   domain.Authority
	Evidence    []domain.Evidence
	Reason      string
	Inputs      map[string]domain.CapabilityInput
	Effects     domain.DeclaredEffects
	Execution   domain.ExecutionPolicy
}

type Analysis struct {
	Repository  domain.Repository
	Components  []Component
	Candidates  []Candidate
	Diagnostics []string
	Evidence    []string
}
