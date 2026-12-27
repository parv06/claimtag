package lsp

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf16"

	"claimtag/internal/ipc"
	"claimtag/internal/match"
	"claimtag/internal/vault"
)

// All values are made up.
const (
	stripe     = "FAKE-stripe-Xw9Rt4Vn8Pc3Bh6"
	stripeMask = "ctag_aaaaaaaaaaaaaaaaaaaaaaaaaa"
	dbPass     = "FAKE-db-Lm2Xw9Tn4Zq8"
	dbMask     = "ctag_bbbbbbbbbbbbbbbbbbbbbbbbbb"
	unknown    = "Zq81mPx4Lm2Xw9TnFAKE"
	shapeMask  = "sk_" + "live_FAKEshapeOfAKey0Zq8Lm2Xw9"
)

// fakeVault answers like the vault's service, with the real matcher.
type fakeVault struct {
	mu      sync.Mutex
	state   string // vaultOpen and so on
	secrets []vault.Meta
	values  map[string]string // by name
	asked   []string
	fails   string // a text with this in it gets no answer
}

func newFakeVault() *fakeVault {
	return &fakeVault{state: vaultOpen, values: map[string]string{"STRIPE_KEY": stripe, "DB_PASSWORD": dbPass}, secrets: []vault.Meta{
		{ID: "id-1", Name: "STRIPE_KEY", Mask: stripeMask, Binding: &vault.Binding{Alias: "my-shop", Scheme: "https", Host: "api.stripe.com", Methods: []string{"GET", "POST"}, PathPrefix: "/v1", Header: "Authorization"}},
		{ID: "id-2", Name: "DB_PASSWORD", Mask: dbMask, ShapeMask: shapeMask}}}
}

func (v *fakeVault) set(state string) {
	v.mu.Lock()
	v.state = state
	v.mu.Unlock()
}

func (v *fakeVault) count(op string) int {
	v.mu.Lock()
	defer v.mu.Unlock()
	n := 0
	for _, o := range v.asked {
		if o == op {
			n++
		}
	}
	return n
}

func (v *fakeVault) ask(req *ipc.Request) (*ipc.Response, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.asked = append(v.asked, req.Op)
	switch {
	case v.state == vaultDown:
		return nil, ipc.ErrNotRunning
	case req.Op == ipc.OpStatus:
		return &ipc.Response{OK: true, Status: &ipc.Status{Initialized: v.state != vaultNone, Locked: v.state != vaultOpen, Secrets: len(v.secrets)}}, nil
	case v.state == vaultNone:
		return &ipc.Response{Code: ipc.CodeNotInitialized, Error: "no vault yet"}, nil
	case req.Op == ipc.OpList:
		return &ipc.Response{OK: true, Secrets: slices.Clone(v.secrets)}, nil
	case v.state == vaultLocked:
		return &ipc.Response{Code: ipc.CodeLocked, Error: "the vault is locked"}, nil
	}
	switch req.Op {
	case ipc.OpMaskText:
		if v.fails != "" && strings.Contains(string(req.Text), v.fails) {
			return nil, errors.New("no answer in time")
		}
		var b match.Builder
		for _, m := range v.secrets {
			if err := b.Add(m.ID, m.Mask, []byte(v.values[m.Name])); err != nil {
				return nil, err
			}
		}
		m := b.Build()
		defer m.Close()
		text, hits, _ := m.TryMask(req.Text)
		return &ipc.Response{OK: true, Text: text, Hits: hits}, nil
	case ipc.OpAdd:
		n := len(v.secrets) + 1
		meta := vault.Meta{ID: fmt.Sprintf("id-%d", n), Name: req.Name, Mask: "ctag_" + strings.Repeat(string(rune('a'+n)), 26)}
		v.secrets, v.values[req.Name] = append(v.secrets, meta), string(req.Value)
		return &ipc.Response{OK: true, Secret: &meta}, nil
	}
	return nil, fmt.Errorf("the test's vault was asked for %q", req.Op)
}

// editor is an editor that keeps to the protocol.
type editor struct {
	t     *testing.T
	vault *fakeVault
	in    *io.PipeWriter
	got   chan map[string]any
	ended chan error
	all   []string // every message of the server, as it came
	texts map[string]string
	utf8  bool
	id    int
}

type caps = map[string]any

func start(t *testing.T, v *fakeVault, can caps, change func(*Options)) *editor {
	t.Helper()
	opt := Options{Ask: v.ask, Version: "1.2.3", Rest: 5 * time.Millisecond}
	if change != nil {
		change(&opt)
	}
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	e := &editor{t: t, vault: v, in: inW, got: make(chan map[string]any, 1000), ended: make(chan error, 1), texts: map[string]string{}}
	go func() {
		e.ended <- Serve(inR, outW, opt)
		outW.Close()
	}()
	go func() {
		defer close(e.got)
		for r := newReader(outR); ; {
			body, err := r.next()
			if err != nil {
				return
			}
			m := map[string]any{"raw": string(body)}
			if json.Unmarshal(body, &m) != nil || m["jsonrpc"] != "2.0" {
				m["broken"] = true
			}
			e.got <- m
		}
	}()
	t.Cleanup(func() {
		e.in.Close()
		for range e.got {
		}
	})
	res := e.request("initialize", map[string]any{"processId": os.Getpid(), "rootUri": nil, "capabilities": can})
	e.utf8 = res["capabilities"].(map[string]any)["positionEncoding"] == "utf-8"
	e.notify("initialized", map[string]any{})
	return e
}

// modern is what the well-known editors can do.
func modern() caps {
	return caps{
		"workspace": caps{"applyEdit": true, "workspaceEdit": caps{"documentChanges": true}},
		"textDocument": caps{
			"publishDiagnostics": caps{"versionSupport": true},
			"codeAction":         caps{"codeActionLiteralSupport": caps{"codeActionKind": caps{"valueSet": []string{"quickfix"}}}},
			"hover":              caps{"contentFormat": []string{"markdown", "plaintext"}},
		},
	}
}

