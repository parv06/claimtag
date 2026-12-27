package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"unicode/utf8"
)

// This file says, for each AI tool, which file it reads hooks from and what
// claimtag puts there. The formats follow the tools' official pages as read on
// 25 and 27 December 2026; docs/INTEGRATIONS.md names the pages and says what
// was tried with the real program.
//
// There are two kinds of set-up.
//
// In a project, the file belongs to everybody who works on it. It calls
// "claimtag" by name, and an AI tool that lets a hook fail carries on where
// claimtag is not installed.
//
// In the settings of a user (--user) the hooks hold for every project. The
// program is named with its full path, so that an editor that was not started
// from a terminal finds it too. And a hook that cannot do its work stops the
// action, as far as the tool has a way to say so.

// shell is what a tool hands the command line of a hook to.
type shell int

const (
	posix shell = iota // sh or bash: every tool, on Linux and macOS
	cmdExe
	powerShell
	noShell // the tool starts the program itself
)

// runner writes the command that a hook starts.
type runner struct {
	agent   string
	program string // "claimtag", or the full path of the program
	// strict is set where an event that claimtag could not look at stops the
	// action.
	strict bool
	shell  shell
}

func (r runner) args(event string) []string {
	args := []string{"hook", "--agent", r.agent}
	if event != "" {
		args = append(args, "--event", event)
	}
	if r.strict {
		args = append(args, "--strict")
	}
	return args
}

// line is the command as one line for the tool's shell.
func (r runner) line(event string) string {
	program := r.program
	if strings.IndexFunc(program, func(c rune) bool {
		return !strings.ContainsRune(`/\:._-+`, c) && (c < '0' || c > '9' && c < 'A' || c > 'Z' && c < 'a' || c > 'z') || c == '\\' && r.shell == posix
	}) >= 0 {
		switch r.shell {
		case posix:
			program = "'" + strings.ReplaceAll(program, "'", `'\''`) + "'"
		case cmdExe:
			program = `"` + program + `"`
		case powerShell:
			program = "& '" + strings.ReplaceAll(program, "'", "''") + "'"
		}
	}
	return program + " " + strings.Join(r.args(event), " ")
}

const notChecked = "claimtag could not check this, so it was stopped."

// orStop is the line for a tool that carries on when a hook fails, and stops
// when the hook ends with status 2. Windows gets the plain line: what the
// tools' shells there make of a longer one was not tried.
func (r runner) orStop(event string) string {
	if !r.strict || r.shell != posix {
		return r.line(event)
	}
	return r.line(event) + ` || { echo "` + notChecked + `" >&2; exit 2; }`
}

// orSay is the line for a tool that carries on whenever a hook fails, and
// stops only for an answer that says so.
func (r runner) orSay(event, answer string) string {
	switch {
	case !r.strict:
		return r.line(event)
	case r.shell == cmdExe:
		return r.line(event) + " || echo " + answer
	}
	return r.line(event) + " || printf '%s' '" + answer + "'"
}

// scope is where the hooks go: into one project, or into the settings of the
// user.
type scope struct {
	user bool
	dir  string // the project folder, or the home folder
}

func (at scope) in(rel string) string { return filepath.Join(at.dir, filepath.FromSlash(rel)) }

// movable is a folder in the home folder that a variable can move elsewhere.
func (at scope) movable(variable, rel string) string {
	if dir := os.Getenv(variable); at.user && filepath.IsAbs(dir) {
		return dir
	}
	return at.in(rel)
}

// hookFile is one file that a tool reads, with claimtag's part of it.
type hookFile struct {
	path string
	// key names the object that holds the hooks. Without it they stand at the
	// top of the file.
	key string
	// hooks are the entries by event, as an object, or one list of them all.
	hooks any
	// beside is what else the file needs.
	beside *object
	// whole makes the content of a file that is claimtag's alone: a plugin, for
	// a tool that starts no program for a hook, or a part of one. Nothing above
	// is set then. says is what the person is told of the file when it is new,
	// and folder the one that claimtag makes for all files of the plugin.
	whole  func() ([]byte, error)
	says   string
	folder string
}

// hookSetup is what claimtag knows about the hooks of one AI tool.
type hookSetup struct {
	// The tool is on this machine when one of these programs is on PATH, or
	// one of these files or folders is in the home folder.
	programs, folders []string
	// inProject are files or folders of the tool inside a project.
	inProject []string
	windows   shell
	// files are what is to be written. places are all files that may hold
	// claimtag's hooks, where that is more.
	files, places func(r runner, at scope) []hookFile
	// pluginOnly is set for a tool that has a plugin for single projects.
	pluginOnly bool
	// off are the settings that keep hooks from running, and offIn the files
	// that may hold them, in a project and in the home folder. What a project
	// says counts for the user's own hooks as well. A value that begins with
	// "*" stands for every text that ends so.
	off, offIn []string
	// replaces are files that take the place of the plugin in the user's own
	// settings, whatever is in them, because they bear its name.
	replaces []string
	// moves is a variable that puts a folder of the tool somewhere else, and
	// the name that the folder has in the home folder.
	moves [2]string
	// needs is a setting of the tool without which its plugin misses something.
	needs *toolSetting
	// apart are options of the tool with which it starts without the plugin or
	// that setting, and the word that has to follow, where there is one.
	apart map[string]string
	// pure is a variable that makes the tool leave out every plugin.
	pure string
}

// switchFiles are the files of a place that may hold such a setting.
func (s hookSetup) switchFiles(at scope) (out []string) {
	for _, rel := range s.offIn {
		path := at.in(rel)
		if rest, inside := strings.CutPrefix("/"+rel, "/"+s.moves[1]); inside && s.moves[0] != "" {
			path = filepath.Join(at.movable(s.moves[0], s.moves[1]), filepath.FromSlash(rest))
		}
		out = append(out, path)
	}
	return out
}

// replacedBy returns the files at a place that the tool takes for the plugin in
// the owner's own settings, because they bear its name.
func (s hookSetup) replacedBy(at scope) (out []string) {
	for _, rel := range s.replaces {
		rest, own := strings.CutPrefix(rel, ".config/")
		path := at.in(rel)
		if own {
			path = filepath.Join(at.movable("XDG_CONFIG_HOME", ".config"), filepath.FromSlash(rest))
		}
		if _, err := os.Stat(path); own == at.user && (err == nil || !errors.Is(err, fs.ErrNotExist)) {
			out = append(out, path)
		}
	}
	return out
}

