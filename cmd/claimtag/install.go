package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"claimtag/internal/hook"
)

func init() {
	register("agents", "agents [install NAME] [--system]", "list the supported AI tools, or set one up (every change is shown first)", cmdAgents)
}

// change is one file an install step would write.
type change struct {
	path    string
	summary []string // what changes, line by line, for a person
	content []byte
	mode    os.FileMode // for a new file; an existing one keeps its own
	// within is set for a file inside a project folder, and names that
	// folder. No link is followed below it: see writefile.go.
	within string
	// public is set for a file that every user of the machine has to read.
	public bool
}

// installer describes how one AI tool is set up.
type installer struct {
	title string
	// steps are things only the user can do, shown as text.
	steps func(repo string) []string
	// changes are files claimtag can write, after showing them.
	changes func(opts installOpts) ([]change, error)
	notes   []string
}

type installOpts struct {
	settings string // an explicit target file
	project  string // the project folder, for tools configured per project
}

var installers = map[string]installer{}

func cmdAgents(args []string) error {
	if len(args) == 0 || args[0] == "list" {
		fmt.Println("AI tools claimtag has an adapter for:")
		var names []string
		for n := range installers {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			fmt.Printf("  %-14s %s\n", n, installers[n].title)
		}
		fmt.Println("\nSet one up with: claimtag agents install NAME")
		return nil
	}
	if args[0] != "install" {
		return errors.New("usage: claimtag agents [list | install NAME [--settings FILE] [--project DIR] [--system] [--yes]]")
	}
	fs := flag.NewFlagSet("agents install", flag.ContinueOnError)
	var opts installOpts
	fs.StringVar(&opts.settings, "settings", "", "")
	fs.StringVar(&opts.project, "project", ".", "")
	yes := fs.Bool("yes", false, "")
	system := fs.Bool("system", false, "")
	names, err := parse(fs, args[1:])
	if err != nil || len(names) != 1 {
		return errors.New("usage: claimtag agents install NAME [--settings FILE] [--project DIR] [--system] [--yes]")
	}
	inst, ok := installers[names[0]]
	if !ok {
		return fmt.Errorf("no adapter for %q; run 'claimtag agents' for the list", names[0])
	}
	if *system {
		return installSystem(names[0], *yes)
	}
	if opts.project, err = filepath.Abs(opts.project); err != nil {
		return err
	}
	fmt.Printf("%s\n\n", inst.title)
	if inst.steps != nil {
		fmt.Println("Steps for you:")
		for i, s := range inst.steps(repoRoot()) {
			fmt.Printf("  %d. %s\n", i+1, s)
		}
		fmt.Println()
	}
	for _, n := range inst.notes {
		fmt.Println("Note: " + n)
	}
	if inst.changes == nil {
		return nil
	}
	changes, err := inst.changes(opts)
	if err != nil {
		return err
	}
	if len(changes) == 0 {
		fmt.Println("Nothing to write: the files already hold what claimtag would add.")
		return nil
	}
	return applyChanges(changes, *yes)
}

// applyChanges shows what would be written and writes it after a yes. A
// change that cannot be made safely is named with the reason, the others
// are still made, and the command then ends with an error.
func applyChanges(changes []change, yes bool) error {
	targets, refused := showChanges(changes)
	if len(refused) == len(changes) {
		return errNotWritten
	}
	if !yes {
		if !stdinIsTerminal() {
			fmt.Println("\nNothing was written. Run again with --yes to write it.")
			return nil
		}
		fmt.Print("\nWrite this? [y/N] ")
		answer, _ := bufio.NewReader(os.Stdin).ReadString('\n')
		if a := strings.ToLower(strings.TrimSpace(answer)); a != "y" && a != "yes" {
			fmt.Println("Nothing was written.")
			return nil
		}
	}
	if _, err := writeChanges(changes, targets); err != nil {
		return err
	}
	if len(refused) > 0 {
		return errNotWritten
	}
	return nil
}

