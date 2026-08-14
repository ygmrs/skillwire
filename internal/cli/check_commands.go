package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"

	checkpkg "github.com/ygmrs/skillwire/internal/check"
	"github.com/ygmrs/skillwire/internal/domain"
	"github.com/ygmrs/skillwire/internal/execution"
	"github.com/ygmrs/skillwire/internal/state"
)

func runCheck(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	rootFlag := fs.String("root", "", "repository root")
	verify := fs.Bool("verify", false, "explicitly re-verify stable resolved capabilities")
	yes := fs.Bool("yes", false, "approve verification non-interactively")
	allowInstall := fs.Bool("allow-install", false, "include deps.install during verification")
	allowCI := fs.Bool("allow-ci-context", false, "include CI-scoped commands during verification")
	jsonOut := fs.Bool("json", false, "JSON output")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	root, err := resolveRoot(*rootFlag)
	if err != nil {
		return fail(stderr, err)
	}
	analysis, err := analyzeRepository(root)
	if err != nil {
		return fail(stderr, err)
	}
	store := state.New(root)
	stored, err := store.LoadLock()
	if err != nil {
		return fail(stderr, fmt.Errorf("load capabilities lock: %w", err))
	}
	profiles, err := store.LoadProfiles()
	if err != nil {
		return fail(stderr, err)
	}
	cfg, err := store.LoadConfig()
	if err != nil {
		return fail(stderr, err)
	}
	current, err := checkpkg.CurrentLock(analysis, store)
	if err != nil {
		return fail(stderr, err)
	}
	report := checkpkg.Static(root, analysis, current, stored, profiles)
	if *jsonOut && !*verify {
		return writeJSON(stdout, stderr, report)
	}
	if report.Empty() {
		fmt.Fprintln(stdout, "OK — capability state matches current repository evidence.")
	} else {
		for _, item := range report.Items {
			fmt.Fprintf(stdout, "%s  %s  %s\n", strings.ToUpper(string(item.Kind)), item.Key, item.Message)
		}
	}
	fmt.Fprintln(stdout, "No repository commands were executed.")
	staticFail := checkpkg.ShouldFail(report, cfg)
	if !*verify {
		if staticFail {
			return 1
		}
		return 0
	}
	if !report.Empty() {
		fmt.Fprintln(stderr, "Verification skipped because all static drift must be reviewed and refreshed first.")
		return 1
	}
	eligible := verificationEligible(current.Capabilities, *allowInstall, *allowCI)
	parameterizedSkipped := countParameterizedBulkSkips(current.Capabilities, *allowInstall, *allowCI)
	if parameterizedSkipped > 0 {
		fmt.Fprintf(stdout, "Skipped %d parameterized capability/capabilities that require --input values; bulk verification never substitutes placeholders.\n", parameterizedSkipped)
	}
	if len(eligible) == 0 {
		fmt.Fprintln(stdout, "No capabilities are eligible for verification.")
		return 0
	}
	fmt.Fprintf(stderr, "SkillWire will execute %d repository-defined command(s) on this machine using the non-isolated local backend.\n", len(eligible))
	if !*yes {
		ok, err := confirm(stdin, stderr)
		if err != nil {
			return fail(stderr, err)
		}
		if !ok {
			return fail(stderr, fmt.Errorf("verification cancelled"))
		}
	}
	backend := execution.LocalBackend{}
	failed := false
	for _, cap := range eligible {
		result, err := execution.Verify(ctx, backend, root, cap)
		if err != nil {
			fmt.Fprintf(stderr, "VERIFY ERROR %s/%s/%s: %v\n", cap.Metadata.ID, cap.Metadata.Component, cap.Metadata.Environment, err)
			failed = true
			continue
		}
		reason := "command completed successfully"
		if result.Status != domain.VerificationVerified {
			reason = "command failed"
			if cap.Metadata.Environment == domain.EnvironmentCI {
				reason = "CI-scoped command failed; runner context may be missing"
			}
			failed = true
		}
		cap.Verification = execution.Record(root, result, analysis.Repository.Fingerprint, backend.Name(), reason)
		_ = execution.WriteRunLog(root, cap, result)
		for i := range stored.Capabilities {
			if stored.Capabilities[i].Metadata == cap.Metadata {
				stored.Capabilities[i].Verification = cap.Verification
			}
		}
		fmt.Fprintf(stdout, "VERIFY %s  %s/%s/%s  exit=%d\n", result.Status, cap.Metadata.ID, cap.Metadata.Component, cap.Metadata.Environment, result.ExitCode)
	}
	if err := store.WriteLock(stored); err != nil {
		return fail(stderr, err)
	}
	if failed {
		return 1
	}
	return 0
}

func verificationEligible(caps []domain.RepositoryCapability, allowInstall, allowCI bool) []domain.RepositoryCapability {
	var out []domain.RepositoryCapability
	for _, c := range caps {
		if c.Resolution.Status != domain.ResolutionResolved || c.Resolution.Selected == nil {
			continue
		}
		if c.Metadata.Environment == domain.EnvironmentCI && !allowCI {
			continue
		}
		if c.Metadata.Environment != domain.EnvironmentLocal && c.Metadata.Environment != domain.EnvironmentCI {
			continue
		}
		if c.Metadata.ID == domain.CapabilityDepsInstall && !allowInstall {
			continue
		}
		if execution.RequiresConcreteInputs(c) {
			continue
		}
		out = append(out, c)
	}
	return out
}

func countParameterizedBulkSkips(caps []domain.RepositoryCapability, allowInstall, allowCI bool) int {
	count := 0
	for _, c := range caps {
		if c.Resolution.Status != domain.ResolutionResolved || c.Resolution.Selected == nil {
			continue
		}
		if c.Metadata.Environment == domain.EnvironmentCI && !allowCI {
			continue
		}
		if c.Metadata.Environment != domain.EnvironmentLocal && c.Metadata.Environment != domain.EnvironmentCI {
			continue
		}
		if c.Metadata.ID == domain.CapabilityDepsInstall && !allowInstall {
			continue
		}
		if execution.RequiresConcreteInputs(c) {
			count++
		}
	}
	return count
}
