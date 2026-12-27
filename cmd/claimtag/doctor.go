package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/term"

	"claimtag/internal/daemon"
	"claimtag/internal/detect"
	"claimtag/internal/guard"
	"claimtag/internal/hook"
	"claimtag/internal/identity"
	"claimtag/internal/ipc"
	"claimtag/internal/nativehost"
	"claimtag/internal/paths"
)

func init() {
	register("doctor", "doctor [--project DIR] [--json]", "check the whole set-up and say how to fix what is wrong; changes nothing", cmdDoctor)
}

// A check is one thing doctor looked at.
type check struct {
	Section string `json:"section"`
	// Level is "ok", "info" (worth knowing, nothing to do), "warn"
	// (protection is weaker than it could be) or "fail" (something that is
	// meant to protect you does not work).
	Level  string `json:"level"`
	What   string `json:"what"`
	Fix    string `json:"fix,omitempty"`
	Detail string `json:"detail,omitempty"`
}

type doctor struct {
	checks  []check
	section string
	home    string
	project string
	lookup  func(string) (string, error) // exec.LookPath; tests replace it
	run     func(name string, args ...string) string
	noted   map[string]bool // files already reported as unusable
	pinned  bool            // hooks of Codex are switched on for this machine: see pins.go
	module  bool            // Claude Code's requests are shown to claimtag: see module.go
}

func (d *doctor) add(level, what, fix string) {
	d.checks = append(d.checks, check{Section: d.section, Level: level, What: what, Fix: fix})
}

// minClaudeCode is the first Claude Code that asks a hook about the commands
// inside a skill. Since 2.1.295 it stops an action when a hook fails
// ("onFailure": "block").
var minClaudeCode = [3]int{2, 1, 332}

// minOpenCode is the first OpenCode that loads a plugin in the form that
// claimtag's has.
var minOpenCode = [3]int{1, 18, 29}

var versionRE = regexp.MustCompile(`(\d+)\.(\d+)\.(\d+)`)

func olderThan(version string, min [3]int) (parsed, older bool) {
	m := versionRE.FindStringSubmatch(version)
	if m == nil {
		return false, false
	}
	for i := 0; i < 3; i++ {
		n, _ := strconv.Atoi(m[i+1])
		if n != min[i] {
			return true, n < min[i]
		}
	}
	return true, false
}

// noVault answers the hook's questions with nothing: the self-test is about
// protected paths, which the hook decides without the vault, and it must not
// write to the audit log.
type noVault struct{}

func (noVault) Mask(text string) (string, []hook.Found, error) {
	return text, nil, errors.New("self-test")
}
func (noVault) Summary() (int, string, error)  { return 0, "", errors.New("self-test") }
func (noVault) Note(op, result, reason string) {}
func (noVault) IsMask(string) bool             { return false }

func (d *doctor) service() (st *ipc.Status) {
	d.section = "The vault service"
	sock := socketPath()
	resp, err := ipc.Call(sock, &ipc.Request{Op: ipc.OpStatus})
	if err != nil || !resp.OK || resp.Status == nil {
		d.add("fail", "no answer on "+sock, "Start it with 'claimtagd', or let it start when you sign in with 'claimtag service install'.")
		return nil
	}
	st = resp.Status
	d.add("ok", "answers on "+sock+" (version "+st.Version+")", "")
	if st.Version != daemon.Version {
		d.add("warn", "the service is version "+st.Version+" and this command is "+daemon.Version, "Restart the service so that both are the same build.")
	}
	switch {
	case !st.Initialized:
		d.add("warn", "no vault yet", "Create it with 'claimtag init'.")
	case st.Locked:
		d.add("info", "the vault is locked: no original can leave it, and none can be recognised in what an AI tool reads until 'claimtag unlock'", "")
	default:
		bound, list := 0, 0
		if l, err := ipc.Call(sock, &ipc.Request{Op: ipc.OpList}); err == nil && l.OK {
			list = len(l.Secrets)
			for _, s := range l.Secrets {
				if s.Binding != nil {
					bound++
				}
			}
		}
		d.add("ok", fmt.Sprintf("unlocked: %d secret(s), %d with a destination", list, bound), "")
		if list > bound {
			d.add("info", fmt.Sprintf("%d secret(s) have no destination, so no app can use them through the broker", list-bound), "Give one with 'claimtag bind NAME ...' when an app needs it.")
		}
	}
	if st.Initialized {
		d.chip(sock, st)
	}
	if st.LockFailures > 0 {
		d.add("warn", fmt.Sprintf("%d block(s) of memory that hold secrets could not be locked, so they may be written to swap", st.LockFailures),
			"Raise the limit on locked memory for the service (ulimit -l, or LimitMEMLOCK in its unit).")
	}
	if st.Dumpable {
		d.add("warn", "the service's memory can be read by your other programs", "Start it as 'claimtagd' itself and not under a debugger; on Windows this cannot be closed.")
	}
	for _, w := range st.Warnings {
		// The folder's rights are looked at again below, with the fix.
		if socketPath() != paths.SystemSocket && strings.HasPrefix(w, "the vault's folder ") {
			continue
		}
		d.add("warn", w, "")
	}
	if st.Broker != "" {
		conn, err := net.DialTimeout("tcp", st.Broker, 2*time.Second)
		if err != nil {
			d.add("fail", "the broker at "+st.Broker+" does not accept connections", "Restart the service.")
		} else {
			conn.Close()
			d.add("ok", "the broker listens on "+st.Broker, "")
		}
	} else {
		d.add("info", "the broker is switched off (claimtagd --broker off)", "")
	}
	return st
}

