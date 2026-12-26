package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"claimtag/internal/hook"
)

// Hooks for every user of the machine. Claude Code and Codex read a file
// that only the administrator can write, and a user's own settings cannot
// switch off what stands in it. Claude Code also lets such hooks rewrite the
// output of a command that failed, which it does not let a plugin do.

// systemSetup is how one AI tool is set up for the whole machine.
type systemSetup struct {
	file func() string
	doc  func(program string) map[string]any
	// shared is set for a file that may hold the hooks of others too.
	shared bool
	notes  []string
}

var systemSetups = map[string]systemSetup{
	"claude-code": {
		file: func() string {
			return filepath.Join(hook.ClaudeManagedDir(), "managed-settings.d", "50-claimtag.json")
		},
		doc: claudeSystemSettings,
		notes: []string{
			"these settings hold for every user of this machine, and a user's own settings cannot switch them off.",
			"with them the output of a command that failed is masked too. The plugin alone can only end the turn before such output is sent. The plugin may stay; it brings the MCP server.",
			"the output of a command that you type with ! waits for your next prompt, so that claimtag can look at it first. Claude Code no longer answers to it at once.",
			"the hooks stop the prompt or the tool call when the claimtag command is missing or fails. Take the file away before you remove claimtag.",
			"when an organisation sends its settings from Anthropic's server or through device management, Claude Code reads those and passes over this file. /status shows which settings are in force.",
		},
	},
	"codex": {
		file: func() string {
			if runtime.GOOS == "windows" {
				data := os.Getenv("ProgramData")
				if data == "" {
					data = `C:\ProgramData`
				}
				return filepath.Join(data, "OpenAI", "Codex", "hooks.json")
			}
			return "/etc/codex/hooks.json"
		},
		doc:    codexSystemHooks,
		shared: true,
		notes: []string{
			"these hooks hold for every user of this machine. Codex runs them without asking for a review, and a user cannot switch them off in its hook browser.",
			"take the claimtag plugin out of Codex when you use them: Codex runs both otherwise, and says every refusal twice.",
		},
	},
}

func claudeSystemSettings(program string) map[string]any {
	entry := func(matcher string, seconds int, block bool) []any {
		h := map[string]any{"type": "command", "command": program, "args": []string{"hook", "--agent", "claude-code"}, "timeout": seconds}
		if block {
			h["onFailure"] = "block"
		}
		group := map[string]any{"hooks": []any{h}}
		if matcher != "" {
			group["matcher"] = matcher
		}
		return []any{group}
	}
	return map[string]any{
		"env":             map[string]any{hook.NoFileMentions: "1"},
		hook.NoShellReply: false,
		// The rules for the folders in every user's home. What one user
		// registered with "claimtag protect" is enforced by the hook alone.
		"permissions": map[string]any{"deny": claudeHomeRules()},
		"hooks": map[string]any{
			"SessionStart":         entry("", 10, false),
			"UserPromptSubmit":     entry("", 10, true),
			"PreToolUse":           entry("*", 10, true),
			"PreSkillShellCommand": entry("Bash|PowerShell", 10, true),
			"PostToolUse":          entry("*", 20, true),
			"PostToolBatch":        entry("", 20, true),
			"PreCompact":           entry("", 10, true),
		},
	}
}

// claudeHomeRules are the deny rules for the folders that are protected for
// everybody.
func claudeHomeRules() []string {
	var rules []string
	for _, dir := range hook.DefaultProtected {
		pattern := "~/" + filepath.ToSlash(dir) + "/**"
		rules = append(rules, "Read("+pattern+")", "Edit("+pattern+")")
	}
	return rules
}

func codexSystemHooks(program string) map[string]any {
	if strings.ContainsAny(program, " ()&") {
		if runtime.GOOS == "windows" {
			program = `"` + program + `"`
		} else {
			program = "'" + strings.ReplaceAll(program, "'", `'\''`) + "'"
		}
	}
	entry := func(matcher string, seconds int) []any {
		group := map[string]any{"hooks": []any{map[string]any{"type": "command", "command": program + " hook --agent codex", "timeout": seconds}}}
		if matcher != "" {
			group["matcher"] = matcher
		}
		return []any{group}
	}
	return map[string]any{"hooks": map[string]any{
		"SessionStart": entry("", 10), "UserPromptSubmit": entry("", 10), "PreCompact": entry("", 10), "PreToolUse": entry("*", 10), "PostToolUse": entry("*", 20),
	}}
}

