// Package hook decides what to do with one event from an AI coding tool.
//
// The decision is the same for every tool. What differs is how each tool
// writes its events and reads the answer; that translation is in the
// adapter files of this package, one per tool.
package hook

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"claimtag/internal/detect"
	"claimtag/internal/match"
)

// Kind is the moment an event describes.
type Kind int

const (
	Unknown Kind = iota
	SessionStart
	Prompt
	PreTool
	PostTool
	// Changed says that a settings file of the tool has changed on disk.
	Changed
	// Batch is the moment after a group of tool calls and before their
	// output goes to the model, in tools that have one.
	Batch
	// Request is the moment before each request to the model, in tools that
	// show a hook what they are about to send.
	Request
	// Ended is the end of a turn. What the model was given in it is looked
	// at once more, in a tool that passes some of it by the hooks.
	Ended
	// Closed is the end of a session, in a tool that sends an old session to
	// a model later on.
	Closed
)

// Event is one hook event, in the form every adapter translates into.
type Event struct {
	Kind Kind
	// Tool is the tool's name as the AI tool wrote it, for messages.
	Tool string
	// Paths are the files or folders the tool call names.
	Paths []string
	// Patterns are paths with wildcards in them, such as the pattern of a
	// file search, written out from its starting folder.
	Patterns []string
	// Search are the folders a search goes through, with all that is below
	// them. "" is the folder the tool works in.
	Search []string
	// Loose are texts of an unknown tool's input that may be paths.
	Loose []string
	// Command is a shell command the tool call would run.
	Command string
	// Scripts are texts in another language that the tool call would run,
	// such as Python. They are searched for the protected paths, and not
	// read as shell commands.
	Scripts []string
	// Texts are other texts the tool call carries, such as the content of a file to write.
	Texts []string
	// Prompt is what the user typed.
	Prompt string
	// Compact is set for a Prompt that asks for a summary of the session, as
	// /compact does: the whole conversation goes out with it.
	Compact bool
	// Notice is set for a Prompt that nobody typed: the tool itself tells the
	// model what happened in the background. Calls are what programs printed
	// in it.
	Notice bool
	// Output is what a tool returned, as decoded JSON: a string, or a
	// structure with strings inside it.
	Output any
	// Calls are the tool calls of a Batch, with the output of each as the
	// model will read it. For a Request they are the texts of the
	// conversation, and Texts those that the model wrote itself. For a call that
	// runs several commands, each in a shell of its own, they are the commands.
	Calls []Event
	// Cwd is the folder the AI tool works in. At is the one that Command and
	// Scripts run in, for a tool that is known to go by it when a call names
	// one of its own: see runsIn.
	Cwd, At string
	// Own is set for a text that the model wrote. It is compared with the
	// vault and not searched for what looks like a secret.
	Own bool
	// Aside names a setting with which the tool sends what this call opens or
	// prints to a model before any hook has seen it, and Ways are the
	// addresses that the tool's requests go to: see aside.
	Aside string
	Ways  []string
	// Terminal is set for a command that is given a terminal, in a tool that
	// tells no hook what is typed into it.
	Terminal bool
	// Files are the files that this AI tool puts into the conversation by
	// itself, and Skill the name of a skill that a call loads: see files.go.
	Files Files
	Skill string
	// Session gives what stands in the session as it came, for a tool that
	// lets some output past its hooks.
	Session Session
	// Rewrite is set for a Prompt that the tool lets a hook change and not
	// stop: the masks are put in, and the prompt goes on.
	Rewrite bool
	// Fixed is set where the tool shows a prompt or an output to its hooks
	// and lets none of them change it. What is found has reached the model.
	// The log then says so, for the owner to replace that secret. At the
	// start of a session it says the same of the outputs to come.
	Fixed bool
	// Back tells the user what to do about output that a Batch holds and no
	// hook can change. Swaps is set for a tool that puts the reason of a
	// refusal in the place of the last output of a Batch.
	Back  string
	Swaps bool
	// Advice is what the model is told at the start of a session besides
	// SessionNote, Warning what the user is told, and Lacks what the log says
	// of what cannot be seen in this session.
	Advice, Warning, Lacks string
	// Unasked are the commands of the tool that send the session to a model and
	// ask no hook, for a Session that is taken up again. Stays says what becomes
	// of the text of a prompt that is refused, in a tool that keeps it. See
	// side.go.
	Unasked, Stays string
	// Tells is set where the tool shows the user what comes with the answer.
	Tells bool
	// Form tells the forms of a tool's events apart, for its adapter.
	Form string
	// Guest is the tool that sent the event, where it is another one than the
	// hook file was written for.
	Guest string
	// Input are the arguments of a tool call as they came.
	Input map[string]any
	// Parts are what a Prompt consists of, in a tool that shows it in parts, with
	// the content of the files that go with it.
	Parts []any
	// Whole is a Request that the tool takes back when it was changed.
	Whole *Whole
	// Part tells of an object in an output which call it is the answer to, for a
	// tool that does several things in one call.
	Part func(o map[string]any) (Event, bool)
	// Limit is how long the tool waits for an answer, when that is less than the
	// time a decision may take otherwise.
	Limit time.Duration
}

// Found names a secret that was seen in a text. It never holds a value.
type Found struct {
	Name, Mask string
}

// Vault is what the hook needs from the vault service.
type Vault interface {
	// Mask replaces known originals in text. An error means the vault is
	// locked or not running.
	Mask(text string) (masked string, found []Found, err error)
	// Summary returns a line about the vault's state for the session note.
	Summary() (secrets int, broker string, err error)
	// Note records a decision in the audit log. It may fail silently.
	Note(op, result, reason string)
	// IsMask says whether text is a mask that has the shape of a key. When
	// the vault does not answer, it is not known to be one.
	IsMask(text string) bool
}

// Policy is the list of places no AI tool may open.
type Policy struct {
	Home      string
	Protected []string // absolute paths, with every link in them followed
	// Unread says why the owner's own list of protected paths could not be
	// read. Only the paths that are protected for everybody are left then.
	Unread string
	// Logins are the files in which other programs keep logins: see logins.go.
	Logins []string
	logins *loginIndex

	// realHome is Home with every link in it followed, when that is another
	// path (a home folder on a second disk, /var and /private/var on macOS).
	// The protected paths are kept in that form, so one that lies in the home
	// folder has to be recognised under either name of it.
	realHome string

	// KnownOnly leaves alone what looks like a secret and is not in the
	// vault: see hidden.go.
	KnownOnly bool
	// Personal treats the numbers of people like secrets: payment cards,
	// bank accounts, identity numbers.
	Personal bool
	// Guard knows the settings on which claimtag's own hooks depend: see
	// guard.go. Without it they are not looked after.
	Guard Guard
	// Setting returns the settings file in which a setting stands that sends
	// something to a model before a hook has seen it, for a tool that works in
	// the folder cwd, or "": see aside.
	Setting func(name, cwd string) string
	// Clean takes the secrets out of a whole request, for the tools that take a
	// changed one back. kind is its content type; "" is JSON. clean is body itself
	// when nothing was found. An error means that it could not be looked at.
	Clean func(body []byte, kind string) (clean []byte, found []match.Hit, hidden []detect.Hidden, err error)

	// disk counts down the folders one event may still list to follow
	// wildcards through links; nil means a fresh count for each pattern.
	disk *int
	// others are the home folders of other users: ~name.
	others *accounts
	// places remembers during one event where a name in a folder leads: see
	// physical.
	places map[string]string
	// portions says that the output of this command is handed on as it comes:
	// a heading and the lines below it may stand in different messages.
	portions bool
}

// DefaultProtected are the folders protected without being registered.
var DefaultProtected = defaultProtected(runtime.GOOS)

func defaultProtected(goos string) []string {
	if goos == "windows" {
		// gcloud keeps its files under AppData on Windows.
		return []string{".aws", ".ssh", ".config/gcloud", "AppData/Roaming/gcloud"}
	}
	return []string{".aws", ".ssh", ".config/gcloud"}
}

// foldCase is true where file names differ only by upper and lower case and
// still name the same file: the usual file systems of macOS and Windows.
// There ~/.SSH is ~/.ssh, and the checks below must see it that way.
var foldCase = runtime.GOOS == "darwin" || runtime.GOOS == "windows"

// backslashes is true where a path may be written with either slash.
var backslashes = runtime.GOOS == "windows"

// norm brings a path, or a text that holds paths, into the one form the
// comparisons use on this system.
func norm(s string) string { return PathKey(s) }