func (e *editor) send(v map[string]any) {
	e.t.Helper()
	v["jsonrpc"] = "2.0"
	body, _ := json.Marshal(v)
	if _, err := e.in.Write(frame(body)); err != nil {
		e.t.Fatalf("the server does not read any more: %v", err)
	}
}

func (e *editor) notify(method string, params any) {
	e.t.Helper()
	e.send(map[string]any{"method": method, "params": params})
}

// listen reads what the server writes. A message that never comes is a failure
// after a while, and not a test that stands still.
func listen(t *testing.T, out *io.PipeReader) *reader {
	late := time.AfterFunc(patience(10*time.Second), func() { out.Close() })
	t.Cleanup(func() { late.Stop() })
	return newReader(out)
}

// next is the next message of the server.
func (e *editor) next() map[string]any {
	e.t.Helper()
	select {
	case m, open := <-e.got:
		if !open {
			e.t.Fatal("the server has ended")
		}
		raw := m["raw"].(string)
		if m["broken"] != nil {
			e.t.Fatalf("not a message of the protocol: %s", raw)
		}
		e.all = append(e.all, raw)
		for _, secret := range []string{stripe, dbPass, unknown, base64.StdEncoding.EncodeToString([]byte(stripe))} {
			if strings.Contains(raw, secret) {
				e.t.Errorf("a message holds an original: %.300s", raw)
			}
		}
		return m
	case <-time.After(patience(10 * time.Second)):
		e.t.Fatal("the server says nothing")
	}
	return nil
}

// until waits for a message with this method.
func (e *editor) until(method string) map[string]any {
	e.t.Helper()
	for {
		if m := e.next(); m["method"] == method {
			return m["params"].(map[string]any)
		}
	}
}

func (e *editor) ask(method string, params any) map[string]any {
	e.t.Helper()
	e.id++
	e.send(map[string]any{"id": e.id, "method": method, "params": params})
	for {
		if m := e.next(); m["id"] == float64(e.id) && m["method"] == nil {
			return m
		}
	}
}

func (e *editor) request(method string, params any) map[string]any {
	e.t.Helper()
	m := e.ask(method, params)
	if m["error"] != nil {
		e.t.Fatalf("%s: %v", method, m["error"])
	}
	out, _ := m["result"].(map[string]any)
	return out
}

const uri = "file:///home/dev/shop/config.js"

func doc(uri string) map[string]any { return map[string]any{"uri": uri} }

func (e *editor) open(uri, text string) []mark {
	e.t.Helper()
	e.texts[uri] = text
	e.notify("textDocument/didOpen", map[string]any{"textDocument": map[string]any{"uri": uri, "languageId": "x", "version": 1, "text": text}})
	return e.marks(uri)
}

func (e *editor) change(uri string, version int, text string) {
	e.t.Helper()
	e.texts[uri] = text
	e.notify("textDocument/didChange", map[string]any{"textDocument": map[string]any{"uri": uri, "version": version}, "contentChanges": []any{map[string]any{"text": text}}})
}

// mark is what is marked in a text, with the piece that the range names.
type mark struct {
	piece, code, message string
	severity             int
	version              any
	at                   map[string]any
}

func (e *editor) marks(uri string) []mark {
	e.t.Helper()
	for {
		p := e.until("textDocument/publishDiagnostics")
		if p["uri"] != uri {
			continue
		}
		out := []mark{}
		for _, d := range p["diagnostics"].([]any) {
			d := d.(map[string]any)
			at := d["range"].(map[string]any)
			if d["source"] != "claimtag" {
				e.t.Errorf("source: %v", d["source"])
			}
			out = append(out, mark{e.piece(uri, at), d["code"].(string), d["message"].(string), int(d["severity"].(float64)), p["version"], at})
		}
		return out
	}
}

// piece cuts a range out of a text as an editor does: by lines and by UTF-16
// units, or by bytes where that was agreed on.
func (e *editor) piece(uri string, at map[string]any) string {
	start, end := e.offset(uri, at["start"]), e.offset(uri, at["end"])
	return e.texts[uri][start:end]
}

func (e *editor) offset(uri string, p any) int {
	pos := p.(map[string]any)
	line, char := int(pos["line"].(float64)), int(pos["character"].(float64))
	text := e.texts[uri]
	from := 0
	for ; line > 0; line-- {
		from += strings.IndexByte(text[from:], '\n') + 1
	}
	if e.utf8 {
		return from + char
	}
	units := utf16.Encode([]rune(text[from:]))
	return from + len(string(utf16.Decode(units[:min(char, len(units))])))
}

// apply makes an edit that the server gave, in either of its two forms.
func (e *editor) apply(edit any) {
	e.t.Helper()
	w := edit.(map[string]any)
	var uri string
	var edits []any
	if dc, ok := w["documentChanges"].([]any); ok {
		one := dc[0].(map[string]any)
		uri, edits = one["textDocument"].(map[string]any)["uri"].(string), one["edits"].([]any)
	} else {
		for u, l := range w["changes"].(map[string]any) {
			uri, edits = u, l.([]any)
		}
	}
	text := e.texts[uri]
	for i := len(edits) - 1; i >= 0; i-- { // from the end, so that the places before stay right
		one := edits[i].(map[string]any)
		at := one["range"].(map[string]any)
		start, end := e.offset(uri, at["start"]), e.offset(uri, at["end"])
		text = text[:start] + one["newText"].(string) + text[end:]
	}
	e.texts[uri] = text
}

type fix struct {
	title, kind string
	action      map[string]any
}

