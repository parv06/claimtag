package hook

import (
	"encoding/json"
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

func init() {
	type copilotEvent struct {
		Cwd      string `json:"cwd"`
		Prompt   string `json:"prompt"`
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
			if err := json.Unmarshal(raw, &c); err != nil {
				return Event{}, err
			}
			if c.ToolName == "" {
				c.ToolName, c.ToolArgs, c.Result = c.ToolName2, c.ToolArgs2, c.Result2
			}
			ev := Event{Cwd: c.Cwd}
			switch strings.ToLower(hint.Event) {
			case "sessionstart":
				ev.Kind = SessionStart
			case "userpromptsubmitted", "userpromptsubmit":
				ev.Kind, ev.Prompt = Prompt, c.Prompt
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
				return ev, ErrNotForUs
			}
			return ev, nil
		},
		Render: func(ev Event, d Decision) Answer {
			switch ev.Kind {
			case SessionStart:
				if d.Context != "" {
					return jsonAnswer(map[string]any{"additionalContext": d.Context})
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
			// A command hook cannot stop or change a prompt in Copilot.
			return Answer{}
		},
	}
}

// ---- Grok Build (formerly Cursor) ------------------------------------------
//
// Source: https://docs.grok.com/build/agents-window/hooks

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
			if err := json.Unmarshal(raw, &g); err != nil {
				return Event{}, err
			}
			ev := Event{Cwd: g.Cwd, Tool: g.Event}
			if ev.Cwd == "" && len(g.Roots) > 0 {
				ev.Cwd = g.Roots[0]
			}
			switch g.Event {
			case "sessionStart":
				ev.Kind = SessionStart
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
				ev.Tool = g.Event
			case "preToolUse":
				ev.Kind = PreTool
				in := object(g.Input)
				guessToolEvent(&ev, g.ToolName, in)
				if wd, _ := in["working_directory"].(string); wd != "" {
					ev.Cwd = wd
				}
				ev.Tool = "preToolUse"
			case "postToolUse":
				guessToolEvent(&ev, g.ToolName, object(g.Input))
				ev.Kind = PostTool
				ev.Tool = "postToolUse:" + g.ToolName
				if s, ok := g.Output.(string); ok {
					var decoded any
					if json.Unmarshal([]byte(s), &decoded) == nil {
						ev.Output = decoded
					} else {
						ev.Output = s
					}
				} else {
					ev.Output = g.Output
				}
			default:
				return ev, ErrNotForUs
			}
			return ev, nil
		},
		Render: func(ev Event, d Decision) Answer {
			switch ev.Kind {
			case SessionStart:
				if d.Context != "" {
					return jsonAnswer(map[string]any{"additional_context": d.Context})
				}
			case Prompt:
				if d.Deny {
					return jsonAnswer(map[string]any{"continue": false, "user_message": d.Reason})
				}
			case PreTool:
				if d.Deny {
					return jsonAnswer(map[string]any{"permission": "deny", "user_message": d.Reason, "agent_message": d.Reason})
				}
			case PostTool:
				if !d.Replaced {
					break
				}
				if strings.HasPrefix(ev.Tool, "postToolUse:MCP:") {
					return jsonAnswer(map[string]any{"updated_mcp_tool_output": d.Output, "additional_context": d.Context})
				}
				// Only the output of MCP tools can be replaced.
				return jsonAnswer(map[string]any{"additional_context": "claimtag: this tool output holds " + d.what() + "." + outputWarning})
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
		Event    string         `json:"hook_event_name"`
		Cwd      string         `json:"cwd"`
		Prompt   string         `json:"prompt"`
		ToolName string         `json:"tool_name"`
		Input    map[string]any `json:"tool_input"`
		Response map[string]any `json:"tool_response"`
		Request  struct {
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
			if err := json.Unmarshal(raw, &g); err != nil {
				return Event{}, err
			}
			ev := Event{Cwd: g.Cwd}
			switch g.Event {
			case "SessionStart":
				ev.Kind = SessionStart
			case "BeforeAgent":
				ev.Kind, ev.Prompt = Prompt, g.Prompt
				ev.Files = geminiFiles(hint.Home)
			case "BeforeTool":
				ev.Kind = PreTool
				guessToolEvent(&ev, g.ToolName, g.Input)
				ev.Files = geminiFiles(hint.Home)
			case "AfterTool":
				guessToolEvent(&ev, g.ToolName, g.Input)
				ev.Kind = PostTool
				// llmContent is what the model reads.
				if g.Response != nil && g.Response["llmContent"] != nil {
					ev.Output = g.Response["llmContent"]
				}
			case "BeforeModel":
				// The texts alone are shown here, without the calls and
				// what they returned. A request that is written back would
				// lose those, so it can be stopped and not masked.
				ev.Kind = Request
				for _, m := range g.Request.Messages {
					if text, ok := m.Content.(string); ok && m.Role == "model" {
						ev.Texts = append(ev.Texts, text)
					} else {
						ev.Calls = append(ev.Calls, Event{Kind: PostTool, Tool: m.Role, Output: m.Content})
					}
				}
			default:
				return ev, ErrNotForUs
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
					return jsonAnswer(map[string]any{"decision": "deny", "reason": d.Reason})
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
			if err := json.Unmarshal(raw, &w); err != nil {
				return Event{}, err
			}
			ev := Event{Cwd: w.Cwd}
			if ev.Cwd == "" {
				ev.Cwd = hint.Getenv("DEVIN_PROJECT_DIR")
			}
			switch w.Event {
			case "SessionStart":
				ev.Kind = SessionStart
			case "UserPromptSubmit":
				ev.Kind, ev.Prompt = Prompt, w.Prompt
				ev.Files = windsurfFiles(hint.Home)
			case "PreToolUse":
				ev.Kind = PreTool
				guessToolEvent(&ev, w.ToolName, w.Input)
				ev.Files = Files{Unmasked: true}
			case "PostToolUse":
				guessToolEvent(&ev, w.ToolName, w.Input)
				ev.Kind = PostTool
				ev.Output = w.Response
				if ev.Output == nil {
					ev.Output = w.Output
				}
			default:
				return ev, ErrNotForUs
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
			json.Unmarshal(raw, &k) // a prompt event may come without any JSON
			name := k.Event
			if name == "" {
				name = hint.Event
			}
			ev := Event{Cwd: k.Cwd}
			switch name {
			case "SessionStart", "AgentSpawn", "agentSpawn":
				ev.Kind = SessionStart
			case "UserPromptSubmit", "PromptSubmit", "userPromptSubmit":
				ev.Kind, ev.Prompt = Prompt, k.Prompt
				if ev.Prompt == "" {
					ev.Prompt = hint.Getenv("USER_PROMPT")
				}
				ev.Files = kiroFiles(hint.Home)
			case "PreToolUse":
				ev.Kind = PreTool
				guessToolEvent(&ev, k.ToolName, k.Input)
				ev.Files = Files{Unmasked: true}
			case "PostToolUse":
				guessToolEvent(&ev, k.ToolName, k.Input)
				ev.Kind = PostTool
				ev.Output = k.Response
				if ev.Output == nil {
					ev.Output = k.Output
				}
			default:
				return ev, ErrNotForUs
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
