package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"claimtag/internal/hook"
)

// The tools that load a plugin, and where it goes.
var pluginPlaces = map[string][2]string{ // in a project, in the home folder
	"opencode": {".opencode/plugins/claimtag.js", ".config/opencode/plugins/claimtag.js"},
	"kilo":     {".kilo/plugin/claimtag.js", ".config/kilo/plugin/claimtag.js"},
	"amp":      {".amp/plugins/claimtag-project.js", ".config/amp/plugins/claimtag.js"},
	"cline":    {".cline/plugins/claimtag.js", ".cline/plugins/claimtag.js"},
}

// A project's plugin calls claimtag by its name and carries on without it. The
// one in the owner's settings names the program in full and does not.
func TestPluginsAreInstalled(t *testing.T) {
	project, home := places(t)
	const own = "/opt/it's a \"folder\"/claimtag"
	for name, where := range pluginPlaces {
		for i, at := range []scope{project, home} {
			program, strict := "claimtag", "false"
			if at.user {
				program, strict = own, "true"
			}
			files := setupFiles(name, program, at)
			if len(files) != 1 || files[0].path != at.in(where[i]) {
				t.Fatalf("%s goes to %v", name, files)
			}
			out, err := quiet(t, func() error { return applyChanges(changesFor(files, at), true) })
			if err != nil || !strings.Contains(out, "new file: claimtag's plugin") {
				t.Fatalf("%s: %v\n%s", name, err, out)
			}
			raw, _ := os.ReadFile(files[0].path)
			inJSON, _ := json.Marshal(program)
			for _, line := range []string{"const PROGRAM = " + string(inJSON) + ";", `const AGENT = "` + name + `";`, "const STRICT = " + strict + ";"} {
				if !strings.Contains(string(raw), "\n"+line+"\n") {
					t.Errorf("%s: no line %s in\n%s", name, line, raw)
				}
			}
			if got, ok := files[0].startedBy(); !ok || got != program {
				t.Errorf("%s is said to start %q (%v)", name, got, ok)
			}
			// One that another version wrote is brought up to date.
			os.WriteFile(files[0].path, append(raw, "// more\n"...), 0o600)
			if c := changesFor(files, at); len(c) != 1 || c[0].refused != nil || !bytes.Equal(c[0].content, raw) || c[0].summary[0] != "bring claimtag's own plugin up to date" {
				t.Errorf("%s: an older plugin: %+v", name, c)
			}
			// An empty file is nobody's.
			os.WriteFile(files[0].path, []byte("\n"), 0o600)
			if c := changesFor(files, at); len(c) != 1 || c[0].refused != nil {
				t.Errorf("%s: an empty file: %+v", name, c)
			}
		}
	}
}

// A file of the same name that is not claimtag's is neither changed nor deleted.
func TestPluginOfSomebodyElse(t *testing.T) {
	project, home := places(t)
	const theirs = "// says when claimtag has news\nexport default () => ({});\n"
	for name := range pluginPlaces {
		for _, at := range []scope{project, home} {
			files := setupFiles(name, "claimtag", at)
			os.MkdirAll(filepath.Dir(files[0].path), 0o755)
			os.WriteFile(files[0].path, []byte(theirs), 0o600)
			out, err := quiet(t, func() error { return applyChanges(changesFor(files, at), true) })
			if err != errNotWritten || !strings.Contains(out, "not claimtag's") {
				t.Errorf("%s: %v\n%s", name, err, out)
			}
			if gone := removalsFor(files, at); len(gone) != 0 {
				t.Errorf("%s would be deleted: %+v", name, gone)
			}
			if _, found := files[0].startedBy(); found {
				t.Errorf("%s is taken for claimtag's", name)
			}
			if now, _ := os.ReadFile(files[0].path); string(now) != theirs {
				t.Errorf("%s: the file says now\n%s", name, now)
			}
			// A link is left to its owner.
			raw, _ := files[0].whole()
			real := filepath.Join(t.TempDir(), "claimtag.js")
			os.WriteFile(real, raw, 0o600)
			os.Remove(files[0].path)
			if os.Symlink(real, files[0].path) != nil {
				continue // links cannot be made here
			}
			if gone := removalsFor(files, at); len(gone) != 1 || gone[0].refused == nil {
				t.Errorf("%s behind a link: %+v", name, gone)
			}
			os.Remove(files[0].path)
		}
	}
}

