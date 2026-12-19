// Command sit is a lazygit-style terminal UI for git.
package main

import (
	"os"

	"github.com/bluespada/sit/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