func (e *editor) fixes(uri string, at map[string]any, only ...string) []fix {
	e.t.Helper()
	context := map[string]any{"diagnostics": []any{}}
	if len(only) > 0 {
		context["only"] = only
	}
	m := e.ask("textDocument/codeAction", map[string]any{"textDocument": doc(uri), "range": at, "context": context})
	list, ok := m["result"].([]any)
	if !ok {
		e.t.Fatalf("no list of fixes: %v", m)
	}
	out := []fix{}
	for _, a := range list {
		a := a.(map[string]any)
		out = append(out, fix{a["title"].(string), a["kind"].(string), a})
	}
	return out
}

func titles(fixes []fix) (out []string) {
	for _, f := range fixes {
		out = append(out, f.title)
	}
	return out
}

func pieces(marks []mark) (out []string) {
	for _, m := range marks {
		out = append(out, m.piece)
	}
	return out
}

func TestMarks(t *testing.T) {
	b64 := base64.StdEncoding.EncodeToString([]byte(stripe))
	for name, c := range map[string]struct {
		uri, text string
		want      []string // the pieces that are marked, in their order
		codes     string   // o for an original, l for what looks like one
	}{
		"nothing":                            {uri, "const a = 1;\n", nil, ""},
		"an empty file":                      {uri, "", nil, ""},
		"one":                                {uri, "const key = '" + stripe + "';\n", []string{stripe}, "o"},
		"after letters of every length":      {uri, "// é € 😀 ü\nx = '😀" + stripe + "' // 😀 " + dbPass + "\n", []string{stripe, dbPass}, "oo"},
		"in base64":                          {uri, "x = '" + b64 + "'\n", []string{b64}, "o"},
		"at the very end":                    {uri, "x\r\ny=" + dbPass, []string{dbPass}, "o"},
		"unknown, under a name":              {uri, "const db_password = '" + unknown + "';\n", []string{unknown}, "l"},
		"unknown and known":                  {uri, "password = '" + unknown + "'\nkey = '" + stripe + "'\n", []string{unknown, stripe}, "lo"},
		"unknown, and set aside by its line": {uri, "const db_password = '" + unknown + "'; // claimtag:allow\n", nil, ""},
		"a mask":                             {uri, "const key = '" + stripeMask + "';\n", nil, ""},
		"a mask in the shape of a key":       {uri, "const key = '" + shapeMask + "';\n", nil, ""},
		"the name of the file counts":        {"file:///home/dev/shop/.env", "DB_PASSWORD=harborlantern\n", []string{"harborlantern"}, "l"},
		"and is no guess elsewhere":          {uri, "DB_PASSWORD=harborlantern\n", nil, ""},
		"on another machine":                 {"vscode-remote://ssh-remote%2Bbox/home/dev/shop/.env", "DB_PASSWORD=harborlantern\n", []string{"harborlantern"}, "l"},
		"a file that is not saved yet":       {"untitled:Untitled-1", "key: " + stripe, []string{stripe}, "o"},
	} {
		t.Run(name, func(t *testing.T) {
			e := start(t, newFakeVault(), modern(), nil)
			marks := e.open(c.uri, c.text)
			if !slices.Equal(pieces(marks), c.want) {
				t.Fatalf("marked %q, want %q", pieces(marks), c.want)
			}
			for i, m := range marks {
				known := c.codes[i] == 'o'
				if known && (m.code != "claimtag.original" || m.severity != 1 || !strings.Contains(m.message, "The original of ")) ||
					!known && (m.code != "claimtag.looks-like-a-secret" || m.severity != 2 || !strings.Contains(m.message, "The vault does not know it")) {
					t.Errorf("%+v", m)
				}
				if m.version != float64(1) {
					t.Errorf("the version: %v", m.version)
				}
			}
			if name == "in base64" && !strings.Contains(marks[0].message, "written as base64") {
				t.Error(marks[0].message)
			}
		})
	}
}

// Where the editor counts in bytes, so does the server.
func TestCountsInBytesWhereAgreed(t *testing.T) {
	can := modern()
	can["general"] = caps{"positionEncodings": []string{"utf-8", "utf-16"}}
	e := start(t, newFakeVault(), can, nil)
	if !e.utf8 {
		t.Fatal("UTF-8 was offered and not taken")
	}
	marks := e.open(uri, "é😀 = '"+stripe+"'\n")
	if len(marks) != 1 || marks[0].piece != stripe || marks[0].at["start"].(map[string]any)["character"] != float64(len("é😀 = '")) {
		t.Fatalf("%+v", marks)
	}
	h := e.request("textDocument/hover", map[string]any{"textDocument": doc(uri), "position": map[string]any{"line": 0, "character": 3}})
	if h != nil {
		t.Errorf("there is no mask at that place: %v", h)
	}
}

