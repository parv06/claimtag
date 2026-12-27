package hook

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"claimtag/internal/detect"
)

// Some AI tools start no program for a hook. They load a plugin: a file of
// JavaScript in a folder of theirs. claimtag puts a file there that asks
// "claimtag hook" before and after each step, in a small form of claimtag's own:
// one JSON object is the question, one JSON object the answer. The four tools
// differ in what a plugin may change, and that is decided here. The plugin file
// carries the texts back and forth and judges nothing.
//
// Sources, as read on 27 December 2026: https://opencode.ai/docs/build/plugins/
// and, for version 1, https://opencode.ai/v1/docs/plugins/,
// https://kilo.ai/docs/automate/extending/plugins,
// https://ampcode.com/docs/plugin-api, https://docs.cline.bot/sdk/plugins, and
// where the pages say nothing the public source of the tools.

// question is what a plugin file asks. The short fields come first in it: an
// event that is too large is known by them alone.
type question struct {
	Event  string   `json:"event"`
	Cwd    string   `json:"cwd"`
	Tool   string   `json:"tool"`
	Input  any      `json:"input"`
	Output any      `json:"output"`
	Text   string   `json:"text"`
	Files  []string `json:"files"`
	Parts  []any    `json:"parts"`
	// A request comes as the text that goes out, or as the parts of it that
	// the tool shows.
	Body     *string         `json:"body"`
	Type     string          `json:"type"`
	Messages json.RawMessage `json:"messages"`
	System   json.RawMessage `json:"system"`
}

// plugged says what is known of a tool that loads a plugin.
type plugged struct {
	name string
	// rewrites is set for a tool that takes a changed prompt back. In another
	// one a prompt with a secret in it is stopped.
	rewrites bool
	// fixed are the parts of a request that a plugin is shown and cannot change.
	fixed []string
	// wait is how long an answer may take, in a tool that waits less long than
	// the others.
	wait time.Duration
	// folder gives the argument that names the folder a shell command runs in.
	folder map[string]string
	files  func(home string) Files
	// read sorts the arguments of the tool's own tools, where their form is one
	// of its own. It returns false for any other tool.
	read func(ev *Event, tool string, in any) bool
	// from says of a part of an output which call it is the answer to.
	from func(tool string) func(part map[string]any) (Event, bool)
	// attached is set when a file that the user names with @ stands in a request
	// as a part of its own.
	attached bool
	// later says how a secret that was taken out of a request goes out all the
	// same: in a request that the tool shows to no plugin.
	later func(p Policy, getenv func(string) string) string
}

func init() {
	for _, t := range []plugged{
		{name: "opencode", rewrites: true, folder: map[string]string{"bash": "workdir", "shell": "workdir"}},
		{name: "kilo", rewrites: true, folder: map[string]string{"bash": "workdir", "background_process": "workdir"}},
		{name: "amp", files: ampFiles},
		// Cline gives a hook three seconds, goes on without an answer, and
		// switches a plugin off that was late five times in a row. The plugin
		// gives up before that, and the start of this program is part of its time.
		{name: "cline", fixed: []string{"system"}, wait: 1700 * time.Millisecond, read: clineCall, from: clineParts, attached: true, later: clineSummary},
	} {
		Adapters[t.name] = Adapter{Name: t.name, Parse: t.parse, Render: t.render}
		plugins[t.name] = true
	}
}

var (
	plugins = map[string]bool{} // the tools for which claimtag has a plugin file
	asked   = regexp.MustCompile(`"event": ?"(session|before|after|prompt|request)"`)
)

// Asked names the step about which a plugin of claimtag asks, for the log. No
// word but one of the five can come out of it, whatever the question holds.
func Asked(agent string, raw []byte) string {
	if m := asked.FindSubmatch(raw); plugins[agent] && m != nil {
		return string(m[1])
	}
	return ""
}

