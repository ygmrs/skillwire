package state

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ygmrs/skillwire/internal/capability"
	"github.com/ygmrs/skillwire/internal/codec"
	"github.com/ygmrs/skillwire/internal/configio"
	"github.com/ygmrs/skillwire/internal/discovery"
	"github.com/ygmrs/skillwire/internal/domain"
	"github.com/ygmrs/skillwire/internal/project"
)

type Store struct {
	Root   string
	Layout project.Layout
}

func New(root string) Store { return Store{Root: root, Layout: project.NewLayout(root)} }

func (s Store) LoadConfig() (domain.ProjectConfig, error) {
	cfg, err := configio.ReadProjectConfig(s.Layout.Config)
	if os.IsNotExist(err) {
		return DefaultConfig(), nil
	}
	return cfg, err
}
func (s Store) LoadOverrides() ([]domain.Override, error) {
	f, err := configio.ReadOverrides(s.Layout.Overrides)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return f.Overrides, nil
}
func (s Store) LoadLock() (domain.CapabilitiesLock, error) {
	data, err := os.ReadFile(s.Layout.CapabilitiesLock)
	if err != nil {
		return domain.CapabilitiesLock{}, err
	}
	var lock domain.CapabilitiesLock
	if err := codec.DecodeStrict(bytes.NewReader(data), &lock); err != nil {
		return lock, err
	}
	return lock, lock.Validate()
}
func (s Store) LoadProfiles() (domain.ProfilesLock, error) {
	data, err := os.ReadFile(s.Layout.ProfilesLock)
	if os.IsNotExist(err) {
		return domain.ProfilesLock{SchemaVersion: domain.ProfilesSchemaV1}, nil
	}
	if err != nil {
		return domain.ProfilesLock{}, err
	}
	var lock domain.ProfilesLock
	if err := codec.DecodeStrict(bytes.NewReader(data), &lock); err != nil {
		return lock, err
	}
	return lock, lock.Validate()
}

func DefaultConfig() domain.ProjectConfig {
	return domain.ProjectConfig{APIVersion: domain.APIVersionV1, Project: domain.ProjectOptions{DefaultEnvironment: domain.EnvironmentLocal}, Check: &domain.CheckOptions{FailOn: []string{"stale", "invalid-profile", "outdated-export"}}}
}

func (s Store) Initialize(analysis discovery.Analysis) (domain.CapabilitiesLock, error) {
	if _, err := os.Stat(s.Layout.Directory); err == nil {
		return domain.CapabilitiesLock{}, fmt.Errorf("%s already exists; use skillwire refresh", s.Layout.Directory)
	}
	if err := os.MkdirAll(s.Layout.Runs, 0o755); err != nil {
		return domain.CapabilitiesLock{}, err
	}
	if err := os.MkdirAll(s.Layout.Cache, 0o755); err != nil {
		return domain.CapabilitiesLock{}, err
	}
	if err := configio.WriteProjectConfig(s.Layout.Config, DefaultConfig()); err != nil {
		return domain.CapabilitiesLock{}, err
	}
	if err := configio.WriteOverrides(s.Layout.Overrides, domain.OverrideFile{APIVersion: domain.APIVersionV1, Overrides: []domain.Override{}}); err != nil {
		return domain.CapabilitiesLock{}, err
	}
	profiles := domain.ProfilesLock{SchemaVersion: domain.ProfilesSchemaV1, Profiles: []domain.LockedProfile{}}
	if err := writeJSON(s.Layout.ProfilesLock, profiles); err != nil {
		return domain.CapabilitiesLock{}, err
	}
	_ = os.WriteFile(filepath.Join(s.Layout.Directory, ".gitignore"), []byte("runs/\ncache/\n"), 0o644)
	lock := BuildLock(analysis, nil, nil)
	return lock, s.WriteLock(lock)
}

