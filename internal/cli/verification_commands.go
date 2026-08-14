package cli

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/ygmrs/skillwire/internal/capability"
	"github.com/ygmrs/skillwire/internal/discovery"
	"github.com/ygmrs/skillwire/internal/domain"
	"github.com/ygmrs/skillwire/internal/execution"
	"github.com/ygmrs/skillwire/internal/state"
)

type stringMapFlag map[string]string

func (s *stringMapFlag) String() string { return "" }
func (s *stringMapFlag) Set(value string) error {
	k, v, ok := strings.Cut(value, "=")
	if !ok || strings.TrimSpace(k) == "" {
		return fmt.Errorf("input must be key=value")
	}
	if *s == nil {
		*s = map[string]string{}
	}
	(*s)[k] = v
	return nil
}

func runVerify(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	overrideMode := false
	if len(args) > 0 && args[0] == "--override" {
		overrideMode = true
		args = args[1:]
	}
	if len(args) > 1 && args[1] == "--override" {
		overrideMode = true
		args = append([]string{args[0]}, args[2:]...)
	}
	if len(args) == 0 {
		return usageError(stderr, "usage: skillwire verify <capability> --component <id> [--environment local|ci] [--input key=value] [--yes]")
	}
	id := domain.CapabilityID(args[0])
	if err := id.Validate(); err != nil {
		return fail(stderr, err)
	}
	fs := flag.NewFlagSet("verify", flag.ContinueOnError)
	fs.SetOutput(stderr)
	component := fs.String("component", "", "component id")
	envFlag := fs.String("environment", "local", "local or ci")
	rootFlag := fs.String("root", "", "repository root")
	yes := fs.Bool("yes", false, "approve execution non-interactively")
	allowCI := fs.Bool("allow-ci-context", false, "allow CI-scoped command on the local backend")
	allowInstall := fs.Bool("allow-install", false, "allow non-interactive dependency installation")
	var inputs stringMapFlag
	fs.Var(&inputs, "input", "capability input key=value (repeatable)")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		return usageError(stderr, "unexpected positional arguments")
	}
	env := domain.EnvironmentID(*envFlag)
	if err := env.Validate(); err != nil {
		return fail(stderr, err)
	}
	root, err := resolveRoot(*rootFlag)
	if err != nil {
		return fail(stderr, err)
	}
	analysis, err := analyzeRepository(root)
	if err != nil {
		return fail(stderr, err)
	}
	comp, err := selectComponent(analysis, *component)
	if err != nil {
		return fail(stderr, err)
	}
	store := state.New(root)
	overrides, err := store.LoadOverrides()
	if err != nil {
		return fail(stderr, err)
	}
	if overrideMode {
		found := false
		for _, o := range overrides {
			if o.Capability == id && o.Component == comp && o.Environment == env {
				found = true
				break
			}
		}
		if !found {
			return fail(stderr, fmt.Errorf("override not found for %s/%s/%s", id, comp, env))
		}
	}
	resolved := capability.NewResolver(overrides).Resolve(analysis, id, comp, env)
	if resolved.Resolution.Status != domain.ResolutionResolved || resolved.Resolution.Selected == nil {
		return fail(stderr, fmt.Errorf("cannot verify %s capability: %s", resolved.Resolution.Status, resolved.Resolution.Reason))
	}
	storedLock, err := store.LoadLock()
	if err != nil {
		return fail(stderr, fmt.Errorf("load committed capability state before verification: %w; run skillwire init or skillwire refresh first", err))
	}
	storedCapability, ok := findLockedCapability(storedLock, resolved.Metadata)
	if !ok {
		return fail(stderr, fmt.Errorf("capability %s/%s/%s is not present in the committed lock; run skillwire inspect and skillwire refresh before verification", id, comp, env))
	}
	if !state.SameResolutionAndEvidence(resolved, storedCapability) {
		return fail(stderr, fmt.Errorf("current capability %s/%s/%s differs from the committed lock; review with skillwire inspect or skillwire explain, then run skillwire refresh before verification", id, comp, env))
	}
	if err := applyInputs(&resolved, inputs); err != nil {
		return fail(stderr, err)
	}
	if env == domain.EnvironmentCI {
		fmt.Fprintln(stderr, "WARNING: CI-scoped verification may depend on runner environment variables, previous workflow steps, services, generated files, or credentials.")
		if *yes && !*allowCI {
			return fail(stderr, fmt.Errorf("non-interactive CI verification requires --allow-ci-context"))
		}
	}
	if id == domain.CapabilityDepsInstall && *yes && !*allowInstall {
		return fail(stderr, fmt.Errorf("non-interactive dependency installation requires --allow-install"))
	}
	fmt.Fprintf(stderr, "SkillWire will execute a repository-defined command on this machine. Local verification is NOT ISOLATED.\nWorking directory: %s\nCommand: %s\n", resolved.Resolution.Selected.WorkingDirectory, formatVector(resolved.Resolution.Selected.Command.Vector()))
	if !*yes {
		ok, err := confirm(stdin, stderr)
		if err != nil {
			return fail(stderr, err)
		}
		if !ok {
			fmt.Fprintln(stderr, "Verification cancelled.")
			return 1
		}
	}
	backend := execution.LocalBackend{}
	result, err := execution.Verify(ctx, backend, root, resolved)
	if err != nil {
		return fail(stderr, err)
	}
	reason := "command completed successfully"
	if result.Status != domain.VerificationVerified {
		reason = "command failed"
		if env == domain.EnvironmentCI {
			reason = "CI-scoped command failed; runner context may be missing"
		}
	}
	resolved.Verification = execution.Record(root, result, analysis.Repository.Fingerprint, backend.Name(), reason)
	if err := execution.WriteRunLog(root, resolved, result); err != nil {
		fmt.Fprintf(stderr, "warning: run log: %v\n", err)
	}
	if err := persistVerification(store, analysis, resolved); err != nil {
		return fail(stderr, err)
	}
	if result.Stdout != "" {
		fmt.Fprint(stdout, result.Stdout)
		if !strings.HasSuffix(result.Stdout, "\n") {
			fmt.Fprintln(stdout)
		}
	}
	if result.Stderr != "" {
		fmt.Fprint(stderr, result.Stderr)
		if !strings.HasSuffix(result.Stderr, "\n") {
			fmt.Fprintln(stderr)
		}
	}
	fmt.Fprintf(stdout, "Verification: %s (exit=%d, duration=%s)\n", result.Status, result.ExitCode, result.Duration.Round(1e6))
	if result.Status != domain.VerificationVerified {
		return 1
	}
	return 0
}