func (t plugged) parse(raw []byte, hint Hint) (Event, error) {
	var q question
	if err := decode(raw, &q); err != nil {
		return Event{}, err
	}
	ev := Event{Cwd: q.Cwd, Limit: t.wait, Tells: true} // once: see core.js
	name := hint.named(q.Event)
	switch name {
	case "session":
		ev.Kind = SessionStart
	case "before":
		ev.Kind = PreTool
		if t.files != nil {
			ev.Files = t.files(hint.Home)
		}
		t.call(&ev, q.Tool, q.Input)
	case "after":
		ev.Kind = PostTool
		t.call(&ev, q.Tool, q.Input)
		ev.Calls, ev.Output = nil, q.Output
		if t.from != nil {
			ev.Part = t.from(q.Tool)
		}
	case "prompt":
		ev.Kind, ev.Prompt, ev.Parts, ev.Rewrite = Prompt, q.Text, q.Parts, t.rewrites
		if t.files != nil {
			ev.Files = t.files(hint.Home)
		}
		ev.Files.Attached = q.Files
		if !t.rewrites {
			for i, name := range q.Files {
				ev.Files.Attached[i] = fileAddress(name)
			}
			ev.Prompt = strings.Join(append([]string{q.Text}, typedIn(q.Parts)...), "\n")
			ev.Parts = nil
		}
	case "request":
		ev.Kind, ev.Whole = Request, t.whole(q)
		if t.later != nil {
			ev.Whole.Later = func(p Policy) string { return t.later(p, hint.Getenv) }
		}
	default:
		return ev, unknown(name)
	}
	return ev, nil
}

// typedIn are the texts of a prompt that comes in parts.
func typedIn(parts []any) (out []string) {
	for _, part := range parts {
		if one, ok := part.(map[string]any); ok && str(one, "text") != "" {
			out = append(out, str(one, "text"))
		}
	}
	return out
}

func (t plugged) call(ev *Event, tool string, in any) {
	if t.read != nil && t.read(ev, tool, in) {
		return
	}
	guessToolEvent(ev, tool, arguments(in, "input"))
	if argument := t.folder[tool]; argument != "" {
		ev.goesBy(tool, argument)
	}
	if pattern := str(ev.Input, "pattern"); tool == "glob" && pattern != "" {
		ev.Patterns = append(ev.Patterns, from(str(ev.Input, "path"), pattern))
	}
}

// arguments gives the arguments of a call by name. Where a model wrote a text or
// a list in their place, it stands under the name that is given here.
func arguments(in any, name string) map[string]any {
	switch v := in.(type) {
	case nil:
		return map[string]any{}
	case map[string]any:
		return v
	}
	return map[string]any{name: in}
}

func (t plugged) render(ev Event, d Decision) Answer {
	out := map[string]any{}
	if d.Warn != "" {
		out["warn"] = d.Warn
	}
	switch {
	case d.Deny:
		out["deny"] = d.Reason
	case ev.Kind == SessionStart && d.Context != "":
		out["context"] = d.Context
	case !d.Replaced:
	case ev.Kind == PostTool:
		out["output"], out["note"] = d.Output, d.Context
	case ev.Kind == Prompt && ev.Parts != nil:
		out["parts"] = d.Output
	case ev.Kind == Prompt:
		out["text"] = d.OutputText
		if d.Stay != nil {
			out["files"] = d.Stay
		}
	case ev.Kind == Request:
		if changed, ok := d.Output.(map[string]any); ok {
			for name, value := range changed {
				out[name] = value
			}
		}
	}
	if len(out) == 0 {
		return Answer{}
	}
	return jsonAnswer(out)
}

// ---- Amp --------------------------------------------------------------------

// ampFiles are those of https://ampcode.com/docs/customize/agents-md. How far a
// file that such a file names is followed is not said there.
func ampFiles(home string) Files {
	f := Files{Mentions: true, Below: true, Hops: 5, Above: []string{"AGENTS.md", "AGENT.md", "CLAUDE.md"}, Top: []string{".claude/rules/**.md"}}
	f.Exact = append(ownFiles(home, ".config/amp/AGENTS.md", ".config/AGENTS.md"),
		"/etc/ampcode/AGENTS.md", "/Library/Application Support/ampcode/AGENTS.md")
	if dir := os.Getenv("ProgramData"); dir != "" {
		f.Exact = append(f.Exact, strings.TrimRight(dir, `\/`)+"/ampcode/AGENTS.md")
	}
	return f
}

// ---- Cline ------------------------------------------------------------------

// The names under which Cline takes a command or a list of commands.
var clineCommands = []string{"commands", "command", "cmd", "args"}

