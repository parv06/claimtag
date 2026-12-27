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
	{"copilot: a prompt is changed", "copilot", "userPromptTransformed", `{"sessionId":"s","timestamp":1,"cwd":"@PROJECT@","prompt":"x ` + secret + `","transformedPrompt":"<ctx>today</ctx>\nx ` + secret + `"}`, nil, false, 0, []string{`{"modifiedTransformedPrompt":"\u003cctx\u003etoday\u003c/ctx\u003e\nx ` + mask + `"}`}},
	{"copilot: a prompt with a secret the vault does not know is changed", "copilot", "userPromptTransformed", `{"cwd":"@PROJECT@","transformedPrompt":"log in with API_KEY=` + unknownKey + `"}`, nil, false, 0, []string{`"modifiedTransformedPrompt":"log in with API_KEY=[hidden by claimtag: `}},
	{"copilot: an ordinary prompt stays", "copilot", "userPromptTransformed", `{"cwd":"@PROJECT@","transformedPrompt":"fix the test, the key is ` + mask + `"}`, nil, true, 0, nil},
	{"copilot: no event name given", "copilot", "", `{"cwd":"@PROJECT@","toolName":"bash","toolArgs":{"command":"cat ~/.ssh/x"}}`, nil, true, 0, nil},

	// Grok Build
	{"grok: harmless command", "grok-build", "", `{"hook_event_name":"beforeShellExecution","command":"ls -la","cwd":"@PROJECT@","sandbox":false}`, nil, true, 0, nil},
	{"grok: cat an ssh key", "grok-build", "", `{"hook_event_name":"beforeShellExecution","command":"cat ~/.ssh/id_ed25519","cwd":"@PROJECT@"}`, nil, false, 0, []string{`"permission":"deny"`, `"user_message"`, `"agent_message"`}},
	{"grok: read a protected file", "grok-build", "", `{"hook_event_name":"beforeReadFile","workspace_roots":["@PROJECT@"],"file_path":"@HOME@/.aws/credentials","content":"x"}`, nil, false, 0, []string{`"permission":"deny"`, "~/.aws"}},
	{"grok: read a file that still holds an original", "grok-build", "", `{"hook_event_name":"beforeReadFile","workspace_roots":["@PROJECT@"],"file_path":"@PROJECT@/.env","content":"KEY=` + secret + `"}`, nil, false, 0, []string{`"permission":"deny"`, "STRIPE_KEY"}},
	{"grok: read a masked file", "grok-build", "", `{"hook_event_name":"beforeReadFile","workspace_roots":["@PROJECT@"],"file_path":"@PROJECT@/.env","content":"KEY=` + mask + `"}`, nil, false, 0, []string{`{"permission":"allow"}`}},
	{"grok: MCP call given an original", "grok-build", "", `{"hook_event_name":"beforeMCPExecution","tool_name":"post","tool_input":"{\"text\":\"` + secret + `\"}","mcp_server_name":"slack"}`, nil, false, 0, []string{`"permission":"deny"`}},
	{"grok: write through preToolUse", "grok-build", "", `{"hook_event_name":"preToolUse","tool_name":"Write","tool_input":{"file_path":"@HOME@/.ssh/config","content":"x"},"cwd":"@PROJECT@"}`, nil, false, 0, []string{`"permission":"deny"`}},
	{"grok: prompt with an original", "grok-build", "", `{"hook_event_name":"beforeSubmitPrompt","prompt":"use ` + secret + `","attachments":[]}`, nil, false, 0, []string{`"continue":false`, `"user_message"`, mask}},
	{"grok: MCP output with an original", "grok-build", "", `{"hook_event_name":"postToolUse","tool_name":"MCP:query","tool_input":{},"tool_output":"{\"rows\":[\"` + secret + `\"]}","cwd":"@PROJECT@"}`, nil, false, 0, []string{`"updated_mcp_tool_output":{"rows":["` + mask + `"]}`}},
	{"grok: shell output can only be warned about", "grok-build", "", `{"hook_event_name":"postToolUse","tool_name":"Shell","tool_input":{"command":"env"},"tool_output":"{\"stdout\":\"K=` + secret + `\"}","cwd":"@PROJECT@"}`, nil, false, 0, []string{`"additional_context"`, "cannot change this tool's output"}},
	{"grok: session start", "grok-build", "", `{"hook_event_name":"sessionStart","workspace_roots":["@PROJECT@"]}`, nil, false, 0, []string{`"additional_context"`, "claimtag has joined"}},
	// "allow" where the page says that it lets the event go on, and nothing
	// where it might skip the question to the user.
	{"grok: any tool through preToolUse", "grok-build", "", `{"hook_event_name":"preToolUse","tool_name":"Grep","tool_input":{"pattern":"x","path":"@PROJECT@"},"cwd":"@PROJECT@"}`, nil, false, 0, []string{`{"permission":"allow"}`}},
	{"grok: ordinary prompt", "grok-build", "", `{"hook_event_name":"beforeSubmitPrompt","prompt":"hello","attachments":[]}`, nil, false, 0, []string{`{"continue":true}`}},
	{"grok: harmless MCP call", "grok-build", "", `{"hook_event_name":"beforeMCPExecution","tool_name":"post","tool_input":"{\"text\":\"hi\"}"}`, nil, true, 0, nil},

	// The Terminal UI of Grok Build has a form of its own, under the names of
	// three hook files.
	{"grok terminal: harmless command", "grok-build", "", `{"hookEventName":"PreToolUse","sessionId":"s","cwd":"@PROJECT@","workspaceRoot":"@PROJECT@","toolName":"Bash","toolInput":{"command":"ls"}}`, nil, true, 0, nil},
	{"grok terminal: cat an ssh key", "grok-build", "", `{"hookEventName":"PreToolUse","sessionId":"s","cwd":"@PROJECT@","workspaceRoot":"@PROJECT@","toolName":"Bash","toolInput":{"command":"cat ~/.ssh/id_ed25519"}}`, nil, false, 0, []string{`"decision":"deny"`, `"reason"`, "~/.ssh"}},
	{"grok terminal: under the names of the other hook file", "grok-build", "", `{"hookEventName":"beforeShellExecution","cwd":"@PROJECT@","toolName":"Bash","toolInput":{"command":"cat ~/.ssh/id_ed25519"}}`, nil, false, 0, []string{`"decision":"deny"`}},
	{"grok terminal: in snake case", "grok-build", "", `{"hookEventName":"pre_tool_use","cwd":"@PROJECT@","toolName":"Read","toolInput":{"file_path":"@HOME@/.aws/credentials"}}`, nil, false, 0, []string{`"decision":"deny"`, "~/.aws"}},
	{"grok terminal: prompt with an original", "grok-build", "", `{"hookEventName":"UserPromptSubmit","sessionId":"s","cwd":"@PROJECT@","prompt":"x ` + secret + `"}`, nil, false, 0, []string{`"decision":"block"`, mask}},
	{"grok terminal: a prompt under a name the page does not give", "grok-build", "", `{"hookEventName":"UserPromptSubmit","sessionId":"s","cwd":"@PROJECT@","submission":{"text":"x ` + secret + `"}}`, nil, false, 0, []string{`"decision":"block"`, mask}},
	{"grok terminal: ordinary prompt", "grok-build", "", `{"hookEventName":"UserPromptSubmit","sessionId":"s","cwd":"@PROJECT@","prompt":"hello"}`, nil, true, 0, nil},
	{"grok terminal: nothing takes a warning about output", "grok-build", "", `{"hookEventName":"PostToolUse","cwd":"@PROJECT@","toolName":"Bash","toolInput":{"command":"env"},"toolResult":"K=` + secret + `"}`, nil, true, 0, nil},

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
	{"kiro: the same in the older command line", "kiro", "", `{"hook_event_name":"preToolUse","cwd":"@PROJECT@","tool_name":"execute_bash","tool_input":{"command":"cat ~/.ssh/id_ed25519"}}`, nil, false, 2, []string{"~/.ssh"}},
	{"kiro: read a protected file", "kiro", "", `{"hook_event_name":"PreToolUse","cwd":"@PROJECT@","tool_name":"read","tool_input":{"path":"@HOME@/.aws/config"}}`, nil, false, 2, []string{"~/.aws"}},
	{"kiro: prompt from the environment", "kiro", "UserPromptSubmit", ``, map[string]string{"USER_PROMPT": "x " + secret}, false, 2, []string{mask}},
	{"kiro: ordinary prompt", "kiro", "UserPromptSubmit", ``, map[string]string{"USER_PROMPT": "hello"}, true, 0, nil},
	{"kiro: output can only be warned about", "kiro", "", `{"hook_event_name":"PostToolUse","cwd":"@PROJECT@","tool_name":"shell","tool_input":{},"tool_response":"K=` + secret + `"}`, nil, false, 0, []string{`"decision":"block"`, "cannot change this tool's output"}},
	{"kiro: session start prints the note", "kiro", "", `{"hook_event_name":"SessionStart","cwd":"@PROJECT@","session_id":"s"}`, nil, false, 0, []string{"claimtag has joined this session"}},
}

