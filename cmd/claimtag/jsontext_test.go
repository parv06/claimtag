package main

import (
	"fmt"
	"math/rand"
	"slices"
	"strings"
	"testing"
)

// How a settings file may look before claimtag comes: written by a tool, by
// hand, by an editor on Windows, by a script.
var settingsTexts = map[string]string{
	"as a tool writes it":        "{\n  \"model\": \"x\",\n  \"list\": [\n    1,\n    2\n  ]\n}\n",
	"a list on one line":         "{\n  \"model\": \"x\",\n  \"list\": [1, 2, \"a\"]\n}\n",
	"all on one line":            `{"model":"x","list":[1,2]}`,
	"one line with spaces":       "{ \"model\": \"x\", \"list\": [ 1, 2 ] }\n",
	"no line break at the end":   "{\n  \"model\": \"x\"\n}",
	"two at the end":             "{\n  \"model\": \"x\"\n}\n\n",
	"Windows":                    "{\r\n  \"model\": \"x\"\r\n}\r\n",
	"both kinds of line break":   "{\r\n  \"model\": \"x\",\n  \"b\": 1\r\n}\n",
	"a byte order mark":          "\xef\xbb\xbf{\n  \"model\": \"x\"\n}\n",
	"tabs":                       "{\n\t\"model\": \"x\"\n}\n",
	"one space":                  "{\n \"model\": \"x\"\n}\n",
	"ten spaces":                 "{\n          \"model\": \"x\"\n}\n",
	"blank lines":                "{\n\n  \"model\": \"x\",\n\n  \"b\": 1\n\n}\n",
	"other spaces":               "{\n  \"model\" : \"x\",\n  \"b\":1 ,\n  \"c\"\n:\n2}\n",
	"commas at the front":        "{\n    \"model\": \"x\"\n  , \"b\": 1\n}\n",
	"escapes":                    "{\n  \"u\": \"\\u00e9 \\/ \\u2028 \\u003c\",\n  \"\\u0062\": 1\n}\n",
	"half of a surrogate pair":   "{\n  \"u\": \"\\ud83d\"\n}\n",
	"numbers":                    "{\n  \"n\": 1E5,\n  \"m\": -0,\n  \"k\": 1.0,\n  \"big\": 12345678901234567890\n}\n",
	"the same key twice":         "{\n  \"model\": \"x\",\n  \"model\": \"y\"\n}\n",
	"many levels":                "{\n  \"a\": " + strings.Repeat("[", 150) + strings.Repeat("]", 150) + "\n}\n",
	"brackets and quotes inside": "{\n  \"}\\\"{\": \"[\\\\\",\n  \"b\": \"],}\"\n}\n",
}

// inMemory puts claimtag's part into a text, or takes it out.
func inMemory(t *testing.T, f hookFile, text string, in bool) (string, bool) {
	t.Helper()
	doc, err := readObject([]byte(text))
	if err != nil {
		t.Fatalf("%v in\n%s", err, text)
	}
	if in {
		added, renewed, err := f.into(doc)
		if err != nil {
			t.Fatalf("%v in\n%s", err, text)
		}
		if len(added)+len(renewed) == 0 {
			return text, false
		}
	} else if gone, _ := f.outOf(doc); len(gone) == 0 {
		return text, false
	}
	out, err := writeObject(doc, []byte(text))
	if err != nil {
		t.Fatalf("%v in\n%s", err, text)
	}
	return string(out), true
}

// eachHookFile calls look with every kind of file that may hold claimtag's
// hooks, in a project and in the home folder.
func eachHookFile(t *testing.T, program string, look func(name string, f hookFile, r runner)) {
	project, home := places(t)
	for _, name := range toolNames() {
		for _, at := range []scope{project, home} {
			r := runnerFor(name, program, at)
			files := hookSetups[name].files
			if hookSetups[name].places != nil {
				files = hookSetups[name].places
			}
			for _, f := range files(r, at) {
				if f.hooks != nil { // goose: the file that only gives the plugin its name
					look(name, f, r)
				}
			}
		}
	}
}

// Whatever a settings file looks like: once claimtag's hooks are out again it
// is the same file, byte for byte. "version" is the one thing that stays.
func TestHooksInAndOutGiveTheSameBytes(t *testing.T) {
	eachHookFile(t, "/opt/claimtag", func(name string, f hookFile, r runner) {
		for how, text := range settingsTexts {
			if f.beside != nil { // the tool wants it there, so others will have it too
				v := "1"
				if f.beside.get("version") != 1 {
					v = `"v1"`
				}
				text = strings.Replace(text, `"`, `"version": `+v+`, "`, 1)
			}
			with, changed := inMemory(t, f, text, true)
			if !changed {
				t.Errorf("%s, %s: nothing went in", name, how)
			}
			if _, changed := inMemory(t, f, with, true); changed {
				t.Errorf("%s, %s: a second run would change it", name, how)
			}
			if after, _ := inMemory(t, f, with, false); after != text {
				t.Errorf("%s, %s: before and after\n%q\n%q", name, how, text, after)
			}
		}
	})
}