// PathKey is a path in the form in which two of them are compared: on a system
// that takes ".AWS" for ".aws", in small letters.
func PathKey(s string) string {
	if backslashes {
		s = strings.ReplaceAll(s, "\\", "/")
	}
	if foldCase {
		s = strings.ToLower(s)
	}
	return s
}

// under reports whether path is dir or lies inside it.
func under(path, dir string) bool {
	path, dir = norm(path), strings.TrimRight(norm(dir), "/")
	return strings.HasPrefix(path, dir) && (len(path) == len(dir) || path[len(dir)] == '/')
}

// isRoot reports whether a path is the top of a file system: / or C:\.
func isRoot(path string) bool { return filepath.Dir(path) == path }

// NewPolicy builds the protected list: the defaults under home, and the
// registered paths.
func NewPolicy(home string, registered []string) Policy {
	p := Policy{Home: home, others: new(accounts)}
	if home != "" {
		if r := real(filepath.Clean(home)); norm(r) != norm(filepath.Clean(home)) {
			p.realHome = r
		}
	}
	seen := map[string]bool{}
	add := func(path string) {
		path = real(filepath.Clean(path))
		if !isRoot(path) && path != "." && !seen[path] {
			seen[path] = true
			p.Protected = append(p.Protected, path)
		}
	}
	if home != "" {
		for _, d := range DefaultProtected {
			add(filepath.Join(home, d))
		}
	}
	for _, r := range registered {
		if r = strings.TrimSpace(r); r != "" && filepath.IsAbs(r) {
			add(r)
		}
	}
	sort.Strings(p.Protected)
	if home != "" {
		p.addLogins(registered)
	}
	return p
}

// Decision is what the adapter turns into the tool's own answer.
type Decision struct {
	// Deny stops the tool call or the prompt. Reason says why, for the
	// model and for the user.
	Deny   bool
	Reason string
	// Unheard is set when nobody would be shown the reason, because an editor
	// started the tool.
	Unheard bool
	// Context is text to add for the model.
	Context string
	// Warn is a text for the user alone. It stops nothing.
	Warn string
	// Output, when Replaced is true, is the tool output in its own
	// structure with originals replaced; OutputText is the same as plain
	// text, for tools that can only swap a result for a message.
	Replaced   bool
	Output     any
	OutputText string
	// Stay are the attached files that may stay in a Prompt, when one was taken
	// out.
	Stay []string
	// Last is set for a Batch in which the last call alone holds a secret:
	// OutputText is then the output of that call, masked.
	Last bool
	// Found lists the secrets that were seen.
	Found []Found
	// Hidden lists what looked like a secret and is not in the vault.
	Hidden []detect.Hidden
}

// real resolves symbolic links as far as the path exists, so that a link
// into a protected folder is seen for what it is.
func real(path string) string {
	rest := ""
	for p := path; ; {
		if r, ok := whole(p); ok {
			return filepath.Join(r, rest)
		}
		parent := filepath.Dir(p)
		if parent == p {
			return path
		}
		rest = filepath.Join(filepath.Base(p), rest)
		p = parent
	}
}

// expand turns a path as written into the absolute path the system would
// open: see physical.
func (p Policy) expand(path, cwd string) string {
	return p.physical(p.absolute(path, cwd))
}

// touches returns the protected entry that a path names, or "". A path
// with wildcards in it names an entry when it can match the entry or
// something inside it; above is then the folder the pattern starts in, if
// that is not inside the entry already.
func (p Policy) touches(path, cwd string) (prot, above string) {
	return p.touchesAs(path, cwd, reading{})
}

func (p Policy) touchesAs(path, cwd string, how reading) (prot, above string) {
	if hasMeta(path) || strings.Contains(path, "{") {
		if prot, above := p.reaches(path, cwd, how); prot != "" {
			return prot, above
		}
	}
	return p.protects(p.expand(path, cwd)), ""
}

// pathLike reports whether a text of unknown meaning is written like a path.
func pathLike(s string) bool {
	if s == "" || len(s) > 4096 || strings.ContainsAny(s, "\n\r") {
		return false
	}
	return s[0] == '/' || s[0] == '~' || s[0] == '.' || strings.Contains(s, "/") ||
		backslashes && (strings.Contains(s, "\\") || len(s) > 1 && s[1] == ':')
}

// protects returns the protected entry that covers path, or "".
func (p Policy) protects(abs string) string {
	for _, prot := range p.Protected {
		if under(abs, prot) {
			return prot
		}
	}
	return p.logins.covers(abs)
}

// Real follows every link in a path as far as the path exists. The protected
// paths are kept in this form, so a path that is compared with them has to be
// brought into it first.
func Real(path string) string { return real(filepath.Clean(path)) }