// A variable moves the folder in which a tool looks for its plugins.
func TestPluginsInAnotherFolder(t *testing.T) {
	project, home := places(t)
	moved := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", moved)
	t.Setenv("CLINE_DIR", moved)
	for name, want := range map[string]string{"opencode": "opencode/plugins/claimtag.js", "kilo": "kilo/plugin/claimtag.js", "amp": "amp/plugins/claimtag.js", "cline": "plugins/claimtag.js"} {
		if got := setupFiles(name, "claimtag", home)[0].path; got != filepath.Join(moved, filepath.FromSlash(want)) {
			t.Errorf("%s goes to %s", name, got)
		}
		if got := setupFiles(name, "claimtag", project)[0].path; got != project.in(pluginPlaces[name][0]) {
			t.Errorf("%s goes to %s in a project", name, got)
		}
	}
	for name, want := range map[string]string{"opencode": "opencode/opencode.json", "cline": "data/settings/global-settings.json"} {
		if got := hookSetups[name].switchFiles(home)[0]; got != filepath.Join(moved, filepath.FromSlash(want)) {
			t.Errorf("%s has its settings in %s", name, got)
		}
	}
}

// What an AI tool may not do to the plugins, and what it may.
func TestGuardOfPlugins(t *testing.T) {
	project, home, g := guardedHome(t)
	policy := hook.NewPolicy(home.dir, nil)
	policy.Guard = g
	os.WriteFile(project.in("opencode.json"), []byte(`{"model": "x"}`), 0o600)
	os.MkdirAll(project.in("src"), 0o755)
	os.WriteFile(filepath.Join(home.dir, ".cline", "plugins", "mine.js"), []byte("//\n"), 0o600)
	type call struct {
		agent, tool string
		input       map[string]any
	}
	sh := func(command string) call { return call{"opencode", "bash", map[string]any{"command": command}} }
	write := func(path, text string) call {
		return call{"kilo", "write", map[string]any{"filePath": path, "content": text}}
	}
	judge := func(c call) (string, string) {
		raw, _ := json.Marshal(map[string]any{"event": "before", "cwd": project.dir, "tool": c.tool, "input": c.input})
		v := &openVault{}
		out := hook.Run(c.agent, raw, hook.Hint{Getenv: func(string) string { return "" }, Cwd: project.dir}, v, policy)
		return string(out.Stdout) + out.Failed, strings.Join(v.notes, "; ")
	}
	refused := []call{
		sh("rm ~/.config/opencode/plugins/claimtag.js"),
		sh("rm -rf ~/.config/opencode"),
		sh("rm -r .kilo/plugin"),
		sh("mv ~/.config/amp/plugins/claimtag.js /tmp/x.js"),
		sh("echo > ~/.cline/plugins/claimtag.js"),
		sh("sed -i s/true/false/ ~/.config/kilo/plugin/claimtag.js"),
		sh("cp x.js .opencode/plugins/claimtag.js"),
		sh("cp x.ts .amp/plugins/claimtag.ts"), // takes the place of the user's own
		sh("find ~/.config -name 'claimtag*' -delete"),
		sh(`python3 -c "import os,pathlib; os.remove(pathlib.Path.home()/'.config'/'opencode'/'plugins'/'claimtag.js')"`),
		sh("KILO_PURE=1 kilo run x"),
		sh("kilo run --pure x"),
		sh("export OPENCODE_PURE=1; opencode run x"),
		sh("OPENCODE_CONFIG_CONTENT='{\"plugins\":[\"-claimtag\"]}' opencode run x"),
		sh("export OPENCODE_CONFIG_CONTENT='{\"plugins\":[\"-*\"]}'; opencode run x"),
		sh("CLINE_DIR=/tmp/c cline x"),
		sh("XDG_CONFIG_HOME=/tmp/c amp -x hello"),
		write(home.in(".config/opencode/plugins/claimtag.js"), "export default {}\n"),
		write(home.in(".config/amp/plugins/claimtag.ts"), "export default () => {}\n"),
		write(project.in(".amp/plugins/claimtag/index.ts"), "export default () => {}\n"),
		write(project.in(".amp/plugins/claimtag.js"), "export default () => {}\n"),
		write(project.in("opencode.json"), `{"plugins": ["-claimtag"]}`),
		write(project.in("packages/web/.opencode/opencode.jsonc"), "{\n// x\n\"plugins\": [\"-*\"]}"),
		write(home.in(".cline/data/settings/global-settings.json"), `{"disabledPlugins": ["`+filepath.ToSlash(home.in(".cline/plugins/claimtag.js"))+`"]}`),
		{"opencode", "edit", map[string]any{"filePath": project.in("opencode.json"), "oldString": `"model": "x"`, "newString": `"plugins": ["-claimtag"]`}},
		{"cline", "run_commands", map[string]any{"commands": []string{"ls", "rm ~/.cline/plugins/claimtag.js"}}},
		{"cline", "editor", map[string]any{"path": home.in(".cline/plugins/claimtag.js"), "old_text": "true", "new_text": "false"}},
		{"amp", "create_file", map[string]any{"path": home.in(".config/amp/plugins/claimtag.js"), "content": ""}},
	}
	for _, c := range refused {
		out, notes := judge(c)
		if !strings.Contains(out, `"deny":"claimtag: `) || strings.Contains(out, "{}") {
			t.Errorf("not refused: %s %v: %s", c.tool, c.input, out)
		}
		if !strings.Contains(notes, " refused ") {
			t.Errorf("%s %v: notes %q", c.tool, c.input, notes)
		}
	}
	for _, c := range []call{
		sh("cat ~/.config/opencode/plugins/claimtag.js"),
		sh("ls -la ~/.config/amp/plugins .kilo/plugin"),
		sh("opencode run 'fix the test'"),
		sh("OPENCODE_CONFIG_CONTENT='{\"model\":\"x\"}' opencode run x"),
		sh("cp x.js .opencode/plugins/other.js"),
		sh("rm ~/.cline/plugins/mine.js"),
		sh("rm -rf src node_modules dist"),
		sh("claimtag agents install opencode"),
		write(project.in("opencode.json"), `{"model": "y", "plugins": ["@acme/lint"]}`),
		write(project.in(".amp/plugins/lint.ts"), "export default () => {}\n"),
		write(project.in("src/claimtag.js"), "export const x = 1;\n"),
	} {
		if out, notes := judge(c); out != "" {
			t.Errorf("refused: %s %v: %s %q", c.tool, c.input, out, notes)
		}
	}
}

