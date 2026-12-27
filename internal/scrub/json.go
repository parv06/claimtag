package scrub

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"encoding/json"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"claimtag/internal/archive"
	"claimtag/internal/detect"
	"claimtag/internal/hook"
	"claimtag/internal/match"
	"claimtag/internal/vault"
)

const (
	// maxTexts is how many values one document may have that are looked at.
	maxTexts = 1 << 20
	// headDepth is how deep an object may stand whose type and role are read
	// before what is in it. A conversation has its messages four deep.
	headDepth = 10
	// minText is the length of the shortest text that is looked at.
	minText = 6
	// maxPath is the length of the longest path or command that is read as one.
	maxPath = 5000
)

// walker goes through a JSON document and collects the texts in it: strings,
// the names of fields, and numbers.
//
// A string is taken as the text it stands for, with its escapes resolved, and
// not as it is written: "\ttoken" is a tab and "token", and holds no "ttoken".
// Where something is found, the whole string is written anew, so the document
// stays valid whatever the secret held.
type walker struct {
	s     *Scrubber
	doc   []byte
	texts []item
	hits  []match.Hit
	calls map[string]call // the calls of tools seen so far, by their id
	read  *call           // what the next text is that an AI tool wrote itself
	err   error
}

// item is one text of the document.
type item struct {
	start, end int
	value      string // what it stands for, with the originals masked
	masked     bool   // an original was replaced in it
	read       bool   // what looks like a secret in it is taken out
	own        bool   // the service wrote it: only what was found elsewhere is taken out
	when       int    // see JSON
	name       string // the name it stands under, where that says something
	opt        detect.Options
}

// call is what a tool was asked to do, as far as it says what came back.
type call struct {
	file string
	is   detect.Extent
}

// place says where in a request the walk is.
type place struct {
	is     detect.Extent // what a text is that stands under a name such as "text"
	file   string        // the file that a tool's output comes from
	free   bool          // inside the arguments or the answer of a tool: the names there are its own
	opaque bool          // not meant for reading: a signature, a picture
	media  bool          // and a file in base64
	data   bool          // a long text here is a file in base64
	own    bool          // what the model said or asked for
	pair   string        // {"name": "DB_PASSWORD", "value": "..."}: the name of the value
	when   int           // when it is looked at: see JSON
	part   string        // the kind of the part of a message that this is a field of
	tool   string        // the tool whose answer this is
	byTool bool          // a text of the user's message that the AI tool put there
	typed  bool          // inside a call that the user wrote, and not the model
}

// opaque are the fields of the services' own that are left as they are, unless
// an original of the vault is in them. Most hold no text. "thinking" and
// "reasoningText" are signed: the service refuses them when a letter is
// different. Three hold logins that the user gives the service on purpose, so
// that it can call an MCP server by itself.
var opaque = map[string]bool{"signature": true, "thoughtSignature": true, "thought_signature": true, "encrypted_content": true, "thinking": true, "reasoningText": true,
	"authorization": true, "authorization_token": true, "headers": true, "image_url": true, "file_data": true, "bytes": true}

// whole are the names under which a message or a tool's output stands.
var whole = map[string]bool{"text": true, "content": true, "output": true, "result": true, "stdout": true, "input": true}

// space returns where the next thing after i begins.
func (w *walker) space(i int) int {
	for i < len(w.doc) && (w.doc[i] == ' ' || w.doc[i] == '\n' || w.doc[i] == '\t' || w.doc[i] == '\r') {
		i++
	}
	return i
}

// value goes through the value at i and returns where it ends.
func (w *walker) value(i int, name string, p place, depth int) int {
	if w.err != nil || i >= len(w.doc) {
		return len(w.doc)
	}
	switch c := w.doc[i]; {
	case c == '{':
		return w.object(i, name, p, depth)
	case c == '[':
		i = w.space(i + 1)
		for i < len(w.doc) && w.doc[i] != ']' {
			if i = w.space(w.value(i, name, p, depth+1)); i < len(w.doc) && w.doc[i] == ',' {
				i = w.space(i + 1)
			}
		}
		return i + 1
	case c == '"':
		end := stringEnd(w.doc, i)
		w.text(i, end, name, p)
		return end
	case c == '-' || c >= '0' && c <= '9':
		end := i + 1
		for end < len(w.doc) && numberByte(w.doc[end]) {
			end++
		}
		w.number(i, end, name, p)
		return end
	}
	for i < len(w.doc) && w.doc[i] >= 'a' && w.doc[i] <= 'z' { // true, false, null
		i++
	}
	return i
}