// homes are the names of the home folder: as the system gives it, and with
// every link followed when that differs.
func (p Policy) homes() []string {
	var out []string
	for _, h := range []string{p.Home, p.realHome} {
		if h = strings.TrimRight(h, `/\`); h != "" {
			out = append(out, h)
		}
	}
	return out
}

// HomeIsLink reports whether the home folder is reached through a link.
func (p Policy) HomeIsLink() bool { return p.realHome != "" }

// HomeRel returns what follows the home folder in a path that lies inside
// it, with forward slashes: ".ssh" for ~/.ssh, under either name of the home
// folder. The home folder itself is not inside it.
func (p Policy) HomeRel(path string) (string, bool) {
	for _, home := range p.homes() {
		if norm(path) != norm(home) && under(path, home) {
			return filepath.ToSlash(strings.TrimLeft(path[len(home):], `/\`)), true
		}
	}
	return "", false
}

// show writes a protected path the way a person would: ~/.ssh.
func (p Policy) show(path string) string {
	for _, home := range p.homes() {
		if norm(path) == norm(home) {
			return "~"
		}
	}
	if rel, ok := p.HomeRel(path); ok {
		return "~/" + rel
	}
	return path
}

// homeVariables are the ways a command names the home folder.
func homeVariables() []string {
	vars := []string{"${HOME}", "$HOME"}
	if backslashes {
		vars = append(vars, "$env:USERPROFILE", "${env:USERPROFILE}", "%USERPROFILE%", "$env:HOME", "%HOMEDRIVE%%HOMEPATH%")
	}
	return vars
}

// withHome puts the home folder in the place of its variables. $HOMEx is another
// variable.
func withHome(text, home string) string {
	for _, v := range homeVariables() {
		if strings.HasSuffix(v, "}") || strings.HasSuffix(v, "%") {
			text = strings.ReplaceAll(text, v, home) // it has an end of its own
			continue
		}
		var b strings.Builder
		for {
			before, after, found := strings.Cut(text, v)
			b.WriteString(before)
			if !found {
				break
			}
			if after != "" && isName("a"+after[:1]) {
				b.WriteString(v)
			} else {
				b.WriteString(home)
			}
			text = after
		}
		text = b.String()
	}
	return text
}

// commandTouches returns the protected entry a shell command refers to, or "".
//
// It is best effort and errs on the side of refusing. A command can reach a
// file in ways no reading of its text reveals: through a variable, a script,
// a program that builds the path itself.
func (p Policy) commandTouches(command, cwd string) string {
	prot, _ := p.commandReaches(command, cwd)
	return prot
}

// maxNested is how deep a command inside a command is read: sh -c '...'.
const maxNested = 3

// maxWords is how many words of one command are looked up on disk. The
// words after that are still read, and compared with the protected list as
// text.
var maxWords = map[bool]int{false: 16384, true: 4096}[backslashes] // Windows is slow at this

// commandReaches is commandTouches with one more answer: when the command
// does not name the protected entry but a folder above it, which a program
// of the command goes through, from is that folder.
func (p Policy) commandReaches(command, cwd string) (prot, from string) {
	text := withHome(command, p.Home)
	// 1. The words of the command as a shell would hand them to its
	// programs: quotes taken off, escapes undone, {a,b} written out,
	// variables set on the same line filled in.
	r := &reader{p: p, left: maxWords}
	l := new(lexer)
	cmds := l.commands(text, 0)
	if l.remark {
		// Quotes in a comment. Most shells pass over it, and a zsh that somebody
		// types into runs what follows, unless a quote is left open.
		other := &lexer{comments: true}
		if prot, from := p.lineReaches(r, other, other.commands(text, 0), other.code.String(), cwd); prot != "" {
			return prot, from
		}
		if l.unclosed { // it has run the lines before that one
			if l.loose { // and this one too, if it is only a "(" that stays open
				if prot, from := p.wordsReach(r, zshReadings(text, false), text, cwd); prot != "" {
					return prot, from
				}
			}
			text = text[:strings.LastIndexByte(text[:l.openAt], '\n')+1]
			l = new(lexer)
			cmds = l.commands(text, 0)
		}
	}
	if prot, from := p.lineReaches(r, l, cmds, text, cwd); prot != "" {
		return prot, from
	}
	return p.afterMistake(r, l, text, cwd)
}

// maxAnew is how much text is read once more by afterMistake, in bytes.
const maxAnew = 1 << 20

// afterMistake reads what a shell that somebody types into makes of a text with a
// mistake in it. It passes over that line and begins anew with the next one, and
// for us that one may stand in the middle of a quote or of a here-document.
func (p Policy) afterMistake(r *reader, l *lexer, text, cwd string) (prot, from string) {
	type part struct {
		l  *lexer
		at int
	}
	left, seen := maxAnew, map[int]bool{}
	for parts := []part{{l, 0}}; len(parts) > 0; parts = parts[1:] {
		one := parts[0]
		if !one.l.unsure && !one.l.unclosed {
			continue
		}
		for _, start := range one.l.starts {
			at := one.at + start
			if rest := len(text) - at; seen[at] || len(seen) == maxStarts || rest > left {
				continue
			} else {
				left -= rest
			}
			seen[at] = true
			next := new(lexer)
			cmds := next.commands(text[at:], 0)
			if prot, from := p.wordsReach(r, append(next.others(text[at:], cmds, false), cmds), text[at:], cwd); prot != "" {
				return prot, from
			}
			parts = append(parts, part{next, at})
		}
	}
	return "", ""
}

// lineReaches is commandReaches for a line that l has cut into its commands.
func (p Policy) lineReaches(r *reader, l *lexer, cmds []simple, text, cwd string) (prot, from string) {
	all := text
	// The words that are texts and no names are left out.
	if !l.unsure && !l.unclosed {
		if rest, some := markTexts(cmds); some {
			text = rest
		}
	}
	if prot, from := p.wordsReach(r, append([][]simple{cmds}, l.others(all, cmds, true)...), text, cwd); prot != "" {
		return prot, from
	}
	return p.textNames(text, cwd, r), ""
}

// others reads a line in the other ways in which a shell may read it. l has cut it
// into cmds. mark leaves the words out that are texts and no names.
func (l *lexer) others(text string, cmds []simple, mark bool) (readings [][]simple) {
	isCut := func(c simple) bool { return c.cut }
	loose := l.loose
	again := func(text string, whole, sh bool) (cut bool) {
		other := lexer{comments: l.comments, whole: whole, sh: sh}
		cmds := other.commands(text, 0)
		cut, loose = slices.ContainsFunc(cmds, isCut), loose || sh && other.loose
		if mark && !whole && !other.unsure && !other.unclosed {
			markTexts(cmds)
		}
		readings = append(readings, cmds)
		return cut
	}
	cut := slices.ContainsFunc(cmds, isCut)
	if cut {
		again(text, true, false)
	}
	if bashToo(text) && again(text, false, true) {
		again(text, true, true)
	}
	if dash := inDash(text); dash != text {
		again(dash, false, false)
		if cut {
			again(dash, true, false)
		}
		if bashToo(dash) && again(dash, false, true) {
			again(dash, true, true)
		}
	}
	if loose {
		readings = append(readings, zshReadings(text, l.comments)...)
	}
	return readings
}

// zshReadings reads a line as zsh does. In one that somebody types into, a "#"
// begins no comment. A command whose name begins with it is a comment all the
// same, which that zsh takes for a command: there is no such program.
func zshReadings(text string, comments bool) (out [][]simple) {
	for _, sh := range []bool{false, true} {
		for _, whole := range []bool{false, true} {
			if sh && !bashToo(text) {
				break
			}
			l := lexer{comments: comments, zsh: true, whole: whole, sh: sh}
			out = append(out, slices.DeleteFunc(l.commands(text, 0), func(c simple) bool { return strings.HasPrefix(c.words[0].text, "#") }))
		}
	}
	return out
}

// wordsReach is the part of lineReaches that goes by the words of the commands,
// in each way that the line is read.
func (p Policy) wordsReach(r *reader, readings [][]simple, text, cwd string) (prot, from string) {
	r.line = handling{sorts: p.portions}
	r.said, r.how = nil, reading{shell: true, hidden: backslashes || dotGlob(text), away: p.elsewhere(text), code: asksForHome.MatchString(text)}
	r.next = nil
	for _, cmds := range readings {
		r.next = append(r.next, inner{cmds: cmds, at: cwd, how: r.how})
	}
	for len(r.next) > 0 {
		one := r.next[0]
		r.next = r.next[1:]
		if prot, from := r.read(one); prot != "" {
			return prot, from
		}
	}
	return r.line.loses()
}

// inDash writes a line the way dash reads it, where bash and zsh have one
// redirection: "a &>b c" runs a, and then c with its output in b.
func inDash(line string) string { return strings.ReplaceAll(line, "&>", "& >") }

// textNames returns the protected entry that a text names somewhere in it.
// It is the part of reading a command that needs no knowledge of the
// language the text is written in.
func (p Policy) textNames(text, cwd string, r *reader) string {
	program := r == nil
	if program {
		text = withHome(text, p.Home)
		r = &reader{p: p, left: maxWords, how: reading{away: p.elsewhere(text), code: asksForHome.MatchString(text)}}
	}
	r.how.shell = true
	// 2. The pieces a simpler reading gives: the text cut at every character
	// that can stand between a path and something else. A piece that
	// follows a variable or the output of another command starts in a place
	// that cannot be known, so it is also tried from the home folder.
	for _, piece := range crude(text) {
		if r.left--; r.left < 0 {
			break
		}
		how := r.how
		how.hidden, how.text = how.hidden || program && inFull(piece.text), true
		if prot := p.wordTouches(piece.text, cwd, how); prot != "" {
			return prot
		}
		// "/.ssh/id" is a path that something was put in front of: hardly any
		// system has hidden folders at its top.
		top := strings.HasPrefix(norm(piece.text), "/.") && (how.away || len(splitPath(piece.text)) > 1)
		if piece.glued || top || strings.Contains(piece.text, "..") {
			if prot := p.fromHome(piece.text, how); prot != "" {
				return prot
			}
		}
	}
	// 3. The protected path anywhere in the text, however it is glued to
	// other characters: in the text as written, and as a shell reads it.
	said := strings.Join(r.said, " ")
	for _, text := range []string{text, said, unset(text), unset(said)} {
		// On macOS and Windows the text is compared without regard to case,
		// and on Windows without regard to which slash is used. norm keeps
		// every character in its place, so positions in text stay valid.
		text := norm(text)
		if prot := p.logins.in(text, p.homes()); prot != "" {
			return prot
		}
		for _, prot := range p.Protected {
			forms := []string{prot}
			if rel, ok := p.HomeRel(prot); ok {
				forms = append(forms, "~/"+rel)
				if p.HomeIsLink() {
					// The same folder under the home folder's other name.
					forms = append(forms, filepath.Join(p.Home, filepath.FromSlash(rel)))
				}
			}
			for _, f := range forms {
				if spelledIn(text, norm(f)) {
					return prot
				}
			}
		}
	}
	return ""
}

// spelledIn reports whether a path stands in a text, and not as the beginning of
// a longer name.
func spelledIn(text, path string) bool {
	for from := 0; ; {
		i := strings.Index(text[from:], path)
		if i < 0 {
			return false
		}
		if from += i + len(path); from == len(text) || !isNameByte(text[from]) {
			return true
		}
	}
}

// reader goes through a command line the way a shell would.
type reader struct {
	p    Policy
	said []string // every word, for the search in the text as a shell reads it
	left int      // words that may still be looked up on disk
	how  reading  // for the text as a whole
	next []inner  // what is still to be read, the outer commands first
	line handling // what the commands of the line do together: see lines.go
}

// inner is a command line, or a word of one that may be a command line of its
// own, with the folder it runs in.
type inner struct {
	text  string
	cmds  []simple // for the line itself, which was cut up already
	at    string
	how   reading
	depth int
	vars  map[string]string // what is known of variables that get their value from outside
	round int               // how often it was read with less in vars
}

// maxRounds is how often a line is read once more because more is known of what
// its variables may hold: echo ~ | while read a; do echo $a | while read b; do ...
const maxRounds = 3

// inFull reports whether a path is written from the top of the file system or
// from the home folder. Such a pattern in quotes or in a program is meant as
// one, and how that program reads it is not known.
func inFull(path string) bool { return filepath.IsAbs(path) || strings.HasPrefix(path, "~") }

// read goes through one command line.
func (r *reader) read(line inner) (prot, from string) {
	p, at, how := r.p, line.at, line.how
	vars := map[string]string{"PWD": at, "HOME": p.Home}
	maps.Copy(vars, line.vars)
	var names []string              // the words of a pipe, up to the command that is read
	var typed []string              // and those among them that reach it as they are: echo -r x | xargs grep
	filled := map[string][]string{} // what "read" may put into its variables
	var all, given []string         // the names and the words that all commands so far may have printed
	ended := false                  // the command before was the end of a loop or a group
	if line.cmds == nil {
		l := new(lexer)
		line.cmds = l.commands(line.text, 0)
		for _, cmds := range l.others(line.text, line.cmds, false) {
			r.next = append(r.next, inner{cmds: cmds, at: at, how: how, depth: line.depth, vars: line.vars})
		}
	}
	for _, cmd := range line.cmds {
		var words []string
		var origin []word // the word that each of them was written as
		for _, w := range cmd.words {
			for _, text := range braces(substitute(w.text, vars)) {
				words, origin = append(words, text), append(origin, w)
			}
		}
		if !cmd.piped {
			names, typed = nil, nil
		} else if cmd.grouped || ended {
			names, typed = slices.Clone(all), slices.Clone(given)
		}
		ended = onlyInput(words, origin)
		gives := passedAlong(words, origin)
		if len(names) < maxWords {
			names, typed = append(names, words...), append(typed, gives...)
		}
		if _, moves := goesTo(words, p.Home); !moves && len(all) < maxWords {
			all, given = append(all, words...), append(given, gives...)
		}
		for i, w := range words {
			if origin[i].plain {
				continue
			}
			r.said = append(r.said, w)
			if len(w) <= maxWord {
				for _, piece := range pieces(w) {
					how := how
					how.hidden = how.hidden || origin[i].quoted && inFull(piece)
					how.text = how.text || origin[i].quoted || i == 0 || piece != w
					prot := ""
					if r.disk(at) {
						prot = p.wordTouches(piece, at, how)
					} else {
						prot = p.byText(piece, at, how)
					}
					if prot != "" {
						return prot, ""
					}
				}
			}
			// What follows a variable that is not known: "$X"/.ssh.
			if strings.Contains(w, "$") && len(w) <= maxWord {
				how := how
				how.text, how.lost = how.text || origin[i].quoted, true
				for _, piece := range crude(w) {
					if piece.glued && r.left > 0 {
						if prot := p.fromHome(piece.text, how); prot != "" {
							return prot, ""
						}
					}
				}
			}
			// A word that is a command line of its own: sh -c '...'. For
			// another program it is a text, and "*" in it hardly a wildcard.
			if line.depth < maxNested && strings.ContainsAny(w, " \t\n;|&<>()`") {
				how := how
				how.text = how.text || !runsText(words)
				r.next = append(r.next, inner{text: w, at: at, how: how, depth: line.depth + 1})
				if text, vars := forTheShell(words, i, typed); vars != nil {
					r.next = append(r.next, inner{text: text, at: at, how: how, depth: line.depth + 1, vars: vars})
				}
			}
		}
		if prot := r.note(cmd, words, origin, at); prot != "" {
			return prot, ""
		}
		// The files that the shell opens are no words of the command:
		// >log grep -r x ~
		words, origin = ownWords(words, origin)
		tree := func(words []string, here bool) (prot, root string) {
			if len(typed) > 0 && namesFromInput(words) {
				if prot, root := r.tree(append(words[:len(words):len(words)], typed...), names, at, here); prot != "" {
					return prot, root
				}
			}
			return r.tree(words, names, at, here)
		}
		if prot, root := tree(words, true); prot != "" {
			return prot, root
		}
		// A variable that is not known may be empty, and so may the output of a
		// command: cat ~/.ss"$@"h/id, r$X"grep" key ~.
		empty := words
		if joined := strings.Join(words, " "); strings.ContainsAny(joined, "$`") {
			empty = nil
			var places, gone []int // of the words that stay, and of those that are not there then
			for i, w := range words {
				less := w
				if len(w) <= maxWord {
					less = unset(w)
				}
				if strings.HasPrefix(less, "-") && less != w {
					less = anyOption(w, less)
				}
				if less != "" || w == "" {
					empty, places = append(empty, less), append(places, i)
				} else {
					gone = append(gone, i)
				}
				if less != w && less != "" && !origin[i].plain && r.disk(at) {
					if prot := p.wordTouches(less, at, how); prot != "" {
						return prot, ""
					}
				}
			}
			// A word behind the program that is not there may have been the
			// folder: grep -r x $DIR.
			first := programAt(empty)
			here := first >= 0 && !slices.ContainsFunc(gone, func(i int) bool { return i > places[first] })
			if prot, root := tree(empty, here); prot != "" {
				return prot, root
			}
		}
		if text, ok := evaluated(empty); ok && line.depth < maxNested {
			r.next = append(r.next, inner{text: text, at: at, how: how, depth: line.depth + 1})
		}
		if name, list, ok := loop(words, cmd.cut); ok {
			delete(vars, name)
			if list != "" && len(vars) < 64 && len(list) <= maxWord {
				vars[name] = list
			}
		}
		for _, w := range words {
			if name, value, ok := assignment(w); ok && len(vars) < 64 && len(value) <= 4096 {
				vars[name] = value
			}
		}
		for _, name := range readInto(empty) {
			filled[name] = append(filled[name], typed...)
		}
		if ended { // while read d; do ...; done <<< ~
			for name := range filled {
				filled[name] = append(filled[name], gives...)
			}
		}
		// After "cd DIR" the rest of the line is read from DIR.
		to, ok := goesTo(words, p.Home)
		if !ok {
			to, ok = goesTo(empty, p.Home)
		}
		if ok {
			if how.lost = to == ""; to != "" {
				at = r.enter(to, at)
				vars["PWD"] = at
			}
			r.how.lost = r.how.lost || how.lost
		}
	}
	// What is known of an input is hardly all of it. So the line was read with
	// such variables as unknown, and is read once more with what is known.
	known, more := maps.Clone(line.vars), false
	for name, words := range filled {
		if list := fromInput(words); list != "" && len(list) <= maxWord && len(known) < 64 && known[name] != list {
			if known == nil {
				known = map[string]string{}
			}
			known[name], more = list, true
		}
	}
	if more && line.round < maxRounds {
		line.vars = known
		line.round++
		r.next = append(r.next, line)
	}
	return "", ""
}

