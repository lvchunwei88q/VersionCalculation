package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// configName is the file vcalc keeps in the user's config directory.
//
// It used to sit next to the executable so that a copied binary carried its
// settings along. That holds only while the binary lives in a writable folder:
// put vcalc.exe in E:\Sdk or Program Files and `vcalc store` cannot write at
// all. The config directory is writable for the current user by construction,
// and one file per user is what every other tool of this shape does.
const configName = "vcalc.conf"

// configHeader is written above the keys. It is also the reason the file should
// never be committed: the value is a repository URL, which for a private store
// is not something to publish.
const configHeader = `# vcalc config, written by ` + "`vcalc store <url>`" + `
# This file names the repository that keeps change type answers.
# Do not commit it and do not edit it by hand.
`

// configPath returns the config file for the current user:
// %AppData%\vcalc\vcalc.conf on Windows, $XDG_CONFIG_HOME/vcalc/vcalc.conf
// (usually ~/.config) elsewhere.
//
// os.UserConfigDir is what makes the location portable: it resolves to the
// platform's own notion of "per user settings", including the roaming profile
// on Windows, so the file follows the user between machines that share one.
func configPath() (string, error) {
	root, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("cannot locate a config directory: %w", err)
	}
	return filepath.Join(root, "vcalc", configName), nil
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

	// The config directory does not exist until something creates it. vcalc
	// cannot rely on another tool having made it first.
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", fmt.Errorf("cannot create %s: %w", filepath.Dir(path), err)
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