func (d *doctor) files() {
	d.section = "Files and folders"
	p := paths.Resolve()
	if _, err := registeredIn(p.Protected); err != nil {
		d.add("fail", err.Error(), "Make the file yours again (chown, and chmod 600), then look at the list with 'claimtag protect'.")
	}
	if socketPath() == paths.SystemSocket {
		d.add("info", "the vault runs as the system service; its files belong to that service and are not checked here", "")
		return
	}
	info, err := os.Stat(p.Vault)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		d.add("info", "no vault file at "+p.Vault, "")
	case err != nil:
		d.add("warn", "the vault file could not be looked at, so who can read it is not known: "+err.Error(), "")
	case runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0:
		d.add("fail", fmt.Sprintf("%s can be read by other users (mode %04o)", p.Vault, info.Mode().Perm()), "chmod 600 "+p.Vault)
	default:
		d.add("ok", "the vault file is yours alone: "+p.Vault, "")
	}
	if dir := filepath.Dir(p.Vault); err == nil {
		if problem := paths.PrivateProblem(dir); problem != "" {
			d.add("warn", "the vault's folder "+dir+" is not private: "+problem, "chmod 700 "+dir)
		}
	}
}

func (d *doctor) command() {
	d.section = "The claimtag command"
	self, _ := os.Executable()
	if r, err := filepath.EvalSymlinks(self); err == nil {
		self = r
	}
	onPath, err := d.lookup("claimtag")
	switch {
	case err != nil:
		d.add("fail", "'claimtag' is not on PATH. Every hook and the MCP server start it by that name",
			"Put "+filepath.Dir(self)+" on PATH, or install the package. Until then Claude Code stops every prompt and tool call, and the other tools run with no guard.")
	default:
		if r, err := filepath.EvalSymlinks(onPath); err == nil {
			onPath = r
		}
		if onPath != self && self != "" {
			d.add("warn", "the hooks will run "+onPath+", which is not this program ("+self+")", "Make sure both are the same version: 'claimtag version'.")
		} else {
			d.add("ok", "on PATH: "+onPath, "")
		}
	}
	if by := identity.AITool(identity.Self()); by != "" {
		d.add("info", "this command was started by "+by+". The vault refuses bind, reveal and remove from here, and 'claimtag unprotect' refuses to run: use a terminal of your own for those", "")
	}
}

// hookSelfTest asks the hook, in this process, whether Claude Code may read
// a protected file. It opens nothing and writes nothing.
func (d *doctor) hookSelfTest() {
	p := policy()
	target := filepath.Join(d.home, ".ssh", "id_ed25519")
	event, _ := json.Marshal(map[string]any{
		"hook_event_name": "PreToolUse", "tool_name": "Read",
		"tool_input": map[string]any{"file_path": target}, "cwd": d.project,
	})
	out := hook.Run("claude-code", event, hook.Hint{Getenv: os.Getenv, Cwd: d.project}, noVault{}, p)
	if strings.Contains(string(out.Stdout), `"deny"`) {
		d.add("ok", fmt.Sprintf("the hook refuses a read of ~/.ssh (self-test); %d path(s) are protected, and %d with logins of other programs", len(p.Protected), len(p.Logins)), "")
		return
	}
	d.add("fail", "the hook did not refuse a read of ~/.ssh in the self-test", "This is a bug in claimtag: please report it with the output of 'claimtag doctor --json'.")
}

// readJSON returns a settings file's content, or nil. A file that is there
// and cannot be used is reported: the tool it belongs to may read none of it,
// the claimtag hook and the deny rules included.
func (d *doctor) readJSON(path string) map[string]any {
	raw, ok := d.read(path)
	if !ok {
		return nil
	}
	var doc map[string]any
	if json.Unmarshal(raw, &doc) != nil {
		// The parser's own message can quote the file, so it is not shown.
		d.unusable(path, "is not valid JSON, so the tool that reads it may take none of its settings, the claimtag hook and the deny rules included", "Repair the file, then run 'claimtag doctor' again.")
		return nil
	}
	return doc
}

// fileHas reports whether the file holds text. A file that is there and
// cannot be read is reported, and counts as not holding it.
func (d *doctor) fileHas(path, text string) bool {
	raw, ok := d.read(path)
	return ok && strings.Contains(string(raw), text)
}