// typed writes a settings file the way somebody may have typed it.
type typed struct {
	*rand.Rand
	unit, eol string // both empty: all on one line
	loose     bool   // blanks and line breaks wherever they are allowed
}

// raw is a value as it stands in the text, member one of an object with its
// key as it stands in the text, and mine a hook of claimtag.
type (
	raw    string
	member struct {
		key string
		v   any
	}
	mine struct{ v any }
)

func newTyped(seed int64) typed {
	w := typed{Rand: rand.New(rand.NewSource(seed))}
	switch w.Intn(4) {
	case 0:
		w.loose = true
	case 1:
	default:
		w.unit, w.eol = w.one("  ", "\t", "    ", " "), w.one("\n", "\n", "\r\n")
	}
	return w
}

func (w typed) one(of ...string) string { return of[w.Intn(len(of))] }

func (w typed) blank(level int) string {
	if w.loose {
		return w.one("", "", " ", "  ", "\t", "\n", "\r\n", "\n\n\t")
	}
	return w.eol + strings.Repeat(w.unit, level)
}

func (w typed) text(v any, level int) string {
	var parts []string
	ends := "[]"
	switch v := v.(type) {
	case raw:
		return string(v)
	case mine:
		return w.text(v.v, level)
	case []any:
		for _, item := range v {
			parts = append(parts, w.text(item, level+1))
		}
	case []member:
		ends = "{}"
		for _, m := range v {
			colon := ": "
			if w.loose {
				colon = w.blank(0) + ":" + w.blank(0)
			}
			parts = append(parts, `"`+m.key+`"`+colon+w.text(m.v, level+1))
		}
	}
	if len(parts) == 0 {
		return ends
	}
	if !w.loose && w.eol != "" && w.Intn(5) == 0 { // short things often stand on one line
		return ends[:1] + strings.Join(parts, ", ") + ends[1:]
	}
	var b strings.Builder
	b.WriteString(ends[:1])
	for i, part := range parts {
		if i > 0 {
			if w.loose {
				b.WriteString(w.blank(0))
			}
			b.WriteString(",")
		}
		b.WriteString(w.blank(level+1) + part)
	}
	b.WriteString(w.blank(level) + ends[1:])
	return b.String()
}

func (w typed) value(depth int) any {
	if depth < 3 {
		switch w.Intn(6) {
		case 0:
			var list []any
			for range w.Intn(4) {
				list = append(list, w.value(depth+1))
			}
			return list
		case 1:
			return w.members(depth + 1)
		}
	}
	return raw(w.one(`"x"`, `"\u00e9 \/ \u003c"`, `"\ud83d"`, `"é ü 日本"`, `1E5`, `-0`, `1.0`, `12345678901234567890`, `true`, `null`,
		`"a && b > c"`, `"}],{"`, `""`, `"\\"`, `"\\\""`, `[]`, `{}`, `"claimtag"`, `"hook --agent "`))
}

func (w typed) members(depth int) []member {
	var out []member
	for i := range w.Intn(4) {
		out = append(out, member{w.one("m", "n", `\u006d`, "ü", `\"`) + fmt.Sprint(i%3), w.value(depth)})
	}
	return out
}

// like writes the hook of somebody else in the form that claimtag's hooks for
// the tool have.
func (w typed) like(own *object, event string) any {
	command := member{"command", raw(w.one(`"./theirs.sh && true"`, `"claimtag scan --staged"`, `"echo claimtag"`, `"./claimtag-fork --hook"`, `"other hook --agent x"`))}
	if w.Intn(2) == 0 {
		command.key = `c\u006fmmand`
	}
	switch {
	case own.has("hooks"):
		handlers := []any{[]member{{"type", raw(`"command"`)}, command, {"timeout", raw("1.50")}}}
		if w.Intn(3) == 0 {
			handlers = append(handlers, []member{command})
		}
		return []member{{"matcher", raw(`"Bash"`)}, {"hooks", handlers}, {"note", w.value(2)}}
	case own.has("trigger"):
		return []member{{"name", raw(`"theirs"`)}, {"trigger", raw(`"` + event + `"`)}, {"action", []member{command}}}
	}
	return []member{command, {"note", w.value(2)}}
}

