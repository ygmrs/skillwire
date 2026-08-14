package capability

import (
	"fmt"
	"sort"
	"strings"

	"github.com/ygmrs/skillwire/internal/discovery"
	"github.com/ygmrs/skillwire/internal/domain"
)

type Resolver struct{ Overrides []domain.Override }

func NewResolver(overrides []domain.Override) Resolver { return Resolver{Overrides: overrides} }

func (r Resolver) Resolve(analysis discovery.Analysis, id domain.CapabilityID, component string, env domain.EnvironmentID) domain.RepositoryCapability {
	return r.resolve(analysis, id, component, env, false)
}

// ResolveDetailed returns the same resolution decision as Resolve, but also
// includes cross-component candidates for interactive explanation. Detailed
// candidates are intentionally transient: persisted lock files use Resolve so
// they do not duplicate unrelated component evidence for every capability.
func (r Resolver) ResolveDetailed(analysis discovery.Analysis, id domain.CapabilityID, component string, env domain.EnvironmentID) domain.RepositoryCapability {
	return r.resolve(analysis, id, component, env, true)
}

func (r Resolver) resolve(analysis discovery.Analysis, id domain.CapabilityID, component string, env domain.EnvironmentID, includeCrossComponent bool) domain.RepositoryCapability {
	meta := domain.CapabilityMetadata{ID: id, Component: component, Environment: env}
	base := domain.RepositoryCapability{APIVersion: domain.APIVersionV1, Kind: domain.KindRepositoryCapability, Metadata: meta, Effects: emptyEffects(), Execution: domain.ExecutionPolicy{Mode: domain.ExecutionResolveOnly}, Verification: domain.VerificationRecord{Status: domain.VerificationUnverified}}
	if override, ok := r.findOverride(id, component, env); ok {
		base.Resolution = domain.Resolution{Status: domain.ResolutionResolved, Selected: &override.Resolution, Authority: domain.AuthorityExplicitOverride, Reason: "explicit project override"}
		base.Provenance = domain.Provenance{Authority: domain.AuthorityExplicitOverride}
		base.Effects = defaultEffects(id)
		base.Execution = defaultExecution(id)
		return base
	}
	var candidates []discovery.Candidate
	var explainCandidates []discovery.Candidate
	for _, c := range analysis.Candidates {
		if c.Capability != id || c.Environment != env {
			continue
		}
		if c.Component == component {
			candidates = append(candidates, c)
			explainCandidates = append(explainCandidates, c)
		} else if includeCrossComponent {
			explainCandidates = append(explainCandidates, c)
		}
	}
	if len(candidates) == 0 {
		base.Resolution = domain.Resolution{Status: domain.ResolutionUnsupported, Reason: "no repository evidence resolved this capability for the requested component and environment"}
		base.Provenance = domain.Provenance{Authority: domain.AuthorityHeuristic}
		return base
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return authorityRank(candidates[i].Authority) < authorityRank(candidates[j].Authority)
	})
	bestRank := authorityRank(candidates[0].Authority)
	var best []discovery.Candidate
	for _, c := range candidates {
		if authorityRank(c.Authority) == bestRank {
			best = append(best, c)
		}
	}
	best = dedupe(best)
	if len(best) > 1 {
		base.Resolution = domain.Resolution{Status: domain.ResolutionAmbiguous, Reason: fmt.Sprintf("%d equally authoritative candidates remain", len(best)), Candidates: toDomainCandidates(explainCandidates, nil, component)}
		base.Provenance = domain.Provenance{Authority: best[0].Authority, Sources: mergeEvidence(best)}
		base.Effects = best[0].Effects
		base.Execution = best[0].Execution
		return base
	}
	selected := best[0]
	base.Inputs = selected.Inputs
	base.Resolution = domain.Resolution{Status: domain.ResolutionResolved, Selected: &selected.Resolution, Authority: selected.Authority, Reason: selected.Reason, Candidates: toDomainCandidates(explainCandidates, &selected, component)}
	base.Provenance = domain.Provenance{Authority: selected.Authority, Sources: selected.Evidence}
	base.Effects = selected.Effects
	base.Execution = selected.Execution
	return base
}

