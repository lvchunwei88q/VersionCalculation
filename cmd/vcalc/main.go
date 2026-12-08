// Command vcalc derives a software version from git history.
package main

import (
	"os"

	"vcalc/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdin, os.Stdout))
}
