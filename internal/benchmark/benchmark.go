package benchmark

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ygmrs/skillwire/internal/capability"
	"github.com/ygmrs/skillwire/internal/discovery"
	"github.com/ygmrs/skillwire/internal/domain"
	"github.com/ygmrs/skillwire/internal/execution"
)

type Manifest struct {
	Repositories []RepositorySpec `json:"repositories"`
}
type RepositorySpec struct {
	Name         string        `json:"name"`
	URL          string        `json:"url"`
	Commit       string        `json:"commit"`
	Path         string        `json:"path,omitempty"`
	Expectations []Expectation `json:"expectations,omitempty"`
}
type Expectation struct {
	Capability  domain.CapabilityID     `json:"capability"`
	Component   string                  `json:"component"`
	Environment domain.EnvironmentID    `json:"environment"`
	Status      domain.ResolutionStatus `json:"status"`
	Command     []string                `json:"command,omitempty"`
}

type Options struct {
	ReposDir     string
	Execute      bool
	AllowInstall bool
	AllowCI      bool
}

// PrepareRepositories checks out every manifest repository at its exact pinned
// commit into reposDir. It refuses to overwrite existing paths so benchmark
// preparation cannot destroy local work.
func PrepareRepositories(ctx context.Context, m Manifest, reposDir string) error {
	if err := ValidateManifest(m); err != nil {
		return err
	}
	if strings.TrimSpace(reposDir) == "" {
		return fmt.Errorf("benchmark repository directory is required")
	}
	if _, err := exec.LookPath("git"); err != nil {
		return fmt.Errorf("git is required to prepare benchmark repositories: %w", err)
	}
	if err := os.MkdirAll(reposDir, 0o755); err != nil {
		return err
	}
	for _, spec := range m.Repositories {
		if spec.Path != "" {
			return fmt.Errorf("repository %q sets an explicit path; --prepare only supports repos-dir managed checkouts", spec.Name)
		}
		target := filepath.Join(reposDir, spec.Name)
		if _, err := os.Lstat(target); err == nil {
			return fmt.Errorf("benchmark prepare refuses to overwrite existing path %s", target)
		} else if !os.IsNotExist(err) {
			return err
		}
		if err := prepareRepository(ctx, spec, target); err != nil {
			_ = os.RemoveAll(target)
			return fmt.Errorf("prepare %s: %w", spec.Name, err)
		}
	}
	return nil
}

func prepareRepository(ctx context.Context, spec RepositorySpec, target string) error {
	parent := filepath.Dir(target)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	if err := os.Mkdir(target, 0o755); err != nil {
		return err
	}
	// Initialize an empty repository and fetch only the immutable benchmark pin.
	// This avoids cloning default-branch history for large monorepos and makes the
	// preparation cost proportional to the exact evidence revision being scored.
	if err := runGitCommand(ctx, target, "init", "--quiet"); err != nil {
		return err
	}
	if err := runGitCommand(ctx, target, "remote", "add", "origin", spec.URL); err != nil {
		return err
	}
	if err := runGitCommand(ctx, target, "fetch", "--depth=1", "--no-tags", "origin", spec.Commit); err != nil {
		return err
	}
	if err := runGitCommand(ctx, target, "checkout", "--quiet", "--detach", spec.Commit); err != nil {
		return err
	}
	actual, err := gitHead(target)
	if err != nil {
		return err
	}
	if actual != spec.Commit {
		return fmt.Errorf("prepared commit mismatch: expected %s, got %s", spec.Commit, actual)
	}
	return requireCleanWorktree(target)
}

func runGitCommand(ctx context.Context, dir string, args ...string) error {
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	data, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}
	message := strings.TrimSpace(string(data))
	if message == "" {
		message = err.Error()
	}
	return fmt.Errorf("git %s failed: %s", strings.Join(args, " "), message)
}

