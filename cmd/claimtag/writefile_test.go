//go:build !windows

package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"claimtag/internal/paths"
)

// files is a folder for one test, with helpers that fail the test.
type files struct {
	t   *testing.T
	dir string
}

// The folder is named the way the system itself names it: on macOS the
// temporary folder is reached through a link (/var is /private/var), and a
// test that compares a path with the one a link leads to needs both written
// the same way.
func newFiles(t *testing.T) files {
	dir := t.TempDir()
	if r, err := filepath.EvalSymlinks(dir); err == nil {
		dir = r
	}
	return files{t, dir}
}

func (f files) path(parts ...string) string {
	return filepath.Join(append([]string{f.dir}, parts...)...)
}

func (f files) write(mode os.FileMode, content string, parts ...string) string {
	f.t.Helper()
	p := f.path(parts...)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), mode); err != nil {
		f.t.Fatal(err)
	}
	if err := os.Chmod(p, mode); err != nil {
		f.t.Fatal(err)
	}
	return p
}

func (f files) link(to string, parts ...string) string {
	f.t.Helper()
	p := f.path(parts...)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.Symlink(to, p); err != nil {
		f.t.Fatal(err)
	}
	return p
}

func (f files) read(p string) string {
	f.t.Helper()
	raw, err := os.ReadFile(p)
	if err != nil {
		f.t.Fatal(err)
	}
	return string(raw)
}

func (f files) mode(p string) os.FileMode {
	f.t.Helper()
	info, err := os.Stat(p)
	if err != nil {
		f.t.Fatal(err)
	}
	return info.Mode().Perm()
}

func (f files) isLink(p string) bool {
	info, err := os.Lstat(p)
	return err == nil && info.Mode()&os.ModeSymlink != 0
}

// noTemp fails the test when a temporary file was left in dir.
func (f files) noTemp(dir string) {
	f.t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		f.t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".claimtag-") && strings.HasSuffix(e.Name(), ".tmp") {
			f.t.Errorf("a temporary file was left behind: %s", e.Name())
		}
	}
}

func TestApplyChangesWritesNewFilesAndKeepsTheModeOfOldOnes(t *testing.T) {
	f := newFiles(t)
	fresh := f.path("new", "folder", "settings.json")
	private := f.write(0o600, "old", "private.json")
	hook := f.write(0o644, "old", "pre-commit")
	closed := f.write(0o600, "old", "closed-hook")
	err := applyChanges([]change{
		{path: fresh, content: []byte("fresh"), mode: 0o644},
		{path: private, content: []byte("new"), mode: 0o644},
		{path: hook, content: []byte("new"), mode: 0o755},
		{path: closed, content: []byte("new"), mode: 0o755},
	}, true)
	if err != nil {
		t.Fatal(err)
	}
	if f.read(fresh) != "fresh" || f.mode(fresh) != 0o644 {
		t.Errorf("the new file: %q, %v", f.read(fresh), f.mode(fresh))
	}
	// A file the owner closed to others stays closed.
	if f.read(private) != "new" || f.mode(private) != 0o600 {
		t.Errorf("a file with mode 0600 is now %v", f.mode(private))
	}
	// A hook becomes runnable for whoever may read it, and for nobody else.
	if f.mode(hook) != 0o755 || f.mode(closed) != 0o700 {
		t.Errorf("hooks: %v and %v, want 0755 and 0700", f.mode(hook), f.mode(closed))
	}
	f.noTemp(f.dir)
}

// The file that would hold the new content before it is moved into place
// had a name anybody could know. A link with that name led the write to
// any file of the owner.
func TestApplyChangesIsNotLedAstrayByAPlantedFile(t *testing.T) {
	f := newFiles(t)
	victim := f.write(0o600, "the owner's own file", "home", "victim")
	target := f.path("project", ".cursorignore")
	planted := f.link(victim, "project", ".cursorignore.claimtag-tmp")
	if err := applyChanges([]change{{path: target, content: []byte("ignore lines"), mode: 0o644, within: f.path("project")}}, true); err != nil {
		t.Fatal(err)
	}
	if got := f.read(victim); got != "the owner's own file" {
		t.Fatalf("the file the planted link leads to was written: %q", got)
	}
	if f.read(target) != "ignore lines" || f.isLink(target) {
		t.Errorf("the target: %q, a link: %v", f.read(target), f.isLink(target))
	}
	if !f.isLink(planted) {
		t.Error("the planted link was touched")
	}
	f.noTemp(f.path("project"))
}