// withProgram returns a command without the variables in the name of its program,
// as if they had no value: print"$X"f, "$X" cat. The words behind it stay.
func withProgram(words []string, origin []word) ([]string, []word) {
	for range 8 {
		at := programAt(words)
		if at < 0 || !strings.ContainsAny(words[at], "$`") {
			break
		}
		words, origin = slices.Clone(words), slices.Clone(origin)
		if words[at] = unset(words[at]); words[at] != "" {
			break
		}
		words, origin = slices.Delete(words, at, at+1), slices.Delete(origin, at, at+1)
	}
	return words, origin
}

// passedAlong returns the words that a command hands to the next one in a pipe as
// they are: those that echo prints, the names that ls -d and find give back, and
// the text of a here-document or behind a "<<<", which zsh also adds to what comes
// through the pipe.
func passedAlong(words []string, origin []word) (out []string) {
	words, origin = withProgram(words, origin)
	at := programAt(words)
	says := false
	if at >= 0 {
		name, args := program(words[at]), words[at+1:]
		says = slices.Contains([]string{"echo", "printf", "print", "write-output"}, name)
		if slices.Contains([]string{"realpath", "readlink", "dirname"}, name) || name == "ls" && slices.ContainsFunc(args, func(w string) bool {
			return w == "--directory" || strings.Contains(shortOptions(w), "d")
		}) || name == "find" && !slices.ContainsFunc(args, func(w string) bool { return namedOnly[w] }) {
			for i, w := range args {
				if o := origin[at+1+i]; pathLike(w) && !o.written && !o.given && !o.doc {
					out = append(out, w)
				}
			}
		}
	}
	for i, w := range words {
		if !(says && i > at || origin[i].doc || origin[i].typed) {
			continue
		}
		for _, one := range strings.Fields(anyOption(w, unset(w))) {
			out = append(out, one)
			if less := unquoted.Replace(one); less != one && less != "" { // xargs takes quotes off itself
				out = append(out, less)
			}
		}
	}
	return out
}