// programForAll is the claimtag command that every user of the machine can
// run, by the name that stays the same when a new version is installed.
func programForAll() (path, note string, err error) {
	self, err := os.Executable()
	if err != nil {
		return "", "", err
	}
	path = self
	// A package manager puts a link on PATH and the program into a folder
	// that carries the version. The link is the name to keep.
	if found, err := exec.LookPath("claimtag"); err == nil && filepath.IsAbs(found) {
		a, errA := filepath.EvalSymlinks(found)
		b, errB := filepath.EvalSymlinks(self)
		if errA == nil && errB == nil && a == b {
			path = found
		}
	}
	note, err = forEverybody(path)
	return path, note, err
}

// forEverybody reports why a program is no use to the other users of the
// machine, as an error, or what is weak about its place, as a note.
func forEverybody(path string) (note string, err error) {
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	homes := []string{"/home/", "/Users/", `C:\Users\`, "/root/"}
	if home, err := os.UserHomeDir(); err == nil {
		homes = append(homes, home+string(filepath.Separator))
	}
	for _, home := range homes {
		for _, p := range []string{path, real} {
			if len(p) > len(home) && strings.EqualFold(p[:len(home)], home) {
				return "", fmt.Errorf("this program is %s, in the home folder of one user. The other users of this machine cannot run it, and their AI tool would stop every prompt. Install the package, or put claimtag into a folder for everybody (/usr/local/bin), and run this command again from there", p)
			}
		}
	}
	if who := notRoots(real); who != "" {
		note = who + ", so a program that runs as that user could put another one in its place"
	}
	return note, nil
}

// systemChanges is the change that sets an AI tool up for the machine.
func systemChanges(name, program string) (changes []change, err error) {
	s := systemSetups[name]
	file, doc := s.file(), s.doc(program)
	if s.shared {
		changes, err = mergeHooks("", file, "hooks", firstEntries(doc), nil)
	} else {
		changes, err = ownFile("", file, doc, "new file: hooks for every user of this machine")
	}
	for i := range changes {
		changes[i].public = true
	}
	return changes, err
}

// firstEntries turns the hooks of a file of our own into the one entry per
// event that mergeHooks adds.
func firstEntries(doc map[string]any) map[string]any {
	out := map[string]any{}
	for event, list := range doc["hooks"].(map[string]any) {
		out[event] = list.([]any)[0]
	}
	return out
}

// installSystem shows what would be written for the whole machine and
// writes it when it has the right to.
func installSystem(name string, yes bool) error {
	s, ok := systemSetups[name]
	if !ok {
		return fmt.Errorf("--system is for claude-code and codex: claimtag knows of no hook file for the whole machine for %s", name)
	}
	program, weak, err := programForAll()
	if err != nil {
		return err
	}
	changes, err := systemChanges(name, program)
	if err != nil {
		return err
	}
	fmt.Printf("%s, for every user of this machine\n\n", strings.SplitN(installers[name].title, ":", 2)[0])
	for _, n := range s.notes {
		fmt.Println("Note: " + n)
	}
	if weak != "" {
		fmt.Println("Note: " + weak)
	}
	file := s.file()
	if len(changes) == 0 {
		fmt.Println("\nNothing to write: " + file + " already holds what claimtag would add.")
		return nil
	}
	for i := range changes {
		for _, line := range strings.Split(strings.TrimRight(string(changes[i].content), "\n"), "\n") {
			changes[i].summary = append(changes[i].summary, "  "+line)
		}
	}
	undo := "To take it back later, delete " + file + "."
	if runtime.GOOS != "windows" {
		undo = "To take it back later: sudo rm " + shellQuote(file)
	}
	if _, err := os.Stat(file); err == nil && s.shared {
		undo = "To take it back later, take the entries that name claimtag out of " + file + "."
	}
	if runtime.GOOS != "windows" && os.Geteuid() != 0 && !mayWrite(file) {
		showChanges(changes)
		fmt.Printf("\nNothing was written: this file belongs to root. To write it, run\n\n    sudo %s agents install %s --system\n\n%s\n", shellQuote(program), name, undo)
		return nil
	}
	if err := applyChanges(changes, yes); err != nil {
		if errors.Is(err, os.ErrPermission) {
			return fmt.Errorf("%w. Run this command as an administrator", err)
		}
		return err
	}
	fmt.Println(undo)
	return nil
}

// mayWrite reports whether this user can write a file or, when it is not
// there yet, into the nearest folder above it that is.
func mayWrite(file string) bool {
	for p := file; ; p = filepath.Dir(p) {
		if _, err := os.Lstat(p); err == nil {
			return writable(p)
		}
		if p == filepath.Dir(p) {
			return false
		}
	}
}

func shellQuote(s string) string {
	if strings.IndexFunc(s, func(r rune) bool {
		return !strings.ContainsRune("/._-+", r) && (r < '0' || r > '9' && r < 'A' || r > 'Z' && r < 'a' || r > 'z')
	}) < 0 {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
