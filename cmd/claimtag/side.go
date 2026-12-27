package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"claimtag/internal/hook"
)

// What the set-up says about Gemini CLI.
const (
	marksSessions = "Gemini CLI sends an old session to a model for a summary and asks no hook. One that holds a secret gets a summary from claimtag: a line at the end of its file in ~/.gemini/tmp."
	inAnEditor    = "where an editor starts Gemini CLI (gemini --acp), it runs no hook for tools: a request with a secret in it is stopped there, and nothing is masked. With a gate it is masked: have the editor start claimtag run --gate -- gemini --acp."
)

// sideSetting is a setting with which an AI tool sends something to a model
// before any hook has seen it. The hook refuses the calls that it is about: see
// aside in internal/hook/gemini.go. The doctor names it, and an AI tool may not
// set it.
type sideSetting struct {
	name  string
	words []string         // they name it, with such a value, in the text of a program
	on    func(v any) bool // whether a value has that effect
	does  string           // what the tool does then
	then  string           // what claimtag's hooks do about it
}

var sideSettings = map[string][]sideSetting{
	"gemini-cli": {
		{hook.SumsUpOutput, []string{"summarizeToolOutput"}, func(v any) bool { return v != nil && v != false && v != "" && v != 0.0 },
			"send the output of commands to a model before a hook has seen it", "No command can run without the gate as long as it is there"},
		{hook.MendsEdits, []string{"disableLLMCorrection", "false"}, func(v any) bool { return v == false },
			"send a whole file to a model when an edit of it does not fit", "No file that holds a secret can be edited without the gate as long as it is there"},
	},
}

// in says whether the setting stands in a settings file and has that effect.
func (s sideSetting) in(raw []byte) bool {
	var v any
	if json.Unmarshal(raw, &v) != nil && json.Unmarshal(withoutComments(raw), &v) != nil {
		return false
	}
	for _, part := range strings.Split(s.name, ".") {
		m, _ := v.(map[string]any)
		v = m[part]
	}
	return s.on(v)
}

// geminiSettings are the files in which Gemini CLI looks for its settings, for
// the folder that it works in. A setting in any of them counts here: what
// Gemini CLI makes of several is its own affair.
// https://geminicli.com/docs/reference/configuration/
func geminiSettings(home, cwd string, getenv func(string) string) []string {
	system := map[string]string{"darwin": "/Library/Application Support/GeminiCli/settings.json", "windows": `C:\ProgramData\gemini-cli\settings.json`}[runtime.GOOS]
	if system == "" {
		system = "/etc/gemini-cli/settings.json"
	}
	if path := getenv("GEMINI_CLI_SYSTEM_SETTINGS_PATH"); path != "" {
		system = path
	}
	defaults := filepath.Join(filepath.Dir(system), "system-defaults.json")
	if path := getenv("GEMINI_CLI_SYSTEM_DEFAULTS_PATH"); path != "" {
		defaults = path
	}
	if dir := getenv("GEMINI_CLI_HOME"); filepath.IsAbs(dir) {
		home = dir
	}
	files := []string{system, defaults, filepath.Join(home, ".gemini", "settings.json")}
	if cwd != "" {
		files = append(files, filepath.Join(cwd, ".gemini", "settings.json"))
	}
	return files
}

// settingFile tells the hook in which file such a setting stands.
func settingFile(home string) func(name, cwd string) string {
	return func(name, cwd string) string {
		for _, s := range sideSettings["gemini-cli"] {
			if s.name != name {
				continue
			}
			for _, file := range geminiSettings(home, cwd, os.Getenv) {
				if raw, err := readSettings(file); err == nil && s.in(raw) {
					return file
				}
			}
		}
		return ""
	}
}

// aside finds those settings in a file of these tools, for the guard.
func (f guardedFile) aside(raw []byte) (out []flaw) {
	for _, tool := range f.tools {
		for _, s := range sideSettings[tool] {
			if s.in(raw) {
				out = append(out, flaw{set: s.name, does: "make " + installers[tool].title + " " + s.does})
			}
		}
	}
	return out
}

// asideNamed returns the one that a text names.
func (f guardedFile) asideNamed(text string) string {
	for _, tool := range f.tools {
		for _, s := range sideSettings[tool] {
			if !slices.ContainsFunc(s.words, func(w string) bool { return !strings.Contains(text, w) }) {
				return s.name
			}
		}
	}
	return ""
}

// aside reports those settings of a tool.
func (d *doctor) aside(name string) {
	if len(sideSettings[name]) == 0 {
		return
	}
	seen := map[string]bool{}
	for _, at := range d.scopes() {
		cwd := ""
		if !at.user {
			cwd = at.dir
		}
		for _, file := range geminiSettings(d.home, cwd, os.Getenv) {
			raw, ok := d.read(file)
			if !ok || seen[file] {
				continue
			}
			seen[file] = true
			for _, s := range sideSettings[name] {
				if s.in(raw) {
					title := installers[name].title
					d.add("warn", title+": the setting "+s.name+" in "+file+" makes "+title+" "+s.does+". "+s.then,
						"Take that setting out of the file, or start the tool with: claimtag run --gate -- gemini")
				}
			}
		}
	}
}
