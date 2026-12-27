package hook

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
)

// This file is about what Gemini CLI sends to a model beside the conversation.
// No hook is asked about any of it. Seen with version 0.65.0:
//
//   - Where no model is fixed, a small one is asked first which model a prompt
//     should go to. It gets the last turns of the conversation, after the hook
//     BeforeAgent and before BeforeModel. What a command printed that was typed
//     with "!" is among them. So the conversation is looked at in BeforeAgent,
//     from the file in which Gemini CLI keeps it.
//   - When a session begins, and with --list-sessions, an earlier session is
//     summed up from its file. What a hook stopped in that session still stands
//     there. A session that has a summary is not sent. So one that holds a
//     secret gets a line that gives it one: the beginning of its first prompt,
//     which is what Gemini CLI shows for a session without a summary. That is
//     done when a request is stopped, when the session ends, and when the next
//     one begins, for a session that ended without a hook.
//   - Two settings send a file, or what a command printed, before the hook for
//     output is asked: see aside.
//
// And where an editor starts it, with --acp, Gemini CLI runs the hooks for
// prompts and requests and none for tools. The hook for requests is shown texts
// alone. So what tools returned is looked at in the file of the session, too,
// as long as no answer of the model follows: see waiting.

const (
	geminiBack = "Go back to a point before it with /rewind, or start again with /clear; in an editor, start a new conversation. If it was no secret, leave Gemini CLI and go on with CLAIMTAG_HIDE_UNKNOWN=off gemini --resume latest."

	noToolHook = "It is what a tool returned. Where an editor starts Gemini CLI, no hook is asked about that, so claimtag can stop the request and not mask the output. A gate masks it: have the editor start claimtag run --gate -- gemini --acp."

	// Whose text it was, where it is not the output of a command.
	aMessage = "an earlier message"
	anAnswer = "an answer of the model"
)

// geminiSession is the session that a hook is asked about.
func geminiSession(name string) Session {
	if name == "" {
		return Session{} // Gemini CLI keeps no file of it
	}
	read := sync.OnceValue(func() *geminiRecord { return readGemini(name) })
	return Session{
		Unmasked: func() []Event {
			all := append(read().events(), read().waiting()...)
			return all[max(0, len(all)-maxUnmasked):]
		},
		Back: geminiBack,
		Quiet: func(held Decision, v Vault, p Policy) {
			read().quiet(held, v, p, time.Now().Add(quietTime))
		},
	}
}

// geminiEarlier are the sessions of the same project before one that begins.
func geminiEarlier(name string) Session {
	if name == "" {
		return Session{}
	}
	return Session{Quiet: func(_ Decision, v Vault, p Policy) { quietEarlier(name, v, p) }}
}

// quiet keeps an AI tool from sending a session to a model on the side, when
// the session holds a secret. held is what was found in it; without it, the
// session is looked at.
func quiet(ev Event, held Decision, v Vault, p Policy) {
	if ev.Session.Quiet != nil {
		ev.Session.Quiet(held, v, p)
	}
}

// whose names a text of a session for a person.
func whose(tool string) string {
	if tool == aMessage || tool == anAnswer {
		return tool
	}
	return "the output of " + tool
}

// ---- The texts of a conversation

const (
	geminiRan   = "I ran the following shell command:\n```sh\n"
	geminiShown = "\n```\n\nThis produced the following result:\n```\n"
	geminiEnd   = "\n```"
)

