package cli

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ygmrs/skillwire/internal/capability"
	"github.com/ygmrs/skillwire/internal/codec"
	"github.com/ygmrs/skillwire/internal/discovery"
	"github.com/ygmrs/skillwire/internal/domain"
	"github.com/ygmrs/skillwire/internal/override"
	"github.com/ygmrs/skillwire/internal/repository"
	"github.com/ygmrs/skillwire/internal/state"
)

func resolveRoot(value string) (string, error) {
	if value == "" {
		value = "."
	}
	return repository.FindRoot(value)
}

func analyzeRepository(root string) (discovery.Analysis, error) {
	cfg, err := state.New(root).LoadConfig()
	if err != nil {
		return discovery.Analysis{}, err
	}
	return discovery.NewAnalyzer().AnalyzeWithRules(root, cfg.Components)
}

func runInit(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(stderr)
	rootFlag := fs.String("root", "", "repository root")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(stderr, "usage: skillwire init [--root <path>]")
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
	lock, err := store.Initialize(analysis)
	if err != nil {
		return fail(stderr, err)
	}
	resolved, ambiguous, unsupported := countStatuses(lock.Capabilities, len(analysis.Components))
	fmt.Fprintf(stdout, "Initialized SkillWire in %s\n", filepath.Join(root, ".skillwire"))
	fmt.Fprintf(stdout, "Components: %d  Resolved: %d  Ambiguous: %d  Unsupported: %d\n", len(analysis.Components), resolved, ambiguous, unsupported)
	return 0
}

func runInspect(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("inspect", flag.ContinueOnError)
	fs.SetOutput(stderr)
	rootFlag := fs.String("root", "", "repository root")
	jsonOut := fs.Bool("json", false, "JSON output")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		return usageError(stderr, "usage: skillwire inspect [--root <path>] [--json]")
	}
	root, err := resolveRoot(*rootFlag)
	if err != nil {
		return fail(stderr, err)
	}
	analysis, err := analyzeRepository(root)
	if err != nil {
		return fail(stderr, err)
	}
	overrides, _ := state.New(root).LoadOverrides()
	fullCapabilities := capability.NewResolver(overrides).ResolveAll(analysis)
	if *jsonOut {
		payload := map[string]any{"repository": analysis.Repository, "capabilities": fullCapabilities, "diagnostics": analysis.Diagnostics}
		return writeJSON(stdout, stderr, payload)
	}
	fmt.Fprintf(stdout, "Repository: %s\nFingerprint: %s:%s\nComponents: %d\n", root, analysis.Repository.Fingerprint.Algorithm, analysis.Repository.Fingerprint.Value, len(analysis.Components))
	for _, c := range analysis.Repository.Components {
		fmt.Fprintf(stdout, "  %-24s %-8s %-8s %s\n", c.ID, c.Ecosystem, c.PackageManager, c.Path)
	}
	resolved, ambiguous, unsupported := countStatuses(fullCapabilities, len(analysis.Components))
	fmt.Fprintf(stdout, "Capabilities: resolved=%d ambiguous=%d unsupported=%d\n", resolved, ambiguous, unsupported)
	for _, d := range analysis.Diagnostics {
		fmt.Fprintf(stdout, "Diagnostic: %s\n", d)
	}
	fmt.Fprintln(stdout, "No files were written.")
	return 0
}

func runRefresh(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("refresh", flag.ContinueOnError)
	fs.SetOutput(stderr)
	rootFlag := fs.String("root", "", "repository root")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		return usageError(stderr, "usage: skillwire refresh [--root <path>]")
	}
	root, err := resolveRoot(*rootFlag)
	if err != nil {
		return fail(stderr, err)
	}
	analysis, err := analyzeRepository(root)
	if err != nil {
		return fail(stderr, err)
	}
	lock, err := state.New(root).Refresh(analysis)
	if err != nil {
		return fail(stderr, err)
	}
	r, a, u := countStatuses(lock.Capabilities, len(analysis.Components))
	fmt.Fprintf(stdout, "Refreshed .skillwire/capabilities.lock.json: resolved=%d ambiguous=%d unsupported=%d\n", r, a, u)
	return 0
}