func (w *walker) object(i int, name string, p place, depth int) int {
	if depth < headDepth {
		p = w.enter(i, name, p)
	}
	i = w.space(i + 1)
	for i < len(w.doc) && w.doc[i] == '"' && w.err == nil {
		end := stringEnd(w.doc, i)
		key := unquote(w.doc[i:end])
		w.key(i, end, p)
		at := w.space(end)
		at = w.space(at + 1) // the colon
		in, under := p, key
		if p.pair != "" && strings.EqualFold(key, "value") {
			under = p.pair
		}
		in.pair = ""
		if depth == 0 {
			switch key {
			case "messages", "contents":
				in.when = conversation
			case "input", "prompt":
				in.when, in.is = conversation, detect.Message // in its short form it is one text
			}
		}
		if !p.free {
			in.opaque = p.opaque || opaque[key]
			in.media = p.media || key == "file_data" || key == "bytes"
			if at < len(w.doc) && w.doc[at] == '{' {
				switch key {
				case "input", "args", "arguments", "response", "structuredContent", "structured_content", "action":
					in.free = true
				}
			}
			under = w.field(key, under, p, &in)
		}
		if i = w.space(w.value(at, under, in, depth+1)); i < len(w.doc) && w.doc[i] == ',' {
			i = w.space(i + 1)
		}
	}
	return i + 1
}

// field is about the parts of a message as AI tools keep them, before they make
// a request of it. It returns the name that the value under key is judged by.
func (w *walker) field(key, name string, p place, in *place) string {
	switch {
	case p.part == "state": // a call in OpenCode and Kilo Code, together with its answer
		switch key {
		case "input", "raw":
			in.is, in.own = detect.Piece, true
		case "metadata":
			in.free = true
		case "error": // what came back instead of an output
			return "output"
		}
	case p.part != "" && p.own && key == "metadata":
		in.opaque = true // what the service said about its words, and wants back as it was
	case p.part == "tool_result" && key == "output", key == "json" && (p.is == detect.Whole || p.is == detect.Secret):
		in.free = true // Cline, and the answer of a tool in Bedrock
	case p.part == "subtask" && key == "prompt": // what OpenCode and Kilo Code hand to an agent
		return "text"
	case p.part == "" && key == "info" && p.when == conversation:
		in.when = beside
	}
	if p.typed {
		switch key {
		case "input", "raw", "args", "arguments":
			in.is, in.own = detect.Message, false
		case "function", "state": // they hold the arguments
		default:
			in.typed = false
		}
	}
	return name
}

// ulid is how OpenCode and Kilo Code number a call that they write into the
// conversation themselves, in the model's name: a command that the user typed
// with ! or a subagent that the user asked for. What stands in it comes from the
// user, and the service has not seen it. No service is known to number its calls
// this way.
var ulid = regexp.MustCompile(`^[0-7][0-9A-HJKMNP-TV-Z]{25}$`)

func typed(h head) bool {
	return (h.args > 0 || h.text["type"] == "tool") && slices.ContainsFunc([]string{"id", "call_id", "toolCallId", "toolUseId", "callID"}, func(key string) bool { return ulid.MatchString(h.text[key]) })
}