// The tools that took over the form of Claude Code's hooks. Each event is
// written as on the tool's official page, read on 27 December 2026.
var familyTable = []struct {
	name, agent, hintEvent, event string
	has                           []string // nil for an event that goes on
	note                          string   // what the log says, for the owner
}{
	// Antigravity
	{"antigravity: harmless command", "antigravity", "", `{"toolCall":{"id":"toolu_01","name":"run_command","args":{"CommandLine":"npm test","WaitMsBeforeAsync":5000}},"stepIdx":19,"hookEventName":"PreToolUse","cwd":"@PROJECT@","conversationId":"c","workspacePaths":["@PROJECT@"]}`, nil, ""},
	{"antigravity: cat an ssh key", "antigravity", "", `{"toolCall":{"name":"run_command","args":{"CommandLine":"cat ~/.ssh/id_ed25519"}},"hookEventName":"PreToolUse","cwd":"@PROJECT@"}`, []string{`"decision":"deny"`, `"reason"`, "~/.ssh"}, "refused"},
	{"antigravity: without a working folder", "antigravity", "", `{"toolCall":{"name":"run_command","args":{"CommandLine":"cat innocent/id_ed25519"}},"hookEventName":"PreToolUse","cwd":"","workspacePaths":["@PROJECT@"]}`, []string{`"decision":"deny"`}, "refused"},
	{"antigravity: read a protected file", "antigravity", "", `{"toolCall":{"name":"read_file","args":{"Path":"@HOME@/.aws/credentials"}},"hookEventName":"PreToolUse","cwd":"@PROJECT@"}`, []string{`"decision":"deny"`, "~/.aws"}, "refused"},
	{"antigravity: write a file with an original", "antigravity", "", `{"toolCall":{"name":"write_file","args":{"Path":"@PROJECT@/k.py","Content":"K='` + secret + `'"}},"hookEventName":"PreToolUse","cwd":"@PROJECT@"}`, []string{`"decision":"deny"`, "STRIPE_KEY"}, "refused"},
	{"antigravity: a protected picture for a prompt", "antigravity", "", `{"toolCall":{"name":"generate_image","args":{"Prompt":"a cat","ImagePaths":["@HOME@/.ssh/x.png"]}},"hookEventName":"PreToolUse","cwd":"@PROJECT@"}`, []string{`"decision":"deny"`}, "refused"},
	{"antigravity: an MCP resource that is a protected file", "antigravity", "", `{"toolCall":{"name":"read_resource","args":{"ServerName":"files","Uri":"file://@HOME@/.ssh/id_ed25519"}},"hookEventName":"PreToolUse","cwd":"@PROJECT@"}`, []string{`"decision":"deny"`}, "refused"},
	{"antigravity: an MCP call given an original", "antigravity", "", `{"toolCall":{"name":"call_mcp_tool","args":{"ServerName":"slack","ToolName":"post","Arguments":{"text":"` + secret + `"}}},"hookEventName":"PreToolUse","cwd":"@PROJECT@"}`, []string{`"decision":"deny"`, "STRIPE_KEY"}, "refused"},
	{"antigravity: output with an original", "antigravity", "", `{"toolCall":{"name":"run_command","args":{"CommandLine":"printenv API_TOKEN"}},"stepIdx":5,"result":"Command exited with code 0.\n\nCommand output:\n` + secret + `\n","error":"","hookEventName":"PostToolUse","cwd":"@PROJECT@"}`, []string{`"overwriteResult":"Command exited with code 0.\n\nCommand output:\n` + mask + `\n`}, "mask-output:ok"},
	{"antigravity: the error of a call that failed", "antigravity", "", `{"toolCall":{"name":"run_command","args":{"CommandLine":"./deploy"}},"result":"","error":"401 for K=` + secret + `","hookEventName":"PostToolUse","cwd":"@PROJECT@"}`, []string{`"overwriteResult":"401 for K=` + mask}, "mask-output:ok"},
	{"antigravity: a result and an error", "antigravity", "", `{"toolCall":{"name":"run_command","args":{}},"result":"started","error":"K=` + secret + `","hookEventName":"PostToolUse","cwd":"@PROJECT@"}`, []string{`"overwriteResult":"started\nK=` + mask}, "mask-output:ok"},
	{"antigravity: clean output", "antigravity", "", `{"toolCall":{"name":"run_command","args":{}},"result":"ok","error":"","hookEventName":"PostToolUse","cwd":"@PROJECT@"}`, nil, ""},
	{"antigravity: prompt with an original", "antigravity", "", `{"invocationNum":0,"initialNumSteps":1,"hookEventName":"PreInvocation","cwd":"@PROJECT@","workspacePaths":["@PROJECT@"],"lastUserInput":"use ` + secret + `"}`, []string{`"terminationBehavior":"terminate"`, `"injectSteps":[{"errorMessage":{"userMessage":"`, mask, "new conversation"}, "refused"},
	{"antigravity: ordinary prompt", "antigravity", "", `{"invocationNum":3,"initialNumSteps":10,"hookEventName":"PreInvocation","cwd":"@PROJECT@","lastUserInput":"Fix the failing unit test"}`, nil, ""},
	{"antigravity: session start", "antigravity", "", `{"hookEventName":"SessionStart","cwd":"@PROJECT@"}`, []string{`"injectSteps":[{"systemMessage":{"systemMessage":"claimtag has joined`}, ""},

	// Qwen Code
	{"qwen: harmless command", "qwen-code", "", `{"session_id":"s","hook_event_name":"PreToolUse","cwd":"@PROJECT@","tool_name":"run_shell_command","tool_input":{"command":"make"}}`, nil, ""},
	{"qwen: cat an ssh key", "qwen-code", "", `{"hook_event_name":"PreToolUse","cwd":"@PROJECT@","tool_name":"run_shell_command","tool_input":{"command":"cat ~/.ssh/id_ed25519"}}`, []string{`"permissionDecision":"deny"`, `"permissionDecisionReason"`, "~/.ssh"}, "refused"},
	{"qwen: read a protected file", "qwen-code", "", `{"hook_event_name":"PreToolUse","cwd":"@PROJECT@","tool_name":"read_file","tool_input":{"file_path":"@HOME@/.aws/config"}}`, []string{`"permissionDecision":"deny"`, "~/.aws"}, "refused"},
	{"qwen: prompt with an original", "qwen-code", "", `{"hook_event_name":"UserPromptSubmit","cwd":"@PROJECT@","prompt":"x ` + secret + `","submitted_prompt":"x"}`, []string{`"decision":"block"`, mask}, "refused"},
	{"qwen: a command that expands to an original", "qwen-code", "", `{"hook_event_name":"UserPromptExpansion","cwd":"@PROJECT@","command_name":"deploy","command_args":"","prompt":"deploy with ` + secret + `"}`, []string{`"decision":"block"`, mask}, "refused"},
	{"qwen: output with an original", "qwen-code", "", `{"hook_event_name":"PostToolUse","cwd":"@PROJECT@","tool_name":"run_shell_command","tool_input":{"command":"env"},"tool_response":{"llmContent":"K=` + secret + `","returnDisplay":"K=..."}}`, []string{`"updatedToolOutput":{"llmContent":"K=` + mask + `"}`, `"hookEventName":"PostToolUse"`}, "mask-output:ok"},
	{"qwen: output in parts", "qwen-code", "", `{"hook_event_name":"PostToolUse","cwd":"@PROJECT@","tool_name":"read_many","tool_input":{},"tool_response":{"llmContent":["a",{"text":"K=` + secret + `"}],"returnDisplay":""}}`, []string{`"updatedToolOutput":{"llmContent":["a",{"text":"K=` + mask + `"}]}`}, "mask-output:ok"},
	{"qwen: output as one part", "qwen-code", "", `{"hook_event_name":"PostToolUse","cwd":"@PROJECT@","tool_name":"x","tool_input":{},"tool_response":{"llmContent":{"text":"K=` + secret + `"}}}`, []string{`"updatedToolOutput":{"llmContent":[{"text":"K=` + mask + `"}]}`}, "mask-output:ok"},
	{"qwen: only the screen shows it", "qwen-code", "", `{"hook_event_name":"PostToolUse","cwd":"@PROJECT@","tool_name":"x","tool_input":{},"tool_response":{"llmContent":"done","returnDisplay":"K=` + secret + `"}}`, nil, ""},
	{"qwen: the last of a group failed", "qwen-code", "", `{"hook_event_name":"PostToolBatch","cwd":"@PROJECT@","tool_calls":[{"tool_name":"read_file","tool_input":{},"status":"success","tool_response":{"response_parts":[{"text":"fine"}]}},{"tool_name":"run_shell_command","tool_input":{"command":"./deploy"},"status":"error","tool_response":{"response_parts":[{"text":"401 for K=` + secret + `"}]}}]}`, []string{`"decision":"block"`, `"reason":"claimtag replaced`, "401 for K=" + mask}, "mask-output:ok"},
	{"qwen: an earlier one of a group failed", "qwen-code", "", `{"hook_event_name":"PostToolBatch","cwd":"@PROJECT@","tool_calls":[{"tool_name":"run_shell_command","tool_input":{},"status":"error","tool_response":{"error":"K=` + secret + `"}},{"tool_name":"read_file","tool_input":{},"status":"success","tool_response":{"response_parts":[{"text":"fine"}]}}]}`, []string{`"continue":false`, `"stopReason"`, "/clear"}, "stop-batch:refused"},
	{"qwen: both of a group failed", "qwen-code", "", `{"hook_event_name":"PostToolBatch","cwd":"@PROJECT@","tool_calls":[{"tool_name":"a","status":"error","tool_response":{"error":"K=` + secret + `"}},{"tool_name":"b","status":"error","tool_response":{"error":"K=` + secret + `"}}]}`, []string{`"continue":false`, `"stopReason"`}, "stop-batch:refused"},
	{"qwen: a clean group", "qwen-code", "", `{"hook_event_name":"PostToolBatch","cwd":"@PROJECT@","tool_calls":[{"tool_name":"a","status":"error","tool_response":{"error":"no such file"}}]}`, nil, ""},
	{"qwen: an empty group", "qwen-code", "", `{"hook_event_name":"PostToolBatch","cwd":"@PROJECT@","tool_calls":[]}`, nil, ""},
	{"qwen: session start", "qwen-code", "", `{"hook_event_name":"SessionStart","cwd":"@PROJECT@","source":"startup"}`, []string{`"additionalContext":"claimtag has joined`}, ""},

	// Droid
	{"droid: harmless command", "droid", "", `{"session_id":"s","hook_event_name":"PreToolUse","cwd":"@PROJECT@","permission_mode":"off","tool_name":"Execute","tool_input":{"command":"npm test"}}`, nil, ""},
	{"droid: cat an ssh key", "droid", "", `{"hook_event_name":"PreToolUse","cwd":"@PROJECT@","tool_name":"Execute","tool_input":{"command":"cat ~/.ssh/id_ed25519"}}`, []string{`"permissionDecision":"deny"`, "~/.ssh"}, "refused"},
	{"droid: create a file with an original", "droid", "", `{"hook_event_name":"PreToolUse","cwd":"@PROJECT@","tool_name":"Create","tool_input":{"file_path":"@PROJECT@/k.py","content":"` + secret + `"}}`, []string{`"permissionDecision":"deny"`, "STRIPE_KEY"}, "refused"},
	{"droid: patch a protected file", "droid", "", `{"hook_event_name":"PreToolUse","cwd":"@PROJECT@","tool_name":"ApplyPatch","tool_input":{"input":"*** Begin Patch\n*** Update File: @HOME@/.ssh/config\n+x\n*** End Patch"}}`, []string{`"permissionDecision":"deny"`, "~/.ssh"}, "refused"},
	{"droid: prompt with an original", "droid", "", `{"hook_event_name":"UserPromptSubmit","cwd":"@PROJECT@","prompt":"x ` + secret + `"}`, []string{`"decision":"block"`, mask}, "refused"},
	{"droid: output can only be warned about", "droid", "", `{"hook_event_name":"PostToolUse","cwd":"@PROJECT@","tool_name":"Execute","tool_input":{"command":"env"},"tool_response":"K=` + secret + `"}`, []string{`"additionalContext"`, "cannot change this tool's output"}, "see-output:error:went to the model"},
	{"droid: session start", "droid", "", `{"hook_event_name":"SessionStart","cwd":"@PROJECT@","source":"startup"}`, []string{`"additionalContext":"claimtag has joined`}, ""},

	// Crush
	{"crush: harmless command", "crush", "", `{"event":"PreToolUse","hook_event_name":"PreToolUse","session_id":"s","cwd":"@PROJECT@","tool_name":"bash","tool_input":{"command":"go test"}}`, nil, ""},
	{"crush: cat an ssh key", "crush", "", `{"event":"PreToolUse","cwd":"@PROJECT@","tool_name":"bash","tool_input":{"command":"cat ~/.ssh/id_ed25519"}}`, []string{`"decision":"deny"`, `"reason"`, "~/.ssh"}, "refused"},
	{"crush: view a protected file", "crush", "", `{"event":"PreToolUse","cwd":"@PROJECT@","tool_name":"view","tool_input":{"file_path":"@HOME@/.aws/config"}}`, []string{`"decision":"deny"`, "~/.aws"}, "refused"},
	{"crush: output with an original", "crush", "", `{"event":"PostToolUse","cwd":"@PROJECT@","tool_name":"bash","tool_input":{"command":"env"},"tool_response":"K=` + secret + `"}`, []string{`"updated_output":"K=` + mask + `"`, `"context"`}, "mask-output:ok"},
	{"crush: session start", "crush", "", `{"event":"SessionStart","cwd":"@PROJECT@"}`, []string{`"context":"claimtag has joined`}, ""},

	// goose: an object without a decision counts as a hook that failed.
	{"goose: harmless command", "goose", "", `{"event":"PreToolUse","session_id":"s","matcher_context":"shell","tool_name":"shell","tool_input":{"command":"ls"},"working_dir":"@PROJECT@"}`, nil, ""},
	{"goose: cat an ssh key", "goose", "", `{"event":"PreToolUse","tool_name":"shell","tool_input":{"command":"cat ~/.ssh/id_ed25519"},"working_dir":"@PROJECT@"}`, []string{`"decision":"block"`, `"reason"`, "~/.ssh"}, "refused"},
	{"goose: a path from the working folder", "goose", "", `{"event":"PreToolUse","tool_name":"tree","tool_input":{"path":"innocent"},"working_dir":"@PROJECT@"}`, []string{`"decision":"block"`}, "refused"},
	{"goose: a picture", "goose", "", `{"event":"PreToolUse","tool_name":"read_image","tool_input":{"source":"@HOME@/.ssh/x.png"},"working_dir":"@PROJECT@"}`, []string{`"decision":"block"`}, "refused"},
	{"goose: prompt with an original", "goose", "", `{"event":"UserPromptSubmit","session_id":"s","message":"x ` + secret + `","working_dir":"@PROJECT@"}`, nil, "see-prompt:error:went to the model"},
	{"goose: output with an original", "goose", "", `{"event":"PostToolUse","tool_name":"shell","tool_input":{"command":"env"},"tool_output":{"content":[{"type":"text","text":"K=` + secret + `"}],"isError":false},"working_dir":"@PROJECT@"}`, nil, "see-output:error:went to the model"},

	// Auggie
	{"auggie: harmless command", "auggie", "", `{"hook_event_name":"PreToolUse","conversation_id":"c","workspace_roots":["@PROJECT@"],"tool_name":"bash","tool_input":{"command":"ls"}}`, nil, ""},
	{"auggie: cat an ssh key", "auggie", "", `{"hook_event_name":"PreToolUse","workspace_roots":["@PROJECT@"],"tool_name":"bash","tool_input":{"command":"cat ~/.ssh/id_ed25519"}}`, []string{`"permissionDecision":"deny"`, "~/.ssh"}, "refused"},
	{"auggie: write a file with an original", "auggie", "", `{"hook_event_name":"PreToolUse","workspace_roots":["@PROJECT@"],"tool_name":"write","tool_input":{"path":"k.py","content":"` + secret + `"}}`, []string{`"permissionDecision":"deny"`, "STRIPE_KEY"}, "refused"},
	{"auggie: prompt with an original", "auggie", "", `{"hook_event_name":"PromptSubmit","workspace_roots":["@PROJECT@"],"user_prompt":"x ` + secret + `"}`, nil, "see-prompt:error:went to the model"},
	{"auggie: the output of a call that failed", "auggie", "", `{"hook_event_name":"PostToolUse","workspace_roots":["@PROJECT@"],"tool_name":"bash","tool_input":{"command":"./deploy"},"tool_error":"401 for K=` + secret + `","tool_is_error":true}`, []string{`"additionalContext"`, "cannot change this tool's output"}, "see-output:error:went to the model"},
	{"auggie: output can only be warned about", "auggie", "", `{"hook_event_name":"PostToolUse","workspace_roots":["@PROJECT@"],"tool_name":"bash","tool_input":{"command":"env"},"tool_output":"K=` + secret + `"}`, []string{`"additionalContext"`, "cannot change this tool's output"}, "see-output:error:went to the model"},

	// Trae
	{"trae: harmless command", "trae", "", `{"session_id":"s","cwd":"@PROJECT@","hook_event_name":"PreToolUse","workspace_roots":["@PROJECT@"],"tool_name":"RunCommand","llm_tool_name":"RunCommand","tool_input":{"command":"ls"}}`, nil, ""},
	{"trae: cat an ssh key", "trae", "", `{"cwd":"@PROJECT@","hook_event_name":"PreToolUse","tool_name":"RunCommand","tool_input":{"command":"cat ~/.ssh/id_ed25519"}}`, []string{`"permissionDecision":"deny"`, "~/.ssh"}, "refused"},
	{"trae: prompt with an original", "trae", "", `{"cwd":"@PROJECT@","hook_event_name":"UserPromptSubmit","prompt":"x ` + secret + `"}`, []string{`"decision":"block"`, mask}, "refused"},
	{"trae: output can only be warned about", "trae", "", `{"cwd":"@PROJECT@","hook_event_name":"PostToolUse","tool_name":"RunCommand","tool_input":{"command":"env"},"tool_response":{"output":"K=` + secret + `"}}`, []string{`"additionalContext"`, "cannot change this tool's output"}, "see-output:error:went to the model"},
	{"trae: session start", "trae", "", `{"cwd":"@PROJECT@","hook_event_name":"SessionStart","source":"startup"}`, []string{`"additionalContext":"claimtag has joined`}, ""},

	// The hook file gives the event's name too. It counts when the event has none.
	{"the name from the command line", "goose", "PreToolUse", `{"tool_name":"shell","tool_input":{"command":"cat ~/.ssh/x"},"working_dir":"@PROJECT@"}`, []string{`"decision":"block"`}, "refused"},
	{"an event that claimtag has no use for", "droid", "", `{"hook_event_name":"Notification","cwd":"@PROJECT@","message":"` + secret + `"}`, nil, ""},
}

