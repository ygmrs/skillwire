package domain

import "time"

const (
	APIVersionV1             = "skillwire.dev/v1"
	KindRepositoryCapability = "RepositoryCapability"
	CapabilitiesSchemaV1     = "1"
	ProfilesSchemaV1         = "1"
)

type Command struct {
	Executable string   `json:"executable"`
	Arguments  []string `json:"arguments,omitempty"`
}

func (c Command) Vector() []string {
	if c.Executable == "" {
		return nil
	}
	result := make([]string, 0, 1+len(c.Arguments))
	result = append(result, c.Executable)
	result = append(result, c.Arguments...)
	return result
}

type Repository struct {
	Root        string      `json:"root"`
	Fingerprint Fingerprint `json:"fingerprint"`
	Components  []Component `json:"components,omitempty"`
}

type Component struct {
	ID             string   `json:"id"`
	Path           string   `json:"path"`
	Ecosystem      string   `json:"ecosystem,omitempty"`
	PackageManager string   `json:"packageManager,omitempty"`
	Dependencies   []string `json:"dependencies,omitempty"`
}

type Fingerprint struct {
	Algorithm string `json:"algorithm"`
	Value     string `json:"value"`
}

type Evidence struct {
	Path        string      `json:"path"`
	Fingerprint Fingerprint `json:"fingerprint"`
	Description string      `json:"description,omitempty"`
}

type CapabilityMetadata struct {
	ID          CapabilityID  `json:"id"`
	Component   string        `json:"component"`
	Environment EnvironmentID `json:"environment"`
}

type CapabilityInput struct {
	Type        string `json:"type"`
	Required    bool   `json:"required,omitempty"`
	Description string `json:"description,omitempty"`
}

type ResolvedCommand struct {
	WorkingDirectory string  `json:"workingDirectory"`
	Command          Command `json:"command"`
}

type Candidate struct {
	Resolution ResolvedCommand `json:"resolution"`
	Authority  Authority       `json:"authority"`
	Evidence   []Evidence      `json:"evidence,omitempty"`
	Accepted   bool            `json:"accepted"`
	Reason     string          `json:"reason"`
}

type Resolution struct {
	Status     ResolutionStatus `json:"status"`
	Selected   *ResolvedCommand `json:"selected,omitempty"`
	Authority  Authority        `json:"authority,omitempty"`
	Reason     string           `json:"reason,omitempty"`
	Candidates []Candidate      `json:"candidates,omitempty"`
}

type Provenance struct {
	Authority Authority  `json:"authority"`
	Sources   []Evidence `json:"sources,omitempty"`
}

type FilesystemEffects struct {
	Read  []string `json:"read,omitempty"`
	Write []string `json:"write,omitempty"`
}

type NetworkEffects struct {
	Access bool     `json:"access"`
	Hosts  []string `json:"hosts,omitempty"`
}

type DeclaredEffects struct {
	Filesystem       FilesystemEffects `json:"filesystem"`
	Network          NetworkEffects    `json:"network"`
	SpawnProcesses   bool              `json:"spawnProcesses"`
	RequiresSecrets  bool              `json:"requiresSecrets"`
	ExternalMutation bool              `json:"externalMutation"`
}

type ExecutionPolicy struct {
	Mode           ExecutionMode `json:"mode"`
	Backend        string        `json:"backend,omitempty"`
	TimeoutSeconds int           `json:"timeoutSeconds,omitempty"`
}

type VerificationRecord struct {
	Status                VerificationStatus `json:"status"`
	RepositoryCommit      string             `json:"repositoryCommit,omitempty"`
	RepositoryFingerprint *Fingerprint       `json:"repositoryFingerprint,omitempty"`
	VerifiedAt            *time.Time         `json:"verifiedAt,omitempty"`
	Backend               string             `json:"backend,omitempty"`
	ExitCode              *int               `json:"exitCode,omitempty"`
	DurationMilliseconds  int64              `json:"durationMilliseconds,omitempty"`
	Reason                string             `json:"reason,omitempty"`
}

type RepositoryCapability struct {
	APIVersion   string                     `json:"apiVersion"`
	Kind         string                     `json:"kind"`
	Metadata     CapabilityMetadata         `json:"metadata"`
	Inputs       map[string]CapabilityInput `json:"inputs,omitempty"`
	Resolution   Resolution                 `json:"resolution"`
	Provenance   Provenance                 `json:"provenance"`
	Effects      DeclaredEffects            `json:"effects"`
	Execution    ExecutionPolicy            `json:"execution"`
	Verification VerificationRecord         `json:"verification"`
}

type CapabilitiesLock struct {
	SchemaVersion         string                 `json:"schemaVersion"`
	RepositoryFingerprint Fingerprint            `json:"repositoryFingerprint"`
	Capabilities          []RepositoryCapability `json:"capabilities"`
}

type SkillProfileTarget struct {
	PackSource  string       `json:"packSource"`
	SkillName   string       `json:"skillName"`
	Path        string       `json:"path,omitempty"`
	Version     string       `json:"version,omitempty"`
	Scope       string       `json:"scope,omitempty"`
	AgentHosts  []string     `json:"agentHosts,omitempty"`
	Fingerprint *Fingerprint `json:"fingerprint,omitempty"`
}

type LockedProfile struct {
	Name                 string             `json:"name"`
	Target               SkillProfileTarget `json:"target"`
	RequiredCapabilities []CapabilityID     `json:"requiredCapabilities,omitempty"`
	OptionalCapabilities []CapabilityID     `json:"optionalCapabilities,omitempty"`
	Compatible           bool               `json:"compatible"`
	Reason               string             `json:"reason,omitempty"`
}

type GeneratedExport struct {
	Target      string      `json:"target"`
	Path        string      `json:"path"`
	Fingerprint Fingerprint `json:"fingerprint"`
}

type ProfilesLock struct {
	SchemaVersion string            `json:"schemaVersion"`
	Profiles      []LockedProfile   `json:"profiles"`
	Exports       []GeneratedExport `json:"exports,omitempty"`
}

type ProjectConfig struct {
	APIVersion string          `json:"apiVersion"`
	Project    ProjectOptions  `json:"project"`
	Components *ComponentRules `json:"components,omitempty"`
	Check      *CheckOptions   `json:"check,omitempty"`
}

type ProjectOptions struct {
	DefaultEnvironment EnvironmentID `json:"defaultEnvironment"`
}

type ComponentRules struct {
	Include []string `json:"include,omitempty"`
	Exclude []string `json:"exclude,omitempty"`
}

type CheckOptions struct {
	FailOn []string `json:"failOn,omitempty"`
}

type OverrideFile struct {
	APIVersion string     `json:"apiVersion"`
	Overrides  []Override `json:"overrides"`
}

type Override struct {
	Capability  CapabilityID    `json:"capability"`
	Component   string          `json:"component"`
	Environment EnvironmentID   `json:"environment"`
	Resolution  ResolvedCommand `json:"resolution"`
}
