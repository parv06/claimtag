package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"
)

// The settings of an AI tool are the owner's own file, often one that is kept
// under version control. When claimtag adds its hooks there, everything else
// has to stay where it was: the order of the keys, the indentation, a number
// of many digits, an "&&" in somebody's command.

// object is a JSON object that keeps the order of its keys.
type object struct {
	keys   []string
	values map[string]any
}

func newObject() *object { return &object{values: map[string]any{}} }

func (o *object) get(key string) any { return o.values[key] }

func (o *object) has(key string) bool { _, ok := o.values[key]; return ok }

func (o *object) set(key string, v any) {
	if !o.has(key) {
		o.keys = append(o.keys, key)
	}
	o.values[key] = v
}

func (o *object) drop(key string) {
	delete(o.values, key)
	o.keys = slices.DeleteFunc(o.keys, func(k string) bool { return k == key })
}

// sub returns the object under a key, and a new one when there is none. An
// error says that something else stands there.
func (o *object) sub(key string) (*object, error) {
	switch v := o.get(key).(type) {
	case nil:
		return newObject(), nil
	case *object:
		return v, nil
	}
	return nil, fmt.Errorf("%q is not an object", key)
}

func (o *object) list(key string) ([]any, error) {
	switch v := o.get(key).(type) {
	case nil:
		return nil, nil
	case []any:
		return v, nil
	}
	return nil, fmt.Errorf("%q is not a list", key)
}

var byteOrderMark = []byte("\xef\xbb\xbf")

// readObject reads the text of a file that holds one JSON object. An empty
// file is an empty object.
func readObject(raw []byte) (*object, error) {
	raw = bytes.TrimPrefix(raw, byteOrderMark)
	if len(bytes.TrimSpace(raw)) == 0 {
		return newObject(), nil
	}
	if !utf8.Valid(raw) {
		return nil, errors.New("it is not written in UTF-8") // and would come out changed
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	v, err := readValue(dec, 0)
	if err != nil {
		return nil, err
	}
	o, ok := v.(*object)
	if !ok {
		return nil, errors.New("it holds something else than an object")
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("something follows after the object")
	}
	return o, nil
}

func readValue(dec *json.Decoder, depth int) (any, error) {
	if depth > 200 {
		return nil, errors.New("it is nested too deeply")
	}
	t, err := dec.Token()
	if err != nil {
		if err == io.EOF {
			err = io.ErrUnexpectedEOF
		}
		return nil, err
	}
	switch t {
	case json.Delim('{'):
		o := newObject()
		for dec.More() {
			key, err := dec.Token()
			if err != nil {
				return nil, err
			}
			v, err := readValue(dec, depth+1)
			if err != nil {
				return nil, err
			}
			o.set(key.(string), v)
		}
		_, err := dec.Token()
		return o, err
	case json.Delim('['):
		list := []any{}
		for dec.More() {
			v, err := readValue(dec, depth+1)
			if err != nil {
				return nil, err
			}
			list = append(list, v)
		}
		_, err := dec.Token()
		return list, err
	}
	return t, nil
}

// indentOf returns what one level is indented with in a text.
func indentOf(raw []byte) string {
	if i := bytes.IndexByte(raw, '\n'); i >= 0 {
		line := raw[i+1:]
		n := 0
		for n < len(line) && (line[n] == ' ' || line[n] == '\t') {
			n++
		}
		if n > 0 && n <= 8 && n < len(line) && line[n] == '"' {
			return string(line[:n])
		}
	}
	return "  "
}

// writeObject writes the object in the way the old text of the file was
// written. What the two have in common is copied from there.
func writeObject(o *object, old []byte) ([]byte, error) {
	if _, err := readObject(old); err == nil && len(bytes.TrimSpace(bytes.TrimPrefix(old, byteOrderMark))) > 0 {
		return rewrite(o, old)
	}
	var out bytes.Buffer
	if bytes.HasPrefix(old, byteOrderMark) {
		out.Write(byteOrderMark)
	}
	if err := writeValue(&out, o, indentOf(old), "\n"); err != nil {
		return nil, err
	}
	out.WriteByte('\n')
	if bytes.Contains(old, []byte("\r\n")) {
		return bytes.ReplaceAll(out.Bytes(), []byte("\n"), []byte("\r\n")), nil
	}
	return out.Bytes(), nil
}

// writeValue writes one value. line is a line break with the indentation of
// the line that the value begins in.
func writeValue(out *bytes.Buffer, v any, indent, line string) error {
	switch t := v.(type) {
	case *object:
		return writeMembers(out, t.keys, func(k string) any { return t.values[k] }, indent, line)
	case map[string]any:
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		return writeMembers(out, keys, func(k string) any { return t[k] }, indent, line)
	case []any:
		if len(t) == 0 {
			out.WriteString("[]")
			return nil
		}
		out.WriteByte('[')
		for i, item := range t {
			if i > 0 {
				out.WriteByte(',')
			}
			out.WriteString(line + indent)
			if err := writeValue(out, item, indent, line+indent); err != nil {
				return err
			}
		}
		out.WriteString(line + "]")
		return nil
	case []string:
		list := make([]any, len(t))
		for i, s := range t {
			list[i] = s
		}
		return writeValue(out, list, indent, line)
	}
	// An "&" stays an "&": the standard form writes it as \u0026.
	enc := json.NewEncoder(out)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return err
	}
	out.Truncate(out.Len() - 1) // the encoder ends with a line break
	return nil
}