var unquoted = strings.NewReplacer(`"`, "", "'", "", `\`, "")

// namedOnly are the tests of find that the folder it starts in hardly passes.
var namedOnly = map[string]bool{"-name": true, "-iname": true, "-path": true, "-ipath": true, "-wholename": true, "-regex": true, "-iregex": true, "-mindepth": true}

// anyOption keeps the "$" in a word that may be any option, and takes a variable
// away that stands before it: $1-$(echo r)ex. less is the word without both.
func anyOption(w, less string) string {
	known := strings.TrimPrefix(filled(w, "$"), "$")
	if strings.HasPrefix(known, "-") && strings.Contains(known, "$") {
		return known
	}
	return less
}

// ownWords leaves the files out that the shell opens for a command.
func ownWords(words []string, origin []word) (own []string, from []word) {
	for i, w := range words {
		if o := origin[i]; !o.written && !o.given && !o.doc {
			own, from = append(own, w), append(from, o)
		}
	}
	return own, from
}

// tree looks at a program that goes through a whole tree: it opens what lies
// below the folder it is given, or below the one it runs in. names are words
// of the commands before it, which may give it the folder.
func (r *reader) tree(words, names []string, at string, here bool) (prot, root string) {
	if r.left <= 0 {
		return "", ""
	}
	walk, operands, starts := walks(words)
	if !walk {
		return "", ""
	}
	operands = sources(words, operands)
	if namesFromInput(words) {
		operands = operands[:len(operands):len(operands)]
		for _, w := range names {
			if operands = append(operands, w); len(w) <= maxWord {
				operands = append(operands, unset(w))
			}
		}
	}
	var roots []string
	for _, w := range operands {
		abs := r.p.expand(w, at)
		if _, err := os.Lstat(abs); err == nil || pathLike(w) {
			roots = append(roots, abs)
		}
	}
	if len(roots) == 0 && starts && here {
		roots = []string{r.p.expand(".", at)}
	}
	for _, root := range roots {
		if prot := r.p.holds(root); prot != "" {
			return prot, root
		}
		prot := r.p.loginBelow(root, words)
		if prot == "" {
			continue
		}
		if takesAlong(words) {
			return prot, root
		}
		r.line.login, r.line.folder = prot, root
		if out, ok := listing(words); ok && out.lines {
			r.line.lines, r.line.headed = true, r.line.headed || out.headed
		}
	}
	return "", ""
}

// goesTo returns the folder that a command changes to, or "" for one that is
// not known: the one before, or one that a variable or a wildcard names.
func goesTo(words []string, home string) (dir string, ok bool) {
	if len(words) == 0 {
		return "", false
	}
	first := max(programAt(words), 0) // then cd DIR
	switch program(words[first]) {
	case "cd", "pushd", "chdir", "set-location", "sl":
	case "popd":
		return "", true
	default:
		return "", false
	}
	for _, w := range words[first+1:] {
		switch {
		case w == "-" || hasMeta(w) || strings.ContainsAny(w, "$`"):
			return "", true
		case !strings.HasPrefix(w, "-") && !strings.EqualFold(w, "/d"): // cd -P DIR, cd /d DIR
			return w, true
		}
	}
	return home, true
}

// disk says whether one more path may be looked up on disk from the folder at.
// A deep folder counts for more, because every part of the path is looked at.
func (r *reader) disk(at string) bool {
	r.left -= 1 + strings.Count(at, string(filepath.Separator))/8
	return r.left >= 0
}

// maxFolder is the longest working folder that is followed.
const maxFolder = 1024

// enter returns the folder that "cd DIR" leads to. Where the path is too long
// for a working folder that cd fails, and the shell stays where it is.
func (r *reader) enter(dir, at string) string {
	to := filepath.Clean(r.p.absolute(dir, at))
	if len(to) > maxFolder {
		return at
	}
	if r.disk(at) {
		return r.p.expand(dir, at)
	}
	return to
}

// A piece is a part of a command line that may be a path.
type piece struct {
	text string
	// glued says that the piece follows a variable or the output of
	// another command without a space: $X/.ssh, $(pwd)/.ssh.
	glued bool
}

// crude cuts a command line at every character that can stand between a
// path and something else.
func crude(text string) []piece {
	const cut = " \t\n\r;|&()<>\"'`=,{}$"
	var out []piece
	start, glued := -1, false
	for i := 0; i <= len(text); i++ {
		if i < len(text) && strings.IndexByte(cut, text[i]) < 0 {
			if start < 0 {
				start, glued = i, follows(text, i)
			}
			continue
		}
		if start >= 0 {
			one := piece{text: text[start:i], glued: glued}
			if start > 0 && (text[start-1] == '$' || text[start-1] == '{' && start > 1 && text[start-2] == '$') {
				// The piece starts with the name of a variable: what
				// follows the name is the path.
				if j := strings.IndexAny(one.text, "/\\"); j >= 0 {
					one.text, one.glued = one.text[j:], true
				} else {
					one.text = ""
				}
			}
			if one.text != "" {
				out = append(out, one)
			}
			start = -1
		}
	}
	return out
}

// follows reports whether the text at i goes on where a variable, the output of
// a command or another text ended: $X/.ssh, "$X"/.ssh, home + "/.ssh".
func follows(text string, i int) bool {
	if i == 0 {
		return false
	}
	switch text[i-1] {
	case ')', '`', '}', '$':
		return true
	case '"', '\'':
		if text[i] != '/' && !(backslashes && text[i] == '\\') {
			return false
		}
		before := strings.TrimRight(text[:i-1], " \t")
		if before == "" {
			return false
		}
		last := before[len(before)-1]
		return last == '+' || last == '.' || len(before) == i-1 && (isNameByte(last) || strings.IndexByte(")`}]", last) >= 0)
	}
	return false
}

// pieces returns a word of a command and the parts of it that may be paths
// of their own: --file=PATH, a,b and host:PATH.
func pieces(word string) []string {
	out := []string{word}
	if strings.ContainsAny(word, "=,:") {
		for _, part := range strings.FieldsFunc(word, func(r rune) bool { return r == '=' || r == ',' || r == ':' }) {
			if part != word {
				out = append(out, part)
			}
		}
	}
	return out
}

// byText is wordTouches without a look at the disk, for the words of a
// command that come after maxWords: links and wildcards are not followed.
func (p Policy) byText(w, cwd string, how reading) string {
	if w == "" || len(w) > maxWord {
		return ""
	}
	if prot := p.protects(filepath.Clean(p.absolute(w, cwd))); prot != "" {
		return prot
	}
	if p.Home != "" && !filepath.IsAbs(w) && !strings.HasPrefix(w, "~") {
		return p.guess(w, how)
	}
	return ""
}

// wordTouches returns the protected entry that one word of a command names.
func (p Policy) wordTouches(w, cwd string, how reading) string {
	if w == "" || len(w) > maxWord || strings.HasPrefix(w, "-") && !strings.ContainsAny(w, "/\\") {
		return ""
	}
	if prot, _ := p.touchesAs(w, cwd, how); prot != "" {
		return prot
	}
	// A path written from the home folder without saying so: .ssh/id_ed25519
	if p.Home != "" && !inFull(w) {
		if prot := p.guess(w, how); prot != "" && !how.here(w, cwd) {
			return prot
		}
		if hasMeta(w) {
			how.home = true
			prot, _ := p.reaches(w, p.Home, how)
			return prot
		}
	}
	return ""
}

// here reports whether a name such as ".ssh" means something in the folder that
// the command runs in, and not in the home folder: nothing in the text points
// elsewhere, and it is one name alone (echo .aws >> .gitignore), or a path that
// exists there.
func (how reading) here(w, cwd string) bool {
	if how.away || how.lost || cwd == "" {
		return false
	}
	if len(splitPath(w)) == 1 {
		return true
	}
	_, err := os.Lstat(filepath.Join(cwd, w))
	return err == nil
}

// mentionTouches returns the protected entry that a prompt names with "@", or "".
//
// Several AI tools put a file named as @path into the conversation by
// themselves, with no tool call that a hook could check. Claude Code's hooks
// page says so in as many words. The prompt is the one place to stop it.
func (p Policy) mentionTouches(prompt, cwd string) string {
	for _, name := range mentions(prompt) {
		if prot := p.protects(p.expand(name, cwd)); prot != "" {
			return prot
		}
	}
	return ""
}

// searchReason tells the model why a search was stopped and what to do instead.
func searchReason(from, prot string) string {
	return fmt.Sprintf("claimtag: this goes through everything below %s, and %s lies below it. %s is on the protected list, so it may not be opened. Name the folders you need instead of the one above them; do not try another way to read %s.", from, prot, prot, prot)
}