// showChanges prints what would be written. Where each change would really
// go is worked out first, so that the owner sees it before saying yes. A
// change that cannot be made has no target, and refused says why.
func showChanges(changes []change) (targets, refused []string) {
	targets = make([]string, len(changes))
	fmt.Println("\nclaimtag can write this for you:")
	for i, c := range changes {
		fmt.Printf("\n  %s\n", c.path)
		target, note, err := writeTarget(c)
		if note != "" {
			fmt.Println("    " + note)
		}
		for _, line := range c.summary {
			fmt.Println("    " + line)
		}
		if err != nil {
			refused = append(refused, err.Error())
			continue
		}
		targets[i] = target
	}
	if len(refused) > 0 {
		fmt.Println("\nNOT written by claimtag:")
		for _, r := range refused {
			fmt.Println("  " + r)
		}
	}
	return targets, refused
}

// repoRoot guesses where the plugins folder is: next to the binary's parent.
func repoRoot() string {
	exe, err := os.Executable()
	if err != nil {
		return "/path/to/claimtag"
	}
	for _, dir := range []string{filepath.Dir(filepath.Dir(exe)), "/usr/share/claimtag"} {
		if _, err := os.Stat(filepath.Join(dir, "plugins")); err == nil {
			return dir
		}
	}
	return "/path/to/claimtag"
}

// mergeJSON reads a JSON object file (a missing file is an empty object),
// lets edit change it, and returns the new content, or nil when nothing changed.
func mergeJSON(path string, edit func(doc map[string]any) (changed bool, err error)) ([]byte, error) {
	doc := map[string]any{}
	raw, err := os.ReadFile(path)
	switch {
	case err == nil:
		if len(strings.TrimSpace(string(raw))) > 0 {
			if err := json.Unmarshal(raw, &doc); err != nil {
				return nil, fmt.Errorf("%s is not a JSON object, so it is left alone: %w", path, err)
			}
		}
	case !os.IsNotExist(err):
		return nil, err
	}
	changed, err := edit(doc)
	if err != nil || !changed {
		return nil, err
	}
	out, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(out, '\n'), nil
}

// addStrings appends the missing items to doc[key1][key2], a list of strings.
func addStrings(doc map[string]any, key1, key2 string, items []string) (added []string, err error) {
	section, ok := doc[key1].(map[string]any)
	if !ok {
		if doc[key1] != nil {
			return nil, fmt.Errorf("%q is not an object", key1)
		}
		section = map[string]any{}
	}
	list, ok := section[key2].([]any)
	if !ok && section[key2] != nil {
		return nil, fmt.Errorf("%q.%q is not a list", key1, key2)
	}
	have := map[string]bool{}
	for _, v := range list {
		if s, ok := v.(string); ok {
			have[s] = true
		}
	}
	for _, it := range items {
		if !have[it] {
			list = append(list, it)
			added = append(added, it)
		}
	}
	if len(added) > 0 {
		section[key2] = list
		doc[key1] = section
	}
	return added, nil
}

// claudeDenyRules are the permission rules that back up the hook in Claude
// Code. They also cover what no hook sees, such as a file named with @.
func claudeDenyRules(p hook.Policy) []string {
	var rules []string
	for _, path := range p.Protected {
		// Rules are written with forward slashes on every system.
		slashed := filepath.ToSlash(path)
		pattern := "/" + slashed + "/**" // "//abs" is an absolute path in Claude Code's rule syntax
		if vol := filepath.VolumeName(path); vol != "" {
			// Windows: C:\Users\x becomes //c/Users/x.
			pattern = "//" + strings.ToLower(strings.TrimSuffix(vol, ":")) + slashed[len(vol):] + "/**"
		}
		// A Read rule does not cover notebook edits, so Edit is denied too.
		if rel, ok := p.HomeRel(path); ok {
			// In the home folder: written with ~, the way it is named in a
			// prompt. When the home folder is reached through a link, the
			// rule for the real path stays as well, since a tool may be
			// handed either name.
			if p.HomeIsLink() {
				rules = append(rules, "Read("+pattern+")", "Edit("+pattern+")")
			}
			pattern = "~/" + rel + "/**"
		}
		rules = append(rules, "Read("+pattern+")", "Edit("+pattern+")")
	}
	return rules
}

