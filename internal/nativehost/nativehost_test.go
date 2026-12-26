package nativehost

import (
	"bytes"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"unicode/utf16"

	"claimtag/internal/edits"
	"claimtag/internal/ipc"
	"claimtag/internal/match"
	"claimtag/internal/vault"
)

const (
	secret = "sk_" + "test_FAKEhostTEST4f8Kq2ZxW7pLm9Tn3Rb6"
	mask   = "ctag_aaaaaaaaaaaaaaaaaaaaaaaaaa"
	shaped = "sk_" + "test_FAKEshapeOfAKeyAndStillAMask0001"
)

type fakeVault struct {
	down, locked, broken bool
	claims               []string
	more                 []vault.Meta // secrets that came later
	lists                int
}

func (f *fakeVault) call(req *ipc.Request) (*ipc.Response, error) {
	if f.down {
		return nil, errors.New("not running")
	}
	if req.Claimed != nil {
		f.claims = append(f.claims, req.Claimed.Agent+" | "+req.Claimed.Event)
	}
	switch req.Op {
	case ipc.OpStatus:
		return &ipc.Response{OK: true, Status: &ipc.Status{Version: "t", Initialized: true, Locked: f.locked, Secrets: 1}}, nil
	case ipc.OpList:
		f.lists++
		return &ipc.Response{OK: true, Secrets: append([]vault.Meta{{ID: "1", Name: "STRIPE_KEY", Mask: mask, ShapeMask: shaped}}, f.more...)}, nil
	case ipc.OpMaskText:
		if f.broken {
			return nil, errors.New("the connection broke")
		}
		var b match.Builder
		b.Add("1", mask, []byte(secret))
		for _, m := range f.more {
			b.Add(m.ID, m.Mask, []byte("FAKE-value-of-"+m.Name))
		}
		m := b.Build()
		defer m.Close()
		text, hits := m.Mask(req.Text)
		return &ipc.Response{OK: true, Text: text, Hits: hits}, nil
	}
	return &ipc.Response{Code: ipc.CodeBadRequest}, nil
}

// apply makes the changes the way the extension does: on UTF-16 code units.
func apply(text string, list []edits.Edit) string {
	units, out, pos := utf16.Encode([]rune(text)), []uint16{}, 0
	for _, e := range list {
		out = append(append(out, units[pos:e.Start]...), utf16.Encode([]rune(e.With))...)
		pos = e.End
	}
	return string(utf16.Decode(append(out, units[pos:]...)))
}

func talk(t *testing.T, f *fakeVault, reqs ...any) []Response {
	t.Helper()
	var in, out bytes.Buffer
	for _, r := range reqs {
		if raw, ok := r.([]byte); ok {
			in.Write(raw)
			continue
		}
		if err := WriteMessage(&in, r); err != nil {
			t.Fatal(err)
		}
	}
	if err := Serve(&in, &out, f.call, "abcdefghijklmnopabcdefghijklmnop"); err != nil {
		t.Fatal(err)
	}
	var answers []Response
	for out.Len() > 0 {
		raw, err := ReadMessage(&out)
		if err != nil {
			t.Fatal(err)
		}
		var r Response
		if err := json.Unmarshal(raw, &r); err != nil {
			t.Fatal(err)
		}
		answers = append(answers, r)
	}
	return answers
}