// In the owner's own configuration a link is how dotfiles are kept in one
// folder: the file it leads to is changed, the link stays, and the owner
// is told before saying yes.
func TestApplyChangesFollowsALinkInTheOwnersConfiguration(t *testing.T) {
	f := newFiles(t)
	real := f.write(0o600, "{}", "dotfiles", "claude-settings.json")
	link := f.link(real, "home", ".claude", "settings.json")
	c := change{path: link, content: []byte(`{"new":true}`), mode: 0o644}
	target, note, err := writeTarget(c)
	if err != nil || target != real || !strings.Contains(note, real) {
		t.Fatalf("target %q, note %q, error %v", target, note, err)
	}
	if err := applyChanges([]change{c}, true); err != nil {
		t.Fatal(err)
	}
	if !f.isLink(link) || f.read(real) != `{"new":true}` || f.mode(real) != 0o600 {
		t.Errorf("a link: %v, content %q, mode %v", f.isLink(link), f.read(real), f.mode(real))
	}
	f.noTemp(f.path("dotfiles"))
	f.noTemp(f.path("home", ".claude"))

	// A link that leads nowhere, or to a folder, is not written through.
	nowhere := f.link(f.path("no", "such", "file"), "home", "dangling")
	folder := f.link(f.path("dotfiles"), "home", "to-a-folder")
	for _, p := range []string{nowhere, folder, f.path("dotfiles")} {
		if err := applyChanges([]change{{path: p, content: []byte("x"), mode: 0o644}}, true); !errors.Is(err, errNotWritten) {
			t.Errorf("%s: %v", p, err)
		}
	}
	if _, err := os.Stat(f.path("no")); err == nil {
		t.Error("the place a dangling link leads to was created")
	}
}

// Inside a project no link is followed: the project's content may come
// from somebody else, and a link there can lead to any file of the owner.
func TestApplyChangesFollowsNoLinkInsideAProject(t *testing.T) {
	f := newFiles(t)
	project := f.path("project")
	victim := f.write(0o600, "export PATH", "home", ".bashrc")
	other := f.path("home", "elsewhere")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	asFile := f.link(victim, "project", ".cursorignore")                       // the file itself is a link
	inside := f.link(f.path("project", "real.json"), "project", "linked.json") // even to a file of the project
	f.write(0o644, "{}", "project", "real.json")
	f.link(other, "project", ".kiro") // a folder on the way is a link
	viaFolder := f.path("project", ".kiro", "hooks", "claimtag.json")
	plain := f.path("project", ".gemini", "settings.json") // nothing wrong with this one

	err := applyChanges([]change{
		{path: asFile, content: []byte("ignore lines"), mode: 0o644, within: project},
		{path: inside, content: []byte("changed"), mode: 0o644, within: project},
		{path: viaFolder, content: []byte("hooks"), mode: 0o644, within: project},
		{path: plain, content: []byte("fine"), mode: 0o644, within: project},
	}, true)
	if !errors.Is(err, errNotWritten) {
		t.Fatalf("error: %v", err)
	}
	if f.read(victim) != "export PATH" || f.read(f.path("project", "real.json")) != "{}" {
		t.Error("a file behind a link was written")
	}
	if entries, _ := os.ReadDir(other); len(entries) != 0 {
		t.Errorf("something was created behind a linked folder: %v", entries)
	}
	if !f.isLink(asFile) || !f.isLink(inside) {
		t.Error("a link was replaced")
	}
	// The change that is in order is still made.
	if f.read(plain) != "fine" {
		t.Error("the change that had nothing wrong with it was not made")
	}
	// A file that is said to be in the project and is not.
	if _, _, err := writeTarget(change{path: f.path("home", "x"), within: project}); err == nil {
		t.Error("a path outside the project was accepted as inside it")
	}
	if _, _, err := writeTarget(change{path: f.path("project", "..", "home", "x"), within: project}); err == nil {
		t.Error("a path that leaves the project with .. was accepted")
	}
}

