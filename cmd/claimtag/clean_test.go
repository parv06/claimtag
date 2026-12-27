package main

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"math/rand"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"

	"claimtag/internal/daemon"
	"claimtag/internal/detect"
	"claimtag/internal/hook"
	"claimtag/internal/ipc"
	"claimtag/internal/match"
	"claimtag/internal/paths"
	"claimtag/internal/scrub"
)

type (
	record = map[string]any
	list   = []any
)

// inVault are the originals of the vault in these tests.
var inVault = []string{"FAKE-original-Zq8Lm2Xw9Tn4", "FAKE two words, and \"quotes\"\n\tin two lines", "8675309123456", "FAKE-\u00e9l\u00e8ve-\U0001F600-pass", "FAKE<&>+/%41"}

const (
	guessed = "Zq7Lk2FAKEXw9Rt4Vb1"
	token   = "ghp_" + "FAKEclean4f8Kq2ZxW7pLm9QrS3tUvXyZ1ab"
)

func maskOf(i int) string { return fmt.Sprintf("ctag_%026d", i+1) }

func vaultMatcher(t testing.TB) *match.Matcher {
	t.Helper()
	var b match.Builder
	for i, v := range inVault {
		if err := b.Add(fmt.Sprint("id-", i), maskOf(i), []byte(v)); err != nil {
			t.Fatal(err)
		}
	}
	m := b.Build()
	t.Cleanup(m.Close)
	return m
}

func isOurs(v string) bool { return strings.HasPrefix(v, "ctag_") }

// oneByOne is how the gate cleans a request: one question for each text.
func oneByOne(m *match.Matcher) *scrub.Scrubber {
	return &scrub.Scrubber{Known: m.TryMask, IsMask: isOurs}
}

// asking answers like the vault does, and counts the questions.
func asking(m *match.Matcher, asked *atomic.Int64) *questions {
	return newQuestions(func(text []byte) ([]byte, []match.Hit, error) {
		asked.Add(1)
		masked, hits := m.Mask(text)
		return masked, hits, nil
	})
}

func (q *questions) clean(s *scrub.Scrubber, body []byte, kind string) ([]byte, []match.Hit, []detect.Hidden, error) {
	res, err := q.look(s, body, kind)
	return res.Body, res.Known, res.Hidden, err
}