type Result struct {
	GeneratedAt  time.Time          `json:"generatedAt"`
	Repositories []RepositoryResult `json:"repositories"`
	Summary      Summary            `json:"summary"`
}
type RepositoryResult struct {
	Name                                    string              `json:"name"`
	URL                                     string              `json:"url"`
	Commit                                  string              `json:"commit"`
	Path                                    string              `json:"path"`
	DurationMilliseconds                    int64               `json:"durationMilliseconds"`
	DiscoveryResolutionMilliseconds         int64               `json:"discoveryResolutionMilliseconds"`
	TimeToFirstUsefulCapabilityMilliseconds *int64              `json:"timeToFirstUsefulCapabilityMilliseconds,omitempty"`
	Components                              int                 `json:"components"`
	ResolutionCounts                        map[string]int      `json:"resolutionCounts"`
	Expectations                            []ExpectationResult `json:"expectations,omitempty"`
	Executions                              []ExecutionResult   `json:"executions,omitempty"`
	Error                                   string              `json:"error,omitempty"`
}
type ExpectationResult struct {
	Expectation      Expectation             `json:"expectation"`
	ActualStatus     domain.ResolutionStatus `json:"actualStatus"`
	ActualCommand    []string                `json:"actualCommand,omitempty"`
	Classification   string                  `json:"classification"`
	Correct          bool                    `json:"correct"`
	OverrideRequired bool                    `json:"overrideRequired"`
	Reason           string                  `json:"reason,omitempty"`
}
type ExecutionResult struct {
	Capability           domain.CapabilityID  `json:"capability"`
	Component            string               `json:"component"`
	Environment          domain.EnvironmentID `json:"environment"`
	Classification       string               `json:"classification"`
	ExitCode             int                  `json:"exitCode,omitempty"`
	DurationMilliseconds int64                `json:"durationMilliseconds,omitempty"`
	Reason               string               `json:"reason,omitempty"`
}
type Summary struct {
	Repositories                                int            `json:"repositories"`
	Errors                                      int            `json:"errors"`
	Capabilities                                int            `json:"capabilities"`
	Resolved                                    int            `json:"resolved"`
	Ambiguous                                   int            `json:"ambiguous"`
	Unsupported                                 int            `json:"unsupported"`
	CapabilityAmbiguityRate                     float64        `json:"capabilityAmbiguityRate"`
	Expectations                                int            `json:"expectations"`
	ReviewedAmbiguous                           int            `json:"reviewedAmbiguous"`
	AmbiguityRate                               float64        `json:"ambiguityRate"`
	Correct                                     int            `json:"correct"`
	ResolutionAccuracy                          float64        `json:"resolutionAccuracy"`
	ResolutionClassifications                   map[string]int `json:"resolutionClassifications"`
	ReviewedResolvedExpectations                int            `json:"reviewedResolvedExpectations"`
	OverrideRequired                            int            `json:"overrideRequired"`
	OverrideRequirementRate                     float64        `json:"overrideRequirementRate"`
	TimeToFirstUsefulCapabilitySamples          int            `json:"timeToFirstUsefulCapabilitySamples"`
	TimeToFirstUsefulCapabilityMeanMilliseconds float64        `json:"timeToFirstUsefulCapabilityMeanMilliseconds"`
	TimeToFirstUsefulCapabilityP50Milliseconds  int64          `json:"timeToFirstUsefulCapabilityP50Milliseconds"`
	TimeToFirstUsefulCapabilityP95Milliseconds  int64          `json:"timeToFirstUsefulCapabilityP95Milliseconds"`
	VerifiedSuccess                             int            `json:"verifiedSuccess"`
	ExecutionEligible                           int            `json:"executionEligible"`
	ExecutionSuccessRate                        float64        `json:"executionSuccessRate"`
}

func LoadManifest(path string) (Manifest, error) {
	file, err := os.Open(path)
	if err != nil {
		return Manifest{}, err
	}
	defer file.Close()
	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	var m Manifest
	if err := decoder.Decode(&m); err != nil {
		return m, err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return m, fmt.Errorf("benchmark manifest contains trailing JSON value")
		}
		return m, err
	}
	return m, ValidateManifest(m)
}
func ValidateManifest(m Manifest) error {
	if len(m.Repositories) == 0 {
		return fmt.Errorf("benchmark manifest contains no repositories")
	}
	seen := map[string]bool{}
	for i, r := range m.Repositories {
		if strings.TrimSpace(r.Name) == "" || strings.TrimSpace(r.URL) == "" || strings.TrimSpace(r.Commit) == "" {
			return fmt.Errorf("repositories[%d] requires name, url, and pinned commit", i)
		}
		if strings.Contains(r.Commit, "PIN_") || strings.Contains(r.Commit, "<") {
			return fmt.Errorf("repositories[%d] commit is not pinned: %q", i, r.Commit)
		}
		if len(r.Commit) != 40 {
			return fmt.Errorf("repositories[%d] commit must be an exact 40-character Git SHA: %q", i, r.Commit)
		}
		if _, err := hex.DecodeString(r.Commit); err != nil {
			return fmt.Errorf("repositories[%d] commit must be hexadecimal: %q", i, r.Commit)
		}
		if seen[r.Name] {
			return fmt.Errorf("duplicate repository name %q", r.Name)
		}
		seen[r.Name] = true
		seenExpectations := map[string]bool{}
		for j, e := range r.Expectations {
			if err := e.Capability.Validate(); err != nil {
				return fmt.Errorf("repositories[%d].expectations[%d]: %w", i, j, err)
			}
			if strings.TrimSpace(e.Component) == "" {
				return fmt.Errorf("repositories[%d].expectations[%d]: component is required", i, j)
			}
			if err := e.Environment.Validate(); err != nil {
				return fmt.Errorf("repositories[%d].expectations[%d]: %w", i, j, err)
			}
			if err := e.Status.Validate(); err != nil {
				return fmt.Errorf("repositories[%d].expectations[%d]: %w", i, j, err)
			}
			key := tuple(e.Capability, e.Component, e.Environment)
			if seenExpectations[key] {
				return fmt.Errorf("repositories[%d].expectations[%d]: duplicate expectation tuple %s/%s/%s", i, j, e.Component, e.Environment, e.Capability)
			}
			seenExpectations[key] = true
		}
	}
	return nil
}

