package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// capabilities.lock.json uses a normalized wire representation rather than
// repeating the full RepositoryCapability contract for every tuple. The rich
// in-memory model is reconstructed on load. This keeps committed lock diffs
// reviewable in large monorepos while individual capability JSON remains the
// full public contract.
type capabilitiesLockWire struct {
	SchemaVersion         string                             `json:"schemaVersion"`
	RepositoryFingerprint Fingerprint                        `json:"repositoryFingerprint"`
	Evidence              map[string]Fingerprint             `json:"evidence,omitempty"`
	Capabilities          map[string]capabilityLockComponent `json:"capabilities"`
}

type capabilityLockComponent struct {
	WorkingDirectory string                `json:"workingDirectory,omitempty"`
	Sources          []string              `json:"sources,omitempty"`
	Entries          []capabilityLockEntry `json:"entries"`
}

type capabilityLockEntry struct {
	ID                  CapabilityID               `json:"id"`
	Environment         EnvironmentID              `json:"environment,omitempty"`
	Inputs              map[string]CapabilityInput `json:"inputs,omitempty"`
	Status              ResolutionStatus           `json:"status,omitempty"`
	Selected            *compactResolvedCommand    `json:"selected,omitempty"`
	Authority           Authority                  `json:"authority,omitempty"`
	ProvenanceAuthority Authority                  `json:"provenanceAuthority,omitempty"`
	Reason              string                     `json:"reason,omitempty"`
	Sources             []string                   `json:"sources,omitempty"`
	Candidates          []capabilityLockCandidate  `json:"candidates,omitempty"`
	Verification        *VerificationRecord        `json:"verification,omitempty"`
}

type compactResolvedCommand struct {
	WorkingDirectory string  `json:"workingDirectory,omitempty"`
	Command          Command `json:"command"`
}

type capabilityLockCandidate struct {
	Resolution compactResolvedCommand `json:"resolution"`
	Authority  Authority              `json:"authority"`
}

// MarshalJSON emits a deterministic compact lock without mutating the
// in-memory capability slice. encoding/json sorts map keys, and entries within
// each component are explicitly sorted by capability ID then environment.
func (l CapabilitiesLock) MarshalJSON() ([]byte, error) {
	wire := capabilitiesLockWire{
		SchemaVersion:         l.SchemaVersion,
		RepositoryFingerprint: l.RepositoryFingerprint,
		Evidence:              map[string]Fingerprint{},
		Capabilities:          map[string]capabilityLockComponent{},
	}
	canonical := append([]RepositoryCapability(nil), l.Capabilities...)
	sort.SliceStable(canonical, func(i, j int) bool {
		a, b := canonical[i].Metadata, canonical[j].Metadata
		if a.Component != b.Component {
			return a.Component < b.Component
		}
		if a.ID != b.ID {
			return a.ID < b.ID
		}
		return a.Environment < b.Environment
	})

	grouped := map[string][]RepositoryCapability{}
	for _, c := range canonical {
		grouped[c.Metadata.Component] = append(grouped[c.Metadata.Component], c)
	}
	components := make([]string, 0, len(grouped))
	for component := range grouped {
		components = append(components, component)
	}
	sort.Strings(components)

	for _, componentName := range components {
		caps := grouped[componentName]
		bucket := capabilityLockComponent{
			WorkingDirectory: commonWorkingDirectory(caps),
			Sources:          commonSourcePaths(caps),
		}
		for _, sourcePath := range bucket.Sources {
			for _, c := range caps {
				for _, source := range c.Provenance.Sources {
					if source.Path == sourcePath {
						wire.Evidence[source.Path] = source.Fingerprint
						break
					}
				}
			}
		}

		for _, c := range caps {
			entry := capabilityLockEntry{
				ID:        c.Metadata.ID,
				Inputs:    c.Inputs,
				Selected:  compactResolved(c.Resolution.Selected, bucket.WorkingDirectory),
				Authority: c.Resolution.Authority,
			}
			if c.Provenance.Authority != c.Resolution.Authority {
				entry.ProvenanceAuthority = c.Provenance.Authority
			}
			if c.Metadata.Environment != EnvironmentLocal {
				entry.Environment = c.Metadata.Environment
			}
			if c.Resolution.Status != ResolutionResolved {
				entry.Status = c.Resolution.Status
				entry.Reason = c.Resolution.Reason
			}

			paths := sourcePaths(c.Provenance.Sources)
			if !equalStrings(paths, bucket.Sources) {
				entry.Sources = paths
			}
			for _, source := range c.Provenance.Sources {
				wire.Evidence[source.Path] = source.Fingerprint
			}

			if c.Resolution.Status == ResolutionAmbiguous {
				for _, candidate := range c.Resolution.Candidates {
					entry.Candidates = append(entry.Candidates, capabilityLockCandidate{
						Resolution: compactResolvedValue(candidate.Resolution, ""),
						Authority:  candidate.Authority,
					})
				}
				sort.SliceStable(entry.Candidates, func(i, j int) bool {
					a, b := entry.Candidates[i], entry.Candidates[j]
					if a.Authority != b.Authority {
						return a.Authority < b.Authority
					}
					av := strings.Join(a.Resolution.Command.Vector(), "\x00")
					bv := strings.Join(b.Resolution.Command.Vector(), "\x00")
					if av != bv {
						return av < bv
					}
					return a.Resolution.WorkingDirectory < b.Resolution.WorkingDirectory
				})
			}
			if verificationNeedsPersistence(c.Verification) {
				v := c.Verification
				entry.Verification = &v
			}
			bucket.Entries = append(bucket.Entries, entry)
		}
		wire.Capabilities[componentName] = bucket
	}
	if len(wire.Evidence) == 0 {
		wire.Evidence = nil
	}
	return json.Marshal(wire)
}