func init() {
	installers["claude-code"] = installer{
		title: "Claude Code: plugin with hooks and an MCP server, plus permission rules",
		steps: func(repo string) []string {
			return []string{
				"Try it for one session:   claude --plugin-dir " + filepath.Join(repo, "plugins", "claude-code"),
				"Or install it:            claude plugin marketplace add " + repo + "   then   claude plugin install claimtag@claimtag",
				"Check that it loaded:     /hooks and /mcp inside Claude Code; the first message of a session says that claimtag has joined",
			}
		},
		notes: []string{
			"a plugin cannot carry permission rules, so the rules below go into a settings file.",
			"the rules stop reads the hook never sees: a file brought in as editor context, or a path pasted into a prompt. (A prompt that names a protected path with @ is stopped by the hook as well.)",
			"the plugin's hooks stop the prompt or the tool call when the claimtag command is missing, crashes or runs out of time. That needs Claude Code 2.1.332 or newer. If it ever locks you out: put the claimtag command back on PATH, or run 'claude plugin disable claimtag'.",
			"a plugin cannot mask the output of a command that failed; it ends the turn before such output is sent. Hooks for the whole machine can: 'claimtag agents install claude-code --system'.",
		},
		changes: func(opts installOpts) ([]change, error) {
			target := opts.settings
			if target == "" {
				home, err := os.UserHomeDir()
				if err != nil {
					return nil, err
				}
				target = filepath.Join(home, ".claude", "settings.json")
			}
			var added []string
			byPath, quiet := false, false
			content, err := mergeJSON(target, func(doc map[string]any) (bool, error) {
				var err error
				if added, err = addStrings(doc, "permissions", "deny", claudeDenyRules(policy())); err != nil {
					return false, err
				}
				env, ok := doc["env"].(map[string]any)
				if !ok && doc["env"] != nil {
					return false, errors.New("\"env\" is not an object")
				}
				if _, has := doc[hook.NoShellReply]; !has {
					doc[hook.NoShellReply], quiet = false, true
				}
				if _, has := env[hook.NoFileMentions]; !has {
					if env == nil {
						env = map[string]any{}
					}
					env[hook.NoFileMentions], doc["env"], byPath = "1", env, true
				}
				return len(added) > 0 || byPath || quiet, nil
			})
			if err != nil || content == nil {
				return nil, err
			}
			var summary []string
			if len(added) > 0 {
				summary = append(summary, "add to permissions.deny:")
			}
			for _, r := range added {
				summary = append(summary, "  + "+r)
			}
			if byPath {
				summary = append(summary, "add to env:", "  + "+hook.NoFileMentions+"=1",
					"    A file named with @ in a prompt goes into the conversation past every hook. With this setting Claude Code",
					"    is given the path and reads the file with its own tool, so that claimtag can mask what is in it.")
			}
			if quiet {
				summary = append(summary, "add:", "  + "+hook.NoShellReply+": false",
					"    The output of a command that you type with ! goes to the model at once, and no hook is told. With this",
					"    setting it waits for your next prompt, and claimtag stops that prompt when the output holds a secret.")
			}
			summary = append(summary, "everything else in the file is kept; keys are written in alphabetical order")
			return []change{{path: target, summary: summary, content: content, mode: 0o600}}, nil
		},
	}
	installers["codex"] = installer{
		title: "Codex: plugin with hooks and an MCP server",
		steps: func(repo string) []string {
			return []string{
				"Add the marketplace:      codex plugin marketplace add " + repo,
				"Install \"claimtag\" from it in the Codex app",
				"Approve its hooks:        /hooks in the Codex CLI (Codex runs no plugin hook before you reviewed it)",
			}
		},
		notes: []string{
			"Codex has no file-read tool of its own: files are read through shell commands, which the hook checks on a best-effort basis.",
			"Codex cannot rewrite tool output. When output holds a secret, the hook replaces the whole result with a message that carries the masked output.",
			"if the claimtag command is missing, crashes or runs out of time, Codex carries on; it has no setting for that.",
		},
	}
}
