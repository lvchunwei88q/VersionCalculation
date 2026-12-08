// Package cli implements the vcalc command line interface.
//
// The layer is intentionally dependency free: io, os and os/exec are enough for
// a tool of this size, and a zero dependency module is a feature for something
// people are expected to `go install`.
package cli

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Exit codes. 0 and 1 are the usual success/failure pair, 2 is reserved for
// "you called me wrong", which is what shells and CI expect from a CLI.
const (
	ExitOK      = 0
	ExitFailure = 1
	ExitUsage   = 2
)

// ToolVersion is vcalc's own version, not the version of the project it inspects.
// It cannot be called Version: a package shares one namespace, and Version is
// already the four part type defined in store.go.
const ToolVersion = "1.0.0"

const usage = `vcalc - derive a software version from git history

usage:
  vcalc init             create the cache directory, asking before it clears it
  vcalc list             print every commit with its version
  vcalc version          print version information
  vcalc help             print this message

No file is read and nothing is configured: the oldest commit is 0.0.0.0 and each
later commit bumps it by its change type. ` + "`list`" + ` asks you once per commit what
that type was and remembers the answer inside .git/vcalc/types.
`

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
	case "init":
		return runInit(args[1:], in, out)
	case "list":
		return runList(args[1:], in, out)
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

// runInit creates the local cache directory inside .git.
//
// It writes no file and reads no file: there is no baseline to declare, because
// history starts at zero. If the cache already holds answers, init asks before
// throwing them away — they cannot be recomputed, only re-answered.
func runInit(args []string, in io.Reader, out io.Writer) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if err := fs.Parse(args); err != nil {
		return usageFail(out, err)
	}
	if fs.NArg() > 0 {
		return usageFail(out, fmt.Errorf("init takes no arguments, got %q", fs.Arg(0)))
	}

	root, err := repoRoot()
	if err != nil {
		return fail(out, err)
	}

	cache, err := cacheDir()
	if err != nil {
		return fail(out, err)
	}

	fmt.Fprintf(out, "initialised %s\n", root)
	fmt.Fprintf(out, "  cache  %s\n", cache)

	answers, err := cacheEntries(cache)
	if err != nil {
		return fail(out, err)
	}
	if len(answers) > 0 {
		fmt.Fprintf(out, "\nthe cache already holds %d answer(s)\n", len(answers))
		yes, err := confirm(in, out, "delete them and start over? [y/N] ")
		if err != nil {
			return fail(out, err)
		}
		if !yes {
			fmt.Fprintf(out, "keeping %d answer(s)\n", len(answers))
			return ExitOK
		}
		if err := clearCache(cache, answers); err != nil {
			return fail(out, err)
		}
		fmt.Fprintf(out, "deleted %d answer(s)\n", len(answers))
	}

	fmt.Fprintf(out, "\noldest commit is %s, every later commit bumps it by its change type\n", BaseVersion)
	fmt.Fprintf(out, "next: vcalc list\n")
	return ExitOK
}

// confirm asks a yes/no question. Anything other than an explicit yes — an empty
// line, "n", or input running out — is a no, because the action it guards is
// destructive.
func confirm(in io.Reader, out io.Writer, question string) (bool, error) {
	fmt.Fprint(out, question)

	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && line == "" {
		return false, nil // no input at all: treat as "no"
	}

	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true, nil
	default:
		return false, nil
	}
}

// cacheEntries lists the answer files, one per classified commit.
func cacheEntries(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("cannot read cache %s: %w", dir, err)
	}

	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

func clearCache(dir string, names []string) error {
	for _, name := range names {
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			return fmt.Errorf("cannot delete %s: %w", name, err)
		}
	}
	return nil
}

