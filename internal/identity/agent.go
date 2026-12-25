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
	"copilot":      "GitHub Copilot",
	"kiro":         "Kiro",
	"kiro-cli":     "Kiro",
	"windsurf":     "Windsurf",
	"devin":        "Devin",
	"aider":        "aider",
	"goose":        "goose",
	"opencode":     "opencode",
	"cline":        "Cline",
	"amp":          "Amp",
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
	"/node_modules/opencode-ai/":   "opencode",
	"/saoudrizwan.claude-dev-":     "Cline",
	"/anthropic.claude-code-":      "Claude Code",
	"/github.copilot-chat-":        "GitHub Copilot",
	"/kiro.kiro-agent-":            "Kiro",
	"/augment.vscode-augment-":     "Augment",
	"/continue.continue-":          "Continue",
	"/rooveterinaryinc.roo-cline-": "Roo Code",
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
		name, argv := hints(pr.PID)
		if t := agentOf(pr.Exe, name, argv); t != "" {
			return t
		}
	}
	return ""
}
