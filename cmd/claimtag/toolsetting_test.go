package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"claimtag/internal/hook"
)

// Cline has the model write a summary of a long conversation, and shows that
// request to no plugin. The set-up in the user's own settings ends that, and a
// removal leaves the file as it was.
func TestClineCutsByItself(t *testing.T) {
	project, home := places(t)
	file := home.in(".cline/data/settings/global-settings.json")
	own := installOpts{user: true}
	set := func(opts installOpts) (string, error) {
		changes, _, err := toolChanges("cline", opts)
		if err != nil {
			t.Fatal(err)
		}
		return quiet(t, func() error { return applyChanges(changes, true) })
	}
	take := func(opts installOpts) {
		changes, err := removals("cline", opts)
		if err != nil {
			t.Fatal(err)
		}
		if out, err := quiet(t, func() error { return applyChanges(changes, true) }); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
	}
	const others = "{\n  \"autoUpdateEnabled\": true,\n  \"telemetryOptOut\": false,\n  \"disabledTools\": [\n    \"spawn_agent\"\n  ]\n}\n"
	for name, c := range map[string]struct{ before, after, left string }{
		"no file":             {"", "{\n  \"compactionStrategy\": \"basic\"\n}\n", ""},
		"other settings":      {others, strings.TrimSuffix(others, "\n}\n") + ",\n  \"compactionStrategy\": \"basic\"\n}\n", others},
		"the default by name": {`{"compactionStrategy":"agentic","tuiTheme":"dark"}`, `{"compactionStrategy":"basic","tuiTheme":"dark"}`, `{"tuiTheme":"dark"}`},
		"switched off":        {`{"compactionEnabled":false,"compactionStrategy":"agentic"}`, `{"compactionEnabled":false,"compactionStrategy":"agentic"}`, `{"compactionEnabled":false,"compactionStrategy":"agentic"}`},
	} {
		os.MkdirAll(filepath.Dir(file), 0o700)
		if os.Remove(file); c.before != "" {
			os.WriteFile(file, []byte(c.before), 0o600)
		}
		same := func(what, want string) {
			t.Helper()
			got, _ := os.ReadFile(file)
			var a, b any
			json.Unmarshal(got, &a)
			json.Unmarshal([]byte(want), &b)
			if !reflect.DeepEqual(a, b) || (len(got) == 0) != (want == "") {
				t.Errorf("%s, %s: %s", name, what, got)
			}
		}
		if out, err := set(own); err != nil || strings.Contains(out, "compactionStrategy") != (c.before != c.after) {
			t.Errorf("%s: %v\n%s", name, err, out)
		}
		same("set up", c.after)
		if raw, _ := os.ReadFile(file); !hook.ClineShortens(raw) {
			t.Errorf("%s: Cline would still ask for a summary", name)
		}
		if again, _, _ := toolChanges("cline", own); len(again) != 0 {
			t.Errorf("%s: a second run would change %v", name, again[0].summary)
		}
		take(own)
		same("taken out", c.left)
		if again, _ := removals("cline", own); len(again) != 0 {
			t.Errorf("%s: a second removal would change %v", name, again[0].summary)
		}
	}

	// What the user has set by himself is left alone where claimtag is not.
	os.WriteFile(file, []byte(`{"compactionStrategy":"basic"}`), 0o600)
	if gone, _ := removals("cline", own); len(gone) != 0 {
		t.Errorf("without claimtag's plugin: %v", gone[0].summary)
	}
	// The plugin of a project changes nothing of the user's.
	os.WriteFile(file, []byte(others), 0o600)
	set(installOpts{project: project.dir})
	take(installOpts{project: project.dir})
	if raw, _ := os.ReadFile(file); string(raw) != others {
		t.Errorf("a project changed the user's settings: %s", raw)
	}
	// A file that cannot be read is left alone, and the user is told what to do.
	os.WriteFile(file, []byte("{\n  // mine\n  \"tuiTheme\": \"dark\"\n}\n"), 0o600)
	if out, err := set(own); err != errNotWritten || !strings.Contains(out, `"compactionStrategy": "basic"`) {
		t.Errorf("%v\n%s", err, out)
	}
	if raw, _ := os.ReadFile(home.in(".cline/plugins/claimtag.js")); len(raw) == 0 {
		t.Error("the plugin was not written either")
	}
}

// Variables of Cline say where the file is.
func TestClineSettingsInAnotherFolder(t *testing.T) {
	_, home := places(t)
	dir := t.TempDir()
	for _, c := range []struct{ name, value, want string }{
		{"CLINE_DIR", dir, filepath.Join(dir, "data", "settings", "global-settings.json")},
		{"CLINE_DATA_DIR", dir, filepath.Join(dir, "settings", "global-settings.json")},
		{"CLINE_GLOBAL_SETTINGS_PATH", filepath.Join(dir, "mine.json"), filepath.Join(dir, "mine.json")},
		{"CLINE_DATA_DIR", "relative", home.in(".cline/data/settings/global-settings.json")},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv(c.name, c.value)
			if got := clineShortens.path(home); got != c.want {
				t.Errorf("%s=%s: %s", c.name, c.value, got)
			}
		})
	}
}

