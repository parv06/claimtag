// Package hook decides what to do with one event from an AI coding tool.
//
// The decision is the same for every tool. What differs is how each tool
// writes its events and reads the answer; that translation is in the
// adapter files of this package, one per tool.
package hook

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// Kind is the moment an event describes.
type Kind int

const (
	Unknown Kind = iota
	SessionStart
	Prompt
	PreTool
	PostTool
)

// Event is one hook event, in the form every adapter translates into.
type Event struct {
	Kind Kind
	// Tool is the tool's name as the AI tool wrote it, for messages.
	Tool string
	// Paths are the files or folders the tool call names.
	Paths []string
	// Command is a shell command the tool call would run.
	Command string
	// Texts are other texts the tool call carries, such as the content of a file to write.
	Texts []string
	// Prompt is what the user typed.
	Prompt string
	// Output is what a tool returned, as decoded JSON: a string, or a
	// structure with strings inside it.
	Output any
	// Cwd is the folder the AI tool works in.
	Cwd string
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
}

// Policy is the list of places no AI tool may open.
type Policy struct {
	Home      string
	Protected []string // absolute paths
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
func norm(s string) string {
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
	if !backslashes {
		return path == dir || strings.HasPrefix(path, dir+string(filepath.Separator))
	}
	return path == dir || strings.HasPrefix(path, dir+"/")
}

// isRoot reports whether a path is the top of a file system: / or C:\.
func isRoot(path string) bool { return filepath.Dir(path) == path }

// NewPolicy builds the protected list: the defaults under home, and the
// registered paths.
func NewPolicy(home string, registered []string) Policy {
	p := Policy{Home: home}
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
	return p
}

// Decision is what the adapter turns into the tool's own answer.
type Decision struct {
	// Deny stops the tool call or the prompt. Reason says why, for the
	// model and for the user.
	Deny   bool
	Reason string
	// Context is text to add for the model.
	Context string
	// Output, when Replaced is true, is the tool output in its own
	// structure with originals replaced; OutputText is the same as plain
	// text, for tools that can only swap a result for a message.
	Replaced   bool
	Output     any
	OutputText string
	// Found lists the secrets that were seen.
	Found []Found
}

// real resolves symbolic links as far as the path exists, so that a link
// into a protected folder is seen for what it is.
func real(path string) string {
	rest := ""
	for p := path; ; {
		if r, err := filepath.EvalSymlinks(p); err == nil {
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

// expand turns a path as written into an absolute one.
func (p Policy) expand(path, cwd string) string {
	switch {
	case path == "~":
		path = p.Home
	case strings.HasPrefix(path, "~/"), backslashes && strings.HasPrefix(path, "~\\"):
		path = filepath.Join(p.Home, path[2:])
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(cwd, path)
	}
	return real(filepath.Clean(path))
}

// protects returns the protected entry that covers path, or "".
func (p Policy) protects(abs string) string {
	for _, prot := range p.Protected {
		if under(abs, prot) {
			return prot
		}
	}
	return ""
}

// show writes a protected path the way a person would: ~/.ssh.
func (p Policy) show(path string) string {
	if p.Home != "" && path != p.Home && under(path, p.Home) {
		return "~/" + filepath.ToSlash(path[len(p.Home)+1:])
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

// commandTouches returns the protected entry a shell command refers to, or "".
//
// It is best effort and errs on the side of refusing. A command can reach a
// file in ways no reading of its text reveals: through a variable, a script,
// a program that builds the path itself.
func (p Policy) commandTouches(command, cwd string) string {
	// The home folder written as a variable.
	text := command
	for _, v := range homeVariables() {
		text = strings.ReplaceAll(text, v, p.Home)
	}
	// 1. Words of the command that are paths.
	words := strings.FieldsFunc(text, func(r rune) bool {
		return strings.ContainsRune(" \t\n\r;|&()<>\"'`=,{}$", r)
	})
	for _, w := range words {
		if w == "" || strings.HasPrefix(w, "-") && !strings.Contains(w, "/") {
			continue
		}
		if prot := p.protects(p.expand(w, cwd)); prot != "" {
			return prot
		}
		// A path written from the home folder without saying so: .ssh/id_ed25519
		if p.Home != "" && !filepath.IsAbs(w) && !strings.HasPrefix(w, "~") {
			if prot := p.protects(filepath.Clean(filepath.Join(p.Home, w))); prot != "" {
				return prot
			}
		}
	}
	// 2. The protected path anywhere in the text, however it is glued to
	// other characters.
	for _, prot := range p.Protected {
		forms := []string{prot}
		if p.Home != "" && prot != p.Home && under(prot, p.Home) {
			forms = append(forms, "~/"+filepath.ToSlash(prot[len(p.Home)+1:]))
		}
		// On macOS and Windows the text is compared without regard to case,
		// and on Windows without regard to which slash is used. norm keeps
		// every character in its place, so positions in text stay valid.
		text := norm(text)
		for _, f := range forms {
			f = norm(f)
			if i := strings.Index(text, f); i >= 0 {
				end := i + len(f)
				if end == len(text) || !isNameByte(text[end]) {
					return prot
				}
			}
		}
	}
	return ""
}

// mentionTouches returns the protected entry that a prompt names with "@", or "".
//
// Several AI tools put a file named as @path into the conversation by
// themselves, with no tool call that a hook could check. Claude Code's hooks
// page says so in as many words. The prompt is the one place to stop it.
func (p Policy) mentionTouches(prompt, cwd string) string {
	for i := 0; i < len(prompt); i++ {
		if prompt[i] != '@' {
			continue
		}
		// "@" starts a mention at the start of the text or after a space or
		// an opening mark; "name@host" is not one.
		if i > 0 && !strings.ContainsRune(" \t\r\n([{<\"'`,;:", rune(prompt[i-1])) {
			continue
		}
		rest := prompt[i+1:]
		var path string
		if strings.HasPrefix(rest, "\"") {
			end := strings.IndexByte(rest[1:], '"')
			if end < 0 {
				continue
			}
			path = rest[1 : 1+end]
		} else {
			end := strings.IndexAny(rest, " \t\r\n")
			if end < 0 {
				end = len(rest)
			}
			// What follows a path in a sentence is not part of it.
			path = strings.TrimRight(rest[:end], ".,;:!?)]}>\"'`")
		}
		if path == "" {
			continue
		}
		if prot := p.protects(p.expand(path, cwd)); prot != "" {
			return prot
		}
	}
	return ""
}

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
- If a secret appears in tool output it is replaced by its mask.`

// Decide applies the rules to one event.
func Decide(ev Event, v Vault, p Policy) Decision {
	switch ev.Kind {
	case SessionStart:
		note := SessionNote
		n, broker, err := v.Summary()
		switch {
		case err != nil:
			note += "\nStatus: the vault is locked or not running, so masking of prompts and tool output is OFF for now. The protected paths are still enforced. The user can run \"claimtagd\" and \"claimtag unlock\"."
		case broker != "":
			note += fmt.Sprintf("\nStatus: active, %d secret(s) protected, broker at http://%s.", n, broker)
		default:
			note += fmt.Sprintf("\nStatus: active, %d secret(s) protected.", n)
		}
		v.Note("session-start", "ok", "")
		return Decision{Context: note}

	case Prompt:
		// This check needs no vault, so it also holds while the vault is down.
		if prot := p.mentionTouches(ev.Prompt, ev.Cwd); prot != "" {
			v.Note("block-prompt", "refused", "the prompt named "+p.show(prot)+" with @")
			return Decision{Deny: true, Reason: fmt.Sprintf("claimtag stopped this prompt: it names %s with @, and that would put the file's content into the conversation with no further check. %s is on the protected list. Nothing was sent. Take the @ reference out and send the prompt again.", p.show(prot), p.show(prot))}
		}
		_, found, err := v.Mask(ev.Prompt)
		if err != nil || len(found) == 0 {
			return Decision{}
		}
		reason := "claimtag stopped this prompt: it contains the original of " + names(found) +
			". Nothing was sent. Write the mask in its place and send the prompt again."
		v.Note("block-prompt", "refused", "the prompt held an original")
		return Decision{Deny: true, Reason: reason, Found: found}

	case PreTool:
		for _, path := range ev.Paths {
			if path == "" {
				continue
			}
			if prot := p.protects(p.expand(path, ev.Cwd)); prot != "" {
				v.Note("deny-path", "refused", ev.Tool+" on "+p.show(prot))
				return Decision{Deny: true, Reason: fmt.Sprintf("claimtag: %s is on the protected list, so %s may not open anything in it. Do not try another way to read it; ask the user if the file is really needed.", p.show(prot), ev.Tool)}
			}
		}
		if ev.Command != "" {
			if prot := p.commandTouches(ev.Command, ev.Cwd); prot != "" {
				v.Note("deny-command", "refused", ev.Tool+" names "+p.show(prot))
				return Decision{Deny: true, Reason: fmt.Sprintf("claimtag: this command refers to %s, which is on the protected list. Do not try another way to read it; ask the user if the file is really needed.", p.show(prot))}
			}
		}
		// An original in what the tool is about to write or run means it is
		// about to be stored or sent somewhere. The mask belongs there.
		for _, text := range append([]string{ev.Command}, ev.Texts...) {
			if text == "" {
				continue
			}
			if _, found, err := v.Mask(text); err == nil && len(found) > 0 {
				v.Note("deny-original", "refused", ev.Tool+" input held an original")
				return Decision{Deny: true, Found: found, Reason: "claimtag: the input of this " + ev.Tool + " call contains the original of " + names(found) + ". Use the mask in its place."}
			}
		}
		return Decision{}

	case PostTool:
		if ev.Output == nil {
			return Decision{}
		}
		masked, found, err := maskTree(ev.Output, v, 0)
		if err != nil || len(found) == 0 {
			return Decision{}
		}
		v.Note("mask-output", "ok", ev.Tool+" output held an original")
		return Decision{Replaced: true, Output: masked, OutputText: flatten(masked), Found: found,
			Context: "claimtag replaced " + names(found) + " in this tool output. The original is not available; work with the mask."}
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

// maskTree masks every string inside a decoded JSON value and keeps its structure.
func maskTree(v any, vault Vault, depth int) (any, []Found, error) {
	if depth > 64 {
		return v, nil, nil
	}
	switch t := v.(type) {
	case string:
		if t == "" {
			return t, nil, nil
		}
		masked, found, err := vault.Mask(t)
		if err != nil {
			return nil, nil, err
		}
		return masked, found, nil
	case []any:
		out := make([]any, len(t))
		var all []Found
		for i, item := range t {
			m, found, err := maskTree(item, vault, depth+1)
			if err != nil {
				return nil, nil, err
			}
			out[i], all = m, append(all, found...)
		}
		return out, all, nil
	case map[string]any:
		out := make(map[string]any, len(t))
		var all []Found
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			m, found, err := maskTree(t[k], vault, depth+1)
			if err != nil {
				return nil, nil, err
			}
			out[k], all = m, append(all, found...)
		}
		return out, all, nil
	}
	return v, nil, nil
}

// strings collects every string inside a decoded JSON value.
func stringsIn(v any, depth int) []string {
	if depth > 64 {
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

// flatten writes a masked output as plain text.
func flatten(v any) string {
	switch t := v.(type) {
	case string:
		return t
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
	}
	return strings.Join(stringsIn(v, 0), "\n")
}

// Run handles one event from the named tool and returns the answer for it.
// Whatever goes wrong, it returns an empty answer rather than an error: a
// hook that fails must not stop the AI tool from working.
func Run(agent string, raw []byte, hint Hint, v Vault, p Policy) (out Answer) {
	defer func() {
		if recover() != nil {
			out = Answer{}
		}
	}()
	a, ok := Adapters[agent]
	if !ok {
		return Answer{}
	}
	if hint.Getenv == nil {
		hint.Getenv = func(string) string { return "" }
	}
	ev, err := a.Parse(raw, hint)
	if err != nil {
		return Answer{}
	}
	if ev.Cwd == "" {
		ev.Cwd = hint.Cwd
	}
	return a.Render(ev, Decide(ev, v, p))
}