func runComponents(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("components", flag.ContinueOnError)
	fs.SetOutput(stderr)
	rootFlag := fs.String("root", "", "repository root")
	jsonOut := fs.Bool("json", false, "JSON output")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		return usageError(stderr, "usage: skillwire components [--root <path>] [--json]")
	}
	root, err := resolveRoot(*rootFlag)
	if err != nil {
		return fail(stderr, err)
	}
	analysis, err := analyzeRepository(root)
	if err != nil {
		return fail(stderr, err)
	}
	if *jsonOut {
		return writeJSON(stdout, stderr, analysis.Repository.Components)
	}
	for _, c := range analysis.Repository.Components {
		fmt.Fprintf(stdout, "%s\t%s\t%s\t%s\n", c.ID, c.Ecosystem, c.PackageManager, c.Path)
	}
	return 0
}

func runResolve(ctx context.Context, args []string, stdout, stderr io.Writer, explain bool) int {
	if len(args) == 0 {
		return usageError(stderr, "usage: skillwire resolve|explain <capability> --component <id> [--environment local|ci] [--root <path>] [--json]")
	}
	id := domain.CapabilityID(args[0])
	if err := id.Validate(); err != nil {
		return fail(stderr, err)
	}
	fs := flag.NewFlagSet("resolve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	component := fs.String("component", "", "component id")
	envFlag := fs.String("environment", "", "local or ci")
	rootFlag := fs.String("root", "", "repository root")
	jsonOut := fs.Bool("json", false, "JSON output")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	if fs.NArg() != 0 {
		return usageError(stderr, "unexpected positional arguments")
	}
	root, err := resolveRoot(*rootFlag)
	if err != nil {
		return fail(stderr, err)
	}
	analysis, err := analyzeRepository(root)
	if err != nil {
		return fail(stderr, err)
	}
	cfg, _ := state.New(root).LoadConfig()
	env := cfg.Project.DefaultEnvironment
	if *envFlag != "" {
		env = domain.EnvironmentID(*envFlag)
	}
	if err := env.Validate(); err != nil {
		return fail(stderr, err)
	}
	comp, err := selectComponent(analysis, *component)
	if err != nil {
		return fail(stderr, err)
	}
	overrides, err := state.New(root).LoadOverrides()
	if err != nil {
		return fail(stderr, err)
	}
	resolver := capability.NewResolver(overrides)
	result := resolver.Resolve(analysis, id, comp, env)
	if explain {
		result = resolver.ResolveDetailed(analysis, id, comp, env)
	}
	// Resolution is computed from current repository evidence, while verification
	// is persisted in the committed lock as an independent axis. Carry forward
	// verification only when the current resolution and evidence still match the
	// reviewed lock; otherwise the current result remains unverified/stale by
	// construction and must be refreshed before verification.
	store := state.New(root)
	if lock, lockErr := store.LoadLock(); lockErr == nil {
		if locked, ok := findLockedCapability(lock, result.Metadata); ok && state.SameResolutionAndEvidence(result, locked) {
			result.Verification = locked.Verification
		}
	}
	if *jsonOut {
		return writeJSON(stdout, stderr, result)
	}
	if explain {
		return printExplain(stdout, result)
	}
	return printResolve(stdout, result)
}

func selectComponent(analysis discovery.Analysis, requested string) (string, error) {
	if requested != "" {
		for _, c := range analysis.Components {
			if c.Domain.ID == requested {
				return requested, nil
			}
		}
		return "", fmt.Errorf("component %q not found; run skillwire components", requested)
	}
	if len(analysis.Components) == 1 {
		return analysis.Components[0].Domain.ID, nil
	}
	return "", fmt.Errorf("--component is required because %d components were discovered", len(analysis.Components))
}

func printResolve(w io.Writer, c domain.RepositoryCapability) int {
	fmt.Fprintf(w, "%s — %s\n\nCapability: %s\nComponent: %s\nEnvironment: %s\n", strings.ToUpper(string(c.Resolution.Status)), c.Verification.Status, c.Metadata.ID, c.Metadata.Component, c.Metadata.Environment)
	if c.Resolution.Selected != nil {
		fmt.Fprintf(w, "Working directory: %s\nCommand: %s\nAuthority: %s\n", c.Resolution.Selected.WorkingDirectory, formatVector(c.Resolution.Selected.Command.Vector()), c.Resolution.Authority)
	}
	if c.Resolution.Reason != "" {
		fmt.Fprintf(w, "Reason: %s\n", c.Resolution.Reason)
	}
	return 0
}
func printExplain(w io.Writer, c domain.RepositoryCapability) int {
	printResolve(w, c)
	if len(c.Provenance.Sources) > 0 {
		fmt.Fprintln(w, "Evidence:")
		for _, e := range c.Provenance.Sources {
			fmt.Fprintf(w, "  %s  %s:%s\n", e.Path, e.Fingerprint.Algorithm, short(e.Fingerprint.Value))
		}
	}
	if len(c.Resolution.Candidates) > 0 {
		fmt.Fprintln(w, "Candidates:")
		for _, candidate := range c.Resolution.Candidates {
			mark := "rejected"
			if c.Resolution.Status == domain.ResolutionAmbiguous {
				mark = "candidate"
			}
			if candidate.Accepted {
				mark = "selected"
			}
			fmt.Fprintf(w, "  [%s] %s @ %s — %s\n", mark, formatVector(candidate.Resolution.Command.Vector()), candidate.Resolution.WorkingDirectory, candidate.Reason)
		}
	}
	return 0
}
func formatVector(v []string) string { data, _ := json.Marshal(v); return string(data) }
func short(s string) string {
	if len(s) > 12 {
		return s[:12]
	}
	return s
}

func runOverride(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return usageError(stderr, "usage: skillwire override set|list|show|remove|verify ...")
	}
	switch args[0] {
	case "set":
		return runOverrideSet(args[1:], stdout, stderr)
	case "list":
		return runOverrideList(args[1:], stdout, stderr)
	case "show":
		return runOverrideShow(args[1:], stdout, stderr)
	case "remove":
		return runOverrideRemove(args[1:], stdout, stderr)
	case "verify":
		return runOverrideVerify(ctx, args[1:], stdin, stdout, stderr)
	default:
		return usageError(stderr, "usage: skillwire override set|list|show|remove|verify ...")
	}
}