// clineCall sorts the arguments of Cline's own tools. It takes several commands
// in one call and starts a shell for each, and it takes a text or a list where
// other tools want an object.
func clineCall(ev *Event, tool string, in any) bool {
	switch tool {
	case "read_files":
		guessToolEvent(ev, tool, arguments(in, "files"))
		return true
	case "search_codebase":
		guessToolEvent(ev, tool, arguments(in, "queries"))
		return true
	case "run_commands":
	default:
		return false
	}
	whole := arguments(in, "commands")
	rest := map[string]any{}
	for name, value := range whole {
		if !slices.Contains(clineCommands, name) {
			rest[name] = value
		}
	}
	guessToolEvent(ev, tool, rest)
	ev.Input = whole
	commands := commandsIn(whole, 0)
	ev.Command = strings.Join(commands, "\n")
	if len(commands) < 2 {
		return true
	}
	// A text for a program (<<) may go on in the next command of the list: Cline
	// puts the two together again.
	if strings.Contains(ev.Command, "<<") {
		commands = append(commands, ev.Command)
	}
	for _, command := range commands {
		one := *ev
		one.Command = command
		ev.Calls = append(ev.Calls, one)
	}
	return true
}

// commandsIn returns the commands of a call: each is a text for a shell, or the
// name of a program with its arguments.
func commandsIn(in any, depth int) (out []string) {
	if depth > 4 {
		return nil
	}
	switch v := in.(type) {
	case string:
		return []string{v}
	case []any:
		for _, one := range v {
			out = append(out, commandsIn(one, depth+1)...)
		}
	case map[string]any:
		words, _ := v["args"].([]any)
		if command := str(v, "command"); command != "" && len(words) > 0 {
			line := []string{command}
			for _, word := range words {
				line = append(line, fmt.Sprint(word))
			}
			return []string{quoteWords(line)}
		}
		for _, name := range clineCommands[:3] {
			out = append(out, commandsIn(v[name], depth+1)...)
		}
	}
	return out
}

// lineSpan is what Cline puts behind the path of a file that it read in part.
var lineSpan = regexp.MustCompile(`:[0-9]+-(?:[0-9]+|EOF)$`)

// clineParts knows the answers of a call that reads several files or runs
// several commands: a list, in which each has its own path or command.
func clineParts(tool string) func(map[string]any) (Event, bool) {
	switch tool {
	case "read_files":
		return func(part map[string]any) (Event, bool) {
			path := lineSpan.ReplaceAllString(str(part, "query"), "")
			return Event{Paths: []string{path}}, path != ""
		}
	case "run_commands":
		return func(part map[string]any) (Event, bool) {
			command := str(part, "query")
			return Event{Command: command}, command != ""
		}
	}
	return nil
}

// ClineSettings is the file in which Cline keeps the settings for all projects.
func ClineSettings(home string, getenv func(string) string) string {
	set := func(name string) string {
		if at := strings.TrimSpace(getenv(name)); filepath.IsAbs(at) {
			return at
		}
		return ""
	}
	if file := set("CLINE_GLOBAL_SETTINGS_PATH"); file != "" {
		return file
	}
	data := set("CLINE_DATA_DIR")
	if data == "" {
		data = filepath.Join(cmp.Or(set("CLINE_DIR"), filepath.Join(home, ".cline")), "data")
	}
	return filepath.Join(data, "settings", "global-settings.json")
}

// ClineShortens says of the content of that file whether Cline cuts a
// conversation that gets too long by itself, or leaves it alone. Otherwise it
// has the model write a summary of it.
func ClineShortens(raw []byte) bool {
	set := object(string(raw))
	return set["compactionStrategy"] == "basic" || set["compactionEnabled"] == false
}

// clineSummary is about that summary. Cline makes the request for it from the
// conversation as it was before any plugin, and shows it to none.
func clineSummary(p Policy, getenv func(string) string) string {
	file := ClineSettings(p.Home, getenv)
	if raw, _ := os.ReadFile(file); ClineShortens(raw) {
		return ""
	}
	return fmt.Sprintf(`claimtag takes that out of every request that it sees. But when a conversation gets too long, Cline has the model write a summary of it, in a request that no plugin sees. Choose "Truncation" for that in Cline's settings, or run "claimtag agents install cline --user", which puts "compactionStrategy": "basic" into %s.`, p.show(file))
}

