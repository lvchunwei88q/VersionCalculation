package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// configName is the file vcalc writes next to its own executable.
//
// Next to the executable rather than in %APPDATA%: vcalc is a single file tool
// people drop in a toolbox directory, and a config that travels with the binary
// is easier to reason about than a hidden directory per user. The cost is that
// the directory has to be writable, which an install under Program Files is not;
// the error message in that case names the path so it is obvious what failed.
const configName = "vcalc.conf"

// configHeader is written above the keys. It is also the reason the file should
// never be committed: the value is a repository URL, which for a private store
// is not something to publish.
const configHeader = `# vcalc config, written by ` + "`vcalc store <url>`" + `
# This file names the repository that keeps change type answers.
# Do not commit it and do not edit it by hand.
`

// configPath returns the config file belonging to this executable.
func configPath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("cannot locate the vcalc executable: %w", err)
	}
	// Resolve a symlinked or shimmed install so every invocation agrees on one
	// file, instead of writing next to the link in one case and the target in
	// another.
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return filepath.Join(filepath.Dir(exe), configName), nil
}

// loadStore returns the configured store URL, or "" when none is set.
func loadStore() (string, error) {
	path, err := configPath()
	if err != nil {
		return "", err
	}

	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", fmt.Errorf("cannot read %s: %w", path, err)
	}

	store, err := parseConfig(string(b))
	if err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	return store, nil
}

// parseConfig reads `key = value` lines. Blank lines and # comments are
// skipped; unknown keys are ignored so a newer vcalc can add keys without
// breaking an older one.
func parseConfig(text string) (string, error) {
	var store string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return "", fmt.Errorf("line %q is not key = value", line)
		}

		if strings.TrimSpace(key) == "store" {
			store = strings.TrimSpace(value)
		}
	}
	return store, nil
}

// saveStore writes the store URL and returns the path it wrote.
func saveStore(url string) (string, error) {
	path, err := configPath()
	if err != nil {
		return "", err
	}

	content := configHeader + "\nstore = " + url + "\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return "", fmt.Errorf("cannot write %s: %w", path, err)
	}
	return path, nil
}

// normalizeStore turns the argument into the value that gets stored. Only
// obviously broken input is rejected here: whether the URL actually resolves is
// a question for the fetch, not for the setter.
func normalizeStore(s string) (string, error) {
	url := strings.TrimSpace(s)
	if url == "" {
		return "", fmt.Errorf("store url is empty")
	}
	if strings.HasPrefix(url, "-") {
		return "", fmt.Errorf("store url %q looks like a flag", url)
	}
	if strings.ContainsAny(url, " \t\r\n") {
		return "", fmt.Errorf("store url %q contains whitespace", url)
	}
	return url, nil
}

// runStore implements `vcalc store` and `vcalc store <url>`.
func runStore(args []string, out io.Writer) int {
	switch len(args) {
	case 0:
		path, err := configPath()
		if err != nil {
			return fail(out, err)
		}

		url, err := loadStore()
		if err != nil {
			return fail(out, err)
		}
		if url == "" {
			fmt.Fprintf(out, "no store configured\n\n  vcalc store <url>\n\nconfig file: %s\n", path)
			return ExitOK
		}

		fmt.Fprintf(out, "store: %s\nconfig file: %s\n", url, path)
		return ExitOK

	case 1:
		url, err := normalizeStore(args[0])
		if err != nil {
			return usageFail(out, err)
		}

		path, err := saveStore(url)
		if err != nil {
			return fail(out, err)
		}

		fmt.Fprintf(out, "store set to %s\nwrote %s\n", url, path)
		return ExitOK

	default:
		return usageFail(out, fmt.Errorf("store takes at most one argument: vcalc store <url>"))
	}
}