func TestMaskAndStatus(t *testing.T) {
	f := &fakeVault{}
	text := "key é😀 " + secret + " and again " + secret
	a := talk(t, f,
		Request{ID: 1, Op: "status"},
		Request{ID: 2, Op: "mask", Text: text, Site: "chatgpt.com", How: "paste"},
		Request{ID: 3, Op: "mask", Text: "nothing here"},
		Request{ID: 4, Op: "reveal", Text: "STRIPE_KEY"},
	)
	if len(a) != 4 {
		t.Fatalf("%d answers", len(a))
	}
	if !a[0].OK || !a[0].Running || a[0].Locked || a[0].Secrets != 1 || a[0].ID != 1 {
		t.Errorf("status: %+v", a[0])
	}
	if got := apply(text, a[1].Edits); !a[1].OK || got != "key é😀 "+mask+" and again "+mask || len(a[1].Edits) != 2 || a[1].Edits[0].Name != "STRIPE_KEY" {
		t.Errorf("mask: %q, %+v", got, a[1])
	}
	if !a[2].OK || len(a[2].Edits) != 0 {
		t.Errorf("clean text: %+v", a[2])
	}
	if a[3].OK || a[3].Code != "bad-request" || len(a[3].Edits) != 0 {
		t.Errorf("an unknown operation was answered: %+v", a[3])
	}
	raw, _ := json.Marshal(a)
	if strings.Contains(string(raw), secret) {
		t.Fatal("an answer to the browser holds the original")
	}
	found := false
	for _, c := range f.claims {
		found = found || c == "browser-extension abcdefghijklmnopabcdefghijklmnop | paste on chatgpt.com"
	}
	if !found {
		t.Errorf("the site and the action are not passed on for the log: %v", f.claims)
	}
}

func TestVaultDownOrLocked(t *testing.T) {
	a := talk(t, &fakeVault{down: true}, Request{ID: 1, Op: "mask", Text: "x " + secret}, Request{ID: 2, Op: "status"})
	if a[0].OK || a[0].Code != "not-running" || a[0].Edits != nil || a[1].Running {
		t.Errorf("vault down: %+v", a)
	}
	a = talk(t, &fakeVault{locked: true}, Request{ID: 1, Op: "mask", Text: "x " + secret}, Request{ID: 2, Op: "status"})
	if a[0].OK || a[0].Code != "locked" || a[0].Edits != nil || !a[1].OK || !a[1].Locked {
		t.Errorf("vault locked: %+v", a)
	}
}

// A text of a few megabytes is masked: only places travel back. One that is
// larger is refused, and never passed on as if it had been looked at.
func TestLargeTexts(t *testing.T) {
	text := strings.Repeat("a line of a log\n", 3<<20/16) + secret
	a := talk(t, &fakeVault{},
		Request{ID: 1, Op: "mask", Text: text},
		Request{ID: 2, Op: "mask", Text: strings.Repeat("a", MaxText+1)},
	)
	if got := apply(text, a[0].Edits); !a[0].OK || strings.Contains(got, secret) || !strings.HasSuffix(got, mask) {
		t.Errorf("3 MB: code %q, %d edits", a[0].Code, len(a[0].Edits))
	}
	if a[1].OK || a[1].Code != "too-large" || a[1].Edits != nil {
		t.Errorf("over the limit: %+v", a[1])
	}
}

func TestMoreSecretsThanFitInOneAnswer(t *testing.T) {
	text := strings.Repeat(secret+"\n", 20000)
	var in, out bytes.Buffer
	WriteMessage(&in, Request{ID: 1, Op: "mask", Text: text})
	if err := Serve(&in, &out, (&fakeVault{}).call, "x"); err != nil {
		t.Fatal(err)
	}
	if out.Len() > MaxOut {
		t.Fatalf("an answer of %d bytes: the browser ends the bridge for that", out.Len())
	}
	raw, _ := ReadMessage(&out)
	var r Response
	if err := json.Unmarshal(raw, &r); err != nil {
		t.Fatal(err)
	}
	if got := apply(text, r.Edits); !r.OK || got != "[hidden by claimtag: a list of many secrets (1)]" {
		t.Errorf("got %.200q", got)
	}
}

func TestAFailureIsNoAnswer(t *testing.T) {
	a := talk(t, &fakeVault{broken: true}, Request{ID: 1, Op: "mask", Text: "x " + secret})
	if a[0].OK || a[0].Code != "failed" || a[0].Locked {
		t.Errorf("%+v", a[0])
	}
}

