package cli

import (
	"context"
	"flag"
	"fmt"
	"io"

	"github.com/ygmrs/skillwire/internal/mcp"
)

func runServe(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	enabled := fs.Bool("mcp", false, "serve MCP over stdio")
	rootFlag := fs.String("root", "", "repository root")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if !*enabled {
		return usageError(stderr, "usage: skillwire serve --mcp [--root <path>]")
	}
	root, err := resolveRoot(*rootFlag)
	if err != nil {
		return fail(stderr, err)
	}
	if err := mcp.New(root).Serve(ctx, stdin, stdout, stderr); err != nil && err != context.Canceled {
		fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}