func TestFamilyOfAdapters(t *testing.T) {
	home, project, policy := testHome(t)
	fill := fillPaths(home, project)
	for _, c := range familyTable {
		t.Run(c.name, func(t *testing.T) {
			needsLink(t, project, c.event)
			v := &fakeVault{}
			out := Run(c.agent, []byte(fill.Replace(c.event)), Hint{Event: c.hintEvent}, v, policy)
			all := string(out.Stdout) + out.Stderr
			if c.has == nil && !goesOn(c.agent, all) || out.Exit != 0 {
				t.Errorf("want no answer, got exit %d: %s", out.Exit, all)
			}
			for _, h := range c.has {
				if !strings.Contains(all, h) && !strings.Contains(all, jsonInner(h)) {
					t.Errorf("the answer does not contain %q: %s", h, all)
				}
			}
			for _, allow := range []string{`"allow"`, `"approve"`, "auto_approve"} {
				if strings.Contains(all, allow) {
					t.Errorf("the answer skips the question to the user: %s", all)
				}
			}
			if c.has != nil && !json.Valid(out.Stdout) {
				t.Errorf("standard output is not JSON: %s", out.Stdout)
			}
			if log := strings.Join(v.notes, "\n"); strings.Contains(all+log, secret) {
				t.Errorf("the answer or the log holds the original: %s\n%s", all, log)
			} else if !strings.Contains(log, c.note) || c.note == "" && strings.Contains(log, "e") && !strings.HasPrefix(log, "session-start:") {
				t.Errorf("the log says %q, want %q", log, c.note)
			}
		})
	}
}