// geminiPlain takes back what Gemini CLI does to a text between these lines. It
// also means that a line in the text never begins with a backquote.
var geminiPlain = strings.NewReplacer(`\\`, `\`, "\\`", "`")

// geminiTexts splits a text of the user's side into what a command printed that
// was typed with "!" and the rest. That output is then judged like the output of
// a call: by the command, too. A hook is shown messages that follow one another
// as one text, with nothing between them.
func geminiTexts(text string) (out []Event) {
	plain := func(t string) {
		if strings.TrimSpace(t) != "" {
			out = append(out, Event{Kind: Request, Tool: aMessage, Output: t})
		}
	}
	for {
		before, rest, _ := strings.Cut(text, geminiRan)
		command, printed, ok := strings.Cut(rest, geminiShown)
		if !ok {
			plain(text)
			return out
		}
		command = geminiPlain.Replace(command)
		plain(before)
		plain(command) // it can hold a secret itself
		printed, text, _ = strings.Cut(printed, geminiEnd)
		out = append(out, Event{Kind: PostTool, Tool: typedCommand, Command: command, Output: geminiPlain.Replace(printed)})
	}
}

// ---- The file of a session

// geminiLine is a line in the file of a session: a message, or a change to what
// stands above it. The first line says what session it is. Older versions wrote
// one object of that kind, with all messages in it.
type geminiLine struct {
	ID      any `json:"id"`
	Type    any `json:"type"`
	Content any `json:"content"`

	// The calls that a message of the model asks for, and what came back.
	Calls json.RawMessage `json:"toolCalls"`

	Rewind any         `json:"$rewindTo"`
	Set    *geminiLine `json:"$set"`
	Patch  *struct {
		geminiLine
		Updates []geminiLine `json:"updates"`
		Remove  []any        `json:"removeIds"`
		Order   []any        `json:"orderIds"`
	} `json:"$patch"`

	Session  any          `json:"sessionId"`
	Project  any          `json:"projectHash"`
	Summary  any          `json:"summary"`
	Notes    any          `json:"memoryScratchpad"`
	Messages []geminiLine `json:"messages"`
}

// geminiRecord is a session as its file leaves it.
type geminiRecord struct {
	path string
	said []geminiSaid
	at   map[string]int // the places in said, by the number of a message
	last int            // the place of the last message of the model, or -1

	begun bool // the file says what session it is
	whole bool // all of it was read

	// Gemini CLI sums up a session once. It has done so when there is a summary,
	// or notes of its own that nothing was written after.
	summary, notes bool
}

type geminiSaid struct {
	id, text    string
	user, model bool
	calls       json.RawMessage // of the last message of the model alone
}

func newRecord(path string) *geminiRecord {
	return &geminiRecord{path: path, at: map[string]int{}, last: -1}
}

// geminiText is the text of a message: a string, or a list of parts.
func geminiText(content any) string {
	switch t := content.(type) {
	case string:
		return t
	case []any:
		var b strings.Builder
		for _, part := range t {
			b.WriteString(geminiText(part))
		}
		return b.String()
	case map[string]any:
		return str(t, "text")
	}
	return ""
}

func (r *geminiRecord) line(raw []byte) {
	var l geminiLine
	var other *json.UnmarshalTypeError // one field has another form than usual
	if err := json.Unmarshal(raw, &l); err == nil || errors.As(err, &other) {
		r.add(&l)
	}
}

// add does what Gemini CLI does when it reads a session back.
func (r *geminiRecord) add(l *geminiLine) {
	switch {
	case is(l.Rewind):
		r.notes = false
		at, ok := r.at[l.Rewind.(string)]
		if !ok {
			at = 0
		}
		r.keep(func(i int) bool { return i < at })
	case l.Patch != nil:
		r.notes = false
		for _, one := range append([]geminiLine{l.Patch.geminiLine}, l.Patch.Updates...) {
			id, _ := one.ID.(string)
			if at, ok := r.at[id]; ok && one.Content != nil {
				r.said[at].text = geminiText(one.Content)
			}
		}
		r.keep(func(i int) bool { return !slices.Contains(l.Patch.Remove, any(r.said[i].id)) })
		r.order(l.Patch.Order)
	case is(l.ID):
		r.notes = false
		r.put(l)
	case l.Set != nil:
		if l.Set.Messages != nil {
			r.keep(func(int) bool { return false })
		}
		r.about(l.Set)
	case is(l.Session) && is(l.Project):
		r.begun = true
		r.about(l)
	}
}

func is(v any) bool {
	_, ok := v.(string)
	return ok
}

func (r *geminiRecord) put(l *geminiLine) {
	one := geminiSaid{id: l.ID.(string), text: geminiText(l.Content), user: l.Type == "user", model: l.Type == "gemini"}
	at, ok := r.at[one.id]
	if !ok {
		at = len(r.said)
		r.at[one.id], r.said = at, append(r.said, geminiSaid{})
	}
	if one.model && at >= r.last {
		if r.last >= 0 {
			r.said[r.last].calls = nil // this is the answer to what they returned
		}
		r.last, one.calls = at, l.Calls
	}
	r.said[at] = one
}

func (r *geminiRecord) about(l *geminiLine) {
	for i := range l.Messages {
		if is(l.Messages[i].ID) {
			r.put(&l.Messages[i])
		}
	}
	if s, ok := l.Summary.(string); ok {
		r.summary = s != ""
	}
	if l.Notes != nil {
		r.notes = true
	}
}

func (r *geminiRecord) keep(those func(i int) bool) {
	left := r.said[:0:0]
	for i := range r.said {
		if those(i) {
			left = append(left, r.said[i])
		}
	}
	r.said = left
	r.index()
}

func (r *geminiRecord) index() {
	clear(r.at)
	r.last = -1
	for i := range r.said {
		r.at[r.said[i].id] = i
		if r.said[i].model {
			r.last = i
		}
	}
}

// order puts the messages that it names behind the others.
func (r *geminiRecord) order(ids []any) {
	if len(ids) == 0 {
		return
	}
	var last []geminiSaid
	for _, id := range ids {
		name, _ := id.(string)
		if at, ok := r.at[name]; ok {
			last = append(last, r.said[at])
			delete(r.at, name)
		}
	}
	first := slices.DeleteFunc(r.said, func(s geminiSaid) bool { _, left := r.at[s.id]; return !left })
	r.said = append(first, last...)
	r.index()
}

const maxOldRecord = 64 << 20

// readGemini reads the file of a session. What it returns is never nil.
func readGemini(name string) *geminiRecord {
	r := newRecord(name)
	info, err := os.Stat(name)
	if err != nil || !info.Mode().IsRegular() {
		return r
	}
	r.whole = info.Size() <= maxTranscript
	eachLine(name, -1, r.line, `"`)
	if !r.begun && info.Size() <= maxOldRecord {
		if raw, err := os.ReadFile(name); err == nil {
			r.keep(func(int) bool { return false })
			r.line(raw)
		}
	}
	return r
}