func Run(ctx context.Context, m Manifest, opts Options) (Result, error) {
	if err := ValidateManifest(m); err != nil {
		return Result{}, err
	}
	result := Result{GeneratedAt: time.Now().UTC()}
	for _, spec := range m.Repositories {
		rr := runRepository(ctx, spec, opts)
		result.Repositories = append(result.Repositories, rr)
	}
	summarize(&result)
	return result, nil
}

func runRepository(ctx context.Context, spec RepositorySpec, opts Options) RepositoryResult {
	start := time.Now()
	path := spec.Path
	if path == "" {
		path = filepath.Join(opts.ReposDir, spec.Name)
	}
	rr := RepositoryResult{Name: spec.Name, URL: spec.URL, Commit: spec.Commit, Path: path, ResolutionCounts: map[string]int{}}
	defer func() { rr.DurationMilliseconds = time.Since(start).Milliseconds() }()
	if _, err := os.Stat(path); err != nil {
		rr.Error = err.Error()
		return rr
	}
	actual, err := gitHead(path)
	if err != nil {
		rr.Error = fmt.Sprintf("resolve Git HEAD: %v", err)
		return rr
	}
	if actual != spec.Commit {
		rr.Error = fmt.Sprintf("commit mismatch: expected exact SHA %s, got %s", spec.Commit, actual)
		return rr
	}
	if err := requireCleanWorktree(path); err != nil {
		rr.Error = err.Error()
		return rr
	}
	resolutionStart := time.Now()
	analysis, err := discovery.NewAnalyzer().Analyze(path)
	if err != nil {
		rr.Error = err.Error()
		return rr
	}
	rr.Components = len(analysis.Components)
	resolver := capability.NewResolver(nil)
	caps := resolver.ResolveAll(analysis)
	rr.DiscoveryResolutionMilliseconds = time.Since(resolutionStart).Milliseconds()
	index := map[string]domain.RepositoryCapability{}
	for _, c := range caps {
		rr.ResolutionCounts[string(c.Resolution.Status)]++
		index[tuple(c.Metadata.ID, c.Metadata.Component, c.Metadata.Environment)] = c
	}
	if hasUsefulCapability(caps) {
		value := rr.DiscoveryResolutionMilliseconds
		rr.TimeToFirstUsefulCapabilityMilliseconds = &value
	}
	for _, expected := range spec.Expectations {
		actual, ok := index[tuple(expected.Capability, expected.Component, expected.Environment)]
		er := ExpectationResult{Expectation: expected}
		if !ok {
			er.Classification = "tuple_missing"
			er.OverrideRequired = expected.Status == domain.ResolutionResolved
			er.Reason = "tuple not discovered"
			rr.Expectations = append(rr.Expectations, er)
			continue
		}
		er.ActualStatus = actual.Resolution.Status
		if actual.Resolution.Selected != nil {
			er.ActualCommand = actual.Resolution.Selected.Command.Vector()
		}
		er.Correct = expected.Status == actual.Resolution.Status && commandsEqual(expected.Command, er.ActualCommand)
		switch {
		case er.Correct:
			er.Classification = "correct"
		case expected.Status != actual.Resolution.Status:
			er.Classification = "wrong_status"
		default:
			er.Classification = "wrong_command"
		}
		er.OverrideRequired = expected.Status == domain.ResolutionResolved && !er.Correct
		if !er.Correct {
			er.Reason = "actual resolution does not match reviewed expectation"
		}
		rr.Expectations = append(rr.Expectations, er)
	}
	if opts.Execute {
		backend := execution.LocalBackend{}
		expectations := map[string]ExpectationResult{}
		for _, e := range rr.Expectations {
			expectations[tuple(e.Expectation.Capability, e.Expectation.Component, e.Expectation.Environment)] = e
		}
		for _, c := range caps {
			entry := ExecutionResult{Capability: c.Metadata.ID, Component: c.Metadata.Component, Environment: c.Metadata.Environment}
			if c.Metadata.Environment == domain.EnvironmentCI && !opts.AllowCI {
				continue
			}
			switch c.Resolution.Status {
			case domain.ResolutionAmbiguous:
				entry.Classification = "ambiguous"
				entry.Reason = c.Resolution.Reason
				rr.Executions = append(rr.Executions, entry)
				continue
			case domain.ResolutionUnsupported:
				entry.Classification = "unsupported"
				entry.Reason = c.Resolution.Reason
				rr.Executions = append(rr.Executions, entry)
				continue
			}
			if c.Resolution.Selected == nil {
				entry.Classification = "unsupported"
				entry.Reason = "resolved capability has no selected command"
				rr.Executions = append(rr.Executions, entry)
				continue
			}
			if expected, ok := expectations[tuple(c.Metadata.ID, c.Metadata.Component, c.Metadata.Environment)]; ok && !expected.Correct {
				entry.Classification = "resolution_wrong"
				entry.Reason = expected.Reason
				rr.Executions = append(rr.Executions, entry)
				continue
			}
			if c.Metadata.ID == domain.CapabilityDepsInstall && !opts.AllowInstall {
				entry.Classification = "dependency_installation_required"
				entry.Reason = "dependency installation not allowed"
				rr.Executions = append(rr.Executions, entry)
				continue
			}
			if execution.RequiresConcreteInputs(c) {
				entry.Classification = "input_required"
				entry.Reason = "parameterized capability skipped because benchmark execution has no concrete inputs"
				rr.Executions = append(rr.Executions, entry)
				continue
			}
			if c.Execution.Mode == domain.ExecutionProhibited || c.Execution.Mode == domain.ExecutionResolveOnly {
				entry.Classification = "execution_prohibited"
				rr.Executions = append(rr.Executions, entry)
				continue
			}
			vr, err := execution.Verify(ctx, backend, path, c)
			if err != nil {
				entry.Classification = classifyExecutionError(err)
				entry.Reason = err.Error()
			} else {
				entry.ExitCode = vr.ExitCode
				entry.DurationMilliseconds = vr.Duration.Milliseconds()
				if vr.Status == domain.VerificationVerified {
					entry.Classification = "verified_success"
				} else if c.Metadata.Environment == domain.EnvironmentCI {
					entry.Classification = "environment_missing"
					entry.Reason = "CI command failed outside its runner context"
				} else {
					entry.Classification = "baseline_project_failure"
					entry.Reason = "resolved command exited nonzero"
				}
			}
			rr.Executions = append(rr.Executions, entry)
		}
	}
	return rr
}

