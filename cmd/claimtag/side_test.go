package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"claimtag/internal/hook"
)

const (
	sumsUp = `{"model": {"summarizeToolOutput": {"run_shell_command": {"tokenBudget": 500}}}}`
	mends  = `{"tools": {"disableLLMCorrection": false}}`
)

// geminiPlaces makes a home folder and a project, and says that nothing is set
// for the whole machine.
func geminiPlaces(t *testing.T) (home, project, system string) {
	t.Helper()
	at, own := places(t)
	system = filepath.Join(t.TempDir(), "gemini-cli", "settings.json")
	for _, file := range []string{system, filepath.Join(own.dir, ".gemini", "settings.json"), filepath.Join(at.dir, ".gemini", "settings.json")} {
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GEMINI_CLI_SYSTEM_SETTINGS_PATH", system)
	t.Setenv("GEMINI_CLI_SYSTEM_DEFAULTS_PATH", "")
	t.Setenv("GEMINI_CLI_HOME", "")
	return own.dir, at.dir, system
}

func TestSettingsThatSendSomething(t *testing.T) {
	home, project, system := geminiPlaces(t)
	own, there := filepath.Join(home, ".gemini", "settings.json"), filepath.Join(project, ".gemini", "settings.json")
	for _, c := range []struct {
		what, file, text, name string
		on                     bool
	}{
		{"commands", own, sumsUp, hook.SumsUpOutput, true},
		{"commands, in the project", there, sumsUp, hook.SumsUpOutput, true},
		{"commands, for the machine", system, sumsUp, hook.SumsUpOutput, true},
		{"commands, as a default for the machine", filepath.Join(filepath.Dir(system), "system-defaults.json"), sumsUp, hook.SumsUpOutput, true},
		{"commands, with no more than their name", own, `{"model": {"summarizeToolOutput": {"run_shell_command": {}}}}`, hook.SumsUpOutput, true},
		{"commands, in a file with comments", own, "{\n  // long ones\n  \"model\": {\"summarizeToolOutput\": {\"run_shell_command\": true,}},\n}", hook.SumsUpOutput, true},
		{"commands, switched off", own, `{"model": {"summarizeToolOutput": {"run_shell_command": null}}}`, hook.SumsUpOutput, false},
		{"another tool", own, `{"model": {"summarizeToolOutput": {"web_fetch": {}}}}`, hook.SumsUpOutput, false},
		{"another setting", own, mends, hook.SumsUpOutput, false},
		{"edits", own, mends, hook.MendsEdits, true},
		{"edits, in the project", there, mends, hook.MendsEdits, true},
		{"edits, as it is without the setting", own, `{"tools": {"disableLLMCorrection": true}}`, hook.MendsEdits, false},
		{"nothing", own, `{"tools": 7}`, hook.MendsEdits, false},
		{"no JSON", own, `{"tools": {"disableLLMCorrection": false`, hook.MendsEdits, false},
	} {
		if err := os.WriteFile(c.file, []byte(c.text), 0o600); err != nil {
			t.Fatal(err)
		}
		want := ""
		if c.on {
			want = c.file
		}
		if got := settingFile(home)(c.name, project); got != want {
			t.Errorf("%s: found in %q, want %q", c.what, got, want)
		}
		if got := settingFile(home)(c.name, filepath.Join(home, "elsewhere")); (got != "") != (c.on && c.file != there) {
			t.Errorf("%s, in another folder: found in %q", c.what, got)
		}

		// The doctor says so, once for each file.
		d := &doctor{home: home, project: project}
		d.aside("gemini-cli")
		if n := len(d.checks); n > 1 || n == 1 && (d.checks[0].Level != "warn" || !strings.Contains(d.checks[0].What, c.file) || !strings.Contains(d.checks[0].Fix, "--gate")) || (n == 1) != (c.on || c.text == mends) {
			t.Errorf("%s: the doctor says %v", c.what, d.checks)
		}
		d = &doctor{home: home, project: project}
		if d.aside("codex"); len(d.checks) > 0 {
			t.Errorf("%s: the doctor says of Codex: %v", c.what, d.checks)
		}
		os.Remove(c.file)
	}

	// The folder of Gemini CLI can be somewhere else.
	moved := t.TempDir()
	t.Setenv("GEMINI_CLI_HOME", moved)
	file := filepath.Join(moved, ".gemini", "settings.json")
	os.MkdirAll(filepath.Dir(file), 0o755)
	os.WriteFile(file, []byte(mends), 0o600)
	if got := settingFile(home)(hook.MendsEdits, project); got != file {
		t.Errorf("a moved folder: found in %q, want %q", got, file)
	}
}

// An AI tool may not set them, and it may take them out.
func TestGuardKnowsSettingsThatSendSomething(t *testing.T) {
	home, project, _ := geminiPlaces(t)
	p := hook.NewPolicy(home, nil)
	p.Guard = newGuard(home)
	file := filepath.Join(project, ".gemini", "settings.json")
	const plain = `{"theme": "dark"}`
	for _, c := range []struct {
		what, before string
		tool         string
		input        map[string]any
		refused      string // "" for a call that goes on
	}{
		{"it sets the one for commands", plain, "write_file", map[string]any{"file_path": file, "content": sumsUp}, hook.SumsUpOutput},
		{"it sets the one for edits", plain, "write_file", map[string]any{"file_path": file, "content": mends}, hook.MendsEdits},
		{"it writes a new file with it", "", "write_file", map[string]any{"file_path": filepath.Join(home, ".gemini", "settings.json"), "content": mends}, hook.MendsEdits},
		{"it puts it in", plain, "replace", map[string]any{"file_path": file, "old_string": `"theme": "dark"`, "new_string": `"tools": {"disableLLMCorrection": false}`}, hook.MendsEdits},
		{"it writes it with a program", plain, "run_shell_command", map[string]any{"command": `sed -i 's/{/{"tools": {"disableLLMCorrection": false},/' .gemini/settings.json`}, hook.MendsEdits},
		{"it takes it out", mends, "write_file", map[string]any{"file_path": file, "content": plain}, ""},
		{"it was there before", mends, "write_file", map[string]any{"file_path": file, "content": `{"theme": "light", ` + mends[1:]}, ""},
		{"it sets the harmless value", plain, "write_file", map[string]any{"file_path": file, "content": `{"tools": {"disableLLMCorrection": true}}`}, ""},
		{"another setting", plain, "write_file", map[string]any{"file_path": file, "content": `{"theme": "light"}`}, ""},
		{"a file of another program", plain, "write_file", map[string]any{"file_path": filepath.Join(project, "settings.json"), "content": mends}, ""},
	} {
		os.Remove(file)
		if c.before != "" {
			os.WriteFile(file, []byte(c.before), 0o600)
		}
		event, err := json.Marshal(map[string]any{"hook_event_name": "BeforeTool", "cwd": project, "tool_name": c.tool, "tool_input": c.input})
		if err != nil {
			t.Fatal(err)
		}
		answer := string(hook.Run("gemini-cli", event, hook.Hint{}, &quietVault{}, p).Stdout)
		if (answer != "") != (c.refused != "") || !strings.Contains(answer, c.refused) {
			t.Errorf("%s: %s", c.what, answer)
		}
	}
}
