package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"unicode/utf16"

	"claimtag/internal/hook"
	"claimtag/internal/ipc"
	"claimtag/internal/scrub"
)

// applied makes the changes of an answer the way the module does.
func applied(t testing.TB, body []byte, a requestAnswer) string {
	t.Helper()
	was := utf16.Encode([]rune(string(body)))
	if a.Length != len(was) {
		t.Fatalf("the body has %d units, and the answer says %d", len(was), a.Length)
	}
	var out []uint16
	at := 0
	for _, e := range a.Edits {
		if e.Start < at || e.End < e.Start || e.End > len(was) {
			t.Fatalf("%+v after %d of %d", e, at, len(was))
		}
		out = append(append(out, was[at:e.Start]...), utf16.Encode([]rune(e.Text))...)
		at = e.End
	}
	return string(utf16.Decode(append(out, was[at:]...)))
}

// randomRequests are conversations with originals and guesses in them, written
// in the ways in which JSON can be written. Each has the answer and what the
// gate makes of it.
func randomRequests(t *testing.T, count int) (bodies [][]byte, answers []requestAnswer, want []string) {
	m := vaultMatcher(t)
	r := &talk{t: t, Rand: rand.New(rand.NewSource(11))}
	for i := range count {
		body := inJSON(t, r.request())
		switch i % 5 {
		case 1:
			body = bytes.ReplaceAll(bytes.ReplaceAll(body, []byte("\u00e9"), []byte(`\u00e9`)), []byte("\U0001F600"), []byte(`\ud83d\ude00`))
		case 2: // half of a pair, as a text has it that was cut in the middle
			body = bytes.ReplaceAll(body, []byte("ok."), []byte(`ok\ud83d.`))
		case 3:
			body = bytes.ReplaceAll(body, []byte("the file"), []byte("\U0001F4C4 \u200b\uff0c the \U0001F468\u200d\U0001F469\u200d\U0001F467 file"))
		case 4: // with room between the parts
			var b bytes.Buffer
			if err := json.Indent(&b, body, " ", "\t"); err != nil {
				t.Fatal(err)
			}
			body = b.Bytes()
		}
		gate, err := oneByOne(m).Body(body, "application/json")
		if err != nil {
			continue // an original that runs across two values: the gate stops it, too
		}
		var asked atomic.Int64
		res, err := asking(m, &asked).look(&scrub.Scrubber{IsMask: isOurs}, body, "")
		if err != nil {
			t.Fatal(err)
		}
		var a requestAnswer
		a.Edits, a.Length = inUTF16(body, res.Edits)
		bodies, answers, want = append(bodies, body), append(answers, a), append(want, string(gate.Body))
	}
	return bodies, answers, want
}

func TestEditsGiveWhatTheGateSends(t *testing.T) {
	bodies, answers, want := randomRequests(t, 400)
	edits, outside := 0, 0
	for i, body := range bodies {
		if got := applied(t, body, answers[i]); got != want[i] {
			t.Fatalf("for\n%s\n%+v\ngives\n%s\nand the gate sends\n%s", body, answers[i], got, want[i])
		}
		edits += len(answers[i].Edits)
		if answers[i].Length != len(body) {
			outside++
		}
	}
	t.Logf("%d requests, %d of them with characters outside ASCII, %d changes", len(bodies), outside, edits)
	if len(bodies) < 200 || edits < len(bodies) || outside < 100 {
		t.Error("these requests show little")
	}
}

// A change names what differs and no more: a long text with one secret in it
// must fit into what a module can read.
func TestEditsAreShort(t *testing.T) {
	m := vaultMatcher(t)
	long := strings.Repeat("a line of a log, caf\u00e9 \U0001F600\n", 100_000)
	body := inJSON(t, record{"messages": list{record{"role": "user", "content": long + inVault[0] + long}}})
	var asked atomic.Int64
	res, err := asking(m, &asked).look(&scrub.Scrubber{IsMask: isOurs}, body, "")
	if err != nil {
		t.Fatal(err)
	}
	edits, length := inUTF16(body, res.Edits)
	if len(edits) != 1 || edits[0].End-edits[0].Start > len(inVault[0]) || len(edits[0].Text) > len(maskOf(0)) {
		t.Fatalf("%+v", edits)
	}
	if len(body) < 5<<20 {
		t.Errorf("the body has only %d bytes", len(body))
	}
	if got := applied(t, body, requestAnswer{Length: length, Edits: edits}); got != string(res.Body) || strings.Contains(got, inVault[0]) || !strings.Contains(got, maskOf(0)) {
		t.Error("the change is not the right one")
	}
}

