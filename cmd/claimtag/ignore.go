package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"claimtag/internal/hook"
)

func init() {
	register("ignore", "ignore sync [--project DIR] [--yes]", "write the ignore files AI tools read, after showing the change", cmdIgnore)
}

// ignoreFiles are the files AI tools read to learn what to leave alone. All
// use the syntax of .gitignore.
var ignoreFiles = []struct{ name, tool, checked string }{
	{".geminiignore", "Gemini CLI", "read on its official page"},
	{".kiroignore", "Kiro", "read on its official page"},
	{".cursorignore", "Grok Build (formerly Cursor)", "from the research notes; the page was not read again"},
	{".codeiumignore", "Windsurf", "from the research notes; the page was not read again"},
	{".aiignore", "JetBrains AI Assistant and Junie", "from the research notes; the page was not read again"},
}

// keyFilePatterns name files that hold key material as a whole. Such a file
// cannot be masked, so the only protection is to keep tools away from it.
var keyFilePatterns = []string{
	"*.pem", "*.key", "*.p12", "*.pfx", "*.jks", "*.keystore",
	"id_rsa", "id_dsa", "id_ecdsa", "id_ed25519",
	"*.ovpn", ".netrc", ".npmrc", ".pypirc",
	"credentials.json", "service-account*.json", "*.tfstate", "*.tfstate.backup",
}

const (
	blockStart = "# >>> claimtag: managed block, rewritten by 'claimtag ignore sync'"
	blockEnd   = "# <<< claimtag"
)

func ignoreBlock(project string) string {
	lines := []string{blockStart,
		"# Files that hold key material as a whole and cannot be masked.",
		"# .env and config files are not listed: they hold masks, and tools may read them."}
	lines = append(lines, keyFilePatterns...)
	// Registered protected paths that lie inside this project. They are kept
	// with every link followed, so the project's folder is compared in the
	// same form: a project reached through a link (a second disk, /tmp on
	// macOS) would otherwise seem to hold none of them.
	project = hook.Real(project)
	for _, p := range policy().Protected {
		if rel, err := filepath.Rel(project, p); err == nil && rel != "." && !strings.HasPrefix(rel, "..") {
			lines = append(lines, "/"+filepath.ToSlash(rel)+"/")
		}
	}
	return strings.Join(append(lines, blockEnd), "\n") + "\n"
}

// withBlock puts the managed block into a file's text, in place of an older
// block if there is one, and leaves every other line alone.
func withBlock(old, block string) string {
	start := strings.Index(old, blockStart)
	if start >= 0 {
		if end := strings.Index(old[start:], blockEnd); end >= 0 {
			rest := strings.TrimPrefix(old[start+end+len(blockEnd):], "\n")
			return old[:start] + block + rest
		}
	}
	if old != "" && !strings.HasSuffix(old, "\n") {
		old += "\n"
	}
	if old != "" {
		old += "\n"
	}
	return old + block
}

func cmdIgnore(args []string) error {
	if len(args) == 0 || args[0] != "sync" {
		return errors.New("usage: claimtag ignore sync [--project DIR] [--yes]")
	}
	fs := flag.NewFlagSet("ignore sync", flag.ContinueOnError)
	project := fs.String("project", ".", "")
	yes := fs.Bool("yes", false, "")
	if _, err := parse(fs, args[1:]); err != nil {
		return err
	}
	dir, err := filepath.Abs(*project)
	if err != nil {
		return err
	}
	block := ignoreBlock(dir)
	var changes []change
	for _, f := range ignoreFiles {
		path := filepath.Join(dir, f.name)
		old, err := os.ReadFile(path)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		updated := withBlock(string(old), block)
		if updated == string(old) {
			continue
		}
		what := "new file"
		if len(old) > 0 {
			what = "add or refresh the claimtag block; other lines are kept"
		}
		changes = append(changes, change{path: path, content: []byte(updated), mode: 0o644, within: dir,
			summary: []string{fmt.Sprintf("%s, for %s (%s)", what, f.tool, f.checked)}})
	}
	fmt.Println("An ignore file asks an AI tool to leave files alone. It is a request the tool honours, not a barrier.")
	fmt.Println("GitHub Copilot has no ignore file: its content exclusion is set in the repository or organisation settings.")
	if len(changes) == 0 {
		fmt.Println("Nothing to write: every ignore file already holds the claimtag block.")
		return nil
	}
	fmt.Println("\nThe block lists " + fmt.Sprint(strings.Count(block, "\n")-4) + " patterns, such as *.pem, id_ed25519 and *.tfstate.")
	return applyChanges(changes, *yes)
}