func TestFixes(t *testing.T) {
	text := "a = '" + stripe + "' // 😀\nb = '" + dbPass + "'\nc = '" + stripe + "'\n"
	for _, versioned := range []bool{true, false} {
		can := modern()
		can["workspace"] = caps{"applyEdit": true, "workspaceEdit": caps{"documentChanges": versioned}}
		e := start(t, newFakeVault(), can, nil)
		marks := e.open(uri, text)
		if len(marks) != 3 {
			t.Fatalf("%+v", marks)
		}
		fixes := e.fixes(uri, marks[1].at)
		if want := []string{"Replace with the mask of DB_PASSWORD", "Replace all 3 originals in this file with their masks"}; !slices.Equal(titles(fixes), want) {
			t.Fatalf("the fixes: %q", titles(fixes))
		}
		if fixes[0].action["isPreferred"] != true || fixes[0].kind != "quickfix" {
			t.Errorf("%+v", fixes[0])
		}
		if _, has := fixes[0].action["edit"].(map[string]any)["documentChanges"]; has != versioned {
			t.Errorf("the form of the edit: %v", fixes[0].action["edit"])
		}
		e.apply(fixes[0].action["edit"])
		if want := strings.Replace(text, dbPass, dbMask, 1); e.texts[uri] != want {
			t.Fatalf("after the first fix:\n%s", e.texts[uri])
		}
		e.change(uri, 2, e.texts[uri])
		// The fixes are asked for before the new text has rested. They are
		// for the text as it is now.
		fixes = e.fixes(uri, marks[0].at)
		if len(fixes) != 2 || fixes[1].title != "Replace all 2 originals in this file with their masks" {
			t.Fatalf("the fixes: %q", titles(fixes))
		}
		e.apply(fixes[1].action["edit"])
		if e.texts[uri] != "a = '"+stripeMask+"' // 😀\nb = '"+dbMask+"'\nc = '"+stripeMask+"'\n" {
			t.Fatalf("after the second fix:\n%s", e.texts[uri])
		}
		e.change(uri, 3, e.texts[uri])
		for {
			if marks := e.marks(uri); len(marks) == 0 {
				break // the marks go when the originals are gone
			}
		}
		if fixes := e.fixes(uri, marks[0].at); len(fixes) != 0 {
			t.Errorf("fixes for a clean text: %q", titles(fixes))
		}
	}
}

// An editor asks for the kind that it makes on every save.
func TestFixAll(t *testing.T) {
	e := start(t, newFakeVault(), modern(), nil)
	marks := e.open(uri, "a = '"+stripe+"'\npassword = '"+unknown+"'\n")
	for _, only := range []string{"source.fixAll.claimtag", "source.fixAll", "source"} {
		fixes := e.fixes(uri, marks[1].at, only)
		if len(fixes) != 1 || fixes[0].kind != "source.fixAll.claimtag" {
			t.Fatalf("%s: %+v", only, fixes)
		}
	}
	if fixes := e.fixes(uri, marks[0].at, "quickfix"); len(fixes) != 1 || fixes[0].kind != "quickfix" {
		t.Errorf("%+v", fixes)
	}
	if fixes := e.fixes(uri, marks[0].at, "refactor", "source.organizeImports"); len(fixes) != 0 {
		t.Errorf("%+v", fixes)
	}
	e.apply(e.fixes(uri, marks[0].at, "source.fixAll")[0].action["edit"])
	if e.texts[uri] != "a = '"+stripeMask+"'\npassword = '"+unknown+"'\n" {
		t.Errorf("only the vault's originals are replaced without a question: %s", e.texts[uri])
	}
}

func TestMaskOnSave(t *testing.T) {
	e := start(t, newFakeVault(), modern(), func(o *Options) { o.MaskOnSave = true })
	e.open(uri, "a = 1\n")
	e.change(uri, 2, "a = '"+stripe+"'\n")
	m := e.ask("textDocument/willSaveWaitUntil", map[string]any{"textDocument": doc(uri), "reason": 1})
	edits, _ := m["result"].([]any)
	if len(edits) != 1 || edits[0].(map[string]any)["newText"] != stripeMask {
		t.Fatalf("%v", m)
	}
	e.change(uri, 3, "a = 2\n")
	if m := e.ask("textDocument/willSaveWaitUntil", map[string]any{"textDocument": doc(uri), "reason": 1}); m["result"] != nil {
		t.Errorf("nothing is to be changed: %v", m)
	}
	// It is off unless it was asked for, and then the editor is not told that
	// it could ask.
	e = start(t, newFakeVault(), modern(), nil)
	if !strings.Contains(e.all[0], `"willSaveWaitUntil":false`) {
		t.Error(e.all[0])
	}
}

func TestStore(t *testing.T) {
	e := start(t, newFakeVault(), modern(), nil)
	text := "const db_password = '" + unknown + "';\nconnect('" + unknown + "');\n"
	marks := e.open(uri, text)
	if len(marks) == 0 {
		t.Fatal("nothing is marked")
	}
	fixes := e.fixes(uri, marks[0].at)
	if want := []string{"Put it into the vault as db_password, and its mask here"}; !slices.Equal(titles(fixes), want) {
		t.Fatalf("the fixes: %q", titles(fixes))
	}
	c := fixes[0].action["command"].(map[string]any)
	e.id++
	e.send(map[string]any{"id": e.id, "method": "workspace/executeCommand", "params": map[string]any{"command": c["command"], "arguments": c["arguments"]}})
	var made map[string]any
	for made == nil {
		if m := e.next(); m["method"] == "workspace/applyEdit" {
			made = m
		}
	}
	e.apply(made["params"].(map[string]any)["edit"])
	mask := "ctag_" + strings.Repeat("d", 26)
	if e.texts[uri] != strings.ReplaceAll(text, unknown, mask) {
		t.Fatalf("not every copy was replaced:\n%s", e.texts[uri])
	}
	if e.vault.values["db_password"] != unknown {
		t.Error("the vault did not get the value")
	}
	e.send(map[string]any{"id": made["id"], "result": map[string]any{"applied": true}})
	if said := e.until("window/showMessage"); said["type"] != float64(showInfo) || !strings.Contains(said["message"].(string), "db_password is in the vault, and its mask is in the file") {
		t.Errorf("%v", said)
	}
	e.send(map[string]any{"id": made["id"], "result": map[string]any{"applied": false}}) // a second answer to the same

	// The same once more: the text is another one now.
	e.change(uri, 2, e.texts[uri])
	e.ask("workspace/executeCommand", map[string]any{"command": c["command"], "arguments": c["arguments"]})
	if said := e.until("window/showMessage"); !strings.Contains(said["message"].(string), "the text has changed") {
		t.Errorf("%v", said)
	}
	if n := e.vault.count(ipc.OpAdd); n != 1 {
		t.Errorf("%d secret(s) were added", n)
	}
	// A name that is taken gets a number.
	marks = e.open("file:///home/dev/b.js", "db_password = 'Kw72nQv5Rt8Zx3LbFAKE'\n")
	if got := titles(e.fixes("file:///home/dev/b.js", marks[0].at)); len(got) != 1 || !strings.Contains(got[0], " as db_password_2,") {
		t.Errorf("%q", got)
	}
}

