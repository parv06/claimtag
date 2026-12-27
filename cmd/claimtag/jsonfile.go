package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
// written.
func writeObject(o *object, old []byte) ([]byte, error) {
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

// ours says whether a hook starts claimtag: "claimtag hook --agent NAME", in
// one text or as a list of words, with or without a path.
func ours(hook any) bool {
	var words []string
	// The program before its arguments, in whatever order the file has them.
	parts := []string{"command", "exec", "args", "bash", "powershell", "action"}
	var walk func(v any)
	walk = func(v any) {
		switch t := v.(type) {
		case string:
			words = append(words, t)
		case []any:
			for _, item := range t {
				walk(item)
			}
		case []string:
			words = append(words, t...)
		case *object:
			for _, k := range parts {
				walk(t.values[k])
			}
			for _, k := range t.keys {
				if !slices.Contains(parts, k) {
					walk(t.values[k])
				}
			}
		case map[string]any:
			for _, k := range parts {
				walk(t[k])
			}
		}
	}
	walk(hook)
	text := strings.Join(words, " ")
	i := strings.Index(text, "claimtag")
	return i >= 0 && strings.Contains(text[i:], "hook --agent ")
}

// without takes claimtag's hooks out of one entry of a list. rest is nil when
// nothing of the entry is left.
func without(entry any) (rest any, had bool) {
	if group, ok := entry.(*object); ok {
		if handlers, ok := group.get("hooks").([]any); ok {
			var others []any
			for _, h := range handlers {
				if !ours(h) {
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
	if ours(entry) {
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
		if rest != nil {
			out = append(out, rest)
		}
	}
	if at < 0 {
		at = len(out)
	}
	return slices.Insert(out, at, entries...), had
}