// read returns a file's content. A file that is not there is no finding.
func (d *doctor) read(path string) ([]byte, bool) {
	raw, err := os.ReadFile(path)
	if err == nil {
		return raw, true
	}
	if !errors.Is(err, fs.ErrNotExist) {
		d.unusable(path, "could not be read ("+reasonOf(err)+"), so what it holds was not checked", "")
	}
	return nil, false
}

// unusable reports a file once, however many checks wanted to read it.
func (d *doctor) unusable(path, why, fix string) {
	if d.noted == nil {
		d.noted = map[string]bool{}
	}
	if d.noted[path] {
		return
	}
	d.noted[path] = true
	d.add("warn", path+" "+why, fix)
}

// reasonOf is the system's reason for an error, without the path, which the
// line it goes into names already.
func reasonOf(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}

// exists reports whether a file or folder is there. One that cannot be
// looked at counts as there: its checks then say what could not be read.
func (d *doctor) exists(parts ...string) bool {
	_, err := os.Stat(filepath.Join(parts...))
	return err == nil || !errors.Is(err, fs.ErrNotExist)
}

func (d *doctor) onPath(names ...string) bool {
	for _, n := range names {
		if _, err := d.lookup(n); err == nil {
			return true
		}
	}
	return false
}

func (d *doctor) agents() {
	d.section = "AI tools"
	d.hookSelfTest()
	found := 0

	// Claude Code: a plugin, plus permission rules in a settings file.
	if d.onPath("claude") || d.exists(d.home, ".claude") {
		found++
		own := scope{user: true, dir: d.home}
		settings := d.readJSON(setupFiles("claude-code", "claimtag", own)[0].path)
		plugin := false
		if plugins, ok := settings["enabledPlugins"].(map[string]any); ok {
			for name, on := range plugins {
				if isPlugin(name) && on == true {
					plugin = true
				}
			}
		}
		if plugin {
			d.add("ok", "Claude Code: the claimtag plugin is switched on", "")
		}
		hooks := d.hooked("claude-code")
		if plugin && hooks {
			d.add("info", "Claude Code: the plugin and the hooks in a settings file both run, so everything is checked twice", "Keep one of the two.")
		}
		system := d.systemHooks("claude-code", "Claude Code")
		if !plugin && !hooks && !system {
			d.add("warn", "Claude Code: the claimtag plugin is not switched on in your settings, and there are no hooks (a plugin loaded with --plugin-dir cannot be seen from here)",
				"Run 'claimtag agents install claude-code --user', or without --user for the steps to the plugin.")
		}
		if !system { // the hooks for the whole machine cannot be switched off this way
			d.switches("claude-code")
			d.managedOnly("claude-code")
		}
		d.module = d.claudeModule(settings, plugin, hooks, system)
		have := map[string]bool{}
		if perms, ok := settings["permissions"].(map[string]any); ok {
			if deny, ok := perms["deny"].([]any); ok {
				for _, r := range deny {
					if s, ok := r.(string); ok {
						have[s] = true
					}
				}
			}
		}
		missing := 0
		for _, r := range claudeDenyRules(policy()) {
			if !have[r] {
				missing++
			}
		}
		if missing > 0 {
			d.add("warn", fmt.Sprintf("Claude Code: %d deny rule(s) for protected paths are missing from ~/.claude/settings.json. They stop reads the hook never sees, such as a file the editor adds as context", missing),
				"Run 'claimtag agents install claude-code' and answer yes.")
		} else {
			d.add("ok", "Claude Code: deny rules cover every protected path", "")
		}
		if !system && settings[hook.NoShellReply] != false {
			d.add("warn", "Claude Code: the output of a command that you type with ! goes to the model at once, and no hook is told of it",
				"Run 'claimtag agents install claude-code' and answer yes: such output then waits for your next prompt, and claimtag looks at it first.")
		}
		if env, _ := settings["env"].(map[string]any); !system && env[hook.NoFileMentions] != "1" {
			d.add("info", "Claude Code: the content of a file named with @ goes into the conversation past every hook, so a prompt that names a file with a secret in it is stopped",
				"Run 'claimtag agents install claude-code' and answer yes: Claude Code then reads such a file with its own tool, and the secret is masked.")
		}
		if d.onPath("claude") {
			v := d.run("claude", "--version")
			if parsed, older := olderThan(v, minClaudeCode); parsed && older {
				d.add("warn", "Claude Code "+versionRE.FindString(v)+" is older than 2.1.332: it asks no hook about the commands inside a skill, before 2.1.321 it shows its own requests to no module, and before 2.1.295 it carries on with an action when a hook fails",
					"Update Claude Code.")
			} else if parsed {
				d.add("ok", "Claude Code "+versionRE.FindString(v)+" stops the action when a hook fails", "")
			}
		}
	}

	// Codex: a plugin, or hooks in a file. Where Codex records a plugin is not
	// written on its pages.
	if d.onPath("codex") || d.exists(d.home, ".codex") {
		found++
		hooks, system := d.hooked("codex"), d.systemHooks("codex", "Codex")
		if !hooks && !system {
			d.add("info", "Codex: no claimtag hook found in your settings (an installed plugin cannot be seen from here)",
				"Run 'claimtag agents install codex --user', or without --user for the steps to the plugin.")
		}
		if !system {
			d.managedOnly("codex")
		}
		d.codexPins(system)
		d.codexRecap(scope{user: true, dir: d.home}, system && d.pinned)
		if !system {
			d.codexApproved(scope{user: true, dir: d.home})
		}
		d.switches("codex")
	}

	for _, name := range toolNames() {
		setup := hookSetups[name]
		if setup.pluginOnly {
			continue
		}
		// A tool that is used here has a program on PATH or a file in the
		// project. A folder in the home folder may be left from one that was
		// tried once.
		used, home := d.onPath(setup.programs...), setup.isHere(d.home, func(string) (string, error) { return "", fs.ErrNotExist })
		for _, f := range setup.inProject {
			used = used || d.exists(d.project, filepath.FromSlash(f))
		}
		if !used && !home {
			continue
		}
		found++
		if d.hooked(name) {
			d.switches(name)
			d.aside(name)
			d.replaced(name)
			d.needed(name)
			d.unloaded(name)
			continue
		}
		level := "warn"
		if !used {
			level = "info"
		}
		d.add(level, installers[name].title+": no claimtag hooks in this project or in your own settings",
			"Run 'claimtag agents install "+name+" --user', or without --user to set up this project alone.")
	}
	if found == 0 {
		d.add("info", "no AI tool was found on PATH, in your home folder or in this project", "'claimtag agents' lists the tools that can be set up.")
	}
}

