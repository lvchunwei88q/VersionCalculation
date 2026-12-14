package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// typesFile is the only file a store branch carries. One branch per managed
// repository, one file per branch: reading a branch is a single `git show`, and
// writing it is a single commit whose parent is the previous contents.
const typesFile = "types.txt"

// typesHeader records the bump rules the file was produced with. The answers in
// the file stay true if the rules change, but the versions they produce do not,
// so an old branch must be readable as old rather than silently reapplied.
const typesHeader = "# vcalc types, algo=1"

// storeMirrorDir is where the store repository is cloned locally.
//
// It is a cache, not data: losing it costs one clone. So it goes in the OS cache
// directory rather than next to the executable, which may be read only.
func storeMirrorDir() (string, error) {
	root, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("cannot locate a cache directory: %w", err)
	}
	return filepath.Join(root, "vcalc", "store.git"), nil
}

// ensureMirror clones the store if it is not there yet and returns its path.
//
// The clone is bare on purpose. The mirror serves every managed repository at
// once and is never worked in: branches are read with `git show` and written
// with plumbing, so no working tree is needed and nothing has to be checked out
// before switching between projects.
func ensureMirror(url string) (dir string, cloned bool, err error) {
	dir, err = storeMirrorDir()
	if err != nil {
		return "", false, err
	}

	if _, statErr := os.Stat(filepath.Join(dir, "HEAD")); statErr == nil {
		return dir, false, nil
	}

	// A clone interrupted halfway leaves a directory without HEAD, and git
	// refuses to clone into a non empty one. Clear it and start over.
	if _, statErr := os.Stat(dir); statErr == nil {
		if err := os.RemoveAll(dir); err != nil {
			return "", false, fmt.Errorf("cannot clear the broken mirror %s: %w", dir, err)
		}
	}

	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return "", false, fmt.Errorf("cannot create %s: %w", filepath.Dir(dir), err)
	}

	if _, err := git("clone", "--bare", "--quiet", url, dir); err != nil {
		return "", false, err
	}
	return dir, true, nil
}

// rootCommit returns the first commit of the managed repository.
//
// It is the identity of the project in the store: paths differ per machine and
// per user, a root sha does not. Renaming a directory or cloning elsewhere keeps
// the same branch.
func rootCommit() (string, error) {
	// Distinguish "not a repository" from "an empty repository": both make the
	// lookups below fail, and they need different advice.
	if _, err := repoRoot(); err != nil {
		return "", err
	}

	// In a shallow clone --max-parents=0 returns the shallow boundary, not the
	// real root, so the branch name would silently point at the wrong commit.
	if shallow, err := git("rev-parse", "--is-shallow-repository"); err == nil && shallow == "true" {
		return "", fmt.Errorf("this repository is a shallow clone, so its root commit is unknown; fetch the full history first")
	}

	if _, err := git("rev-parse", "--verify", "--quiet", "HEAD"); err != nil {
		return "", fmt.Errorf("this repository has no commits yet")
	}

	out, err := git("rev-list", "--max-parents=0", "HEAD")
	if err != nil {
		return "", err
	}

	for _, line := range strings.Split(out, "\n") {
		if line = strings.TrimSpace(line); isFullHash(line) {
			return line, nil
		}
	}
	return "", fmt.Errorf("cannot find the root commit of this repository")
}

// storeBranch maps a root commit to its branch name. Twelve hex digits is the
// usual abbreviation length and stays readable in `git branch` output.
func storeBranch(root string) string {
	if len(root) > 12 {
		root = root[:12]
	}
	return "root-" + root
}

// branchTip returns the commit a branch points at, and whether it exists.
func branchTip(dir, branch string) (string, bool) {
	out, err := gitIn(dir, nil, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch)
	if err != nil {
		return "", false
	}
	return out, true
}

// readStoreTypes reads types.txt out of one branch of the mirror.
func readStoreTypes(dir, branch string) (map[string]ChangeType, error) {
	out, err := gitIn(dir, nil, "show", branch+":"+typesFile)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s from branch %s: %w", typesFile, branch, err)
	}
	return parseTypesFile(out)
}

