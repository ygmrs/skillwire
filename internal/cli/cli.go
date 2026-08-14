package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"

	"github.com/ygmrs/skillwire/internal/buildinfo"
	"github.com/ygmrs/skillwire/internal/codec"
	"github.com/ygmrs/skillwire/internal/domain"
	"github.com/ygmrs/skillwire/schemas"
)

const usage = `SkillWire wires Agent Skills into repository-native engineering capabilities.

Usage:
  skillwire <command> [arguments]

Commands:
  init                        Initialize .skillwire/ and write the first lock
  inspect                     Analyze the repository without writing files
  refresh                     Refresh committed capability state
  components                  List discovered repository components
  resolve <capability>        Resolve a scoped repository capability
  explain <capability>        Explain selection and rejected alternatives
  override <verb>             Set, list, show, remove, or verify overrides
  verify <capability>         Explicitly verify a resolved command
  profile <verb>              Manage Agent Skills integration profiles
  export                      Render static coding-agent instructions
  serve --mcp                 Run the read-only MCP stdio server
  check                       Detect repository capability drift (non-executing)
  benchmark                   Run the SkillWire benchmark harness
  version                     Print build information
  schema list                 List embedded JSON schemas
  schema show <name>          Print an embedded JSON schema
  validate capability <file>  Validate a RepositoryCapability JSON document
  validate lock <file>        Validate a capabilities lock JSON document
  help                        Show this help
`

func Execute(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	return ExecuteWithInput(ctx, args, os.Stdin, stdout, stderr)
}

func ExecuteWithInput(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		_, _ = io.WriteString(stdout, usage)
		return 0
	}

	switch args[0] {
	case "version":
		return runVersion(args[1:], stdout, stderr)
	case "schema":
		return runSchema(args[1:], stdout, stderr)
	case "validate":
		return runValidate(args[1:], stdout, stderr)
	case "init":
		return runInit(ctx, args[1:], stdout, stderr)
	case "inspect":
		return runInspect(ctx, args[1:], stdout, stderr)
	case "refresh":
		return runRefresh(ctx, args[1:], stdout, stderr)
	case "components":
		return runComponents(ctx, args[1:], stdout, stderr)
	case "resolve":
		return runResolve(ctx, args[1:], stdout, stderr, false)
	case "explain":
		return runResolve(ctx, args[1:], stdout, stderr, true)
	case "override":
		return runOverride(ctx, args[1:], stdin, stdout, stderr)
	case "verify":
		return runVerify(ctx, args[1:], stdin, stdout, stderr)
	case "profile":
		return runProfile(ctx, args[1:], stdout, stderr)
	case "export":
		return runExport(ctx, args[1:], stdout, stderr)
	case "serve":
		return runServe(ctx, args[1:], stdin, stdout, stderr)
	case "check":
		return runCheck(ctx, args[1:], stdin, stdout, stderr)
	case "benchmark":
		return runBenchmark(ctx, args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}

func runVersion(args []string, stdout, stderr io.Writer) int {
	if len(args) > 1 || (len(args) == 1 && args[0] != "--json") {
		fmt.Fprintln(stderr, "usage: skillwire version [--json]")
		return 2
	}
	info := buildinfo.Current()
	if len(args) == 1 && args[0] == "--json" {
		data, err := codec.MarshalIndent(info)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		_, _ = stdout.Write(data)
		return 0
	}
	fmt.Fprintf(stdout, "skillwire %s (%s, %s) %s %s\n", info.Version, info.Commit, info.BuildDate, info.GoVersion, info.Platform)
	return 0
}

func runSchema(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && args[0] == "list" {
		names := schemas.Names()
		sort.Strings(names)
		for _, name := range names {
			fmt.Fprintln(stdout, name)
		}
		return 0
	}
	if len(args) == 2 && args[0] == "show" {
		data, ok := schemas.Get(args[1])
		if !ok {
			fmt.Fprintf(stderr, "unknown schema %q\n", args[1])
			return 1
		}
		_, _ = stdout.Write(data)
		if len(data) == 0 || data[len(data)-1] != '\n' {
			fmt.Fprintln(stdout)
		}
		return 0
	}
	fmt.Fprintln(stderr, "usage: skillwire schema list | skillwire schema show <name>")
	return 2
}

func runValidate(args []string, stdout, stderr io.Writer) int {
	if len(args) != 2 {
		fmt.Fprintln(stderr, "usage: skillwire validate capability|lock <file>")
		return 2
	}
	file, err := os.Open(args[1])
	if err != nil {
		fmt.Fprintf(stderr, "open %s: %v\n", args[1], err)
		return 1
	}
	defer file.Close()

	switch args[0] {
	case "capability":
		var capability domain.RepositoryCapability
		if err := codec.DecodeStrict(file, &capability); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if err := capability.Validate(); err != nil {
			fmt.Fprintf(stderr, "invalid capability: %v\n", err)
			return 1
		}
	case "lock":
		var lock domain.CapabilitiesLock
		if err := codec.DecodeStrict(file, &lock); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if err := lock.Validate(); err != nil {
			fmt.Fprintf(stderr, "invalid lock: %v\n", err)
			return 1
		}
	default:
		fmt.Fprintf(stderr, "unsupported validation target %q\n", args[0])
		return 2
	}

	result := map[string]any{"valid": true, "type": args[0], "file": args[1]}
	data, err := json.Marshal(result)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	fmt.Fprintln(stdout, string(data))
	return 0
}