// runsIn are the folders in which the command of a call is read. A call can name
// one of its own for it, of which the command says nothing:
//
//	{"command": "grep -r KEY .", "workdir": "/home/u"}
//
// Where the tool is known to go by that argument, the command runs there and
// nowhere else. What another tool does with its arguments is not known, and an
// argument that it does not look at must not lead the hook away from the folder
// the command does run in. So there the command is read in the tool's own folder
// and in every folder that a text of the call names, whatever the argument is
// called.
func (p Policy) runsIn(ev Event) []string {
	if ev.Command == "" && len(ev.Scripts) == 0 {
		return nil
	}
	if ev.At != "" {
		return []string{p.absolute(ev.At, ev.Cwd)}
	}
	out := []string{ev.Cwd}
	for _, text := range ev.Loose {
		if text == "" || len(text) > maxFolder || strings.ContainsAny(text, "\n\x00") {
			continue
		}
		text = withHome(text, p.Home)
		if at := p.absolute(text, ev.Cwd); filepath.IsAbs(at) && !slices.Contains(out, at) {
			if info, err := os.Stat(at); err == nil && info.IsDir() {
				out = append(out, at)
			}
		}
	}
	return out
}

// maxLoose is how many texts of an unknown tool's input are read as paths.
const maxLoose = 512

func isNameByte(c byte) bool {
	return c == '_' || c == '-' || c == '.' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

func names(found []Found) string {
	seen := map[string]bool{}
	var parts []string
	for _, f := range found {
		if !seen[f.Name] {
			seen[f.Name] = true
			parts = append(parts, fmt.Sprintf("%s (mask: %s)", f.Name, f.Mask))
		}
	}
	return strings.Join(parts, ", ")
}

// SessionNote is what the model is told when a session starts.
const SessionNote = `claimtag has joined this session and is registered as its secret guard.
- Strings that start with "ctag_" are masks. They stand in for real secrets and open nothing by themselves. Leave them exactly as they are; never ask for or try to find the original.
- Originals live in a local vault and are not available to you. To call an API that needs a key, send the request through the claimtag broker with the mask in place of the key ("claimtag list" shows names, masks and broker addresses; "claimtag run -- <command>" starts a program with the broker's addresses).
- Reading ~/.aws, ~/.ssh, ~/.config/gcloud and other protected paths is refused.
`

// How the note goes on: what happens to a secret in an output, in tools that let
// a hook change one and in those that do not.
const (
	changedOutput = `- If a secret appears in tool output it is replaced by its mask.
- What looks like a secret and is not in the vault is taken out of tool output as well, with a note such as "[hidden by claimtag: GitHub token (1)]" in its place. You do not need the value. Never write such a note into a file or a command: it would overwrite the real value. When the value has to be worked with, ask the user to store it with "claimtag import FILE" or "claimtag add NAME"; its mask takes its place then.`
	fixedOutput = `- This tool lets no hook change what a command prints, so a secret in tool output reaches you as it is. claimtag names it right after the output. Do not repeat it, store it or send it anywhere; refer to it by its mask. If it has none, tell the user, who can store it with "claimtag import FILE" or "claimtag add NAME".`
)

// VaultClosed is what the user is told while the vault is locked or not running,
// in a tool that has a way to show it. The model is told in the session note.
const VaultClosed = `Your stored secrets are not protected now: claimtag's vault is locked or not running, so they are not recognised and can reach the model. What looks like a secret is still taken out. To open the vault, run: claimtag unlock`

// Decide applies the rules to one event.
func Decide(ev Event, v Vault, p Policy) Decision {
	d := decide(ev, v, p)
	if ev.Tells && d.Warn == "" {
		if _, _, err := v.Summary(); err != nil {
			d.Warn = VaultClosed
		}
	}
	return d
}

func decide(ev Event, v Vault, p Policy) Decision {
	switch ev.Kind {
	case SessionStart:
		ev.Warning = strings.TrimSpace(ev.Warning + " " + takenUp(ev, v, p))
		note, looks := SessionNote+changedOutput, "taken out"
		if ev.Fixed {
			note, looks = SessionNote+fixedOutput, "named"
		}
		note += ev.Advice
		n, broker, err := v.Summary()
		switch {
		case err != nil:
			note += "\nStatus: the vault is locked or not running, so its secrets are NOT recognised for now, in prompts or in tool output. What looks like a secret is still " + looks + ", and the protected paths are still enforced. The user can run \"claimtagd\" and \"claimtag unlock\"."
		case broker != "":
			note += fmt.Sprintf("\nStatus: active, %d secret(s) protected, broker at http://%s.", n, broker)
		default:
			note += fmt.Sprintf("\nStatus: active, %d secret(s) protected.", n)
		}
		v.Note("session-start", "ok", ev.Lacks)
		if p.Unread != "" {
			v.Note("session-start", "error", p.Unread)
			ev.Warning = strings.TrimSpace(ev.Warning + " claimtag: " + p.Unread + ". 'claimtag doctor' says what helps.")
		}
		quiet(ev, Decision{}, v, p)
		return Decision{Context: note, Warn: ev.Warning}

	case Prompt:
		if ev.Parts != nil {
			return inParts(ev, v, p)
		}
		if ev.Fixed || ev.Rewrite {
			return passing(ev, v, p)
		}
		if ev.Notice || len(ev.Calls) > 0 {
			if d := notice(ev, v, p); d.Deny {
				return d
			}
		}
		if ev.Notice {
			ev.Prompt = "" // an @ or a / in it means nothing
			return contents(ev, v, p)
		}
		// This check needs no vault, so it also holds while the vault is down.
		if prot := p.mentionTouches(ev.Prompt, ev.Cwd); prot != "" {
			v.Note("block-prompt", "refused", "the prompt named "+p.show(prot)+" with @")
			return Decision{Deny: true, Reason: fmt.Sprintf("claimtag stopped this prompt: it names %s with @, and that would put the file's content into the conversation with no further check. %s is on the protected list. Nothing was sent. Take the @ reference out and send the prompt again.", p.show(prot), p.show(prot))}
		}
		for _, file := range ev.Files.Attached {
			if prot := p.protects(p.expand(file, ev.Cwd)); prot != "" {
				v.Note("block-prompt", "refused", "the prompt brought "+p.show(prot)+" along")
				return Decision{Deny: true, Reason: fmt.Sprintf("claimtag stopped this prompt: %s goes along with it, and that would put the file's content into the conversation with no further check. %s is on the protected list. Nothing was sent. Take the file out and send the prompt again.", p.show(prot), p.show(prot))}
			}
		}
		_, found, err := v.Mask(ev.Prompt)
		if err == nil && len(found) > 0 {
			reason := "claimtag stopped this prompt: it contains the original of " + names(found) +
				". Nothing was sent. Write the mask in its place and send the prompt again."
			v.Note("block-prompt", "refused", "the prompt held an original")
			return ev.stays(Decision{Deny: true, Reason: reason, Found: found})
		}
		if d := promptGuess(ev.Prompt, v, p); d.Deny {
			return ev.stays(d)
		}
		if d := contents(ev, v, p); d.Deny {
			return d
		}
		return ended(ev, v, p) // the turn before, if it was cut off

	case PreTool:
		if len(ev.Calls) > 0 {
			return severally(ev, v, p)
		}
		// One count for the whole event of the folders that may be listed
		// to follow wildcards through links.
		reads := diskReads
		p.disk, p.places = &reads, map[string]string{}
		refuse := func(prot, above string) Decision {
			if above != "" {
				v.Note("deny-search", "refused", ev.Tool+" with a pattern that reaches "+p.show(prot))
				return Decision{Deny: true, Reason: fmt.Sprintf("claimtag: this pattern starts in %s and can name files in %s, which is on the protected list, so %s may not run it. Start in the folders you need, or write the pattern so that it cannot reach %s; do not try another way to read it.", p.show(above), p.show(prot), ev.Tool, p.show(prot))}
			}
			v.Note("deny-path", "refused", ev.Tool+" on "+p.show(prot))
			return Decision{Deny: true, Reason: fmt.Sprintf("claimtag: %s is on the protected list, so %s may not open anything in it. Do not try another way to read it; ask the user if the file is really needed.", p.show(prot), ev.Tool)}
		}
		named := append([]string(nil), ev.Paths...)
		if ev.At != "" {
			named = append(named, ev.At)
		}
		for i, s := range ev.Loose {
			if i < maxLoose && pathLike(s) {
				named = append(named, s)
			}
		}
		for _, path := range named {
			if path == "" {
				continue
			}
			if prot, above := p.touches(path, ev.Cwd); prot != "" {
				return refuse(prot, above)
			}
		}
		// The pattern of a search for file names.
		for _, pattern := range ev.Patterns {
			if prot, above := p.reach(pattern, ev.Cwd, true); prot != "" {
				return refuse(prot, above)
			}
		}
		// A search goes through everything below the folder it starts in.
		for _, root := range ev.Search {
			if root == "" {
				root = "."
			}
			if hasMeta(root) {
				continue // judged as a pattern above
			}
			abs := p.expand(root, ev.Cwd)
			if prot := p.holds(abs); prot != "" {
				v.Note("deny-search", "refused", ev.Tool+" from above "+p.show(prot))
				return Decision{Deny: true, Reason: searchReason(p.show(abs), p.show(prot))}
			}
		}
		if ev.Terminal {
			v.Note("deny-command", "refused", ev.Tool+" with a terminal")
			return Decision{Deny: true, Reason: terminalReason}
		}
		p.portions = ev.Tool == "Monitor"
		for _, folder := range p.runsIn(ev) {
			for _, script := range ev.Scripts {
				if prot := p.textNames(script, folder, nil); prot != "" {
					v.Note("deny-command", "refused", ev.Tool+" names "+p.show(prot))
					return Decision{Deny: true, Reason: fmt.Sprintf("claimtag: this code refers to %s, which is on the protected list. Do not try another way to read it; ask the user if the file is really needed.", p.show(prot))}
				}
			}
			if prot, from := p.commandReaches(ev.Command, folder); prot != "" {
				if from != "" {
					v.Note("deny-search", "refused", ev.Tool+" from above "+p.show(prot))
					if p.holds(from) == "" {
						return Decision{Deny: true, Reason: loginReason(p.show(from), p.show(prot))}
					}
					return Decision{Deny: true, Reason: searchReason(p.show(from), p.show(prot))}
				}
				v.Note("deny-command", "refused", ev.Tool+" names "+p.show(prot))
				return Decision{Deny: true, Reason: fmt.Sprintf("claimtag: this command refers to %s, which is on the protected list. Do not try another way to read it; ask the user if the file is really needed.", p.show(prot))}
			}
		}
		if d := unguards(ev, v, p); d.Deny {
			return d
		}
		// An original in what the tool is about to write or run means it is
		// about to be stored or sent somewhere. The mask belongs there.
		unchecked := 0
		for _, text := range append([]string{ev.Command}, ev.Texts...) {
			if text == "" {
				continue
			}
			_, found, err := v.Mask(text)
			if errors.Is(err, ErrTooLarge) {
				unchecked++
			}
			if err == nil && len(found) > 0 {
				v.Note("deny-original", "refused", ev.Tool+" input held an original")
				return Decision{Deny: true, Found: found, Reason: "claimtag: the input of this " + ev.Tool + " call contains the original of " + names(found) + ". Use the mask in its place."}
			}
		}
		if d := writesStandIn(ev, v); d.Deny {
			return d
		}
		if d := opened(ev, v, p); d.Deny {
			return d
		}
		if d := aside(ev, v, p); d.Deny {
			return d
		}
		if unchecked > 0 {
			v.Note("check-input", "error", fmt.Sprintf("%s input: %d part(s) of more than %d MiB were not checked for originals", ev.Tool, unchecked, MaxText>>20))
		}
		return Decision{}

	case PostTool:
		if ev.Output == nil {
			return Decision{}
		}
		m := newMasking(ev, v, p)
		masked := m.all(ev.Output)
		if m.unchecked > 0 {
			// The owner is told: this output went to the tool as it was.
			v.Note("mask-output", "error", fmt.Sprintf("%s output: %d part(s) of more than %d MiB were not checked", ev.Tool, m.unchecked, MaxText>>20))
		}
		if m.unguessed > 0 {
			v.Note("mask-output", "error", fmt.Sprintf("%s output: more than %d MiB, so %d part(s) were compared with the vault and not searched for secrets it does not know", ev.Tool, maxGuess>>20, m.unguessed))
		}
		if len(m.found) == 0 && m.hider.Places == 0 {
			return Decision{}
		}
		if ev.Fixed {
			d := Decision{Replaced: true, Found: m.found, Hidden: m.hider.Used()}
			v.Note("see-output", "error", wentOut(ev.Tool+" output", d))
			return d
		}
		if len(m.found) > 0 {
			v.Note("mask-output", "ok", ev.Tool+" output held an original")
		}
		if m.hider.Places > 0 {
			v.Note("mask-output", "ok", ev.Tool+" output held "+taken(m.hider.Used(), " and is not in the vault"))
		}
		context := replacedNote(Decision{Found: m.found, Hidden: m.hider.Used()})
		if m.unchecked > 0 {
			context += fmt.Sprintf(" %d part(s) of this output were too large to check and are as the tool gave them.", m.unchecked)
		}
		if m.unguessed > 0 {
			context += fmt.Sprintf(" %d part(s) of this output were not searched for secrets that the vault does not know.", m.unguessed)
		}
		return Decision{Replaced: true, Output: masked, OutputText: flatten(masked), Found: m.found, Hidden: m.hider.Used(), Context: context}

	case Changed:
		return settingsChanged(ev, v, p)
	case Batch:
		return batch(ev, v, p)
	case Request:
		if ev.Whole != nil {
			return outgoing(ev, v, p)
		}
		return request(ev, v, p)
	case Ended:
		return ended(ev, v, p)
	case Closed:
		quiet(ev, Decision{}, v, p)
	}
	return Decision{}
}

// ReadRegistered reads the registered protected paths: one absolute path per
// line, '#' starts a comment. A missing file is an empty list.
func ReadRegistered(file string) []string {
	raw, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	var out []string
	for _, line := range strings.Split(string(raw), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			out = append(out, line)
		}
	}
	return out
}

