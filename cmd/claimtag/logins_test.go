package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"claimtag/internal/hook"
	"claimtag/internal/paths"
)

// A list that is there and cannot be read protects less than its owner asked
// for. The owner is told so at the start of a session, and the log says it, too.
func TestProtectedListThatCannotBeRead(t *testing.T) {
	home := atHome(t)
	t.Setenv("CLAIMTAG_HOME", filepath.Join(home, "claimtag"))
	list := paths.Resolve().Protected
	if err := os.MkdirAll(list, 0o700); err != nil { // nobody can read a folder as a list, root neither
		t.Fatal(err)
	}
	for _, want := range []bool{true, false} {
		v := &quietVault{}
		d := hook.Decide(hook.Event{Kind: hook.SessionStart, Cwd: home}, v, policy())
		const says = "the list of protected paths could not be read, so the paths in it are not protected now"
		if got := strings.Contains(d.Warn, says) && strings.Contains(d.Warn, "claimtag doctor"); got != want {
			t.Errorf("cannot be read: %v, the owner is told %q", want, d.Warn)
		}
		if got := strings.Contains(strings.Join(v.notes, "\n"), "session-start error "+says); got != want {
			t.Errorf("cannot be read: %v, the log says %q", want, v.notes)
		}
		if err := os.RemoveAll(list); err != nil {
			t.Fatal(err)
		}
	}
}

// The owner adds paths to the protected list, takes them off, and does the same
// with the files in which other programs keep logins.
func TestProtectedList(t *testing.T) {
	home := atHome(t)
	for _, name := range []string{".npmrc", ".netrc", ".config/gh/hosts.yml"} {
		os.MkdirAll(filepath.Dir(filepath.Join(home, name)), 0o755)
		os.WriteFile(filepath.Join(home, name), []byte("FAKE\n"), 0o600)
	}
	at := func(name string) string { return filepath.Join(home, filepath.FromSlash(name)) }
	var list []string
	for _, step := range []struct {
		what    string
		add     bool
		name    string
		list    []string // afterwards
		changed bool
		open    []string // those of the three that are not protected then
	}{
		{"a folder is added", true, "keys", []string{at("keys")}, true, nil},
		{"a login is taken off", false, ".npmrc", []string{at("keys"), "!" + at(".npmrc")}, true, []string{".npmrc"}},
		{"the same again", false, ".npmrc", []string{at("keys"), "!" + at(".npmrc")}, false, []string{".npmrc"}},
		{"a folder with a login in it", false, ".config/gh", []string{at("keys"), "!" + at(".npmrc"), "!" + at(".config/gh")}, true, []string{".npmrc", ".config/gh/hosts.yml"}},
		{"it comes back", true, ".npmrc", []string{at("keys"), "!" + at(".config/gh")}, true, []string{".config/gh/hosts.yml"}},
		{"what always stays", false, ".ssh", []string{at("keys"), "!" + at(".config/gh")}, false, []string{".config/gh/hosts.yml"}},
		{"what is not on the list", false, "other", []string{at("keys"), "!" + at(".config/gh")}, false, []string{".config/gh/hosts.yml"}},
		{"the folder is taken off", false, "keys", []string{"!" + at(".config/gh")}, true, []string{".config/gh/hosts.yml"}},
	} {
		changed := true
		if step.add {
			var err error
			if list, err = protectAlso(list, []string{at(step.name)}); err != nil {
				t.Fatal(err)
			}
		} else {
			list, changed = protectNoLonger(list, []string{at(step.name)})
		}
		if changed != step.changed || !slices.Equal(list, step.list) {
			t.Errorf("%s: %v, %v", step.what, changed, list)
		}
		p := hook.NewPolicy(home, list)
		var open []string
		for _, name := range []string{".npmrc", ".netrc", ".config/gh/hosts.yml"} {
			if !slices.ContainsFunc(p.Logins, func(path string) bool { return strings.HasSuffix(filepath.ToSlash(path), "/"+name) }) {
				open = append(open, name)
			}
		}
		if !slices.Equal(open, step.open) {
			t.Errorf("%s: not protected: %v, want %v", step.what, open, step.open)
		}
	}
	if _, err := protectAlso(nil, []string{string(filepath.Separator)}); err == nil {
		t.Error("the whole file system was put on the list")
	}

	// What is written is read again as it was.
	file := filepath.Join(home, "list")
	if out, err := quiet(t, func() error { return writeRegistered(file, []string{at("keys"), "!" + at(".npmrc")}) }); err != nil || !strings.Contains(out, "1 registered path(s)") || !strings.Contains(out, "1 taken off") {
		t.Errorf("%v: %s", err, out)
	}
	if got := hook.ReadRegistered(file); !slices.Equal(got, []string{"!" + at(".npmrc"), at("keys")}) {
		t.Errorf("read back: %v", got)
	}
}
