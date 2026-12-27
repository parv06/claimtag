package hook

import (
	"cmp"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"claimtag/internal/detect"
)

// This file is about secrets that nobody has told the vault about. The hook
// goes by what they look like: see docs/DETECTION.md. What is likely a secret
// is taken out of tool output, and stops a prompt.

// maxGuess is how much text of one event is searched for what looks like a
// secret. That takes about a second and a half; an AI tool gives a hook ten
// seconds or more.
const maxGuess = 8 << 20

func newMasking(ev Event, v Vault, p Policy) *masking {
	m := &masking{ev: ev, policy: p, vault: v, hider: &detect.Hider{Keep: v.IsMask}, left: maxGuess, off: p.KnownOnly || ev.Own}
	m.opt = detect.Options{Depth: detect.DefaultDepth, Personal: p.Personal}
	m.comesFrom(ev)
	return m
}

// comesFrom says which call the text is from that is looked at next.
func (m *masking) comesFrom(ev Event) {
	file := outputFile(ev)
	where := file
	if where == "" && len(ev.Paths) == 1 { // the folder of a search
		where = ev.Paths[0]
	}
	m.aside, m.opt.Name = setAside(ev, where), file
	if m.is = detect.Whole; detect.PrintsSecret(ev.Command) {
		m.is = detect.Secret
	}
}

// tooMuch writes into the log that a prompt was too large to be checked whole.
func (m *masking) tooMuch() {
	if m.unchecked > 0 || m.unguessed > 0 {
		m.vault.Note("check-prompt", "error", fmt.Sprintf("a prompt of more than %d MiB was not checked in full", maxGuess>>20))
	}
}

// wholeField are the names under which AI tools give all of what a command or a
// tool printed. Under any other name stands a part of an answer.
var wholeField = map[string]bool{"stdout": true, "output": true, "content": true, "text": true, "result": true, "llmContent": true,
	"returnDisplay": true, "textResultForLlm": true, "aggregated_output": true}

// look goes through an output that was masked already and notes what looks
// like a secret in it. name is the field that v is the value of, or "".
func (m *masking) look(v any, name string, depth int) {
	if depth > maxDepth {
		return // counted by tree
	}
	switch t := v.(type) {
	case string:
		if len(t) < 6 {
			return
		}
		if m.left -= len(t); m.left < 0 {
			m.unguessed++
			return
		}
		opt := m.opt
		if m.aside { // a search in a folder that is set aside may find a .env
			opt.Name, opt.Listed = "", true
		}
		if wholeField[name] || name == "" && depth == 0 {
			opt.Is = m.is
		}
		if name == "" {
			m.hider.Look(t, opt)
		} else {
			m.hider.LookUnder(name, t, opt)
		}
	case []any:
		for _, item := range t {
			m.look(item, name, depth+1)
		}
	case map[string]any:
		if media(t) {
			return
		}
		if m.ev.Part != nil {
			if call, ok := m.ev.Part(t); ok {
				opt, is, aside := m.opt, m.is, m.aside
				call.Cwd = m.ev.Cwd
				m.comesFrom(call)
				defer func() { m.opt, m.is, m.aside = opt, is, aside }()
			}
		}
		pair := pairName(t)
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			m.look(k, "", depth+1)
			if pair != "" && strings.EqualFold(k, "value") {
				m.look(t[k], pair, depth+1) // {"name": "DB_PASSWORD", "value": "..."}
			} else {
				m.look(t[k], k, depth+1)
			}
		}
	}
}

// media says whether an object of a tool's output is a picture, a sound or a
// document in base64. Its bytes are not text.
func media(o map[string]any) bool {
	switch o["type"] {
	case "image", "audio", "video", "pdf":
		return true
	}
	for _, key := range []string{"media_type", "mimeType", "mime_type"} {
		if s, ok := o[key].(string); ok && !strings.HasPrefix(s, "text/") && !strings.HasSuffix(s, "json") && !strings.HasSuffix(s, "xml") {
			return true
		}
	}
	// A file that goes with an answer of OpenCode or Kilo Code.
	kind, address := str(o, "mime"), str(o, "url")
	return kind != "" && !strings.HasPrefix(kind, "text/") && strings.HasPrefix(address, "data:"+kind)
}

