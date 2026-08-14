package check

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ygmrs/skillwire/internal/discovery"
	"github.com/ygmrs/skillwire/internal/domain"
	"github.com/ygmrs/skillwire/internal/profile"
	"github.com/ygmrs/skillwire/internal/render"
	"github.com/ygmrs/skillwire/internal/state"
)

type Kind string

const (
	KindStale              Kind = "stale"
	KindRepositoryEvidence Kind = "repository-evidence-changed"
	KindInvalidProfile     Kind = "invalid-profile"
	KindOutdatedExport     Kind = "outdated-export"
)

type Item struct {
	Kind    Kind   `json:"kind"`
	Key     string `json:"key"`
	Message string `json:"message"`
}
type Report struct {
	Items    []Item `json:"items"`
	Executed bool   `json:"executed"`
}

func (r Report) Has(kind Kind) bool {
	for _, i := range r.Items {
		if i.Kind == kind {
			return true
		}
	}
	return false
}
func (r Report) Empty() bool { return len(r.Items) == 0 }

func Static(root string, analysis discovery.Analysis, current domain.CapabilitiesLock, stored domain.CapabilitiesLock, profiles domain.ProfilesLock) Report {
	report := Report{Executed: false}
	if current.RepositoryFingerprint.Value != stored.RepositoryFingerprint.Value {
		report.Items = append(report.Items, Item{Kind: KindRepositoryEvidence, Key: "repository", Message: "repository evidence fingerprint changed"})
	}
	oldIndex := index(stored.Capabilities)
	newIndex := index(current.Capabilities)
	keys := make([]string, 0, len(oldIndex)+len(newIndex))
	seen := map[string]bool{}
	for k := range oldIndex {
		seen[k] = true
		keys = append(keys, k)
	}
	for k := range newIndex {
		if !seen[k] {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		old, okOld := oldIndex[k]
		now, okNew := newIndex[k]
		switch {
		case !okOld:
			report.Items = append(report.Items, Item{Kind: KindStale, Key: k, Message: "new capability tuple discovered; refresh the lock"})
		case !okNew:
			report.Items = append(report.Items, Item{Kind: KindStale, Key: k, Message: "capability tuple no longer exists; refresh the lock"})
		case capabilitySignature(old) != capabilitySignature(now):
			report.Items = append(report.Items, Item{Kind: KindStale, Key: k, Message: describeChange(old, now)})
		}
	}
	_, issues := profile.ValidateLocked(root, profiles.Profiles)
	for _, issue := range issues {
		report.Items = append(report.Items, Item{Kind: KindInvalidProfile, Key: "profile", Message: issue})
	}
	for _, e := range profiles.Exports {
		target := render.Target(e.Target)
		data, err := render.Render(target, stored)
		if err != nil {
			report.Items = append(report.Items, Item{Kind: KindOutdatedExport, Key: e.Path, Message: err.Error()})
			continue
		}
		expected := render.Fingerprint(data)
		path := e.Path
		if !filepath.IsAbs(path) {
			path = filepath.Join(root, filepath.FromSlash(path))
		}
		actualData, err := os.ReadFile(path)
		if err != nil {
			report.Items = append(report.Items, Item{Kind: KindOutdatedExport, Key: e.Path, Message: "generated export missing"})
			continue
		}
		actualPayload := actualData
		if render.UsesManagedBlock(target) {
			if managed, ok := render.ExtractManagedDocument(actualData); ok {
				actualPayload = managed
			}
		}
		actual := render.Fingerprint(actualPayload)
		if actual.Value != expected.Value || actual.Value != e.Fingerprint.Value {
			report.Items = append(report.Items, Item{Kind: KindOutdatedExport, Key: e.Path, Message: "generated export no longer matches the locked capability state"})
		}
	}
	return report
}

func ShouldFail(report Report, cfg domain.ProjectConfig) bool {
	failOn := map[string]bool{}
	if cfg.Check != nil {
		for _, v := range cfg.Check.FailOn {
			failOn[v] = true
		}
	}
	if len(failOn) == 0 {
		failOn[string(KindStale)] = true
		failOn[string(KindInvalidProfile)] = true
		failOn[string(KindOutdatedExport)] = true
	}
	for _, i := range report.Items {
		if failOn[string(i.Kind)] {
			return true
		}
	}
	return false
}
func key(c domain.RepositoryCapability) string {
	return string(c.Metadata.ID) + "/" + c.Metadata.Component + "/" + string(c.Metadata.Environment)
}
func index(caps []domain.RepositoryCapability) map[string]domain.RepositoryCapability {
	m := map[string]domain.RepositoryCapability{}
	for _, c := range caps {
		m[key(c)] = c
	}
	return m
}
func capabilitySignature(c domain.RepositoryCapability) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s|%s|", c.Resolution.Status, c.Resolution.Authority)
	if c.Resolution.Status == domain.ResolutionAmbiguous {
		fmt.Fprintf(&b, "%s|", c.Resolution.Reason)
	}
	if c.Resolution.Selected != nil {
		fmt.Fprintf(&b, "%s|%s", c.Resolution.Selected.WorkingDirectory, strings.Join(c.Resolution.Selected.Command.Vector(), "\x00"))
	}
	ev := append([]domain.Evidence(nil), c.Provenance.Sources...)
	sort.Slice(ev, func(i, j int) bool { return ev[i].Path < ev[j].Path })
	for _, e := range ev {
		fmt.Fprintf(&b, "|%s=%s", e.Path, e.Fingerprint.Value)
	}
	return b.String()
}
func describeChange(old, now domain.RepositoryCapability) string {
	if old.Resolution.Status != now.Resolution.Status {
		return fmt.Sprintf("resolution status changed: %s -> %s", old.Resolution.Status, now.Resolution.Status)
	}
	if old.Resolution.Selected != nil && now.Resolution.Selected != nil {
		a := strings.Join(old.Resolution.Selected.Command.Vector(), " ")
		b := strings.Join(now.Resolution.Selected.Command.Vector(), " ")
		if a != b || old.Resolution.Selected.WorkingDirectory != now.Resolution.Selected.WorkingDirectory {
			return fmt.Sprintf("resolution changed: %q -> %q", a, b)
		}
	}
	return "capability evidence or authority changed"
}

func CurrentLock(analysis discovery.Analysis, store state.Store) (domain.CapabilitiesLock, error) {
	overrides, err := store.LoadOverrides()
	if err != nil {
		return domain.CapabilitiesLock{}, err
	}
	return state.BuildLock(analysis, overrides, nil), nil
}
