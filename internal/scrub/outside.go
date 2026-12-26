package scrub

import (
	"encoding/json"
	"regexp"
	"strings"
)

// Outside says what in a request would have the AI service go out by itself:
// open a web page, fetch a picture from an address, call a server that the
// request names. "" means that nothing would. Whoever can write a request can
// put into such an address what they want to send somewhere, so a program that
// has no network of its own has one through the service.
//
// Tools are taken from a list of those that stay inside, so that a new one that
// goes out is refused until this list knows it. host is the service, path is
// where the request goes there. The answer is made of fixed words and never
// holds a part of the request.
func Outside(doc []byte, host, path string) string {
	if host == "api.perplexity.ai" {
		return "a model that searches the web by itself"
	}
	if len(doc) == 0 {
		return ""
	}
	if !asksModel.MatchString(path) {
		return "something else to do than to let a model answer"
	}
	if !json.Valid(doc) {
		return "a body that is not JSON"
	}
	o := outside{walker: walker{doc: doc}, host: host}
	o.walk(o.space(0), 0, false)
	return o.what
}

// asksModel are the addresses at which a model answers, as the services and the
// tools write them. Files, batches, agents that run at the service and all the
// rest of an API stand elsewhere.
var asksModel = regexp.MustCompile(`^(/[A-Za-z0-9._-]+)*/(v[0-9]+[a-z0-9]*|codex|deployments/[A-Za-z0-9._-]+)/(messages(/count_tokens)?|responses(/compact|/input_tokens)?|(chat/|fim/)?completions|chat|embeddings|embed|rerank)$` +
	`|^/v[0-9]+[a-z0-9]*(/[A-Za-z0-9._-]+)*/(models|tunedModels)/[A-Za-z0-9._@-]+:(generateContent|streamGenerateContent|countTokens|embedContent|batchEmbedContents|rawPredict|streamRawPredict)$` +
	`|^/v1internal:[A-Za-z]+$` +
	`|^/api/(chat|generate|embed|show)$`) // a model on this machine

type outside struct {
	walker
	host string
	what string
}

// staysInside are the kinds of tools that a program runs itself, and, with the
// service that has them, those that work there without a way out. The number of
// a version is cut off.
var staysInside = map[string]string{
	// https://platform.claude.com/docs/en/agents-and-tools/tool-use/tool-reference
	"custom": "", "bash": "", "text_editor": "", "memory": "", "computer": "", "computer_toolset": "", "browser_toolset": "", "wait": "",
	"tool_search_tool_regex": anthropicHost, "tool_search_tool_bm25": anthropicHost, "advisor": anthropicHost,
	"code_execution": anthropicHost, // its container has no network
	// https://developers.openai.com/api/docs/guides/tools
	"function": "", "local_shell": "", "apply_patch": "", "computer_use_preview": "", "namespace": "", "tool_search": "",
	"image_generation": openaiHost, "file_search": openaiHost,
}

const (
	anthropicHost = "api.anthropic.com"
	openaiHost    = "api.openai.com"
	chatgptHost   = "chatgpt.com"
)

// from reports whether the request goes to that service. Codex reaches OpenAI
// under two names.
func (o *outside) from(host string) bool {
	return o.host == host || host == openaiHost && o.host == chatgptHost
}

// goesOut are the known kinds that do go out, for the sentence about them.
var goesOut = map[string]string{
	"web_search": "a tool of the service that searches the web", "web_search_preview": "a tool of the service that searches the web", "web_search_premium": "a tool of the service that searches the web",
	"google_search": "a tool of the service that searches the web", "x_search": "a tool of the service that searches the web", "builtin_function": "a tool of the service that searches the web",
	"web_fetch": "a tool of the service that opens web pages", "url_context": "a tool of the service that opens web pages",
	"mcp": "a server for the service to call", "mcp_toolset": "a server for the service to call", "sse": "a server for the service to call",
}

// geminiInside are the tools of Google's own form, where the name stands for
// the kind: {"functionDeclarations": [...]}.
var geminiInside = map[string]bool{"functiondeclarations": true, "codeexecution": true, "computeruse": true, "filesearch": true}