// A file that cannot be written keeps no other from being written. Taking the
// hooks out of every tool ended at the first such file, and the tools after it
// went on starting a program that was about to be removed.
func TestAFileThatCannotBeWrittenStopsNoOther(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root may write everywhere")
	}
	home := atHome(t)
	t.Setenv("PATH", t.TempDir())
	for _, dir := range []string{".codex", ".cursor", ".qwen", ".trae"} {
		if err := os.MkdirAll(filepath.Join(home, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	mode := func(m os.FileMode) {
		if err := os.Chmod(filepath.Join(home, ".codex"), m); err != nil {
			t.Fatal(err)
		}
	}
	names := func() string {
		var out []string
		for name := range filesIn(t, home) {
			out = append(out, name)
		}
		slices.Sort(out)
		return strings.Join(out, " ")
	}
	defer mode(0o755)
	all := installOpts{user: true}

	mode(0o555)
	out, err := quiet(t, func() error { return installAll(all, true) })
	if !errors.Is(err, os.ErrPermission) || !strings.Contains(err.Error(), filepath.Join(home, ".codex", "hooks.json")) {
		t.Errorf("setting up: %v\n%s", err, out)
	}
	if got := names(); got != ".cursor/hooks.json .qwen/settings.json .trae/hooks.json" {
		t.Errorf("set up: %s", got)
	}

	mode(0o755)
	if out, err := quiet(t, func() error { return installAll(all, true) }); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	mode(0o555)
	changes, err := removals("all", all)
	if err != nil {
		t.Fatal(err)
	}
	if out, err := quiet(t, func() error { return applyChanges(changes, true) }); !errors.Is(err, os.ErrPermission) {
		t.Errorf("taking out: %v\n%s", err, out)
	}
	if got := names(); got != ".codex/config.toml .codex/hooks.json" { // the first is in recap.go
		t.Errorf("left behind: %s", got)
	}
}

// An AI tool writes its own settings while it runs, for example after "always
// allow", and that can happen between claimtag's question and the yes. The file
// was then replaced with a text made from the older content, or deleted.
func TestAFileThatChangedAfterItWasReadIsLeftAlone(t *testing.T) {
	home := scope{user: true, dir: atHome(t)}
	dir := t.TempDir()
	at(t, "claude-code", filepath.Join(dir, "claude-code", "managed-settings.d", "50-claimtag.json"))
	at(t, "codex", filepath.Join(dir, "hooks.json"))
	user := installOpts{user: true}
	system := func(name string) ([]change, error) { return systemChanges(name, "/opt/claimtag") }
	type step struct {
		what string
		plan func() ([]change, error)
	}
	var steps []step
	for _, name := range toolNames() {
		steps = append(steps,
			step{"set up " + name, func() ([]change, error) { c, _, err := toolChanges(name, user); return c, err }},
			step{"take out " + name, func() ([]change, error) { return removals(name, user) }})
	}
	for name := range systemSetups {
		steps = append(steps,
			step{"set up " + name + " for everybody", func() ([]change, error) { return system(name) }},
			step{"take out " + name + " for everybody", func() ([]change, error) { return systemRemovals([]string{name}), nil }})
	}
	for _, s := range steps {
		changes, err := s.plan()
		if err != nil || len(changes) == 0 {
			t.Fatalf("%s: %v %v", s.what, changes, err)
		}
		before := map[string]string{}
		for _, c := range changes {
			raw, err := os.ReadFile(c.path)
			if err == nil {
				before[c.path] = string(raw)
			}
			os.MkdirAll(filepath.Dir(c.path), 0o755)
			os.WriteFile(c.path, append(raw, "\n# written by the tool"...), 0o600)
		}
		out, err := quiet(t, func() error { return applyChanges(changes, true) })
		if err == nil || strings.Contains(out, "wrote ") || strings.Contains(out, "deleted ") {
			t.Errorf("%s: %v\n%s", s.what, err, out)
		}
		for _, c := range changes {
			if raw, _ := os.ReadFile(c.path); string(raw) != before[c.path]+"\n# written by the tool" {
				t.Errorf("%s: %s now holds\n%s", s.what, c.path, raw)
			}
			if old, was := before[c.path]; was {
				os.WriteFile(c.path, []byte(old), 0o600)
			} else {
				os.Remove(c.path)
			}
		}
		// When nobody was in between, it goes on as agreed.
		if out, err := quiet(t, func() error { return applyChanges(changes, true) }); err != nil {
			t.Errorf("%s: %v\n%s", s.what, err, out)
		}
	}
	if left := filesIn(t, home.dir); len(left) != 1 { // the rules of Claude Code stay
		t.Errorf("left behind: %v", left)
	}
}

// Taking the hooks out passed over a file that it could not read, and said that
// there were none.
func TestAFileThatCannotBeReadIsNamed(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root may read everything")
	}
	home := atHome(t)
	user := installOpts{user: true}
	unread := map[string]string{"trae": filepath.Join(home, ".trae", "hooks.json"), "kilo": filepath.Join(home, ".config", "kilo", "plugin", "claimtag.js")}
	for name, file := range unread {
		changes, _, err := toolChanges(name, user)
		if err != nil {
			t.Fatal(err)
		}
		quiet(t, func() error { return applyChanges(changes, true) })
		if err := os.Chmod(file, 0); err != nil {
			t.Fatal(err)
		}
	}
	// What holds no hooks: a file in the place of a folder, a folder in the
	// place of a file, links that lead to each other or nowhere.
	f := files{t, home}
	f.write(0o600, "", ".kiro")
	os.MkdirAll(f.path(".cursor", "hooks.json"), 0o755)
	f.link(f.path(".qwen"), ".qwen")
	f.link(f.path("nowhere"), ".augment")
	changes, err := removals("all", user)
	if err != nil || len(changes) != len(unread) {
		t.Fatalf("%v %v", changes, err)
	}
	out, err := quiet(t, func() error { return applyChanges(changes, true) })
	if !errors.Is(err, errNotWritten) || !strings.Contains(out, unread["trae"]) || !strings.Contains(out, unread["kilo"]) {
		t.Errorf("%v\n%s", err, out)
	}
	at(t, "codex", f.path("codex", "hooks.json"))
	pins := f.write(0, "", "codex", "requirements.toml")
	if changes := systemRemovals([]string{"codex"}); len(changes) != 1 || changes[0].path != pins || changes[0].refused == nil {
		t.Errorf("the switches of Codex: %v", changes)
	}
}

// The hooks for every user name a program that every user can start.
func TestAProgramThatOthersCannotStart(t *testing.T) {
	f := newFiles(t)
	program := f.write(0o755, "", "opt", "bin", "claimtag")
	for path, mode := range map[string]os.FileMode{program: 0o750, f.path("opt", "bin"): 0o700, f.path("opt"): 0o770} {
		was := f.mode(path)
		os.Chmod(path, mode)
		if got := closedToOthers(program); got != path {
			t.Errorf("%s with %v: %q", path, mode, got)
		}
		os.Chmod(path, was)
	}
	// The folders above this one are not the test's own.
	if got := closedToOthers(program); strings.HasPrefix(got, f.dir+"/") {
		t.Errorf("all are open: %q", got)
	}
	if got := closedToOthers("/usr/bin/env"); got != "" {
		t.Errorf("a program of the system: %q", got)
	}
}

// A file that everybody has to read is made that way. One that was there keeps
// the permissions that the administrator gave it, since something in it may
// not be for all: the hooks of somebody else can hold a password.
func TestFilesForEverybodyKeepTheirPermissions(t *testing.T) {
	f := newFiles(t)
	at(t, "codex", f.path("codex", "hooks.json"))
	hooks := f.write(0o640, `{"hooks": {"Stop": [{"hooks": [{"type": "command", "command": "/opt/audit --key FAKE"}]}]}}`, "codex", "hooks.json")
	pins := f.write(0o600, "[other]\na = 1\n", "codex", "requirements.toml")
	changes, err := systemChanges("codex", "/opt/claimtag")
	if err != nil || len(changes) != 2 {
		t.Fatal(changes, err)
	}
	out, err := quiet(t, func() error { return applyChanges(changes, true) })
	if err != nil || strings.Count(out, "not every user may read this file (-rw-") != 2 {
		t.Errorf("%v\n%s", err, out)
	}
	if f.mode(hooks) != 0o640 || f.mode(pins) != 0o600 {
		t.Errorf("set up: %v and %v", f.mode(hooks), f.mode(pins))
	}
	quiet(t, func() error { return removeSystem("codex", true) })
	if f.mode(hooks) != 0o640 || f.mode(pins) != 0o600 || f.read(pins) != "[other]\na = 1\n" {
		t.Errorf("taken out: %v and %v", f.mode(hooks), f.mode(pins))
	}
	// New ones, for somebody whose files are closed to others.
	defer syscall.Umask(syscall.Umask(0o077))
	at(t, "codex", f.path("new", "hooks.json"))
	changes, _ = systemChanges("codex", "/opt/claimtag")
	if _, err := quiet(t, func() error { return applyChanges(changes, true) }); err != nil || f.mode(f.path("new")) != 0o755 || f.mode(f.path("new", "hooks.json")) != 0o644 || f.mode(f.path("new", "requirements.toml")) != 0o644 {
		t.Errorf("new files: %v, folder %v, file %v", err, f.mode(f.path("new")), f.mode(f.path("new", "hooks.json")))
	}
}

// A file keeps its owner and its group: with sudo the settings of a user
// became root's, and those of a team no longer were the team's.
func TestAFileKeepsItsOwnerAndGroup(t *testing.T) {
	f := newFiles(t)
	file := f.write(0o660, "{}", "settings.json")
	uid, gid := os.Getuid(), -1
	if uid == 0 {
		uid, gid = 1234, 2345
	} else if groups, err := os.Getgroups(); err == nil {
		for _, g := range groups {
			if g != os.Getgid() {
				gid = g
			}
		}
	}
	if gid < 0 || os.Chown(file, uid, gid) != nil {
		t.Skip("this user is in one group only")
	}
	if err := applyChanges([]change{{path: file, content: []byte("new"), mode: 0o600}}, true); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if st := info.Sys().(*syscall.Stat_t); int(st.Uid) != uid || int(st.Gid) != gid || info.Mode().Perm() != 0o660 || f.read(file) != "new" {
		t.Errorf("it belongs to %d and the group %d, %v", st.Uid, st.Gid, info.Mode())
	}

	// Root and the home folder of somebody else.
	if os.Getuid() != 0 {
		return
	}
	home := atHome(t)
	for _, own := range []bool{true, false} {
		if !own {
			os.Chown(home, uid, gid)
		}
		_, _, err := toolChanges("trae", installOpts{user: true})
		if own != (err == nil) {
			t.Errorf("a home folder of root's own (%v): %v", own, err)
		}
		if _, err := removals("all", installOpts{user: true}); own != (err == nil) {
			t.Errorf("a home folder of root's own (%v), taking out: %v", own, err)
		}
	}
}

// Without a yes nothing is written, whatever the files are.
func TestApplyChangesWithoutAYes(t *testing.T) {
	f := newFiles(t)
	target := f.path("settings.json")
	if err := applyChanges([]change{{path: target, content: []byte("x"), mode: 0o644}}, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(target); err == nil {
		t.Error("the file was written without a yes")
	}
}

func TestWriteRegisteredReplacesTheListInOneStep(t *testing.T) {
	f := newFiles(t)
	file := f.path("claimtag", "protected-paths")
	if err := writeRegistered(file, []string{"/b", "/a", "/b"}); err != nil {
		t.Fatal(err)
	}
	if got := f.read(file); !strings.HasSuffix(got, "\n/a\n/b\n") || f.mode(file) != 0o600 {
		t.Errorf("the list: %q, mode %v", got, f.mode(file))
	}
	if err := writeRegistered(file, []string{"/c"}); err != nil {
		t.Fatal(err)
	}
	if got := f.read(file); !strings.HasSuffix(got, "\n/c\n") || strings.Contains(got, "/a") {
		t.Errorf("the list after a second write: %q", got)
	}
	f.noTemp(f.path("claimtag"))
}

// A list of protected paths that cannot be read is no empty one: a new list in
// its place would protect less than the owner asked for, and say nothing.
func TestAProtectedListThatCannotBeReadIsKept(t *testing.T) {
	f := newFiles(t)
	t.Setenv("CLAIMTAG_HOME", f.dir)
	file := paths.Resolve().Protected
	if _, err := quiet(t, func() error { return cmdProtect([]string{f.path("keys")}) }); err != nil {
		t.Fatal(err)
	}
	was := f.read(file)
	for _, name := range []string{f.path("ends with a space "), f.path("two\nlines")} {
		if _, err := quiet(t, func() error { return cmdProtect([]string{name}) }); err == nil || f.read(file) != was {
			t.Errorf("%q: %v", name, err)
		}
	}
	os.Chmod(file, 0)
	if _, err := os.ReadFile(file); err == nil {
		t.Skip("this user may read every file")
	}
	_, err := quiet(t, func() error { return cmdProtect([]string{f.path("more")}) })
	d := &doctor{home: f.dir, project: f.dir}
	d.files()
	os.Chmod(file, 0o600)
	if err == nil || f.read(file) != was {
		t.Errorf("%v, and the list is now %q", err, f.read(file))
	}
	if !slices.ContainsFunc(d.checks, func(c check) bool { return c.Level == "fail" && strings.Contains(c.What, "list of protected paths") }) {
		t.Errorf("doctor: %+v", d.checks)
	}
}
