package hook

import (
	"encoding/json"
	"strings"
	"testing"
)

// The events follow the field names on each tool's official hooks page.
var moreTable = []struct {
	name, agent, hintEvent, event string
	env                           map[string]string
	silent                        bool
	exit                          int
	has                           []string // every one must be in the answer (standard output or error)
}{
	// GitHub Copilot: the event's name comes from --event.
	{"copilot: harmless command", "copilot", "preToolUse", `{"sessionId":"s","timestamp":1,"cwd":"@PROJECT@","toolName":"bash","toolArgs":{"command":"npm test"}}`, nil, true, 0, nil},
	{"copilot: cat an ssh key", "copilot", "preToolUse", `{"cwd":"@PROJECT@","toolName":"bash","toolArgs":{"command":"cat ~/.ssh/id_ed25519"}}`, nil, false, 0, []string{`"permissionDecision":"deny"`, `"permissionDecisionReason"`, "~/.ssh"}},
	{"copilot: arguments as a JSON string", "copilot", "preToolUse", `{"cwd":"@PROJECT@","toolName":"bash","toolArgs":"{\"command\":\"cat ~/.aws/credentials\"}"}`, nil, false, 0, []string{`"permissionDecision":"deny"`}},
	{"copilot: view a protected file", "copilot", "preToolUse", `{"cwd":"@PROJECT@","toolName":"view","toolArgs":{"path":"@HOME@/.aws/credentials"}}`, nil, false, 0, []string{`"permissionDecision":"deny"`, "~/.aws"}},
	{"copilot: create a file with an original", "copilot", "preToolUse", `{"cwd":"@PROJECT@","toolName":"create","toolArgs":{"path":"@PROJECT@/k.py","file_text":"K='` + secret + `'"}}`, nil, false, 0, []string{`"permissionDecision":"deny"`, "STRIPE_KEY"}},
	{"copilot: snake_case payload", "copilot", "PreToolUse", `{"cwd":"@PROJECT@","tool_name":"bash","tool_input":{"command":"cat ~/.ssh/x"}}`, nil, false, 0, []string{`"permissionDecision":"deny"`}},
	{"copilot: output with an original", "copilot", "postToolUse", `{"cwd":"@PROJECT@","toolName":"bash","toolArgs":{"command":"env"},"toolResult":{"resultType":"success","textResultForLlm":"KEY=` + secret + `"}}`, nil, false, 0, []string{`"modifiedResult":{"resultType":"success","textResultForLlm":"KEY=` + mask + `"}`}},
	{"copilot: clean output", "copilot", "postToolUse", `{"cwd":"@PROJECT@","toolName":"bash","toolResult":{"resultType":"success","textResultForLlm":"ok"}}`, nil, true, 0, nil},
	{"copilot: session start", "copilot", "sessionStart", `{"cwd":"@PROJECT@","source":"startup"}`, nil, false, 0, []string{`"additionalContext"`, "claimtag has joined this session"}},
	{"copilot: a prompt cannot be stopped", "copilot", "userPromptSubmitted", `{"cwd":"@PROJECT@","prompt":"x ` + secret + `"}`, nil, true, 0, nil},
	{"copilot: no event name given", "copilot", "", `{"cwd":"@PROJECT@","toolName":"bash","toolArgs":{"command":"cat ~/.ssh/x"}}`, nil, true, 0, nil},

	// Grok Build
	{"grok: harmless command", "grok-build", "", `{"hook_event_name":"beforeShellExecution","command":"ls -la","cwd":"@PROJECT@","sandbox":false}`, nil, true, 0, nil},
	{"grok: cat an ssh key", "grok-build", "", `{"hook_event_name":"beforeShellExecution","command":"cat ~/.ssh/id_ed25519","cwd":"@PROJECT@"}`, nil, false, 0, []string{`"permission":"deny"`, `"user_message"`, `"agent_message"`}},
	{"grok: read a protected file", "grok-build", "", `{"hook_event_name":"beforeReadFile","workspace_roots":["@PROJECT@"],"file_path":"@HOME@/.aws/credentials","content":"x"}`, nil, false, 0, []string{`"permission":"deny"`, "~/.aws"}},
	{"grok: read a file that still holds an original", "grok-build", "", `{"hook_event_name":"beforeReadFile","workspace_roots":["@PROJECT@"],"file_path":"@PROJECT@/.env","content":"KEY=` + secret + `"}`, nil, false, 0, []string{`"permission":"deny"`, "STRIPE_KEY"}},
	{"grok: read a masked file", "grok-build", "", `{"hook_event_name":"beforeReadFile","workspace_roots":["@PROJECT@"],"file_path":"@PROJECT@/.env","content":"KEY=` + mask + `"}`, nil, true, 0, nil},
	{"grok: MCP call given an original", "grok-build", "", `{"hook_event_name":"beforeMCPExecution","tool_name":"post","tool_input":"{\"text\":\"` + secret + `\"}","mcp_server_name":"slack"}`, nil, false, 0, []string{`"permission":"deny"`}},
	{"grok: write through preToolUse", "grok-build", "", `{"hook_event_name":"preToolUse","tool_name":"Write","tool_input":{"file_path":"@HOME@/.ssh/config","content":"x"},"cwd":"@PROJECT@"}`, nil, false, 0, []string{`"permission":"deny"`}},
	{"grok: prompt with an original", "grok-build", "", `{"hook_event_name":"beforeSubmitPrompt","prompt":"use ` + secret + `","attachments":[]}`, nil, false, 0, []string{`"continue":false`, `"user_message"`, mask}},
	{"grok: MCP output with an original", "grok-build", "", `{"hook_event_name":"postToolUse","tool_name":"MCP:query","tool_input":{},"tool_output":"{\"rows\":[\"` + secret + `\"]}","cwd":"@PROJECT@"}`, nil, false, 0, []string{`"updated_mcp_tool_output":{"rows":["` + mask + `"]}`}},
	{"grok: shell output can only be warned about", "grok-build", "", `{"hook_event_name":"postToolUse","tool_name":"Shell","tool_input":{"command":"env"},"tool_output":"{\"stdout\":\"K=` + secret + `\"}","cwd":"@PROJECT@"}`, nil, false, 0, []string{`"additional_context"`, "cannot change this tool's output"}},
	{"grok: session start", "grok-build", "", `{"hook_event_name":"sessionStart","workspace_roots":["@PROJECT@"]}`, nil, false, 0, []string{`"additional_context"`, "claimtag has joined"}},

	// Gemini CLI
	{"gemini: harmless command", "gemini-cli", "", `{"hook_event_name":"BeforeTool","cwd":"@PROJECT@","tool_name":"run_shell_command","tool_input":{"command":"make"}}`, nil, true, 0, nil},
	{"gemini: cat an ssh key", "gemini-cli", "", `{"hook_event_name":"BeforeTool","cwd":"@PROJECT@","tool_name":"run_shell_command","tool_input":{"command":"cat ~/.ssh/id_ed25519"}}`, nil, false, 0, []string{`"decision":"deny"`, `"reason"`}},
	{"gemini: read a protected file", "gemini-cli", "", `{"hook_event_name":"BeforeTool","cwd":"@PROJECT@","tool_name":"read_file","tool_input":{"absolute_path":"@HOME@/.config/gcloud/credentials.db"}}`, nil, false, 0, []string{`"decision":"deny"`, "~/.config/gcloud"}},
	{"gemini: write a file with an original", "gemini-cli", "", `{"hook_event_name":"BeforeTool","cwd":"@PROJECT@","tool_name":"write_file","tool_input":{"file_path":"@PROJECT@/a.py","content":"` + secret + `"}}`, nil, false, 0, []string{`"decision":"deny"`}},
	{"gemini: prompt with an original", "gemini-cli", "", `{"hook_event_name":"BeforeAgent","cwd":"@PROJECT@","prompt":"x ` + secret + `"}`, nil, false, 0, []string{`"decision":"deny"`, mask}},
	{"gemini: output with an original", "gemini-cli", "", `{"hook_event_name":"AfterTool","cwd":"@PROJECT@","tool_name":"run_shell_command","tool_input":{"command":"env"},"tool_response":{"llmContent":"K=` + secret + `","returnDisplay":"K=..."}}`, nil, false, 0, []string{`"decision":"deny"`, "K=" + mask}},
	{"gemini: session start", "gemini-cli", "", `{"hook_event_name":"SessionStart","cwd":"@PROJECT@","source":"startup"}`, nil, false, 0, []string{`"additionalContext"`, "claimtag has joined"}},

	// Windsurf (Devin format)
	{"windsurf: harmless command", "windsurf", "", `{"hook_event_name":"PreToolUse","tool_name":"exec","tool_input":{"command":"ls"},"session_id":"s"}`, map[string]string{"DEVIN_PROJECT_DIR": "@PROJECT@"}, true, 0, nil},
	{"windsurf: cat an ssh key", "windsurf", "", `{"hook_event_name":"PreToolUse","tool_name":"exec","tool_input":{"command":"cat ~/.ssh/id_ed25519"}}`, map[string]string{"DEVIN_PROJECT_DIR": "@PROJECT@"}, false, 0, []string{`"decision":"block"`, `"reason"`}},
	{"windsurf: relative path uses the project folder from the environment", "windsurf", "", `{"hook_event_name":"PreToolUse","tool_name":"exec","tool_input":{"command":"cat innocent/id_ed25519"}}`, map[string]string{"DEVIN_PROJECT_DIR": "@PROJECT@"}, false, 0, []string{`"decision":"block"`}},
	{"windsurf: prompt with an original", "windsurf", "", `{"hook_event_name":"UserPromptSubmit","prompt":"x ` + secret + `"}`, nil, false, 0, []string{`"decision":"block"`, mask}},
	{"windsurf: output can only be warned about", "windsurf", "", `{"hook_event_name":"PostToolUse","tool_name":"exec","tool_input":{},"tool_response":"K=` + secret + `"}`, nil, false, 0, []string{`"additionalContext"`, "cannot change this tool's output"}},
	{"windsurf: session start", "windsurf", "", `{"hook_event_name":"SessionStart"}`, nil, false, 0, []string{`"additionalContext"`, "claimtag has joined"}},

	// Kiro: a refusal is an exit status and a line on standard error.
	{"kiro: harmless command", "kiro", "", `{"hook_event_name":"PreToolUse","cwd":"@PROJECT@","session_id":"s","tool_name":"shell","tool_input":{"command":"ls"}}`, nil, true, 0, nil},
	{"kiro: cat an ssh key", "kiro", "", `{"hook_event_name":"PreToolUse","cwd":"@PROJECT@","tool_name":"shell","tool_input":{"command":"cat ~/.ssh/id_ed25519"}}`, nil, false, 2, []string{"~/.ssh"}},
	{"kiro: read a protected file", "kiro", "", `{"hook_event_name":"PreToolUse","cwd":"@PROJECT@","tool_name":"read","tool_input":{"path":"@HOME@/.aws/config"}}`, nil, false, 2, []string{"~/.aws"}},
	{"kiro: prompt from the environment", "kiro", "UserPromptSubmit", ``, map[string]string{"USER_PROMPT": "x " + secret}, false, 2, []string{mask}},
	{"kiro: ordinary prompt", "kiro", "UserPromptSubmit", ``, map[string]string{"USER_PROMPT": "hello"}, true, 0, nil},
	{"kiro: output can only be warned about", "kiro", "", `{"hook_event_name":"PostToolUse","cwd":"@PROJECT@","tool_name":"shell","tool_input":{},"tool_response":"K=` + secret + `"}`, nil, false, 0, []string{`"decision":"block"`, "cannot change this tool's output"}},
	{"kiro: session start prints the note", "kiro", "", `{"hook_event_name":"SessionStart","cwd":"@PROJECT@","session_id":"s"}`, nil, false, 0, []string{"claimtag has joined this session"}},
}

