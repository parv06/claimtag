package main

import (
	"path/filepath"
	"runtime"
)

// installer holds what a person is told about one AI tool.
type installer struct {
	title string
	how   string // how it is set up for one project
	// steps are things only the owner can do. userSteps are for a set-up in
	// the owner's own settings.
	steps, userSteps func(repo string) []string
	notes, userNotes []string
}

func lines(l ...string) func(string) []string { return func(string) []string { return l } }

// onlyWarned is for the tools that let no hook change what a tool printed.
const onlyWarned = "tool output cannot be changed: when it holds a secret, the model has it already. claimtag tells the model not to repeat it and writes the secret's name into the log."

// What a plugin cannot do, in the words for a set-up in a project and in the
// owner's own settings.
const (
	pictures   = "claimtag does not look into pictures, PDF files and other files that are no text."
	ampLimits  = "a plugin cannot change what you typed: a prompt with a secret is stopped before the model works on it. Whether Amp's servers have the message by then is not written on Amp's pages. It stays in the thread, so edit it or start a new one."
	ampServer  = "tools that run on Amp's servers ask no plugin: MCP servers that are connected in Amp's settings, code_exec, skill, read_thread and a few more. MCP servers in your settings file on this machine do."
	clineWhere = "Cline loads plugins in its CLI, its SDK and Kanban. The extensions for VS Code and JetBrains IDEs load none: for those give Cline the address of a gate (docs/GATE.md)."
	clineTime  = "Cline gives a plugin three seconds and then carries on without it, so claimtag gives up before that and refuses. A secret in Cline's instructions, for example from a rules file, stops the request: no plugin can change them."
	clineOpen  = "a window of Cline that is open now goes on without the plugin. Type /clear in it, or start Cline again."
)