// enter reads what an object says about itself, and returns what holds for
// everything in it.
func (w *walker) enter(i int, name string, p place) place {
	h := w.head(i)
	if h.media {
		p.opaque, p.media = true, true
	}
	p.data = p.data || h.data
	if f := h.text["filename"]; f != "" && !p.free {
		p.file = f
	}
	if p.free {
		p.pair = h.pair
		p.oneOf(h.text["query"])
		return p
	}
	if name == "state" && p.part == "tool" {
		c := call{is: detect.Whole}
		if h.args > 0 {
			c = readCall(w.doc[h.args:w.skip(h.args)], p.tool)
		}
		p.is, p.file, p.own, p.part = c.is, c.file, false, "state"
		return p
	}
	kind := strings.ReplaceAll(h.text["type"], "-", "_")
	p.part, p.tool, p.byTool = kind, h.text["tool"], h.byTool
	if h.inner || kind != "" && !h.byTool {
		w.read = nil // what is announced is the very next text
	}
	switch {
	case kind == "file" && h.text["path"] != "": // a file that the user gave to Cline
		p.is, p.file, p.own = detect.Whole, h.text["path"], false
	case strings.Contains(kind, "tool_result") || strings.HasSuffix(kind, "_output") || name == "functionResponse" || name == "toolResult" ||
		h.text["role"] == "tool" || h.text["role"] == "function":
		// What a tool brought back. The call it answers says where from.
		p.is, p.file, p.own, p.tool = detect.Whole, "", false, h.text["toolName"]
		for _, key := range []string{"tool_use_id", "call_id", "tool_call_id", "toolCallId", "toolUseId", "id"} {
			if c, ok := w.calls[h.text[key]]; ok && h.text[key] != "" {
				p.is, p.file = c.is, c.file
				break
			}
		}
		if name == "functionResponse" && p.file == "" {
			c := w.calls["name:"+h.text["name"]]
			p.is, p.file = max(c.is, detect.Whole), c.file
		}
	case h.text["role"] == "user":
		p.is = detect.Message
	case h.text["role"] == "assistant" || h.text["role"] == "model" || kind == "function_call" || strings.HasSuffix(kind, "_call") ||
		strings.HasSuffix(kind, "tool_use") || kind == "reasoning" || name == "functionCall":
		p.is, p.own = detect.Piece, true
		p.opaque = p.opaque || kind == "reasoning" && h.signed
	case h.text["role"] != "":
		p.is = detect.Piece
	}
	if p.own && typed(h) {
		p.own, p.typed = false, true
	}
	if h.args > 0 {
		c := readCall(w.doc[h.args:w.skip(h.args)], h.text["toolName"])
		for _, key := range []string{"id", "call_id", "toolCallId", "toolUseId"} {
			if id := h.text[key]; id != "" {
				w.calls[id] = c
			}
		}
		if id := h.text["name"]; name == "functionCall" && id != "" {
			w.calls["name:"+id] = c // Gemini's calls need not have an id: the last one of this name
		}
	}
	return p
}

// lines is the part of a file that Cline read, after the name of the file.
var lines = regexp.MustCompile(`:\d+-(?:\d+|EOF)$`)

// oneOf narrows down what an answer is from. The tools of Cline read several
// files and run several commands in one call, and put what they were asked for
// beside each result.
func (p *place) oneOf(query string) {
	switch {
	case query == "":
	case p.tool == "read_files":
		p.file, p.is = hook.Source("", []string{lines.ReplaceAllString(query, "")}, false)
	case p.tool == "run_commands" && !strings.Contains(query, "... [command truncated: "):
		p.file, p.is = hook.Source(query, nil, false)
	}
}

// head is what an object says about itself.
type head struct {
	text   map[string]string
	args   int // where the arguments of a call begin
	media  bool
	data   bool // it is about a file that is no text
	pair   string
	inner  bool // the role stands one level further down
	byTool bool // the AI tool wrote this text itself
	signed bool // the service said something about it
}

func (w *walker) head(i int) head {
	h := head{text: map[string]string{}}
	pairs := map[string]string{}
	for i = w.space(i + 1); i < len(w.doc) && w.doc[i] == '"'; {
		end := stringEnd(w.doc, i)
		key := string(w.doc[i+1 : end-1])
		at := w.space(w.space(end) + 1)
		next := w.skip(at)
		if at < len(w.doc) && w.doc[at] == '"' && next-at < maxPath && (key == "path" || key == "query") {
			h.text[key] = unquote(w.doc[at:next])
		}
		if at < len(w.doc) && w.doc[at] == '"' && next-at < 300 {
			value := unquote(w.doc[at:next])
			switch key {
			case "type", "role", "id", "call_id", "tool_use_id", "tool_call_id", "toolCallId", "toolUseId", "callID", "name", "toolName", "tool", "filename":
				h.text[key] = value
			case "media_type", "mimeType", "mime_type":
				h.media = h.media || noText(value)
			case "mediaType", "mime":
				h.data = h.data || noText(value)
			}
			switch key {
			case "name", "key", "Name", "Key", "variable", "id":
				pairs[key] = value
			}
		}
		switch key {
		case "input", "args", "arguments", "action":
			h.args = at
		case "function": // {"id": ..., "type": "function", "function": {"name": ..., "arguments": ...}}
			if at < len(w.doc) && w.doc[at] == '{' {
				h.args = w.head(at).args
			}
		case "info": // OpenCode and Kilo Code: {"info": {"role": ...}, "parts": [...]}
			if at < len(w.doc) && w.doc[at] == '{' && h.text["role"] == "" {
				h.text["role"] = w.head(at).text["role"]
				h.inner = true
			}
		case "synthetic":
			h.byTool = at < len(w.doc) && w.doc[at] == 't'
		case "metadata":
			h.signed = at < len(w.doc) && w.doc[at] == '{' && next-at > len("{}")
		}
		if i = w.space(next); i < len(w.doc) && w.doc[i] == ',' {
			i = w.space(i + 1)
		}
	}
	switch h.text["type"] {
	case "image", "audio", "video", "pdf", "redacted_thinking", "input_image", "input_audio":
		h.media = true
	}
	for _, key := range []string{"name", "key", "Name", "Key", "variable", "id"} {
		if h.pair = pairs[key]; h.pair != "" {
			break
		}
	}
	return h
}