// switchedOff returns the setting in a file that keeps claimtag's hooks from
// running.
func (s hookSetup) switchedOff(path string, raw []byte) string {
	var doc any
	if strings.HasSuffix(path, ".toml") {
		off := readToml(raw).off
		for _, setting := range s.off {
			if off[strings.TrimSuffix(setting, "=false")] {
				return setting
			}
		}
	} else if json.Unmarshal(raw, &doc) == nil || json.Unmarshal(withoutComments(raw), &doc) == nil {
		for _, setting := range s.off {
			name, value, _ := strings.Cut(setting, "=")
			v := doc
			for _, part := range strings.Split(name, ".") {
				m, _ := v.(map[string]any)
				v = m[part]
			}
			list, ok := v.([]any)
			if !ok {
				list = []any{v}
			}
			found := false
			for _, one := range list {
				text := fmt.Sprint(one)
				switch end, any := strings.CutPrefix(value, "*"); {
				case text == value, any && strings.HasSuffix(strings.ReplaceAll(text, `\`, "/"), end):
					found = true
				case value[0] == '-' && (text == "*" || text == "claimtag"):
					found = false // OpenCode: a later entry switches it on again
				}
			}
			if found {
				return setting
			}
		}
	}
	return ""
}

// obj makes an object from keys and values in turn.
func obj(pairs ...any) *object {
	o := newObject()
	for i := 0; i < len(pairs); i += 2 {
		o.set(pairs[i].(string), pairs[i+1])
	}
	return o
}

// group is how most tools write the hooks for one event.
func group(matcher string, handler *object) []any {
	g := newObject()
	if matcher != "" {
		g.set("matcher", matcher)
	}
	g.set("hooks", []any{handler})
	return []any{g}
}

// blocking adds the tool's own setting for "stop when this hook fails".
func (r runner) blocking(h *object, key string, value any) *object {
	if r.strict {
		h.set(key, value)
	}
	return h
}

var hookSetups = map[string]hookSetup{
	"claude-code": {
		programs: []string{"claude"}, folders: []string{".claude"}, pluginOnly: true, windows: noShell,
		off: []string{"disableAllHooks=true"}, offIn: []string{".claude/settings.json", ".claude/settings.local.json"}, moves: [2]string{"CLAUDE_CONFIG_DIR", ".claude"},
		files: func(r runner, at scope) []hookFile {
			settings := hookFile{path: filepath.Join(at.movable("CLAUDE_CONFIG_DIR", ".claude"), "settings.json"), key: "hooks", hooks: claudeHooks(r, true)}
			if !at.user {
				return []hookFile{settings}
			}
			return append([]hookFile{settings}, moduleOfUser(r, at)...)
		},
	},

	"codex": {
		programs: []string{"codex"}, folders: []string{".codex"}, pluginOnly: true, windows: cmdExe,
		off: []string{"features.hooks=false", "features.codex_hooks=false"}, offIn: []string{".codex/config.toml"}, moves: [2]string{"CODEX_HOME", ".codex"},
		files: func(r runner, at scope) []hookFile {
			return []hookFile{{path: filepath.Join(at.movable("CODEX_HOME", ".codex"), "hooks.json"), key: "hooks", hooks: codexHooks(r)}}
		},
	},

	// https://docs.github.com/en/copilot/reference/hooks-reference
	"copilot": {
		programs: []string{"copilot"}, folders: []string{".copilot"}, inProject: []string{".github/hooks"}, windows: noShell,
		off:   []string{"disableAllHooks=true"},
		offIn: []string{".github/hooks/claimtag.json", ".github/copilot/settings.json", ".github/copilot/settings.local.json", ".copilot/settings.json", ".copilot/hooks/claimtag.json"},
		moves: [2]string{"COPILOT_HOME", ".copilot"},
		files: func(r runner, at scope) []hookFile {
			entry := func(event string, seconds int) []any {
				if at.user {
					// Copilot's CLI and VS Code start a program without a shell.
					return []any{obj("type", "command", "exec", r.program, "args", r.args(event), "timeoutSec", seconds)}
				}
				// "bash" is for Linux and macOS, "powershell" for Windows.
				line := r.line(event)
				return []any{obj("type", "command", "bash", line, "powershell", line, "timeoutSec", seconds)}
			}
			path := at.in(".github/hooks/claimtag.json")
			if at.user {
				path = filepath.Join(at.movable("COPILOT_HOME", ".copilot"), "hooks", "claimtag.json")
			}
			// Copilot's events do not say which one they are.
			return []hookFile{{path: path, key: "hooks", beside: obj("version", 1), hooks: obj(
				"sessionStart", entry("sessionStart", 10),
				"userPromptTransformed", entry("userPromptTransformed", 10),
				"preToolUse", entry("preToolUse", 10),
				"postToolUse", entry("postToolUse", 20),
			)}}
		},
	},

	// https://docs.grok.com/build/agents-window/hooks and /build/features/hooks.
	// The Terminal UI reads the same file.
	"grok-build": {
		programs: []string{"cursor", "cursor-agent", "grok"}, folders: []string{".cursor", ".grok"}, inProject: []string{".cursor", ".grok"}, windows: powerShell,
		files: func(r runner, at scope) []hookFile {
			entry := func(event string, seconds int, closed bool) []any {
				h := obj("command", r.line(event), "timeout", seconds)
				if closed {
					r.blocking(h, "failClosed", true)
				}
				return []any{h}
			}
			return []hookFile{{path: at.in(".cursor/hooks.json"), key: "hooks", beside: obj("version", 1), hooks: obj(
				"sessionStart", entry("sessionStart", 10, false),
				"beforeSubmitPrompt", entry("beforeSubmitPrompt", 10, true),
				// preToolUse comes before every tool. The two hooks after it
				// give no answer when they have no objection, because an
				// answer there would skip the question to the user. With
				// failClosed that would count as a failure.
				"preToolUse", entry("preToolUse", 10, true),
				"beforeShellExecution", entry("beforeShellExecution", 10, false),
				"beforeMCPExecution", entry("beforeMCPExecution", 10, false),
				"beforeReadFile", entry("beforeReadFile", 10, true),
				"beforeTabFileRead", entry("beforeTabFileRead", 10, true),
				"postToolUse", entry("postToolUse", 20, false),
			)}}
		},
	},

	"gemini-cli": {
		programs: []string{"gemini"}, folders: []string{".gemini/settings.json"}, inProject: []string{".gemini"}, windows: powerShell,
		off: []string{"hooksConfig.enabled=false", "hooksConfig.disabled=claimtag"}, offIn: []string{".gemini/settings.json"}, moves: [2]string{"GEMINI_CLI_HOME", ""},
		files: func(r runner, at scope) []hookFile {
			entry := func(matcher, line string, seconds int) []any {
				return group(matcher, obj("name", "claimtag", "type", "command", "command", line, "timeout", seconds*1000))
			}
			return []hookFile{{path: filepath.Join(at.movable("GEMINI_CLI_HOME", ""), ".gemini", "settings.json"), key: "hooks", hooks: obj(
				"SessionStart", entry("", r.line(""), 10),
				"BeforeAgent", entry("", r.orStop(""), 10),
				"BeforeTool", entry(".*", r.orStop(""), 10),
				"AfterTool", entry(".*", r.orStop(""), 20),
				"BeforeModel", entry("", r.orStop(""), 20),
				"SessionEnd", entry("", r.line(""), 10), // see internal/hook/gemini.go
			)}}
		},
	},

	// https://docs.devin.ai/cli/extensibility/hooks/overview
	"windsurf": {
		programs: []string{"windsurf", "devin"}, folders: []string{".codeium/windsurf", ".config/devin", ".devin"}, inProject: []string{".devin", ".windsurf"}, windows: cmdExe,
		files: func(r runner, at scope) []hookFile {
			entry := func(line string, seconds int) []any {
				return group("", obj("type", "command", "command", line, "timeout", seconds))
			}
			hooks := obj(
				"SessionStart", entry(r.line("SessionStart"), 10),
				"UserPromptSubmit", entry(r.orStop("UserPromptSubmit"), 10),
				"PreToolUse", entry(r.orStop("PreToolUse"), 10),
				"PostToolUse", entry(r.line("PostToolUse"), 20),
			)
			if !at.user {
				return []hookFile{{path: at.in(".devin/hooks.v1.json"), hooks: hooks}}
			}
			path := at.in(".config/devin/config.json")
			if data := os.Getenv("APPDATA"); runtime.GOOS == "windows" && data != "" {
				path = filepath.Join(data, "devin", "config.json")
			}
			return []hookFile{{path: path, key: "hooks", hooks: hooks}}
		},
	},

	// https://kiro.dev/docs/hooks and /docs/hooks/actions. claimtag refuses
	// with status 2 here, and gives the reason itself.
	"kiro": {
		programs: []string{"kiro", "kiro-cli"}, folders: []string{".kiro"}, inProject: []string{".kiro"}, windows: cmdExe,
		files: func(r runner, at scope) []hookFile {
			entry := func(name, event string, seconds int, stop bool) any {
				line := r.line(event)
				if stop && r.strict && r.shell == posix {
					line += " || exit 2"
				}
				return obj("name", "claimtag-"+name, "trigger", event, "enabled", true, "timeout", seconds,
					"action", obj("type", "command", "command", line))
			}
			return []hookFile{{path: at.in(".kiro/hooks/claimtag.json"), key: "hooks", beside: obj("version", "v1"), hooks: []any{
				entry("session", "SessionStart", 10, false),
				entry("prompt", "UserPromptSubmit", 10, true),
				entry("before-tool", "PreToolUse", 10, true),
				entry("after-tool", "PostToolUse", 20, false),
			}}}
		},
	},

	// https://antigravity.google/docs/hooks/. Every failure counts as "no
	// objection" there, so a refusal has to be an answer.
	"antigravity": {
		off: []string{"claimtag.enabled=false"}, offIn: []string{".agents/hooks.json", ".gemini/config/hooks.json"},
		programs: []string{"antigravity", "agy"}, folders: []string{".gemini/antigravity", ".gemini/antigravity-cli", ".gemini/antigravity-ide", ".gemini/config"}, inProject: []string{".agents/hooks.json"}, windows: cmdExe,
		files: func(r runner, at scope) []hookFile {
			handler := func(line string, seconds int) *object {
				return obj("type", "command", "command", line, "timeout", seconds)
			}
			path := at.in(".agents/hooks.json")
			if at.user {
				path = at.in(".gemini/config/hooks.json")
			}
			return []hookFile{{path: path, hooks: obj("claimtag", obj(
				"SessionStart", []any{handler(r.line("SessionStart"), 10)},
				"PreInvocation", []any{handler(r.orSay("PreInvocation", antigravityStop), 20)},
				"PreToolUse", group("*", handler(r.orSay("PreToolUse", antigravityDeny), 10)),
				"PostToolUse", group("*", handler(r.orSay("PostToolUse", antigravityHide), 20)),
			))}}
		},
	},

	// https://qwenlm.github.io/qwen-code-docs/en/users/features/hooks/
	"qwen-code": {
		programs: []string{"qwen"}, folders: []string{".qwen"}, inProject: []string{".qwen"}, windows: cmdExe,
		off: []string{"disableAllHooks=true", "hooks.disabled=claimtag"}, offIn: []string{".qwen/settings.json"}, moves: [2]string{"QWEN_HOME", ".qwen"},
		files: func(r runner, at scope) []hookFile {
			entry := func(event, matcher string, seconds int, stop bool) []any {
				h := obj("type", "command", "name", "claimtag")
				if at.user { // started without a shell
					h.set("command", r.program)
					h.set("args", r.args(event))
				} else {
					h.set("command", r.line(event))
				}
				h.set("timeout", seconds)
				if stop {
					r.blocking(h, "onFailure", "block")
				}
				return group(matcher, h)
			}
			return []hookFile{{path: filepath.Join(at.movable("QWEN_HOME", ".qwen"), "settings.json"), key: "hooks", hooks: obj(
				"SessionStart", entry("SessionStart", "", 10, false),
				"UserPromptSubmit", entry("UserPromptSubmit", "", 10, true),
				"UserPromptExpansion", entry("UserPromptExpansion", "", 10, true),
				"PreToolUse", entry("PreToolUse", "*", 10, true),
				"PostToolUse", entry("PostToolUse", "*", 20, true),
				// Qwen Code waits 15 seconds for this one, and then sends the
				// results as they are.
				"PostToolBatch", entry("PostToolBatch", "", 12, true),
			)}}
		},
	},

	// https://docs.factory.com/harness/hooks
	"droid": {
		programs: []string{"droid"}, folders: []string{".factory"}, inProject: []string{".factory"}, windows: cmdExe,
		off:   []string{"hooksDisabled=true", "hooks.hooksDisabled=true"},
		offIn: []string{".factory/hooks.json", ".factory/settings.json", ".factory/settings.local.json"},
		files: droidFiles, places: func(r runner, at scope) []hookFile {
			var out []hookFile
			for _, name := range []string{"settings.local.json", "settings.json"} {
				out = append(out, hookFile{path: at.in(".factory/" + name), key: "hooks", hooks: droidHooks(r)})
			}
			for _, name := range []string{"hooks.json", "hooks/hooks.json"} {
				out = append(out, hookFile{path: at.in(".factory/" + name), hooks: droidHooks(r)})
			}
			return out
		},
	},

	// https://goose-docs.ai/docs/guides/context-engineering/hooks. A plugin
	// is a folder; goose starts every hook with sh.
	"goose": {
		programs: []string{"goose"}, folders: []string{".config/goose", ".local/share/goose"}, inProject: []string{".goosehints", ".agents/plugins/claimtag"},
		off: []string{"disabledPlugins=claimtag"}, offIn: []string{".config/goose/settings.json"},
		files: func(r runner, at scope) []hookFile {
			r.shell = posix
			entry := func(event string, seconds int) []any {
				h := obj("type", "command", "command", r.line(event), "timeout", seconds)
				if event == "PreToolUse" {
					r.blocking(h, "on_failure", "block")
				}
				return group("", h)
			}
			return []hookFile{
				{path: at.in(".agents/plugins/claimtag/plugin.json"), beside: obj("name", "claimtag", "version", "1.0.0",
					"description", "Stops AI tools from reading or sending secrets")},
				{path: at.in(".agents/plugins/claimtag/hooks/hooks.json"), key: "hooks", hooks: obj(
					"UserPromptSubmit", entry("UserPromptSubmit", 10),
					"PreToolUse", entry("PreToolUse", 10),
					"PostToolUse", entry("PostToolUse", 20),
				)},
			}
		},
	},

	// https://crush.charm.land/integrations/hooks/reference. The command that
	// adds a hook in the newer crushrc has no option for "stop when it fails".
	"crush": {
		programs: []string{"crush"}, folders: []string{".config/crush", ".local/share/crush"}, inProject: []string{"crush.json", ".crush.json", "crushrc", ".crushrc", ".crush"},
		files: func(r runner, at scope) []hookFile {
			r.shell = posix // Crush brings its own, on every system
			entry := func(event string, seconds int) []any {
				h := obj("name", "claimtag", "command", r.line(event), "timeout", seconds)
				if event == "PreToolUse" {
					r.blocking(h, "on_error", "deny")
				}
				return []any{h}
			}
			path := at.in("crush.json")
			if at.user {
				path = filepath.Join(at.movable("XDG_CONFIG_HOME", ".config"), "crush", "crush.json")
				if dir := os.Getenv("CRUSH_GLOBAL_CONFIG"); filepath.IsAbs(dir) { // comes first
					path = filepath.Join(dir, "crush.json")
				}
			}
			return []hookFile{{path: path, key: "hooks", hooks: obj(
				"SessionStart", entry("SessionStart", 10),
				"PreToolUse", entry("PreToolUse", 10),
				"PostToolUse", entry("PostToolUse", 20),
			)}}
		},
	},

	// https://docs.augmentcode.com/cli/hooks
	"auggie": {
		programs: []string{"auggie"}, folders: []string{".augment"}, inProject: []string{".augment"}, windows: cmdExe,
		files: func(r runner, at scope) []hookFile {
			entry := func(matcher, line string, seconds int) []any {
				return group(matcher, obj("type", "command", "command", line, "timeout", seconds*1000))
			}
			return []hookFile{{path: at.in(".augment/settings.json"), key: "hooks", hooks: obj(
				"PromptSubmit", entry("", r.line("PromptSubmit"), 10),
				"PreToolUse", entry(".*", r.orStop("PreToolUse"), 10),
				"PostToolUse", entry(".*", r.line("PostToolUse"), 20),
			)}}
		},
	},

	// https://opencode.ai/docs/build/plugins/ and, for version 1,
	// https://opencode.ai/v1/docs/plugins/. One file serves both.
	"opencode": {
		programs: []string{"opencode"}, folders: []string{".config/opencode", ".local/share/opencode"}, inProject: []string{".opencode", "opencode.json", "opencode.jsonc"},
		off: []string{"plugins=-claimtag", "plugins=-claimtag-project", "plugins=-*"}, moves: [2]string{"XDG_CONFIG_HOME", ".config"}, pure: "OPENCODE_PURE",
		offIn: []string{".config/opencode/opencode.json", ".config/opencode/opencode.jsonc", "opencode.json", "opencode.jsonc", ".opencode/opencode.json", ".opencode/opencode.jsonc"},
		files: pluginIn("opencode/plugins", ".opencode/plugins"), places: pluginIn("opencode/plugins opencode/plugin", ".opencode/plugins .opencode/plugin"),
	},

	// https://kilo.ai/docs/automate/extending/plugins
	"kilo": {
		programs: []string{"kilo", "kilocode"}, folders: []string{".config/kilo", ".local/share/kilo"}, inProject: []string{".kilo", ".kilocode", "kilo.json", "kilo.jsonc"}, pure: "KILO_PURE",
		files: pluginIn("kilo/plugin", ".kilo/plugin"), places: pluginIn("kilo/plugin kilo/plugins", ".kilo/plugin .kilo/plugins .kilocode/plugin .kilocode/plugins"),
	},

	// https://ampcode.com/docs/customize/plugins. Of two plugins with one name
	// Amp takes the one of the project, so claimtag's own have two names: the
	// one that everybody on a project shares does not stop what it cannot check.
	"amp": {
		programs: []string{"amp"}, folders: []string{".config/amp", ".local/share/amp"}, inProject: []string{".amp"},
		replaces: []string{".amp/plugins/claimtag.js", ".amp/plugins/claimtag.ts", ".amp/plugins/claimtag/index.js", ".amp/plugins/claimtag/index.ts",
			".config/amp/plugins/claimtag.ts", ".config/amp/plugins/claimtag/index.js", ".config/amp/plugins/claimtag/index.ts"},
		files: func(r runner, at scope) []hookFile {
			if at.user {
				return []hookFile{r.plugin(filepath.Join(at.movable("XDG_CONFIG_HOME", ".config"), "amp", "plugins", "claimtag.js"))}
			}
			return []hookFile{r.plugin(at.in(".amp/plugins/claimtag-project.js"))}
		},
	},

	// https://docs.cline.bot/customization/plugins, for the CLI, the SDK and
	// Kanban. The editor extensions load no plugin.
	"cline": {
		programs: []string{"cline"}, folders: []string{".cline"}, inProject: []string{".cline", ".clinerules"},
		off: []string{"disabledPlugins=*/claimtag.js"}, offIn: []string{".cline/data/settings/global-settings.json"}, moves: [2]string{"CLINE_DIR", ".cline"},
		needs: clineShortens, apart: map[string]string{"--config": "", "--data-dir": "", "--compaction": "agentic"},
		files: func(r runner, at scope) []hookFile {
			return []hookFile{r.plugin(filepath.Join(at.movable("CLINE_DIR", ".cline"), "plugins", "claimtag.js"))}
		},
	},

	// https://docs.trae.ai/ide/hook-configuration-reference
	"trae": {
		programs: []string{"trae", "trae-cli"}, folders: []string{".trae"}, inProject: []string{".trae"}, windows: powerShell,
		files: func(r runner, at scope) []hookFile {
			entry := func(matcher, line string, seconds int) []any {
				return group(matcher, obj("type", "command", "command", line, "timeout", seconds))
			}
			return []hookFile{{path: at.in(".trae/hooks.json"), key: "hooks", beside: obj("version", 1), hooks: obj(
				"SessionStart", entry("", r.line("SessionStart"), 10),
				"UserPromptSubmit", entry("", r.orStop("UserPromptSubmit"), 10),
				"PreToolUse", entry("*", r.orStop("PreToolUse"), 10),
				"PostToolUse", entry("*", r.line("PostToolUse"), 20),
			)}}
		},
	},
}

// plugin is a file that is claimtag's alone, in a folder from which a tool loads
// its plugins.
func (r runner) plugin(path string) hookFile {
	return hookFile{path: path, whole: func() ([]byte, error) { return pluginFile(r.agent, r.program, r.strict) }}
}

// pluginIn puts the plugin into folders: below the one for settings in the home
// folder, or in a project. A blank stands between two.
func pluginIn(own, project string) func(r runner, at scope) []hookFile {
	return func(r runner, at scope) (out []hookFile) {
		if !at.user {
			for _, dir := range strings.Fields(project) {
				out = append(out, r.plugin(at.in(dir+"/claimtag.js")))
			}
			return out
		}
		for _, dir := range strings.Fields(own) {
			out = append(out, r.plugin(filepath.Join(at.movable("XDG_CONFIG_HOME", ".config"), filepath.FromSlash(dir), "claimtag.js")))
		}
		return out
	}
}

func droidHooks(r runner) *object {
	entry := func(event, matcher string, seconds int, stop bool) []any {
		h := obj("type", "command", "command", r.line(event), "timeout", seconds)
		if stop {
			r.blocking(h, "onFailure", "block")
		}
		return group(matcher, h)
	}
	return obj(
		"SessionStart", entry("SessionStart", "", 10, false),
		"UserPromptSubmit", entry("UserPromptSubmit", "", 10, true),
		"PreToolUse", entry("PreToolUse", "*", 10, true),
		"PostToolUse", entry("PostToolUse", "*", 20, true),
	)
}

// droidFiles chooses among the files of one folder. An event in hooks.json
// puts the same event in settings.json out of force, and hooks.json as a whole
// does that to the older hooks/hooks.json. claimtag's entry for an event goes
// where that event has its hooks already, or it would switch off somebody
// else's. The file settings.local.json adds to the others. It stays on this
// machine, so the hooks of the user go there.
func droidFiles(r runner, at scope) []hookFile {
	hooks := droidHooks(r)
	settings := hookFile{path: at.in(".factory/settings.local.json"), key: "hooks", hooks: hooks}
	if at.user {
		return []hookFile{settings}
	}
	settings.path = at.in(".factory/settings.json")
	own := hookFile{path: at.in(".factory/hooks.json"), hooks: hooks}
	if _, err := os.Lstat(own.path); err != nil {
		if _, err := os.Lstat(at.in(".factory/hooks/hooks.json")); err == nil {
			own.path = at.in(".factory/hooks/hooks.json")
		}
	}
	mine, _, _ := own.open()
	other, raw, err := settings.open()
	inSettings := func(event string) bool {
		if err != nil { // it cannot be read, so nothing is taken for granted
			return strings.Contains(string(raw), `"`+event+`"`)
		}
		declared, _ := other.get("hooks").(*object)
		return declared != nil && declared.has(event)
	}
	here, there := newObject(), newObject()
	for _, event := range hooks.keys {
		if inSettings(event) && (mine == nil || !mine.has(event)) {
			there.set(event, hooks.get(event))
		} else {
			here.set(event, hooks.get(event))
		}
	}
	own.hooks, settings.hooks = here, there
	var out []hookFile
	for _, f := range []hookFile{own, settings} {
		if len(f.hooks.(*object).keys) > 0 {
			out = append(out, f)
		}
	}
	return out
}

// What Antigravity is told when claimtag could not look at something.
const (
	antigravityDeny = `{"decision":"deny","reason":"` + notChecked + `"}`
	antigravityStop = `{"terminationBehavior":"terminate","injectSteps":[{"errorMessage":{"userMessage":"` + notChecked + `"}}]}`
	antigravityHide = `{"overwriteResult":"claimtag could not check this output, so it was held back."}`
)

// claudeHooks are the hooks of the Claude Code plugin, with the program named
// as the runner says. Claude Code starts it without a shell. Where Grok Build,
// Devin and Trae may read the file too, the arguments are part of the command:
// their pages do not name "args", and the program alone checks nothing.
func claudeHooks(r runner, shared bool) *object {
	entry := func(matcher string, seconds int, stop bool) []any {
		h := obj("type", "command", "command", r.program, "args", r.args(""), "timeout", seconds)
		if shared && r.shell == posix {
			h = obj("type", "command", "command", r.line(""), "timeout", seconds)
		}
		if stop {
			r.blocking(h, "onFailure", "block")
		}
		return group(matcher, h)
	}
	return obj(
		"SessionStart", entry("", 10, false),
		"UserPromptSubmit", entry("", 10, true),
		"PreToolUse", entry("*", 10, true),
		"PreSkillShellCommand", entry("Bash|PowerShell", 10, true),
		"PostToolUse", entry("*", 20, true),
		"PostToolBatch", entry("", 20, true),
		"PreCompact", entry("", 10, true),
		// Not a stop when it fails: a change of the settings that nobody could
		// look at would never reach the session then.
		"ConfigChange", entry("user_settings|project_settings|local_settings", 10, false),
	)
}

// codexHooks are the hooks for Codex, which has no setting for a hook that
// fails. At the end of a turn a refusal would make the model go on, so a hook
// that fails there only says so.
func codexHooks(r runner) *object {
	entry := func(matcher, line string, seconds int) []any {
		return group(matcher, obj("type", "command", "command", line, "timeout", seconds))
	}
	return obj(
		"SessionStart", entry("", r.line(""), 10),
		"UserPromptSubmit", entry("", r.orStop(""), 10),
		"PreCompact", entry("", r.line(""), 10),
		"PreToolUse", entry("*", r.orStop(""), 10),
		"PostToolUse", entry("*", r.orStop(""), 20),
		"Stop", entry("", r.line(""), 20),
		"SubagentStop", entry("", r.line(""), 20),
	)
}

// setupFiles are the files for one tool in one place.
func setupFiles(name, program string, at scope) []hookFile {
	return hookSetups[name].files(runnerFor(name, program, at), at)
}

// hookPlaces are all files in which hooks of claimtag may be, whatever was
// there when they were written.
func hookPlaces(name string, at scope) []hookFile {
	s := hookSetups[name]
	if s.places == nil {
		s.places = s.files
	}
	return s.places(runnerFor(name, "claimtag", at), at)
}

func runnerFor(name, program string, at scope) runner {
	r := runner{agent: name, program: program, strict: at.user}
	if runtime.GOOS == "windows" {
		r.shell = hookSetups[name].windows
	}
	return r
}

// isHere says whether a tool is on this machine: one of its programs is on
// PATH, or it has left a folder in the home folder. Nothing in there is read.
func (s hookSetup) isHere(home string, lookup func(string) (string, error)) bool {
	for _, p := range s.programs {
		if _, err := lookup(p); err == nil {
			return true
		}
	}
	for _, f := range s.folders {
		if _, err := os.Stat(filepath.Join(home, filepath.FromSlash(f))); err == nil {
			return true
		}
	}
	return false
}

// ---- writing and taking out -------------------------------------------------

// part is claimtag's part of a file, for somebody who puts it in by hand.
func (f hookFile) part() string {
	doc := newObject()
	f.into(doc)
	out, _ := writeObject(doc, nil)
	return strings.TrimRight(string(out), "\n")
}

// into puts claimtag's part into the content of a file. It returns the events
// that got a hook, and those whose hook was out of date.
func (f hookFile) into(doc *object) (added, renewed []string, err error) {
	if f.beside != nil {
		for _, k := range f.beside.keys {
			if !doc.has(k) {
				doc.set(k, f.beside.get(k))
				if f.hooks == nil {
					added = append(added, k)
				}
			}
		}
	}
	note := func(had bool, what string) {
		if had {
			renewed = append(renewed, what)
		} else {
			added = append(added, what)
		}
	}
	switch hooks := f.hooks.(type) {
	case []any:
		list, err := doc.list(f.key)
		if err != nil {
			return nil, nil, err
		}
		next, had := renew(list, hooks)
		if !sameJSON(list, next) {
			doc.set(f.key, next)
			for _, h := range hooks {
				note(had, h.(*object).get("trigger").(string))
			}
		}
	case *object:
		target := doc
		if f.key != "" {
			if target, err = doc.sub(f.key); err != nil {
				return nil, nil, err
			}
		}
		for _, event := range slices.Clone(target.keys) {
			// An earlier version may have used other events.
			if list, ok := target.get(event).([]any); ok && !hooks.has(event) {
				if rest, had := renew(list, nil); had {
					renewed = append(renewed, event)
					if len(rest) == 0 {
						target.drop(event)
					} else {
						target.set(event, rest)
					}
				}
			}
		}
		for _, event := range hooks.keys {
			entries, isList := hooks.get(event).([]any)
			if !isList { // Antigravity: all hooks stand under claimtag's name
				inner := hookFile{key: event, hooks: hooks.get(event)}
				a, r, err := inner.into(target)
				if err != nil {
					return nil, nil, err
				}
				added, renewed = append(added, a...), append(renewed, r...)
				continue
			}
			list, err := target.list(event)
			if err != nil {
				return nil, nil, err
			}
			if next, had := renew(list, entries); !sameJSON(list, next) {
				target.set(event, next)
				note(had, event)
			}
		}
		if f.key != "" {
			doc.set(f.key, target)
		}
	}
	return added, renewed, nil
}

// outOf takes claimtag's part out of the content of a file. empty is set when
// nothing is left that somebody else put there.
func (f hookFile) outOf(doc *object) (gone []string, empty bool) {
	target := doc
	switch f.hooks.(type) {
	case nil: // goose: the file that only gives the plugin its name
		if doc.get("name") != f.beside.get("name") {
			return nil, false
		}
		return []string{"the plugin's name"}, true
	case []any:
		list, _ := doc.get(f.key).([]any)
		rest, had := renew(list, nil)
		if had {
			gone = append(gone, "claimtag's hooks")
			if doc.set(f.key, rest); len(rest) == 0 {
				doc.drop(f.key)
			}
		}
		empty = len(rest) == 0
	case *object:
		if f.key != "" {
			target, _ = doc.get(f.key).(*object)
		}
		if target == nil {
			return nil, false
		}
		gone = outOfLists(target)
		for _, name := range slices.Clone(target.keys) {
			// Antigravity: hooks stand in groups with a name.
			if g, ok := target.get(name).(*object); ok && f.key == "" && ours(g) {
				gone = append(gone, outOfLists(g)...)
				if !slices.ContainsFunc(g.keys, func(k string) bool { _, list := g.get(k).([]any); return list }) {
					target.drop(name)
				}
			}
		}
		empty = len(target.keys) == 0
		if empty && f.key != "" && len(gone) > 0 {
			doc.drop(f.key)
		}
	}
	for _, k := range doc.keys {
		if k != f.key && (f.beside == nil || !f.beside.has(k)) {
			return gone, false
		}
	}
	return gone, empty
}

// outOfLists takes claimtag's hooks out of the lists for each event.
func outOfLists(target *object) (gone []string) {
	for _, event := range slices.Clone(target.keys) {
		list, _ := target.get(event).([]any)
		rest, had := renew(list, nil)
		if !had {
			continue
		}
		gone = append(gone, event)
		if len(rest) == 0 {
			target.drop(event)
		} else {
			target.set(event, rest)
		}
	}
	return gone
}

// sharedIn names the events with a hook that starts claimtag together with
// something else: see shared.
func (f hookFile) sharedIn(doc *object) (events []string) {
	target := doc
	if inner, ok := doc.get(f.key).(*object); ok {
		target = inner
	}
	for _, k := range target.keys {
		if shared(target.get(k)) {
			events = append(events, k)
		}
	}
	return events
}

// open reads a file that claimtag is to change. A file that is not there is
// an empty object.
func (f hookFile) open() (doc *object, raw []byte, err error) {
	raw, err = os.ReadFile(f.path)
	if err != nil && !os.IsNotExist(err) {
		return nil, nil, err
	}
	doc, err = readObject(raw)
	return doc, raw, err
}

func (f hookFile) newChange(at scope) change {
	c := change{path: f.path, mode: 0o600, folder: f.folder}
	if !at.user {
		c.mode, c.within = 0o644, at.dir
	}
	return c
}

// programLine is the line of a plugin that names the program which it starts.
// Only a file of claimtag has it.
var programLine = regexp.MustCompile(`(?m)^const PROGRAM = ("(?:[^"\\\n]|\\.)*");?\r?$`)

// pluginProgram returns that program.
func pluginProgram(raw []byte) (program string, ours bool) {
	m := programLine.FindSubmatch(raw)
	if m == nil || !bytes.Contains(raw, []byte("claimtag")) {
		return "", false
	}
	return program, json.Unmarshal(m[1], &program) == nil
}

// pluginChange is what has to be done for a file that is claimtag's alone.
func (f hookFile) pluginChange(at scope) (c change, needed bool) {
	c = f.newChange(at)
	raw, err := os.ReadFile(f.path)
	c.was = &raw
	if os.IsNotExist(err) {
		err = nil
	}
	is := len(bytes.TrimSpace(raw)) > 0
	if err == nil && is && !f.isOurs(raw) {
		err = errors.New("a file of that name is there already, and it is not claimtag's. Take it away and run this command again")
	}
	if err == nil {
		c.content, err = f.whole()
	}
	switch {
	case err != nil:
		c.refused = fmt.Errorf("%s was left alone: %w", f.path, err)
	case !is && f.says != "":
		c.summary = []string{f.says}
	case !is:
		c.summary = []string{"new file: claimtag's plugin"}
	case bytes.Equal(raw, c.content):
		return c, false
	default:
		c.summary = []string{"bring claimtag's own plugin up to date"}
	}
	return c, true
}

// changes are what has to be written for the files.
func changesFor(files []hookFile, at scope) []change {
	var out []change
	for _, f := range files {
		if f.whole != nil {
			if c, needed := f.pluginChange(at); needed {
				out = append(out, c)
			}
			continue
		}
		c := f.newChange(at)
		doc, raw, err := f.open()
		c.was = &raw
		var added, renewed []string
		if err == nil {
			added, renewed, err = f.into(doc)
		}
		if err == nil && len(added)+len(renewed) == 0 {
			continue
		}
		if err == nil {
			c.content, err = writeObject(doc, raw)
		}
		if err != nil {
			c.refused = byHand(f.path, err, f.part())
			out = append(out, c)
			continue
		}
		switch {
		case len(raw) == 0 && f.hooks == nil:
			c.summary = []string{"new file: the plugin's name and version"}
		case len(raw) == 0:
			c.summary = []string{"new file: hooks for " + listed(added)}
		default:
			if len(added) > 0 {
				c.summary = append(c.summary, "add a claimtag hook for: "+strings.Join(added, ", "))
			}
			if len(renewed) > 0 {
				c.summary = append(c.summary, "bring claimtag's own hook up to date for: "+strings.Join(renewed, ", "))
			}
			if with := f.sharedIn(doc); len(with) > 0 {
				c.summary = append(c.summary, "Note: a hook for "+listed(with)+" starts claimtag together with something else. It stays as it is, so claimtag looks at such an event twice. Take it out of that hook by hand.")
			}
			c.summary = append(c.summary, "everything else in the file stays as it is")
		}
		out = append(out, c)
	}
	return out
}

// byHand says that a file was left alone, and what its owner can put into it.
func byHand(path string, err error, part string) error {
	return fmt.Errorf("%s was left alone: %w. claimtag changes only a file of plain JSON, without comments. Put this in by hand:\n\n%s\n", path, err, indented(strings.TrimRight(part, "\n"), "    "))
}

// removalsFor are the changes that take claimtag's hooks out again.
func removalsFor(files []hookFile, at scope) []change {
	var out []change
	for _, f := range files {
		c := f.newChange(at)
		if f.whole != nil {
			raw, err := os.ReadFile(f.path)
			if !f.isOurs(raw) && !cannotTell(err) {
				continue
			}
			c.was, c.gone, c.summary = &raw, true, []string{"delete this file: it is claimtag's plugin"}
			if err != nil {
				c.refused = fmt.Errorf("claimtag cannot see whether this file is its plugin: %w", err)
			} else if info, err := os.Lstat(f.path); err != nil || !info.Mode().IsRegular() {
				c.refused = fmt.Errorf("%s was left alone: it is a link. Delete it by hand", f.path)
			}
			out = append(out, c)
			continue
		}
		doc, raw, err := f.open()
		c.was = &raw
		if err != nil {
			if cannotTell(err) {
				c.refused = fmt.Errorf("claimtag cannot see whether its hooks are in this file: %w", err)
				out = append(out, c)
			} else if looksOurs(raw) {
				c.refused = fmt.Errorf("%s was left alone: %w. Take the hooks that start claimtag out by hand", f.path, err)
				out = append(out, c)
			}
			continue
		}
		gone, empty := f.outOf(doc)
		if with := f.sharedIn(doc); len(with) > 0 {
			out = append(out, change{path: f.path, refused: fmt.Errorf("%s: a hook for %s starts claimtag together with something else, and it was left alone. Take claimtag out of it by hand", f.path, listed(with))})
		}
		if len(gone) == 0 {
			continue
		}
		info, err := os.Lstat(f.path)
		if empty && err == nil && info.Mode().IsRegular() {
			c.gone, c.summary = true, []string{"delete this file: nothing else is in it"}
			out = append(out, c)
			continue
		}
		if c.content, err = writeObject(doc, raw); err != nil {
			c.refused = err
		}
		c.summary = []string{"take claimtag's hooks out: " + strings.Join(gone, ", "), "everything else in the file stays as it is"}
		out = append(out, c)
	}
	return out
}

// cannotTell says whether an error kept a file that is there from being read.
// A folder in its place, or a path that leads nowhere, holds no hooks.
func cannotTell(err error) bool {
	failed := new(fs.PathError)
	return errors.As(err, &failed) && !errors.Is(err, fs.ErrNotExist) &&
		!errors.Is(err, syscall.ENOTDIR) && !errors.Is(err, syscall.EISDIR) && !errors.Is(err, syscall.ELOOP)
}

// looksOurs is for a file that cannot be read as JSON.
func looksOurs(raw []byte) bool {
	text := string(raw)
	return strings.Contains(text, "claimtag") && strings.Contains(text, "hook")
}

func indented(text, by string) string {
	return by + strings.ReplaceAll(text, "\n", "\n"+by)
}

func listed(items []string) string {
	if len(items) < 2 {
		return strings.Join(items, "")
	}
	return strings.Join(items[:len(items)-1], ", ") + " and " + items[len(items)-1]
}

// startedBy finds claimtag's hooks in a file, and the program that they start.
func (f hookFile) startedBy() (program string, found bool) {
	if f.whole != nil {
		raw, _ := os.ReadFile(f.path)
		return pluginProgram(raw)
	}
	doc, _, err := f.open()
	if err != nil {
		return "", false
	}
	var walk func(v any)
	walk = func(v any) {
		switch t := v.(type) {
		case []any:
			for _, item := range t {
				walk(item)
			}
		case *object:
			if p, ok := programOf(t); ok {
				program, found = p, true
				return
			}
			for _, k := range t.keys {
				walk(t.values[k])
			}
		}
	}
	walk(doc)
	return program, found
}

// programOf returns what one of claimtag's own hooks starts.
func programOf(h *object) (string, bool) {
	if shared(h) {
		return "", false
	}
	_, exec := h.get("args").([]any)
	for _, k := range []string{"command", "exec", "bash"} {
		text, ok := h.get(k).(string)
		if !ok {
			continue
		}
		if exec {
			return text, ours(h)
		}
		before, _, ok := strings.Cut(text, " hook --agent ")
		if !ok || !strings.Contains(before, "claimtag") {
			continue
		}
		before = strings.TrimPrefix(before, "& ")
		if len(before) > 1 && before[0] == before[len(before)-1] && (before[0] == '\'' || before[0] == '"') {
			before = strings.ReplaceAll(strings.ReplaceAll(before[1:len(before)-1], `'\''`, "'"), "''", "'")
		}
		return before, true
	}
	return "", false
}

// stableProgram is the claimtag command by the name that stays the same when
// a new version is installed.
func stableProgram() (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	// A package manager puts a link on PATH and the program into a folder
	// that carries the version. The link is the name to keep.
	if found, err := exec.LookPath("claimtag"); err == nil && filepath.IsAbs(found) {
		a, errA := filepath.EvalSymlinks(found)
		b, errB := filepath.EvalSymlinks(self)
		if errA == nil && errB == nil && a == b {
			return found, nil
		}
	}
	return self, nil
}

// lasting reports a program that will be gone some day by itself. Hooks that
// name such a program would stop every prompt from then on. npx, "pnpm dlx",
// bunx, uvx and "pipx run" start a program from a store that they clean up,
// and one inside a project goes with the project. It also reports a program
// that hooks cannot name so that they are found again.
func lasting(program string) error {
	const install = "Install it for yourself first, for example with 'npm install -g claimtag' or 'pipx install claimtag', and run this command again"
	slashed := filepath.ToSlash(program)
	for _, store := range []string{"/_npx/", "/dlx/", "/dlx-", "/bunx-", "/archive-v0/", "/uv/archive-v", "/.cache/uv/", "/uv/cache/",
		"/.cache/pipx/", "/pipx/.cache/", "/Caches/pipx/", "/pipx/Cache/", "/b001/exe/"} {
		if strings.Contains(slashed, store) {
			return errors.New("this claimtag was started from a download folder that is emptied from time to time (" + program + "). " + install)
		}
	}
	home, _ := os.UserHomeDir() // what lies there directly is for all projects
	for _, of := range []struct{ packages, sign string }{{"/node_modules/", "package.json"}, {"/.venv/", ".venv"}} {
		at, _, inside := strings.Cut(slashed, of.packages)
		project := filepath.FromSlash(at)
		if _, err := os.Stat(filepath.Join(project, of.sign)); inside && err == nil && project != home && !strings.Contains(at+"/", "/global/") {
			return errors.New("this claimtag belongs to one project (" + program + ") and goes when its folder of packages is made anew. " + install)
		}
	}
	if !startsUs.MatchString(program + " hook --agent ") {
		return errors.New("this program is " + program + ", and claimtag knows its own hooks by a program called claimtag. It could not take them out again. Give the program that name and run this command again")
	}
	if !utf8.ValidString(program) {
		return fmt.Errorf("the path of this program is not written in UTF-8 (%q), so a settings file cannot hold it. Move claimtag to another folder and run this command again", program)
	}
	return nil
}