func applyInputs(capability *domain.RepositoryCapability, inputs map[string]string) error {
	if len(capability.Inputs) == 0 {
		return nil
	}
	for name, spec := range capability.Inputs {
		value, ok := inputs[name]
		if spec.Required && !ok {
			return fmt.Errorf("--input %s=<value> is required", name)
		}
		if !ok {
			continue
		}
		replace := "{{" + name + "}}"
		for i, arg := range capability.Resolution.Selected.Command.Arguments {
			capability.Resolution.Selected.Command.Arguments[i] = strings.ReplaceAll(arg, replace, value)
		}
	}
	return nil
}

func confirm(r io.Reader, w io.Writer) (bool, error) {
	fmt.Fprint(w, "Continue? [y/N] ")
	line, err := bufio.NewReader(r).ReadString('\n')
	if err != nil && len(line) == 0 {
		return false, err
	}
	line = strings.ToLower(strings.TrimSpace(line))
	return line == "y" || line == "yes", nil
}

func persistVerification(store state.Store, _ discovery.Analysis, current domain.RepositoryCapability) error {
	lock, err := store.LoadLock()
	if err != nil {
		return fmt.Errorf("load capabilities lock before verification: %w", err)
	}
	for i := range lock.Capabilities {
		if lock.Capabilities[i].Metadata == current.Metadata {
			// Verification is an independent axis. Never replace the persisted
			// resolution here: accepting repository drift requires an explicit refresh.
			lock.Capabilities[i].Verification = current.Verification
			return store.WriteLock(lock)
		}
	}
	return fmt.Errorf("capability %s/%s/%s is not present in the committed lock; run skillwire refresh", current.Metadata.ID, current.Metadata.Component, current.Metadata.Environment)
}

func findLockedCapability(lock domain.CapabilitiesLock, metadata domain.CapabilityMetadata) (domain.RepositoryCapability, bool) {
	for _, c := range lock.Capabilities {
		if c.Metadata == metadata {
			return c, true
		}
	}
	return domain.RepositoryCapability{}, false
}