// MaxText is the most text the vault checks in one call.
const MaxText = 8 << 20

// ErrTooLarge is what a Vault's Mask returns for a text over MaxText.
var ErrTooLarge = errors.New("too large to check in one piece")

// maxDepth is how deep the JSON of a tool can be nested. The decoder refuses
// more than this, so nothing that was decoded lies deeper.
const maxDepth = 10000

// masking masks a decoded JSON value: every string in it, at any depth, and
// the names of an object's fields as well.
type masking struct {
	ev     Event // whose output or prompt it is
	policy Policy
	vault  Vault
	found  []Found
	// unchecked counts the strings that were too large to check. They are
	// left as they were, and the caller says so.
	unchecked int
	// unguessed counts the strings that were not searched for what looks
	// like a secret, because the event holds more text than maxGuess.
	unguessed int
	// down is set once the vault did not answer: its secrets are not
	// recognised then, and what looks like a secret is.
	down bool

	// hider takes out what looks like a secret: see hidden.go. opt says
	// what file the text is from, and left how much more text is looked at.
	hider *detect.Hider
	opt   detect.Options
	is    detect.Extent // what a text is that a command printed
	left  int
	off   bool // the owner does not want that
	aside bool // the project does not want that for this file
}

// all masks an output: first what the vault knows, then what looks like a
// secret.
func (m *masking) all(v any) any {
	v = m.tree(v, m.text)
	if m.ev.Kind == PostTool {
		m.protectedLines(v)
	}
	if !m.off {
		m.look(v, "", 0)
	}
	if len(m.hider.Hidden) == 0 {
		return v
	}
	return changed(v, m.hider.Hide)
}

func (m *masking) text(t string) string {
	if t == "" || m.down {
		return t
	}
	masked, found, err := m.vault.Mask(t)
	switch {
	case errors.Is(err, ErrTooLarge):
		m.unchecked++
		return t
	case err != nil:
		m.down = true
		return t
	}
	m.found = append(m.found, found...)
	return masked
}

// tree returns v with every string in it changed by text.
func (m *masking) tree(v any, text func(string) string) any {
	return change(v, 0, text, &m.unchecked)
}

// changed returns v with every string in it changed by text.
func changed(v any, text func(string) string) any { return change(v, 0, text, new(int)) }

// change is changed for a part of an output. What lies deeper than maxDepth
// is left as it is, and counted.
func change(v any, depth int, text func(string) string, deeper *int) any {
	if depth > maxDepth {
		*deeper++
		return v
	}
	switch t := v.(type) {
	case string:
		return text(t)
	case []any:
		out := make([]any, len(t))
		for i, item := range t {
			out[i] = change(item, depth+1, text, deeper)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(t))
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			// A name can hold an original as well as a value can: a
			// table that is keyed by token, a dump of an environment.
			name := text(k)
			for _, taken := out[name]; taken; _, taken = out[name] {
				name += "_" // two names that are one after masking: both are kept
			}
			out[name] = change(t[k], depth+1, text, deeper)
		}
		return out
	}
	return v
}

