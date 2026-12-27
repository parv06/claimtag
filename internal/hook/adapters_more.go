package hook

import (
	"bytes"
	"strings"
)

// Adapters for GitHub Copilot, Grok Build, Gemini CLI, Windsurf and Kiro.
// Each follows the tool's official hooks page as read on 25 December 2026.
// Where a page did not name a field, the adapter accepts the likely names
// and docs/INTEGRATIONS.md lists the point as not verified.

const outputWarning = " A hook cannot change this tool's output here, so the original is in the output above. Do not repeat it, store it or send it anywhere; refer to it by its mask."

// ---- GitHub Copilot ---------------------------------------------------------
//
// Source: https://docs.github.com/en/copilot/reference/hooks-reference
//
// The event's name is not in the event, so the hook file passes it with --event.
//
// Nothing listens to what a command answers to userPromptSubmitted. The event
// after it, userPromptTransformed, shows the prompt as the model will get it,
// and takes a changed text: the masks are put in there.

func init() {
	type copilotEvent struct {
		Cwd      string `json:"cwd"`
		Prompt   string `json:"transformedPrompt"`
		ToolName string `json:"toolName"`
		ToolArgs any    `json:"toolArgs"`
		Result   any    `json:"toolResult"`
		// The names used when the hook is declared with a PascalCase event.
		ToolName2 string `json:"tool_name"`
		ToolArgs2 any    `json:"tool_input"`
		Result2   any    `json:"tool_result"`
	}
	Adapters["copilot"] = Adapter{
		Name: "copilot",
		Parse: func(raw []byte, hint Hint) (Event, error) {
			var c copilotEvent
			if err := decode(raw, &c); err != nil {
				return Event{}, err
			}
			if c.ToolName == "" {
				c.ToolName, c.ToolArgs, c.Result = c.ToolName2, c.ToolArgs2, c.Result2
			}
			ev := Event{Cwd: c.Cwd}
			switch strings.ToLower(hint.Event) {
			case "sessionstart":
				ev.Kind = SessionStart
			case "userprompttransformed":
				ev.Kind, ev.Prompt, ev.Rewrite = Prompt, c.Prompt, true
			case "pretooluse":
				ev.Kind = PreTool
				guessToolEvent(&ev, c.ToolName, object(c.ToolArgs))
			case "posttooluse":
				guessToolEvent(&ev, c.ToolName, object(c.ToolArgs))
				ev.Kind = PostTool
				// Only the text the model will read is examined and replaced.
				res := object(c.Result)
				text, _ := res["textResultForLlm"].(string)
				if text == "" {
					text, _ = res["text_result_for_llm"].(string)
				}
				if text != "" {
					ev.Output = text
				}
			default:
				return ev, unknown(hint.Event)
			}
			return ev, nil
		},
		Render: func(ev Event, d Decision) Answer {
			switch ev.Kind {
			case SessionStart:
				if d.Context != "" {
					return jsonAnswer(map[string]any{"additionalContext": d.Context})
				}
			case Prompt:
				if d.Replaced {
					return jsonAnswer(map[string]any{"modifiedTransformedPrompt": d.OutputText})
				}
			case PreTool:
				if d.Deny {
					return jsonAnswer(map[string]any{"permissionDecision": "deny", "permissionDecisionReason": d.Reason})
				}
			case PostTool:
				if d.Replaced {
					return jsonAnswer(map[string]any{
						"modifiedResult":    map[string]any{"resultType": "success", "textResultForLlm": d.OutputText},
						"additionalContext": d.Context})
				}
			}
			return Answer{}
		},
	}
}

// ---- Grok Build (formerly Cursor) ------------------------------------------
//
// Sources: https://docs.grok.com/build/agents-window/hooks for the Agents
// Window, https://docs.grok.com/build/features/hooks for the Terminal UI.
//
// The two write their events differently, and the Terminal UI reads the hook
// file of the Agents Window as well. The field with the event's name tells
// which one is asking.