func TestPlacesInUTF16(t *testing.T) {
	for _, c := range []struct {
		body  string
		edits []scrub.Edit
		want  []requestEdit
	}{
		{"", nil, []requestEdit{}},
		{"abc", []scrub.Edit{{Start: 1, End: 2, Text: []byte("X")}}, []requestEdit{{1, 2, "X"}}},
		{"\u00e9\U0001F600abc", []scrub.Edit{{Start: 6, End: 7, Text: []byte("X")}}, []requestEdit{{3, 4, "X"}}},
		{"abc", []scrub.Edit{{Start: 0, End: 3, Text: []byte("abc")}}, []requestEdit{}},
		{"aXXa", []scrub.Edit{{Start: 0, End: 4, Text: []byte("aXa")}}, []requestEdit{{2, 3, ""}}},
		{"aXa", []scrub.Edit{{Start: 0, End: 3, Text: []byte("aXXa")}}, []requestEdit{{2, 2, "X"}}},
		// Two characters that begin, or end, with the same bytes.
		{"-\u00e9-", []scrub.Edit{{Start: 0, End: 4, Text: []byte("-\u00e8-")}}, []requestEdit{{1, 2, "\u00e8"}}},
		{"-\U0001F600-", []scrub.Edit{{Start: 0, End: 6, Text: []byte("-\U0001F601-")}}, []requestEdit{{1, 3, "\U0001F601"}}},
		{"-\u00e9-", []scrub.Edit{{Start: 0, End: 4, Text: []byte("-\u0129-")}}, []requestEdit{{1, 2, "\u0129"}}},
	} {
		got, length := inUTF16([]byte(c.body), c.edits)
		if !reflect.DeepEqual(got, c.want) || length != len(utf16.Encode([]rune(c.body))) {
			t.Errorf("%q: %+v, %d", c.body, got, length)
		}
	}
}

// With the real service: what is known, what looks like a secret, a vault that
// is locked and one that is not there.
func TestTheAnswerAboutARequest(t *testing.T) {
	p := ownHome(t)
	const words = "harbor lantern nutmeg"
	body := inJSON(t, record{"system": "You are a tool.", "messages": list{record{"role": "user", "content": "the word is " + words + ", and password=" + guessed + " \U0001F600"}}})
	client := func(notes *[]*ipc.Note) *vaultClient {
		return &vaultClient{agent: "claude-code", event: "request", later: notes}
	}
	look := func(body []byte) (requestAnswer, string, []*ipc.Note) {
		var notes []*ipc.Note
		a, stopped := lookAt(body, client(&notes), hook.Policy{})
		return a, stopped, notes
	}

	a, stopped, notes := look(body)
	if got := applied(t, body, a); stopped != "" || a.Warn != requestUnknown || strings.Contains(got, guessed) || !strings.Contains(got, words) {
		t.Errorf("without a vault: %q %+v", stopped, a)
	}
	if len(notes) != 1 || notes[0].Op != "mask-request" || strings.Contains(notes[0].Reason, guessed) {
		t.Errorf("%+v", notes)
	}

	tell := service(t, p)
	mask := tell(&ipc.Request{Op: ipc.OpAdd, Name: "API_KEY", Value: []byte(words)}).Secret.Mask
	a, stopped, _ = look(body)
	if got := applied(t, body, a); stopped != "" || a.Warn != "" || strings.Contains(got, guessed) || strings.Contains(got, words) || !strings.Contains(got, "the word is "+mask+",") {
		t.Errorf("%q %+v", stopped, a)
	}
	nothing := []byte(`{"messages":[{"role":"user","content":"how are you?"}]}`)
	if a, stopped, notes := look(nothing); stopped != "" || len(a.Edits) != 0 || a.Edits == nil || a.Length != len(nothing) || a.Warn != "" || len(notes) != 0 {
		t.Errorf("%q %+v %+v", stopped, a, notes)
	}

	tell(&ipc.Request{Op: ipc.OpLock})
	a, stopped, _ = look(body)
	if got := applied(t, body, a); stopped != "" || a.Warn != requestUnknown || strings.Contains(got, guessed) {
		t.Errorf("with a locked vault: %q %+v", stopped, a)
	}

	var packed bytes.Buffer
	w := zip.NewWriter(&packed)
	file, _ := w.Create("shop.env")
	file.Write([]byte("DB_PASSWORD=" + guessed))
	w.Close()

	// What must not go out. The reason holds nothing of it.
	for name, body := range map[string][]byte{
		"no JSON":       []byte(`{"password": "` + guessed),
		"no UTF-8":      []byte("{\"password\": \"" + guessed + "\xff\"}"),
		"too large":     append(append([]byte(`{"a":"`+guessed+` `), bytes.Repeat([]byte("a "), hook.MaxEvent/2)...), `"}`...),
		"a file inside": inJSON(t, record{"messages": list{record{"role": "user", "content": list{record{"type": "document", "source": record{"type": "base64", "media_type": "application/zip", "data": in64(packed.String())}}}}}}),
	} {
		a, stopped, notes := look(body)
		if !strings.HasPrefix(stopped, "claimtag stopped this request before it went to the model: ") || strings.Contains(stopped, guessed) || len(a.Edits) != 0 {
			t.Errorf("%s: %q %+v", name, stopped, a)
		}
		if len(notes) != 1 || notes[0].Op != "stop-request" || notes[0].Result != "refused" || strings.Contains(fmt.Sprint(*notes[0]), guessed) {
			t.Errorf("%s: %+v", name, notes)
		}
	}
}
