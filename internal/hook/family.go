package hook

import (
	"regexp"
	"sort"
	"strings"
)

// Many AI tools took over the form of Claude Code's hooks: one JSON object per
// event on standard input, and a JSON object as the answer. What differs is how
// the fields are spelled, what an answer looks like, and what a hook may change
// at all. A dialect says that for one tool; everything else is shared.
//
// Each dialect follows the tool's official page as read on 27 December 2026.
// None of these tools was run: docs/INTEGRATIONS.md says what stays unknown.
type dialect struct {
	name string
	// events says what the events are, by their names in the tool's hook file.
	events map[string]Kind
	// files are those that the tool puts into the conversation by itself.
	files func(home string) Files
	// output picks out of an event what the model will read. Without it, the
	// first field that is known to carry an output is taken.
	output func(m map[string]any) any
	// deny, stop, note and masked write the answers: a refused call, a
	// stopped prompt, the note at the start of a session, a changed output.
	deny, stop func(reason string) Answer
	note       func(text string) Answer
	masked     func(ev Event, d Decision) Answer
	// warn says that a secret has reached the model, for a tool that lets
	// no hook change an output. Nil means that a hook cannot say anything.
	warn func(text string) Answer
	// deaf is set for a tool that does not listen to a hook about a prompt.
	deaf bool
	// nothing is the answer that changes nothing, for a tool that takes an
	// empty one for a hook that failed.
	nothing string
	// batch answers for a group of calls: see qwenBatch.
	batch func(m map[string]any, ev *Event)
	ended func(ev Event, d Decision) Answer
}

// The names under which the tools give the same thing. The first one that an
// event has is taken.
var (
	eventFields  = []string{"hook_event_name", "hookEventName", "event"}
	folderFields = []string{"cwd", "working_dir", "workspaceRoot"}
	rootFields   = []string{"workspacePaths", "workspace_roots", "workspaceRoots"}
	toolFields   = []string{"tool_name", "toolName"}
	inputFields  = []string{"tool_input", "toolInput"}
	outputFields = []string{"tool_response", "toolResponse", "tool_output", "toolOutput", "toolResult", "result", "tool_error"}
	promptFields = []string{"prompt", "user_prompt", "userPrompt", "lastUserInput", "message"}
)