// UnmarshalJSON accepts the compact lock representation and legacy array-form
// locks produced by earlier SkillWire builds. Legacy support allows an explicit
// refresh to migrate an existing checkout without silently discarding state.
func (l *CapabilitiesLock) UnmarshalJSON(data []byte) error {
	var probe struct {
		Capabilities json.RawMessage `json:"capabilities"`
	}
	if err := json.Unmarshal(data, &probe); err != nil {
		return err
	}
	trimmed := bytes.TrimSpace(probe.Capabilities)
	if len(trimmed) > 0 && trimmed[0] == '[' {
		type legacy CapabilitiesLock
		var old legacy
		dec := json.NewDecoder(bytes.NewReader(data))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&old); err != nil {
			return err
		}
		*l = CapabilitiesLock(old)
		return nil
	}

	var wire capabilitiesLockWire
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&wire); err != nil {
		return err
	}
	result := CapabilitiesLock{SchemaVersion: wire.SchemaVersion, RepositoryFingerprint: wire.RepositoryFingerprint}
	components := make([]string, 0, len(wire.Capabilities))
	for component := range wire.Capabilities {
		components = append(components, component)
	}
	sort.Strings(components)
	for _, component := range components {
		bucket := wire.Capabilities[component]
		entries := append([]capabilityLockEntry(nil), bucket.Entries...)
		sort.SliceStable(entries, func(i, j int) bool {
			if entries[i].ID != entries[j].ID {
				return entries[i].ID < entries[j].ID
			}
			return normalizedLockEnvironment(entries[i].Environment) < normalizedLockEnvironment(entries[j].Environment)
		})
		for _, entry := range entries {
			env := normalizedLockEnvironment(entry.Environment)
			status := entry.Status
			if status == "" {
				status = ResolutionResolved
			}
			provenanceAuthority := entry.ProvenanceAuthority
			if provenanceAuthority == "" {
				provenanceAuthority = entry.Authority
			}
			if provenanceAuthority == "" && len(entry.Candidates) > 0 {
				// Compatibility with early compact pre-release locks: ambiguous
				// candidates share the top authority selected by the resolver.
				provenanceAuthority = entry.Candidates[0].Authority
			}
			capability := RepositoryCapability{
				APIVersion:   APIVersionV1,
				Kind:         KindRepositoryCapability,
				Metadata:     CapabilityMetadata{ID: entry.ID, Component: component, Environment: env},
				Inputs:       entry.Inputs,
				Resolution:   Resolution{Status: status, Selected: expandResolved(entry.Selected, bucket.WorkingDirectory), Authority: entry.Authority, Reason: entry.Reason},
				Provenance:   Provenance{Authority: provenanceAuthority},
				Effects:      lockDefaultEffects(entry.ID),
				Execution:    ExecutionPolicy{Mode: ExecutionApprovalRequired, Backend: "local", TimeoutSeconds: 120},
				Verification: VerificationRecord{Status: VerificationUnverified},
			}
			paths := entry.Sources
			if len(paths) == 0 {
				paths = bucket.Sources
			}
			for _, path := range paths {
				fp, ok := wire.Evidence[path]
				if !ok {
					return fmt.Errorf("capability %s/%s/%s references missing evidence %q", entry.ID, component, env, path)
				}
				capability.Provenance.Sources = append(capability.Provenance.Sources, Evidence{Path: path, Fingerprint: fp})
			}
			if status == ResolutionAmbiguous {
				for _, candidate := range entry.Candidates {
					capability.Resolution.Candidates = append(capability.Resolution.Candidates, Candidate{
						Resolution: expandResolvedValue(candidate.Resolution, ""),
						Authority:  candidate.Authority,
						Reason:     "persisted ambiguous candidate",
					})
				}
			}
			if entry.Verification != nil {
				capability.Verification = *entry.Verification
			}
			result.Capabilities = append(result.Capabilities, capability)
		}
	}
	*l = result
	return nil
}