// commitTypes writes the map as a new commit on branch, parented on previous so
// the branch has a history instead of a single rewritten commit. An empty
// previous creates the root commit of a branch that did not exist before.
func commitTypes(dir, branch string, types map[string]ChangeType, previous string) error {
	f, err := os.CreateTemp("", "vcalc-types-*.txt")
	if err != nil {
		return fmt.Errorf("cannot create a temporary file: %w", err)
	}
	defer os.Remove(f.Name())

	if _, err := f.WriteString(formatTypesFile(types)); err != nil {
		f.Close()
		return fmt.Errorf("cannot write %s: %w", f.Name(), err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("cannot write %s: %w", f.Name(), err)
	}

	blob, err := gitIn(dir, nil, "hash-object", "-w", f.Name())
	if err != nil {
		return err
	}

	// mktree reads "<mode> <type> <object>\t<path>" lines on stdin and is the
	// shortest way to build a one file tree without a working directory.
	entry := "100644 blob " + blob + "\t" + typesFile + "\n"
	tree, err := gitIn(dir, strings.NewReader(entry), "mktree")
	if err != nil {
		return err
	}

	args := []string{"commit-tree", tree, "-m", "vcalc: update " + typesFile}
	if previous != "" {
		args = append(args, "-p", previous)
	}
	created, err := gitIn(dir, nil, args...)
	if err != nil {
		return err
	}

	_, err = gitIn(dir, nil, "update-ref", "refs/heads/"+branch, created)
	return err
}

// pushBranch sends one branch to origin. Other branches in the mirror are left
// alone, so syncing project A never publishes a half finished answer for B.
func pushBranch(dir, branch string) error {
	_, err := gitIn(dir, nil, "push", "origin", "refs/heads/"+branch+":refs/heads/"+branch)
	return err
}

// parseTypesFile is deliberately strict. The file is the shared source of truth
// for everybody working on the project, and a silently skipped line means a
// commit whose type silently changed.
func parseTypesFile(text string) (map[string]ChangeType, error) {
	types := make(map[string]ChangeType)

	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		fields := strings.Fields(line)
		if len(fields) != 2 {
			return nil, fmt.Errorf("line %d: want \"<sha> <type>\", got %q", i+1, line)
		}

		hash := fields[0]
		if !isFullHash(hash) {
			return nil, fmt.Errorf("line %d: %q is not a full 40 character sha", i+1, hash)
		}

		t, err := ParseChangeType(fields[1])
		if err != nil {
			return nil, fmt.Errorf("line %d: %w", i+1, err)
		}

		if old, ok := types[hash]; ok && old != t {
			return nil, fmt.Errorf("line %d: %s is listed twice with different types", i+1, hash)
		}
		types[hash] = t
	}
	return types, nil
}

// formatTypesFile sorts by sha so that two people adding different commits
// produce diffs at different places instead of one unresolvable block.
func formatTypesFile(types map[string]ChangeType) string {
	shas := make([]string, 0, len(types))
	for hash := range types {
		shas = append(shas, hash)
	}
	sort.Strings(shas)

	var b strings.Builder
	b.WriteString(typesHeader)
	b.WriteString("\n")
	for _, hash := range shas {
		b.WriteString(hash)
		b.WriteString(" ")
		b.WriteString(string(types[hash]))
		b.WriteString("\n")
	}
	return b.String()
}

// isFullHash reports whether s is a 40 character lower case hex sha.
func isFullHash(s string) bool {
	if len(s) != 40 {
		return false
	}
	for _, r := range s {
		if (r < '0' || r > '9') && (r < 'a' || r > 'f') {
			return false
		}
	}
	return true
}

// loadLocalTypes reads every answer from the local cache.
func loadLocalTypes() (map[string]ChangeType, error) {
	dir, err := cacheDir()
	if err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", dir, err)
	}

	types := make(map[string]ChangeType)
	for _, e := range entries {
		if !e.Type().IsRegular() || !isFullHash(e.Name()) {
			continue
		}
		if t, ok := readType(dir, e.Name()); ok {
			types[e.Name()] = t
		}
	}
	return types, nil
}

// adoptTypes writes answers that only the store has back into the local cache,
// so a fresh clone does not have to ask every question again.
func adoptTypes(types map[string]ChangeType, hashes []string) error {
	dir, err := cacheDir()
	if err != nil {
		return err
	}
	for _, hash := range hashes {
		if err := writeType(dir, hash, types[hash]); err != nil {
			return err
		}
	}
	return nil
}