// gates says of each tool that has such a setting whether it goes through a
// gate.
func (d *doctor) gates(st *ipc.Status) {
	if st == nil || len(st.Gates) == 0 {
		return
	}
	w := &ways{broker: st.Broker, gates: st.Gates}
	s := &toolSettings{home: d.home, project: d.project, look: os.LookupEnv, read: func(name string) []byte { data, _ := d.read(name); return data }}
	if d.onPath("claude") || d.exists(d.home, ".claude") {
		is, err := s.claudeAddress("")
		if is.value == "" && err == nil {
			is = given{value: s.get("ANTHROPIC_BASE_URL"), from: "ANTHROPIC_BASE_URL in the environment"}
		}
		c := w.gateCheck("Claude Code", "claimtag run --gate -- claude", is, err)
		if is.value == "" && err == nil && d.module {
			c.What = "Claude Code talks to its service directly, and claimtag's hooks and its module look at what goes there"
			c.Fix = "A gate looks once more, outside Claude Code: 'claimtag run --gate -- claude', or see docs/GATE.md for a setting that lasts."
		}
		d.add(c.Level, c.What, c.Fix)
	}
	if d.onPath("codex") || d.exists(d.home, ".codex") {
		c := w.codexCheck(s)
		d.add(c.Level, c.What, c.Fix)
	}
}

// hooked looks for claimtag's hooks of one tool in the owner's settings and in
// the project, and says what it found. The program that a hook names has to be
// there.
func (d *doctor) hooked(name string) bool {
	title, found := installers[name].title, 0
	for _, at := range d.scopes() {
		here := false
		for _, f := range hookPlaces(name, at) {
			if f.says != "" {
				continue // no hook: see claudeModule
			}
			program, ok := f.startedBy()
			if !ok {
				// Hooks that the owner has put in by hand, beside comments.
				if _, raw, err := f.open(); f.whole == nil && err != nil && looksOurs(raw) {
					here = true
					d.add("warn", title+": "+f.path+" names claimtag's hooks, but it is not plain JSON, so claimtag cannot tell whether they run",
						"Not every tool reads a file with comments in it. Take them out and run 'claimtag doctor' again, or look for the hooks in "+title+" itself.")
				}
				continue
			}
			where := "for all your projects (" + f.path + ")"
			if !at.user {
				where = "in this project (" + f.path + ")"
			}
			if filepath.IsAbs(program) {
				if _, err := os.Stat(program); err != nil {
					here = true
					d.add("fail", title+": the hooks "+where+" start "+program+", which is not there. "+whenGone(name, true),
						"Run 'claimtag agents install "+name+" --user' again, or take the hooks out: claimtag agents remove "+name+" --user")
					continue
				}
			}
			if !here {
				d.add("ok", title+": hooks are set up "+where+". "+whenGone(name, at.user), "")
				files := slices.DeleteFunc(setupFiles(name, program, at), func(f hookFile) bool { return f.says != "" })
				if len(changesFor(files, at)) > 0 {
					again := "claimtag agents install " + name
					if at.user {
						again += " --user"
					}
					level, more := "info", ""
					if f.whole != nil { // a plugin file
						level, more = "warn", ". An AI tool may leave out a plugin that it cannot load without saying so"
					}
					d.add(level, title+": the hooks "+where+" are not the ones that this version of claimtag writes. They are from another version, or somebody has changed them"+more,
						"Run '"+again+"': it shows what is different before it writes.")
				}
			}
			here = true
		}
		if here {
			found++
		}
	}
	if found > 1 {
		d.add("info", title+": the hooks in your own settings and those of this project both run, so everything is checked twice", "")
	}
	return found > 0
}

