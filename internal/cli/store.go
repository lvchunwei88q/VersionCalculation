package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// BaseVersion is the version of the oldest commit. History starts at zero:
// there is no file to read, no baseline to configure and nothing to keep in
// sync. The version of any commit is therefore fully determined by the change
// types of the commits before it.
var BaseVersion = Version{}

// ChangeType is a human decision, never something vcalc guesses.
type ChangeType string

const (
	TypeBreaking ChangeType = "breaking" // Incompatible change: first position 1
	TypeAPI      ChangeType = "api"      // External API changes: second position +1
	TypeFix      ChangeType = "fix"      // Bug fixes: third position +1
	TypeDebug    ChangeType = "debug"    // Debugging/temporary changes: fourth position +1
	TypeChore    ChangeType = "chore"    // Documentation, build, refactoring: fourth position +1
)

// typeAliases lets the user type what feels natural instead of the canonical
// five names. Convention words from common commit styles are included.
var typeAliases = map[string]ChangeType{
	"breaking": TypeBreaking, "major": TypeBreaking, "break": TypeBreaking,

	"api": TypeAPI, "feat": TypeAPI, "feature": TypeAPI, "minor": TypeAPI,

	"fix": TypeFix, "bug": TypeFix, "bugfix": TypeFix, "hotfix": TypeFix, "patch": TypeFix,

	"debug": TypeDebug,

	"chore": TypeChore, "docs": TypeChore, "doc": TypeChore, "refactor": TypeChore,
	"test": TypeChore, "ci": TypeChore, "build": TypeChore, "style": TypeChore,
}

// ParseChangeType resolves a word or alias. Case and surrounding spaces are
// ignored so "Fix" and " fix " both work.
func ParseChangeType(s string) (ChangeType, error) {
	t, ok := typeAliases[strings.ToLower(strings.TrimSpace(s))]
	if !ok {
		return "", fmt.Errorf("unknown change type %q: want breaking|api|fix|debug|chore", s)
	}
	return t, nil
}

// Version is the four part version vcalc works with, e.g. 0.3.5.20.
// Four parts rather than SemVer's three: the last one moves on every ordinary
// commit, so a debug build never looks like a release.
type Version struct {
	Major int
	Minor int
	Patch int
	Build int
}

// ParseVersion accepts "0.1.0.0" and "v0.1.0.0".
func ParseVersion(s string) (Version, error) {
	s = strings.TrimPrefix(strings.TrimSpace(s), "v")
	parts := strings.Split(s, ".")
	if len(parts) != 4 {
		return Version{}, fmt.Errorf("version %q must have four parts, e.g. 0.1.0.0", s)
	}

	var n [4]int
	for i, p := range parts {
		v, err := strconv.Atoi(p)
		if err != nil || v < 0 {
			return Version{}, fmt.Errorf("version %q: %q is not a number", s, p)
		}
		n[i] = v
	}
	return Version{Major: n[0], Minor: n[1], Patch: n[2], Build: n[3]}, nil
}

func (v Version) String() string {
	return fmt.Sprintf("%d.%d.%d.%d", v.Major, v.Minor, v.Patch, v.Build)
}

// Bump returns the next version for a change type. Bumping a high part resets
// everything below it, so versions always move forward.
func (v Version) Bump(t ChangeType) Version {
	switch t {
	case TypeBreaking:
		return Version{Major: v.Major + 1}
	case TypeAPI:
		return Version{Major: v.Major, Minor: v.Minor + 1}
	case TypeFix:
		return Version{Major: v.Major, Minor: v.Minor, Patch: v.Patch + 1}
	default: // debug, chore
		return Version{Major: v.Major, Minor: v.Minor, Patch: v.Patch, Build: v.Build + 1}
	}
}

// stateDir returns the directory vcalc owns inside .git.
//
// It lives inside .git, so it is never tracked, never shows up in git status and
// needs no .gitignore entry. Losing it only costs re-answering; the versions can
// always be recomputed from scratch.
func stateDir() (string, error) {
	dir, err := gitDir()
	if err != nil {
		return "", err
	}
	path := filepath.Join(dir, "vcalc")
	if err := os.MkdirAll(path, 0o755); err != nil {
		return "", fmt.Errorf("cannot create %s: %w", path, err)
	}
	return path, nil
}

// cacheDir returns the directory holding one file per classified commit.
func cacheDir() (string, error) {
	state, err := stateDir()
	if err != nil {
		return "", err
	}
	path := filepath.Join(state, "types")
	if err := os.MkdirAll(path, 0o755); err != nil {
		return "", fmt.Errorf("cannot create cache %s: %w", path, err)
	}
	return path, nil
}

// saveReport stores the last report and the version it ended with, so the result
// of a run can be read later without asking the questions again.
func saveReport(state, report string, v Version) (logPath, versionPath string, err error) {
	logPath = filepath.Join(state, "list.log")
	versionPath = filepath.Join(state, "v")

	if err := os.WriteFile(logPath, []byte(report), 0o644); err != nil {
		return "", "", fmt.Errorf("cannot write %s: %w", logPath, err)
	}
	if err := os.WriteFile(versionPath, []byte(v.String()+"\n"), 0o644); err != nil {
		return "", "", fmt.Errorf("cannot write %s: %w", versionPath, err)
	}
	return logPath, versionPath, nil
}

// currentVersion reads the version left behind by the last successful list run.
func currentVersion(state string) (Version, error) {
	path := filepath.Join(state, "v")
	b, err := os.ReadFile(path)
	if err != nil {
		return Version{}, fmt.Errorf("no version computed yet, run `vcalc list` first")
	}
	return ParseVersion(string(b))
}

// readType looks up the change type of one commit. One file per commit keeps
// the cache merge friendly if it is ever synced between machines.
func readType(dir, hash string) (ChangeType, bool) {
	b, err := os.ReadFile(filepath.Join(dir, hash))
	if err != nil {
		return "", false
	}
	t, err := ParseChangeType(string(b))
	if err != nil {
		return "", false
	}
	return t, true
}

func writeType(dir, hash string, t ChangeType) error {
	path := filepath.Join(dir, hash)
	if err := os.WriteFile(path, []byte(t+"\n"), 0o644); err != nil {
		return fmt.Errorf("cannot write %s: %w", path, err)
	}
	return nil
}
