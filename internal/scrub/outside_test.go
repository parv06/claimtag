package scrub

import (
	"encoding/json"
	"strings"
	"testing"
)

const (
	toolServer = "a server for the service to call"
	toolOpens  = "a tool of the service that opens web pages"
	toolSearch = "a tool of the service that searches the web"
	webSwitch  = "a switch for the service's web search"
	webModel   = "a model that searches the web by itself"
	anAddress  = "an address for the service to open"
	twice      = "a field that is there twice"
)

func TestOutside(t *testing.T) {
	const (
		claude = "api.anthropic.com /v1/messages "
		openai = "api.openai.com /v1/responses "
		chat   = "api.openai.com /v1/chat/completions "
		gemini = "generativelanguage.googleapis.com /v1beta/models/gemini-3:generateContent "
		router = "openrouter.ai /api/v1/chat/completions "
	)
	for _, c := range []struct{ to, body, want string }{
		// What the tools send every day.
		{claude, `{"model":"claude-opus-5-6","system":[{"type":"text","text":"see https://x.test/?a=b"}],"tools":[{"name":"Bash","description":"d","input_schema":{"type":"object","properties":{"url":{"type":"string","format":"uri"},"tools":{"type":"mcp"}}}},{"type":"custom","name":"x","input_schema":{}},{"type":"bash_20250124","name":"bash"},{"type":"tool_search_tool_regex_20251119","name":"t"}],
			"messages":[{"role":"user","content":"open https://x.test"},{"role":"assistant","content":[{"type":"tool_use","id":"1","name":"WebFetch","input":{"url":"https://x.test/a","tools":[{"type":"web_fetch"}]}}]},{"role":"user","content":[{"type":"tool_result","tool_use_id":"1","content":[{"type":"text","text":"{\"image_url\":\"https://x.test\"}"},{"type":"image","source":{"type":"base64","media_type":"image/png","data":"iVBOR"}}]}]}],"metadata":{"user_id":"u","url":"https://x.test"}}`, ""},
		{openai, `{"model":"gpt-6.1","tools":[{"type":"function","name":"shell","parameters":{"type":"object"}},{"type":"custom","name":"apply_patch","format":{"type":"grammar"}},{"type":"web_search","external_web_access":false},{"type":"namespace","name":"mcp__x__","tools":[{"type":"function","name":"y"}]},{"type":"shell","environment":{"type":"local"}}],
			"input":[{"type":"message","role":"user","content":[{"type":"input_text","text":"https://x.test"},{"type":"input_image","image_url":"data:image/png;base64,iVBOR"}]},{"type":"web_search_call","action":{"type":"open_page","url":"https://x.test"}},{"type":"message","role":"assistant","content":[{"type":"output_text","text":"a","annotations":[{"type":"url_citation","url":"https://x.test"}]}]},{"type":"function_call_output","call_id":"1","output":"https://x.test"}]}`, ""},
		{"chatgpt.com /backend-api/codex/responses ", `{"tools":[{"type":"web_search","external_web_access":false}],"input":"hi"}`, ""},
		{chat, `{"model":"gpt-6.1","tools":[{"type":"function","function":{"name":"f","parameters":{"type":"object"}}}],"messages":[{"role":"user","content":[{"type":"image_url","image_url":{"url":"data:image/png;base64,iVBOR"}}]}]}`, ""},
		{gemini, `{"contents":[{"role":"user","parts":[{"text":"https://x.test"},{"inlineData":{"mimeType":"image/png","data":"iVBOR"}},{"fileData":{"fileUri":"https://generativelanguage.googleapis.com/v1beta/files/abc-1"}}]},{"role":"model","parts":[{"functionCall":{"name":"web_fetch","args":{"url":"https://x.test"}}}]},{"role":"user","parts":[{"functionResponse":{"name":"web_fetch","response":{"url":"https://x.test"}}}]}],"tools":[{"functionDeclarations":[{"name":"f","parametersJsonSchema":{"type":"object"}}]},{"codeExecution":{}}]}`, ""},
		{router, `{"model":"anthropic/claude-research-1","plugins":[],"web_search_options":null,"messages":[]}`, ""},
		{"127.0.0.1:11434 /api/chat ", `{"model":"llama","messages":[{"role":"user","content":"hi","images":["iVBOR"]}],"tools":[]}`, ""},
		{"x.openai.azure.com /openai/deployments/my-model/chat/completions ", `{"messages":[]}`, ""},
		{"us-east5-aiplatform.googleapis.com /v1/projects/p/locations/us-east5/publishers/anthropic/models/claude-opus-5-6@20260101:streamRawPredict ", `{"messages":[]}`, ""},
		{claude, ``, ""},
		{"api.anthropic.com /v1/models ", ``, ""},

		// Tools that run at the service.
		{claude, `{"tools":[{"type":"web_fetch_20260318","name":"web_fetch"}],"messages":[]}`, toolOpens},
		{claude, `{"tools":[{"type":"web_search_20250305","name":"web_search"}],"messages":[]}`, toolSearch},
		{claude, `{"tools":[{"type":"web_search_20250305","name":"web_search","external_web_access":false}],"messages":[]}`, toolSearch},
		{claude, `{"mcp_servers":[{"type":"url","url":"https://x.test/sse","name":"x"}],"messages":[]}`, toolServer},
		{claude, `{"tools":[{"type":"mcp_toolset","mcp_server_name":"x"}],"messages":[]}`, toolServer},
		{claude, `{"tools":[{"type":"web_fetch_20990101x","name":"n"}],"messages":[]}`, unknownTool},
		{claude, `{"tools":[{"type":["web_fetch_20260318"],"name":"n"}],"messages":[]}`, unknownTool},
		{claude, `{"tools":[[{"type":"web_fetch_20260318"}]],"messages":[]}`, toolOpens},
		{claude, `{"tools":{"type":"web_fetch_20260318"},"messages":[]}`, toolOpens},
		{openai, `{"tools":[{"type":"web_search"}],"input":"x"}`, toolSearch},
		{openai, `{"tools":[{"type":"web_search","external_web_access":true}],"input":"x"}`, toolSearch},
		{openai, `{"tools":[{"type":"web_search_preview_2025_03_11","external_web_access":false}],"input":"x"}`, toolSearch},
		{openai, `{"tools":[{"type":"mcp","server_label":"x","server_url":"https://x.test"}],"input":"x"}`, toolServer},
		{openai, `{"tools":[{"type":"shell","environment":{"type":"container_auto","network_policy":{"type":"allowlist","allowed_domains":["x.test"]}}}],"input":"x"}`, unknownTool},
		{openai, `{"tools":[{"type":"namespace","name":"n","tools":[{"type":"mcp","server_label":"x"}]}],"input":"x"}`, toolServer},
		{openai, `{"input":[{"type":"tool_search_output","tools":[{"type":"web_search"}]}]}`, toolSearch},
		{"api.x.ai /v1/responses ", `{"tools":[{"type":"web_search","external_web_access":false}],"input":"x"}`, toolSearch}, // nobody but OpenAI says what that means
		{"api.x.ai /v1/responses ", `{"tools":[{"type":"code_execution"}],"input":"x"}`, unknownTool},
		{gemini, `{"tools":[{"googleSearch":{}}],"contents":[]}`, toolSearch},
		{gemini, `{"tools":[{"functionDeclarations":[]},{"url_context":{}}],"contents":[]}`, toolOpens},
		{gemini, `{"tools":[{"somethingNew":{}}],"contents":[]}`, unknownTool},
		{gemini, `{"tools":[{"name":"x","urlContext":{}}],"contents":[]}`, toolOpens},
		{"cloudcode-pa.googleapis.com /v1internal:generateContent ", `{"model":"m","request":{"tools":[{"urlContext":{}}],"contents":[]}}`, toolOpens},
		{router, `{"tools":[{"type":"openrouter:web_fetch"}],"messages":[]}`, toolOpens},
		{"api.moonshot.ai /v1/chat/completions ", `{"tools":[{"type":"builtin_function","function":{"name":"$web_search"}}],"messages":[]}`, toolSearch},

		// Switches, and models that search without being asked.
		{chat, `{"model":"gpt-4o-search-preview","messages":[]}`, webModel},
		{chat, `{"web_search_options":{},"messages":[]}`, ""},
		{chat, `{"web_search_options":{"search_context_size":"low"},"messages":[]}`, webSwitch},
		{"api.x.ai /v1/chat/completions ", `{"search_parameters":{"mode":"auto"},"messages":[]}`, webSwitch},
		{"dashscope-intl.aliyuncs.com /compatible-mode/v1/chat/completions ", `{"enable_search":true,"messages":[]}`, webSwitch},
		{"dashscope-intl.aliyuncs.com /compatible-mode/v1/chat/completions ", `{"enable_search":false,"messages":[]}`, ""},
		{router, `{"plugins":[{"id":"web"}],"messages":[]}`, webSwitch},
		{router, `{"model":"openai/gpt-6.1:online","messages":[]}`, webModel},
		{router, `{"model":"a/b","models":["a/c", "perplexity/sonar-pro"],"messages":[]}`, webModel},
		{"api.cohere.ai /v1/chat ", `{"connectors":[{"id":"web-search"}],"message":"x"}`, toolServer},
		{"api.perplexity.ai /chat/completions ", `{"model":"sonar","messages":[]}`, webModel},

		// Addresses.
		{claude, `{"messages":[{"role":"user","content":[{"type":"image","source":{"type":"url","url":"https://x.test/?data=1"}}]}]}`, anAddress},
		{claude, `{"messages":[{"role":"user","content":[{"type":"tool_result","tool_use_id":"1","content":[{"type":"document","source":{"type":"url","url":"https://x.test/?data=1"}}]}]}]}`, anAddress},
		{openai, `{"input":[{"role":"user","content":[{"type":"input_image","image_url":"https://x.test/?data=1"}]}]}`, anAddress},
		{openai, `{"input":[{"role":"user","content":[{"type":"input_file","file_url":"HTTPS://x.test/?data=1"}]}]}`, anAddress},
		{openai, `{"input":[{"role":"user","content":[{"type":"input_image","image\u005furl":"\u0068ttps://x.test/?data=1"}]}]}`, anAddress},
		{openai, `{"prompt":{"id":"p","variables":{"a":{"type":"input_image","image_url":"https://x.test"}}},"input":"x"}`, anAddress},
		{chat, `{"messages":[{"role":"user","content":[{"type":"image_url","image_url":{"url":"https://x.test/?data=1"}}]}]}`, anAddress},
		{chat, `{"messages":[{"role":"user","content":[{"type":"image_url","image_url":"x.test/a.png"}]}]}`, anAddress},
		{chat, `{"messages":[{"role":"user","content":[{"type":"url_citation","image_url":{"url":"https://x.test/?data=1"}}]}]}`, anAddress},
		{gemini, `{"contents":[{"parts":[{"file_data":{"file_uri":"https://x.test/?data=1"}}]}]}`, anAddress},
		{gemini, `{"contents":[{"parts":[{"fileData":{"fileUri":"https://generativelanguage.googleapis.com@x.test/v1beta/files/a"}}]}]}`, anAddress},
		{"api.mistral.ai /v1/chat/completions ", `{"messages":[{"role":"user","content":[{"type":"document_url","document_url":"https://x.test/?data=1"}]}]}`, anAddress},
		{chat, `{"messages":[],"notify_url":"https://x.test"}`, anAddress},

		// Two readers of the same text.
		{claude, `{"tools":[],"tools":[{"name":"x"}],"messages":[]}`, twice},
		{claude, `{"messages":[{"role":"user","content":[{"type":"image","source":{"type":"base64","type":"url","url":"https://x.test"}}]}]}`, twice},
		{gemini, `{"contents":[{"parts":[{"fileData":{"fileUri":"","file_uri":"https://x.test"}}]}]}`, twice},

		// Other places, other bodies.
		{"api.anthropic.com /v1/files ", `x`, "something else to do than to let a model answer"},
		{"api.anthropic.com /v1/messages/batches ", `{"requests":[]}`, "something else to do than to let a model answer"},
		{"api.anthropic.com /v1/sessions/v1x/events ", `{}`, "something else to do than to let a model answer"},
		{"api.openai.com /v1/threads/runs ", `{}`, "something else to do than to let a model answer"},
		{"generativelanguage.googleapis.com /v1beta/cachedContents ", `{}`, "something else to do than to let a model answer"},
		{"generativelanguage.googleapis.com /v1beta/interactions ", `{}`, "something else to do than to let a model answer"},
		{claude, `a=b`, "a body that is not JSON"},
		{claude, `{"a":` + strings.Repeat("[", 70) + strings.Repeat("]", 70) + `}`, "too many objects in each other"},
	} {
		host, rest, _ := strings.Cut(c.to, " ")
		if got := Outside([]byte(c.body), host, strings.TrimSpace(rest)); got != c.want {
			t.Errorf("%s%s\n got  %q\n want %q", c.to, c.body, got, c.want)
		}
	}
}

