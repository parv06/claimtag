package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// The tools below are set up per project, with a hook file inside the
// project folder. Formats follow each tool's official page as read on
// 25 December 2026; docs/INTEGRATIONS.md lists what was not verified.

// ownFile is a change that writes a file claimtag owns as a whole, inside
// the project folder.
func ownFile(project, path string, doc any, what string) ([]change, error) {
	content, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	content = append(content, '\n')
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, content) {
		return nil, nil
	}
	return []change{{path: path, summary: []string{what}, content: content, mode: 0o644, within: project}}, nil
}

// hasClaimtag reports whether a list of hook entries already calls claimtag.
func hasClaimtag(list []any) bool {
	raw, _ := json.Marshal(list)
	return bytes.Contains(raw, []byte("claimtag hook")) || bytes.Contains(raw, []byte("claimtag")) && bytes.Contains(raw, []byte("hook --agent"))
}

// mergeHooks adds one entry per event to the hooks object of a shared
// config file inside the project folder, unless the event already has a
// claimtag entry.
func mergeHooks(project, path string, hooksKey string, entries map[string]any, extra map[string]any) ([]change, error) {
	var added []string
	content, err := mergeJSON(path, func(doc map[string]any) (bool, error) {
		target := doc
		if hooksKey != "" {
			section, ok := doc[hooksKey].(map[string]any)
			if !ok {
				if doc[hooksKey] != nil {
					return false, fmt.Errorf("%q in %s is not an object", hooksKey, path)
				}
				section = map[string]any{}
			}
			target = section
		}
		for event, entry := range entries {
			list, ok := target[event].([]any)
			if !ok && target[event] != nil {
				return false, fmt.Errorf("%q in %s is not a list", event, path)
			}
			if hasClaimtag(list) {
				continue
			}
			target[event] = append(list, entry)
			added = append(added, event)
		}
		if len(added) == 0 {
			return false, nil
		}
		if hooksKey != "" {
			doc[hooksKey] = target
		}
		for k, v := range extra {
			if _, has := doc[k]; !has {
				doc[k] = v
			}
		}
		return true, nil
	})
	if err != nil || content == nil {
		return nil, err
	}
	summary := []string{"add a claimtag hook for: " + strings.Join(sortedCopy(added), ", "),
		"everything else in the file is kept; keys are written in alphabetical order"}
	return []change{{path: path, summary: summary, content: content, mode: 0o644, within: project}}, nil
}

func sortedCopy(in []string) []string {
	out := append([]string(nil), in...)
	for i := range out {
		for j := i + 1; j < len(out); j++ {
			if out[j] < out[i] {
				out[i], out[j] = out[j], out[i]
			}
		}
	}
	return out
}