// grokTerminal are the events of the Terminal UI, by their names in small
// letters: it takes the names of three hook files.
var grokTerminal = dialect{
	name: "grok-build",
	events: map[string]Kind{"sessionstart": SessionStart, "userpromptsubmit": Prompt, "beforesubmitprompt": Prompt,
		"pretooluse": PreTool, "beforeshellexecution": PreTool, "beforemcpexecution": PreTool, "beforereadfile": PreTool, "beforetabfileread": PreTool,
		"posttooluse": PostTool},
	files: grokTerminalFiles,
	deny:  decision("deny"),
	stop:  decision("block"),
}

// aboutEvent are the fields of an event of the Terminal UI that say something
// about it. Its page does not name the field of the prompt: when none of the
// usual ones is there, every other text is taken for it.
var aboutEvent = map[string]bool{"hookEventName": true, "sessionId": true, "cwd": true, "workspaceRoot": true, "transcriptPath": true, "timestamp": true, "model": true}

func parseGrokTerminal(raw []byte, hint Hint) (Event, error) {
	var m map[string]any
	if err := decode(raw, &m); err != nil {
		return Event{}, err
	}
	if m == nil {
		return Event{}, unknown("")
	}
	name := strings.ToLower(strings.ReplaceAll(hint.named(str(m, "hookEventName")), "_", ""))
	m["hookEventName"] = name
	if grokTerminal.events[name] == Prompt && textField(m, promptFields) == "" {
		var rest []string
		for _, key := range sortedKeys(m) {
			if !aboutEvent[key] {
				rest = append(rest, stringsIn(m[key], 0)...)
			}
		}
		m["prompt"] = strings.Join(rest, "\n")
	}
	ev, err := grokTerminal.parseMap(m, hint)
	ev.Form = "terminal"
	return ev, err
}

func init() {
	type grokEvent struct {
		Event    string   `json:"hook_event_name"`
		Cwd      string   `json:"cwd"`
		Roots    []string `json:"workspace_roots"`
		Command  string   `json:"command"`
		FilePath string   `json:"file_path"`
		Content  string   `json:"content"`
		Prompt   string   `json:"prompt"`
		ToolName string   `json:"tool_name"`
		Input    any      `json:"tool_input"`
		Output   any      `json:"tool_output"`
		Attached []struct {
			FilePath string `json:"file_path"`
		} `json:"attachments"`
	}
	Adapters["grok-build"] = Adapter{
		Name: "grok-build",
		Parse: func(raw []byte, hint Hint) (Event, error) {
			var g grokEvent
			if err := decode(raw, &g); err != nil {
				return Event{}, err
			}
			if g.Event == "" {
				return parseGrokTerminal(raw, hint)
			}
			// The Agents Window starts hooks written for Claude Code as well.
			// Its page does not say whose names it gives them, so both do.
			name := g.Event
			if own := map[string]string{"SessionStart": "sessionStart", "UserPromptSubmit": "beforeSubmitPrompt",
				"PreToolUse": "preToolUse", "PostToolUse": "postToolUse"}[name]; own != "" {
				name = own
			}
			ev := Event{Cwd: g.Cwd, Tool: name, Form: name}
			if ev.Cwd == "" && len(g.Roots) > 0 {
				ev.Cwd = g.Roots[0]
			}
			switch name {
			case "sessionStart":
				ev.Kind, ev.Fixed = SessionStart, true
			case "beforeSubmitPrompt":
				ev.Kind, ev.Prompt = Prompt, g.Prompt
				var attached []string
				for _, a := range g.Attached {
					if a.FilePath != "" {
						attached = append(attached, a.FilePath)
					}
				}
				ev.Files = grokFiles(attached)
			case "beforeShellExecution":
				ev.Kind, ev.Command = PreTool, g.Command
				ev.Files = Files{Unmasked: true}
			case "beforeReadFile", "beforeTabFileRead":
				// The file's content comes with the event: a file that still
				// holds a secret is not handed to the model. The second event
				// is the one of the completions while the user types.
				ev.Kind, ev.Paths = PreTool, []string{g.FilePath}
				if g.Content != "" {
					ev.Texts = []string{g.Content}
				}
				ev.Files = Files{Unmasked: true}
			case "beforeMCPExecution":
				// An MCP tool's arguments are not known: every text in them
				// is checked for an original, and as a path.
				ev.Kind = PreTool
				guessToolEvent(&ev, g.ToolName, object(g.Input))
			case "preToolUse":
				ev.Kind = PreTool
				guessToolEvent(&ev, g.ToolName, object(g.Input))
				ev.goesBy("Shell", "working_directory")
				ev.Files = Files{Unmasked: true}
			case "postToolUse":
				guessToolEvent(&ev, g.ToolName, object(g.Input))
				ev.goesBy("Shell", "working_directory")
				ev.Kind = PostTool
				// Only the output of MCP tools can be replaced.
				ev.Fixed = !strings.HasPrefix(g.ToolName, "MCP:")
				if s, ok := g.Output.(string); ok {
					var decoded any
					if decode([]byte(s), &decoded) == nil {
						ev.Output = decoded
					} else {
						ev.Output = s
					}
				} else {
					ev.Output = g.Output
				}
			default:
				return ev, unknown(name)
			}
			return ev, nil
		},
		Render: func(ev Event, d Decision) Answer {
			if ev.Form == "terminal" {
				return grokTerminal.render(ev, d)
			}
			switch ev.Kind {
			case SessionStart:
				if d.Context != "" {
					return jsonAnswer(map[string]any{"additional_context": d.Context})
				}
			case Prompt:
				if d.Deny {
					return jsonAnswer(map[string]any{"continue": false, "user_message": d.Reason})
				}
				return jsonAnswer(map[string]any{"continue": true})
			case PreTool:
				if d.Deny {
					return jsonAnswer(map[string]any{"permission": "deny", "user_message": d.Reason, "agent_message": d.Reason})
				}
				// A hook that is told to block when it fails counts as failed
				// without an answer. "allow" lets these events go on. For a
				// command and a call of an MCP server the page leaves open
				// whether it would skip the question to the user as well, so
				// there is no answer to those.
				if ev.Form != "beforeShellExecution" && ev.Form != "beforeMCPExecution" {
					return jsonAnswer(map[string]any{"permission": "allow"})
				}
			case PostTool:
				switch {
				case !d.Replaced:
				case ev.Fixed:
					return jsonAnswer(map[string]any{"additional_context": "claimtag: this tool output holds " + d.what() + "." + outputWarning})
				default:
					return jsonAnswer(map[string]any{"updated_mcp_tool_output": d.Output, "additional_context": d.Context})
				}
			}
			return Answer{}
		},
	}
}

