package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const (
	hooksPin    = "hooks = true # claimtag: no option, setting or project switches the hooks off\n"
	execPin     = "unified_exec = false # claimtag: output goes out when a command has ended, so the hooks see all of it\n"
	memoriesPin = "memories = false # claimtag: earlier sessions are not sent out again, past every hook\n"
	allPins     = hooksPin + execPin + memoriesPin
)

// The administrator's own requirements stay as they are, to the last byte.
func TestPins(t *testing.T) {
	block := pinHead + "\n[features]\n" + allPins
	for _, c := range []struct{ what, before, after string }{
		{"no file", "", block},
		{"other requirements", "allowed_approval_policies = [\"on-request\"]\n\n[mcp_servers.docs]\nurl = \"https://x.test\"\n", "allowed_approval_policies = [\"on-request\"]\n\n[mcp_servers.docs]\nurl = \"https://x.test\"\n\n" + block},
		{"features of its own", "[features] # ours\nbrowser_use = false\n\n[rules]\nprefix_rules = []\n", "[features] # ours\n" + allPins + "browser_use = false\n\n[rules]\nprefix_rules = []\n"},
		{"features as the last line", "a = 1\n[features]", "a = 1\n[features]\n" + allPins},
		{"a quoted name", "[ \"features\" ]\nx = false\n", "[ \"features\" ]\n" + allPins + "x = false\n"},
		{"one is there", "[features]\nhooks = true\n", "[features]\n" + execPin + memoriesPin + "hooks = true\n"},
		{"two are there", "[features]\nhooks = true\nunified_exec = false\n", "[features]\n" + memoriesPin + "hooks = true\nunified_exec = false\n"},
		{"all are there", "[features]\nhooks = true\nunified_exec = false\nmemories = false\n", "[features]\nhooks = true\nunified_exec = false\nmemories = false\n"},
		{"all are there in another form", "features = { hooks = true, unified_exec = false, memories = false }\n", "features = { hooks = true, unified_exec = false, memories = false }\n"},
		{"a table below it", "[features.apps]\nx = true\n", "[features.apps]\nx = true\n\n" + block},
		{"a text that looks like the table", "note = \"\"\"\n[features]\nhooks = false\n\"\"\"\n", "note = \"\"\"\n[features]\nhooks = false\n\"\"\"\n\n" + block},
		{"the administrator wants the other tool", "[features]\nunified_exec = true\n", "[features]\n" + hooksPin + memoriesPin + "unified_exec = true\n"},
		{"the administrator wants memories", "[features]\nmemories = true\n", "[features]\n" + hooksPin + execPin + "memories = true\n"},
		{"a byte order mark", "\ufeff[features]\nx = false\n", "\ufeff[features]\n" + allPins + "x = false\n"},
	} {
		for _, eol := range []string{"\n", "\r\n"} {
			if eol != "\n" && !strings.Contains(c.before, "\n") {
				continue
			}
			before, want := strings.ReplaceAll(c.before, "\n", eol), strings.ReplaceAll(c.after, "\n", eol)
			out, added, left, err := pinned([]byte(before))
			if err != nil || string(out) != want || (len(added) > 0) != (before != want) || (len(left) > 0) != (strings.Contains(before, "unified_exec = true") || strings.Contains(before, "memories = true")) {
				t.Errorf("%s: %v, left %v\n%s\nwant\n%s", c.what, err, left, out, want)
				continue
			}
			if again, added, _, err := pinned(out); err != nil || len(added) > 0 || string(again) != want {
				t.Errorf("%s: a second time: %v %v", c.what, added, err)
			}
			back, took := unpinned(out)
			if c.what == "features as the last line" {
				before += eol // the line end stays
			}
			if string(back) != before || (len(took) > 0) != (before != want) {
				t.Errorf("%s: taken out again: %q, want %q", c.what, back, before)
			}
		}
	}
}