// events are the texts that Gemini CLI sends with the next prompt. Those of the
// model are compared with the vault alone, as in request.
func (r *geminiRecord) events() (out []Event) {
	for _, s := range r.said {
		switch {
		case s.user:
			out = append(out, geminiTexts(s.text)...)
		case s.model && strings.TrimSpace(s.text) != "":
			out = append(out, Event{Kind: Request, Tool: anAnswer, Own: true, Output: s.text})
		}
	}
	return out
}

// waiting is what tools returned to the last calls of the model, as long as it
// has not answered: that goes out with the next request. A hook has masked it
// already, unless an editor started Gemini CLI.
func (r *geminiRecord) waiting() (out []Event) {
	if r.last < 0 {
		return nil
	}
	var calls []struct {
		Name   string         `json:"name"`
		Args   map[string]any `json:"args"`
		Result any            `json:"result"`
	}
	var other *json.UnmarshalTypeError
	if err := json.Unmarshal(r.said[r.last].calls, &calls); err != nil && !errors.As(err, &other) {
		return nil
	}
	for _, c := range calls {
		if c.Result == nil {
			continue
		}
		ev := Event{}
		guessToolEvent(&ev, c.Name, c.Args)
		ev.goesBy("run_shell_command", "dir_path")
		ev.Kind, ev.Output, ev.Back = PostTool, geminiReturned(c.Result), noToolHook
		out = append(out, ev)
	}
	return out
}

// geminiReturned takes what a tool returned out of the parts of a message: the
// names and numbers around it are not part of it.
func geminiReturned(result any) any {
	parts, ok := result.([]any)
	if !ok {
		return result
	}
	var out []any
	for _, part := range parts {
		p, _ := part.(map[string]any)
		if f, ok := p["functionResponse"].(map[string]any); ok {
			out = append(out, f["response"], f["parts"])
		} else {
			out = append(out, part)
		}
	}
	return out
}

// geminiWaiting is the same for a hook that is asked with each request. It
// reads the end of the file alone.
func geminiWaiting(name string) []Event {
	if name == "" {
		return nil
	}
	r := newRecord(name)
	raw, _ := lastBytes(name, maxGuess)
	for line := range bytes.Lines(raw) {
		r.line(line)
	}
	return r.waiting()
}

// ---- Keeping a session from being summed up