func parseOverrideSelector(name string, args []string, stderr io.Writer) (domain.CapabilityID, string, domain.EnvironmentID, string, []string, int) {
	if len(args) == 0 {
		return "", "", "", "", nil, usageError(stderr, "capability is required")
	}
	id := domain.CapabilityID(args[0])
	if err := id.Validate(); err != nil {
		return "", "", "", "", nil, fail(stderr, err)
	}
	sep := -1
	for i, a := range args[1:] {
		if a == "--" {
			sep = i + 1
			break
		}
	}
	flagArgs := args[1:]
	var command []string
	if sep >= 0 {
		flagArgs = args[1:sep]
		command = args[sep+1:]
	}
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	component := fs.String("component", "", "component id")
	env := fs.String("environment", "local", "local or ci")
	root := fs.String("root", "", "repository root")
	cwd := fs.String("cwd", ".", "working directory")
	if err := fs.Parse(flagArgs); err != nil {
		return "", "", "", "", nil, 2
	}
	if *component == "" {
		return "", "", "", "", nil, usageError(stderr, "--component is required")
	}
	environment := domain.EnvironmentID(*env)
	if err := environment.Validate(); err != nil {
		return "", "", "", "", nil, fail(stderr, err)
	}
	if name == "set" {
		command = append([]string{*cwd}, command...)
	}
	return id, *component, environment, *root, command, 0
}

func runOverrideSet(args []string, stdout, stderr io.Writer) int {
	id, component, env, rootFlag, extra, code := parseOverrideSelector("set", args, stderr)
	if code != 0 {
		return code
	}
	if len(extra) < 2 {
		return usageError(stderr, "usage: skillwire override set <capability> --component <id> [--environment local|ci] [--cwd <dir>] -- <executable> [args...]")
	}
	cwd := extra[0]
	command := extra[1:]
	root, err := resolveRoot(rootFlag)
	if err != nil {
		return fail(stderr, err)
	}
	store := state.New(root)
	if _, err := store.LoadLock(); err != nil {
		return fail(stderr, fmt.Errorf("SkillWire is not initialized or the capability lock is unreadable: %w; run skillwire init first", err))
	}
	analysis, err := analyzeRepository(root)
	if err != nil {
		return fail(stderr, err)
	}
	if _, err := selectComponent(analysis, component); err != nil {
		return fail(stderr, err)
	}
	portableCWD := filepath.ToSlash(cwd)
	value := domain.Override{Capability: id, Component: component, Environment: env, Resolution: domain.ResolvedCommand{WorkingDirectory: portableCWD, Command: domain.Command{Executable: command[0], Arguments: command[1:]}}}
	if err := value.Validate(); err != nil {
		return fail(stderr, err)
	}
	workingPath := filepath.Join(root, filepath.FromSlash(portableCWD))
	info, err := os.Stat(workingPath)
	if err != nil {
		return fail(stderr, fmt.Errorf("override working directory %q is not available in the repository: %w", portableCWD, err))
	}
	if !info.IsDir() {
		return fail(stderr, fmt.Errorf("override working directory %q is not a directory", portableCWD))
	}
	items, err := store.LoadOverrides()
	if err != nil {
		return fail(stderr, err)
	}
	items, err = override.Set(items, value)
	if err != nil {
		return fail(stderr, err)
	}
	if err := store.WriteOverrides(items); err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintf(stdout, "Set override %s/%s/%s -> %s\n", id, component, env, formatVector(command))
	return 0
}