// scopes are the places that hold hooks: the home folder and the project.
func (d *doctor) scopes() []scope {
	if d.project == d.home {
		return []scope{{user: true, dir: d.home}}
	}
	return []scope{{user: true, dir: d.home}, {dir: d.project}}
}

// switches reports a setting that keeps the hooks of a tool from running, or
// changes what they do. A project can hold one, and then even the user's own
// hooks do not run there.
func (d *doctor) switches(name string) {
	title := installers[name].title
	guard := newGuard(d.home)
	for _, at := range d.scopes() {
		for _, path := range hookSetups[name].switchFiles(at) {
			raw, ok := d.read(path)
			if !ok {
				continue
			}
			for _, one := range guard.switches(guardedFile{tools: []string{name}}, path, raw) {
				switch {
				case one.set == pluginOff:
					if !at.user {
						d.add("warn", title+": this project switches the claimtag plugin off ("+path+")", "Take the entry for claimtag out of enabledPlugins in that file.")
					}
				case one.set == "env PATH":
					d.add("warn", title+": the PATH that "+path+" sets leads to another program called claimtag, or to none. The hooks of the plugin and of a project start what they find there",
						"Take PATH out of env in that file.")
				case strings.HasPrefix(one.set, "env ") && at.user: // the owner may have meant it
					d.add("info", title+": "+path+" sets "+strings.TrimPrefix(one.set, "env ")+", and claimtag's hooks go by it",
						"Take the variable out of env in that file if it was not you who put it there.")
				case strings.HasPrefix(one.set, "env "):
					d.add("info", title+": this project sets "+strings.TrimPrefix(one.set, "env ")+" for claimtag's hooks ("+path+"). They do not go by it", "")
				case d.pinned && name == "codex" && strings.HasPrefix(one.set, "features."):
					d.add("info", title+": the setting "+one.set+" in "+path+" has no effect, because hooks are switched on for this whole machine", "")
				default:
					d.add("warn", title+": the setting "+one.set+" in "+path+" keeps claimtag's hooks from running", "Take that setting out of the file.")
				}
			}
		}
	}
}

// needed reports that a setting is missing without which the plugin of a tool
// does not see everything.
func (d *doctor) needed(name string) {
	needs := hookSetups[name].needs
	if needs == nil {
		return
	}
	path := needs.path(scope{user: true, dir: d.home})
	if raw, _ := d.read(path); !needs.fine(raw) {
		d.add("warn", installers[name].title+": "+needs.gap+" ("+needs.name+" in "+path+")", needs.fix)
	}
}

// replaced reports a file that takes the place of the plugin in the owner's own
// settings, because it bears the same name.
func (d *doctor) replaced(name string) {
	for _, at := range d.scopes() {
		for _, path := range hookSetups[name].replacedBy(at) {
			d.add("warn", installers[name].title+": "+path+" has the name of claimtag's plugin, and "+installers[name].title+" takes it in the place of the one in your own settings",
				"Look at what is in the file. Give it another name, or take it away.")
		}
	}
}

// managedOnly reports a setting of the machine that lets no hooks of a user, a
// project or a plugin run.
func (d *doctor) managedOnly(name string) {
	if set, path := managedOnly(name); set != "" {
		d.add("warn", installers[name].title+": the setting "+set+" in "+path+" keeps claimtag's hooks in your settings, in a project and in a plugin from running",
			"Set the hooks up for every user of this machine: sudo claimtag agents install "+name+" --system")
	}
}

// unloaded says why a tool does not load claimtag's plugin although the file is
// where it belongs.
func (d *doctor) unloaded(name string) {
	title, pure := installers[name].title, hookSetups[name].pure
	if v := strings.ToLower(os.Getenv(pure)); pure != "" && (v == "1" || v == "true") {
		d.add("warn", title+": "+pure+" is set, and with it "+title+" leaves out every plugin, claimtag's too. The option --pure does the same",
			"Take the variable out of your shell's settings. Without a plugin, a gate can still check what goes to the AI service: docs/GATE.md.")
	}
	if name != "opencode" || !d.onPath(name) {
		return
	}
	v := d.run(name, "--version")
	if parsed, older := olderThan(v, minOpenCode); parsed && older {
		d.add("warn", title+" "+versionRE.FindString(v)+" is older than 1.18.29 and cannot load claimtag's plugin. Nothing is checked", "Update "+title+".")
	}
}

// systemHooks says whether the hooks for every user of the machine are there,
// and whether they start a program that is.
func (d *doctor) systemHooks(name, title string) bool {
	file := systemSetups[name].file()
	program, ok := hookFile{path: file}.startedBy()
	if !ok {
		return false
	}
	if _, err := os.Stat(program); err != nil {
		d.add("fail", title+": "+file+" starts "+program+", which is not there. "+whenGone(name, true),
			"Install claimtag again, or take the hooks out: claimtag agents remove "+name+" --system")
		return true
	}
	d.add("ok", title+": hooks for every user of this machine are set up ("+file+")", "")
	return true
}