// What cannot be changed safely is left alone, and the owner is told what to
// write.
func TestPinsThatCannotBeSet(t *testing.T) {
	for _, before := range []string{
		"[features]\nhooks = false\n",
		"features.hooks = false\n",
		"features = { browser_use = false }\n",
		"features = {}\n",
		"features.browser_use = false\n",
		"[[features]]\nx = 1\n",
		"[features]\nx = 1\n[features]\ny = 1\n",
		"[features]\nhooks = \"yes\"\n",
		"[features]\nunified_exec = \"no\"\n",
		"[features]\nmemories = \"no\"\n",
		"features = { hooks = true, unified_exec = false }\n",
	} {
		if out, added, _, err := pinned([]byte(before)); err == nil {
			t.Errorf("%q becomes %q (%q)", before, out, added)
		}
	}
	file := filepath.Join(t.TempDir(), "hooks.json")
	at(t, "codex", file)
	pins := filepath.Join(filepath.Dir(file), "requirements.toml")
	os.WriteFile(pins, []byte("features = {}\n"), 0o644)
	out, err := quiet(t, func() error {
		changes, err := systemChanges("codex", "/usr/bin/claimtag")
		if err != nil {
			t.Fatal(err)
		}
		return applyChanges(changes, true)
	})
	raw, _ := os.ReadFile(pins)
	if err != errNotWritten || string(raw) != "features = {}\n" || !strings.Contains(out, "unified_exec = false") || !strings.Contains(out, "hooks = true") || !strings.Contains(out, "memories = false") {
		t.Errorf("%v\n%s\n%s", err, out, raw)
	}
	if _, err := os.Stat(file); err != nil {
		t.Errorf("the hooks were not written because of it: %v", err)
	}
}

// Whoever adds a switch of their own below claimtag's keeps it.
func TestPinsAndTheSwitchesOfOthers(t *testing.T) {
	out, _, _, _ := pinned(nil)
	back, took := unpinned(append(out, "computer_use = false\n"...))
	if string(back) != "[features]\ncomputer_use = false\n" || len(took) != 3 {
		t.Errorf("%q", back)
	}
	back, _ = unpinned(append(out, "\n[rules]\nprefix_rules = []\n"...))
	if string(back) != "\n[rules]\nprefix_rules = []\n" {
		t.Errorf("%q", back)
	}
	for _, theirs := range []string{"[features]\nhooks = true\nunified_exec = false\n", "note = '''\nhooks = true # claimtag: x\n'''\n", ""} {
		if back, took := unpinned([]byte(theirs)); string(back) != theirs || len(took) != 0 {
			t.Errorf("not claimtag's: %q %q", back, took)
		}
	}
}

// A machine that an older claimtag has set up holds two of the switches. A new
// run adds the third, and all three come out again.
func TestPinsOfAnOlderClaimtag(t *testing.T) {
	older := pinHead + "\n[features]\n" + hooksPin + execPin
	out, added, _, err := pinned([]byte(older))
	if err != nil || len(added) != 1 || !strings.Contains(string(out), "[features]\n"+memoriesPin+hooksPin+execPin) {
		t.Fatalf("%v %q\n%s", err, added, out)
	}
	if back, took := unpinned(out); len(took) != 3 || strings.TrimSpace(string(back)) != "" {
		t.Errorf("%q stays, %q came out", back, took)
	}
}

// What the administrator wants another way stays, and the one who installs is
// told of each such switch what follows from it.
func TestNotesOnPins(t *testing.T) {
	file := filepath.Join(t.TempDir(), "hooks.json")
	at(t, "codex", file)
	pins := filepath.Join(filepath.Dir(file), "requirements.toml")
	for text, want := range map[string][]string{
		"":                                  nil,
		"[features]\nmemories = true\n":     {"memories = true", "earlier sessions"},
		"[features]\nunified_exec = true\n": {"unified_exec = true", "goes on running"},
		"[features]\nmemories = true\nunified_exec = true\n": {"unified_exec = true", "goes on running", "memories = true", "earlier sessions"},
	} {
		os.WriteFile(pins, []byte(text), 0o644)
		_, notes := systemSetups["codex"].pinChanges()
		all := strings.Join(notes, "\n")
		for _, part := range want {
			if !strings.Contains(all, part) {
				t.Errorf("%q: %q is missing in %q", text, part, all)
			}
		}
		if len(notes) != len(want)/2 {
			t.Errorf("%q: %q", text, notes)
		}
	}
}