func inJSON(t testing.TB, v any) []byte {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func in64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

func squeezed(s string) string {
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	w.Write([]byte(s))
	w.Close()
	return in64(b.String())
}

// written are the ways in which a text can stand in another.
var written = []func(string) string{
	func(s string) string { return s },
	func(s string) string { return s },
	in64,
	func(s string) string { return in64("user:" + s) },
	func(s string) string { return in64(in64(s)) },
	func(s string) string { // wrapped over lines
		var b strings.Builder
		for i, c := range in64("some more text " + s + " and more") {
			if b.WriteRune(c); i%19 == 18 {
				b.WriteString("\n  ")
			}
		}
		return b.String()
	},
	func(s string) string { return hex.EncodeToString([]byte(s)) },
	url.QueryEscape,
	html.EscapeString,
	func(s string) string { raw, _ := json.Marshal(s); return string(raw) },
	func(s string) string {
		raw, _ := json.Marshal(s)
		again, _ := json.Marshal(string(raw))
		return string(again)
	},
	func(s string) string { return strings.Join(strings.Split(s, ""), "\u200b") },
	func(s string) string {
		return strings.Map(func(r rune) rune {
			if r > ' ' && r <= '~' {
				return r + 0xFEE0
			}
			return r
		}, s)
	},
	func(s string) string { return squeezed("a config: " + s) },
}

// talk makes conversations with secrets in them, in the forms of the tools and
// of the services.
type talk struct {
	*rand.Rand
	t    testing.TB
	next string // the rest of a value that broke off in the text before
}

func (r *talk) secret() string { return written[r.Intn(len(written))](inVault[r.Intn(len(inVault))]) }

func (r *talk) text() string {
	var b strings.Builder
	b.WriteString(r.next)
	r.next = ""
	words := []string{"the file", "\n", " ", "x^2 + y", "max x ", "caf\u00e9", "\uff0c", "\u200b", "%4", "\\n", "\t", "==", "if err != nil {\n\treturn err\n}\n", "a/long/path/to/some/file.go", "QUJDREVG", "4a6f", "&amp;", "password=" + guessed, token, "\"", "42", "ok."}
	if r.Intn(6) > 0 {
		for range r.Intn(12) {
			if r.Intn(7) == 0 {
				b.WriteString(r.secret())
			} else {
				b.WriteString(words[r.Intn(len(words))])
			}
		}
	}
	switch r.Intn(5) {
	case 0: // up to the end of the text
		b.WriteString(r.secret())
	case 1: // and beyond: that is no secret in any of the two
		s := []byte(r.secret())
		cut := r.Intn(len(s))
		for cut > 0 && s[cut]&0xC0 == 0x80 {
			cut--
		}
		b.Write(s[:cut])
		r.next = string(s[cut:])
	}
	return b.String()
}

func (r *talk) message() list {
	id := fmt.Sprint("call_", r.Intn(1e6))
	file := []string{"/work/.env", "/work/README.md", "/work/main.go", ""}[r.Intn(4)]
	command := []string{"cat .env", "go test ./...", "op read op://a/b/c"}[r.Intn(3)]
	switch r.Intn(8) {
	case 0:
		return list{record{"info": record{"id": "msg_1", "role": "user"}, "parts": list{record{"type": "text", "text": r.text()}, record{"type": "text", "text": r.text(), "synthetic": true}}}}
	case 1:
		return list{record{"info": record{"id": "msg_2", "role": "assistant"}, "parts": list{record{"type": "reasoning", "text": r.text(), "metadata": record{"x": record{"signature": "c2ln"}}},
			record{"type": "tool", "tool": "bash", "callID": id, "state": record{"status": "completed", "input": record{"command": command, "note": r.text()}, "output": r.text(), "metadata": record{r.text(): r.text(), "exit": 0, "n": 8675309123456}}}}}}
	case 2:
		return list{record{"role": "assistant", "content": list{record{"type": "tool-call", "toolCallId": id, "toolName": "read_files", "input": record{"files": list{record{"path": file}}}}}},
			record{"role": "tool", "content": list{record{"type": "tool-result", "toolCallId": id, "toolName": "read_files", "output": list{record{"query": file, "result": r.text(), "success": true}}}}}}
	case 3:
		return list{record{"role": "assistant", "content": list{record{"type": "tool_use", "id": id, "name": "Read", "input": record{"file_path": file, "why": r.text()}}}},
			record{"role": "user", "content": list{record{"type": "tool_result", "tool_use_id": id, "content": r.text()}, record{"type": "text", "text": r.text()}}}}
	case 4:
		return list{record{"role": "assistant", "tool_calls": list{record{"id": id, "type": "function", "function": record{"name": "bash", "arguments": string(inJSON(r.t, record{"command": command}))}}}},
			record{"role": "tool", "tool_call_id": id, "content": r.text()}}
	case 5:
		return list{record{"role": "user", "content": list{record{"type": "image", "source": record{"type": "base64", "media_type": "image/png", "data": "iVBORw0KGgo" + in64(r.text())}}}}}
	}
	return list{record{"role": "user", "content": r.text()}, record{"role": "assistant", "content": r.text()}}
}

func (r *talk) request() record {
	messages := list{}
	for range 1 + r.Intn(10) {
		messages = append(messages, r.message()...)
	}
	return record{"model": "m", "max_tokens": 8192, "system": list{r.text(), r.text()}, "messages": messages}
}

// The result is that of one question for each text: the same bytes, the same
// finds at the same places, the same notes.
func TestFewQuestionsGiveTheSameAnswer(t *testing.T) {
	m := vaultMatcher(t)
	r := &talk{t: t, Rand: rand.New(rand.NewSource(3))}
	rounds := 200
	if testing.Short() {
		rounds = 50
	}
	texts, known, hidden := 0, 0, 0
	for i := range rounds {
		body := inJSON(t, r.request())
		if i%3 == 1 { // as some clients write it
			body = bytes.ReplaceAll(body, []byte("\u00e9"), []byte(`\u00e9`))
		}
		one := oneByOne(m)
		count := one.Known
		one.Known = func(text []byte) ([]byte, []match.Hit, bool) { texts++; return count(text) }
		want, wantErr := one.Body(body, "application/json")

		var asked atomic.Int64
		q := asking(m, &asked)
		q.joined = []int{100, 1000, maxQuestion}[i%3]
		clean, found, notes, err := q.clean(&scrub.Scrubber{IsMask: isOurs}, body, "")
		if fmt.Sprint(err) != fmt.Sprint(wantErr) {
			t.Fatalf("%v, want %v\n%s", err, wantErr, body)
		}
		if err != nil {
			continue
		}
		if !bytes.Equal(clean, want.Body) || !reflect.DeepEqual(found, want.Known) || !reflect.DeepEqual(notes, want.Hidden) {
			t.Fatalf("for\n%s\n%s\n%+v %+v\nand one by one\n%s\n%+v %+v", body, clean, found, notes, want.Body, want.Known, want.Hidden)
		}
		if want.Changed() == 0 && &clean[0] != &body[0] {
			t.Fatal("a body with nothing in it is not returned itself")
		}
		known, hidden = known+len(found), hidden+len(notes)
	}
	t.Logf("%d texts, %d originals, %d guesses", texts, known, hidden)
	if known < rounds || hidden < rounds/2 {
		t.Errorf("only %d originals and %d guesses in all of them", known, hidden)
	}
}

func TestHowManyQuestions(t *testing.T) {
	m := vaultMatcher(t)
	messages := list{}
	for i := range 3000 {
		messages = append(messages, record{"role": "user", "content": fmt.Sprintf("message %d with its own text, and %s", i, in64(fmt.Sprint("number ", i)))})
	}
	messages = append(messages, record{"role": "user", "content": "log in with " + inVault[0]})
	body := inJSON(t, record{"messages": messages})
	var asked atomic.Int64
	clean, found, _, err := asking(m, &asked).clean(&scrub.Scrubber{IsMask: isOurs}, body, "application/json; charset=utf-8")
	if err != nil || len(found) != 1 || bytes.Contains(clean, []byte(inVault[0])) || !bytes.Contains(clean, []byte(maskOf(0))) {
		t.Errorf("%v, %+v", err, found)
	}
	if n := asked.Load(); n != 2 { // all texts, and the body as it goes out
		t.Errorf("%d questions for %d texts", n, len(messages))
	}
	// A text that is there many times is asked about once.
	asked.Store(0)
	same := strings.Repeat("the same text again. ", 2000)
	if _, _, _, err := asking(m, &asked).clean(&scrub.Scrubber{IsMask: isOurs}, inJSON(t, record{"messages": list{same, same, same, same}}), ""); err != nil || asked.Load() != 2 {
		t.Errorf("%v, %d questions", err, asked.Load())
	}
}

// A vault that is locked, or not there, or that goes away in the middle. What
// it said before counts, it is not asked again, and what looks like a secret is
// hidden in any case.
func TestTheVaultDoesNotAnswer(t *testing.T) {
	m := vaultMatcher(t)
	r := &talk{t: t, Rand: rand.New(rand.NewSource(4))}
	for i := range 200 {
		body := inJSON(t, record{"messages": append(r.request()["messages"].(list), record{"role": "user", "content": "password=" + guessed + " and " + inVault[0]})})
		answers := int64(i % 5)
		var asked atomic.Int64
		q := asking(m, &asked)
		q.joined = 200
		vault := q.ask
		q.ask = func(text []byte) ([]byte, []match.Hit, error) {
			if asked.Load() >= answers {
				asked.Add(1)
				return nil, nil, errors.New("locked")
			}
			return vault(text)
		}
		clean, found, hidden, err := q.clean(&scrub.Scrubber{IsMask: isOurs}, body, "")
		without := &scrub.Scrubber{Known: func(text []byte) ([]byte, []match.Hit, bool) { return text, nil, true }, IsMask: isOurs}
		want, wantErr := without.Body(body, "application/json")
		if err != nil || wantErr != nil || !json.Valid(clean) || len(hidden) == 0 || bytes.Count(clean, []byte(guessed)) != bytes.Count(want.Body, []byte(guessed)) {
			t.Fatalf("%v, %+v\n%s\nwant %v\n%s", err, hidden, clean, wantErr, want.Body)
		}
		if n := asked.Load(); n > answers+maxOpen {
			t.Errorf("%d questions, and %d were answered", n, answers)
		}
		if answers == 0 && (len(found) > 0 || !bytes.Equal(clean, want.Body)) {
			t.Fatalf("%+v\n%s\nwant\n%s", found, clean, want.Body)
		}
	}
}

// A service that does not say where it found something, or says it wrong.
func TestAnswersWithoutPlaces(t *testing.T) {
	m := vaultMatcher(t)
	r := &talk{t: t, Rand: rand.New(rand.NewSource(5))}
	for i := range 40 {
		body := inJSON(t, r.request())
		var asked atomic.Int64
		q := asking(m, &asked)
		vault := q.ask
		q.ask = func(text []byte) ([]byte, []match.Hit, error) {
			masked, hits, err := vault(text)
			for k := range hits {
				if i%2 == 0 {
					hits[k].Start, hits[k].End = 0, 0
				} else {
					hits[k].End++
				}
			}
			return masked, hits, err
		}
		want, wantErr := oneByOne(m).Body(body, "application/json")
		clean, found, _, err := q.clean(&scrub.Scrubber{IsMask: isOurs}, body, "")
		if fmt.Sprint(err) != fmt.Sprint(wantErr) || err == nil && (!bytes.Equal(clean, want.Body) || len(found) != len(want.Known)) {
			t.Fatalf("%v\n%s\nwant %v\n%s", err, clean, wantErr, want.Body)
		}
	}
}

// Texts that the vault does not take in one question.
func TestTextsThatAreTooLong(t *testing.T) {
	m := vaultMatcher(t)
	filler := strings.Repeat("a line of a log, and nothing in it\n", 40) // 1400 bytes
	for what, c := range map[string]struct {
		body []byte
		kind string
		want error
	}{
		"nothing in it":              {inJSON(t, record{"messages": list{filler}}), "", nil},
		"an original at the start":   {inJSON(t, record{"messages": list{inVault[0] + filler}}), "", errLong},
		"an original at the end":     {inJSON(t, record{"messages": list{filler + in64(inVault[0])}}), "", errLong},
		"an original over a cut":     {inJSON(t, record{"messages": list{filler[:785] + inVault[0] + filler}}), "", errLong},
		"an original in a short one": {inJSON(t, record{"messages": list{filler, inVault[0], filler}}), "", nil},
		"a long text":                {[]byte(filler), "text/plain", nil},
		"a long text with one":       {[]byte(filler + inVault[0]), "text/plain", errLong},
		"half of one in each of two": {inJSON(t, list{filler + inVault[0][:9], inVault[0][9:] + filler}), "", nil},
	} {
		var asked atomic.Int64
		q := asking(m, &asked)
		q.joined, q.most, q.overlap = 400, 800, 300
		vault := q.ask
		q.ask = func(text []byte) ([]byte, []match.Hit, error) {
			if len(text) > 800 {
				t.Errorf("%s: a question of %d bytes", what, len(text))
			}
			return vault(text)
		}
		clean, _, _, err := q.clean(&scrub.Scrubber{IsMask: isOurs}, c.body, c.kind)
		if !errors.Is(err, c.want) || err == nil && bytes.Contains(clean, []byte(inVault[0])) {
			t.Errorf("%s: %v, want %v", what, err, c.want)
		}
	}
	// One that is found only in the body as it goes out: its quotation marks
	// are those of the document.
	var b match.Builder
	b.Add("id", maskOf(9), []byte(`FAKE","b":"across`))
	across := b.Build()
	defer across.Close()
	var asked atomic.Int64
	q := asking(across, &asked)
	q.joined, q.most, q.overlap = 400, 800, 300
	if _, _, _, err := q.clean(&scrub.Scrubber{IsMask: isOurs}, []byte(`{"a":"`+strings.ReplaceAll(filler, "\n", " ")+`FAKE","b":"across"}`), ""); !errors.Is(err, scrub.ErrAcross) {
		t.Errorf("%v, want %v", err, scrub.ErrAcross)
	}
}

// What an error says is about the request and never out of it.
func TestErrorsHoldNothingOfTheRequest(t *testing.T) {
	m := vaultMatcher(t)
	packed := func(name, text string) []byte {
		var b bytes.Buffer
		w := zip.NewWriter(&b)
		out, _ := w.Create(name)
		out.Write([]byte(text))
		w.Close()
		return b.Bytes()
	}
	in := func(data []byte) []byte {
		return inJSON(t, record{"messages": list{record{"info": record{"role": "user"}, "parts": list{record{"type": "file", "mime": "application/zip", "filename": "harbor.zip", "url": "data:application/zip;base64," + base64.StdEncoding.EncodeToString(data)}}}}})
	}
	broken := packed("harbor.txt", strings.Repeat("harbor lantern ", 50))
	copy(broken[45:], "\xff\xff\xff\xff\xff\xff\xff\xff")
	for what, c := range map[string]struct {
		body []byte
		kind string
		want string
	}{
		"no JSON":                 {[]byte(`{"messages": "harbor ` + inVault[0] + `"`), "", "not valid JSON"},
		"an archive with one":     {in(packed("harbor.txt", "lantern "+inVault[0])), "", "an original of the vault"},
		"an archive with a guess": {in(packed("harbor.env", "DB_PASSWORD="+guessed)), "", "looks like a secret"},
		"a broken archive":        {in(broken), "", ""},
		"no form":                 {[]byte("harbor " + inVault[0]), "multipart/form-data; boundary=lantern", "form with files"},
	} {
		var asked atomic.Int64
		clean, found, hidden, err := asking(m, &asked).clean(&scrub.Scrubber{IsMask: isOurs}, c.body, c.kind)
		if c.want == "" && err == nil {
			continue
		}
		if err == nil || !strings.Contains(err.Error(), c.want) || clean != nil || found != nil || hidden != nil {
			t.Errorf("%s: %v, want one with %q", what, err, c.want)
			continue
		}
		for _, word := range append([]string{"harbor", "lantern", guessed}, inVault...) {
			if strings.Contains(err.Error(), word) {
				t.Errorf("%s: the error holds %q", what, word)
			}
		}
	}
}

// ownHome gives this test a folder of its own for the vault.
// OpenCode 1.19.6 and Kilo Code 7.11.3 look for such words in the answer to a
// request, whoever wrote it. They shorten the conversation then, or send the
// same again, and the user never reads why claimtag stopped it.
var limits = regexp.MustCompile(`(?i)prompt (is )?too long|too large|input is too long|exceeds|exceeded|too many (tokens|requests)|token limit|` +
	`context (window|size|length)|maximum (prompt|context)|reduce the length|than the (model|context)|rate.?limit|overloaded|unavailable|` +
	`(internal|server|network|connection)[-_ ]error|resource.exhausted|time(d )?.?out\b|(try|retry) (again|your)|at capacity|terminated|content policy`)

func TestARefusalIsNoLimitOfTheService(t *testing.T) {
	texts := []string{errLong.Error(), string(hook.Oversize("opencode", []byte(`{"event":"request","body":`), hook.Hint{}, noVault{}).Stdout),
		(&scrub.InFile{What: "the original of X"}).Error(), scrub.ErrLocked.Error(), scrub.ErrNotJSON.Error(), scrub.ErrAcross.Error(), scrub.ErrTooMany.Error()}
	for _, name := range []string{"core.js", "opencode.js"} {
		raw, err := pluginParts.ReadFile("pluginfiles/" + name)
		if err != nil {
			t.Fatal(err)
		}
		for _, quoted := range regexp.MustCompile("['`][^'`\n]*['`]").FindAllString(string(raw), -1) {
			texts = append(texts, quoted)
		}
	}
	for _, text := range texts {
		if found := limits.FindString(text); found != "" || text == "" {
			t.Errorf("%q in %q", found, text)
		}
	}
}

func ownHome(t testing.TB) paths.Paths {
	home, err := os.MkdirTemp("", "ctc") // short, for the path of a socket
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(home) })
	t.Setenv("CLAIMTAG_HOME", home)
	return paths.Resolve()
}

