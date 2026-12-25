package nativehost

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"claimtag/internal/ipc"
	"claimtag/internal/match"
	"claimtag/internal/vault"
)

const (
	secret = "sk_" + "test_FAKEhostTEST4f8Kq2ZxW7pLm9Tn3Rb6"
	mask   = "ctag_aaaaaaaaaaaaaaaaaaaaaaaaaa"
)

type fakeVault struct {
	down, locked bool
	claims       []string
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
		return &ipc.Response{OK: true, Secrets: []vault.Meta{{ID: "1", Name: "STRIPE_KEY", Mask: mask}}}, nil
	case ipc.OpMaskText:
		if f.locked {
			return &ipc.Response{Code: ipc.CodeLocked}, nil
		}
		n := strings.Count(string(req.Text), secret)
		var hits []match.Hit
		for i := 0; i < n; i++ {
			hits = append(hits, match.Hit{ID: "1", Mask: mask, Form: "plain"})
		}
		return &ipc.Response{OK: true, Text: []byte(strings.ReplaceAll(string(req.Text), secret, mask)), Hits: hits}, nil
	}
	return &ipc.Response{Code: ipc.CodeBadRequest}, nil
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
	a := talk(t, f,
		Request{ID: 1, Op: "status"},
		Request{ID: 2, Op: "mask", Text: "key " + secret + " and again " + secret, Site: "chatgpt.com", How: "paste"},
		Request{ID: 3, Op: "mask", Text: "nothing here"},
		Request{ID: 4, Op: "reveal", Text: "STRIPE_KEY"},
	)
	if len(a) != 4 {
		t.Fatalf("%d answers", len(a))
	}
	if !a[0].OK || !a[0].Running || a[0].Locked || a[0].Secrets != 1 || a[0].ID != 1 {
		t.Errorf("status: %+v", a[0])
	}
	if !a[1].OK || a[1].Text != "key "+mask+" and again "+mask || len(a[1].Found) != 1 || a[1].Found[0].Name != "STRIPE_KEY" {
		t.Errorf("mask: %+v", a[1])
	}
	if !a[2].OK || a[2].Text != "nothing here" || len(a[2].Found) != 0 {
		t.Errorf("clean text: %+v", a[2])
	}
	if a[3].OK || a[3].Code != "bad-request" || a[3].Text != "" {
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
	if a[0].OK || a[0].Code != "not-running" || a[0].Text != "" || a[1].Running {
		t.Errorf("vault down: %+v", a)
	}
	a = talk(t, &fakeVault{locked: true}, Request{ID: 1, Op: "mask", Text: "x " + secret}, Request{ID: 2, Op: "status"})
	if a[0].OK || a[0].Code != "locked" || a[0].Text != "" || !a[1].OK || !a[1].Locked {
		t.Errorf("vault locked: %+v", a)
	}
}

func TestTooLargeAnswerIsNotSent(t *testing.T) {
	a := talk(t, &fakeVault{}, Request{ID: 1, Op: "mask", Text: strings.Repeat("a", MaxOut)})
	if a[0].OK || a[0].Code != "too-large" || a[0].Text != "" {
		t.Errorf("code %q, %d bytes of text", a[0].Code, len(a[0].Text))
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
