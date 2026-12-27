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

// What becomes of a file that an ignore file lists. None of the three speaks
// for a command in the tool's shell.
const (
	notRead    = "Not read by the tool's own file tools:"
	notListed  = "Only left out of its lists and searches:"
	notIndexed = "Only left out of its index:"
)

// ignoreFiles are the files AI tools read to learn what to leave alone, each
// at the top of a project and in the syntax of .gitignore. What a tool does
// with its file was read on its maker's pages and, where these leave it open,
// in its source: docs/INTEGRATIONS.md, "Ignore files", has a row for each.
//
// A new name belongs here only if the file takes nothing away. Kilo Code makes
// rules from .kilocodeignore that refuse what is listed and allow all the
// rest, and they come after its own rule to ask before a .env is opened. The
// file is left out for that reason.
var ignoreFiles = []struct{ name, tool, keeps, note string }{
	{".geminiignore", "Gemini CLI", notRead, ""},
	{".kiroignore", "Kiro", notRead, "its editor needs this name in the setting Agent Ignore Files"},
	{".cursorignore", "Grok Build (formerly Cursor)", notRead, "its Terminal UI does not read this"},
	{".aiignore", "JetBrains AI Assistant, Junie", notRead, "switch it on in the settings of AI Assistant"},
	{".aiexclude", "Gemini in Android Studio, Gemini Code Assist", notRead, "in Code Assist for chat and completion"},
	{".qwenignore", "Qwen Code", notRead, ""},
	{".rooignore", "Zoo Code, Roo Code", notRead, ""},
	{".clineignore", "Cline", notListed, ""},
	{".crushignore", "Crush", notListed, ""},
	{".aiderignore", "Aider", notListed, "its map of the repository, and /add"},
	{".devinignore", "Devin Desktop (formerly Windsurf)", notIndexed, ""},
	{".codeiumignore", "Windsurf", notIndexed, "the older name of .devinignore"},
	{".augmentignore", "Auggie (Augment Code)", notIndexed, ""},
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
	shown := ""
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
		line := fmt.Sprintf("    %-15s %s", f.name, f.tool)
		if f.note != "" {
			line += ": " + f.note
		}
		if len(old) > 0 {
			line += "; your lines in it stay"
		}
		if f.keeps != shown {
			line, shown = "\n  "+f.keeps+"\n"+line, f.keeps
		}
		changes = append(changes, change{path: path, line: line, content: []byte(updated), mode: 0o644, within: dir})
	}
	fmt.Println("An ignore file asks an AI tool to leave files alone. It is a request, not a barrier: what a command in a shell opens is mostly not covered. The hooks, the gate and the masks are what holds.")
	fmt.Println("Claude Code, Codex and GitHub Copilot read no such file. None is written for Kilo Code: it would then open a .env without asking. docs/INTEGRATIONS.md, \"Ignore files\", says what these have instead.")
	if len(changes) == 0 {
		fmt.Println("Nothing to write: every ignore file already holds the claimtag block.")
		return nil
	}
	fmt.Printf("\nThe block lists %d patterns, such as *.pem, id_ed25519 and *.tfstate, and goes into files in %s.\n", strings.Count(block, "\n")-4, dir)
	return applyChanges(changes, *yes)
}