// The bridge runs for as long as the browser does. A secret that is added
// meanwhile has its name, and its mask is known as a mask.
func TestSecretsThatCameLater(t *testing.T) {
	f := &fakeVault{}
	b := &bridge{call: f.call, extension: "x"}
	b.handle(&Request{Op: "mask", Text: secret})
	later := "ctag_bbbbbbbbbbbbbbbbbbbbbbbbbb"
	if got := b.handle(&Request{Op: "masks", Values: []string{shaped, later, "sk_live"}}); !got.OK || !reflect.DeepEqual(got.Masks, []bool{true, false, false}) {
		t.Errorf("masks: %+v", got)
	}
	f.more = []vault.Meta{{ID: "2", Name: "LATER", Mask: later}}
	if got := b.handle(&Request{Op: "mask", Text: "FAKE-value-of-LATER"}); len(got.Edits) != 1 || got.Edits[0].Name != "LATER" {
		t.Errorf("mask: %+v", got)
	}
	lists := f.lists
	if got := b.handle(&Request{Op: "masks", Values: []string{later, mask}}); !reflect.DeepEqual(got.Masks, []bool{true, true}) || f.lists != lists {
		t.Errorf("masks: %+v, and the list was read %d more time(s)", got, f.lists-lists)
	}
	f.locked = true
	if got := b.handle(&Request{Op: "masks", Values: []string{later}}); got.OK || got.Masks != nil {
		t.Errorf("a locked vault answered: %+v", got)
	}
}

func TestBrokenInput(t *testing.T) {
	var in, out bytes.Buffer
	WriteMessage(&in, "not an object")
	in.Write([]byte{0xff, 0xff, 0xff, 0x7f}) // a length far over the limit
	if err := Serve(&in, &out, (&fakeVault{}).call, "x"); err == nil {
		t.Fatal("an oversized frame was accepted")
	}
	raw, _ := ReadMessage(&out)
	if !strings.Contains(string(raw), "bad-request") {
		t.Errorf("answer to a message that is not an object: %s", raw)
	}
}

func TestManifestAndIDs(t *testing.T) {
	id := "abcdefghijklmnopabcdefghijklmnop"
	raw, err := Manifest("/usr/bin/claimtag-host", []string{id})
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Name, Path, Type string
		Origins          []string `json:"allowed_origins"`
	}
	json.Unmarshal(raw, &m)
	if m.Name != HostName || m.Type != "stdio" || m.Path != "/usr/bin/claimtag-host" || len(m.Origins) != 1 || m.Origins[0] != "chrome-extension://"+id+"/" {
		t.Errorf("manifest: %s", raw)
	}
	for _, bad := range []string{"", "short", strings.Repeat("z", 32), "*", id + "a"} {
		if _, err := Manifest("/x", []string{bad}); err == nil {
			t.Errorf("the id %q was accepted", bad)
		}
	}
	if _, err := Manifest("/x", nil); err == nil {
		t.Error("a manifest that allows nobody was written")
	}
	if got, ok := ExtensionFromOrigin("chrome-extension://" + id + "/"); !ok || got != id {
		t.Error("ExtensionFromOrigin")
	}
	if _, ok := ExtensionFromOrigin("https://evil.example/"); ok {
		t.Error("a web origin was taken for an extension")
	}
}

func TestStartedByAndFirefoxManifest(t *testing.T) {
	id := "abcdefghijklmnopabcdefghijklmnop"
	for _, c := range []struct {
		args []string
		want string
		ok   bool
	}{
		{[]string{"chrome-extension://" + id + "/"}, id, true},
		{[]string{"chrome-extension://" + id + "/", "--parent-window=0"}, id, true},
		{[]string{"/home/u/.mozilla/native-messaging-hosts/io.claimtag.host.json", FirefoxID}, FirefoxID, true},
		{[]string{"/some/manifest.json", "other@addon"}, "", false},
		{[]string{"https://evil.example/"}, "", false},
		{nil, "", false},
	} {
		got, ok := StartedBy(c.args)
		if got != c.want || ok != c.ok {
			t.Errorf("StartedBy(%v) = %q, %v", c.args, got, ok)
		}
	}
	raw, err := FirefoxManifest("/usr/bin/claimtag-host")
	if err != nil || !strings.Contains(string(raw), `"allowed_extensions"`) || !strings.Contains(string(raw), FirefoxID) || strings.Contains(string(raw), "allowed_origins") {
		t.Errorf("firefox manifest: %s %v", raw, err)
	}
}