func commonWorkingDirectory(caps []RepositoryCapability) string {
	var common string
	for i, c := range caps {
		if c.Resolution.Selected == nil {
			return ""
		}
		wd := c.Resolution.Selected.WorkingDirectory
		if i == 0 {
			common = wd
			continue
		}
		if wd != common {
			return ""
		}
	}
	return common
}

func sourcePaths(sources []Evidence) []string {
	paths := make([]string, 0, len(sources))
	for _, source := range sources {
		paths = append(paths, source.Path)
	}
	sort.Strings(paths)
	return paths
}

func commonSourcePaths(caps []RepositoryCapability) []string {
	if len(caps) == 0 {
		return nil
	}
	common := sourcePaths(caps[0].Provenance.Sources)
	if len(common) == 0 {
		return nil
	}
	for _, c := range caps[1:] {
		if !equalStrings(common, sourcePaths(c.Provenance.Sources)) {
			return nil
		}
	}
	return common
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func compactResolved(in *ResolvedCommand, defaultWorkingDirectory string) *compactResolvedCommand {
	if in == nil {
		return nil
	}
	v := compactResolvedValue(*in, defaultWorkingDirectory)
	return &v
}

func compactResolvedValue(in ResolvedCommand, defaultWorkingDirectory string) compactResolvedCommand {
	wd := in.WorkingDirectory
	if wd == defaultWorkingDirectory {
		wd = ""
	}
	return compactResolvedCommand{
		WorkingDirectory: wd,
		Command: Command{
			Executable: in.Command.Executable,
			Arguments:  append([]string(nil), in.Command.Arguments...),
		},
	}
}

func expandResolved(in *compactResolvedCommand, defaultWorkingDirectory string) *ResolvedCommand {
	if in == nil {
		return nil
	}
	v := expandResolvedValue(*in, defaultWorkingDirectory)
	return &v
}

func expandResolvedValue(in compactResolvedCommand, defaultWorkingDirectory string) ResolvedCommand {
	wd := in.WorkingDirectory
	if wd == "" {
		wd = defaultWorkingDirectory
	}
	return ResolvedCommand{
		WorkingDirectory: wd,
		Command: Command{
			Executable: in.Command.Executable,
			Arguments:  append([]string(nil), in.Command.Arguments...),
		},
	}
}

func normalizedLockEnvironment(env EnvironmentID) EnvironmentID {
	if env == "" {
		return EnvironmentLocal
	}
	return env
}

func cloneResolvedCommand(in *ResolvedCommand) *ResolvedCommand {
	if in == nil {
		return nil
	}
	copy := *in
	copy.Command.Arguments = append([]string(nil), in.Command.Arguments...)
	return &copy
}

func verificationNeedsPersistence(v VerificationRecord) bool {
	return v.Status != "" && v.Status != VerificationUnverified || v.RepositoryCommit != "" || v.RepositoryFingerprint != nil || v.VerifiedAt != nil || v.Backend != "" || v.ExitCode != nil || v.DurationMilliseconds != 0 || v.Reason != ""
}

func lockDefaultEffects(id CapabilityID) DeclaredEffects {
	e := DeclaredEffects{Filesystem: FilesystemEffects{Read: []string{"."}}, Network: NetworkEffects{Access: false}, SpawnProcesses: true}
	switch id {
	case CapabilityDepsInstall:
		e.Filesystem.Write = []string{"dependency directories", "package-manager caches", "lockfiles (tool-dependent)"}
		e.Network.Access = true
	case CapabilityTestAll, CapabilityTestFocused:
		e.Filesystem.Write = []string{"test caches", "coverage output (tool-dependent)"}
	case CapabilityLint, CapabilityTypecheck:
		e.Filesystem.Write = []string{"tool caches (tool-dependent)"}
	case CapabilityBuild:
		e.Filesystem.Write = []string{"build artifacts"}
	}
	return e
}