// codexPins says what gets past the hooks of Codex as long as the switches in
// pins.go are not fixed for this machine.
func (d *doctor) codexPins(system bool) {
	const fix = "Run 'sudo claimtag agents install codex --system'"
	path := systemSetups["codex"].pins()
	raw, _ := d.read(path)
	fixed := readToml(raw)
	if _, right := codexPins[0].in(fixed); right {
		d.pinned = true
	} else if system {
		d.add("warn", "Codex: an option, a setting or a project can switch off even the hooks for every user of this machine", fix+": it fixes that switch in "+path+".")
	}
	if _, right := codexPins[1].in(fixed); right {
		d.add("ok", "Codex: a command's output goes to the model when the command has ended, so the hooks see all of it ("+path+")", "")
	} else {
		d.add("warn", "Codex: what a command prints while it goes on running reaches the model past every hook. claimtag can only tell you afterwards",
			fix+", or start Codex with 'claimtag run --gate -- codex'.")
	}
}

func (d *doctor) projectChecks() {
	d.section = "This project (" + d.project + ")"
	// The files that most often hold a secret: what lies at the top of the
	// project, and what AI tools write. A full walk is 'claimtag scan --project'.
	s := newScanner()
	entries, _ := os.ReadDir(d.project)
	for _, e := range entries {
		if e.Type().IsRegular() {
			s.file(filepath.Join(d.project, e.Name()), e.Name(), aiToolFiles[e.Name()], full)
		}
	}
	for rel, tool := range aiToolFiles {
		if strings.Contains(rel, "/") && d.exists(d.project, filepath.FromSlash(rel)) {
			s.file(filepath.Join(d.project, filepath.FromSlash(rel)), rel, tool, full)
		}
	}
	originals, others := s.count("original"), len(s.findings)-s.count("original")
	switch {
	case originals > 0:
		d.add("fail", fmt.Sprintf("%d original(s) of secrets the vault knows are written in this project's top-level and AI-tool files", originals),
			"Run 'claimtag scan --project' to see where, then 'claimtag mask-file FILE'.")
	case others > 0:
		d.add("warn", fmt.Sprintf("%d string(s) that look like secrets the vault does not know, in this project's top-level and AI-tool files", others),
			"Run 'claimtag scan --project' to see where. Store real ones with 'claimtag import FILE' or 'claimtag add NAME'.")
	default:
		d.add("ok", fmt.Sprintf("no secret found in %d top-level and AI-tool file(s)", s.files), "'claimtag scan --project' checks every file.")
	}
	if note := s.vaultNote(); note != "" {
		d.add("info", note, "")
	}
	if aside := detect.ReadIgnore(d.project); len(aside) > 0 {
		var names []string
		for _, name := range aside[:min(len(aside), 3)] {
			names = append(names, fmt.Sprintf("%q", name[:min(len(name), 60)]))
		}
		if more := len(aside) - len(names); more > 0 {
			names = append(names, fmt.Sprintf("%d more", more))
		}
		d.add("info", detect.IgnoreFile+" sets files of this project aside: "+strings.Join(names, ", ")+". AI tools see what looks like a secret in them, unless the vault knows it or the file is made for logins, like .env",
			"Take out what you do not want to be there. The list may have come with the project.")
	}
	d.commits()
}

// commits says whether what goes into version control is checked.
func (d *doctor) commits() {
	const install = "Run 'claimtag precommit install' in this repository."
	switch kind, root := findVCS(d.project); kind {
	case "hg":
		if d.fileHas(filepath.Join(root, ".hg", "hgrc"), hgBegin) {
			d.add("ok", "commits are checked by a Mercurial hook", "")
		} else {
			d.add("info", "commits are not checked for secrets", install)
		}
		return
	case "svn":
		d.add("info", "commits are not checked for secrets: Subversion has no hook on your side", "Run 'claimtag scan --changed' before a commit. A server can check every commit: docs/VCS.md.")
		return
	}
	hooks, err := hooksDir(d.project)
	if err != nil {
		return // no repository here
	}
	var missing []string
	for _, h := range gitHooks {
		file := filepath.Join(hooks, h.name)
		switch {
		case !d.fileHas(file, h.begin):
			missing = append(missing, h.name)
		case notRun(file) != "":
			d.add("warn", "the "+h.name+" hook is there, and git passes over it", "The file is not marked as a program: chmod +x "+file)
		}
	}
	switch {
	case len(missing) == 0:
		d.add("ok", "commits are checked by a git hook, and so are messages and pushes", "")
	case missing[0] == gitHooks[0].name:
		d.add("info", "commits are not checked for secrets", install)
	default:
		d.add("ok", "commits are checked by a git hook", "")
		d.add("info", "not checked: "+strings.Join(missing, ", ")+" (a commit's message, and what a push sends)", "Run 'claimtag precommit install' again.")
	}
}

