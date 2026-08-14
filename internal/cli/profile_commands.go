package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ygmrs/skillwire/internal/domain"
	"github.com/ygmrs/skillwire/internal/profile"
	"github.com/ygmrs/skillwire/internal/render"
	"github.com/ygmrs/skillwire/internal/state"
)

func runProfile(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return usageError(stderr, "usage: skillwire profile enable|validate|list|show|disable")
	}
	switch args[0] {
	case "enable":
		return runProfileEnable(ctx, args[1:], stdout, stderr)
	case "validate":
		return runProfileValidate(ctx, args[1:], stdout, stderr)
	case "list":
		return runProfileList(args[1:], stdout, stderr)
	case "show":
		return runProfileShow(args[1:], stdout, stderr)
	case "disable":
		return runProfileDisable(args[1:], stdout, stderr)
	default:
		return usageError(stderr, "usage: skillwire profile enable|validate|list|show|disable")
	}
}

func runProfileEnable(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	pack := profile.BuiltinPack
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		pack = args[0]
		args = args[1:]
	}
	if pack != profile.BuiltinPack {
		return fail(stderr, fmt.Errorf("v0.1 ships one built-in pack integration: %s", profile.BuiltinPack))
	}
	fs := flag.NewFlagSet("profile enable", flag.ContinueOnError)
	fs.SetOutput(stderr)
	rootFlag := fs.String("root", "", "repository root")
	skillDir := fs.String("skill-dir", "", "explicit installed skill directory or pack root")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	root, err := resolveRoot(*rootFlag)
	if err != nil {
		return fail(stderr, err)
	}
	installations, diagnostics := profile.Locate(ctx, root, *skillDir)
	for _, d := range diagnostics {
		fmt.Fprintf(stderr, "locator warning: %s\n", d)
	}
	locked, err := profile.BuildLockedProfiles(root, installations)
	if err != nil {
		return fail(stderr, err)
	}
	store := state.New(root)
	current, err := store.LoadProfiles()
	if err != nil {
		return fail(stderr, err)
	}
	current.Profiles = locked
	sort.Slice(current.Profiles, func(i, j int) bool { return current.Profiles[i].Name < current.Profiles[j].Name })
	if err := store.WriteProfiles(current); err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintf(stdout, "Enabled %d SkillWire profiles for %s\n", len(locked), pack)
	for _, p := range locked {
		fmt.Fprintf(stdout, "  %s -> %s\n", p.Name, p.Target.Path)
	}
	return 0
}

func runProfileValidate(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("profile validate", flag.ContinueOnError)
	fs.SetOutput(stderr)
	rootFlag := fs.String("root", "", "repository root")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	root, err := resolveRoot(*rootFlag)
	if err != nil {
		return fail(stderr, err)
	}
	store := state.New(root)
	lock, err := store.LoadProfiles()
	if err != nil {
		return fail(stderr, err)
	}
	validated, issues := profile.ValidateLocked(root, lock.Profiles)
	lock.Profiles = validated
	if err := store.WriteProfiles(lock); err != nil {
		return fail(stderr, err)
	}
	for _, p := range validated {
		status := "compatible"
		if !p.Compatible {
			status = "incompatible"
		}
		fmt.Fprintf(stdout, "%s\t%s\t%s\n", p.Name, status, p.Target.SkillName)
	}
	for _, issue := range issues {
		fmt.Fprintf(stderr, "profile issue: %s\n", issue)
	}
	if len(issues) > 0 {
		return 1
	}
	return 0
}
func runProfileList(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("profile list", flag.ContinueOnError)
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
	lock, err := state.New(root).LoadProfiles()
	if err != nil {
		return fail(stderr, err)
	}
	if *jsonOut {
		return writeJSON(stdout, stderr, lock.Profiles)
	}
	for _, p := range lock.Profiles {
		fmt.Fprintf(stdout, "%s\t%s\t%v\t%s\n", p.Name, p.Target.SkillName, p.Compatible, p.Target.Path)
	}
	return 0
}
func runProfileShow(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return usageError(stderr, "usage: skillwire profile show <name> [--root <path>]")
	}
	name := args[0]
	fs := flag.NewFlagSet("profile show", flag.ContinueOnError)
	fs.SetOutput(stderr)
	rootFlag := fs.String("root", "", "repository root")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	root, err := resolveRoot(*rootFlag)
	if err != nil {
		return fail(stderr, err)
	}
	lock, err := state.New(root).LoadProfiles()
	if err != nil {
		return fail(stderr, err)
	}
	for _, p := range lock.Profiles {
		if p.Name == name {
			return writeJSON(stdout, stderr, p)
		}
	}
	return fail(stderr, fmt.Errorf("profile %q not enabled", name))
}
func runProfileDisable(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("profile disable", flag.ContinueOnError)
	fs.SetOutput(stderr)
	rootFlag := fs.String("root", "", "repository root")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	root, err := resolveRoot(*rootFlag)
	if err != nil {
		return fail(stderr, err)
	}
	store := state.New(root)
	lock, err := store.LoadProfiles()
	if err != nil {
		return fail(stderr, err)
	}
	lock.Profiles = []domain.LockedProfile{}
	if err := store.WriteProfiles(lock); err != nil {
		return fail(stderr, err)
	}
	fmt.Fprintln(stdout, "Disabled all SkillWire Agent Skills profiles.")
	return 0
}

