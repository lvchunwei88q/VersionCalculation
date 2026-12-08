package cli

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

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
		fmt.Fprintf(out, "\nthe cache already holds %s\n", count(len(answers), "answer"))
		yes, err := confirm(in, out, "delete them and start over? [y/N] ")
		if err != nil {
			return fail(out, err)
		}
		if !yes {
			fmt.Fprintf(out, "keeping %s\n", count(len(answers), "answer"))
			return ExitOK
		}
		if err := clearCache(cache, answers); err != nil {
			return fail(out, err)
		}
		fmt.Fprintf(out, "deleted %s\n", count(len(answers), "answer"))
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

// cacheEntries lists the answer files, one per classified commit. Reading the
// directory is enough: the file names are the shas, and init does not care what
// is inside them.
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

// clearCache deletes the given answer files one by one. The directory itself
// stays, so its permissions and location are untouched.
func clearCache(dir string, names []string) error {
	for _, name := range names {
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			return fmt.Errorf("cannot delete %s: %w", name, err)
		}
	}
	return nil
}