// severally judges a call that runs several commands, each in a shell of its
// own: a "cd" in one does not move the next.
func severally(ev Event, v Vault, p Policy) Decision {
	for _, one := range ev.Calls {
		one.Calls = nil
		if d := Decide(one, v, p); d.Deny {
			return d
		}
	}
	return Decision{}
}

// ---- what goes along with a prompt --------------------------------------------

// attachments says which of the files that go with a prompt may stay in it. The
// AI tool puts such a file into the conversation by itself and shows it to no
// hook, so one on the protected list stays out, and so does one with a secret in
// it. The model is told, and can open the second kind with a tool.
func attachments(ev Event, v Vault, p Policy) (stay, notes []string, d Decision) {
	r := newFileCheck(ev, v, p)
	stay = []string{}
	files := 0
	for _, name := range ev.Files.Attached {
		note := ""
		if scheme := addressScheme(name); scheme == "data" {
			if text, ok := textOfAddress(name); ok {
				if what, seen := r.text([]byte(text), ""); what != "" {
					note = fmt.Sprintf("claimtag took an attached text out of this prompt: it holds %s. Ask the user to save it in a file, if you need it: what one of your tools reads from a file is masked.", what)
					d.Found, d.Hidden = append(d.Found, seen.Found...), append(d.Hidden, seen.Hidden...)
				}
			}
		} else if scheme == "" || scheme == "file" {
			path := filepath.Clean(mentionedFile(p.absolute(name, ev.Cwd)))
			info, err := os.Stat(path)
			switch prot, _ := p.touches(path, ev.Cwd); {
			case prot != "":
				note = takenProtected(p.show(path))
				v.Note("mask-prompt", "ok", "a file on the protected list was taken out of the prompt: "+p.show(prot))
			case err != nil || !info.Mode().IsRegular(): // a folder is put in as a list of names
			default:
				if files++; files > maxInserted || info.Size() > int64(r.left) {
					note = fmt.Sprintf("claimtag took the file %s out of this prompt: there was too much in the files of the prompt to check all of it in time. Open the file with one of your tools.", p.show(path))
					v.Note("mask-prompt", "ok", "a file was taken out of the prompt, because there was too much to check")
				} else if what, seen := r.file(path); what != "" {
					note = fmt.Sprintf("claimtag took the file %s out of this prompt: it holds %s, and nothing can be masked in a file that goes along with a prompt. Open the file with one of your tools: what claimtag finds in it is masked then.", p.show(path), what)
					d.Found, d.Hidden = append(d.Found, seen.Found...), append(d.Hidden, seen.Hidden...)
				}
			}
		}
		if note == "" {
			stay = append(stay, name)
			continue
		}
		notes = append(notes, "["+note+"]")
	}
	return stay, notes, d
}

func takenProtected(file string) string {
	return fmt.Sprintf("claimtag took %s out of this prompt: it is on the protected list. Do not try another way to read it; ask the user if it is really needed.", file)
}

var schemeOf = regexp.MustCompile(`^([A-Za-z][A-Za-z0-9+.-]+):`)

// addressScheme returns the first word of an address, or "" for a path. One
// letter is the name of a disk.
func addressScheme(s string) string {
	if m := schemeOf.FindStringSubmatch(s); m != nil {
		return strings.ToLower(m[1])
	}
	return ""
}

// textOfAddress returns the text that stands in a "data:" address, unless that
// is no text.
func textOfAddress(s string) (string, bool) {
	head, data, ok := strings.Cut(s, ",")
	if !ok || addressScheme(s) != "data" {
		return "", false
	}
	raw := []byte(data)
	if plain, err := url.PathUnescape(data); err == nil {
		raw = []byte(plain)
	}
	if strings.HasSuffix(strings.ToLower(head), ";base64") {
		out, err := base64.StdEncoding.DecodeString(string(raw))
		if err != nil {
			if out, err = base64.RawStdEncoding.DecodeString(strings.TrimRight(string(raw), "=")); err != nil {
				return "", false
			}
		}
		raw = out
	}
	return string(raw), isText(raw)
}

// toAddress puts another text into a "data:" address.
func toAddress(s, text string) string {
	head, _, _ := strings.Cut(s, ",")
	if strings.HasSuffix(strings.ToLower(head), ";base64") {
		return head + "," + base64.StdEncoding.EncodeToString([]byte(text))
	}
	return head + "," + url.PathEscape(text)
}