// What stands in a file is not always the value, and not every editor can be
// asked for an edit.
func TestStoreIsNotOffered(t *testing.T) {
	poor := modern()
	poor["workspace"] = caps{}
	for name, c := range map[string]struct {
		can   caps
		text  string
		state string
	}{
		"an escape in the value":      {modern(), "password = \"Zq81mP\\nx4Lm2Xw9TnFAKE\"\n", vaultOpen},
		"in base64":                   {modern(), "x = '" + base64.StdEncoding.EncodeToString([]byte("password="+unknown)) + "'\n", vaultOpen},
		"an editor without applyEdit": {poor, "password = '" + unknown + "'\n", vaultOpen},
		"a locked vault":              {modern(), "password = '" + unknown + "'\n", vaultLocked},
		"no vault":                    {modern(), "password = '" + unknown + "'\n", vaultNone},
	} {
		v := newFakeVault()
		v.set(c.state)
		e := start(t, v, c.can, nil)
		marks := e.open(uri, c.text)
		if len(marks) != 1 {
			t.Errorf("%s: marked %q", name, pieces(marks))
			continue
		}
		if got := e.fixes(uri, marks[0].at); len(got) != 0 {
			t.Errorf("%s: %q", name, titles(got))
		}
	}
}

func TestHover(t *testing.T) {
	v := newFakeVault()
	e := start(t, v, modern(), nil)
	foreign := "ctag_" + strings.Repeat("z", 26)
	e.open(uri, "a = '"+stripeMask+"', '"+dbMask+"'\n😀 "+shapeMask+"\n"+foreign+"\nplain\n")
	hover := func(line, char int) (string, string) {
		h := e.request("textDocument/hover", map[string]any{"textDocument": doc(uri), "position": map[string]any{"line": line, "character": char}})
		if h == nil {
			return "", ""
		}
		return h["contents"].(map[string]any)["value"].(string), e.piece(uri, h["range"].(map[string]any))
	}
	for _, c := range []struct {
		line, char  int
		piece, says string
	}{
		{0, 5, stripeMask, "for `STRIPE_KEY`"}, {0, 20, stripeMask, "`https://api.stripe.com/v1` (GET, POST), in the header `Authorization`"}, {0, 21, stripeMask, "`CLAIMTAG_URL_MY_SHOP`"},
		{0, 45, dbMask, "`claimtag bind DB_PASSWORD`"}, {1, 3, shapeMask, "for `DB_PASSWORD`"}, {2, 9, foreign, "This vault does not know it"},
		{0, 0, "", ""}, {3, 2, "", ""}, {99, 0, "", ""},
	} {
		says, piece := hover(c.line, c.char)
		if piece != c.piece || !strings.Contains(says, c.says) {
			t.Errorf("%d:%d: %q, %q", c.line, c.char, piece, says)
		}
	}
	// The vault gives its list when it is locked, too.
	v.set(vaultLocked)
	if says, _ := hover(0, 10); !strings.Contains(says, "STRIPE_KEY") {
		t.Errorf("locked: %q", says)
	}
	e = start(t, v, caps{}, nil)
	e.open(uri, stripeMask)
	h := e.request("textDocument/hover", map[string]any{"textDocument": doc(uri), "position": map[string]any{"line": 0, "character": 0}})
	if c := h["contents"].(map[string]any); c["kind"] != "plaintext" || strings.Contains(c["value"].(string), "`") {
		t.Errorf("for an editor without Markdown: %v", c)
	}
}

// The user is told once how the vault is, and all open files are looked at
// again when that gets better.
func TestStatesOfTheVault(t *testing.T) {
	v := newFakeVault()
	v.set(vaultDown)
	e := start(t, v, modern(), nil)
	other := "file:///home/dev/shop/other.js"
	for _, u := range []string{uri, other} {
		if marks := e.open(u, "a = '"+stripe+"'\n"); len(marks) > 1 || len(marks) == 1 && marks[0].code == "claimtag.original" {
			t.Fatalf("nobody can know that one now: %+v", marks)
		}
	}
	v.set(vaultLocked)
	e.notify("textDocument/didSave", map[string]any{"textDocument": doc(uri)})
	e.marks(uri)
	v.set(vaultOpen)
	e.notify("textDocument/didSave", map[string]any{"textDocument": doc(uri)})
	seen := map[string]bool{}
	for !seen[uri] || !seen[other] {
		p := e.until("textDocument/publishDiagnostics")
		if strings.Contains(e.all[len(e.all)-1], "claimtag.original") {
			seen[p["uri"].(string)] = true
		}
	}
	e.request("shutdown", nil)
	var said []string
	for _, m := range e.all {
		if strings.Contains(m, "window/showMessage") {
			for _, word := range []string{"is not running", "is locked", "is open"} {
				if strings.Contains(m, word) {
					said = append(said, word)
				}
			}
		}
	}
	if want := []string{"is not running", "is locked", "is open"}; !slices.Equal(said, want) {
		t.Errorf("the user was told %q", said)
	}
}