// ---- Gemini CLI -------------------------------------------------------------
//
// Source: https://geminicli.com/docs/hooks/ and https://geminicli.com/docs/hooks/reference/

func init() {
	type geminiEvent struct {
		Event      string         `json:"hook_event_name"`
		Cwd        string         `json:"cwd"`
		Transcript string         `json:"transcript_path"`
		Prompt     string         `json:"prompt"`
		ToolName   string         `json:"tool_name"`
		Input      map[string]any `json:"tool_input"`
		Response   map[string]any `json:"tool_response"`
		Request    struct {
			Messages []struct {
				Role    string `json:"role"`
				Content any    `json:"content"`
			} `json:"messages"`
		} `json:"llm_request"`
	}
	Adapters["gemini-cli"] = Adapter{
		Name: "gemini-cli",
		Parse: func(raw []byte, hint Hint) (Event, error) {
			var g geminiEvent
			if err := decode(raw, &g); err != nil {
				return Event{}, err
			}
			ev := Event{Cwd: g.Cwd}
			name := hint.named(g.Event)
			switch name {
			case "SessionStart":
				ev.Kind, ev.Session = SessionStart, geminiEarlier(g.Transcript)
			case "SessionEnd":
				ev.Kind, ev.Session = Closed, geminiSession(g.Transcript)
			case "BeforeAgent":
				ev.Kind, ev.Prompt = Prompt, g.Prompt
				ev.Files, ev.Session = geminiFiles(hint.Home), geminiSession(g.Transcript)
			case "BeforeTool":
				ev.Kind = PreTool
				guessToolEvent(&ev, g.ToolName, g.Input)
				ev.goesBy("run_shell_command", "dir_path") // seen with version 0.65.0
				ev.Files = geminiFiles(hint.Home)
				ev.Aside = map[string]string{"run_shell_command": SumsUpOutput, "replace": MendsEdits}[g.ToolName]
				ev.Ways = []string{hint.Getenv("GOOGLE_GEMINI_BASE_URL"), hint.Getenv("CODE_ASSIST_ENDPOINT")}
				if hint.Getenv("GOOGLE_GENAI_USE_VERTEXAI") == "true" {
					ev.Ways = append(ev.Ways, hint.Getenv("GOOGLE_VERTEX_BASE_URL"))
				}
			case "AfterTool":
				guessToolEvent(&ev, g.ToolName, g.Input)
				ev.goesBy("run_shell_command", "dir_path")
				ev.Kind = PostTool
				// llmContent is what the model reads.
				if g.Response != nil && g.Response["llmContent"] != nil {
					ev.Output = g.Response["llmContent"]
				}
			case "BeforeModel":
				// The texts alone are shown here, without the calls and
				// what they returned. A request that is written back would
				// lose those, so it can be stopped and not masked.
				ev.Kind, ev.Session = Request, geminiSession(g.Transcript)
				ev.Calls = geminiWaiting(g.Transcript)
				for _, m := range g.Request.Messages {
					text, ok := m.Content.(string)
					switch {
					case !ok:
						ev.Calls = append(ev.Calls, Event{Kind: Request, Tool: m.Role, Output: m.Content})
					case m.Role == "model":
						ev.Texts = append(ev.Texts, text)
					default:
						ev.Calls = append(ev.Calls, geminiTexts(text)...)
					}
				}
			default:
				return ev, unknown(name)
			}
			return ev, nil
		},
		Render: func(ev Event, d Decision) Answer {
			switch ev.Kind {
			case SessionStart:
				if d.Context != "" {
					return jsonAnswer(map[string]any{"hookSpecificOutput": map[string]any{
						"hookEventName": "SessionStart", "additionalContext": d.Context}})
				}
			case Request:
				if d.Deny {
					answer := map[string]any{"decision": "deny", "reason": d.Reason}
					if d.Unheard {
						// Gemini CLI does not hand the reason on to an editor. It
						// does so with this, as if the model had said it, and does
						// not keep it in the session. Seen with version 0.65.0.
						answer["hookSpecificOutput"] = map[string]any{"hookEventName": "BeforeModel", "llm_response": map[string]any{
							"candidates": []any{map[string]any{"content": map[string]any{"role": "model", "parts": []any{d.Reason}}, "finishReason": "STOP"}}}}
					}
					return jsonAnswer(answer)
				}
			case Prompt, PreTool:
				if d.Deny {
					return jsonAnswer(map[string]any{"decision": "deny", "reason": d.Reason, "systemMessage": d.Reason})
				}
			case PostTool:
				if d.Replaced {
					// A denied result is replaced by the reason, so the reason
					// carries the masked output.
					return jsonAnswer(map[string]any{"decision": "deny",
						"reason": d.Context + "\nThe output, with masks in place:\n" + d.OutputText})
				}
			}
			return Answer{}
		},
	}
}

