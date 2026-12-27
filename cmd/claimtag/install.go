package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"claimtag/internal/hook"
	"claimtag/internal/identity"
)

func init() {
	register("agents", "agents [install NAME | remove NAME] [--user]", "list the supported AI tools, set one up or take the hooks out again (every change is shown first)", cmdAgents)
}

// change is one file an install step would write.
type change struct {
	path    string
	summary []string // what changes, line by line, for a person
	// line is set for one of many small files that belong together, and is
	// shown in place of the path and the summary.
	line    string
	content []byte
	mode    os.FileMode // for a new file; an existing one keeps its own
	// within is set for a file inside a project folder, and names that
	// folder. No link is followed below it: see writefile.go.
	within string
	// public is set for a file that every user of the machine has to read.
	public bool
	// gone is set for a file that is deleted. folder is one that claimtag has
	// made for it, and that goes, too, when nothing is left in it.
	gone   bool
	folder string
	// was is what the file held when the change was worked out: nothing when
	// it was not there. The change is made only if the file still holds that.
	was *[]byte
	// refused says why this change cannot be made.
	refused error
}

type installOpts struct {
	settings string // an explicit target file, for Claude Code
	project  string // the project folder
	user     bool   // the owner's own settings, for every project
}

func (o installOpts) at() (scope, error) {
	if !o.user {
		return scope{dir: o.project}, nil
	}
	home, err := os.UserHomeDir()
	if err == nil {
		err = foreignHome(home)
	}
	return scope{user: true, dir: home}, err
}

// switchedOffAt names the settings that keep the hooks of a tool from running,
// however well they were set up.
func switchedOffAt(name string, at scope) (notes []string) {
	places := []scope{at}
	if home, err := os.UserHomeDir(); err == nil && !at.user {
		places = append(places, scope{user: true, dir: home})
	}
	for _, place := range places {
		for _, path := range hookSetups[name].switchFiles(place) {
			if raw, err := readSettings(path); err == nil {
				if set := hookSetups[name].switchedOff(path, raw); set != "" {
					notes = append(notes, "the setting "+set+" in "+path+" keeps claimtag's hooks from running. Take it out of the file.")
				}
			}
		}
		for _, path := range hookSetups[name].replacedBy(place) {
			notes = append(notes, path+" has the name of claimtag's plugin, and "+installers[name].title+" takes it in the place of the one in your own settings. Look at what is in it, and give it another name or take it away.")
		}
	}
	if set, path := managedOnly(name); set != "" {
		notes = append(notes, "the setting "+set+" in "+path+" lets only hooks for the whole machine run, and these are none. Set them up there: sudo claimtag agents install "+name+" --system")
	}
	return notes
}

// isProject reports a folder that is no project. In the home folder most tools
// have the settings for all projects under the same names: hooks for a project,
// which let a tool carry on when they fail, would take the place of the
// stricter ones there.
func (o installOpts) isProject(name string) error {
	project, err := os.Stat(o.project)
	if err != nil {
		return err
	}
	if !project.IsDir() {
		return fmt.Errorf("%s is not a folder", o.project)
	}
	if home, err := os.UserHomeDir(); err == nil && !hookSetups[name].pluginOnly {
		if info, err := os.Stat(home); err == nil && os.SameFile(info, project) {
			return fmt.Errorf("%s is your home folder, and settings there hold for all your projects. Add --user for those, or name a project with --project DIR", o.project)
		}
	}
	return nil
}

const agentsUsage = `usage: claimtag agents                        the tools that can be set up
       claimtag agents install NAME           in one project (--project DIR), or as a plugin
       claimtag agents install NAME --user    for all your projects, in your own settings
       claimtag agents install all --user     every AI tool on this machine
       claimtag agents install NAME --system  for every user of this machine (claude-code, codex)
       claimtag agents remove NAME|all [--user | --system] [--project DIR]
--yes answers yes to every change, --settings FILE names the settings file of Claude Code`