var installers = map[string]installer{
	"claude-code": {
		title: "Claude Code",
		how:   "plugin with hooks and an MCP server, plus permission rules",
		steps: func(repo string) []string {
			return []string{
				"Try it for one session:   claude --plugin-dir " + filepath.Join(repo, "plugins", "claude-code"),
				"Or install it:            claude plugin marketplace add " + repo + "   then   claude plugin install claimtag@claimtag",
				"Check that it loaded:     /hooks and /mcp inside Claude Code; the first message of a session says that claimtag has joined",
				"Or do without the plugin: claimtag agents install claude-code --user puts the hooks into your own settings",
			}
		},
		notes: []string{
			"a plugin cannot carry permission rules, so the rules below go into a settings file.",
			"the rules stop reads the hook never sees: a file brought in as editor context, or a path pasted into a prompt. (A prompt that names a protected path with @ is stopped by the hook as well.)",
			"the plugin's hooks stop the prompt or the tool call when the claimtag command is missing, crashes or runs out of time. That needs Claude Code 2.1.332 or newer. If it ever locks you out: put the claimtag command back on PATH, or run 'claude plugin disable claimtag'.",
			"a plugin cannot mask the output of a command that failed; it ends the turn before such output is sent. Hooks for the whole machine can: 'claimtag agents install claude-code --system'.",
			"the plugin's module takes secrets out of requests about which Claude Code asks no hook, such as those of /rename and /btw. Where an administrator has settings for this machine, or with a Team or Enterprise login, Claude Code asks only the module that --system sets up.",
		},
		userNotes: []string{
			"these hooks, and the module that goes with them, do what the plugin does. What only the plugin brings is the MCP server, with which Claude can ask for a mask by name.",
			"the module takes secrets out of requests about which Claude Code asks no hook, such as those of /rename and /btw. Where an administrator has settings for this machine, or with a Team or Enterprise login, Claude Code asks only the module that --system sets up.",
			"they cannot mask the output of a command that failed; they end the turn before such output is sent. Hooks for the whole machine can: 'claimtag agents install claude-code --system'.",
		},
	},
	"codex": {
		title: "Codex",
		how:   "plugin with hooks and an MCP server",
		steps: func(repo string) []string {
			return []string{
				"Add the marketplace:      codex plugin marketplace add " + repo,
				"Install \"claimtag\" from it in the Codex app",
				"Approve its hooks:        /hooks in the Codex CLI (Codex runs no plugin hook before you reviewed it, and an editor does not ask)",
				"Switch off its recaps:    auto_recap = false under [tui] in ~/.codex/config.toml, so that a prompt that claimtag stopped does not go out in one",
				"Or do without the plugin: claimtag agents install codex --user puts the hooks into your own settings",
			}
		},
		userSteps: lines("Approve the hooks with /hooks in the Codex CLI, also when you use Codex in an editor only. Codex skips them until you did, and again after every change to them."),
		notes: []string{
			"Codex has no file-read tool of its own: files are read through shell commands, which the hook checks on a best-effort basis.",
			"Codex cannot rewrite tool output. When output holds a secret, the hook replaces the whole result with a message that carries the masked output.",
			"when the claimtag command is missing or fails, the prompt or the tool call is stopped. When it runs out of time, Codex carries on.",
		},
		userNotes: []string{
			"Codex has no file-read tool of its own: files are read through shell commands, which the hook checks on a best-effort basis.",
			"take the claimtag plugin out of Codex when you use these hooks: Codex runs both otherwise.",
		},
	},
	"copilot": {
		title: "GitHub Copilot",
		how:   "a hook file in the project, for the CLI, VS Code and the cloud agent",
		notes: []string{
			"no hook can stop a prompt in Copilot. A secret in a prompt is replaced by its mask before the model gets it.",
			"Copilot treats a hook that fails to start as a refusal, so every tool call is denied on a machine where the claimtag command is missing.",
			"a hook that runs out of time is skipped: Copilot then carries on with the tool call.",
			"the cloud agent runs on a machine without your vault: only values with a known format are found there, and only if claimtag is installed on it.",
		},
		userNotes: []string{"no hook can stop a prompt in Copilot. A secret in a prompt is replaced by its mask before the model gets it."},
	},
	"grok-build": {
		title: "Grok Build (formerly Cursor)",
		how:   "hooks in .cursor/hooks.json, for the Agents Window and the Terminal UI",
		notes: []string{
			"only the output of MCP tools can be changed. Other output that holds a secret has reached the model already: claimtag tells the model not to repeat it and writes the secret's name into the log.",
			"in a project the hooks do not fail closed: if the claimtag command is missing, crashes or runs out of time, the tool carries on. Hooks in your own settings do ('claimtag agents install grok-build --user').",
			"the Terminal UI runs a project's hooks only after you trusted the folder (/hooks-trust).",
		},
		userNotes: []string{
			"only the output of MCP tools can be changed. Other output that holds a secret has reached the model already: claimtag tells the model not to repeat it and writes the secret's name into the log.",
		},
	},
	"gemini-cli": {
		title: "Gemini CLI",
		how:   "hooks in .gemini/settings.json",
		notes: []string{
			"the Gemini CLI pages say that Antigravity CLI took its place in June 2026. That tool has an adapter of its own: 'claimtag agents install antigravity'.",
			"a tool result cannot be edited, only replaced: when output holds a secret, the model gets a message that carries the masked output.",
			"Gemini CLI asks before it runs a project hook it has not seen.",
			marksSessions,
			inAnEditor,
			"in a project the hooks do not fail closed: if the claimtag command is missing, crashes or runs out of time, Gemini CLI carries on. Hooks in your own settings do ('claimtag agents install gemini-cli --user').",
		},
		userNotes: []string{"a tool result cannot be edited, only replaced: when output holds a secret, the model gets a message that carries the masked output.", marksSessions, inAnEditor},
	},
	"windsurf": {
		title: "Windsurf and Devin",
		how:   "hooks in .devin/hooks.v1.json",
		notes: []string{
			onlyWarned,
			"hooks do not load in a workspace that you did not trust.",
			"if the claimtag command is missing, crashes or runs out of time, the tool carries on. Hooks in your own settings stop the action when claimtag is missing ('claimtag agents install windsurf --user').",
		},
		userNotes: []string{onlyWarned},
	},
	"kiro": {
		title: "Kiro",
		how:   "a hook file in .kiro/hooks",
		notes: []string{
			onlyWarned,
			"where the claimtag command is missing, the Kiro editor stops prompts and tool calls, and the Kiro CLI shows a warning and carries on. Hooks in your own settings stop them there too ('claimtag agents install kiro --user').",
		},
		userNotes: []string{onlyWarned, "hooks in the home folder are read by the Kiro CLI (V3). In the Kiro editor set up each project: 'claimtag agents install kiro'."},
	},
	"antigravity": {
		title: "Antigravity",
		how:   "hooks in .agents/hooks.json, for the app, the editor and the CLI",
		notes: []string{
			"a workspace's hooks run only after you trusted its folders.",
			"Antigravity carries on whenever a hook fails. Hooks in your own settings stop the action when claimtag is missing ('claimtag agents install antigravity --user').",
		},
	},
	"qwen-code": {
		title: "Qwen Code",
		how:   "hooks in .qwen/settings.json",
		notes: []string{
			"Qwen Code asks before it runs a project's hooks for the first time.",
			"in a project the hooks do not fail closed. Hooks in your own settings do ('claimtag agents install qwen-code --user').",
		},
	},
	"droid": {
		title: "Droid (Factory)",
		how:   "hooks in .factory/hooks.json",
		notes: []string{
			onlyWarned,
			"in a project the hooks do not fail closed. Hooks in your own settings do ('claimtag agents install droid --user').",
		},
		userNotes: []string{onlyWarned},
	},
	"goose": {
		title: "goose",
		how:   "a plugin in .agents/plugins/claimtag",
		notes: []string{
			"only a tool call can be stopped. goose lets no hook stop or change a prompt or an output: claimtag writes into the log which secret went to the model.",
			"for prompts and output give goose the address of a gate (docs/GATE.md).",
			"in a project the hooks do not fail closed. Hooks in your own settings do ('claimtag agents install goose --user').",
		},
		userNotes: []string{
			"only a tool call can be stopped. goose lets no hook stop or change a prompt or an output: claimtag writes into the log which secret went to the model.",
			"for prompts and output give goose the address of a gate (docs/GATE.md).",
		},
	},
	"crush": {
		title: "Crush",
		how:   "hooks in crush.json",
		notes: []string{
			"Crush shows no hook what you type. For prompts give Crush the address of a gate (docs/GATE.md).",
			"Crush reads crush.json beside a crushrc and joins the two. The older file is used because only there a hook can be told to stop a tool call when it fails.",
			"in a project the hooks do not fail closed. Hooks in your own settings do ('claimtag agents install crush --user').",
		},
		userNotes: []string{
			"Crush shows no hook what you type. For prompts give Crush the address of a gate (docs/GATE.md).",
			"Crush reads crush.json beside a crushrc and joins the two. The older file is used because only there a hook can be told to stop a tool call when it fails.",
		},
	},
	"auggie": {
		title: "Auggie (Augment Code)",
		how:   "hooks in .augment/settings.json",
		notes: []string{
			"only a tool call can be stopped. Auggie waits for no hook on a prompt, and lets none change an output: claimtag writes into the log which secret went to the model.",
			"Auggie carries on when a hook crashes or runs out of time. Hooks in your own settings stop a tool call when claimtag is missing ('claimtag agents install auggie --user').",
		},
		userNotes: []string{
			"only a tool call can be stopped. Auggie waits for no hook on a prompt, and lets none change an output: claimtag writes into the log which secret went to the model.",
			"the Augment plugins for VS Code and JetBrains IDEs read these settings too.",
		},
	},
	"opencode": {
		title: "OpenCode",
		how:   "a plugin in .opencode/plugins, for versions 1 and 2",
		notes: []string{
			pictures,
			"OpenCode 1 loads the plugin when it starts. Stop the one that is running, 'opencode serve' too: a new session in it is not enough.",
			"in a project the plugin does not fail closed: if the claimtag command is missing, crashes or runs out of time, OpenCode carries on. A plugin in your own settings does ('claimtag agents install opencode --user').",
		},
		userNotes: []string{
			pictures,
			"OpenCode 1 loads the plugin when it starts. Stop the one that is running, 'opencode serve' too: a new session in it is not enough.",
			"in OpenCode 2 a project can switch plugins off in its own opencode.json, and OPENCODE_PURE=1 or --pure starts OpenCode without any. 'claimtag doctor', run in the project, tells you.",
		},
	},
	"kilo": {
		title: "Kilo Code",
		how:   "a plugin in .kilo/plugin, for the CLI and the VS Code extension",
		notes: []string{
			pictures,
			"Kilo Code loads the plugin when it starts. Stop the one that is running, 'kilo serve' too, and restart VS Code: a new session in it is not enough.",
			"in a project the plugin does not fail closed: if the claimtag command is missing, crashes or runs out of time, Kilo Code carries on. A plugin in your own settings does ('claimtag agents install kilo --user').",
		},
		userNotes: []string{
			pictures,
			"Kilo Code loads the plugin when it starts. Stop the one that is running, 'kilo serve' too, and restart VS Code: a new session in it is not enough.",
			"with KILO_PURE=1 or --pure Kilo Code starts without any plugin.",
		},
	},
	"amp": {
		title: "Amp",
		how:   "a plugin in .amp/plugins",
		notes: []string{
			ampLimits, ampServer,
			"in a project the plugin does not fail closed: if the claimtag command is missing, crashes or runs out of time, Amp carries on. A plugin in your own settings does ('claimtag agents install amp --user').",
		},
		userNotes: []string{
			ampLimits, ampServer,
			"a project can put a plugin of its own in the place of this one, under the same name. 'claimtag doctor', run in the project, tells you.",
			"in a thread that Amp runs on another machine (an orb) this plugin is not there.",
		},
	},
	"cline": {
		title: "Cline",
		how:   "a plugin in .cline/plugins, for the CLI, the SDK and Kanban",
		notes: []string{
			clineWhere, clineTime, clineOpen,
			"when a conversation gets too long, Cline has the model write a summary of it and shows that request to no plugin. So a request is stopped when the conversation holds a secret, until you choose Truncation for the compaction in Cline's settings. A plugin in your own settings comes with that choice.",
			"'cline --worktree' works in a copy of what is committed, so commit the plugin file.",
			"in a project the plugin does not fail closed: if the claimtag command is missing, crashes or runs out of time, Cline carries on. A plugin in your own settings does ('claimtag agents install cline --user').",
		},
		userNotes: []string{clineWhere, clineTime, clineOpen},
	},
	"trae": {
		title: "Trae",
		how:   "hooks in .trae/hooks.json",
		notes: []string{
			onlyWarned,
			"Trae may run commands in a sandbox of its own, where the vault may be out of reach. Known formats and protected folders are checked without it.",
			"in a project the hooks do not fail closed. Hooks in your own settings stop the action when claimtag is missing ('claimtag agents install trae --user').",
		},
		userNotes: []string{onlyWarned},
	},
}

