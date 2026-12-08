// Package cli implements the vcalc command line interface.
package cli

import (
	"fmt"
	"io"
	"runtime"
)

// Version is vcalc's own version, not the version of the project it inspects.
const Version = "0.1.0"

// usage is the whole help text. It stays a string until the CLI grows flags.
const usage = `vcalc - derive a software version from git history

usage:
  vcalc              print version information
  vcalc --version    print version information
  vcalc --help       print this message
`

// Run is the entry point of the whole CLI. It returns the process exit code
// instead of calling os.Exit, so it can be tested without spawning a process.
func Run(args []string, out io.Writer) int {
	for _, a := range args {
		if a == "-h" || a == "--help" {
			fmt.Fprint(out, usage)
			return 0
		}
	}

	fmt.Fprintf(out, "vcalc %s (%s %s/%s)\n", Version, runtime.Version(), runtime.GOOS, runtime.GOARCH)
	return 0
}