func isText(raw []byte) bool {
	return bytes.IndexByte(raw[:min(len(raw), 8192)], 0) < 0 && utf8.Valid(raw)
}

// readHead stands before the content of a file that OpenCode 1 and Kilo Code
// have put into a prompt.
const readHead = "Called the Read tool with the following input: "

// inParts masks a prompt that comes in parts. The content of a file that goes
// with it stands in it already: a line that says which file was read, the
// content, and the file itself.
func inParts(ev Event, v Vault, p Policy) Decision {
	m := newMasking(ev, v, p)
	type place struct {
		at        int
		field     string
		was, text string // before and after the vault was asked
		back      func(string) string
	}
	var places []place
	out := slices.Clone(ev.Parts)
	look := func(at int, field, was string, call Event, back func(string) string) {
		call.Cwd = ev.Cwd
		m.comesFrom(call)
		if call.Kind == Prompt { // typed by the user
			m.is = detect.Message
		}
		text := m.text(was)
		if !m.off {
			m.look(text, "", 0)
		}
		places = append(places, place{at, field, was, text, back})
	}
	var taken []string // the protected files that were in it
	file, prot, told, over := "", "", false, false
	is := func(name string) {
		over = false
		if name != file {
			file, prot, told = name, "", false
			if name != "" {
				prot, _ = p.touches(name, ev.Cwd)
			}
			if prot != "" && !slices.Contains(taken, prot) {
				taken = append(taken, prot)
			}
		}
	}
	// instead puts a note where a protected file or its content stood.
	instead := func(at int) {
		note := "[taken out by claimtag]"
		if !told {
			note, told = "["+takenProtected(p.show(filepath.Clean(p.absolute(file, ev.Cwd))))+"]", true
		}
		old, _ := ev.Parts[at].(map[string]any)
		part := map[string]any{"type": "text", "synthetic": true, "text": note}
		for _, name := range []string{"id", "sessionID", "messageID"} {
			if id, ok := old[name]; ok {
				part[name] = id
			}
		}
		out[at] = part
	}
	for at, one := range ev.Parts {
		part, ok := one.(map[string]any)
		if !ok {
			continue
		}
		text := str(part, "text")
		switch kind := str(part, "type"); {
		case kind == "text" && part["synthetic"] != true:
			is("")
			look(at, "text", text, Event{Kind: Prompt}, nil)
		case kind == "text" && strings.HasPrefix(text, readHead):
			is(str(object(text[len(readHead):]), "filePath"))
			look(at, "text", text, Event{}, nil)
		case kind == "text":
			if file == "" || over {
				is(nextFile(ev.Parts[at+1:]))
			}
			if prot != "" {
				instead(at)
				continue
			}
			call := Event{}
			if file != "" {
				call.Paths = []string{file}
			}
			look(at, "text", text, call, nil)
		case kind == "file":
			address := str(part, "url")
			// A picture or a document that was read comes as its content. The
			// line before it says which file that was.
			read := addressScheme(address) == "data" && file != "" && (!over || part["synthetic"] == true)
			if name := partFile(part); name != "" && !read {
				is(name)
			}
			over = true // what comes next is no content of this file
			if prot != "" {
				instead(at)
				continue
			}
			if inside, ok := textOfAddress(address); ok {
				look(at, "url", inside, Event{Paths: []string{file}}, func(text string) string { return toAddress(address, text) })
			}
		default:
			is("")
			for _, field := range []string{"prompt", "description", "command", "arguments", "content"} {
				if text := str(part, field); text != "" {
					look(at, field, text, Event{Kind: Prompt}, nil)
				}
			}
		}
	}
	replaced := len(taken) > 0
	for _, one := range places {
		text := m.hider.Hide(one.text)
		if text == one.was {
			continue
		}
		if one.back != nil {
			text = one.back(text)
		}
		part, _ := out[one.at].(map[string]any)
		next := make(map[string]any, len(part))
		for name, value := range part {
			next[name] = value
		}
		next[one.field] = text
		out[one.at], replaced = next, true
	}
	m.tooMuch()
	if !replaced {
		return Decision{}
	}
	d := Decision{Replaced: true, Output: out, Found: m.found, Hidden: m.hider.Used()}
	for _, prot := range taken {
		v.Note("mask-prompt", "ok", "a file on the protected list was taken out of the prompt: "+p.show(prot))
	}
	if held := batchLog(d); held != "" {
		v.Note("mask-prompt", "ok", "the prompt held "+held)
	}
	return d
}

