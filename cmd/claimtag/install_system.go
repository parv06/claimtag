package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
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
	// whole is the content of a file that is claimtag's alone. Without it the
	// file may hold the hooks of others too, and hooks are claimtag's.
	// It names the file itself where something lies beside it.
	whole func(r runner, file string) *object
	hooks func(r runner) *object
	// more are files that go with it and are claimtag's alone. apart takes what
	// names them out of a file that others have added to.
	more  func(r runner, file string) []hookFile
	apart func(doc *object) bool
	// pinned is set where switches of the tool have to be fixed as well: see
	// pins.go.
	pinned bool
	notes  []string
}

var systemSetups = map[string]systemSetup{
	"claude-code": {
		file: func() string {
			return filepath.Join(hook.ClaudeManagedDir(), "managed-settings.d", "50-claimtag.json")
		},
		whole: claudeSystemSettings,
		more:  moduleOfSystem,
		apart: withoutModule,
		notes: []string{
			"these settings hold for every user of this machine, and a user's own settings cannot switch them off.",
			"with them the output of a command that failed is masked too. The plugin alone can only end the turn before such output is sent. The plugin may stay; it brings the MCP server.",
			"beside such settings Claude Code asks no module of a user about its own requests, such as those of /rename and /btw. So a module of claimtag's for every user goes with them, in a folder beside the settings.",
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
		hooks:  codexHooks,
		pinned: true,
		notes: []string{
			"these hooks hold for every user of this machine. Codex runs them without asking for a review, and with the switch hooks = true no option, setting or project turns them off.",
			"with the switch unified_exec = false Codex gives the model the output of a command when the command has ended, and nobody can type into it. Without it, what a command prints while it goes on running reaches the model past every hook. A server has to be started in the background then, with its output in a file: npm run dev > dev.log 2>&1 &",
			"with the switch memories = false nobody on this machine can switch Codex's memories on (they are off as it comes). To make them, Codex sends earlier sessions to a model, and no hook is asked about that. What a command that you typed with ! printed stands in there as it came.",
			"take the claimtag plugin out of Codex when you use them: Codex runs both otherwise, and says every refusal twice.",
			"requirements that an organisation sends to Codex, or sets through device management, come before this file.",
		},
	},
}

// ownPart is what a file that claimtag has made for itself holds, as it is read
// from one, and as text.
func (s systemSetup) ownPart(r runner) (own *object, text string, err error) {
	raw, err := writeObject(s.whole(r, s.file()), nil)
	if err != nil {
		return nil, "", err
	}
	own, err = readObject(raw)
	return own, string(raw), err
}

// wholeOut deletes such a file. What an administrator has put into it stays,
// and then only the hooks go.
func (s systemSetup) wholeOut(name string) []change {
	own, _, err := s.ownPart(runner{agent: name, program: "claimtag", strict: true})
	if err != nil {
		return []change{{path: s.file(), refused: err}}
	}
	f := hookFile{path: s.file(), key: "hooks", hooks: own.get("hooks")}
	doc, old, err := f.open()
	if err == nil && old != nil {
		if f.outOf(doc); within(doc, own) {
			return []change{{path: f.path, gone: true, was: &old, summary: []string{"delete this file: it holds the hooks for every user of this machine, and nothing else"}}}
		}
	}
	changes := removalsFor([]hookFile{f}, scope{user: true})
	if s.apart == nil || err != nil || old == nil || !s.apart(doc) {
		return changes
	}
	// The hooks are out of doc already, and now what names the module is, too.
	c := change{path: f.path, was: &old, mode: 0o644, summary: []string{"take claimtag's module out", "everything else in the file stays as it is"}}
	if len(changes) > 0 && changes[0].refused == nil && !changes[0].gone {
		c.summary = append([]string{changes[0].summary[0]}, c.summary...)
		changes = changes[1:]
	}
	if c.content, err = writeObject(doc, old); err != nil {
		c.refused = err
	}
	return append([]change{c}, changes...)
}

// fill puts everything but the hooks from own into doc. What else is in doc
// stays as it is.
func fill(doc, own *object) error {
	for _, k := range own.keys {
		switch v := own.get(k).(type) {
		case *object:
			if k == "hooks" {
				continue
			}
			sub, err := doc.sub(k)
			if err != nil {
				return err
			}
			if err := fill(sub, v); err != nil {
				return err
			}
			doc.set(k, sub)
		case []any:
			list, err := doc.list(k)
			if err != nil {
				return err
			}
			for _, item := range v {
				if !within([]any{item}, list) {
					list = append(list, item)
				}
			}
			doc.set(k, list)
		default:
			doc.set(k, v)
		}
	}
	return nil
}

// within says whether everything in a value is in another one as well.
func within(v, all any) bool {
	switch t := v.(type) {
	case *object:
		o, ok := all.(*object)
		return ok && !slices.ContainsFunc(t.keys, func(k string) bool { return !o.has(k) || !within(t.get(k), o.get(k)) })
	case []any:
		list, ok := all.([]any)
		return ok && !slices.ContainsFunc(t, func(item any) bool {
			return !slices.ContainsFunc(list, func(one any) bool { return within(item, one) })
		})
	}
	return sameJSON(v, all)
}

// managedOnly names a setting of this machine with which a tool runs no hooks
// but those of the machine, and the file that holds it.
func managedOnly(name string) (set, path string) {
	switch name {
	case "claude-code":
		dir := filepath.Dir(systemSetups[name].file())
		files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
		managed := hookSetup{off: []string{"allowManagedHooksOnly=true"}}
		for _, path := range append(files, filepath.Join(filepath.Dir(dir), "managed-settings.json")) {
			if raw, err := readSettings(path); err == nil {
				if set := managed.switchedOff(path, raw); set != "" {
					return set, path
				}
			}
		}
	case "codex":
		path := systemSetups[name].pins()
		raw, _ := readSettings(path)
		if off, is := readToml(raw).off["allow_managed_hooks_only"]; is && !off {
			return "allow_managed_hooks_only=true", path
		}
	}
	return "", ""
}

func claudeSystemSettings(r runner, file string) *object {
	settings := obj(
		"env", obj(hook.NoFileMentions, "1"),
		hook.NoShellReply, false,
		// The rules for the folders in every user's home. What one user
		// registered with "claimtag protect" is enforced by the hook alone.
		"permissions", obj("deny", claudeHomeRules()),
		"hooks", claudeHooks(r, false),
	)
	module := moduleSettings(file)
	for _, k := range module.keys {
		settings.set(k, module.get(k))
	}
	return settings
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

// programForAll is the claimtag command that every user of the machine can
// run.
func programForAll() (path, note string, err error) {
	if path, err = stableProgram(); err != nil {
		return "", "", err
	}
	if err = lasting(path); err != nil {
		return "", "", err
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
	for _, p := range []string{path, real} {
		if closed := closedToOthers(p); closed != "" {
			return "", fmt.Errorf("the other users of this machine cannot start %s: they may not get through %s. Their AI tool would stop every prompt. Open it for them with chmod o+x, or put claimtag into /usr/local/bin and run this command again from there", p, closed)
		}
	}
	if who := notRoots(real); who != "" {
		note = who + ", so a program that runs as that user could put another one in its place"
	}
	return note, nil
}

// systemChanges are the changes that set an AI tool up for the machine.
func systemChanges(name, program string) ([]change, error) {
	s := systemSetups[name]
	r := runner{agent: name, program: program, strict: true}
	if runtime.GOOS == "windows" {
		r.shell = hookSetups[name].windows
	}
	f := hookFile{path: s.file(), key: "hooks"}
	var changes, more []change
	if s.more != nil { // before the settings that name them
		more = changesFor(s.more(r, s.file()), scope{user: true})
	}
	if s.whole == nil {
		f.hooks = s.hooks(r)
		changes = changesFor([]hookFile{f}, scope{user: true})
	} else {
		own, part, err := s.ownPart(r)
		if err != nil {
			return nil, err
		}
		doc, old, err := f.open()
		if err == nil {
			err = fill(doc, own)
		}
		f.hooks = own.get("hooks")
		if err == nil {
			_, _, err = f.into(doc)
		}
		c := change{path: f.path, summary: []string{"bring claimtag's file up to date"}, was: &old}
		if err == nil {
			c.content, err = writeObject(doc, old)
		}
		switch {
		case err != nil:
			c.refused = byHand(f.path, err, part)
		case old == nil:
			c.summary = []string{"new file: hooks for every user of this machine"}
		}
		changes = []change{c}
		if err == nil && bytes.Equal(old, c.content) {
			changes = nil
		}
	}
	for i := range changes {
		changes[i].summary = append(changes[i].summary, below(strings.Split(strings.TrimRight(string(changes[i].content), "\n"), "\n"))...)
	}
	pins, _ := s.pinChanges()
	changes = slices.Concat(more, changes, pins)
	for i := range changes {
		changes[i].public, changes[i].mode = true, 0o644
		if info, err := os.Stat(changes[i].path); err == nil && runtime.GOOS != "windows" && info.Mode().Perm()&0o004 == 0 {
			changes[i].summary = append(changes[i].summary, "Note: not every user may read this file ("+info.Mode().Perm().String()+"), and that stays so. What is in it holds only for those who may.")
		}
	}
	return changes, nil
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
	fmt.Printf("%s, for every user of this machine\n\n", installers[name].title)
	for _, n := range s.notes {
		fmt.Println("Note: " + n)
	}
	if weak != "" {
		fmt.Println("Note: " + weak)
	}
	_, notes := s.pinChanges()
	for _, n := range notes {
		fmt.Println("Note: " + n)
	}
	if len(changes) == 0 {
		fmt.Println("\nNothing to write: " + s.files() + " already holds what claimtag would add.")
		return nil
	}
	undo := "To take it back later: claimtag agents remove " + name + " --system"
	if needsRoot(changes) {
		showChanges(changes)
		fmt.Printf("\nNothing was written: only root may write there. To write it, run\n\n    sudo %s agents install %s --system\n\n%s\n", shellQuote(program), name, undo)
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

// files names all that is written for one tool.
func (s systemSetup) files() string {
	if pins := s.pins(); pins != "" {
		return s.file() + " with " + pins
	}
	return s.file()
}

// needsRoot says whether this user cannot make a change that root can.
func needsRoot(changes []change) bool {
	return runtime.GOOS != "windows" && os.Geteuid() != 0 && slices.ContainsFunc(changes, func(c change) bool {
		return c.refused == nil && !mayWrite(c.path)
	})
}

// systemRemovals are the changes that take the hooks for the whole machine
// out again.
func systemRemovals(names []string) (changes []change) {
	for _, name := range names {
		s, ok := systemSetups[name]
		if !ok {
			continue
		}
		if s.whole == nil {
			f := hookFile{path: s.file(), key: "hooks", hooks: s.hooks(runner{agent: name, program: "claimtag"})}
			changes = append(changes, removalsFor([]hookFile{f}, scope{user: true})...)
		} else {
			changes = append(changes, s.wholeOut(name)...)
		}
		if s.more != nil {
			changes = append(changes, removalsFor(s.more(runner{agent: name, program: "claimtag"}, s.file()), scope{user: true})...)
		}
		changes = append(changes, s.unpinChanges()...)
	}
	return changes
}

func removeSystem(name string, yes bool) error {
	names := []string{name}
	if name == "all" {
		names = toolNames()
	} else if _, ok := systemSetups[name]; !ok {
		return fmt.Errorf("--system is for claude-code and codex: claimtag knows of no hook file for the whole machine for %s", name)
	}
	changes := systemRemovals(names)
	if len(changes) == 0 {
		fmt.Println("Nothing to take out: no hooks of claimtag were found in the settings for the whole machine.")
		return nil
	}
	if needsRoot(changes) {
		program, err := stableProgram()
		if err != nil {
			return err
		}
		showChanges(changes)
		fmt.Printf("\nNothing was written: these files belong to root. To write them, run\n\n    sudo %s agents remove %s --system\n", shellQuote(program), name)
		return nil
	}
	return applyChanges(changes, yes)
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