func init() {
	// ---- GitHub Copilot: .github/hooks/claimtag.json
	installers["copilot"] = installer{
		title: "GitHub Copilot (CLI and cloud agent): a hook file in the project",
		notes: []string{
			"Copilot's events do not carry their own name, so each hook passes it with --event.",
			"a command hook cannot stop or change a prompt in Copilot: prompts are not checked.",
			"Copilot treats a hook that fails to start as a refusal, so every tool call is denied on a machine where the claimtag command is missing.",
			"a hook that runs out of time is skipped: Copilot then carries on with the tool call.",
		},
		changes: func(opts installOpts) ([]change, error) {
			entry := func(event string, sec int) []any {
				cmd := "claimtag hook --agent copilot --event " + event
				// Copilot runs "bash" on Linux and macOS and "powershell" on Windows.
				return []any{map[string]any{"type": "command", "bash": cmd, "powershell": cmd, "timeoutSec": sec}}
			}
			doc := map[string]any{"version": 1, "hooks": map[string]any{
				"sessionStart": entry("sessionStart", 10),
				"preToolUse":   entry("preToolUse", 10),
				"postToolUse":  entry("postToolUse", 20),
			}}
			return ownFile(opts.project, filepath.Join(opts.project, ".github", "hooks", "claimtag.json"), doc, "new file: hooks for sessionStart, preToolUse and postToolUse")
		},
	}

	// ---- Grok Build: .cursor/hooks.json (shared with the user's own hooks)
	installers["grok-build"] = installer{
		title: "Grok Build (formerly Cursor), Agents Window: hooks in .cursor/hooks.json",
		notes: []string{
			"only the output of MCP tools can be replaced. For a shell command the hook can only tell the model not to repeat a secret it has already seen.",
			"hooks do not fail closed: if the claimtag command is missing, crashes or runs out of time, the tool carries on.",
			"Grok Build has a failClosed setting for each hook. It is not set here: the hook prints nothing when it has no objection, and whether Grok Build would count that as a failure was not tried.",
		},
		changes: func(opts installOpts) ([]change, error) {
			cmd := func(sec int) map[string]any {
				return map[string]any{"command": "claimtag hook --agent grok-build", "timeout": sec}
			}
			write := cmd(10)
			write["matcher"] = "Write"
			return mergeHooks(opts.project, filepath.Join(opts.project, ".cursor", "hooks.json"), "hooks", map[string]any{
				"sessionStart":         cmd(10),
				"beforeSubmitPrompt":   cmd(10),
				"beforeShellExecution": cmd(10),
				"beforeReadFile":       cmd(10),
				"beforeTabFileRead":    cmd(10),
				"beforeMCPExecution":   cmd(10),
				"preToolUse":           write,
				"postToolUse":          cmd(20),
			}, map[string]any{"version": 1})
		},
	}

	// ---- Gemini CLI: .gemini/settings.json
	installers["gemini-cli"] = installer{
		title: "Gemini CLI: hooks in .gemini/settings.json",
		notes: []string{
			"the Gemini CLI pages carry a notice that the tool was replaced by Antigravity CLI in June 2026. This adapter follows the Gemini CLI format and was not tried with the newer tool.",
			"a tool result cannot be edited, only replaced: when output holds a secret, the model gets a message that carries the masked output.",
			"Gemini CLI asks before it runs a project hook it has not seen.",
			"if the claimtag command is missing, crashes or runs out of time, Gemini CLI carries on; it has no setting for that.",
		},
		changes: func(opts installOpts) ([]change, error) {
			group := func(matcher string, ms int) map[string]any {
				g := map[string]any{"hooks": []any{map[string]any{"name": "claimtag", "type": "command", "command": "claimtag hook --agent gemini-cli", "timeout": ms}}}
				if matcher != "" {
					g["matcher"] = matcher
				}
				return g
			}
			return mergeHooks(opts.project, filepath.Join(opts.project, ".gemini", "settings.json"), "hooks", map[string]any{
				"SessionStart": group("", 10000),
				"BeforeAgent":  group("", 10000),
				"BeforeTool":   group(".*", 10000),
				"AfterTool":    group(".*", 20000),
				"BeforeModel":  group("", 20000),
			}, nil)
		},
	}

	// ---- Windsurf: its hooks page now leads to the Devin format
	installers["windsurf"] = installer{
		title: "Windsurf: hooks in .devin/hooks.v1.json",
		notes: []string{
			"the Windsurf hooks page now redirects to the Devin documentation, and this adapter follows the format written there. It was not tried with a Windsurf build.",
			"tool output cannot be replaced: the hook can only tell the model not to repeat a secret it has already seen.",
			"hooks do not load in an untrusted workspace.",
			"if the claimtag command is missing, crashes or runs out of time, the tool carries on.",
		},
		changes: func(opts installOpts) ([]change, error) {
			group := func(matcher string, sec int) map[string]any {
				g := map[string]any{"hooks": []any{map[string]any{"type": "command", "command": "claimtag hook --agent windsurf", "timeout": sec}}}
				if matcher != "" {
					g["matcher"] = matcher
				}
				return g
			}
			return mergeHooks(opts.project, filepath.Join(opts.project, ".devin", "hooks.v1.json"), "", map[string]any{
				"SessionStart":     group("", 10),
				"UserPromptSubmit": group("", 10),
				"PreToolUse":       group("", 10),
				"PostToolUse":      group("", 20),
			}, nil)
		},
	}

	// ---- Kiro: .kiro/hooks/claimtag.json
	installers["kiro"] = installer{
		title: "Kiro: a hook file in .kiro/hooks",
		notes: []string{
			"Kiro reads a refusal from the hook's exit status, so a hook that cannot start may stop tool calls on a machine where the claimtag command is missing.",
			"tool output cannot be replaced: the hook can only tell the model not to repeat a secret it has already seen.",
			"the name of Kiro's prompt trigger was not confirmed on its pages; the file uses UserPromptSubmit.",
		},
		changes: func(opts installOpts) ([]change, error) {
			h := func(name, trigger, event string, sec int) map[string]any {
				return map[string]any{"name": name, "trigger": trigger, "enabled": true, "timeout": sec,
					"action": map[string]any{"type": "command", "command": "claimtag hook --agent kiro --event " + event}}
			}
			doc := map[string]any{"version": "v1", "hooks": []any{
				h("claimtag-session", "SessionStart", "SessionStart", 10),
				h("claimtag-prompt", "UserPromptSubmit", "UserPromptSubmit", 10),
				h("claimtag-before-tool", "PreToolUse", "PreToolUse", 10),
				h("claimtag-after-tool", "PostToolUse", "PostToolUse", 20),
			}}
			return ownFile(opts.project, filepath.Join(opts.project, ".kiro", "hooks", "claimtag.json"), doc, "new file: hooks for SessionStart, UserPromptSubmit, PreToolUse and PostToolUse")
		},
	}
}
