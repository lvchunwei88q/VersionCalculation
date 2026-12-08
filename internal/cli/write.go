package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// runWrite copies the version computed by the last `list` run into a file in the
// repository root, VERSION by default.
//
// This is the only place vcalc writes into the working tree, and it is always
// one way: the tool produces the file for other tools to read, it never reads it
// back. Nothing is created unless this command is called.
func runWrite(args []string, out io.Writer) int {
	fs := flag.NewFlagSet("write", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	name := fs.String("file", "VERSION", "file to write, relative to the repository root")
	if err := fs.Parse(args); err != nil {
		return usageFail(out, err)
	}
	if fs.NArg() > 0 {
		return usageFail(out, fmt.Errorf("write takes no arguments, got %q", fs.Arg(0)))
	}

	if *name == "" {
		return usageFail(out, fmt.Errorf("--file cannot be empty"))
	}
	if filepath.IsAbs(*name) {
		return usageFail(out, fmt.Errorf("--file must be relative to the repository root, got %q", *name))
	}

	root, err := repoRoot()
	if err != nil {
		return fail(out, err)
	}
	state, err := stateDir()
	if err != nil {
		return fail(out, err)
	}
	version, err := currentVersion(state)
	if err != nil {
		return fail(out, err)
	}

	target := filepath.Join(root, *name)
	if err := os.WriteFile(target, []byte(version.String()+"\n"), 0o644); err != nil {
		return fail(out, fmt.Errorf("cannot write %s: %w", target, err))
	}

	fmt.Fprintf(out, "wrote %s (%s)\n", target, version)
	return ExitOK
}