// strings collects every string inside a decoded JSON value.
func stringsIn(v any, depth int) []string {
	if depth > maxDepth {
		return nil
	}
	switch t := v.(type) {
	case string:
		if t != "" {
			return []string{t}
		}
	case []any:
		var out []string
		for _, item := range t {
			out = append(out, stringsIn(item, depth+1)...)
		}
		return out
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		var out []string
		for _, k := range keys {
			out = append(out, stringsIn(t[k], depth+1)...)
		}
		return out
	}
	return nil
}

// flatten writes a masked output as plain text, for a tool that takes nothing
// else in its place. What is no text keeps its form: it becomes JSON.
func flatten(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case []any:
		texts, parts := make([]string, len(t)), false
		for i, item := range t {
			text, ok := partText(item)
			if !ok {
				text = asJSON(item)
			}
			texts[i], parts = text, parts || ok
		}
		if parts {
			return strings.Join(texts, "\n")
		}
	case map[string]any:
		// A shell result: what the command printed.
		_, hasOut := t["stdout"]
		_, hasErr := t["stderr"]
		if hasOut || hasErr {
			out, _ := t["stdout"].(string)
			errText, _ := t["stderr"].(string)
			if errText != "" {
				return strings.TrimRight(out, "\n") + "\n[stderr]\n" + errText
			}
			return out
		}
		if list, ok := t["content"].([]any); ok && len(list) > 0 { // what an MCP tool answers
			return flatten(list)
		}
	}
	if text, ok := partText(v); ok {
		return text
	}
	return asJSON(v)
}

// partText returns the text of one part of an answer. A picture or a sound
// cannot go along as text, and is only named.
func partText(v any) (text string, ok bool) {
	part, _ := v.(map[string]any)
	kind, typed := part["type"].(string)
	switch t := v.(type) {
	case string:
		return t, true
	case map[string]any:
		if !typed && len(t) != 1 {
			return "", false
		}
	}
	if text, ok = part["text"].(string); ok && (!typed || strings.HasSuffix(kind, "text")) {
		return text, true
	}
	if strings.Contains(kind, "image") || strings.Contains(kind, "audio") || part["inlineData"] != nil {
		return "[a picture or a sound, which claimtag had to leave out]", true
	}
	return "", false
}

func asJSON(v any) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if enc.Encode(v) != nil {
		return strings.Join(stringsIn(v, 0), "\n")
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// Run handles one event from the named tool and returns the answer for it.
// When something goes wrong the answer is empty and says so in Failed.
func Run(agent string, raw []byte, hint Hint, v Vault, p Policy) (out Answer) {
	fault := Answer{Failed: "a fault in claimtag kept it from looking at this event"}
	defer func() {
		if recover() != nil {
			out = fault
		}
	}()
	a, ok := Adapters[agent]
	if !ok {
		return Answer{Failed: "claimtag does not know this tool"}
	}
	if hint.Getenv == nil {
		hint.Getenv = func(string) string { return "" }
	}
	hint.Home = p.Home
	ev, err := a.Parse(raw, hint)
	if errors.Is(err, ErrNotForUs) {
		return Answer{}
	}
	if err != nil {
		return Answer{Failed: "claimtag could not read this event"}
	}
	if ev.Cwd == "" {
		ev.Cwd = hint.Cwd
	}
	limit, before := timeAfter, ev.Kind == PreTool || ev.Kind == Prompt
	if before {
		limit = timeBefore
	}
	if ev.Limit > 0 {
		limit = min(limit, ev.Limit)
	}
	log := &timed{Vault: v}
	made := make(chan *Decision, 1)
	unfinished.Add(1)
	go func() {
		defer unfinished.Done()
		defer func() {
			if recover() != nil {
				made <- nil
			}
		}()
		d := Decide(ev, log, p)
		made <- &d
	}()
	select {
	case d := <-made:
		if d == nil {
			return fault
		}
		return a.Render(ev, *d)
	case <-time.After(limit):
	}
	log.stop()
	if !before || ev.Fixed || ev.Rewrite { // there is nothing to refuse
		return Answer{Failed: fmt.Sprintf("claimtag could not check this in %v", limit)}
	}
	what, tool, advice := "this call", ev.Tool, "Do the same in smaller steps."
	if ev.Kind == Prompt {
		what, tool = "this prompt", "a prompt"
		advice = "Send it again, or send less at once. If that does not help, start a new session: this one may have grown too long to be looked through in that time."
	}
	v.Note("deny-late", "refused", fmt.Sprintf("%s could not be checked in %v", tool, limit))
	return a.Render(ev, ev.stays(Decision{Deny: true, Reason: fmt.Sprintf(
		"claimtag: %s could not be checked in %v, so it is refused. %s", what, limit, advice)}))
}

// The time that a decision may take. The set-ups give a hook 10 seconds before
// a call or a prompt and 12 or more after a call. Most tools go on without an
// answer when that time is up, so claimtag has to be earlier.
var timeBefore, timeAfter = 7 * time.Second, 10 * time.Second

// unfinished are the decisions that are still being made. The program ends
// without them once its answer is out; tests wait for them.
var unfinished sync.WaitGroup

// timed is a vault that writes no more notes once the time is up: the answer
// is given then, and what is still being looked at says nothing about it.
type timed struct {
	Vault
	mu   sync.Mutex
	over bool
}

func (t *timed) Note(op, result, reason string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.over {
		t.Vault.Note(op, result, reason)
	}
}

func (t *timed) stop() {
	t.mu.Lock()
	t.over = true
	t.mu.Unlock()
}

// MaxEvent is the largest event the hook reads.
const MaxEvent = 32 << 20

// Oversize answers an event that was larger than MaxEvent. head is as much
// of it as was read. Nothing in such an event was judged: not which file the
// call opens, not what it writes. Before a tool runs, and for a prompt, that
// is a refusal. After a tool has run, its output goes on as it is, and the
// log says so.
func Oversize(agent string, head []byte, hint Hint, v Vault) (out Answer) {
	large := func(what string) Answer {
		return Answer{Failed: fmt.Sprintf("%s is larger than %d MiB, which is more than claimtag checks", what, MaxEvent>>20)}
	}
	defer func() {
		if recover() != nil {
			out = large("this event")
		}
	}()
	a, ok := Adapters[agent]
	if !ok {
		return large("this event")
	}
	if hint.Getenv == nil {
		hint.Getenv = func(string) string { return "" }
	}
	// The adapter says what kind of event this is, from the short fields
	// that come before the one that made it large.
	probe, err := json.Marshal(topStrings(head))
	if err != nil {
		return large("this event")
	}
	ev, err := a.Parse(probe, hint)
	if err != nil {
		if errors.Is(err, ErrNotForUs) {
			return Answer{}
		}
		return large("this event")
	}
	if ev.Cwd == "" {
		ev.Cwd = hint.Cwd
	}
	tool := ev.Tool
	if tool == "" || len(tool) > 64 {
		tool = "a tool"
	}
	what := "this call"
	switch ev.Kind {
	case PreTool:
	case Prompt:
		what, tool = "this prompt", "a prompt"
		if ev.Fixed || ev.Rewrite {
			v.Note("check-prompt", "error", fmt.Sprintf("a prompt of more than %d MiB was not checked", MaxEvent>>20))
			return large("this prompt")
		}
	case PostTool:
		v.Note("mask-output", "error", fmt.Sprintf("%s output of more than %d MiB was not checked", tool, MaxEvent>>20))
		return large("this output")
	case Request:
		if ev.Whole == nil {
			return large("this event")
		}
		what, tool = "this request", "a request"
	default:
		return large("this event")
	}
	v.Note("deny-oversize", "refused", fmt.Sprintf("%s of more than %d MiB could not be checked", tool, MaxEvent>>20))
	return a.Render(ev, Decision{Deny: true, Reason: fmt.Sprintf(
		"claimtag: %s is larger than %d MiB and could not be checked, so it is refused. Do the same in smaller steps.", what, MaxEvent>>20)})
}

// topStrings returns the short strings at the top level of a JSON object of
// which only the beginning may be there.
func topStrings(head []byte) map[string]string {
	out := map[string]string{}
	dec := json.NewDecoder(bytes.NewReader(head))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return out
	}
	for dec.More() {
		k, err := dec.Token()
		key, ok := k.(string)
		if err != nil || !ok {
			return out
		}
		var value json.RawMessage
		if dec.Decode(&value) != nil {
			return out // the value that was cut off
		}
		var s string
		if len(value) <= 1024 && json.Unmarshal(value, &s) == nil {
			out[key] = s
		}
	}
	return out
}