// field returns the first of the named fields that is there.
func field(m map[string]any, names []string) any {
	for _, name := range names {
		if v := m[name]; v != nil && v != "" {
			return v
		}
	}
	return nil
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func textField(m map[string]any, names []string) string {
	for _, name := range names {
		if s := str(m, name); s != "" {
			return s
		}
	}
	return ""
}

func (t dialect) parse(raw []byte, hint Hint) (Event, error) {
	var m map[string]any
	if err := decode(raw, &m); err != nil {
		return Event{}, err
	}
	return t.parseMap(m, hint)
}

func (t dialect) parseMap(m map[string]any, hint Hint) (Event, error) {
	ev := Event{Cwd: textField(m, folderFields)}
	if ev.Cwd == "" {
		if roots, _ := field(m, rootFields).([]any); len(roots) > 0 {
			ev.Cwd, _ = roots[0].(string)
		}
	}
	name := hint.named(textField(m, eventFields))
	kind, ok := t.events[name]
	if !ok {
		return ev, unknown(name)
	}
	files := Files{}
	if t.files != nil {
		files = t.files(hint.Home)
	}
	tool, input := textField(m, toolFields), object(field(m, inputFields))
	if call := object(m["toolCall"]); tool == "" && call != nil {
		tool, input = str(call, "name"), object(call["args"])
	}
	switch kind {
	case SessionStart:
		ev.Fixed = t.masked == nil
	case Prompt:
		ev.Prompt, ev.Files, ev.Fixed = textField(m, promptFields), files, t.deaf
	case PreTool:
		guessToolEvent(&ev, tool, input)
		// The instruction files of the folder it works in went along with the
		// prompt. Those further down are loaded by a call, in some tools.
		ev.Files = Files{Unmasked: t.masked == nil, Below: files.Below, Above: files.Above}
	case PostTool:
		guessToolEvent(&ev, tool, input)
		ev.Fixed = t.masked == nil
		if t.output != nil {
			ev.Output = t.output(m)
		} else {
			ev.Output = field(m, outputFields)
		}
	case Batch:
		t.batch(m, &ev)
	}
	ev.Kind = kind
	return ev, nil
}

func (t dialect) render(ev Event, d Decision) Answer {
	switch ev.Kind {
	case SessionStart:
		if d.Context != "" && t.note != nil {
			return t.note(d.Context)
		}
	case Prompt:
		if d.Deny && t.stop != nil {
			return t.stop(d.Reason)
		}
	case PreTool:
		if d.Deny {
			return t.deny(d.Reason)
		}
	case PostTool:
		if !d.Replaced {
			break
		}
		if t.masked != nil {
			return t.masked(ev, d)
		}
		if t.warn != nil {
			return t.warn("claimtag: this tool output holds " + d.what() + "." + outputWarning)
		}
	case Batch:
		if d.Deny {
			return t.ended(ev, d)
		}
	}
	return Answer{Stdout: []byte(t.nothing)}
}

// Answers that several tools share.

func specific(event string, fields map[string]any) Answer {
	fields["hookEventName"] = event
	return jsonAnswer(map[string]any{"hookSpecificOutput": fields})
}

func decision(word string) func(reason string) Answer {
	return func(reason string) Answer { return jsonAnswer(map[string]any{"decision": word, "reason": reason}) }
}

func denyPermission(reason string) Answer {
	return specific("PreToolUse", map[string]any{"permissionDecision": "deny", "permissionDecisionReason": reason})
}

func sessionContext(text string) Answer {
	return specific("SessionStart", map[string]any{"additionalContext": text})
}

func outputContext(text string) Answer {
	return specific("PostToolUse", map[string]any{"additionalContext": text})
}

// claudeNames are the events of the tools that kept Claude Code's names.
func claudeNames(more map[string]Kind) map[string]Kind {
	names := map[string]Kind{"SessionStart": SessionStart, "UserPromptSubmit": Prompt, "PreToolUse": PreTool, "PostToolUse": PostTool}
	for name, kind := range more {
		names[name] = kind
	}
	return names
}

func init() {
	for _, t := range []dialect{antigravity, qwenCode, droid, crush, goose, auggie, trae} {
		Adapters[t.name] = Adapter{Name: t.name, Parse: t.parse, Render: t.render}
	}
}

// ---- Antigravity ------------------------------------------------------------
//
// Source: https://antigravity.google/docs/hooks/ and /docs/rules/
//
// The prompt is not an event of its own. It comes with every request to the
// model, and the answer can end the turn before the request is made. It and the
// instruction files are looked at each time: a message can be typed while the
// tool works, and the tool can write to such a file.

var antigravity = dialect{
	name:    "antigravity",
	events:  map[string]Kind{"SessionStart": SessionStart, "PreInvocation": Prompt, "PreToolUse": PreTool, "PostToolUse": PostTool},
	files:   antigravityFiles,
	nothing: "{}",
	output: func(m map[string]any) any {
		result, failed := str(m, "result"), str(m, "error")
		switch {
		case failed == "":
			return field(m, []string{"result"})
		case result == "":
			return failed
		}
		// A call that failed can give both, and the model may read both.
		return result + "\n" + failed
	},
	deny: decision("deny"),
	stop: func(reason string) Answer {
		// The page does not say whether a message that was stopped stays in
		// the conversation, where the next request would carry it.
		reason += " Then start a new conversation, because this one may keep the message."
		return jsonAnswer(map[string]any{"terminationBehavior": "terminate",
			"injectSteps": []any{map[string]any{"errorMessage": map[string]any{"userMessage": reason}}}})
	},
	note: func(text string) Answer {
		return jsonAnswer(map[string]any{"injectSteps": []any{map[string]any{"systemMessage": map[string]any{"systemMessage": text}}}})
	},
	masked: func(ev Event, d Decision) Answer {
		return jsonAnswer(map[string]any{"overwriteResult": d.OutputText + "\n[" + d.Context + "]"})
	},
}

func antigravityFiles(home string) Files {
	f := Files{Rooted: true, Hops: 3, Linked: true, Above: []string{"AGENTS.md", "GEMINI.md",
		".agents/AGENTS.md", ".agents/GEMINI.md", ".agents/rules/**.md", ".agent/rules/**.md"}}
	f.Exact = ownFiles(home, ".gemini/AGENTS.md", ".gemini/GEMINI.md", ".gemini/config/AGENTS.md", ".gemini/config/GEMINI.md", ".gemini/config/rules/**.md")
	return f
}

// ---- Qwen Code --------------------------------------------------------------
//
// Source: https://qwenlm.github.io/qwen-code-docs/en/users/features/hooks/,
// with the pages on memory and commands.

var qwenCode = dialect{
	name: "qwen-code",
	// UserPromptExpansion carries the text behind a slash command or a skill.
	events: claudeNames(map[string]Kind{"UserPromptExpansion": Prompt, "PostToolBatch": Batch}),
	files:  qwenFiles,
	output: func(m map[string]any) any { return object(field(m, outputFields))["llmContent"] },
	deny:   denyPermission,
	stop:   decision("block"),
	note:   sessionContext,
	masked: func(ev Event, d Decision) Answer {
		// Only a text or a list is taken; anything else makes Qwen Code hold
		// the whole output back.
		out := d.Output
		if part, ok := out.(map[string]any); ok {
			out = []any{part}
		}
		return specific("PostToolUse", map[string]any{"updatedToolOutput": map[string]any{"llmContent": out}, "additionalContext": d.Context})
	},
	batch: qwenBatch,
	ended: func(ev Event, d Decision) Answer {
		if d.Last {
			// The last result of a group is replaced by the reason.
			return jsonAnswer(map[string]any{"decision": "block", "reason": d.Context + "\nThe output, with masks in place:\n" + d.OutputText})
		}
		return jsonAnswer(map[string]any{"continue": false, "stopReason": d.Reason})
	},
}

// qwenBatch reads a group of calls. The event after a call that failed shows a
// hook the error and lets it change nothing, so that output is looked at here,
// before it goes to the model.
func qwenBatch(m map[string]any, ev *Event) {
	ev.Swaps = true
	ev.Back = "It has not been sent, but it stays in this conversation, and your next message would send it: start again with /clear."
	calls, _ := m["tool_calls"].([]any)
	for _, item := range calls {
		c := object(item)
		one := Event{Kind: PostTool}
		guessToolEvent(&one, str(c, "tool_name"), object(c["tool_input"]))
		if status := str(c, "status"); status == "" || status == "error" {
			out := object(c["tool_response"])
			if one.Output = out["response_parts"]; one.Output == nil {
				one.Output = field(out, []string{"error", "result_display"})
			}
		}
		ev.Calls = append(ev.Calls, one)
	}
}

func qwenFiles(home string) Files {
	return Files{Mentions: true, Rooted: true, Hops: 5, Above: []string{"QWEN.md", "AGENTS.md", ".qwen/QWEN.local.md"},
		Exact: ownFiles(home, ".qwen/QWEN.md", ".qwen/AGENTS.md")}
}

// ---- Droid (Factory) --------------------------------------------------------
//
// Source: https://docs.factory.com/harness/hooks and /harness/agents-md. An
// answer that says "allow" would skip the question to the user, so none is
// given.

var droid = dialect{
	name:   "droid",
	events: claudeNames(nil),
	files:  droidFiles,
	deny:   denyPermission,
	stop:   decision("block"),
	note:   sessionContext,
	warn:   outputContext,
}

func droidFiles(home string) Files {
	f := Files{Mentions: true, Rooted: true, Below: true, Commands: append([]string{".factory/commands", ".factory/skills", ".agents/skills"},
		ownFiles(home, ".factory/commands", ".factory/skills", ".agents/skills")...)}
	var own []string
	for _, folder := range []string{"", ".factory/", ".agents/", ".agent/"} {
		for _, name := range []string{"AGENTS.md", "agents.md", "Agents.md", "CLAUDE.md", "Claude.md", "DESIGN.md", "Design.md", "design.md"} {
			f.Above = append(f.Above, folder+name)
			if folder != "" {
				own = append(own, folder+name)
			}
		}
	}
	f.Exact = ownFiles(home, own...)
	return f
}

// ---- Crush ------------------------------------------------------------------
//
// Source: https://crush.charm.land/integrations/hooks/reference. It has no
// event that shows a prompt. "allow" would skip the question to the user.

var crush = dialect{
	name:   "crush",
	events: map[string]Kind{"SessionStart": SessionStart, "PreToolUse": PreTool, "PostToolUse": PostTool},
	deny:   decision("deny"),
	note:   func(text string) Answer { return jsonAnswer(map[string]any{"context": text}) },
	masked: func(ev Event, d Decision) Answer {
		return jsonAnswer(map[string]any{"updated_output": d.OutputText, "context": d.Context})
	},
}

// ---- goose ------------------------------------------------------------------
//
// Source: https://goose-docs.ai/docs/guides/context-engineering/hooks. Only a
// tool call can be stopped. An empty answer lets it pass; an object without a
// decision counts as a hook that failed.

var goose = dialect{
	name:   "goose",
	events: map[string]Kind{"UserPromptSubmit": Prompt, "PreToolUse": PreTool, "PostToolUse": PostTool},
	deny:   decision("block"),
	deaf:   true,
}

// ---- Auggie (Augment Code) --------------------------------------------------
//
// Source: https://docs.augmentcode.com/cli/hooks. Its hooks for prompts and
// for the start of a session run in the background, and nobody waits for them.

var auggie = dialect{
	name:   "auggie",
	events: map[string]Kind{"PromptSubmit": Prompt, "PreToolUse": PreTool, "PostToolUse": PostTool},
	deny:   denyPermission,
	warn:   outputContext,
	deaf:   true,
}

// ---- Trae -------------------------------------------------------------------
//
// Source: https://docs.trae.ai/ide/hook-configuration-reference and /ide/rules

var trae = dialect{
	name:   "trae",
	events: claudeNames(nil),
	files:  traeFiles,
	deny:   denyPermission,
	stop:   decision("block"),
	note:   sessionContext,
	warn:   outputContext,
}

func traeFiles(home string) Files {
	return Files{Rooted: true, Below: true, Above: []string{".trae/rules/**.md", "AGENTS.md", "CLAUDE.md", "CLAUDE.local.md"},
		Exact: ownFiles(home, ".trae/user_rules/**.md", ".trae/user_rules.md")}
}

// linked are files that an instruction file of Antigravity puts in with
// @[label](path). A plain @path is only a reference there.
var linked = regexp.MustCompile(`@\[[^\]\n]*\]\(([^)\s]+)\)`)

func linksIn(text string) []string {
	var out []string
	for _, m := range linked.FindAllStringSubmatch(text, maxInserted) {
		out = append(out, m[1])
	}
	return out
}

// ownFiles gives the full paths of files in the home folder.
func ownFiles(home string, files ...string) []string {
	if home == "" {
		return nil
	}
	out := make([]string, len(files))
	for i, f := range files {
		out[i] = strings.TrimRight(home, `/\`) + "/" + f
	}
	return out
}