// runList prints every commit with the version it would have.
//
// The version is a fold over the history: the oldest commit gets BaseVersion,
// and each later commit bumps it by its change type. So the answer for a commit
// depends only on the commits before it, which is what makes it stable.
func runList(args []string, in io.Reader, out io.Writer) int {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	if err := fs.Parse(args); err != nil {
		return usageFail(out, err)
	}
	if fs.NArg() > 0 {
		return usageFail(out, fmt.Errorf("list takes no arguments, got %q", fs.Arg(0)))
	}

	cache, err := cacheDir()
	if err != nil {
		return fail(out, err)
	}
	commits, err := commitLog()
	if err != nil {
		return fail(out, err)
	}
	if len(commits) == 0 {
		return fail(out, fmt.Errorf("this repository has no commits yet"))
	}

	version := BaseVersion

	reader := bufio.NewReader(in)

	// Phase 1: collect the answers still missing. Nothing is printed as a table
	// yet, so the questions and the report never interleave.
	asked := 0
	for i, c := range commits {
		if i == 0 {
			continue // the oldest commit is the baseline, it takes no type
		}
		if _, ok := readType(cache, c.Hash); ok {
			continue
		}
		if _, err := classify(reader, cache, c, i+1, len(commits), out); err != nil {
			return fail(out, err)
		}
		asked++
	}
	if asked > 0 {
		fmt.Fprintf(out, "\n")
	}

	// Phase 2: fold the types into versions and print the report.
	fmt.Fprintf(out, "%-8s  %-12s  %-9s  %s\n", "COMMIT", "VERSION", "TYPE", "SUBJECT")
	for i, c := range commits {
		label := "base"
		if i > 0 {
			t, ok := readType(cache, c.Hash)
			if !ok {
				return fail(out, fmt.Errorf("commit %s has no change type, run `vcalc list` again", c.Short))
			}
			version = version.Bump(t)
			label = string(t)
		}
		fmt.Fprintf(out, "%-8s  %-12s  %-9s  %s\n", c.Short, version, label, c.Subject)
	}

	fmt.Fprintf(out, "\n%d commits, latest version %s\n", len(commits), version)
	return ExitOK
}

// classify returns the change type of a commit, asking the user when it is not
// in the cache yet. The answer is stored immediately, so an interrupted run
// resumes where it stopped and no question is ever asked twice.
//
// number is the 1 based position of the commit in history, so the prompt can
// tell the user how far along the walk is.
func classify(reader *bufio.Reader, cache string, c commit, number, total int, out io.Writer) (ChangeType, error) {
	if t, ok := readType(cache, c.Hash); ok {
		return t, nil
	}

	t, err := askType(reader, c, number, total, out)
	if err != nil {
		return "", err
	}
	if err := writeType(cache, c.Hash, t); err != nil {
		return "", err
	}
	return t, nil
}

// askType is the interactive prompt. It re-asks on bad input instead of
// aborting, and reports a clear error when input runs out (piped stdin, Ctrl-D).
func askType(reader *bufio.Reader, c commit, number, total int, out io.Writer) (ChangeType, error) {
	fmt.Fprintf(out, "\n[%d/%d]  %s  %s\n", number, total, c.Short, c.Subject)

	for {
		fmt.Fprint(out, "  change type  [1]breaking [2]api [3]fix [4]debug [5]chore (default 5): ")

		line, err := reader.ReadString('\n')
		if err != nil && line == "" {
			return "", fmt.Errorf("no answer for %s, cd into a terminal and run `vcalc list` again", c.Short)
		}

		switch strings.TrimSpace(line) {
		case "", "5":
			return TypeChore, nil
		case "1":
			return TypeBreaking, nil
		case "2":
			return TypeAPI, nil
		case "3":
			return TypeFix, nil
		case "4":
			return TypeDebug, nil
		}

		// Trim first: ParseChangeType quotes what it was given, and nobody wants
		// a stray \n inside the error message.
		t, perr := ParseChangeType(strings.TrimSpace(line))
		if perr != nil {
			fmt.Fprintf(out, "  %v\n", perr)
			continue
		}
		return t, nil
	}
}