// mergeTypes folds the store answers into the local ones. A commit answered in
// both places with different types is a conflict: the two answers were both made
// by a person, and vcalc has no basis to pick one.
func mergeTypes(local, remote map[string]ChangeType) (merged map[string]ChangeType, conflicts, adopted []string) {
	merged = make(map[string]ChangeType, len(local)+len(remote))
	for hash, t := range local {
		merged[hash] = t
	}

	for hash, t := range remote {
		existing, ok := merged[hash]
		switch {
		case !ok:
			merged[hash] = t
			adopted = append(adopted, hash)
		case existing != t:
			conflicts = append(conflicts, hash)
		}
	}

	sort.Strings(conflicts)
	sort.Strings(adopted)
	return merged, conflicts, adopted
}

// runSync implements `vcalc sync`: mirror the store, create the branch for this
// repository if it is missing, and publish answers that only exist locally.
func runSync(args []string, out io.Writer) int {
	if len(args) > 0 {
		return usageFail(out, fmt.Errorf("sync takes no arguments"))
	}

	url, err := loadStore()
	if err != nil {
		return fail(out, err)
	}
	if url == "" {
		return fail(out, fmt.Errorf("no store configured, run `vcalc store <url>` first"))
	}

	root, err := rootCommit()
	if err != nil {
		return fail(out, err)
	}
	branch := storeBranch(root)

	dir, cloned, err := ensureMirror(url)
	if err != nil {
		return fail(out, err)
	}
	if cloned {
		fmt.Fprintf(out, "cloned %s\n", url)
	} else if _, err := gitIn(dir, nil, "fetch", "--quiet", "origin", "+refs/heads/*:refs/heads/*"); err != nil {
		// Offline is a normal state for a local first tool. Keep going with what
		// the mirror already has and let a failed push report the real problem.
		fmt.Fprintf(out, "warning: could not fetch, using the local mirror: %v\n", err)
	}

	remote := map[string]ChangeType{}
	previous := ""
	if tip, ok := branchTip(dir, branch); ok {
		previous = tip
		if remote, err = readStoreTypes(dir, branch); err != nil {
			return fail(out, err)
		}
	} else {
		fmt.Fprintf(out, "branch %s does not exist in the store yet\n", branch)
	}

	local, err := loadLocalTypes()
	if err != nil {
		return fail(out, err)
	}

	merged, conflicts, adopted := mergeTypes(local, remote)
	if len(conflicts) > 0 {
		fmt.Fprintf(out, "vcalc: %s answered differently here and in the store:\n", count(len(conflicts), "commit"))
		for _, hash := range conflicts {
			fmt.Fprintf(out, "  %s  local=%s  store=%s\n", hash, local[hash], remote[hash])
		}
		fmt.Fprintf(out, "\nNothing was written. Fix one side, then run sync again.\n")
		return ExitFailure
	}

	if len(adopted) > 0 {
		if err := adoptTypes(merged, adopted); err != nil {
			return fail(out, err)
		}
		fmt.Fprintf(out, "pulled %s from the store into the local cache\n", count(len(adopted), "answer"))
	}

	// An existing branch whose contents already match needs no commit; a branch
	// that never existed does, even when there is nothing to record yet.
	changed := previous == "" || len(merged) != len(remote)
	if changed {
		if err := commitTypes(dir, branch, merged, previous); err != nil {
			return fail(out, err)
		}
	}

	// Push even when nothing changed.
	//
	// The mirror keeps no record of what the store actually holds: a branch that
	// failed to push on an earlier run still sits in the mirror looking current.
	// Comparing contents alone would then report "already matches" while the
	// store holds nothing at all — which is exactly what happens when the very
	// first push of a new branch fails. Pushing a branch that is already there
	// costs one round trip and git answers that there is nothing to do.
	if err := pushBranch(dir, branch); err != nil {
		if changed {
			fmt.Fprintf(out, "vcalc: push failed: %v\n", err)
			fmt.Fprintf(out, "\nThe commit is in the local mirror, run sync again to retry.\n  %s\n", dir)
		} else {
			fmt.Fprintf(out, "vcalc: push failed: %v\n", err)
			fmt.Fprintf(out, "\nThe answers did not change, so nothing was lost; only the check failed.\n")
		}
		return ExitFailure
	}

	if changed {
		fmt.Fprintf(out, "pushed %s with %s\n", branch, count(len(merged), "commit"))
	} else {
		fmt.Fprintf(out, "%s already matches the store\n", branch)
	}
	fmt.Fprintf(out, "mirror: %s\n", dir)
	return ExitOK
}