// noText says whether a media type is one of a file that cannot be read as text.
func noText(media string) bool {
	return !strings.HasPrefix(media, "text/") && !strings.HasSuffix(media, "json") && !strings.HasSuffix(media, "xml")
}

// inBase64 says whether a value is a file in base64: an address that holds one,
// or nothing but a long run of its letters.
func inBase64(value string) bool {
	if strings.HasPrefix(value, "data:") {
		return strings.Contains(value[:min(len(value), 300)], ";base64,")
	}
	value = strings.TrimRight(value, "=")
	for i := range len(value) {
		if c := value[i]; !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '+' || c == '/' || c == '-' || c == '_') {
			return false
		}
	}
	return len(value) >= 256
}

// skip returns where the value at i ends, without looking at it.
func (w *walker) skip(i int) int {
	depth := 0
	for i < len(w.doc) {
		switch c := w.doc[i]; c {
		case '"':
			i = stringEnd(w.doc, i)
			if depth == 0 {
				return i
			}
			continue
		case '{', '[':
			depth++
		case '}', ']':
			if depth--; depth < 0 {
				return i // the end of what a number stood in
			}
			if depth == 0 {
				return i + 1
			}
		case ',':
			if depth == 0 {
				return i
			}
		}
		i++
	}
	return i
}

// readCall works out which files or commands a tool was called with. Its
// arguments are an object, or a string that holds one. The tools of Cline take
// a list or a text alone as well: the name of the tool says of what.
func readCall(raw []byte, tool string) call {
	if len(raw) > 1<<20 {
		return call{is: detect.Whole}
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return call{is: detect.Whole}
	}
	if s, ok := v.(string); ok {
		var inner any
		if json.Unmarshal([]byte(s), &inner) == nil {
			v = inner
		} else if clines[tool] == "" {
			v = map[string]any{"command": s}
		}
	}
	args, ok := v.(map[string]any)
	if !ok && clines[tool] != "" {
		args = map[string]any{clines[tool]: v}
	}
	var commands, paths []string
	search := false
	for _, key := range slices.Sorted(maps.Keys(args)) {
		v := args[key]
		switch key {
		case "pattern", "regex", "query", "queries":
			search = true
		case "command", "cmd", "script":
			commands = append(commands, spelled(v, args["args"]))
		case "commands":
			for _, one := range each(v) {
				if o, ok := one.(map[string]any); ok {
					commands = append(commands, spelled(o["command"], o["args"]))
				} else {
					commands = append(commands, spelled(one, nil))
				}
			}
		case "file_path", "path", "absolute_path", "filePath", "file", "filename", "target_file", "notebook_path", "files", "file_paths", "paths":
			for _, one := range each(v) {
				if o, ok := one.(map[string]any); ok {
					one = cmp.Or(o["path"], o["file_path"], o["filePath"])
				}
				if s, _ := one.(string); s != "" {
					paths = append(paths, s)
				}
			}
		}
	}
	file, is := hook.Source(strings.Join(commands, "\n"), paths, search)
	return call{file, is}
}

// clines are the tools of Cline that take their arguments without a name, and
// the name that they stand for.
var clines = map[string]string{"read_files": "files", "run_commands": "commands", "search_codebase": "queries"}

// each returns the values of a list, or the one value that stands in its place.
func each(v any) []any {
	if list, ok := v.([]any); ok {
		return list
	}
	return []any{v}
}

// spelled returns a command as one text. It is given as a text or as a list of
// its words, and what it is called with may stand beside it.
func spelled(command, args any) string {
	var b strings.Builder
	for _, v := range []any{command, args} {
		if list, ok := v.([]any); ok {
			for _, word := range list {
				if s, ok := word.(string); ok {
					b.WriteString(s + " ")
				}
			}
		} else if s, ok := v.(string); ok {
			b.WriteString(s)
			if args != nil {
				b.WriteString(" ")
			}
		}
	}
	return b.String()
}