func writeMembers(out *bytes.Buffer, keys []string, get func(string) any, indent, line string) error {
	if len(keys) == 0 {
		out.WriteString("{}")
		return nil
	}
	out.WriteByte('{')
	for i, k := range keys {
		if i > 0 {
			out.WriteByte(',')
		}
		out.WriteString(line + indent)
		if err := writeValue(out, k, indent, line); err != nil {
			return err
		}
		out.WriteString(": ")
		if err := writeValue(out, get(k), indent, line+indent); err != nil {
			return err
		}
	}
	out.WriteString(line + "}")
	return nil
}

// sameJSON says whether two values say the same.
func sameJSON(a, b any) bool {
	var x, y bytes.Buffer
	return writeValue(&x, plain(a), "", "") == nil && writeValue(&y, plain(b), "", "") == nil && x.String() == y.String()
}

// plain turns every object into a map, so that the order of keys is left out
// of a comparison.
func plain(v any) any {
	switch t := v.(type) {
	case *object:
		m := make(map[string]any, len(t.keys))
		for k, item := range t.values {
			m[k] = plain(item)
		}
		return m
	case map[string]any:
		m := make(map[string]any, len(t))
		for k, item := range t {
			m[k] = plain(item)
		}
		return m
	case []any:
		list := make([]any, len(t))
		for i, item := range t {
			list[i] = plain(item)
		}
		return list
	case []string:
		list := make([]any, len(t))
		for i, item := range t {
			list[i] = item
		}
		return list
	case int:
		return json.Number(fmt.Sprint(t))
	}
	return v
}

// ---- claimtag's entries among the hooks of others ---------------------------

// startsUs finds claimtag in what a hook starts: "claimtag hook --agent NAME",
// with or without a path. The name has to be that of the program. A folder can
// have it too, and so can a command before this one.
var startsUs = regexp.MustCompile(`(?i)claimtag[^/\\;&|\n]* hook --agent `)

// ours says whether a hook starts claimtag, in one text or as a list of words.
// Only what is started counts: a hook of somebody else may name claimtag in a
// note or in what it shows.
func ours(hook any) bool {
	return starts(hook, func(line string, _ bool) bool { return startsUs.MatchString(line) })
}