// ---- Windsurf ---------------------------------------------------------------
//
// Source: https://docs.windsurf.com/windsurf/cascade/hooks, which now
// redirects to the Devin documentation; the format below is the one at
// https://docs.devin.ai/cli/extensibility/hooks/overview.md

func init() {
	type devinEvent struct {
		Event    string         `json:"hook_event_name"`
		Cwd      string         `json:"cwd"`
		Prompt   string         `json:"prompt"`
		ToolName string         `json:"tool_name"`
		Input    map[string]any `json:"tool_input"`
		Response any            `json:"tool_response"`
		Output   any            `json:"tool_output"`
	}
	Adapters["windsurf"] = Adapter{
		Name: "windsurf",
		Parse: func(raw []byte, hint Hint) (Event, error) {
			var w devinEvent
			if err := decode(raw, &w); err != nil {
				return Event{}, err
			}
			ev := Event{Cwd: w.Cwd}
			if ev.Cwd == "" {
				ev.Cwd = hint.Getenv("DEVIN_PROJECT_DIR")
			}
			name := hint.named(w.Event)
			switch name {
			case "SessionStart":
				ev.Kind, ev.Fixed = SessionStart, true
			case "UserPromptSubmit":
				ev.Kind, ev.Prompt = Prompt, w.Prompt
				ev.Files = windsurfFiles(hint.Home)
			case "PreToolUse":
				ev.Kind = PreTool
				guessToolEvent(&ev, w.ToolName, w.Input)
				ev.Files = Files{Unmasked: true}
			case "PostToolUse":
				guessToolEvent(&ev, w.ToolName, w.Input)
				ev.Kind, ev.Fixed = PostTool, true
				ev.Output = w.Response
				if ev.Output == nil {
					ev.Output = w.Output
				}
			default:
				return ev, unknown(name)
			}
			return ev, nil
		},
		Render: func(ev Event, d Decision) Answer {
			switch ev.Kind {
			case SessionStart:
				if d.Context != "" {
					return jsonAnswer(map[string]any{"hookSpecificOutput": map[string]any{
						"hookEventName": "SessionStart", "additionalContext": d.Context}})
				}
			case Prompt, PreTool:
				if d.Deny {
					return jsonAnswer(map[string]any{"decision": "block", "reason": d.Reason})
				}
			case PostTool:
				if d.Replaced {
					return jsonAnswer(map[string]any{"hookSpecificOutput": map[string]any{"hookEventName": "PostToolUse",
						"additionalContext": "claimtag: this tool output holds " + d.what() + "." + outputWarning}})
				}
			}
			return Answer{}
		},
	}
}