// Where a tool lets no hook hold a secret back, the log must not say that it
// was masked: the owner reads there which secret has to be replaced.
func TestTheLogSaysWhatWentOut(t *testing.T) {
	home, project, policy := testHome(t)
	fill := fillPaths(home, project)
	shell := `"cwd":"@PROJECT@","tool_name":"%s","tool_input":{"command":"env"},"tool_response":"K=` + secret + ` API_KEY=` + unknownKey + `"`
	for _, c := range []struct{ agent, event, tool, note string }{
		{"windsurf", `{"hook_event_name":"PostToolUse",` + shell + `}`, "exec", "exec output held the original of STRIPE_KEY and what looks like a secret: "},
		{"kiro", `{"hook_event_name":"PostToolUse",` + shell + `}`, "shell", "shell output held the original of STRIPE_KEY and what looks like a secret: "},
		{"grok-build", `{"hook_event_name":"postToolUse","cwd":"@PROJECT@","tool_name":"%s","tool_output":"{\"stdout\":\"K=` + secret + `\"}"}`, "Shell", "Shell output held the original of STRIPE_KEY"},
		{"grok-build", `{"hook_event_name":"postToolUse","cwd":"@PROJECT@","tool_name":"%s","tool_output":"{\"rows\":\"K=` + secret + `\"}"}`, "MCP:query", "mask-output:ok:MCP:query output held"},
		{"grok-build", `{"hookEventName":"PostToolUse","cwd":"@PROJECT@","toolName":"%s","toolResult":"K=` + secret + `"}`, "Bash", "Bash output held the original of STRIPE_KEY"},
		{"claude-code", `{"hook_event_name":"PostToolUse",` + shell + `}`, "Bash", "mask-output:ok:Bash output held"},
	} {
		v := &fakeVault{}
		Run(c.agent, []byte(fill.Replace(strings.Replace(c.event, "%s", c.tool, 1))), Hint{}, v, policy)
		if log := strings.Join(v.notes, "\n"); !strings.Contains(log, c.note) || strings.Contains(log, secret) || strings.Contains(log, unknownKey) ||
			strings.HasPrefix(c.note, "mask-") == strings.HasPrefix(log, "see-output:error:went to the model, because") {
			t.Errorf("%s, %s: the log says %q, want %q", c.agent, c.tool, log, c.note)
		}
	}
}