// partFile returns the path of the file that a part of a prompt stands for.
func partFile(part map[string]any) string {
	address := str(part, "url")
	switch addressScheme(address) {
	case "file", "":
		if address != "" {
			return fileAddress(address)
		}
	}
	if source, ok := part["source"].(map[string]any); ok && str(source, "path") != "" {
		return str(source, "path")
	}
	return str(part, "filename")
}

// nextFile returns the file that comes next in a prompt, with nothing but texts
// before it that the tool wrote.
func nextFile(parts []any) string {
	for _, one := range parts {
		part, _ := one.(map[string]any)
		switch {
		case str(part, "type") == "file":
			return partFile(part)
		case str(part, "type") != "text" || part["synthetic"] != true || strings.HasPrefix(str(part, "text"), readHead):
			return ""
		}
	}
	return ""
}

// ---- a whole request ------------------------------------------------------------

// Whole is a request to a model as it is about to go out, in a tool that takes a
// changed one back.
type Whole struct {
	// Body is the text of it, and Type its content type; "" is JSON. Body is nil
	// when the tool did not say what goes out.
	Body []byte
	Type string
	// Fields are the parts of a request that the tool gives one by one. Body
	// holds them under their names then, and the answer has those that were
	// changed. Fixed are those of them that the tool takes no change of.
	Fields map[string]json.RawMessage
	Fixed  []string
	// Attached is set when a file that the user named stands in the conversation
	// as a part of its own, with its path and its content.
	Attached bool
	// Later says how a secret that was in it goes out all the same, or "".
	Later func(p Policy) string
}

func (t plugged) whole(q question) *Whole {
	w := &Whole{Type: q.Type, Fixed: t.fixed, Attached: t.attached}
	if q.Body != nil {
		w.Body = append([]byte{}, *q.Body...)
		return w
	}
	for name, value := range map[string]json.RawMessage{"system": q.System, "messages": q.Messages} {
		if len(value) == 0 || string(value) == "null" {
			continue
		}
		if w.Fields == nil {
			w.Fields, w.Type = map[string]json.RawMessage{}, ""
		}
		w.Fields[name] = value
	}
	if w.Fields != nil {
		w.Body = bodyOf(w.Fields)
	}
	return w
}

// bodyOf puts the parts of a request together. The instructions come before the
// conversation, as they do for the model.
func bodyOf(fields map[string]json.RawMessage) (body []byte) {
	for _, name := range []string{"system", "messages"} {
		if value, ok := fields[name]; ok {
			body = append(append(append(append(body, ",\""...), name...), "\":"...), value...)
		}
	}
	body[0] = '{'
	return append(body, '}')
}

// withoutProtected takes the content of protected files out of a conversation:
// {"type": "file", "path": "/home/me/.ssh/config", "content": "..."}. taken are
// the entries of the protected list.
func (p Policy) withoutProtected(messages json.RawMessage, cwd string) (now json.RawMessage, taken []string) {
	var all []any
	if !bytes.Contains(messages, []byte(`"file"`)) || decode(messages, &all) != nil {
		return messages, nil
	}
	for _, one := range all {
		message, _ := one.(map[string]any)
		parts, _ := message["content"].([]any)
		for _, one := range parts {
			part, _ := one.(map[string]any)
			path := str(part, "path")
			if str(part, "type") != "file" || path == "" {
				continue
			}
			if prot := p.protects(p.expand(path, cwd)); prot != "" {
				part["content"] = "[" + takenProtected(p.show(filepath.Clean(p.absolute(path, cwd)))) + "]"
				if !slices.Contains(taken, prot) {
					taken = append(taken, prot)
				}
			}
		}
	}
	if len(taken) == 0 {
		return messages, nil
	}
	return marshal(all), taken
}