// closing says of each tool what stops when claimtag cannot do its work, for
// hooks in the owner's own settings.
var closing = map[string]struct {
	stops string // "" for a tool that has no way to say so
	slow  bool   // a hook that runs out of time counts too
	shell bool   // done by the command line, which was made for sh
}{
	"claude-code": {"the prompt or the tool call", true, false},
	"codex":       {"the prompt or the tool call", false, true},
	"copilot":     {"the tool call", false, false},
	"grok-build":  {"the prompt, the tool call or the reading of a file", true, false},
	"gemini-cli":  {"the prompt or the tool call", false, true},
	"windsurf":    {"the prompt or the tool call", false, true},
	"kiro":        {"the prompt or the tool call", false, true},
	"antigravity": {"the turn or the tool call", false, true},
	"qwen-code":   {"the prompt or the tool call", true, false},
	"droid":       {"the prompt or the tool call", true, false},
	"goose":       {"the tool call", true, false},
	"crush":       {"the tool call", true, false},
	"auggie":      {"the tool call", false, true},
	"trae":        {"the prompt or the tool call", false, true},
	"opencode":    {"the prompt, the tool call or the request", true, false},
	"kilo":        {"the prompt, the tool call or the request", true, false},
	"amp":         {"the prompt or the tool call", true, false},
	"cline":       {"the tool call or the request", true, false},
}

// whenGone says what a tool does when claimtag cannot do its work.
func whenGone(name string, user bool) string {
	title, c := installers[name].title, closing[name]
	what := "is missing or fails"
	if c.slow {
		what = "is missing, fails or runs out of time"
	}
	switch {
	case !user && name == "copilot":
		return "Where claimtag is missing or fails, Copilot refuses the tool call. When it runs out of time, Copilot carries on."
	case !user && name == "kiro":
		return "Where claimtag is missing or fails, the Kiro editor stops the action, and the Kiro CLI carries on."
	case !user:
		return "Where claimtag is missing or fails, " + title + " carries on."
	case c.shell && runtime.GOOS == "windows" && name != "antigravity":
		return "On Windows " + title + " carries on when claimtag is missing or fails."
	}
	text := "When claimtag " + what + ", " + c.stops + " is stopped."
	if !c.slow {
		text += " When it runs out of time, " + title + " carries on."
	}
	return text
}