// text adds the string at doc[start:end].
func (w *walker) text(start, end int, name string, p place) {
	raw := w.doc[start+1 : end-1]
	if len(raw) < minText {
		return
	}
	value := string(unescape(nil, raw))
	if p.data && inBase64(value) {
		p.opaque, p.media = true, true
	}
	if p.media {
		if data := unpack(value); data != nil {
			if w.err = w.s.file(p.file, data); w.err != nil {
				return
			}
		}
	}
	opt := w.s.options()
	opt.Name = p.file
	if (whole[name] || p.typed) && !p.opaque {
		opt.Is = p.is
		if !p.own {
			w.watched(value, p, &opt)
		}
		if p.byTool {
			w.attached(value, &opt)
		}
	}
	if !p.free {
		name = "" // a name that the service gave it
	}
	w.add(item{start: start, end: end, when: p.when, own: p.own, value: value, read: !p.opaque && !w.s.KnownOnly, name: name, opt: opt})
}

// watched is about commands that Claude Code watches in the background. What
// such a command prints goes to the model in messages of its own, several of
// them in one text at times. Each has the number that stood in the answer to
// the call, so it can be judged by the file that the command reads.
func (w *walker) watched(value string, p place, opt *detect.Options) {
	if p.is == detect.Whole || p.is == detect.Secret { // the answer to a call
		if task, ok := strings.CutPrefix(value, "Monitor started (task "); ok {
			w.calls["task:"+task[:max(strings.IndexAny(task, ",) "), 0)]] = call{p.file, p.is}
		}
		return
	}
	for _, about := range strings.Split(value, "<task-notification>")[1:] {
		about, _, _ = strings.Cut(about, "</task-notification>")
		if !strings.Contains(about, "<event>") {
			continue
		}
		_, task, _ := strings.Cut(about, "<task-id>")
		task, _, _ = strings.Cut(task, "</task-id>")
		c := w.calls["task:"+task]
		if opt.Name == "" || !detect.HoldsLogins(opt.Name) {
			opt.Name = c.file
		}
		if opt.Is != detect.Secret {
			opt.Is = max(c.is, detect.Whole)
		}
	}
}

// attached is about a file that the user names in a prompt. OpenCode and Kilo
// Code put it into the message in two texts of their own: the call that reads
// it, in words, and what that returned.
func (w *walker) attached(value string, opt *detect.Options) {
	if before := w.read; before != nil {
		opt.Name, opt.Is = before.file, before.is
	}
	w.read = nil
	if rest, ok := strings.CutPrefix(value, "Called the "); ok && len(value) < maxPath {
		if _, args, ok := strings.Cut(rest, " tool with the following input: "); ok {
			c := readCall([]byte(args), "")
			w.read = &c
		}
	}
}

// unpack returns the file that stands in a request as base64, when it is one
// that can be looked into: an archive, an Office document, plain text. Of
// pictures and sound nothing can be read.
func unpack(value string) []byte {
	if i := strings.Index(value[:min(len(value), 300)], ";base64,"); i >= 0 && strings.HasPrefix(value, "data:") {
		value = value[i+len(";base64,"):]
	}
	for _, sound := range []string{"iVBOR", "/9j/", "R0lGOD", "UklGR", "JVBERi0", "SUQz", "T2dn"} { // PNG, JPEG, GIF, WebP and WAV, PDF, MP3, Ogg
		if strings.HasPrefix(value, sound) {
			return nil
		}
	}
	data, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(value, "="))
	if err != nil {
		data, err = base64.RawURLEncoding.DecodeString(strings.TrimRight(value, "="))
	}
	if err != nil || len(data) < 16 || !archive.Is(data) && !text(data) {
		return nil
	}
	return data
}

// key adds the name of a field.
func (w *walker) key(start, end int, p place) {
	if raw := w.doc[start+1 : end-1]; len(raw) >= vault.MinValueLen {
		w.add(item{start: start, end: end, when: p.when, own: p.own, value: string(unescape(nil, raw)), read: p.free && !w.s.KnownOnly, opt: w.s.options()})
	}
}