func summarize(result *Result) {
	s := Summary{Repositories: len(result.Repositories), ResolutionClassifications: map[string]int{}}
	var firstUseful []int64
	for _, r := range result.Repositories {
		if r.Error != "" {
			s.Errors++
		}
		s.Resolved += r.ResolutionCounts[string(domain.ResolutionResolved)]
		s.Ambiguous += r.ResolutionCounts[string(domain.ResolutionAmbiguous)]
		s.Unsupported += r.ResolutionCounts[string(domain.ResolutionUnsupported)]
		if r.TimeToFirstUsefulCapabilityMilliseconds != nil {
			firstUseful = append(firstUseful, *r.TimeToFirstUsefulCapabilityMilliseconds)
		}
		for _, e := range r.Expectations {
			s.Expectations++
			if e.ActualStatus == domain.ResolutionAmbiguous {
				s.ReviewedAmbiguous++
			}
			if e.Classification != "" {
				s.ResolutionClassifications[e.Classification]++
			}
			if e.Correct {
				s.Correct++
			}
			if e.Expectation.Status == domain.ResolutionResolved {
				s.ReviewedResolvedExpectations++
				if e.OverrideRequired {
					s.OverrideRequired++
				}
			}
		}
		for _, e := range r.Executions {
			if e.Classification == "verified_success" {
				s.VerifiedSuccess++
			}
			switch e.Classification {
			case "verified_success", "environment_missing", "baseline_project_failure":
				s.ExecutionEligible++
			}
		}
	}
	s.Capabilities = s.Resolved + s.Ambiguous + s.Unsupported
	if s.Capabilities > 0 {
		s.CapabilityAmbiguityRate = float64(s.Ambiguous) / float64(s.Capabilities)
	}
	if s.Expectations > 0 {
		s.AmbiguityRate = float64(s.ReviewedAmbiguous) / float64(s.Expectations)
		s.ResolutionAccuracy = float64(s.Correct) / float64(s.Expectations)
	}
	if s.ReviewedResolvedExpectations > 0 {
		s.OverrideRequirementRate = float64(s.OverrideRequired) / float64(s.ReviewedResolvedExpectations)
	}
	if len(firstUseful) > 0 {
		s.TimeToFirstUsefulCapabilitySamples = len(firstUseful)
		var total int64
		for _, v := range firstUseful {
			total += v
		}
		s.TimeToFirstUsefulCapabilityMeanMilliseconds = float64(total) / float64(len(firstUseful))
		s.TimeToFirstUsefulCapabilityP50Milliseconds = percentileMilliseconds(firstUseful, 0.50)
		s.TimeToFirstUsefulCapabilityP95Milliseconds = percentileMilliseconds(firstUseful, 0.95)
	}
	if s.ExecutionEligible > 0 {
		s.ExecutionSuccessRate = float64(s.VerifiedSuccess) / float64(s.ExecutionEligible)
	}
	result.Summary = s
}

