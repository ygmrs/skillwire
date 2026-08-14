package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	bench "github.com/ygmrs/skillwire/internal/benchmark"
)

func runBenchmark(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("benchmark", flag.ContinueOnError)
	fs.SetOutput(stderr)
	manifestPath := fs.String("manifest", "benchmark/public-repositories.json", "benchmark manifest with pinned commits")
	reposDir := fs.String("repos-dir", ".skillwire/benchmark/repos", "directory containing checked-out repositories")
	output := fs.String("output", ".skillwire/benchmark/results.json", "result JSON path")
	execute := fs.Bool("execute", false, "run eligible resolved commands (unsafe; explicit)")
	yes := fs.Bool("yes", false, "acknowledge execution non-interactively")
	allowInstall := fs.Bool("allow-install", false, "include dependency installation")
	allowCI := fs.Bool("allow-ci-context", false, "include CI-scoped commands")
	prepare := fs.Bool("prepare", false, "clone exact pinned repositories into repos-dir before benchmarking; refuses existing paths")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *execute && !*yes {
		return fail(stderr, fmt.Errorf("benchmark --execute requires --yes because it runs repository-defined commands using the non-isolated local backend"))
	}
	manifest, err := bench.LoadManifest(*manifestPath)
	if err != nil {
		return fail(stderr, err)
	}
	if *prepare {
		if err := bench.PrepareRepositories(ctx, manifest, *reposDir); err != nil {
			return fail(stderr, err)
		}
		fmt.Fprintf(stdout, "Prepared %d exact-SHA benchmark repositories in %s\n", len(manifest.Repositories), *reposDir)
	}
	result, err := bench.Run(ctx, manifest, bench.Options{ReposDir: *reposDir, Execute: *execute, AllowInstall: *allowInstall, AllowCI: *allowCI})
	if err != nil {
		return fail(stderr, err)
	}
	if dir := filepath.Dir(*output); dir != "." {
		_ = os.MkdirAll(dir, 0o755)
	}
	if err := bench.WriteResult(*output, result); err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintf(stdout, "Benchmark repositories=%d errors=%d resolved=%d ambiguous=%d unsupported=%d\n", result.Summary.Repositories, result.Summary.Errors, result.Summary.Resolved, result.Summary.Ambiguous, result.Summary.Unsupported)
	if result.Summary.Capabilities > 0 {
		fmt.Fprintf(stdout, "Capability ambiguity rate: %.2f%% (%d/%d)\n", result.Summary.CapabilityAmbiguityRate*100, result.Summary.Ambiguous, result.Summary.Capabilities)
	}
	if result.Summary.Expectations > 0 {
		fmt.Fprintf(stdout, "Reviewed ambiguity rate: %.2f%% (%d/%d)\n", result.Summary.AmbiguityRate*100, result.Summary.ReviewedAmbiguous, result.Summary.Expectations)
		fmt.Fprintf(stdout, "Resolution accuracy: %.2f%% (%d/%d)\n", result.Summary.ResolutionAccuracy*100, result.Summary.Correct, result.Summary.Expectations)
	}
	if result.Summary.ReviewedResolvedExpectations > 0 {
		fmt.Fprintf(stdout, "Override requirement rate: %.2f%% (%d/%d)\n", result.Summary.OverrideRequirementRate*100, result.Summary.OverrideRequired, result.Summary.ReviewedResolvedExpectations)
	}
	if result.Summary.TimeToFirstUsefulCapabilitySamples > 0 {
		fmt.Fprintf(stdout, "Time to first useful capability: mean=%.2fms p50=%dms p95=%dms (n=%d)\n", result.Summary.TimeToFirstUsefulCapabilityMeanMilliseconds, result.Summary.TimeToFirstUsefulCapabilityP50Milliseconds, result.Summary.TimeToFirstUsefulCapabilityP95Milliseconds, result.Summary.TimeToFirstUsefulCapabilitySamples)
	}
	if *execute && result.Summary.ExecutionEligible > 0 {
		fmt.Fprintf(stdout, "Execution success among eligible resolutions: %.2f%% (%d/%d)\n", result.Summary.ExecutionSuccessRate*100, result.Summary.VerifiedSuccess, result.Summary.ExecutionEligible)
	}
	fmt.Fprintf(stdout, "Raw results: %s\n", *output)
	if result.Summary.Errors > 0 {
		return 1
	}
	return 0
}