const (
	maxEarlier   = 20 // sessions that are looked at when a new one begins
	lastLines    = 64 << 10
	maxFirstLine = 1 << 20
	maxTitle     = 80 // characters, as in Gemini CLI's own summaries

	// noTitle is the summary of a session whose first prompt cannot be used.
	noTitle = "claimtag kept this session from being sent for a summary"

	// How long this may take for one session, and for all earlier ones together.
	quietTime, earlierTime = 2 * time.Second, 4 * time.Second
)

// quiet gives a session that holds a secret a summary, unless it has one. A
// session that cannot be looked at in time counts as one that does.
func (r *geminiRecord) quiet(held Decision, v Vault, p Policy, until time.Time) {
	if !isGeminiFile(r.path) || r.summary || r.notes || !r.begun && r.whole {
		return
	}
	why, looked := "a session could not be looked at in time", r.whole
	holds := func(d Decision) bool { return len(d.Found) > 0 || len(d.Hidden) > 0 }
	if !holds(held) {
		events := r.events()
		for i := len(events) - 1; i >= 0; i-- { // what was typed last is the likeliest
			if len(events)-i > maxUnmasked || time.Now().After(until) {
				looked = false
				break
			}
			if _, held = leftover(Event{Calls: events[i : i+1]}, v, p); holds(held) {
				break
			}
		}
	}
	if holds(held) {
		why = "a session held " + batchLog(held)
	} else if looked {
		return
	}
	if addSummary(r.path, r.title(v, p)) {
		v.Note("mark-session", "ok", why+". Gemini CLI will not send it to a model for a summary")
	} else {
		v.Note("mark-session", "error", why+", and nothing could be written to its file. Gemini CLI may send it to a model for a summary")
	}
}

// title is what Gemini CLI shows for a session without a summary.
func (r *geminiRecord) title(v Vault, p Policy) string {
	for _, s := range r.said {
		text := strings.TrimSpace(s.text)
		// What Gemini CLI puts in itself stands in a tag.
		if !s.user || text == "" || strings.ContainsAny(text[:1], "</?") || strings.HasPrefix(text, geminiRan) || len(text) > MaxText {
			continue
		}
		if _, _, err := v.Mask(text); err != nil {
			break // an original in it would not be recognised
		}
		masked, _ := newMasking(Event{Kind: Request}, v, p).all(text).(string)
		short := []rune(strings.Join(strings.FieldsFunc(masked, func(c rune) bool { return unicode.IsSpace(c) || unicode.IsControl(c) }), " "))
		return string(short[:min(len(short), maxTitle)])
	}
	return noTitle
}

// quietEarlier does this for the sessions before the one that begins. They may
// have ended without a hook, or be from the time before claimtag.
func quietEarlier(name string, v Vault, p Policy) {
	dir := filepath.Dir(name)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type file struct {
		path string
		at   time.Time
	}
	var files []file
	for _, e := range entries {
		path := filepath.Join(dir, e.Name())
		if info, err := e.Info(); err == nil && isGeminiFile(path) && e.Name() != filepath.Base(name) {
			files = append(files, file{path, info.ModTime()})
		}
	}
	// Gemini CLI takes the newest one that has no summary and more than one
	// message of the user. So the others do not count here, however many there
	// are: they would hide an older one that is sent at a later start.
	slices.SortFunc(files, func(a, b file) int { return b.at.Compare(a.at) })
	until := time.Now().Add(earlierTime)
	likely, others := maxEarlier, maxEarlier
	for _, f := range files {
		if likely == 0 || time.Now().After(until) {
			return
		}
		// Most have a summary, and it is the last thing in the file.
		r := newRecord(f.path)
		r.whole = true
		raw, more := lastBytes(f.path, lastLines)
		for line := range bytes.Lines(raw) {
			r.line(line)
		}
		if r.summary || r.notes {
			continue
		}
		if more {
			r = readGemini(f.path)
		}
		left := &likely
		if r.asked() < 2 {
			left = &others // another version of Gemini CLI may take them, too
		}
		if *left > 0 {
			*left--
			r.quiet(Decision{}, v, p, until)
		}
	}
}

// asked counts the messages of the user's side.
func (r *geminiRecord) asked() (n int) {
	for _, s := range r.said {
		if s.user {
			n++
		}
	}
	return n
}