func (r Resolver) ResolveAll(analysis discovery.Analysis) []domain.RepositoryCapability {
	var out []domain.RepositoryCapability
	for _, c := range analysis.Components {
		for _, env := range []domain.EnvironmentID{domain.EnvironmentLocal, domain.EnvironmentCI} {
			for _, id := range domain.AllCapabilities() {
				out = append(out, r.Resolve(analysis, id, c.Domain.ID, env))
			}
		}
	}
	return out
}

func (r Resolver) findOverride(id domain.CapabilityID, component string, env domain.EnvironmentID) (domain.Override, bool) {
	for _, o := range r.Overrides {
		if o.Capability == id && o.Component == component && o.Environment == env {
			return o, true
		}
	}
	return domain.Override{}, false
}
func authorityRank(a domain.Authority) int {
	switch a {
	case domain.AuthorityExplicitOverride:
		return 0
	case domain.AuthorityActiveCIWorkflow:
		return 1
	case domain.AuthorityTaskRunner:
		return 2
	case domain.AuthorityPackageScript:
		return 3
	case domain.AuthorityBuildConfig:
		return 4
	case domain.AuthorityDocumentation:
		return 5
	case domain.AuthorityConvention:
		return 6
	default:
		return 7
	}
}
func dedupe(in []discovery.Candidate) []discovery.Candidate {
	seen := map[string]bool{}
	var out []discovery.Candidate
	for _, c := range in {
		k := c.Resolution.WorkingDirectory + "\x00" + strings.Join(c.Resolution.Command.Vector(), "\x00")
		if !seen[k] {
			seen[k] = true
			out = append(out, c)
		}
	}
	return out
}
func toDomainCandidates(in []discovery.Candidate, selected *discovery.Candidate, requestedComponent string) []domain.Candidate {
	var out []domain.Candidate
	for _, c := range in {
		accepted := false
		reason := c.Reason
		if c.Component != requestedComponent {
			reason = fmt.Sprintf("rejected: belongs to component %s, not requested component %s", c.Component, requestedComponent)
		} else if selected != nil {
			accepted = sameCandidate(c, *selected)
			if !accepted {
				reason = rejectionReason(c, *selected)
			}
		}
		out = append(out, domain.Candidate{Resolution: c.Resolution, Authority: c.Authority, Evidence: c.Evidence, Accepted: accepted, Reason: reason})
	}
	return out
}

func sameCandidate(a, b discovery.Candidate) bool {
	return a.Authority == b.Authority && a.Resolution.WorkingDirectory == b.Resolution.WorkingDirectory && strings.Join(a.Resolution.Command.Vector(), "\x00") == strings.Join(b.Resolution.Command.Vector(), "\x00")
}
func rejectionReason(c, selected discovery.Candidate) string {
	if authorityRank(c.Authority) > authorityRank(selected.Authority) {
		return fmt.Sprintf("rejected: lower authority (%s) than selected %s", c.Authority, selected.Authority)
	}
	return "rejected: alternative candidate at the same authority"
}
func mergeEvidence(in []discovery.Candidate) []domain.Evidence {
	seen := map[string]bool{}
	var out []domain.Evidence
	for _, c := range in {
		for _, e := range c.Evidence {
			if !seen[e.Path] {
				seen[e.Path] = true
				out = append(out, e)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}
func emptyEffects() domain.DeclaredEffects {
	return domain.DeclaredEffects{Filesystem: domain.FilesystemEffects{}, Network: domain.NetworkEffects{}}
}
func defaultEffects(id domain.CapabilityID) domain.DeclaredEffects {
	e := emptyEffects()
	e.Filesystem.Read = []string{"."}
	e.SpawnProcesses = true
	if id == domain.CapabilityDepsInstall {
		e.Network.Access = true
		e.Filesystem.Write = []string{"dependency directories", "package-manager caches", "lockfiles (tool-dependent)"}
	}
	return e
}
func defaultExecution(id domain.CapabilityID) domain.ExecutionPolicy {
	return domain.ExecutionPolicy{Mode: domain.ExecutionApprovalRequired, Backend: "local", TimeoutSeconds: 120}
}