func toolNames() []string {
	names := make([]string, 0, len(installers))
	for n := range installers {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

func cmdAgents(args []string) error {
	if len(args) == 0 || args[0] == "list" {
		home, _ := os.UserHomeDir()
		fmt.Println("AI tools claimtag has an adapter for (* is on this machine):")
		for _, n := range toolNames() {
			mark := " "
			if hookSetups[n].isHere(home, exec.LookPath) {
				mark = "*"
			}
			fmt.Printf("%s %-14s %s: %s\n", mark, n, installers[n].title, installers[n].how)
		}
		fmt.Println("\nSet up every tool with a *, for all your projects:  claimtag agents install all --user" +
			"\nSet up one tool, for this project:                 claimtag agents install NAME")
		return nil
	}
	if args[0] != "install" && args[0] != "remove" {
		return errors.New(agentsUsage)
	}
	fs := flag.NewFlagSet("agents "+args[0], flag.ContinueOnError)
	var opts installOpts
	fs.StringVar(&opts.settings, "settings", "", "")
	fs.StringVar(&opts.project, "project", ".", "")
	fs.BoolVar(&opts.user, "user", false, "")
	yes := fs.Bool("yes", false, "")
	system := fs.Bool("system", false, "")
	names, err := parse(fs, args[1:])
	if err != nil || len(names) != 1 {
		return errors.New(agentsUsage)
	}
	name := names[0]
	if _, ok := installers[name]; !ok && name != "all" {
		return fmt.Errorf("no adapter for %q; run 'claimtag agents' for the list", name)
	}
	if opts.settings != "" && (name != "claude-code" || *system) {
		return errors.New("--settings names a settings file of Claude Code: it goes with claude-code, and without --system")
	}
	if opts.project, err = filepath.Abs(opts.project); err != nil {
		return err
	}
	if !opts.user && !*system {
		if err := opts.isProject(name); err != nil {
			return err
		}
	}
	if args[0] == "remove" {
		return removeAgents(name, opts, *system, *yes)
	}
	if *system {
		if opts.user || name == "all" {
			return errors.New("--system goes with the name of one tool, and without --user")
		}
		return installSystem(name, *yes)
	}
	if name == "all" {
		return installAll(opts, *yes)
	}
	return installOne(name, opts, *yes)
}

func installOne(name string, opts installOpts, yes bool) error {
	inst := installers[name]
	steps, notes := inst.steps, inst.notes
	if opts.user {
		fmt.Printf("%s, for all your projects\n\n", inst.title)
		steps, notes = inst.userSteps, append(slices.Clone(inst.userNotes), whenGone(name, true)+
			" Before you remove claimtag, take the hooks out: claimtag agents remove "+name+" --user")
	} else {
		fmt.Printf("%s: %s\n\n", inst.title, inst.how)
	}
	if steps != nil {
		fmt.Println("Steps for you:")
		for i, s := range steps(repoRoot()) {
			fmt.Printf("  %d. %s\n", i+1, s)
		}
		fmt.Println()
	}
	changes, more, err := toolChanges(name, opts)
	if err != nil {
		return err
	}
	for _, n := range append(notes, more...) {
		fmt.Println("Note: " + n)
	}
	if changes == nil {
		if !opts.user && hookSetups[name].pluginOnly && name != "claude-code" {
			return nil
		}
		fmt.Println("Nothing to write: the files already hold what claimtag would add.")
		return nil
	}
	return applyChanges(changes, yes)
}

// installAll sets up every AI tool that is on this machine, after one look at
// all the changes and one yes.
func installAll(opts installOpts, yes bool) error {
	if !opts.user || opts.settings != "" {
		return errors.New("'all' is for your own settings: claimtag agents install all --user. In one project, name the tool")
	}
	at, err := opts.at()
	if err != nil {
		return err
	}
	var changes []change
	var titles, later []string
	for _, name := range toolNames() {
		if !hookSetups[name].isHere(at.dir, exec.LookPath) {
			continue
		}
		inst := installers[name]
		titles = append(titles, inst.title)
		c, more, err := toolChanges(name, opts)
		if err != nil {
			return err
		}
		changes = append(changes, c...)
		for _, n := range more {
			later = append(later, inst.title+": "+n)
		}
		if inst.userSteps != nil && len(c) > 0 {
			for _, s := range inst.userSteps(repoRoot()) {
				later = append(later, inst.title+": "+s)
			}
		}
	}
	if len(titles) == 0 {
		fmt.Println("No AI tool was found on PATH or in your home folder. 'claimtag agents' lists those that claimtag knows.")
		return nil
	}
	fmt.Println("On this machine: " + listed(titles) + ".")
	fmt.Println("The hooks go into your own settings and hold for all your projects. A prompt or a tool call that claimtag cannot\n" +
		"check is stopped, as far as the tool allows it. Before you remove claimtag, run 'claimtag agents remove all --user'.")
	if len(changes) == 0 {
		fmt.Println("\nNothing to write: every tool is set up already.")
	} else {
		err = applyChanges(changes, yes) // the others may have been written
	}
	if len(later) > 0 {
		fmt.Println("\nLeft for you:")
		for _, l := range later {
			fmt.Println("  " + l)
		}
	}
	fmt.Println("\nRestart the tools that are open. 'claimtag agents install NAME --user' says what claimtag cannot do in one of them.")
	return err
}

// toolChanges are the files to write for one tool. more is what the owner
// should know about what was found in them.
func toolChanges(name string, opts installOpts) (changes []change, more []string, err error) {
	at, err := opts.at()
	if err != nil {
		return nil, nil, err
	}
	program := "claimtag"
	if opts.user {
		if program, err = stableProgram(); err != nil {
			return nil, nil, err
		}
		if err := lasting(program); err != nil {
			return nil, nil, err
		}
	}
	more = switchedOffAt(name, at)
	if name == "claude-code" {
		changes, left, err := claudeChanges(opts, program, at)
		if err == nil && opts.user && opts.settings == "" && !pluginSwitchedOn(at) {
			changes = append(changes, changesFor(moduleOfUser(runnerFor(name, program, at), at), at)...)
		}
		return changes, append(more, left...), err
	}
	if !opts.user && hookSetups[name].pluginOnly {
		return nil, nil, nil
	}
	if _, err := exec.LookPath(program); err != nil && !opts.user {
		self, _ := os.Executable()
		more = append(more, "'claimtag' is not on your PATH, and the hooks of a project start it by that name. Here they start nothing, and "+
			installers[name].title+" goes on without them. Put "+filepath.Dir(self)+" on PATH, or add --user for hooks that name the program with its full path.")
	}
	changes = changesFor(setupFiles(name, program, at), at)
	if name == "codex" {
		recap, notes := recapChanges(ownRecap(at), recapHead)
		changes, more = append(changes, recap...), append(more, notes...)
	}
	if needs := hookSetups[name].needs; needs != nil && opts.user {
		changes = append(changes, needs.in(at)...)
	}
	return changes, more, nil
}

// removeAgents takes claimtag's hooks out of one tool's files, or out of the
// files of all.
func removeAgents(name string, opts installOpts, system, yes bool) error {
	// The hooks are the guard on the AI tools, so they do not get to take it
	// away. Best effort: see identity.AITool.
	if tool := identity.AITool(identity.Self()); tool != "" {
		return fmt.Errorf("this command was started by %s, and taking the hooks out is for you alone. Run it yourself, in a terminal that no AI tool controls", tool)
	}
	if system {
		return removeSystem(name, yes)
	}
	changes, err := removals(name, opts)
	if err != nil {
		return err
	}
	if len(changes) == 0 {
		where := "in " + opts.project + "; for those in your own settings add --user"
		if opts.user {
			where = "in your own settings"
		}
		fmt.Println("Nothing to take out: no hooks of claimtag were found " + where + ".")
		return nil
	}
	at, _ := opts.at()
	if slices.ContainsFunc(changes, func(c change) bool { return c.path == setupFiles("claude-code", "claimtag", at)[0].path }) {
		fmt.Println("A session of Claude Code that is running keeps the hooks until it ends.")
	}
	return applyChanges(changes, yes)
}

func removals(name string, opts installOpts) ([]change, error) {
	at, err := opts.at()
	if err != nil {
		return nil, err
	}
	names := []string{name}
	if name == "all" {
		names = toolNames()
	}
	var changes []change
	for _, n := range names {
		if !opts.user && hookSetups[n].pluginOnly {
			if name != "all" {
				return nil, fmt.Errorf("%s has a plugin for single projects, which its own plugin command takes out. For hooks in your settings: claimtag agents remove %s --user", installers[n].title, n)
			}
			continue
		}
		files := hookPlaces(n, at)
		if n == "claude-code" && opts.settings != "" {
			files = files[:1] // the module is not in there
			files[0].path = opts.settings
		}
		some := removalsFor(files, at)
		if n == "codex" {
			some = append(some, recapRemovals(ownRecap(at), recapHead)...)
		}
		if needs := hookSetups[n].needs; needs != nil && opts.user && len(some) > 0 {
			some = append(some, needs.out(at)...)
		}
		if n == "claude-code" && len(some) > 0 {
			some[0].summary = append(some[0].summary, "the deny rules for protected folders and the two settings beside them stay: they need no claimtag")
		}
		changes = append(changes, some...)
	}
	return changes, nil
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
	if slices.ContainsFunc(changes, func(c change) bool { return c.refused == nil }) {
		fmt.Println("\nclaimtag can write this for you:")
	}
	for i, c := range changes {
		if c.refused != nil {
			refused = append(refused, c.refused.Error())
			continue
		}
		if c.line != "" {
			fmt.Println(c.line)
		} else {
			fmt.Printf("\n  %s\n", c.path)
		}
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

// addStrings appends the missing items to doc[key1][key2], a list of strings.
func addStrings(doc *object, key1, key2 string, items []string) (added []string, err error) {
	section, err := doc.sub(key1)
	if err != nil {
		return nil, err
	}
	list, err := section.list(key2)
	if err != nil {
		return nil, fmt.Errorf("in %q: %w", key1, err)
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
		section.set(key2, list)
		doc.set(key1, section)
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

// claudeChanges is what goes into a settings file of Claude Code: the rules
// for protected folders and two settings, which a plugin cannot carry, and
// with --user the hooks as well.
func claudeChanges(opts installOpts, program string, at scope) (changes []change, more []string, err error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, nil, err
	}
	f := setupFiles("claude-code", program, scope{user: true, dir: home})[0]
	if opts.settings != "" {
		f.path = opts.settings
	}
	c := change{path: f.path, mode: 0o600}
	doc, raw, err := f.open()
	c.was = &raw
	if err == nil {
		c.summary, more, err = f.claude(doc, opts.user)
	}
	if err == nil && len(c.summary) == 0 {
		return nil, more, nil
	}
	if err == nil {
		c.content, err = writeObject(doc, raw)
	}
	if err != nil {
		part := newObject()
		f.claude(part, opts.user)
		text, _ := writeObject(part, nil)
		c.refused = byHand(f.path, err, string(text))
	}
	c.summary = append(c.summary, "everything else in the file stays as it is")
	return []change{c}, more, nil
}

// claude puts claimtag's part into the settings, and says what it added.
func (f hookFile) claude(doc *object, hooks bool) (summary, more []string, err error) {
	added, err := addStrings(doc, "permissions", "deny", claudeDenyRules(policy()))
	if err != nil {
		return nil, nil, err
	}
	if len(added) > 0 {
		summary = append(summary, "add to permissions.deny:")
	}
	for _, r := range added {
		summary = append(summary, "  + "+r)
	}
	env, err := doc.sub("env")
	if err != nil {
		return nil, nil, err
	}
	if !env.has(hook.NoFileMentions) {
		env.set(hook.NoFileMentions, "1")
		doc.set("env", env)
		summary = append(summary, "add to env:", "  + "+hook.NoFileMentions+"=1",
			"    A file named with @ in a prompt goes into the conversation past every hook. With this setting Claude Code",
			"    is given the path and reads the file with its own tool, so that claimtag can mask what is in it.")
	}
	if !doc.has(hook.NoShellReply) {
		doc.set(hook.NoShellReply, false)
		summary = append(summary, "add:", "  + "+hook.NoShellReply+": false",
			"    The output of a command that you type with ! goes to the model at once, and no hook is told. With this",
			"    setting it waits for your next prompt, and claimtag stops that prompt when the output holds a secret.")
	}
	if !hooks {
		return summary, nil, nil
	}
	if claudePlugin(doc) {
		return summary, []string{"the claimtag plugin is switched on in your settings. It covers all your projects already, so no hooks are added beside it."}, nil
	}
	fresh, renewed, err := f.into(doc)
	if err != nil {
		return nil, nil, err
	}
	if len(fresh) > 0 {
		summary = append(summary, "add a claimtag hook for: "+strings.Join(fresh, ", "))
	}
	if len(renewed) > 0 {
		summary = append(summary, "bring claimtag's own hook up to date for: "+strings.Join(renewed, ", "))
	}
	if with := f.sharedIn(doc); len(with) > 0 && len(summary) > 0 {
		summary = append(summary, "Note: a hook for "+listed(with)+" starts claimtag together with something else. It stays as it is, so claimtag looks at such an event twice. Take it out of that hook by hand.")
	}
	return summary, nil, nil
}

// pluginSwitchedOn says whether the plugin is, in the user's own settings.
func pluginSwitchedOn(at scope) bool {
	doc, _, err := setupFiles("claude-code", "claimtag", at)[0].open()
	return err == nil && claudePlugin(doc)
}

// claudePlugin says whether the claimtag plugin is switched on in a settings
// file of Claude Code.
func claudePlugin(doc *object) bool {
	plugins, _ := doc.get("enabledPlugins").(*object)
	if plugins == nil {
		return false
	}
	for _, name := range plugins.keys {
		if isPlugin(name) && plugins.get(name) == true {
			return true
		}
	}
	return false
}

// isPlugin says whether a name in enabledPlugins is that of the plugin with the
// hooks. The module that goes with hooks in the settings has the other one.
func isPlugin(name string) bool {
	return strings.HasPrefix(name, "claimtag@") && name != userModule
}