// isGeminiFile says whether a path is one under which Gemini CLI keeps a
// session that it may sum up: chats/session-2026-12-27T08-58-45966ea3.jsonl.
// Older versions wrote one object into a file that ends in .json. A line more
// would make it unreadable, so those are left alone.
func isGeminiFile(path string) bool {
	base := filepath.Base(path)
	return strings.HasPrefix(base, "session-") && strings.HasSuffix(base, ".jsonl") && filepath.Base(filepath.Dir(path)) == "chats"
}

// addSummary puts a line at the end of a session's file, in the form in which
// Gemini CLI writes a summary. The file belongs to another program. So nothing
// in it is changed, and nothing is added when the path is a link, when the file
// does not begin as a session does, or when its last line is not complete:
// somebody is writing then.
func addSummary(path, title string) bool {
	at, err := os.Lstat(path)
	if err != nil || !at.Mode().IsRegular() || !isGeminiFile(path) {
		return false
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_APPEND, 0)
	if err != nil {
		return false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !os.SameFile(at, info) || info.Size() == 0 {
		return false
	}
	var first geminiLine
	head, err := bufio.NewReader(io.NewSectionReader(f, 0, min(info.Size(), maxFirstLine))).ReadBytes('\n')
	if err != nil || json.Unmarshal(head, &first) != nil || !is(first.Session) || !is(first.Project) {
		return false
	}
	last := make([]byte, 1)
	if _, err := f.ReadAt(last, info.Size()-1); err != nil || last[0] != '\n' {
		return false
	}
	line := marshal(map[string]any{"$set": map[string]any{"summary": title}})
	n, err := f.Write(append(line, '\n'))
	if err == nil {
		return true
	}
	// The disk is full. Half a line would spoil the next one, so it is taken
	// away again, unless somebody has written after it.
	if now, err := f.Stat(); n > 0 && err == nil && now.Size() == info.Size()+int64(n) {
		f.Truncate(info.Size())
	}
	return false
}

// ---- Settings that send something before a hook has seen it

// With the first of these settings, the output of a command that is longer than
// so many characters goes to a model to be summed up. With the second one,
// false, a whole file goes to a model when a replacement in it does not fit.
const (
	SumsUpOutput = "model.summarizeToolOutput.run_shell_command"
	MendsEdits   = "tools.disableLLMCorrection"
)

const byGate = "or to start Gemini CLI with: claimtag run --gate -- gemini"

// aside refuses a call that the AI tool would send to a model on the side,
// before any hook has seen what comes of it, because a setting says so. With a
// gate in front of the tool, that request is looked at like every other.
func aside(ev Event, v Vault, p Policy) Decision {
	if ev.Aside == "" || p.Setting == nil || gated(ev.Ways) {
		return Decision{}
	}
	set := p.Setting(ev.Aside, ev.Cwd)
	if set == "" {
		return Decision{}
	}
	refuse := func(why string, d Decision) Decision {
		v.Note("deny-setting", "refused", ev.Tool+", because of the setting "+ev.Aside)
		d.Deny, d.Reason = true, "claimtag: "+why
		return d
	}
	if ev.Aside == SumsUpOutput {
		return refuse(fmt.Sprintf("no command can run while %s is set in %s. Gemini CLI then sends the output of a command to a model to be summed up, before claimtag can take a secret out of it. Ask the user to take that setting out, %s", ev.Aside, p.show(set), byGate), Decision{})
	}
	r := newFileCheck(ev, v, p)
	for _, path := range ev.Paths {
		file := p.absolute(path, ev.Cwd)
		if what, d := r.file(file); what != "" {
			return refuse(fmt.Sprintf("%s holds %s. Gemini CLI would send the whole file to a model if this replacement did not fit, because %s is false in %s. Ask the user to take the secret out of the file, to take that setting out, %s", p.show(file), what, ev.Aside, p.show(set), byGate), d)
		}
	}
	return Decision{}
}

// gated says whether all of these addresses are those of a gate: see
// docs/GATE.md.
func gated(ways []string) bool {
	for _, to := range ways {
		u, err := url.Parse(to)
		if err != nil || !strings.HasPrefix(u.Path, "/gate/") {
			return false
		}
		if ip := net.ParseIP(u.Hostname()); u.Hostname() != "localhost" && (ip == nil || !ip.IsLoopback()) {
			return false
		}
	}
	return len(ways) > 0
}