// The vault can be opened while a look still waits for an answer that says it is
// locked. The text is looked at again then, and nobody is told the old state.
func TestAnAnswerThatIsOld(t *testing.T) {
	status := func(e *editor) {
		if got := e.request(statusMethod, nil); got["state"] != vaultOpen {
			t.Errorf("the vault is said to be %v", got["state"])
		}
	}
	save := func(e *editor) {
		e.notify("textDocument/didSave", map[string]any{"textDocument": doc(uri)})
		e.ask("nothing", nil) // the answer to this says that the server has read both
	}
	oneMore := func(e *editor) {
		e.vault.set(vaultLocked)
		e.request(statusMethod, nil)
		e.vault.set(vaultOpen)
		e.vault.ask(&ipc.Request{Op: ipc.OpAdd, Name: "NEW", Value: []byte(unknown)})
		status(e)
	}
	for name, c := range map[string]struct {
		first, then string // how the vault was at the first look, if there was one, and at the one that takes long
		news        func(*editor)
		originals   int // that are marked in the end
	}{
		"asked, and nothing was known": {"", vaultLocked, status, 1},
		"asked, and it was locked":     {vaultLocked, vaultLocked, status, 1},
		"asked, and it was open":       {vaultOpen, vaultLocked, status, 1},
		"saved, and it was locked":     {vaultLocked, vaultLocked, save, 1},
		"saved, and it was open":       {vaultOpen, vaultLocked, save, 1},
		"opened with one secret more":  {vaultOpen, vaultOpen, oneMore, 2},
	} {
		t.Run(name, func(t *testing.T) {
			v := newFakeVault()
			var hold atomic.Bool
			held, late := make(chan bool), make(chan bool)
			e := start(t, v, modern(), func(o *Options) {
				o.Ask = func(req *ipc.Request) (*ipc.Response, error) {
					resp, err := v.ask(req)
					if req.Op == ipc.OpMaskText && hold.CompareAndSwap(true, false) {
						held <- true
						<-late
					}
					return resp, err
				}
			})
			text := "a = '" + stripe + "'\nb = '" + unknown + "'\n"
			e.texts[uri] = text
			if c.first != "" {
				v.set(c.first)
				e.open(uri, text)
			}
			v.set(c.then)
			hold.Store(true)
			if c.first != "" {
				e.change(uri, 2, text)
			} else {
				e.notify("textDocument/didOpen", map[string]any{"textDocument": map[string]any{"uri": uri, "languageId": "x", "version": 1, "text": text}})
			}
			<-held
			v.set(vaultOpen)
			c.news(e)
			before := len(e.all)
			close(late)
			for n := 0; n != c.originals; {
				n = 0
				for _, m := range e.marks(uri) {
					if m.code == "claimtag.original" {
						n++
					}
				}
			}
			for _, m := range e.all[before:] {
				if strings.Contains(m, "is locked") {
					t.Errorf("the vault is open, and the user was told: %s", m)
				}
			}
		})
	}
}

// An editor that did not make the edit is not said to have made it.
func TestStoreWithoutTheEdit(t *testing.T) {
	e := start(t, newFakeVault(), modern(), nil)
	marks := e.open(uri, "db_password = '"+unknown+"'\n")
	c := e.fixes(uri, marks[0].at)[0].action["command"].(map[string]any)
	e.id++
	e.send(map[string]any{"id": e.id, "method": "workspace/executeCommand", "params": map[string]any{"command": c["command"], "arguments": c["arguments"]}})
	for {
		if m := e.next(); m["method"] == "workspace/applyEdit" {
			e.send(map[string]any{"id": m["id"], "error": map[string]any{"code": -32803, "message": "no"}})
			break
		}
	}
	if said := e.until("window/showMessage"); said["type"] != float64(showWarning) || !strings.Contains(said["message"].(string), "The original still stands there") {
		t.Errorf("%v", said)
	}
}