func FuzzPins(f *testing.F) {
	for _, text := range []string{"", "[features]\nx = true\n", "features = {}", "a = [\n1, # x\n]\n[b]\n", "[[a]]\nb.c = 1\n[features]\nhooks = true"} {
		f.Add(text)
	}
	f.Fuzz(func(t *testing.T, text string) {
		before := readToml([]byte(text))
		out, added, _, err := pinned([]byte(text))
		if err != nil {
			return
		}
		if !sameBut(before, readToml(out)) || len(added) == 0 && string(out) != text {
			t.Errorf("%q says something else now: %q", text, out)
		}
		if !strings.Contains(text, "claimtag") && len(added) > 0 {
			if back, took := unpinned(out); len(took) != len(added) || !sameBut(before, readToml(back)) {
				t.Errorf("%q became %q and then %q", text, out, back)
			}
		}
	})
}

// doctor says what gets past the hooks without the switches, and does not say
// it any more once they are fixed.
func TestDoctorOnPins(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "etc", "hooks.json")
	at(t, "codex", file)
	program := filepath.Join(dir, "claimtag")
	os.WriteFile(program, nil, 0o755)
	os.MkdirAll(filepath.Join(dir, "shop", ".codex"), 0o755)
	os.WriteFile(filepath.Join(dir, "shop", ".codex", "config.toml"), []byte("[features]\nhooks = false\n"), 0o644)
	look := func(system bool) (all string) {
		d := &doctor{home: filepath.Join(dir, "home"), project: filepath.Join(dir, "shop")}
		if d.systemHooks("codex", "Codex") != system {
			t.Errorf("the hooks for the whole machine: %v", !system)
		}
		d.codexPins(system)
		d.switches("codex")
		for _, c := range d.checks {
			all += c.Level + " " + c.What + "\n"
		}
		return all
	}
	const running, turned, setting = "warn Codex: what a command prints while it goes on running", "warn Codex: an option, a setting or a project can switch off", "warn Codex: the setting features.hooks=false"
	if all := look(false); !strings.Contains(all, running) || strings.Contains(all, turned) || !strings.Contains(all, setting) {
		t.Errorf("no hooks for the whole machine:\n%s", all)
	}
	changes, err := systemChanges("codex", program)
	if err != nil || len(changes) != 2 {
		t.Fatal(changes, err)
	}
	quiet(t, func() error { return applyChanges(changes[:1], true) }) // as an older claimtag did
	if all := look(true); !strings.Contains(all, running) || !strings.Contains(all, turned) || !strings.Contains(all, setting) {
		t.Errorf("the hooks alone:\n%s", all)
	}
	quiet(t, func() error { return applyChanges(changes[1:], true) })
	if all := look(true); strings.Contains(all, "warn ") || !strings.Contains(all, "ok Codex: a command's output") || !strings.Contains(all, "info Codex: the setting features.hooks=false") {
		t.Errorf("with the switches:\n%s", all)
	}
}

func TestPinsOfCodex(t *testing.T) {
	file := filepath.Join(t.TempDir(), "codex", "hooks.json")
	at(t, "codex", file)
	pins := filepath.Join(filepath.Dir(file), "requirements.toml")
	install := func() (string, error) {
		return quiet(t, func() error {
			changes, err := systemChanges("codex", "/usr/bin/claimtag")
			if err != nil || len(changes) == 0 {
				return err
			}
			return applyChanges(changes, true)
		})
	}
	if out, err := install(); err != nil || !strings.Contains(out, "unified_exec = false") {
		t.Fatalf("%v\n%s", err, out)
	}
	if info, err := os.Stat(pins); err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o644 {
		t.Fatalf("not every user can read it: %v %v", info, err)
	}
	if changes, err := systemChanges("codex", "/usr/bin/claimtag"); err != nil || len(changes) != 0 {
		t.Errorf("a second run would write again: %v %v", changes, err)
	}
	// An AI tool is not let near it.
	g := newGuard(t.TempDir())
	if f := g.File(pins); f == nil || !f.Holds || f.Loses([]byte("[features]\nunified_exec = false # claimtag: x\n")) == "" || f.Loses(nil) == "" {
		t.Errorf("the file is not watched: %+v", f)
	}
	if out, err := quiet(t, func() error { return removeSystem("codex", true) }); err != nil || !strings.Contains(out, "delete this file") {
		t.Errorf("%v\n%s", err, out)
	}
	for _, name := range []string{file, pins} {
		if raw, err := os.ReadFile(name); err == nil && strings.Contains(string(raw), "claimtag") {
			t.Errorf("%s still has claimtag in it: %s", name, raw)
		}
	}
}