// outgoing takes the secrets out of a whole request. What went past every other
// event is in it as well: the output of a command that the user typed, an
// instruction file, the error of a call that failed.
func outgoing(ev Event, v Vault, p Policy) Decision {
	w := ev.Whole
	stop := func(why, log string, d Decision) Decision {
		v.Note("stop-request", "refused", log)
		d.Deny, d.Reason = true, "claimtag stopped this request before it went to the model: "+why
		return d
	}
	switch {
	case w.Body == nil:
		return stop("the AI tool did not show what is in it, so it could not be checked.", "a request came without its content", Decision{})
	case len(w.Body) == 0:
		return Decision{}
	case p.Clean == nil:
		return stop("this claimtag has nothing to check it with.", "a request could not be checked", Decision{})
	}
	body, taken := w.Body, []string(nil)
	if w.Attached && w.Fields != nil {
		fields := maps.Clone(w.Fields)
		if fields["messages"], taken = p.withoutProtected(w.Fields["messages"], ev.Cwd); len(taken) > 0 {
			body = bodyOf(fields)
		}
	}
	clean, hits, hidden, err := p.Clean(body, w.Type)
	if err != nil {
		return stop("it could not be checked, because "+err.Error()+".", "a request could not be checked: "+err.Error(), Decision{})
	}
	if bytes.Equal(clean, w.Body) {
		return Decision{}
	}
	d := Decision{Replaced: true, Hidden: hidden}
	for _, hit := range hits {
		d.Found = append(d.Found, Found{Mask: hit.Mask})
	}
	if w.Fields == nil {
		v.Note("mask-request", "ok", "the request held "+batchLog(d))
		d.Output = map[string]any{"body": string(clean)}
		return d
	}
	var now map[string]json.RawMessage
	if err := json.Unmarshal(clean, &now); err != nil || len(now) != len(w.Fields) {
		return stop("it could not be put together again after a secret was taken out.", "a request could not be put together again", Decision{})
	}
	changed := map[string]any{}
	for name, value := range now {
		if bytes.Equal(bytes.TrimSpace(value), bytes.TrimSpace(w.Fields[name])) {
			continue
		}
		if slices.Contains(w.Fixed, name) {
			held := p.heldBy(w.Fields[name], v)
			return stop(fmt.Sprintf("the instructions that go with it hold %s, and this AI tool lets no plugin change them. They come from its own rules and instruction files, such as AGENTS.md. Take it out of the file and start again; if it is no secret, %s on its line says so.", held.what(), detect.AllowWord),
				"the instructions of a request held "+batchLog(held), held)
		}
		changed[name] = value
	}
	if w.Later != nil && len(changed) > 0 {
		if why := w.Later(p); why != "" {
			holds, held := withNames(d).what(), batchLog(d)
			if len(taken) > 0 {
				file := "a file on the protected list (" + p.show(taken[0]) + ")"
				holds, held = and(holds, file), and(held, file)
			}
			return stop(fmt.Sprintf("the conversation holds %s. %s", holds, why), "the conversation held "+held+", which would go out later in a request that no plugin sees", d)
		}
	}
	for _, prot := range taken {
		v.Note("mask-request", "ok", "a file on the protected list was taken out of the request: "+p.show(prot))
	}
	if held := batchLog(d); held != "" {
		v.Note("mask-request", "ok", "the request held "+held)
	}
	d.Output = changed
	return d
}

func and(one, more string) string {
	if one == "" {
		return more
	}
	return one + ", and " + more
}

// withNames gives a name to originals of which only the mask is known.
func withNames(d Decision) Decision {
	d.Found = slices.Clone(d.Found)
	for i := range d.Found {
		if d.Found[i].Name == "" {
			d.Found[i].Name = "a secret of the vault"
		}
	}
	return d
}

// Outgoing looks at the JSON body of one request, for a caller that has all of
// it. p.Clean is given the body and has what became of it. stopped is the reason
// why the request must not go out.
func Outgoing(body []byte, v Vault, p Policy) (stopped string) {
	return outgoing(Event{Kind: Request, Whole: &Whole{Body: body, Type: "application/json"}}, v, p).Reason
}

// heldBy says what secrets one part of a request holds, by their names.
func (p Policy) heldBy(part json.RawMessage, v Vault) (d Decision) {
	var value any
	if decode(part, &value) == nil {
		for _, text := range stringsIn(value, 0) {
			if len(text) <= MaxText {
				_, found, _ := v.Mask(text)
				d.Found = append(d.Found, found...)
			}
		}
	}
	_, hits, hidden, _ := p.Clean(part, "")
	d.Hidden = hidden
	if len(d.Found) == 0 {
		for _, hit := range hits {
			d.Found = append(d.Found, Found{Name: "a secret of the vault", Mask: hit.Mask})
		}
	}
	return d
}