func runOverrideList(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("override list", flag.ContinueOnError)
	fs.SetOutput(stderr)
	rootFlag := fs.String("root", "", "repository root")
	jsonOut := fs.Bool("json", false, "JSON output")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	root, err := resolveRoot(*rootFlag)
	if err != nil {
		return fail(stderr, err)
	}
	items, err := state.New(root).LoadOverrides()
	if err != nil {
		return fail(stderr, err)
	}
	if *jsonOut {
		return writeJSON(stdout, stderr, items)
	}
	for _, o := range items {
		fmt.Fprintf(stdout, "%s\t%s\t%s\t%s\t%s\n", o.Capability, o.Component, o.Environment, o.Resolution.WorkingDirectory, formatVector(o.Resolution.Command.Vector()))
	}
	return 0
}
func runOverrideShow(args []string, stdout, stderr io.Writer) int {
	id, component, env, rootFlag, _, code := parseOverrideSelector("show", args, stderr)
	if code != 0 {
		return code
	}
	root, err := resolveRoot(rootFlag)
	if err != nil {
		return fail(stderr, err)
	}
	items, err := state.New(root).LoadOverrides()
	if err != nil {
		return fail(stderr, err)
	}
	o, ok := override.Find(items, id, component, env)
	if !ok {
		return fail(stderr, fmt.Errorf("override not found for %s/%s/%s", id, component, env))
	}
	return writeJSON(stdout, stderr, o)
}
func runOverrideRemove(args []string, stdout, stderr io.Writer) int {
	id, component, env, rootFlag, _, code := parseOverrideSelector("remove", args, stderr)
	if code != 0 {
		return code
	}
	root, err := resolveRoot(rootFlag)
	if err != nil {
		return fail(stderr, err)
	}
	store := state.New(root)
	items, err := store.LoadOverrides()
	if err != nil {
		return fail(stderr, err)
	}
	items, err = override.Remove(items, id, component, env)
	if err != nil {
		return fail(stderr, err)
	}
	if err := store.WriteOverrides(items); err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintf(stdout, "Removed override %s/%s/%s\n", id, component, env)
	return 0
}

func countStatuses(caps []domain.RepositoryCapability, componentCount int) (int, int, int) {
	var r, a, explicitUnsupported int
	for _, c := range caps {
		switch c.Resolution.Status {
		case domain.ResolutionResolved:
			r++
		case domain.ResolutionAmbiguous:
			a++
		case domain.ResolutionUnsupported:
			explicitUnsupported++
		}
	}
	total := componentCount * 2 * len(domain.AllCapabilities())
	u := total - r - a
	if explicitUnsupported > u {
		u = explicitUnsupported
	}
	if u < 0 {
		u = 0
	}
	return r, a, u
}
func writeJSON(stdout, stderr io.Writer, v any) int {
	data, err := codec.MarshalIndent(v)
	if err != nil {
		return fail(stderr, err)
	}
	stdout.Write(data)
	if len(data) == 0 || data[len(data)-1] != '\n' {
		fmt.Fprintln(stdout)
	}
	return 0
}
func fail(stderr io.Writer, err error) int            { fmt.Fprintln(stderr, err); return 1 }
func usageError(stderr io.Writer, message string) int { fmt.Fprintln(stderr, message); return 2 }

// runOverrideVerify is implemented with the verification milestone.
func runOverrideVerify(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return usageError(stderr, "capability is required")
	}
	merged := append([]string{args[0], "--override"}, args[1:]...)
	return runVerify(ctx, merged, stdin, stdout, stderr)
}

func sortedCapabilities(caps []domain.RepositoryCapability) {
	sort.Slice(caps, func(i, j int) bool {
		a, b := caps[i].Metadata, caps[j].Metadata
		if a.ID != b.ID {
			return a.ID < b.ID
		}
		if a.Component != b.Component {
			return a.Component < b.Component
		}
		return a.Environment < b.Environment
	})
}