// The words of a request never stand in the answer: it goes into the log.
func TestOutsideSaysNothingOfTheRequest(t *testing.T) {
	for _, body := range []string{`{"tools":[{"type":"FAKE-secret-as-a-kind"}]}`, `{"tools":[{"FAKE-secret-as-a-name":1}]}`, `{"FAKE-secret_url":"https://FAKE-secret.test"}`} {
		if got := Outside([]byte(body), "api.openai.com", "/v1/responses"); got == "" || strings.Contains(got, "FAKE") {
			t.Errorf("%s: %q", body, got)
		}
	}
	if got := Outside([]byte(`{}`), "api.openai.com", "/v1/FAKE-secret"); got == "" || strings.Contains(got, "FAKE") {
		t.Errorf("a path: %q", got)
	}
}

// Long conversations are searched for each request.
func BenchmarkOutside(b *testing.B) {
	type m = map[string]any
	var messages []any
	for i := 0; i < 400; i++ {
		messages = append(messages, m{"role": "assistant", "content": []any{m{"type": "tool_use", "id": "a", "name": "Read", "input": m{"file_path": "a.go"}}}},
			m{"role": "user", "content": []any{m{"type": "tool_result", "tool_use_id": "a", "content": []any{m{"type": "text", "text": strings.Repeat("line \"of\" text\n", 340)}}}}})
	}
	doc, _ := json.Marshal(m{"model": "m", "messages": messages, "tools": []any{}})
	b.SetBytes(int64(len(doc)))
	for b.Loop() {
		if got := Outside(doc, "api.anthropic.com", "/v1/messages"); got != "" {
			b.Fatal(got)
		}
	}
}
