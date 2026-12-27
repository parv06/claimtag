package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const recapLine = "auto_recap = false # claimtag: a prompt that claimtag stopped does not go out half an hour later, in a recap\n"

// The recaps of Codex are switched off in the user's own settings. Everything
// else in the file stays as it is, to the last byte, and the switch comes out
// again.
func TestRecapsOfAUser(t *testing.T) {
	block := recapHead + "\n[tui]\n" + recapLine
	for _, c := range []struct {
		what, before, after string
		note                string // for the user; "": there is none
	}{
		{"no file", "", block, ""},
		{"other settings", "model = \"x\"\n\n[mcp_servers.docs]\nurl = \"https://x.test\"\n", "model = \"x\"\n\n[mcp_servers.docs]\nurl = \"https://x.test\"\n\n" + block, ""},
		{"a table of its own", "[tui]\ntheme = \"dark\"\n\n[features]\nhooks = true\n", "[tui]\n" + recapLine + "theme = \"dark\"\n\n[features]\nhooks = true\n", ""},
		{"off already", "[tui]\nauto_recap = false\n", "[tui]\nauto_recap = false\n", ""},
		{"off in another form", "tui = { auto_recap = false }\n", "tui = { auto_recap = false }\n", ""},
		{"the user wants them", "[tui]\nauto_recap = true\n", "[tui]\nauto_recap = true\n", "auto_recap = true"},
		{"a table below it", "[tui.keymap]\nx = \"y\"\n", "[tui.keymap]\nx = \"y\"\n\n" + block, ""},
	} {
		home := atHome(t)
		path := filepath.Join(home, ".codex", "config.toml")
		if c.before != "" {
			os.MkdirAll(filepath.Dir(path), 0o700)
			os.WriteFile(path, []byte(c.before), 0o600)
		}
		out, err := quiet(t, func() error { return installOne("codex", installOpts{user: true}, true) })
		if raw, _ := os.ReadFile(path); err != nil || string(raw) != c.after || strings.Contains(out, "stays. When the window") != (c.note != "") || !strings.Contains(out, c.note) {
			t.Errorf("%s: %v\n%s\nwant\n%s\nand it said:\n%s", c.what, err, raw, c.after, out)
		}
		if _, err := os.Stat(filepath.Join(home, ".codex", "hooks.json")); err != nil {
			t.Errorf("%s: no hooks: %v", c.what, err)
		}
		if changes, _, err := toolChanges("codex", installOpts{user: true}); err != nil || len(changes) != 0 {
			t.Errorf("%s: a second run would write again: %v %v", c.what, changes, err)
		}
		changes, err := removals("codex", installOpts{user: true})
		if err != nil {
			t.Fatal(err)
		}
		quiet(t, func() error { return applyChanges(changes, true) })
		if raw, err := os.ReadFile(path); string(raw) != c.before || (c.before == "") != os.IsNotExist(err) {
			t.Errorf("%s: taken out again: %q, want %q", c.what, raw, c.before)
		}
	}
}

// A file that cannot be changed safely is left alone. The hooks are written
// all the same, and the user is told what to write by hand.
func TestRecapsThatCannotBeSwitchedOff(t *testing.T) {
	for _, before := range []string{"tui = { theme = \"dark\" }\n", "tui.theme = \"dark\"\n", "[tui]\nauto_recap = \"no\"\n", "[tui]\nx = 1\n[tui]\ny = 1\n"} {
		home := atHome(t)
		path := filepath.Join(home, ".codex", "config.toml")
		os.MkdirAll(filepath.Dir(path), 0o700)
		os.WriteFile(path, []byte(before), 0o600)
		out, err := quiet(t, func() error { return installOne("codex", installOpts{user: true}, true) })
		if raw, _ := os.ReadFile(path); err != errNotWritten || string(raw) != before || !strings.Contains(out, "    [tui]\n    auto_recap = false\n") {
			t.Errorf("%q: %v\n%s\n%s", before, err, raw, out)
		}
		if _, err := os.Stat(filepath.Join(home, ".codex", "hooks.json")); err != nil {
			t.Errorf("%q: the hooks were not written because of it: %v", before, err)
		}
	}
}

// The folder of Codex may be somewhere else.
func TestRecapsInAnotherFolder(t *testing.T) {
	home := atHome(t)
	other := filepath.Join(home, "elsewhere")
	t.Setenv("CODEX_HOME", other)
	quiet(t, func() error { return installOne("codex", installOpts{user: true}, true) })
	if raw, _ := os.ReadFile(filepath.Join(other, "config.toml")); !strings.Contains(string(raw), recapLine) {
		t.Errorf("%q", raw)
	}
}

// For the whole machine the switch is a default. What the administrator has in
// that file stays.

// doctor asks both files, and a user's own setting comes first.
func TestDoctorOnRecaps(t *testing.T) {
	const on, off = "[tui]\nauto_recap = true\n", "[tui]\nauto_recap = false\n"
	for _, c := range []struct {
		own     string
		machine bool // the hooks for the whole machine are asked about a recap
		level   string
	}{
		{"", false, "warn"},
		{"[tui]\ntheme = \"x\"\n", false, "warn"},
		{on, false, "warn"},
		{off, false, "ok"},
		{"", true, "ok"},
		{on, true, "ok"},
	} {
		home := atHome(t)
		path := filepath.Join(home, ".codex", "config.toml")
		os.MkdirAll(filepath.Dir(path), 0o755)
		os.WriteFile(path, []byte(c.own), 0o644)
		d := &doctor{home: home}
		d.codexRecap(scope{user: true, dir: home}, c.machine)
		if len(d.checks) != 1 || d.checks[0].Level != c.level || !strings.Contains(d.checks[0].What, "recap") {
			t.Errorf("%q, %v: %v", c.own, c.machine, d.checks)
		}
	}
}

func TestDoctorOnHooksOfCodexThatNobodyApproved(t *testing.T) {
	home := atHome(t)
	hooks, settings := filepath.Join(home, ".codex", "hooks.json"), filepath.Join(home, ".codex", "config.toml")
	os.MkdirAll(filepath.Dir(hooks), 0o755)
	approved := func(path string) string {
		return "[hooks.state." + strconv.Quote(path+":pre_tool_use:0:0") + "]\ntrusted_hash = \"sha256:00\"\n" // as Codex 0.164.0 writes it
	}
	for _, c := range []struct {
		hooks, settings string
		warn            bool
	}{
		{"", "", false},
		{`{"hooks": {"Stop": [{"hooks": [{"command": "echo done"}]}]}}`, "", false}, // somebody else's
		{`{"command": "claimtag hook --agent codex"}`, "", true},
		{`{"command": "claimtag hook --agent codex"}`, "model = \"x\"\n", true},
		{`{"command": "claimtag hook --agent codex"}`, approved(filepath.Join(home, "shop", ".codex", "hooks.json")), true},
		{`{"command": "claimtag hook --agent codex"}`, "model = \"x\"\n" + approved(hooks), false},
	} {
		os.WriteFile(hooks, []byte(c.hooks), 0o600)
		os.WriteFile(settings, []byte(c.settings), 0o600)
		d := &doctor{home: home}
		d.codexApproved(scope{user: true, dir: home})
		if (len(d.checks) == 1 && d.checks[0].Level == "warn") != c.warn || len(d.checks) > 1 {
			t.Errorf("%q, %q: %v", c.hooks, c.settings, d.checks)
		}
	}
}