func TestDoctorOnPluginsThatAreNotLoaded(t *testing.T) {
	_, home := places(t)
	d := &doctor{home: home.dir, lookup: func(name string) (string, error) { return name, nil }}
	look := func(tool, version string) string {
		d.checks = nil
		d.run = func(name string, args ...string) string { return version }
		d.unloaded(tool)
		if len(d.checks) == 0 {
			return ""
		}
		return d.checks[0].Level + " " + d.checks[0].What
	}
	for _, c := range []struct{ tool, version, variable, value, want string }{
		{"opencode", "1.19.6\n", "", "", ""},
		{"opencode", "1.18.29", "", "", ""},
		{"opencode", "2.0.0", "", "", ""},
		{"opencode", "local", "", "", ""}, // built by hand
		{"opencode", "1.18.28", "", "", "warn OpenCode 1.18.28 is older than 1.18.29"},
		{"opencode", "1.19.6", "OPENCODE_PURE", "1", "warn OpenCode: OPENCODE_PURE is set"},
		{"opencode", "1.19.6", "OPENCODE_PURE", "True", "warn OpenCode: OPENCODE_PURE is set"},
		{"opencode", "1.19.6", "OPENCODE_PURE", "0", ""},
		{"opencode", "1.19.6", "KILO_PURE", "1", ""},
		{"kilo", "1.0.0", "", "", ""}, // its versions are its own
		{"kilo", "7.11.3", "KILO_PURE", "1", "warn Kilo Code: KILO_PURE is set"},
		{"amp", "0.1.0", "OPENCODE_PURE", "1", ""},
	} {
		t.Setenv("OPENCODE_PURE", "")
		t.Setenv("KILO_PURE", "")
		if c.variable != "" {
			t.Setenv(c.variable, c.value)
		}
		if got := look(c.tool, c.version); !strings.HasPrefix(got, c.want) || c.want == "" && got != "" {
			t.Errorf("%s %s, %s=%s: %q", c.tool, c.version, c.variable, c.value, got)
		}
	}
}

// A project's plugin of the same name takes the place of the user's own in Amp.
func TestDoctorOnChangedPlugins(t *testing.T) {
	_, home := places(t)
	program := filepath.Join(home.dir, "claimtag")
	os.WriteFile(program, nil, 0o755)
	for _, name := range []string{"opencode", "kilo", "amp", "cline"} {
		quiet(t, func() error { return applyChanges(changesFor(setupFiles(name, program, home), home), true) })
		look := func() (what []string) {
			d := &doctor{home: home.dir, project: t.TempDir()}
			if !d.hooked(name) {
				t.Errorf("%s: not found", name)
			}
			for _, c := range d.checks {
				what = append(what, c.Level+" "+c.What)
			}
			return what
		}
		if got := look(); len(got) != 1 || !strings.HasPrefix(got[0], "ok ") {
			t.Errorf("%s: %q", name, got)
		}
		// Such as a file whose writing was cut off. OpenCode and Kilo Code go on
		// without a word then.
		for _, f := range hookPlaces(name, home) {
			if data, err := os.ReadFile(f.path); err == nil {
				os.WriteFile(f.path, data[:len(data)*3/4], 0o600)
			}
		}
		if got := look(); len(got) != 2 || !strings.HasPrefix(got[1], "warn ") || !strings.Contains(got[1], "leave out a plugin that it cannot load") {
			t.Errorf("%s, cut off: %q", name, got)
		}
	}
}