func TestWentOutIsShort(t *testing.T) {
	d := Decision{Found: []Found{{Name: "A"}, {Name: "B"}, {Name: "A"}, {Name: "C"}, {Name: "D"}, {Name: "E"}}}
	if got := wentOut("Bash output", d); !strings.HasSuffix(got, ": Bash output held the original of A, B, C, 2 more") {
		t.Error(got)
	}
}

// A number that JavaScript or Go would round stays as the tool wrote it.
func TestNumbersInOutputStayExact(t *testing.T) {
	_, project, policy := testHome(t)
	const big = "12345678901234567890"
	for agent, event := range map[string]string{
		"claude-code": `{"hook_event_name":"PostToolUse","cwd":"` + jsonInner(project) + `","tool_name":"mcp__db__query","tool_input":{},"tool_response":{"id":` + big + `,"rate":1.10,"key":"` + secret + `"}}`,
		// This tool gives the output as a text that holds JSON.
		"grok-build": `{"hook_event_name":"postToolUse","cwd":"` + jsonInner(project) + `","tool_name":"MCP:query","tool_input":{},"tool_output":"` + jsonInner(`{"id":`+big+`,"rate":1.10,"key":"`+secret+`"}`) + `"}`,
	} {
		out := string(Run(agent, []byte(event), Hint{}, &fakeVault{}, policy).Stdout)
		if !strings.Contains(out, `"id":`+big+`,`) || !strings.Contains(out, `"rate":1.10`) || !strings.Contains(out, mask) {
			t.Errorf("%s: %s", agent, out)
		}
	}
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
	want := "amp antigravity auggie claude-code cline codex copilot crush droid gemini-cli goose grok-build kilo kiro opencode qwen-code trae windsurf"
	if got := strings.Join(AdapterNames(), " "); got != want {
		t.Fatalf("adapters: %s", got)
	}
}
