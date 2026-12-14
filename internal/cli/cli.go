// Package cli implements the vcalc command line interface.
//
// The layer is intentionally dependency free: io, os and os/exec are enough for
// a tool of this size, and a zero dependency module is a feature for something
// people are expected to `go install`.
//
// Files in this package:
//
//	cli.go    dispatch, exit codes, usage text
//	config.go the vcalc.conf file next to the executable
//	init.go   the init command
//	list.go   the list command and the interactive prompt
//	sync.go   the sync command and the store file format
//	write.go  the write command, the only one that touches the working tree
//	git.go    the git child process layer
//	store.go  change types, the version type, the cache on disk
package cli

import (
	"fmt"
	"io"
	"runtime"
	"strings"

	"vcalc"
)

// Exit codes. 0 and 1 are the usual success/failure pair, 2 is reserved for
// "you called me wrong", which is what shells and CI expect from a CLI.
const (
	ExitOK      = 0
	ExitFailure = 1
	ExitUsage   = 2
)

// ToolVersion is vcalc's own version, taken from the VERSION file of this
// project at build time (see version.go at the module root).
//
// It cannot be called Version: a package shares one namespace, and Version is
// already the four part type defined in store.go. It also cannot be a constant
// any more, because it now comes from an embedded file rather than the source.
var ToolVersion = toolVersion()

func toolVersion() string {
	v := strings.TrimSpace(vcalc.VERSION)
	if v == "" {
		return "unknown"
	}
	return v
}

const usage = `vcalc - derive a software version from git history

usage:
  vcalc store            print the configured store repository
  vcalc store <url>      remember a store repository (written to vcalc.conf)
  vcalc sync             mirror the store, then publish local answers
  vcalc init             create the cache directory, asking before it clears it
  vcalc list             print every commit with its version
  vcalc write            copy the last computed version into ./VERSION
  vcalc write --file X   ... into ./X instead
  vcalc version          print version information
  vcalc help             print this message

The oldest commit is 0.0.0.0 and each later commit bumps it by its change type.
` + "`list`" + ` asks you once per commit what that type was and remembers the answer
inside .git/vcalc/types.

` + "`sync`" + ` copies the store repository into a local mirror, creates the branch
named ` + "`root-<sha12>`" + ` of this project's first commit when it is missing, and
pushes the answers the store does not have yet. It never runs on its own: the
store is only updated when you ask for it.
`

// fail prints an error the way the rest of the toolchain does and returns the
// failure code, so handlers can `return fail(out, err)` in one line.
func fail(out io.Writer, err error) int {
	fmt.Fprintf(out, "vcalc: %v\n", err)
	return ExitFailure
}

// usageFail is for errors caused by how the command was called.
func usageFail(out io.Writer, err error) int {
	fmt.Fprintf(out, "vcalc: %v\n", err)
	return ExitUsage
}

// count formats "1 commit" / "4 commits" without the usual "(s)" noise.
func count(n int, word string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, word)
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// Run is the entry point of the whole CLI. It returns the process exit code
// instead of calling os.Exit, so it can be tested without spawning a process.
//
// `in` is passed in for the same reason `out` is: the interactive prompt can be
// driven from a test with a strings.Reader instead of a real terminal.
func Run(args []string, in io.Reader, out io.Writer) int {
	if len(args) == 0 {
		fmt.Fprint(out, usage)
		return ExitOK
	}

	switch args[0] {
	case "store":
		return runStore(args[1:], out)
	case "sync":
		return runSync(args[1:], out)
	case "init":
		return runInit(args[1:], in, out)
	case "list":
		return runList(args[1:], in, out)
	case "write":
		return runWrite(args[1:], out)
	case "version", "-v", "--version":
		fmt.Fprintf(out, "vcalc %s (%s %s/%s)\n", ToolVersion, runtime.Version(), runtime.GOOS, runtime.GOARCH)
		return ExitOK
	case "help", "-h", "--help":
		fmt.Fprint(out, usage)
		return ExitOK
	default:
		fmt.Fprintf(out, "vcalc: unknown command %q\n\n%s", args[0], usage)
		return ExitUsage
	}
}
