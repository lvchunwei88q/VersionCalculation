package cli

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"strings"
)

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

	// Phase 2: fold the types into versions, print the report and save a copy of
	// it next to the cache.
	var b strings.Builder
	fmt.Fprintf(&b, "%-8s  %-12s  %-9s  %s\n", "COMMIT", "VERSION", "TYPE", "SUBJECT")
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
		fmt.Fprintf(&b, "%-8s  %-12s  %-9s  %s\n", c.Short, version, label, c.Subject)
	}
	fmt.Fprintf(&b, "\n%s, latest version %s\n", count(len(commits), "commit"), version)

	fmt.Fprint(out, b.String())

	state, err := stateDir()
	if err != nil {
		return fail(out, err)
	}
	logPath, versionPath, err := saveReport(state, b.String(), version)
	if err != nil {
		return fail(out, err)
	}
	fmt.Fprintf(out, "saved %s\n", logPath)
	fmt.Fprintf(out, "      %s\n", versionPath)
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