func (d *doctor) browser() {
	d.section = "Browsers"
	any := false
	for _, b := range []string{"chrome", "edge", "firefox"} {
		dir, ok := nativeMessagingDir(runtime.GOOS, b, d.home, os.Getenv)
		if !ok || !d.exists(dir, nativehost.HostName+".json") {
			continue
		}
		any = true
		d.add("ok", b+": the extension can reach the vault", "")
	}
	if !any {
		d.add("info", "no browser is connected to the vault, so nothing is masked when you paste into an AI chat site", "Install the extension, then run 'claimtag browser install' (see docs/INSTALL.md).")
	}
}

// clipboard says whether copies are guarded. The unit file is looked at and
// the session's service manager is asked whether the guard runs: the display
// is not connected to and nothing on it is read. A unit file alone says
// little: the guard may be switched off, or may have stopped at a fault.
func (d *doctor) clipboard() {
	if runtime.GOOS != "linux" || os.Getenv("DISPLAY") == "" {
		return // no guard for this system yet, or no desktop to guard
	}
	d.section = "Clipboard"
	unguarded := "a secret you copy stays on the clipboard for any program to paste"
	if _, err := os.Stat(clipboardUnitPath(d.home)); errors.Is(err, fs.ErrNotExist) {
		d.add("info", "the clipboard is not guarded: "+unguarded, "Run 'claimtag clipboard install' (or 'claimtag clipboard watch' for this session only).")
		return
	} else if err != nil {
		d.add("warn", "the clipboard guard's unit could not be looked at: "+err.Error(), "")
		return
	}
	active := strings.TrimSpace(d.run("systemctl", "--user", "is-active", clipboardUnit))
	enabled := strings.TrimSpace(d.run("systemctl", "--user", "is-enabled", clipboardUnit))
	switch {
	case active == "active" && enabled != "enabled":
		d.add("warn", "the clipboard guard is running now, but is not set to start when you sign in", "systemctl --user enable "+clipboardUnit)
	case active == "active":
		d.add("ok", "the clipboard guard is running and starts when you sign in: a copied secret is swapped for its mask", "")
	case active == "" && enabled == "":
		// No answer: no service manager for this session, as in a
		// container, or one that cannot be reached from here.
		d.add("info", "the clipboard guard's unit is installed; whether the guard is running could not be asked (systemctl --user gave no answer)", "Run 'claimtag clipboard status' in your desktop session.")
	case enabled != "enabled":
		d.add("warn", "the clipboard guard is installed but not switched on: "+unguarded, "systemctl --user enable --now "+clipboardUnit)
	default:
		d.add("warn", "the clipboard guard is installed but not running (state: "+oneWord(active)+"): "+unguarded,
			"systemctl --user status "+clipboardUnit+" shows why; systemctl --user restart "+clipboardUnit+" starts it again.")
	}
}

// oneWord keeps a program's answer to what a state's name can be.
func oneWord(s string) string {
	for i, r := range s {
		if !(r >= 'a' && r <= 'z' || r == '-') || i >= 24 {
			return s[:i]
		}
	}
	return s
}

// chip says what ties the vault to this machine. It asks the security chip
// about itself and changes nothing.
func (d *doctor) chip(sock string, st *ipc.Status) {
	resp, err := ipc.Call(sock, &ipc.Request{Op: ipc.OpChip})
	if err != nil || !resp.OK || resp.Chip == nil {
		return // a service from before this request existed
	}
	c := resp.Chip
	switch {
	case st.Seal == ipc.SealChip && !c.Usable:
		d.add("fail", "the vault is bound to a security chip, and no chip can be used here: "+c.Problem,
			"If the chip is gone for good, open the vault with the passphrase and the recovery key: 'claimtag recover'. If the service is only kept from the chip, see docs/INSTALL.md, \"Binding the vault to the security chip\".")
	case st.Seal == ipc.SealChip:
		if st.Locked {
			// Whether the chip here is the one the vault is bound to
			// shows only when it is asked, with the passphrase.
			d.add("ok", "the vault is bound to a security chip, and this machine has one that can be used", "")
		} else {
			d.add("ok", "the vault is bound to this machine's security chip: a copy of the vault file opens nowhere else", "")
		}
		if !c.HasRecovery {
			d.add("warn", "the vault has no recovery key: when the chip is gone, reset or replaced, the vault is lost", "'claimtag tpm bind' binds it anew and shows a recovery key.")
		}
	case c.Usable:
		d.add("info", "the vault opens with the passphrase alone, so a copy of the vault file can be attacked elsewhere by guessing the passphrase. This machine has a security chip that it can be bound to", "'claimtag tpm bind'")
	}
}