func TestMoreAdapters(t *testing.T) {
	home, project, policy := testHome(t)
	fill := fillPaths(home, project)
	// An environment variable holds the path as it is; only the JSON event
	// needs it escaped.
	plain := strings.NewReplacer("@HOME@", home, "@PROJECT@", project)
	for _, c := range moreTable {
		t.Run(c.name, func(t *testing.T) {
			needsLink(t, project, c.event)
			hint := Hint{Event: c.hintEvent, Getenv: func(k string) string { return plain.Replace(c.env[k]) }}
			out := Run(c.agent, []byte(fill.Replace(c.event)), hint, &fakeVault{}, policy)
			all := string(out.Stdout) + out.Stderr
			if c.silent {
				if all != "" || out.Exit != 0 {
					t.Fatalf("want no answer, got exit %d: %s", out.Exit, all)
				}
				return
			}
			if out.Exit != c.exit {
				t.Errorf("exit %d, want %d", out.Exit, c.exit)
			}
			for _, h := range c.has {
				if !strings.Contains(all, h) && !strings.Contains(all, jsonInner(h)) {
					t.Errorf("the answer does not contain %q: %s", h, all)
				}
			}
			if strings.Contains(all, secret) {
				t.Errorf("the answer holds the original: %s", all)
			}
			// Standard output is JSON for every tool except Kiro's session note.
			if len(out.Stdout) > 0 && !(c.agent == "kiro" && strings.Contains(c.name, "session start")) {
				var m map[string]any
				if err := json.Unmarshal(out.Stdout, &m); err != nil {
					t.Errorf("standard output is not one JSON object: %s", out.Stdout)
				}
			}
		})
	}
}

func TestEveryAdapterIsListed(t *testing.T) {
	want := "claude-code codex copilot gemini-cli grok-build kiro windsurf"
	if got := strings.Join(AdapterNames(), " "); got != want {
		t.Fatalf("adapters: %s", got)
	}
}