// claimtag's own plugins show how the vault is by themselves, and ask for it.
func TestStatusForAPlugin(t *testing.T) {
	v := newFakeVault()
	v.set(vaultLocked)
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	go func() { Serve(inR, outW, Options{Ask: v.ask}); outW.Close() }()
	defer inW.Close()
	r := listen(t, outR)
	say := func(text string) { inW.Write(frame([]byte(text))) }
	// An open file is looked at again while the question is answered, so its
	// marks can come before the answer. What was not asked for yet is kept.
	var early []string
	hear := func(want string) {
		t.Helper()
		for i := 0; ; i++ {
			if i == len(early) {
				body, err := r.next()
				if err != nil {
					t.Fatalf("the server did not say %s: %v", want, err)
				}
				if strings.Contains(string(body), "window/showMessage") {
					t.Errorf("the plugin shows that by itself: %s", body)
				}
				early = append(early, string(body))
			}
			if strings.Contains(early[i], want) {
				early = slices.Delete(early, i, i+1)
				return
			}
		}
	}
	change := func(state string) {
		early = nil // what was said until now does not count for the new state
		v.set(state)
	}
	say(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"initializationOptions":{"showsStatus":true},"capabilities":{}}}`)
	hear(`"id":1`)
	say(`{"jsonrpc":"2.0","method":"textDocument/didOpen","params":{"textDocument":{"uri":"file:///x","version":1,"text":"` + stripe + `"}}}`)
	hear(`"params":{"state":"locked"}`)
	change(vaultOpen)
	say(`{"jsonrpc":"2.0","id":2,"method":"claimtag/status"}`)
	hear(`"result":{"state":"open","secrets":2}`)
	hear(`claimtag.original`) // the open file was looked at again
	change(vaultLocked)
	say(`{"jsonrpc":"2.0","id":3,"method":"claimtag/status"}`)
	hear(`"params":{"state":"locked"}`)
	change(vaultDown)
	say(`{"jsonrpc":"2.0","id":4,"method":"claimtag/status"}`)
	hear(`"result":{"state":"down","secrets":0}`)
}

// The vault answers, but not about one of two files. It is not "down" then, and
// the two do not have each other looked at again and again.
func TestVaultMissesOneFile(t *testing.T) {
	v := newFakeVault()
	v.fails = "a large file"
	e := start(t, v, modern(), nil)
	if marks := e.open("file:///home/dev/large.txt", "a large file\npassword = '"+unknown+"'\n"); len(marks) != 2 || marks[0].code != "claimtag.too-large" || marks[0].severity != 3 || marks[1].code != "claimtag.looks-like-a-secret" {
		t.Errorf("the file that the vault could not look through: %+v", marks)
	}
	if marks := e.open(uri, stripe+"\n"); len(marks) != 1 || marks[0].code != "claimtag.original" {
		t.Errorf("the other file: %+v", marks)
	}
	time.Sleep(300 * time.Millisecond)
	if n := v.count(ipc.OpMaskText); n > 4 {
		t.Errorf("the vault was asked %d times about two files that nobody has changed", n)
	}
	for _, m := range e.all {
		if strings.Contains(m, "is not running") {
			t.Errorf("the vault runs, and the editor is told: %s", m)
		}
	}
}

func TestPathOf(t *testing.T) {
	want := map[string]string{
		"file:///home/dev/a%20b/c%23.js":                 "/home/dev/a b/c#.js",
		"untitled:Untitled-1":                            "Untitled-1",
		"vscode-remote://ssh-remote%2Bbox/home/dev/.env": "home/dev/.env",
		"vscode-notebook-cell:/home/dev/a.ipynb#W0sZmls": "home/dev/a.ipynb",
		"file://localhost/etc/a.conf":                    "/etc/a.conf",
		"file:///a%zz":                                   "",
		"file://":                                        "",
		"nothing":                                        "",
	}
	if runtime.GOOS == "windows" {
		want = map[string]string{
			"file:///c%3A/Users/dev/a.js":        "c:/Users/dev/a.js",
			"file://server/share/a.js":           "//server/share/a.js",
			"vscode-remote://wsl%2Bx/c/dev/.env": "c/dev/.env",
		}
	}
	for uri, path := range want {
		if got := pathOf(uri); got != path {
			t.Errorf("%s: %q, want %q", uri, got, path)
		}
	}
}

func TestDocuments(t *testing.T) {
	v := newFakeVault()
	e := start(t, v, modern(), func(o *Options) { o.Rest = 40 * time.Millisecond })
	e.open(uri, "a\n")
	before := v.count(ipc.OpMaskText)
	for i := 2; i < 40; i++ {
		e.change(uri, i, strings.Repeat("x", i)+" = '"+stripe+"'\n")
	}
	marks := e.marks(uri)
	for len(marks) == 1 && marks[0].version != float64(39) {
		marks = e.marks(uri) // a machine with much to do made a pause while we were typing
	}
	if len(marks) != 1 || marks[0].piece != stripe {
		t.Fatalf("%+v", marks)
	}
	if n := v.count(ipc.OpMaskText) - before; n > 5 {
		t.Errorf("the vault was asked %d times while somebody was typing", n)
	}
	// A change by ranges was not asked for. It is understood all the same.
	e.texts[uri] = "😀\nb = '" + stripe + "'\n"
	e.notify("textDocument/didChange", map[string]any{"textDocument": map[string]any{"uri": uri, "version": 40}, "contentChanges": []any{
		map[string]any{"text": "😀 and more\n"},
		map[string]any{"range": span{place{0, 2}, place{0, 11}}, "text": ""},
		map[string]any{"range": span{place{1, 0}, place{1, 0}}, "text": "b = '" + stripe + "'\n"}}})
	if marks := e.marks(uri); len(marks) != 1 || marks[0].piece != stripe {
		t.Fatalf("%+v", marks)
	}
	// Closing takes the marks away, and nothing comes after that.
	e.change(uri, 41, "c = '"+stripe+"'\n")
	e.notify("textDocument/didClose", map[string]any{"textDocument": doc(uri)})
	for len(e.marks(uri)) != 0 { // those of the change, if the machine made a pause before the end
	}
	closed := len(e.all)
	time.Sleep(100 * time.Millisecond)
	e.request("shutdown", nil)
	for _, m := range e.all[closed:] {
		if strings.Contains(m, "publishDiagnostics") {
			t.Errorf("a closed file was marked: %s", m)
		}
	}
	e.notify("textDocument/didChange", map[string]any{"textDocument": map[string]any{"uri": "file:///never/opened", "version": 1}, "contentChanges": []any{map[string]any{"text": stripe}}})
}

func TestLargeAndMany(t *testing.T) {
	e := start(t, newFakeVault(), modern(), nil)
	if marks := e.open(uri, stripe+strings.Repeat("a line\n", maxText/7)); len(marks) != 1 || marks[0].code != "claimtag.too-large" || marks[0].severity != 3 {
		t.Errorf("%+v", marks)
	}
	many := "file:///home/dev/many.txt"
	began := time.Now()
	marks := e.open(many, strings.Repeat("😀 '"+stripe+"' ", maxMarks+7)) // on one line
	if len(marks) != maxMarks+1 || marks[maxMarks].code != "claimtag.many" || !strings.HasPrefix(marks[maxMarks].message, "7 more places") || marks[maxMarks-1].piece != stripe {
		t.Errorf("%d marks, the last one %+v", len(marks), marks[len(marks)-1])
	}
	if d := time.Since(began); d > patience(5*time.Second) {
		t.Errorf("it took %s", d)
	}
}

// A file that .claimtagignore names is not guessed at. An original counts
// there, too.
func TestSetAside(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".claimtagignore"), []byte("fixtures/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	address := func(name string) string {
		return "file://" + strings.TrimSuffix("/"+strings.TrimPrefix(filepath.ToSlash(filepath.Join(dir, name)), "/"), "/")
	}
	e := start(t, newFakeVault(), modern(), nil)
	text := "password = '" + unknown + "'\nkey = '" + stripe + "'\n"
	if marks := e.open(address("fixtures/a.js"), text); !slices.Equal(pieces(marks), []string{stripe}) {
		t.Errorf("%+v", marks)
	}
	if marks := e.open(address("src/a b.js"), text); len(marks) != 2 {
		t.Errorf("%+v", marks)
	}
}

func TestKnownOnlyAndPersonal(t *testing.T) {
	e := start(t, newFakeVault(), modern(), func(o *Options) { o.KnownOnly = true })
	if marks := e.open(uri, "password = '"+unknown+"'\nkey = '"+stripe+"'\n"); !slices.Equal(pieces(marks), []string{stripe}) {
		t.Errorf("%+v", marks)
	}
	card := "4000 1234 5678 9017" // made up, with a check digit that is right
	for _, on := range []bool{false, true} {
		e := start(t, newFakeVault(), modern(), func(o *Options) { o.Personal = on })
		if marks := e.open(uri, "card number: "+card+"\n"); (len(marks) == 1) != on {
			t.Errorf("personal %v: %+v", on, marks)
		}
	}
}

func TestTheConversation(t *testing.T) {
	v := newFakeVault()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	ended := make(chan error, 1)
	go func() { ended <- Serve(inR, outW, Options{Ask: v.ask}); outW.Close() }()
	r := listen(t, outR)
	say := func(text string) {
		t.Helper()
		if _, err := inW.Write(frame([]byte(text))); err != nil {
			t.Fatal(err)
		}
	}
	hear := func(want string) {
		t.Helper()
		body, err := r.next()
		if err != nil || !strings.Contains(string(body), want) {
			t.Fatalf("%s (%v), want %s", body, err, want)
		}
	}
	say(`{"jsonrpc":"2.0","id":1,"method":"textDocument/hover","params":{}}`)
	hear(`-32002`)
	say(`{"jsonrpc":"2.0","method":"textDocument/didOpen","params":{"textDocument":{"uri":"file:///x","text":"` + stripe + `"}}}`) // too early: no answer
	say(`{"jsonrpc":"2.0","id":"a","method":"initialize","params":{"capabilities":{}}}`)
	hear(`"id":"a"`)
	say(`{"jsonrpc":"2.0","id":2,"method":"initialize","params":{}}`)
	hear(`-32600`)
	say(`{"jsonrpc":"2.0","id":3,"method":"textDocument/definition","params":{}}`)
	hear(`-32601`)
	say(`{"jsonrpc":"2.0","method":"$/setTrace","params":{"value":"off"}}`)
	say(`{"jsonrpc":"2.0","id":4,"method":"textDocument/hover","params":[]}`)
	hear(`-32602`)
	say(`{"jsonrpc":"2.0","id":5,"method":"workspace/executeCommand","params":{"command":"rm"}}`)
	hear(`-32602`)
	say(`{"jsonrpc":"2.0","id":6,"method":"textDocument/codeAction","params":{"textDocument":{"uri":"file:///x"},"range":{}}}`)
	hear(`"result":[]`)
	say(`this is not JSON`)
	hear(`"id":null`)
	say(`{"jsonrpc":"2.0","id":7,"method":"shutdown"}`)
	hear(`{"id":7,"jsonrpc":"2.0","result":null}`)
	say(`{"jsonrpc":"2.0","id":8,"method":"textDocument/hover","params":{}}`)
	hear(`-32600`)
	say(`{"jsonrpc":"2.0","method":"exit"}`)
	if err := <-ended; err != nil {
		t.Errorf("an end as it should be: %v", err)
	}

	for text, want := range map[string]bool{"Content-Length: 33\r\n\r\n" + `{"jsonrpc":"2.0","method":"exit"}`: false, "": true, "no header\r\n\r\n": false, "Content-Length: x\r\n\r\n": false, "Content-Length: 5\r\n\r\nabc": false} {
		if err := Serve(strings.NewReader(text), io.Discard, Options{Ask: v.ask}); (err == nil) != want {
			t.Errorf("%q: %v", text, err)
		}
	}
}

// A message that is too large to read may have been a change. The marks go,
// because nobody knows any more where the originals stand.
func TestTooLargeAMessage(t *testing.T) {
	e := start(t, newFakeVault(), modern(), nil)
	if marks := e.open(uri, stripe); len(marks) != 1 {
		t.Fatal(marks)
	}
	go func() {
		io.WriteString(e.in, fmt.Sprintf("Content-Length: %d\r\n\r\n", MaxMessage+1))
		io.CopyN(e.in, zeros{}, MaxMessage+1)
	}()
	if marks := e.marks(uri); len(marks) != 0 {
		t.Errorf("%+v", marks)
	}
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) { clear(p); return len(p), nil }

// An editor that does not read for a while keeps nobody waiting.
func TestASlowEditor(t *testing.T) {
	v := newFakeVault()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	ended := make(chan error, 1)
	go func() { ended <- Serve(inR, outW, Options{Ask: v.ask}); outW.Close() }()
	r := listen(t, outR)
	inW.Write(frame([]byte(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"capabilities":{}}}`)))
	for i := 0; i < 300; i++ {
		inW.Write(frame([]byte(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"nothing"}`, i+2))))
	}
	inW.Write(frame([]byte(`{"jsonrpc":"2.0","id":999,"method":"shutdown"}`)))
	for i := 1; i <= 302; i++ {
		body, err := r.next()
		if err != nil {
			t.Fatal(err)
		}
		if want := fmt.Sprintf(`"id":%d,`, i); i < 302 && !strings.Contains(string(body), want) && !strings.Contains(string(body), strings.TrimSuffix(want, ",")+"}") {
			t.Fatalf("answer %d is %s", i, body)
		}
	}
	inW.Write(frame([]byte(`{"jsonrpc":"2.0","method":"exit"}`)))
	if err := <-ended; err != nil {
		t.Error(err)
	}
}