func runExport(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	_ = ctx
	fs := flag.NewFlagSet("export", flag.ContinueOnError)
	fs.SetOutput(stderr)
	targetFlag := fs.String("target", "", "claude, cursor, or agents-md")
	rootFlag := fs.String("root", "", "repository root")
	output := fs.String("output", "", "write raw generated instructions to this path instead of stdout")
	writeDefault := fs.Bool("write", false, "install/update the target's repository-native instruction file")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *writeDefault && *output != "" {
		return fail(stderr, fmt.Errorf("--write and --output are mutually exclusive"))
	}
	target := render.Target(*targetFlag)
	if err := target.Validate(); err != nil {
		return fail(stderr, err)
	}
	root, err := resolveRoot(*rootFlag)
	if err != nil {
		return fail(stderr, err)
	}
	store := state.New(root)
	lock, err := store.LoadLock()
	if err != nil {
		return fail(stderr, err)
	}
	data, err := render.Render(target, lock)
	if err != nil {
		return fail(stderr, err)
	}

	path := *output
	managedInstall := false
	if *writeDefault {
		path, err = render.DefaultInstallPath(target)
		if err != nil {
			return fail(stderr, err)
		}
		managedInstall = render.UsesManagedBlock(target)
	}
	if path == "" {
		_, _ = stdout.Write(data)
		return 0
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, filepath.FromSlash(path))
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fail(stderr, err)
	}

	writeData := data
	if managedInstall {
		existing, readErr := os.ReadFile(path)
		if readErr != nil && !os.IsNotExist(readErr) {
			return fail(stderr, readErr)
		}
		writeData, err = render.UpdateManagedDocument(existing, data)
		if err != nil {
			return fail(stderr, err)
		}
	}
	if err := os.WriteFile(path, writeData, 0o644); err != nil {
		return fail(stderr, err)
	}

	profiles, err := store.LoadProfiles()
	if err != nil {
		return fail(stderr, err)
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		rel = path
	}
	rel = filepath.ToSlash(rel)
	record := domain.GeneratedExport{Target: string(target), Path: rel, Fingerprint: render.Fingerprint(data)}
	found := false
	for i, e := range profiles.Exports {
		if e.Target == record.Target && e.Path == record.Path {
			profiles.Exports[i] = record
			found = true
		}
	}
	if !found {
		profiles.Exports = append(profiles.Exports, record)
	}
	sort.Slice(profiles.Exports, func(i, j int) bool {
		if profiles.Exports[i].Target != profiles.Exports[j].Target {
			return profiles.Exports[i].Target < profiles.Exports[j].Target
		}
		return profiles.Exports[i].Path < profiles.Exports[j].Path
	})
	if err := store.WriteProfiles(profiles); err != nil {
		return fail(stderr, err)
	}
	verb := "Wrote"
	if *writeDefault {
		verb = "Installed"
	}
	fmt.Fprintf(stdout, "%s %s export at %s\n", verb, target, rel)
	return 0
}
