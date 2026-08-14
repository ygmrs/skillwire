package main

import (
	"context"
	"os"

	"github.com/ygmrs/skillwire/internal/cli"
)

func main() {
	os.Exit(cli.Execute(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
}