// pairName returns the name of an object that gives a name in one field and
// its value in another.
func pairName(o map[string]any) string {
	for _, key := range []string{"name", "key", "Name", "Key", "variable", "id"} {
		if s, ok := o[key].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

// Source says what the output of a tool's call is, by the command or the paths
// it was called with: the file it comes from, as far as that can be told, and
// whether the command prints a secret when it is asked to. search says that the
// call looks through the paths, which may be folders then.
func Source(command string, paths []string, search bool) (file string, is detect.Extent) {
	is = detect.Whole
	if detect.PrintsSecret(command) {
		is = detect.Secret
	}
	ev := Event{Command: command, Paths: paths}
	if search {
		ev.Search = paths
	}
	return outputFile(ev), is
}

// outputFile returns the file that the output of a tool call comes from, as
// far as the call says so. A file that is made for logins is judged more
// strictly, so it is named when it is one of several.
func outputFile(ev Event) string {
	for _, p := range ev.Paths {
		if detect.HoldsLogins(p) {
			return p
		}
	}
	if ev.Command != "" {
		for _, w := range crude(ev.Command) {
			if detect.HoldsLogins(w.text) {
				return w.text
			}
		}
		return testShown(ev.Command)
	}
	if len(ev.Paths) == 1 && (len(ev.Search) == 0 || isFile(ev.Paths[0], ev.Cwd)) {
		return ev.Paths[0]
	}
	return "" // each line of a search says itself which file it is from: see detect.ShownIn
}

// setAside says whether the file that a tool read is set aside: it is named in
// the .claimtagignore above it. That speaks for guesses only. An original the
// vault knows is masked all the same. A file made for logins cannot be set
// aside for an AI tool. The list comes with the project, and what somebody
// writes into their .env after they have cloned it is theirs.
func setAside(ev Event, file string) bool {
	if file == "" || ev.Command != "" || detect.MadeForLogins(file) {
		return false
	}
	if !filepath.IsAbs(file) {
		if ev.Cwd == "" {
			return false
		}
		file = filepath.Join(ev.Cwd, file)
	}
	return detect.SetAside(file)
}

// kinds lists what was hidden, for the log and for messages. The names are
// those of rules and never come from the text.
func kinds(hidden []detect.Hidden) string {
	count := map[string]int{}
	var order []string
	for _, h := range hidden {
		if count[h.Name] == 0 {
			order = append(order, h.Name)
		}
		count[h.Name]++
	}
	for i, name := range order {
		if n := count[name]; n > 1 {
			order[i] = fmt.Sprintf("%s (%d)", name, n)
		}
	}
	if len(order) > 6 {
		order = append(order[:6], fmt.Sprintf("%d other kind(s)", len(order)-6))
	}
	return strings.Join(order, ", ")
}

func hiddenNote(hidden []detect.Hidden) string {
	guessed, files := apart(hidden)
	var parts []string
	if len(guessed) > 0 {
		parts = append(parts, fmt.Sprintf("claimtag took %d value(s) out of this tool output that look like secrets and are not in the vault. A note in brackets stands in the place of each. You do not need them: do not try to read them in another way, and never write such a note into a file. If a value has to be worked with, ask the user to store it with 'claimtag import FILE' or 'claimtag add NAME'.", len(guessed)))
	}
	if len(files) > 0 {
		parts = append(parts, "claimtag took the lines of files on the protected list out of this tool output. A note in brackets stands in the place of each line. Do not try to read them in another way; ask the user if they are really needed.")
	}
	return strings.Join(parts, " ")
}

// what names everything that was seen in an output that could not be changed.
func (d Decision) what() string {
	var parts []string
	if len(d.Found) > 0 {
		parts = append(parts, "the original of "+names(d.Found))
	}
	if len(d.Hidden) > 0 {
		parts = append(parts, taken(d.Hidden, " and is not in the vault"))
	}
	return strings.Join(parts, ", and ")
}

// wentOut is the line of the log about what no hook could hold back.
func wentOut(what string, d Decision) string {
	return "went to the model, because this AI tool lets no hook change it: " + what + " held " + wentWith(d)
}

// wentWith gives the names of the secrets that went out, because the owner has
// to replace them now.
func wentWith(d Decision) string {
	var parts, known []string
	seen := map[string]bool{}
	for _, f := range d.Found {
		if !seen[f.Name] {
			seen[f.Name] = true
			known = append(known, f.Name)
		}
	}
	if more := len(known) - 3; more > 0 {
		known = append(known[:3], fmt.Sprintf("%d more", more))
	}
	if len(known) > 0 {
		parts = append(parts, "the original of "+strings.Join(known, ", "))
	}
	if len(d.Hidden) > 0 {
		parts = append(parts, taken(d.Hidden, ""))
	}
	return strings.Join(parts, " and ")
}

// passing looks at a prompt that a hook cannot stop. Where the tool takes a
// changed prompt, the masks are put in. Where it does not, the log says that a
// secret went out: the owner can then replace it where it was made.
func passing(ev Event, v Vault, p Policy) Decision {
	m := newMasking(ev, v, p)
	m.is = detect.Message
	masked, _ := m.all(ev.Prompt).(string)
	m.tooMuch()
	d := Decision{Found: m.found, Hidden: m.hider.Used()}
	if ev.Fixed {
		if len(d.Found) > 0 || m.hider.Places > 0 {
			v.Note("see-prompt", "error", wentOut("the prompt", d))
		}
		return Decision{}
	}
	stay, notes, files := attachments(ev, v, p)
	if len(d.Found) == 0 && m.hider.Places == 0 && len(notes) == 0 {
		return Decision{}
	}
	if len(d.Found) > 0 || m.hider.Places > 0 {
		v.Note("mask-prompt", "ok", "the prompt held "+batchLog(d))
	}
	if len(notes) > 0 {
		masked = strings.TrimLeft(strings.Join(append([]string{masked}, notes...), "\n\n"), "\n")
		d.Stay = stay
		if held := batchLog(files); held != "" {
			v.Note("mask-prompt", "ok", "a file was taken out of the prompt that held "+held)
		}
		d.Found, d.Hidden = append(d.Found, files.Found...), append(d.Hidden, files.Hidden...)
	}
	d.Replaced, d.Output, d.OutputText = true, masked, masked
	return d
}

// promptGuess stops a prompt that holds what looks like a secret the vault
// does not know.
func promptGuess(prompt string, v Vault, p Policy) Decision {
	if p.KnownOnly {
		return Decision{}
	}
	if len(prompt) > maxGuess {
		v.Note("check-prompt", "error", fmt.Sprintf("a prompt of more than %d MiB was not searched for secrets the vault does not know", maxGuess>>20))
		return Decision{}
	}
	text := []byte(prompt)
	allowed := detect.Allowed(text)
	var places, seen []string
	n := 0
	for _, f := range detect.Search(text, detect.Options{Depth: detect.DefaultDepth, Is: detect.Message, Personal: p.Personal}) {
		if f.Sure < detect.Likely || allowed(f) || v.IsMask(prompt[f.Start:f.End]) {
			continue
		}
		if n++; n <= 5 {
			places = append(places, fmt.Sprintf("line %d: %s", f.Line, f.Name))
			seen = append(seen, f.Name)
		}
	}
	if n == 0 {
		return Decision{}
	}
	if n > 5 {
		places = append(places, fmt.Sprintf("and %d more", n-5))
	}
	v.Note("block-prompt", "refused", "the prompt held what looks like a secret and is not in the vault: "+strings.Join(seen, ", "))
	return Decision{Deny: true, Reason: "claimtag stopped this prompt: it holds what looks like a secret, and the vault does not know it (" + strings.Join(places, "; ") +
		"). Nothing was sent. If it is one, store it with 'claimtag add NAME' and write the mask it prints in its place. If it is none, write " + detect.AllowWord + " on the same line and send the prompt again."}
}

// writesStandIn refuses a call that would write the note that stands in the
// place of a hidden value into a file: the value would be gone.
func writesStandIn(ev Event, v Vault) Decision {
	holds := detect.HoldsStandIn(ev.Command)
	if !holds && len(ev.Paths) > 0 {
		for _, t := range ev.Texts {
			holds = holds || detect.HoldsStandIn(t)
		}
	}
	if !holds {
		return Decision{}
	}
	v.Note("deny-write", "refused", ev.Tool+" input held a note that stands for a hidden value")
	return Decision{Deny: true, Reason: "claimtag: the input of this " + ev.Tool + " call holds a note of claimtag in the place of a value that you were not shown. Written to a file, it would overwrite the real value. Change only the lines around it, or ask the user to store the value with 'claimtag import FILE'; the file holds a mask then, and a mask can be written back."}
}

// batch looks once more at the output of a group of tool calls, as the model
// is about to read it. What an earlier hook could change was changed. What is
// left is the output of calls that failed: no hook of a plugin can change
// that, but this one can stop the tool before it is sent.
func batch(ev Event, v Vault, p Policy) Decision {
	tools, d := leftover(ev, v, p)
	if len(tools) == 0 {
		return Decision{}
	}
	d.Deny = true
	if ev.Swaps {
		if d.OutputText, d.Last = lastOf(ev, v, p); d.Last {
			d.Context = replacedNote(d)
			v.Note("mask-output", "ok", tools[len(tools)-1]+" output held "+batchLog(d))
			return d
		}
	}
	d.Reason = fmt.Sprintf("claimtag stopped here, before the next request to the model. The output of a call that failed (%s) holds %s. %s", strings.Join(tools, ", "), d.what(), ev.Back)
	v.Note("stop-batch", "refused", "the output of a failed call held "+batchLog(d))
	return d
}

// request looks at the texts of a conversation as they are about to be sent.
// What the model wrote is compared with the vault alone: an example of a key
// that it made up must not block the session for good.
func request(ev Event, v Vault, p Policy) Decision {
	parts, d := leftover(ev, v, p)
	for _, text := range ev.Texts {
		if len(text) <= MaxText {
			_, found, _ := v.Mask(text)
			d.Found = append(d.Found, found...)
		}
	}
	if len(parts) == 0 && len(d.Found) == 0 {
		return Decision{}
	}
	from := "It can be the output of a command that you typed with \"!\", or a file that was put in as it is."
	for _, call := range ev.Calls {
		if call.Back != "" && slices.Contains(parts, call.Tool) {
			from, d.Unheard = call.Back, true
		}
	}
	d.Deny = true
	d.Reason = fmt.Sprintf("claimtag stopped this request before it went to the model: the conversation holds %s. Every further request would carry it. %s %s", d.what(), from,
		cmp.Or(ev.Session.Back, "Go back to a point before it with /rewind, or start again with /clear. If it was no secret, leave the tool and start it with CLAIMTAG_HIDE_UNKNOWN=off."))
	v.Note("stop-request", "refused", "the conversation held "+batchLog(d))
	quiet(ev, d, v, p)
	return d
}

// lastOf says whether no other output of a group holds a secret than that of
// the last call, and gives this output with masks.
func lastOf(ev Event, v Vault, p Policy) (masked string, only bool) {
	last := len(ev.Calls) - 1
	if ev.Calls[last].Output == nil {
		return "", false
	}
	if tools, _ := leftover(Event{Cwd: ev.Cwd, Calls: ev.Calls[:last]}, v, p); len(tools) > 0 {
		return "", false
	}
	call := ev.Calls[last]
	call.Cwd = ev.Cwd
	return flatten(newMasking(call, v, p).all(call.Output)), true
}

// replacedNote tells the model what was done to an output.
func replacedNote(d Decision) string {
	var parts []string
	if len(d.Found) > 0 {
		parts = append(parts, "claimtag replaced "+names(d.Found)+" in this tool output. The original is not available; work with the mask.")
	}
	if len(d.Hidden) > 0 {
		parts = append(parts, hiddenNote(d.Hidden))
	}
	return strings.Join(parts, " ")
}

// leftover returns the tools whose output holds a secret.
func leftover(ev Event, v Vault, p Policy) (tools []string, d Decision) {
	for _, call := range ev.Calls {
		if call.Output == nil {
			continue
		}
		call.Cwd = ev.Cwd
		if call.Tool == "Read" {
			// The model gets the file with a number before each line. The
			// lines are judged as they are in the file, or a value might
			// look different here from what the first check saw.
			call.Output = changed(call.Output, unnumbered)
		}
		m := newMasking(call, v, p)
		m.all(call.Output)
		if len(m.found) == 0 && m.hider.Places == 0 {
			continue
		}
		d.Found = append(d.Found, m.found...)
		d.Hidden = append(d.Hidden, m.hider.Used()...)
		tools = append(tools, call.Tool)
	}
	return tools, d
}

var lineNumbers = regexp.MustCompile(`(?m)^ *[0-9]+(?:\t|→)`)

func unnumbered(t string) string { return lineNumbers.ReplaceAllString(t, "") }

func batchLog(d Decision) string {
	var parts []string
	if len(d.Found) > 0 {
		parts = append(parts, "an original")
	}
	if len(d.Hidden) > 0 {
		parts = append(parts, taken(d.Hidden, ""))
	}
	return strings.Join(parts, " and ")
}
