package scrub

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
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
	err   error
}

// item is one text of the document.
type item struct {
	start, end int
	value      string // what it stands for, with the originals masked
	masked     bool   // an original was replaced in it
	read       bool   // what looks like a secret in it is taken out
	own        bool   // the service wrote it: only what was found elsewhere is taken out
	turn       bool   // it is a part of the conversation, which grows at its end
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
	own    bool          // what the model said or asked for
	pair   string        // {"name": "DB_PASSWORD", "value": "..."}: the name of the value
	turn   bool          // inside the list of messages
}

// opaque are the fields of the services' own that are left as they are, unless
// an original of the vault is in them. Most hold no text. "thinking" is signed:
// the service refuses it when a letter is different. Three hold logins that the
// user gives the service on purpose, so that it can call an MCP server by
// itself.
var opaque = map[string]bool{"signature": true, "thoughtSignature": true, "thought_signature": true, "encrypted_content": true, "thinking": true,
	"authorization": true, "authorization_token": true, "headers": true, "image_url": true, "file_data": true}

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
				in.turn = true
			case "input", "prompt":
				in.turn, in.is = true, detect.Message // in its short form it is one text
			}
		}
		if !p.free {
			in.opaque = p.opaque || opaque[key]
			in.media = p.media || key == "file_data"
			if at < len(w.doc) && w.doc[at] == '{' {
				switch key {
				case "input", "args", "arguments", "response", "structuredContent", "structured_content", "action":
					in.free = true
				}
			}
		}
		if i = w.space(w.value(at, under, in, depth+1)); i < len(w.doc) && w.doc[i] == ',' {
			i = w.space(i + 1)
		}
	}
	return i + 1
}

// enter reads what an object says about itself, and returns what holds for
// everything in it.
func (w *walker) enter(i int, name string, p place) place {
	h := w.head(i)
	if h.media {
		p.opaque, p.media = true, true
	}
	if f := h.text["filename"]; f != "" && !p.free {
		p.file = f
	}
	if p.free {
		p.pair = h.pair
		return p
	}
	kind := h.text["type"]
	switch {
	case strings.Contains(kind, "tool_result") || strings.HasSuffix(kind, "_output") || name == "functionResponse" ||
		h.text["role"] == "tool" || h.text["role"] == "function":
		// What a tool brought back. The call it answers says where from.
		p.is, p.file, p.own = detect.Whole, "", false
		for _, key := range []string{"tool_use_id", "call_id", "tool_call_id", "id"} {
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
	case h.text["role"] != "":
		p.is = detect.Piece
	}
	if h.args > 0 {
		c := readCall(w.doc[h.args:w.skip(h.args)])
		for _, key := range []string{"id", "call_id"} {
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

// head is what an object says about itself.
type head struct {
	text  map[string]string
	args  int // where the arguments of a call begin
	media bool
	pair  string
}

func (w *walker) head(i int) head {
	h := head{text: map[string]string{}}
	pairs := map[string]string{}
	for i = w.space(i + 1); i < len(w.doc) && w.doc[i] == '"'; {
		end := stringEnd(w.doc, i)
		key := string(w.doc[i+1 : end-1])
		at := w.space(w.space(end) + 1)
		next := w.skip(at)
		if at < len(w.doc) && w.doc[at] == '"' && next-at < 300 {
			value := unquote(w.doc[at:next])
			switch key {
			case "type", "role", "id", "call_id", "tool_use_id", "tool_call_id", "name", "filename":
				h.text[key] = value
			case "media_type", "mimeType", "mime_type":
				h.media = h.media || !strings.HasPrefix(value, "text/") && !strings.HasSuffix(value, "json") && !strings.HasSuffix(value, "xml")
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

// readCall works out which file or command a tool was called with. Its
// arguments are an object, or a string that holds one.
func readCall(raw []byte) call {
	if len(raw) > 1<<20 {
		return call{is: detect.Whole}
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return call{is: detect.Whole}
	}
	if s, ok := v.(string); ok {
		v = nil
		if json.Unmarshal([]byte(s), &v) != nil {
			v = map[string]any{"command": s}
		}
	}
	args, _ := v.(map[string]any)
	var command string
	var paths []string
	search := false
	for key, v := range args {
		switch key {
		case "pattern", "regex", "query":
			search = true
		case "command", "cmd", "script":
			switch t := v.(type) {
			case string:
				command = t
			case []any:
				for _, part := range t {
					if s, ok := part.(string); ok {
						command += s + " "
					}
				}
			}
		case "file_path", "path", "absolute_path", "filePath", "file", "filename", "target_file", "notebook_path":
			if s, ok := v.(string); ok {
				paths = append(paths, s)
			}
		}
	}
	file, is := hook.Source(command, paths, search)
	return call{file, is}
}

// text adds the string at doc[start:end].
func (w *walker) text(start, end int, name string, p place) {
	raw := w.doc[start+1 : end-1]
	if len(raw) < minText {
		return
	}
	value := string(unescape(nil, raw))
	if p.media {
		if data := unpack(value); data != nil {
			if w.err = w.s.file(p.file, data); w.err != nil {
				return
			}
		}
	}
	opt := w.s.options()
	opt.Name = p.file
	if whole[name] && !p.opaque {
		opt.Is = p.is
		if !p.own {
			w.watched(value, p, &opt)
		}
	}
	if !p.free {
		name = "" // a name that the service gave it
	}
	w.add(item{start: start, end: end, turn: p.turn, own: p.own, value: value, read: !p.opaque && !w.s.KnownOnly, name: name, opt: opt})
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
		w.add(item{start: start, end: end, turn: p.turn, own: p.own, value: string(unescape(nil, raw)), read: p.free && !w.s.KnownOnly, opt: w.s.options()})
	}
}

// number adds a number. It becomes a string when it is replaced: a mask is not
// a number.
func (w *walker) number(start, end int, name string, p place) {
	if end-start >= vault.MinValueLen {
		w.add(item{start: start, end: end, turn: p.turn, own: p.own, value: string(w.doc[start:end]), read: p.free && w.s.Personal && !w.s.KnownOnly, name: name, opt: w.s.options()})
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
