package identity

import (
	"path"
	"strings"
)

// aiTools maps the name a program runs under to the AI tool it is. The list
// is best effort: it names the tools claimtag has an adapter for and a few
// more that run commands for a model.
var aiTools = map[string]string{
	"claude":       "Claude Code",
	"codex":        "Codex",
	"cursor":       "Cursor",
	"cursor-agent": "Cursor",
	"grok":         "Grok Build",
	"gemini":       "Gemini CLI",
	"antigravity":  "Antigravity",
	"agy":          "Antigravity",
	"copilot":      "GitHub Copilot",
	"kiro":         "Kiro",
	"kiro-cli":     "Kiro",
	"windsurf":     "Windsurf",
	"devin":        "Devin",
	"aider":        "aider",
	"goose":        "goose",
	"opencode":     "OpenCode",
	"cline":        "Cline",
	"amp":          "Amp",
	"qwen":         "Qwen Code",
	"droid":        "Droid",
	"crush":        "Crush",
	"auggie":       "Auggie",
	"trae":         "Trae",
	"trae-cli":     "Trae",
	"kilo":         "Kilo Code",
	"kilocode":     "Kilo Code",
}

// aiToolPaths are parts of a path that give a tool away when its program
// file has another name: a version number, or the runtime it is written for.
var aiToolPaths = map[string]string{
	"/claude/versions/":            "Claude Code",
	"/@anthropic-ai/claude-code/":  "Claude Code",
	"/@openai/codex/":              "Codex",
	"/@google/gemini-cli/":         "Gemini CLI",
	"/@github/copilot/":            "GitHub Copilot",
	"/@sourcegraph/amp/":           "Amp",
	"/cursor-agent/":               "Cursor",
	"/.cursor-server/":             "Cursor",
	"/.windsurf-server/":           "Windsurf",
	"/@block/goose/":               "goose",
	"/site-packages/aider/":        "aider",
	"/node_modules/opencode-ai/":   "OpenCode",
	"/@qwen-code/qwen-code/":       "Qwen Code",
	"/node_modules/droid/":         "Droid",
	"/@charmland/crush/":           "Crush",
	"/@augmentcode/auggie/":        "Auggie",
	"/@kilocode/cli/":              "Kilo Code",
	"/kilocode.kilo-code-":         "Kilo Code",
	"/node_modules/cline/":         "Cline",
	"/saoudrizwan.claude-dev-":     "Cline",
	"/anthropic.claude-code-":      "Claude Code",
	"/github.copilot-chat-":        "GitHub Copilot",
	"/kiro.kiro-agent-":            "Kiro",
	"/augment.vscode-augment-":     "Augment",
	"/continue.continue-":          "Continue",
	"/rooveterinaryinc.roo-cline-": "Roo Code",
}

// Unidentified stands in for the tool's name when a process could not be
// looked at: the system did not say in time how it was started. Whoever
// asks treats such a process like an AI tool, because a program that can
// make itself unreadable would otherwise pass as an ordinary one.
const Unidentified = "an unidentifiable program"

// isRuntime says whether a program file is a runtime that runs scripts:
// then the tool is named by the script, which only the command line holds.
func isRuntime(exe string) bool {
	return runtimes[strings.TrimRight(baseName(exe), "0123456789.")]
}

// agentOf says which AI tool a process is, or "". exe is its program file,
// name the short name the system shows for it, argv its first arguments; any
// of them may be missing.
func agentOf(exe, name string, argv []string) string {
	clean := func(s string) string { return strings.ToLower(strings.ReplaceAll(s, "\\", "/")) }
	base := func(s string) string {
		b := path.Base(clean(s))
		for _, ext := range []string{".exe", ".js", ".mjs", ".cjs", ".py"} {
			b = strings.TrimSuffix(b, ext)
		}
		return b
	}
	if t := aiTools[strings.ToLower(strings.TrimSpace(name))]; t != "" {
		return t
	}
	if len(argv) > 2 {
		argv = argv[:2] // the program and, for a script, the script; never the rest
	}
	// The second argument names the program only when the first is a
	// runtime that runs scripts. "vim claude" edits a file.
	if len(argv) == 2 && !runtimes[strings.TrimRight(base(argv[0]), "0123456789.")] {
		if t := byPath(clean(argv[1])); t != "" {
			return t
		}
		argv = argv[:1]
	}
	for _, s := range append([]string{exe}, argv...) {
		if s == "" {
			continue
		}
		if t := aiTools[base(s)]; t != "" {
			return t
		}
		if t := byPath(clean(s)); t != "" {
			return t
		}
	}
	return ""
}

// baseName is a program file's name the way the lists above are keyed.
func baseName(exe string) string {
	return strings.ToLower(path.Base(strings.ReplaceAll(strings.TrimSuffix(exe, " (deleted)"), "\\", "/")))
}

// runtimes are programs that run a script given as their first argument.
var runtimes = map[string]bool{"node": true, "nodejs": true, "bun": true, "deno": true, "python": true, "pypy": true, "ruby": true, "tsx": true}

func byPath(cleaned string) string {
	for part, t := range aiToolPaths {
		if strings.Contains(cleaned, part) {
			return t
		}
	}
	return ""
}

// AITool says which AI tool the caller is or was started by, or "".
//
// It looks at the caller and at every program above it. Like Peer.Parents it
// is best effort: a program can detach from whoever started it, and then
// nothing here finds the tool. It is a second line, never the only one.
func AITool(p Peer) string {
	for _, pr := range append([]Proc{{PID: p.PID, Exe: p.Exe}}, p.Parents...) {
		name, argv, ok := hints(pr.PID, pr.Exe)
		if t := agentOf(pr.Exe, name, argv); t != "" {
			return t
		}
		if !ok {
			return Unidentified
		}
	}
	return ""
}