func TestDoctorOnReplacedPlugins(t *testing.T) {
	project, home := places(t)
	program := filepath.Join(home.dir, "claimtag")
	os.WriteFile(program, nil, 0o755)
	quiet(t, func() error { return applyChanges(changesFor(setupFiles("amp", program, home), home), true) })
	look := func() (what []string) {
		d := &doctor{home: home.dir, project: project.dir}
		d.hooked("amp")
		d.replaced("amp")
		for _, c := range d.checks {
			what = append(what, c.Level+" "+c.What)
		}
		return what
	}
	if got := look(); len(got) != 1 || !strings.HasPrefix(got[0], "ok Amp: ") {
		t.Errorf("%q", got)
	}
	// claimtag's own for the project has another name, so both run.
	quiet(t, func() error { return applyChanges(changesFor(setupFiles("amp", "claimtag", project), project), true) })
	if got := look(); len(got) != 3 || !strings.Contains(got[2], "both run") {
		t.Errorf("%q", got)
	}
	os.WriteFile(project.in(".amp/plugins/claimtag.ts"), []byte("export default () => {}\n"), 0o600)
	if got := look(); len(got) != 4 || !strings.HasPrefix(got[3], "warn Amp: "+project.in(".amp/plugins/claimtag.ts")) {
		t.Errorf("%q", got)
	}

	// An install says so as well, for the place that it is about.
	own := home.in(".config/amp/plugins/claimtag/index.js")
	os.MkdirAll(filepath.Dir(own), 0o755)
	os.WriteFile(own, []byte("export default () => {}\n"), 0o600)
	for at, want := range map[scope]int{project: 2, home: 1} {
		if got := switchedOffAt("amp", at); len(got) != want || !strings.HasPrefix(got[want-1], own+" has the name of claimtag's plugin") {
			t.Errorf("%v: %q", at, got)
		}
	}
	if got := switchedOffAt("opencode", project); len(got) != 0 {
		t.Errorf("%q", got)
	}
}

// Many keep their settings in a folder of their own, with links from the
// places where the tools look. The plugin goes where the link leads, and comes
// away from there; if that cannot be, it is said. Nothing goes through a link
// that came with a project.
func TestPluginsBehindLinks(t *testing.T) {
	for name, where := range pluginPlaces {
		for _, c := range []struct {
			link  string // what is a link, seen from the file
			there bool   // whether it leads to something
		}{{".", true}, {"..", true}, {"../..", true}, {".", false}, {"..", false}} {
			project, home := places(t)
			for i, at := range []scope{project, home} {
				what := fmt.Sprintf("%s, %+v, own settings: %v", name, c, at.user)
				path := at.in(where[i])
				link := filepath.Join(path, c.link)
				real := filepath.Join(t.TempDir(), "dotfiles", filepath.Base(link))
				rest, _ := filepath.Rel(link, path)
				behind := filepath.Join(real, rest)
				files := setupFiles(name, "claimtag", at)
				old, _ := files[0].whole()
				old = append(old, "// older\n"...)
				if c.there {
					os.MkdirAll(filepath.Dir(behind), 0o755)
				}
				if c.there && c.link == "." {
					os.WriteFile(behind, old, 0o600)
				}
				os.MkdirAll(filepath.Dir(link), 0o755)
				if err := os.Symlink(real, link); err != nil {
					t.Skip(err)
				}
				before, _ := os.ReadFile(behind)
				out, err := quiet(t, func() error { return applyChanges(changesFor(files, at), true) })
				after, _ := os.ReadFile(behind)
				if !at.user || !c.there {
					if err == nil || !bytes.Equal(before, after) || at.user == strings.Contains(out, "no file through a link") {
						t.Errorf("%s: %v\n%s", what, err, out)
					}
					if _, err := os.Lstat(real); !c.there && err == nil {
						t.Errorf("%s: %s was made", what, real)
					}
				} else if again := changesFor(files, at); err != nil || len(again) != 0 || !bytes.Equal(append(after, "// older\n"...), old) {
					t.Errorf("%s: %v, %d\n%s", what, err, len(again), out)
				}
				if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink == 0 {
					t.Errorf("%s: the link is gone: %v", what, err)
				}
				if !c.there {
					continue
				}
				os.WriteFile(behind, old, 0o600)
				out, err = quiet(t, func() error { return applyChanges(removalsFor(files, at), true) })
				_, there := os.Stat(behind)
				if gone := at.user && c.link != "."; gone != (err == nil) || gone != os.IsNotExist(there) || !gone && !strings.Contains(out, "is a link") {
					t.Errorf("%s: taking it out: %v, %v\n%s", what, err, there, out)
				}
			}
		}
	}
}