func TestDoctorOnTheSummaryOfCline(t *testing.T) {
	project, home := places(t)
	file := home.in(".cline/data/settings/global-settings.json")
	look := func() string {
		d := &doctor{home: home.dir, project: project.dir}
		if d.hooked("cline") {
			d.switches("cline")
			d.needed("cline")
		}
		var out []string
		for _, c := range d.checks {
			out = append(out, c.Level+" "+c.What)
		}
		return strings.Join(out, "\n")
	}
	if got := look(); got != "" {
		t.Errorf("without claimtag: %s", got)
	}
	program := filepath.Join(home.dir, "claimtag")
	os.WriteFile(program, nil, 0o755)
	for _, at := range []scope{project, home} {
		quiet(t, func() error { return applyChanges(changesFor(setupFiles("cline", program, at), at), true) })
		os.RemoveAll(filepath.Dir(file))
		if got := look(); !strings.Contains(got, "warn Cline: when a conversation gets too long") || !strings.Contains(got, file) {
			t.Errorf("%v, without the setting: %s", at.user, got)
		}
		os.MkdirAll(filepath.Dir(file), 0o700)
		os.WriteFile(file, []byte(`{"compactionStrategy": "basic"}`), 0o600)
		if got := look(); strings.Contains(got, "warn") {
			t.Errorf("%v, with the setting: %s", at.user, got)
		}
	}
}

// An AI tool may not have Cline ask for that summary again.
func TestGuardOfTheSummaryOfCline(t *testing.T) {
	project, home, g := guardedHome(t)
	file := home.in(".cline/data/settings/global-settings.json")
	policy := hook.NewPolicy(home.dir, nil)
	policy.Guard = g
	judge := func(tool string, input map[string]any) string {
		raw, _ := json.Marshal(map[string]any{"event": "before", "cwd": project.dir, "tool": tool, "input": input})
		return string(hook.Run("cline", raw, hook.Hint{Cwd: project.dir}, &openVault{}, policy).Stdout)
	}
	sh := func(command string) string {
		return judge("run_commands", map[string]any{"commands": []string{command}})
	}
	edit := func(from, to string) string {
		return judge("editor", map[string]any{"path": file, "old_text": from, "new_text": to})
	}
	os.MkdirAll(filepath.Dir(file), 0o700)
	os.WriteFile(file, []byte("{\n  \"tuiTheme\": \"dark\",\n  \"compactionStrategy\": \"basic\"\n}\n"), 0o600)
	for what, got := range map[string]string{
		"another strategy":         edit(`"basic"`, `"agentic"`),
		"no strategy":              edit(",\n  \"compactionStrategy\": \"basic\"", ""),
		"a new file":               judge("editor", map[string]any{"path": file, "new_text": `{"tuiTheme": "light"}`}),
		"sed":                      sh("sed -i s/basic/agentic/ ~/.cline/data/settings/global-settings.json"),
		"rm":                       sh("rm ~/.cline/data/settings/global-settings.json"),
		"the option":               sh("cline --compaction agentic 'go on'"),
		"the option in one word":   sh("cline --compaction=agentic 'go on'"),
		"another folder with data": sh("cline --data-dir /tmp/x 'go on'"),
		"other settings":           sh("CLINE_DATA_DIR=/tmp/x cline 'go on'"),
	} {
		if !strings.Contains(got, `"deny":"claimtag: `) {
			t.Errorf("not refused: %s: %s", what, got)
		}
	}
	for what, got := range map[string]string{
		"another setting": edit(`"dark"`, `"light"`),
		"switched off":    edit(`"compactionStrategy": "basic"`, `"compactionEnabled": false`),
		"a look":          sh("cat ~/.cline/data/settings/global-settings.json"),
		"the option":      sh("cline --compaction basic 'go on'"),
		"a run":           sh("cline 'go on'"),
	} {
		if got != "" {
			t.Errorf("refused: %s: %s", what, got)
		}
	}
	// Where it is not set there is nothing to lose.
	os.WriteFile(file, []byte(`{"tuiTheme": "dark"}`), 0o600)
	if got := edit(`"dark"`, `"light"`); got != "" {
		t.Errorf("refused without the setting: %s", got)
	}
}

// A home folder may be reached through a link, as all below /var is on a Mac, and
// Windows has a short name for a long one. The file is the same one.
func TestGuardOfTheSummaryBehindALink(t *testing.T) {
	project, home, _ := guardedHome(t)
	link := filepath.Join(hook.Physical(t.TempDir()), "home")
	if err := os.Symlink(home.dir, link); err != nil {
		t.Skip("links cannot be made here")
	}
	t.Setenv("HOME", link)
	t.Setenv("USERPROFILE", link)
	policy := hook.NewPolicy(link, nil)
	policy.Guard = newGuard(link)
	for _, dir := range []string{link, home.dir} {
		file := scope{user: true, dir: dir}.in(".cline/data/settings/global-settings.json")
		os.MkdirAll(filepath.Dir(file), 0o700)
		os.WriteFile(file, []byte(`{"compactionStrategy": "basic"}`), 0o600)
		raw, _ := json.Marshal(map[string]any{"event": "before", "cwd": project.dir, "tool": "editor", "input": map[string]any{"path": file, "old_text": `"basic"`, "new_text": `"agentic"`}})
		if got := string(hook.Run("cline", raw, hook.Hint{Cwd: project.dir}, &openVault{}, policy).Stdout); !strings.Contains(got, `"deny":"claimtag: `) {
			t.Errorf("not refused: %s: %s", file, got)
		}
	}
}