// starts looks at every command line in a hook, or in the hooks of a group.
// inShell is set where a shell reads the line.
func starts(hook any, look func(line string, inShell bool) bool) bool {
	list, isList := hook.([]any)
	if isList {
		return slices.ContainsFunc(list, func(v any) bool { return starts(v, look) })
	}
	o, ok := hook.(*object)
	if !ok {
		return false
	}
	args, hasArgs := o.get("args").([]any)
	// The program before its arguments, in whatever order the file has them.
	for _, k := range []string{"command", "exec", "bash", "powershell"} {
		line, ok := o.get(k).(string)
		if !ok {
			continue
		}
		inShell := !hasArgs || k != "command" && k != "exec"
		if !inShell {
			inShell = !strings.Contains(strings.ToLower(line[strings.LastIndexAny(line, `/\\`)+1:]), "claimtag") // sh -c "..."
			for _, a := range args {
				if word, ok := a.(string); ok {
					line += " " + word
				}
			}
		}
		if look(line, inShell) {
			return true
		}
	}
	// What stands in a group, or in the action of a hook.
	return slices.ContainsFunc(o.keys, func(k string) bool { return starts(o.values[k], look) })
}

var (
	quotedPart = regexp.MustCompile(`'(?:[^']|'\\'')*(?:'|$)|"[^"]*(?:"|$)`)
	twoOfThem  = regexp.MustCompile(`[;|\n]|&&|& *[^& ]`)
	ourOptions = regexp.MustCompile(`^[\w-]+(?: --event \w+)?(?: --strict)?`)
	// What claimtag itself writes after its command, for a tool that carries
	// on when a hook fails.
	ourEnding = regexp.MustCompile(`^\s*\|\| (?:\{ echo "claimtag [^"]*" >&2; exit 2; \}|exit 2|printf '%s' '\{[^']*'|echo \{[^;&|\n]*)\s*$`)
)

// shared says whether a hook starts something else together with claimtag.
// Somebody has made one command of two then, and the other one is theirs.
func shared(hook any) bool {
	return starts(hook, func(line string, inShell bool) bool {
		at := startsUs.FindStringIndex(line)
		if at == nil || !inShell {
			return false
		}
		after := line[at[1]:]
		if after = after[len(ourOptions.FindString(after)):]; ourEnding.MatchString(after) {
			after = ""
		}
		after = strings.ReplaceAll(after, ">&", ">") // a place for the output, no command
		return twoOfThem.MatchString(quotedPart.ReplaceAllString(line[:at[0]], "")) || twoOfThem.MatchString(quotedPart.ReplaceAllString(after, ""))
	})
}

// without takes claimtag's hooks out of one entry of a list. rest is nil when
// nothing of the entry is left. A hook that starts something else as well
// stays: see shared.
func without(entry any) (rest any, had bool) {
	if group, ok := entry.(*object); ok {
		if handlers, ok := group.get("hooks").([]any); ok {
			var others []any
			for _, h := range handlers {
				if !ours(h) || shared(h) {
					others = append(others, h)
				}
			}
			switch {
			case len(others) == len(handlers):
				return entry, false
			case len(others) == 0:
				return nil, true
			}
			left := newObject()
			for _, k := range group.keys {
				left.set(k, group.values[k])
			}
			left.set("hooks", others)
			return left, true
		}
	}
	if ours(entry) && !shared(entry) {
		return nil, true
	}
	return entry, false
}

// renew puts entries in the place of claimtag's own in a list of hooks, or at
// its end. The hooks of others stay as they are.
func renew(list, entries []any) (out []any, had bool) {
	at := -1
	for _, e := range list {
		rest, was := without(e)
		if was && at < 0 {
			at = len(out)
		}
		had = had || was
		if rest != nil || !was {
			out = append(out, rest)
		}
	}
	if at < 0 {
		at = len(out)
	}
	return slices.Insert(out, at, entries...), had
}