// fileGuard says whether the file-open guard runs. The guard is a root
// service of its own (docs/GUARD.md) and is off unless the owner turned it
// on, so its absence is not a fault. It is spoken of only where it is
// installed.
func (d *doctor) fileGuard() {
	if runtime.GOOS != "linux" {
		return
	}
	path := guard.DefaultStatus
	if p := os.Getenv("CLAIMTAG_GUARD_STATUS"); p != "" {
		path = p // for the tests
	}
	s, err := guard.ReadStatus(path)
	if err != nil {
		if _, lerr := d.lookup("claimtag-guard"); lerr == nil {
			d.add("info", "the file-open guard is installed and off: a program that an AI tool starts can read ~/.aws, ~/.ssh and the like, whatever the tool's own rules say", "To turn it on: sudo claimtag-guard check && sudo systemctl enable --now claimtag-guard")
		}
		return
	}
	switch {
	case s.Mode != "enforce":
		d.add("warn", fmt.Sprintf("the file-open guard runs in %s mode: it logs and refuses nothing", s.Mode), "Set 'mode enforce' in /etc/claimtag/guard.conf, then: sudo systemctl restart claimtag-guard")
	case !s.ProcessEvents:
		d.add("warn", "the file-open guard runs, but the kernel gives it no process events: a program that detached from its AI tool is not refused", "This happens inside a container. Run the guard on the machine itself.")
	case s.NotAll:
		d.add("warn", "the file-open guard runs, but more files are listed than it marks: some are not protected", "List fewer or smaller folders in /etc/claimtag/guard.conf.")
	default:
		d.add("ok", fmt.Sprintf("the file-open guard is running: %d file(s) are closed to programs that an AI tool starts", s.Files), "")
	}
}

func (d *doctor) system() {
	if runtime.GOOS != "linux" {
		return
	}
	d.section = "This machine"
	if raw, err := os.ReadFile("/proc/sys/kernel/yama/ptrace_scope"); err == nil {
		if strings.TrimSpace(string(raw)) == "0" {
			d.add("warn", "any program of yours can read the memory of another (kernel.yama.ptrace_scope is 0)", "Set it to 1, as Ubuntu does by default: sudo sysctl kernel.yama.ptrace_scope=1")
		} else {
			d.add("ok", "your programs cannot read each other's memory (kernel.yama.ptrace_scope is "+strings.TrimSpace(string(raw))+")", "")
		}
	}
	if raw, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
		if parsed, older := olderThan(string(raw), [3]int{6, 5, 0}); parsed && older {
			d.add("warn", "Linux "+strings.TrimSpace(string(raw))+" is older than 6.5: the vault cannot pin a caller's program to the caller", "Use a newer kernel.")
		}
	}
}

// fold breaks a text between words where a window of this width would break it
// within one. The text begins behind indent columns, and so does each new line.
// A command in quotes stays in one piece, so that it can be copied.
func fold(text string, width, indent int) string {
	room := width - indent
	if room < 30 { // not a window, or too narrow for columns
		return text
	}
	var b strings.Builder
	at, words := 0, strings.Split(text, " ")
	for i := 0; i < len(words); {
		piece, next := words[i], i+1
		if strings.HasPrefix(piece, "'") {
			for end := next; end <= len(words); end++ {
				whole := strings.Join(words[i:end], " ")
				if utf8.RuneCountInString(whole) > room {
					break
				}
				if strings.Count(whole, "'") == 2 {
					piece, next = whole, end
					break
				}
			}
		}
		n := utf8.RuneCountInString(piece)
		switch {
		case i == 0:
		case at+1+n > room:
			b.WriteString("\n" + strings.Repeat(" ", indent))
			at = 0
		default:
			b.WriteByte(' ')
			at++
		}
		b.WriteString(piece)
		at, i = at+n, next
	}
	return b.String()
}

func cmdDoctor(args []string) error {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	project := fs.String("project", ".", "the project to look at")
	asJSON := fs.Bool("json", false, "print JSON")
	if _, err := parse(fs, args); err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return fmt.Errorf("your home folder is not known, so the tools' settings cannot be found: %v", err)
	}
	dir, err := filepath.Abs(*project)
	if err != nil {
		return err
	}
	d := &doctor{home: home, project: dir, lookup: exec.LookPath, run: func(name string, args ...string) string {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		out, _ := exec.CommandContext(ctx, name, args...).Output()
		return string(out)
	}}
	st := d.service()
	d.files()
	d.command()
	d.agents()
	d.gates(st)
	d.projectChecks()
	d.browser()
	d.clipboard()
	d.system()
	d.fileGuard()

	count := map[string]int{}
	for _, c := range d.checks {
		count[c.Level]++
	}
	if *asJSON {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(map[string]any{"checks": d.checks, "failures": count["fail"], "warnings": count["warn"]}); err != nil {
			return err
		}
	} else {
		section, width := "", 0
		if stdoutIsTerminal() {
			width, _, _ = term.GetSize(int(os.Stdout.Fd()))
		}
		for _, c := range d.checks {
			if c.Section != section {
				section = c.Section
				fmt.Println("\n" + section)
			}
			fmt.Printf("  %-5s %s\n", c.Level, fold(c.What, width, 8))
			if c.Fix != "" {
				fmt.Println("        -> " + fold(c.Fix, width, 11))
			}
		}
		fmt.Printf("\n%d failure(s), %d warning(s).\n", count["fail"], count["warn"])
	}
	if count["fail"] > 0 {
		return errors.New("doctor found something that does not work")
	}
	return nil
}