func (s Store) Refresh(analysis discovery.Analysis) (domain.CapabilitiesLock, error) {
	overrides, err := s.LoadOverrides()
	if err != nil {
		return domain.CapabilitiesLock{}, err
	}
	var previous *domain.CapabilitiesLock
	if old, err := s.LoadLock(); err == nil {
		previous = &old
	}
	lock := BuildLock(analysis, overrides, previous)
	return lock, s.WriteLock(lock)
}
func (s Store) WriteLock(lock domain.CapabilitiesLock) error {
	if err := lock.Validate(); err != nil {
		return err
	}
	return writeJSON(s.Layout.CapabilitiesLock, lock)
}
func (s Store) WriteOverrides(overrides []domain.Override) error {
	sort.Slice(overrides, func(i, j int) bool {
		if overrides[i].Capability != overrides[j].Capability {
			return overrides[i].Capability < overrides[j].Capability
		}
		if overrides[i].Component != overrides[j].Component {
			return overrides[i].Component < overrides[j].Component
		}
		return overrides[i].Environment < overrides[j].Environment
	})
	return configio.WriteOverrides(s.Layout.Overrides, domain.OverrideFile{APIVersion: domain.APIVersionV1, Overrides: overrides})
}
func (s Store) WriteProfiles(lock domain.ProfilesLock) error {
	if err := lock.Validate(); err != nil {
		return err
	}
	sort.Slice(lock.Profiles, func(i, j int) bool {
		if lock.Profiles[i].Name != lock.Profiles[j].Name {
			return lock.Profiles[i].Name < lock.Profiles[j].Name
		}
		return lock.Profiles[i].Target.SkillName < lock.Profiles[j].Target.SkillName
	})
	sort.Slice(lock.Exports, func(i, j int) bool {
		if lock.Exports[i].Target != lock.Exports[j].Target {
			return lock.Exports[i].Target < lock.Exports[j].Target
		}
		return lock.Exports[i].Path < lock.Exports[j].Path
	})
	return writeJSON(s.Layout.ProfilesLock, lock)
}

func BuildLock(analysis discovery.Analysis, overrides []domain.Override, previous *domain.CapabilitiesLock) domain.CapabilitiesLock {
	resolver := capability.NewResolver(overrides)
	full := resolver.ResolveAll(analysis)
	if previous != nil {
		preserveVerification(full, previous.Capabilities)
	}

	// Persist only actionable or review-relevant tuples. Unsupported tuples are
	// deterministically derivable from current repository evidence and made the
	// previous lock grow by megabytes in large monorepos. Candidate lists are
	// also explanation-only data; the selected command and provenance already
	// encode the committed resolution decision. `skillwire explain` recomputes
	// detailed candidates live when needed.
	caps := make([]domain.RepositoryCapability, 0, len(full))
	for _, c := range full {
		if c.Resolution.Status == domain.ResolutionUnsupported {
			continue
		}
		if c.Resolution.Status == domain.ResolutionResolved {
			c.Resolution.Candidates = nil
		}
		caps = append(caps, c)
	}
	return domain.CapabilitiesLock{SchemaVersion: domain.CapabilitiesSchemaV1, RepositoryFingerprint: analysis.Repository.Fingerprint, Capabilities: caps}
}

func preserveVerification(current []domain.RepositoryCapability, old []domain.RepositoryCapability) {
	index := map[string]domain.RepositoryCapability{}
	for _, c := range old {
		index[key(c)] = c
	}
	for i := range current {
		prev, ok := index[key(current[i])]
		if !ok {
			continue
		}
		if SameResolutionAndEvidence(current[i], prev) {
			current[i].Verification = prev.Verification
		} else if prev.Verification.Status != domain.VerificationUnverified {
			v := prev.Verification
			v.Status = domain.VerificationStale
			v.Reason = "repository evidence or resolution changed"
			current[i].Verification = v
		}
	}
}
func key(c domain.RepositoryCapability) string {
	return string(c.Metadata.ID) + "\x00" + c.Metadata.Component + "\x00" + string(c.Metadata.Environment)
}

// SameResolutionAndEvidence reports whether two capability records describe the
// same executable resolution and supporting repository evidence. Verification
// metadata is intentionally excluded.
func SameResolutionAndEvidence(a, b domain.RepositoryCapability) bool {
	if a.Resolution.Status != b.Resolution.Status || a.Resolution.Authority != b.Resolution.Authority {
		return false
	}
	if !sameSelected(a.Resolution.Selected, b.Resolution.Selected) {
		return false
	}
	return evidenceSignature(a.Provenance.Sources) == evidenceSignature(b.Provenance.Sources)
}
func sameSelected(a, b *domain.ResolvedCommand) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.WorkingDirectory == b.WorkingDirectory && strings.Join(a.Command.Vector(), "\x00") == strings.Join(b.Command.Vector(), "\x00")
}
func evidenceSignature(e []domain.Evidence) string {
	parts := make([]string, 0, len(e))
	for _, x := range e {
		parts = append(parts, x.Path+"="+x.Fingerprint.Value)
	}
	sort.Strings(parts)
	return strings.Join(parts, "|")
}
func writeJSON(path string, v any) error {
	data, err := codec.MarshalIndent(v)
	if err != nil {
		return err
	}
	if len(data) == 0 || data[len(data)-1] != '\n' {
		data = append(data, '\n')
	}
	return os.WriteFile(path, data, 0o644)
}
