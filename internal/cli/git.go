package cli

import (
	"bytes"
	"fmt"
	"io"
	"os/exec"
	"strings"
)

// git runs git in the current working directory and returns its trimmed stdout.
// Every git call in vcalc goes through here, so there is exactly one place that
// knows how to start a child process.
func git(args ...string) (string, error) {
	return gitIn("", nil, args...)
}

// gitIn runs git in dir. An empty dir means the current directory, which is
// what the commands that inspect the managed repository want. The store mirror
// is a separate repository, so it always passes its own path.
//
// stdin may be nil. It exists for the one plumbing command that reads a stream
// (mktree), and keeping it here means there is still a single child process
// helper rather than a second copy with its own error handling.
func gitIn(dir string, stdin io.Reader, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	if dir != "" {
		cmd.Dir = dir
	}
	if stdin != nil {
		cmd.Stdin = stdin
	}

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return "", fmt.Errorf("git %s: %s", strings.Join(args, " "), msg)
	}
	return strings.TrimSpace(stdout.String()), nil
}

// repoRoot returns the top level directory of the repository.
func repoRoot() (string, error) {
	out, err := git("rev-parse", "--show-toplevel")
	if err != nil {
		return "", fmt.Errorf("not inside a git repository")
	}
	return out, nil
}

// gitDir returns the .git directory as an absolute path. It is not always
// "<root>/.git": linked worktrees and submodules keep it elsewhere, and
// --absolute-git-dir resolves all of those cases for us.
func gitDir() (string, error) {
	out, err := git("rev-parse", "--absolute-git-dir")
	if err != nil {
		return "", fmt.Errorf("not inside a git repository")
	}
	return out, nil
}

// commit is one entry of `git log`. The subject is the first line of the
// message, which is what `vcalc list` shows.
type commit struct {
	Hash    string // full object name
	Short   string // abbreviated, what the user sees
	Subject string
}

// commitLog returns every commit reachable from HEAD, oldest first.
func commitLog() ([]commit, error) {
	// A repository that has never been committed to has no HEAD at all. That is
	// a state, not a failure, and git log would report it as a fatal error, so
	// check first and let the caller produce its own message.
	if _, err := git("rev-parse", "--verify", "HEAD"); err != nil {
		return nil, nil
	}

	// %x00 is a NUL byte: it cannot appear in a sha or a subject, so it is a
	// safe field separator.
	out, err := git("log", "--reverse", "--format=%H%x00%h%x00%s")
	if err != nil {
		return nil, err
	}
	if out == "" {
		return nil, nil // empty repository, no commits yet
	}

	lines := strings.Split(out, "\n")
	commits := make([]commit, 0, len(lines))
	for _, line := range lines {
		if line == "" {
			continue
		}
		fields := strings.SplitN(line, "\x00", 3)
		if len(fields) != 3 {
			continue
		}
		commits = append(commits, commit{Hash: fields[0], Short: fields[1], Subject: fields[2]})
	}
	return commits, nil
}