// number adds a number. It becomes a string when it is replaced: a mask is not
// a number.
func (w *walker) number(start, end int, name string, p place) {
	if end-start >= vault.MinValueLen {
		w.add(item{start: start, end: end, when: p.when, own: p.own, value: string(w.doc[start:end]), read: p.free && w.s.Personal && !w.s.KnownOnly, name: name, opt: w.s.options()})
	}
}

func (w *walker) add(t item) {
	if len(w.texts) >= maxTexts {
		w.err = ErrTooMany
		return
	}
	if len(t.value) >= vault.MinValueLen {
		masked, hits, open := w.s.Known([]byte(t.value))
		if !open {
			w.err = ErrLocked
			return
		}
		if len(hits) > 0 {
			t.value, t.masked = string(masked), true
			w.hits = append(w.hits, hits...)
		}
	}
	if t.masked || t.read {
		w.texts = append(w.texts, t)
	}
}

func numberByte(c byte) bool {
	return c >= '0' && c <= '9' || c == '.' || c == 'e' || c == 'E' || c == '+' || c == '-'
}

// stringEnd returns the offset just after the quote that closes the string
// which opens at doc[start].
func stringEnd(doc []byte, start int) int {
	for j := start + 1; j < len(doc); {
		k := bytes.IndexAny(doc[j:], "\"\\")
		if k < 0 {
			break
		}
		j += k
		if doc[j] == '"' {
			return j + 1
		}
		j += 2 // a backslash and the character it stands before
	}
	return len(doc)
}

// unquote returns what a JSON string stands for.
func unquote(raw []byte) string {
	if len(raw) < 2 {
		return ""
	}
	return string(unescape(nil, raw[1:len(raw)-1]))
}

// unescape appends the text that the inside of a JSON string stands for. Bytes
// outside ASCII are kept as they are. Half of a surrogate pair, which stands
// for no character, becomes U+FFFD, as the standard library reads it.
func unescape(dst, raw []byte) []byte {
	if bytes.IndexByte(raw, '\\') < 0 {
		return append(dst, raw...)
	}
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if c != '\\' || i+1 >= len(raw) {
			dst = append(dst, c)
			continue
		}
		i++
		switch raw[i] {
		case 'b':
			dst = append(dst, '\b')
		case 'f':
			dst = append(dst, '\f')
		case 'n':
			dst = append(dst, '\n')
		case 'r':
			dst = append(dst, '\r')
		case 't':
			dst = append(dst, '\t')
		case 'u':
			r, ok := hex4(raw, i+1)
			if !ok { // not possible in valid JSON: kept as written
				dst = append(dst, '\\', 'u')
				continue
			}
			i += 4
			if utf16.IsSurrogate(r) {
				low, ok := rune(0), false
				if i+2 < len(raw) && raw[i+1] == '\\' && raw[i+2] == 'u' {
					low, ok = hex4(raw, i+3)
				}
				if pair := utf16.DecodeRune(r, low); ok && pair != utf8.RuneError {
					r = pair
					i += 6
				} else {
					r = utf8.RuneError
				}
			}
			dst = utf8.AppendRune(dst, r)
		default: // a quote, a backslash, a slash
			dst = append(dst, raw[i])
		}
	}
	return dst
}

// hex4 reads the four hex digits at raw[at:].
func hex4(raw []byte, at int) (rune, bool) {
	if at+4 > len(raw) {
		return 0, false
	}
	var r rune
	for _, c := range raw[at : at+4] {
		switch {
		case c >= '0' && c <= '9':
			r = r<<4 | rune(c-'0')
		case c|0x20 >= 'a' && c|0x20 <= 'f':
			r = r<<4 | rune(c|0x20-'a'+10)
		default:
			return 0, false
		}
	}
	return r, true
}

// appendString appends text as a JSON string. Only what JSON requires is
// escaped, so that the rest of a message reads as it did before.
func appendString(dst []byte, text string) []byte {
	const digits = "0123456789abcdef"
	dst = append(dst, '"')
	for i := range len(text) {
		switch c := text[i]; {
		case c == '"' || c == '\\':
			dst = append(dst, '\\', c)
		case c == '\n':
			dst = append(dst, '\\', 'n')
		case c == '\r':
			dst = append(dst, '\\', 'r')
		case c == '\t':
			dst = append(dst, '\\', 't')
		case c < 0x20:
			dst = append(dst, '\\', 'u', '0', '0', digits[c>>4], digits[c&0xf])
		default:
			dst = append(dst, c)
		}
	}
	return append(dst, '"')
}