func hasUsefulCapability(caps []domain.RepositoryCapability) bool {
	for _, c := range caps {
		if c.Metadata.Environment == domain.EnvironmentLocal && c.Resolution.Status == domain.ResolutionResolved && c.Resolution.Selected != nil {
			return true
		}
	}
	return false
}

func percentileMilliseconds(values []int64, percentile float64) int64 {
	if len(values) == 0 {
		return 0
	}
	ordered := append([]int64(nil), values...)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i] < ordered[j] })
	if percentile <= 0 {
		return ordered[0]
	}
	if percentile >= 1 {
		return ordered[len(ordered)-1]
	}
	index := int(float64(len(ordered)-1)*percentile + 0.5)
	return ordered[index]
}

func tuple(id domain.CapabilityID, component string, env domain.EnvironmentID) string {
	return string(id) + "\x00" + component + "\x00" + string(env)
}
func commandsEqual(expected, actual []string) bool {
	if len(expected) == 0 {
		return true
	}
	if len(expected) != len(actual) {
		return false
	}
	for i := range expected {
		if expected[i] != actual[i] {
			return false
		}
	}
	return true
}
func classifyExecutionError(err error) string {
	if errorsIsExecutableMissing(err) {
		return "environment_missing"
	}
	return "baseline_project_failure"
}
func errorsIsExecutableMissing(err error) bool {
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "executable file not found") || strings.Contains(s, "no such file or directory") || strings.Contains(s, "cannot find the file")
}
func requireCleanWorktree(path string) error {
	cmd := exec.Command("git", "status", "--porcelain=v1", "--untracked-files=all")
	cmd.Dir = path
	data, err := cmd.CombinedOutput()
	if err != nil {
		message := strings.TrimSpace(string(data))
		if message == "" {
			message = err.Error()
		}
		return fmt.Errorf("verify clean benchmark checkout: git status failed: %s", message)
	}
	if dirty := strings.TrimSpace(string(data)); dirty != "" {
		first := strings.Split(dirty, "\n")[0]
		return fmt.Errorf("benchmark checkout is dirty at pinned commit; first change: %s", first)
	}
	return nil
}

func gitHead(path string) (string, error) {
	cmd := exec.Command("git", "rev-parse", "--verify", "HEAD^{commit}")
	cmd.Dir = path
	data, err := cmd.CombinedOutput()
	if err != nil {
		message := strings.TrimSpace(string(data))
		if message == "" {
			message = err.Error()
		}
		return "", fmt.Errorf("git rev-parse HEAD^{commit} failed: %s", message)
	}
	sha := strings.TrimSpace(string(data))
	if len(sha) != 40 {
		return "", fmt.Errorf("git rev-parse HEAD^{commit} returned non-full SHA %q", sha)
	}
	return sha, nil
}

func WriteResult(path string, result Result) error {
	data, err := json.MarshalIndent(result, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(path, data, 0o644)
}
func SortedClassifications(results []ExecutionResult) []ExecutionResult {
	out := append([]ExecutionResult(nil), results...)
	sort.Slice(out, func(i, j int) bool { return out[i].Classification < out[j].Classification })
	return out
}