// ---- Kiro -------------------------------------------------------------------
//
// Source: https://kiro.dev/docs/hooks/ with its pages on types and actions.
//
// Kiro reads a refusal from the exit status and the reason from standard
// error. The prompt comes in the environment variable USER_PROMPT.

func init() {
	type kiroEvent struct {
		Event    string         `json:"hook_event_name"`
		Cwd      string         `json:"cwd"`
		Prompt   string         `json:"prompt"`
		ToolName string         `json:"tool_name"`
		Input    map[string]any `json:"tool_input"`
		Response any            `json:"tool_response"`
		Output   any            `json:"tool_output"`
	}
	Adapters["kiro"] = Adapter{
		Name: "kiro",
		Parse: func(raw []byte, hint Hint) (Event, error) {
			var k kiroEvent
			// A prompt may come in the variable alone, without any JSON.
			if err := decode(raw, &k); err != nil && (len(bytes.TrimSpace(raw)) > 0 || hint.Getenv("USER_PROMPT") == "") {
				return Event{}, err
			}
			name := hint.named(k.Event)
			ev := Event{Cwd: k.Cwd}
			switch name {
			case "SessionStart", "AgentSpawn", "agentSpawn":
				ev.Kind, ev.Fixed = SessionStart, true
			case "UserPromptSubmit", "PromptSubmit", "userPromptSubmit":
				ev.Kind, ev.Prompt = Prompt, k.Prompt
				if ev.Prompt == "" {
					ev.Prompt = hint.Getenv("USER_PROMPT")
				}
				ev.Files = kiroFiles(hint.Home)
			case "PreToolUse", "preToolUse":
				ev.Kind = PreTool
				guessToolEvent(&ev, k.ToolName, k.Input)
				ev.Files = Files{Unmasked: true}
			case "PostToolUse", "postToolUse":
				guessToolEvent(&ev, k.ToolName, k.Input)
				ev.Kind, ev.Fixed = PostTool, true
				ev.Output = k.Response
				if ev.Output == nil {
					ev.Output = k.Output
				}
			default:
				return ev, unknown(name)
			}
			return ev, nil
		},
		Render: func(ev Event, d Decision) Answer {
			switch ev.Kind {
			case SessionStart:
				// What a command prints is added to the model's context.
				if d.Context != "" {
					return Answer{Stdout: []byte(d.Context)}
				}
			case Prompt, PreTool:
				if d.Deny {
					return Answer{Stderr: d.Reason, Exit: 2}
				}
			case PostTool:
				if d.Replaced {
					msg := "claimtag: this tool output holds " + d.what() + "." + outputWarning
					return jsonAnswer(map[string]any{"decision": "block", "reason": msg, "systemMessage": "claimtag: a secret appeared in tool output"})
				}
			}
			return Answer{}
		},
	}
}