// service runs the vault there, in this process and behind its socket.
func service(t testing.TB, p paths.Paths) (tell func(*ipc.Request) *ipc.Response) {
	srv, err := daemon.New(daemon.Config{Paths: p, AllowAgentCallers: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { srv.Close() })
	if err := srv.Listen(); err != nil {
		t.Fatal(err)
	}
	go srv.Serve()
	tell = func(req *ipc.Request) *ipc.Response {
		t.Helper()
		resp, err := ipc.Call(p.Socket, req)
		if err != nil || !resp.OK {
			t.Fatalf("%s: %v %+v", req.Op, err, resp)
		}
		return resp
	}
	tell(&ipc.Request{Op: ipc.OpInit, Passphrase: []byte("a passphrase for a test")})
	return tell
}

// With the real service, over its socket.
func TestCleanerAsksTheVault(t *testing.T) {
	p := ownHome(t)
	const words = "harbor lantern nutmeg" // nothing that anybody would guess
	body := inJSON(t, record{"system": "You are a tool.", "messages": list{
		record{"info": record{"role": "user"}, "parts": list{record{"type": "text", "text": "the word is " + words + "."}, record{"type": "text", "text": "and password=" + guessed}}},
		record{"info": record{"role": "assistant"}, "parts": list{record{"type": "tool", "tool": "read", "callID": "c", "state": record{"status": "completed", "input": record{"filePath": "/work/.env"}, "output": "1: DB_PASSWORD=supersecret"}}}}}})
	clean := cleaner(&vaultClient{agent: "opencode", event: "request"}, hook.Policy{})

	// Nobody is there.
	out, found, hidden, err := clean(body, "")
	if err != nil || len(found) != 0 || len(hidden) != 2 || !bytes.Contains(out, []byte(words)) || bytes.Contains(out, []byte(guessed)) {
		t.Errorf("without the vault: %v, %+v, %+v\n%s", err, found, hidden, out)
	}

	tell := service(t, p)
	mask := tell(&ipc.Request{Op: ipc.OpAdd, Name: "API_KEY", Value: []byte(words)}).Secret.Mask

	out, found, hidden, err = clean(body, "application/json")
	if err != nil || len(found) != 1 || found[0].Mask != mask || len(hidden) != 2 || !bytes.Contains(out, []byte("the word is "+mask+".")) || bytes.Contains(out, []byte("supersecret")) {
		t.Errorf("%v, %+v, %+v\n%s", err, found, hidden, out)
	}
	nothing := []byte(`{"messages":[{"role":"user","content":"how are you?"}]}`)
	if out, found, hidden, err := clean(nothing, ""); err != nil || &out[0] != &nothing[0] || found != nil || hidden != nil {
		t.Errorf("%v, %+v, %+v\n%s", err, found, hidden, out)
	}
	if _, _, _, err := clean([]byte(`{"a":`), ""); !errors.Is(err, scrub.ErrNotJSON) {
		t.Errorf("%v", err)
	}

	// The log has one line for each question, and no original.
	log, err := os.ReadFile(p.Audit)
	if err != nil {
		t.Fatal(err)
	}
	if n := bytes.Count(log, []byte(`"`+ipc.OpMaskText+`"`)); n != 4 || bytes.Contains(log, []byte("harbor")) || !bytes.Contains(log, []byte("opencode")) {
		t.Errorf("%d questions in the log:\n%s", n, log)
	}

	tell(&ipc.Request{Op: ipc.OpLock})
	if out, found, hidden, err := clean(body, ""); err != nil || len(found) != 0 || len(hidden) != 2 || bytes.Contains(out, []byte(guessed)) {
		t.Errorf("with a locked vault: %v, %+v, %+v\n%s", err, found, hidden, out)
	}
}

// The vault says that it is locked, too, when it changed while a question
// waited. Everything after that would go out as if there were no vault.
func TestAVaultThatChangesIsAskedAgain(t *testing.T) {
	for _, c := range []struct {
		what    string
		answers []string // codes; "" is an answer, "-" is no connection
		asked   int
		ok      bool
	}{
		{"an answer", []string{""}, 1, true},
		{"changed once", []string{ipc.CodeLocked, ""}, 2, true},
		{"changed twice", []string{ipc.CodeLocked, ipc.CodeLocked, ""}, 3, true},
		{"locked", []string{ipc.CodeLocked, ipc.CodeLocked, ipc.CodeLocked, ""}, 3, false},
		{"no vault yet", []string{ipc.CodeNotInitialized, ""}, 1, false},
		{"not running", []string{"-", ""}, 1, false},
	} {
		asked := 0
		text, hits, err := maskedBy(func() (*ipc.Response, error) {
			code := c.answers[asked]
			asked++
			switch code {
			case "":
				return &ipc.Response{OK: true, Text: []byte("masked"), Hits: []match.Hit{{ID: "1"}}}, nil
			case "-":
				return nil, errors.New("connection refused")
			}
			return &ipc.Response{Code: code}, nil
		})
		if asked != c.asked || (err == nil) != c.ok || c.ok && (string(text) != "masked" || len(hits) != 1) {
			t.Errorf("%s: asked %d times, %q, %v, %v", c.what, asked, text, hits, err)
		}
	}
}

// BenchmarkCleaner is one request of OpenCode with 2 MB of source code that it
// has read, 20 secrets in the vault, and two of them in the conversation.
func BenchmarkCleaner(b *testing.B) {
	tell := service(b, ownHome(b))
	for i := range 20 {
		tell(&ipc.Request{Op: ipc.OpAdd, Name: fmt.Sprint("KEY_", i), Value: fmt.Appendf(nil, "FAKE-original-%04d-Zq8Lm2Xw9Tn4", i)})
	}
	files, _ := filepath.Glob("../../*/*/*.go")
	messages, size := list{}, 0
	for i := 0; size < 2_000_000; i++ {
		if i == len(files) {
			b.Fatalf("only %d bytes of source code", size)
		}
		source, err := os.ReadFile(files[i])
		if err != nil {
			b.Fatal(err)
		}
		var output strings.Builder
		for n, line := range strings.Split(string(source[:min(len(source), 12_000)]), "\n") {
			fmt.Fprintf(&output, "%d: %s\n", n+1, line)
		}
		if i%50 == 7 {
			fmt.Fprintf(&output, "key: FAKE-original-%04d-Zq8Lm2Xw9Tn4\n", i%20)
		}
		messages = append(messages,
			record{"info": record{"role": "user"}, "parts": list{record{"type": "text", "text": fmt.Sprintf("Look at file %d, and say what is wrong with it.", i)}}},
			record{"info": record{"role": "assistant"}, "parts": list{record{"type": "tool", "tool": "read", "callID": fmt.Sprint("call_", i), "state": record{
				"status": "completed", "input": record{"filePath": files[i]}, "output": output.String()}}}})
		size += output.Len()
	}
	body := inJSON(b, record{"messages": messages, "system": "You are a coding tool."})
	clean := cleaner(&vaultClient{agent: "opencode", event: "request"}, hook.Policy{})
	b.SetBytes(int64(len(body)))
	for b.Loop() {
		if _, found, _, err := clean(body, ""); err != nil || len(found) == 0 {
			b.Fatal(found, err)
		}
	}
}