var geminiOut = map[string]string{"googlesearch": "a tool of the service that searches the web", "googlesearchretrieval": "a tool of the service that searches the web", "enterprisewebsearch": "a tool of the service that searches the web",
	"googlemaps": "a tool of the service that searches the web", "urlcontext": "a tool of the service that opens web pages", "mcpservers": "a server for the service to call"}

// foreign are the names under which the words of the program's own tools stand,
// and what was said about pages that are open already. The service opens
// nothing that is named there.
var foreign = map[string]bool{"input": true, "args": true, "arguments": true, "response": true, "structuredcontent": true, "action": true,
	"inputschema": true, "parameters": true, "parametersjsonschema": true, "outputschema": true, "schema": true, "jsonschema": true, "responseschema": true, "responsejsonschema": true, "inputexamples": true,
	"metadata": true, "clientmetadata": true, "annotations": true, "citations": true, "searchresults": true, "groundingmetadata": true, "citationmetadata": true}

var (
	version       = regexp.MustCompile(`_20[0-9]{6}$|_20[0-9]{2}_[0-9]{2}_[0-9]{2}$`)
	searchesModel = regexp.MustCompile(`(?i):online"?$|(^|[-/"])search([-:"]|$)|(^|[/"])sonar`)
	googleFile    = regexp.MustCompile(`^https://generativelanguage\.googleapis\.com/v1(beta|alpha)?/files/[a-z0-9-]+$`)
)

// deepest is how many objects and lists may stand in each other, not counting
// the words of the program's own tools. A conversation has about ten.
const deepest = 60

// plain writes a field's name in one way: Google takes fileUri and file_uri.
func plain(name string) string {
	return strings.ToLower(strings.ReplaceAll(name, "_", ""))
}

func (o *outside) say(what string) {
	if o.what == "" {
		o.what = what
	}
}

// walk goes through the value at i and returns where it ends. tool: it is an
// entry of a list of tools.
func (o *outside) walk(i, depth int, tool bool) int {
	if depth > deepest {
		o.say("too many objects in each other")
	}
	if o.what != "" || i >= len(o.doc) {
		return len(o.doc)
	}
	switch o.doc[i] {
	case '{':
		return o.object(i, depth, tool)
	case '[':
		i = o.space(i + 1)
		for i < len(o.doc) && o.doc[i] != ']' {
			if i = o.space(o.walk(i, depth+1, tool)); i < len(o.doc) && o.doc[i] == ',' {
				i = o.space(i + 1)
			}
		}
		return i + 1
	case '"':
		return stringEnd(o.doc, i)
	}
	return o.skip(i)
}

// field is one name and value of an object.
type field struct {
	name  string // as it was written
	plain string
	at    int // where the value begins
	next  int // where it ends
}

func (o *outside) object(i, depth int, tool bool) int {
	var fields []field
	seen := map[string]bool{}
	for i = o.space(i + 1); i < len(o.doc) && o.doc[i] == '"'; {
		end := stringEnd(o.doc, i)
		name := unquote(o.doc[i:end])
		at := o.space(o.space(end) + 1) // past the colon
		f := field{name: name, plain: plain(name), at: at, next: o.skip(at)}
		if seen[f.plain] {
			// One program reads the first of the two, another the last.
			o.say("a field that is there twice")
			return len(o.doc)
		}
		seen[f.plain] = true
		fields = append(fields, f)
		if i = o.space(f.next); i < len(o.doc) && o.doc[i] == ',' {
			i = o.space(i + 1)
		}
	}
	if tool {
		o.tool(fields)
	}
	kind := ""
	for _, f := range fields {
		if f.name == "type" {
			kind = o.str(f)
		}
	}
	for _, f := range fields {
		o.look(f, kind, depth)
	}
	return i + 1
}

// str is the string a field holds, or "" when it holds something else.
func (o *outside) str(f field) string {
	if f.at < len(o.doc) && o.doc[f.at] == '"' {
		return unquote(o.doc[f.at:f.next])
	}
	return ""
}