// around is a settings file with hooks of others in it, and with older ones of
// claimtag among them when there are any in r.
func (w typed) around(f hookFile, r *runner) []member {
	entries := func(event string, own any) []any {
		var list []any
		for range 1 + w.Intn(3) {
			list = append(list, w.like(own.(*object), event))
		}
		if w.Intn(8) == 0 {
			list = slices.Insert(list, w.Intn(len(list)+1), any(raw("null")))
		}
		if r == nil {
			return list
		}
		for range w.Intn(3) { // before, after or between the others, or in a group with them
			hook := mine{raw(`{"type": "command", "command": "'/opt/old one/claimtag' hook --agent ` + r.agent + ` --strict"}`)}
			i := w.Intn(len(list) + 1)
			group, _ := list[min(i, len(list)-1)].([]member) // or null
			switch {
			case own.(*object).has("hooks") && group != nil && w.Intn(2) == 0:
				handlers := group[1].v.([]any)
				group[1].v = slices.Insert(handlers, w.Intn(len(handlers)+1), any(hook))
			case own.(*object).has("hooks"):
				list = slices.Insert(list, i, any(mine{[]member{{"hooks", []any{hook}}}}))
			default:
				list = slices.Insert(list, i, any(hook))
			}
		}
		only := slices.DeleteFunc(slices.Clone(list), func(v any) bool { _, own := v.(mine); return !own })
		if len(only) > 0 && w.Intn(4) == 0 {
			return only
		}
		return list
	}
	doc := w.members(0)
	if f.beside != nil {
		k := f.beside.keys[0]
		v := fmt.Sprintf("%v", f.beside.get(k))
		if _, isText := f.beside.get(k).(string); isText {
			v = `"` + v + `"`
		}
		doc = slices.Insert(doc, w.Intn(len(doc)+1), member{k, raw(v)})
	}
	var hooks any
	switch own := f.hooks.(type) {
	case []any:
		if hooks = entries("PreToolUse", own[0]); w.Intn(4) == 0 && r == nil {
			return doc
		}
	case *object:
		events := []member{}
		for _, event := range own.keys {
			list, ok := own.get(event).([]any)
			if ok && w.Intn(2) == 0 {
				events = append(events, member{event, entries(event, list[0])})
			}
		}
		if w.Intn(3) == 0 {
			events = append(events, member{"SomeOtherEvent", []any{[]member{{"command", raw(`"./theirs.sh"`)}}}})
		}
		if hooks = events; f.key == "" {
			return append(doc, events...)
		} else if len(events) == 0 {
			return doc
		}
	}
	return slices.Insert(doc, w.Intn(len(doc)+1), member{f.key, hooks})
}

// rest is the same file without claimtag's hooks. gone says that nothing is
// left of a value.
func rest(v any) (left any, gone bool) {
	switch v := v.(type) {
	case mine:
		return nil, true
	case []any:
		out, any := []any{}, false
		for _, item := range v {
			if item, gone := rest(item); !gone {
				out = append(out, item)
			} else {
				any = true
			}
		}
		return out, any && len(out) == 0
	case []member:
		out, any := []member{}, false
		for _, m := range v {
			if value, gone := rest(m.v); !gone {
				out = append(out, member{m.key, value})
			} else {
				if m.key == "hooks" && v[0].key == "matcher" { // the group of a handler
					return nil, true
				}
				any = true
			}
		}
		return out, any && len(out) == 0
	}
	return v, false
}

// The same for files that nobody would think of, with hooks of others in them.
func TestHooksInAndOutOfAnyFile(t *testing.T) {
	const each = 8 // files for each place that hooks go to; 150 were tried once
	last := int64(0)
	eachHookFile(t, "/opt/it's here/claimtag", func(name string, f hookFile, r runner) {
		for range each {
			last++
			seed := last
			w := newTyped(seed)
			text := w.one("", "", "\ufeff", " \n") + w.text(w.around(f, nil), 0) + w.one("\n", "\n", "", "\r\n\r\n", " ")
			with, _ := inMemory(t, f, text, true)
			if _, changed := inMemory(t, f, with, true); changed {
				t.Errorf("%s, %d: a second run would change it", name, seed)
			}
			if after, _ := inMemory(t, f, with, false); after != text {
				t.Errorf("%s, %d: before and after\n%q\n%q", name, seed, text, after)
			}

			// An older version's hooks among those of others: with new ones in
			// their place, and without them.
			w = newTyped(seed)
			doc := w.around(f, &r)
			left, _ := rest(doc)
			want, err := readObject([]byte(typed{Rand: w.Rand}.text(left, 0)))
			if err != nil {
				t.Fatal(err)
			}
			old := w.text(doc, 0)
			renewed, _ := inMemory(t, f, old, true)
			if strings.Contains(renewed, "/opt/old one/") {
				t.Errorf("%s, %d: an old hook stays in\n%s", name, seed, renewed)
			}
			for what, from := range map[string]string{"old": old, "renewed": renewed} {
				after, _ := inMemory(t, f, from, false)
				got, err := readObject([]byte(after))
				if err != nil || !sameJSON(got, want) {
					t.Errorf("%s, %d: %s: %v\n%s\nleaves\n%s", name, seed, what, err, from, after)
				}
				if n := strings.Count(after, "theirs.sh"); n != strings.Count(old, "theirs.sh") {
					t.Errorf("%s, %d: %s: a hook of somebody else is gone", name, seed, what)
				}
			}
		}
	})
}
