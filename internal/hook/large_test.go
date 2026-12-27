package hook

import (
	"encoding/json"
	"strings"
	"testing"
)

// smallVault is a vault that takes no text longer than limit in one call.
type smallVault struct {
	fakeVault
	limit int
}

func (s *smallVault) Mask(text string) (string, []Found, error) {
	if len(text) > s.limit {
		return "", nil, ErrTooLarge
	}
	return s.fakeVault.Mask(text)
}

// A tool's output is masked wherever the original stands: at any depth, and
// in the name of a field as well as in a value.
func TestOutputIsMaskedAtAnyDepthAndInFieldNames(t *testing.T) {
	_, project, policy := testHome(t)
	deep := `"k=` + secret + `"`
	for i := 0; i < 300; i++ {
		deep = `{"a":[` + deep + `]}`
	}
	event := `{"hook_event_name":"PostToolUse","cwd":` + string(mustJSON(project)) + `,"tool_name":"Query","tool_input":{},"tool_response":{"deep":` + deep +
		`,"by_token":{"` + secret + `":"first","` + mask + `":"second","plain":"x"}}}`
	v := &fakeVault{}
	out := Run("claude-code", []byte(event), Hint{}, v, policy).Stdout
	if strings.Contains(string(out), secret) {
		t.Fatalf("the answer holds the original (%d bytes)", len(out))
	}
	var answer struct {
		HookSpecificOutput struct {
			UpdatedToolOutput struct {
				Deep    any               `json:"deep"`
				ByToken map[string]string `json:"by_token"`
			} `json:"updatedToolOutput"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal(out, &answer); err != nil {
		t.Fatalf("the answer: %v", err)
	}
	var whole struct {
		HookSpecificOutput struct {
			UpdatedToolOutput json.RawMessage `json:"updatedToolOutput"`
		} `json:"hookSpecificOutput"`
	}
	json.Unmarshal(out, &whole)
	if n := strings.Count(string(whole.HookSpecificOutput.UpdatedToolOutput), mask); n != 3 {
		t.Errorf("%d masks in the output, want 3: one 300 levels down, and two field names", n)
	}
	// Two names that are one after masking: both values are still there.
	got := answer.HookSpecificOutput.UpdatedToolOutput.ByToken
	if len(got) != 3 || got["plain"] != "x" {
		t.Errorf("the fields of the object: %v", got)
	}
	values := map[string]bool{}
	for _, value := range got {
		values[value] = true
	}
	if !values["first"] || !values["second"] {
		t.Errorf("a value was lost where two names became one: %v", got)
	}
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

// A part of an output that is too large for the vault goes on as it is: the
// rest is still masked, the tool is told, and the log gets a line.
func TestAPartTooLargeToCheckIsSaid(t *testing.T) {
	_, project, policy := testHome(t)
	large := strings.Repeat("x", 500) + secret
	v := &smallVault{limit: 400}
	d := Decide(Event{Kind: PostTool, Tool: "Bash", Cwd: project,
		Output: map[string]any{"stdout": large, "stderr": "k=" + secret}}, v, policy)
	out, _ := d.Output.(map[string]any)
	if !d.Replaced || out["stderr"] != "k="+mask || out["stdout"] != large {
		t.Fatalf("the output: replaced %v, stderr %v", d.Replaced, out["stderr"])
	}
	if !strings.Contains(d.Context, "1 part(s) of this output were too large to check") {
		t.Errorf("the tool is not told: %q", d.Context)
	}
	if !noted(v.notes, "mask-output:error:Bash output: 1 part(s) of more than 8 MiB were not checked") {
		t.Errorf("the log is not told: %q", v.notes)
	}

	// With nothing found in the rest, the log still gets its line.
	v = &smallVault{limit: 400}
	d = Decide(Event{Kind: PostTool, Tool: "Bash", Cwd: project, Output: map[string]any{"stdout": large}}, v, policy)
	if d.Replaced || !noted(v.notes, "mask-output:error:") {
		t.Errorf("replaced %v, notes %q", d.Replaced, v.notes)
	}

	// The same for what a tool is about to write.
	v = &smallVault{limit: 400}
	d = Decide(Event{Kind: PreTool, Tool: "Write", Cwd: project, Texts: []string{large}}, v, policy)
	if d.Deny || !noted(v.notes, "check-input:error:Write input: 1 part(s) of more than 8 MiB were not checked for originals") {
		t.Errorf("deny %v, notes %q", d.Deny, v.notes)
	}
	// And a text that fits is still refused when it holds an original.
	v = &smallVault{limit: 400}
	if d = Decide(Event{Kind: PreTool, Tool: "Write", Cwd: project, Texts: []string{large, "k=" + secret}}, v, policy); !d.Deny {
		t.Error("an original in the second text was let through after a first one that was too large")
	}
	for _, n := range v.notes {
		if strings.Contains(n, secret) {
			t.Errorf("a note holds the original: %s", n)
		}
	}
}

func noted(notes []string, part string) bool {
	for _, n := range notes {
		if strings.Contains(n, part) {
			return true
		}
	}
	return false
}

// An event that is too large to read was not judged at all. Before a tool
// runs, and for a prompt, the answer is a refusal in the tool's own form.
// After a tool has run, the log gets a line.
func TestOversizeEvents(t *testing.T) {
	cut := `,"tool_input":{"file_path":"/p/big","content":"aaaaaaaa`
	for _, c := range []struct {
		agent, hintEvent, head string
		has                    string // in the answer
		exit                   int
		note                   string
	}{
		{"claude-code", "", `{"hook_event_name":"PreToolUse","cwd":"/p","tool_name":"Write"` + cut, `"permissionDecision":"deny"`, 0, "deny-oversize:refused:Write of more than 32 MiB"},
		{"codex", "", `{"hook_event_name":"PreToolUse","cwd":"/p","tool_name":"Write"` + cut, `"permissionDecision":"deny"`, 0, "deny-oversize:refused:"},
		{"copilot", "preToolUse", `{"cwd":"/p","toolName":"create","toolArgs":{"path":"/p/big","file_text":"aaaa`, `"permissionDecision":"deny"`, 0, "deny-oversize:refused:"},
		{"grok-build", "", `{"hook_event_name":"preToolUse","tool_name":"Write"` + cut, `"permission":"deny"`, 0, "deny-oversize:refused:"},
		{"gemini-cli", "", `{"hook_event_name":"BeforeTool","cwd":"/p","tool_name":"write_file"` + cut, `"decision":"deny"`, 0, "deny-oversize:refused:"},
		{"windsurf", "", `{"hook_event_name":"PreToolUse","tool_name":"write"` + cut, `"decision":"block"`, 0, "deny-oversize:refused:"},
		{"kiro", "", `{"hook_event_name":"PreToolUse","cwd":"/p","tool_name":"write"` + cut, "larger than 32 MiB", 2, "deny-oversize:refused:"},
		{"claude-code", "", `{"hook_event_name":"UserPromptSubmit","cwd":"/p","prompt":"aaaaaaa`, `"decision":"block"`, 0, "deny-oversize:refused:a prompt of more than 32 MiB"},
		{"claude-code", "", `{"hook_event_name":"PostToolUse","cwd":"/p","tool_name":"Bash","tool_input":{},"tool_response":{"stdout":"aaaaaa`, "", 0, "mask-output:error:Bash output of more than 32 MiB was not checked"},
		{"antigravity", "PreToolUse", `{"toolCall":{"name":"write_file","args":{"Path":"/p/big","Content":"aaaa`, `"decision":"deny"`, 0, "deny-oversize:refused:"},
		{"qwen-code", "", `{"hook_event_name":"PreToolUse","cwd":"/p","tool_name":"write_file"` + cut, `"permissionDecision":"deny"`, 0, "deny-oversize:refused:"},
		{"qwen-code", "", `{"hook_event_name":"UserPromptSubmit","cwd":"/p","prompt":"aaaaaaa`, `"decision":"block"`, 0, "deny-oversize:refused:a prompt of more than 32 MiB"},
		{"droid", "", `{"hook_event_name":"PreToolUse","cwd":"/p","tool_name":"Create"` + cut, `"permissionDecision":"deny"`, 0, "deny-oversize:refused:"},
		{"crush", "", `{"event":"PreToolUse","cwd":"/p","tool_name":"write"` + cut, `"decision":"deny"`, 0, "deny-oversize:refused:"},
		{"goose", "PreToolUse", `{"session_id":"s","tool_input":{"content":"aaaa`, `"decision":"block"`, 0, "deny-oversize:refused:"},
		{"auggie", "", `{"hook_event_name":"PreToolUse","tool_name":"write"` + cut, `"permissionDecision":"deny"`, 0, "deny-oversize:refused:"},
		{"trae", "", `{"cwd":"/p","hook_event_name":"PreToolUse","tool_name":"Write"` + cut, `"permissionDecision":"deny"`, 0, "deny-oversize:refused:"},
		{"grok-build", "", `{"hookEventName":"PreToolUse","cwd":"/p","toolName":"Write","toolInput":{"content":"aaaa`, `"decision":"deny"`, 0, "deny-oversize:refused:"},
		// A prompt that no hook can stop: only the log can say that nobody looked.
		{"goose", "UserPromptSubmit", `{"session_id":"s","message":"aaaa`, "", 0, "check-prompt:error:a prompt of more than 32 MiB was not checked"},
		{"copilot", "userPromptTransformed", `{"cwd":"/p","transformedPrompt":"aaaa`, "", 0, "check-prompt:error:a prompt of more than 32 MiB was not checked"},
		// What kind of event it is cannot be told: nothing is done, as before.
		{"claude-code", "", `{"tool_input":{"content":"aaaa`, "", 0, ""},
		{"claude-code", "", `not JSON at all`, "", 0, ""},
		{"no-such-tool", "", `{"hook_event_name":"PreToolUse"`, "", 0, ""},
	} {
		v := &fakeVault{}
		out := Oversize(c.agent, []byte(c.head), Hint{Event: c.hintEvent}, v)
		all := string(out.Stdout) + out.Stderr
		if c.has == "" && all != "" || c.has != "" && !strings.Contains(all, c.has) || out.Exit != c.exit {
			t.Errorf("%s %.50s: exit %d, answer %q", c.agent, c.head, out.Exit, all)
		}
		if c.has != "" && c.note != "" && !strings.Contains(all, "larger than 32 MiB") && !strings.Contains(c.note, "mask-output") {
			t.Errorf("%s: the refusal does not say why: %q", c.agent, all)
		}
		if c.note == "" && len(v.notes) != 0 || c.note != "" && !noted(v.notes, c.note) {
			t.Errorf("%s %.50s: notes %q, want %q", c.agent, c.head, v.notes, c.note)
		}
	}
}

func TestTopStrings(t *testing.T) {
	long := strings.Repeat("y", 2000)
	for head, want := range map[string]string{
		`{"a":"1","b":{"x":"deep"},"c":["no"],"d":2,"e":"5","f":"cut off he`: `{"a":"1","e":"5"}`,
		`{"a":"1","long":"` + long + `","z":"26"}`:                           `{"a":"1","z":"26"}`,
		`{"a":"1","b":{"x":"cut`:                                             `{"a":"1"}`,
		`{"a":"1"}`:                                                          `{"a":"1"}`,
		`["a","b"]`:                                                          `{}`,
		``:                                                                   `{}`,
		`{"a"`:                                                               `{}`,
		`{"a":"\u0041\n"}`:                                                   `{"a":"A\n"}`,
	} {
		if got := string(mustJSON(topStrings([]byte(head)))); got != want {
			t.Errorf("%.40s: %s, want %s", head, got, want)
		}
	}
}