// empty reports whether a field holds nothing: null, false, [], {} or "".
func (o *outside) empty(f field) bool {
	switch text := string(o.doc[f.at:min(f.next, f.at+8)]); text {
	case "null", "false", `""`:
		return true
	default:
		return (text[0] == '[' || text[0] == '{') && o.space(f.at+1) == f.next-1
	}
}

func (o *outside) look(f field, kind string, depth int) {
	if o.what != "" || f.at >= len(o.doc) {
		return
	}
	object := o.doc[f.at] == '{' || o.doc[f.at] == '[' && f.plain != "input" // the list "input" is the conversation at OpenAI
	switch p := f.plain; {
	case foreign[p] && object && !(depth == 0 && p == "input"):
		return
	case p == "tools":
		o.walk(f.at, depth+1, true)
		return
	case p == "model" || p == "models": // the second is a list of others to take in its place
		for _, name := range strings.Split(string(o.doc[f.at:f.next]), ",") {
			if searchesModel.MatchString(strings.Trim(name, " \n\r\t[]")) {
				o.say("a model that searches the web by itself")
			}
		}
	case p == "mcpservers" || p == "serverurl" || p == "connectorid" || p == "connectors":
		if !o.empty(f) {
			o.say("a server for the service to call")
		}
	case p == "websearchoptions" || p == "searchparameters" || p == "enablesearch" || p == "plugins":
		if !o.empty(f) {
			o.say("a switch for the service's web search")
		}
	case strings.HasSuffix(p, "url") || strings.HasSuffix(p, "uri"):
		if (p == "url" || p == "uri") && read[version.ReplaceAllString(kind, "")] {
			return
		}
		if o.opens(f) {
			o.say("an address for the service to open")
		}
	}
	if c := o.doc[f.at]; c == '{' || c == '[' {
		o.walk(f.at, depth+1, false)
	}
}

// read are the kinds of parts that say where something came from.
var read = map[string]bool{"url_citation": true, "web_search_result": true, "web_fetch_result": true, "web_search_result_location": true}

// fetched are the names whose value a service is known to fetch, whatever it
// looks like. Under other names only a whole address counts.
var fetched = map[string]bool{"imageurl": true, "fileurl": true, "fileuri": true, "documenturl": true, "videourl": true, "audiourl": true}

// opens reports whether a field holds an address that the service would open.
// "data:" brings the content along, and a file that was given to Google before
// is named by an address of Google's own.
func (o *outside) opens(f field) bool {
	value := strings.TrimSpace(o.str(f))
	switch {
	case value == "" || len(value) >= 5 && strings.EqualFold(value[:5], "data:") || googleFile.MatchString(value):
		return false
	case fetched[f.plain]:
		return true
	}
	return strings.Contains(value, ":") || strings.HasPrefix(value, "//")
}

// tool looks at one entry of a list of tools.
func (o *outside) tool(fields []field) {
	kind, named := "", false
	for _, f := range fields {
		switch f.name {
		case "type":
			if kind = o.str(f); kind == "" && !o.empty(f) {
				o.say(unknownTool)
			}
		case "name", "function":
			named = true
		}
	}
	if kind == "" {
		for _, f := range fields {
			if what := geminiOut[f.plain]; what != "" {
				o.say(what)
			} else if !named && !geminiInside[f.plain] {
				o.say(unknownTool)
			}
		}
		return
	}
	kind = version.ReplaceAllString(kind, "")
	if host, known := staysInside[kind]; known && (host == "" || o.from(host)) {
		return
	}
	for _, f := range fields {
		switch {
		case kind == "web_search" && o.from(openaiHost) && f.name == "external_web_access" && string(o.doc[f.at:f.next]) == "false":
			return // it reads what OpenAI has stored of the web. "web_search_preview" goes out all the same
		case kind == "shell" && f.name == "environment" && o.doc[f.at] == '{' && o.head(f.at).text["type"] == "local":
			return // the program runs the commands
		}
	}
	if what := goesOut[strings.TrimPrefix(kind, "openrouter:")]; what != "" {
		o.say(what)
		return
	}
	o.say(unknownTool)
}

const unknownTool = "a kind of tool that claimtag does not know"
