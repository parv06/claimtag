// Package lsp is claimtag for editors: a server of the Language Server Protocol
// (version 3.17) on standard input and output. It marks the originals of the
// vault and what looks like a secret in the files that are open, says what a
// mask stands for, and offers to put a mask in an original's place.
// docs/EDITORS.md says how an editor starts it.
//
// Nothing that it says to the editor holds an original: a message names a
// secret, and an edit brings a mask. It writes no log.
package lsp

import (
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"runtime"
	"strings"
	"sync"
	"time"

	"claimtag/internal/ipc"
	"claimtag/internal/vault"
)

// Options are what the server is started with.
type Options struct {
	// Ask puts a question to the vault's service.
	Ask     func(*ipc.Request) (*ipc.Response, error)
	Version string
	// KnownOnly leaves alone what the vault does not know. Personal looks for
	// the numbers of people, too: payment cards, bank accounts.
	KnownOnly, Personal bool
	// MaskOnSave puts the masks in the place of the originals each time a
	// file is saved, in an editor that asks the server before it writes.
	MaskOnSave bool
	// Rest is how long a text has to stay as it is before it is looked at.
	Rest time.Duration
}

// maxText is the longest text that is looked at. The vault takes no more in
// one message.
const maxText = 8 << 20

// ErrNoShutdown says that the editor ended the server without asking it to
// shut down first. The protocol wants another exit status then.
var ErrNoShutdown = errors.New("the editor ended the server without a shutdown")

// Codes for a request that is not answered.
const (
	codeInvalidRequest = -32600
	codeNoMethod       = -32601
	codeInvalidParams  = -32602
	codeNotInitialized = -32002
)

// Kinds of messages that are shown to the user.
const (
	showWarning = 2
	showInfo    = 3
)

type server struct {
	opt Options

	out *outbox

	// looking is held while a text is looked at: one at a time is enough.
	looking sync.Mutex

	mu      sync.Mutex // guards what follows
	docs    map[string]*document
	secrets []vault.Meta      // names and masks, no original
	listed  time.Time         // when the vault gave them
	said    string            // the state of the vault that the user was told last
	heard   int               // how often the vault was asked for its state alone
	asked   int               // requests of the server's own
	waiting map[string]string // those without an answer yet, with the secret they are about

	client clientCan
	stage  int // 0 before initialize, 1 after it, 2 after shutdown
}

// document is one open file.
type document struct {
	uri     string
	version int
	text    string
	lines   *lines
	turn    int         // grows with every change, and when the same text is to be looked at again
	seen    int         // the turn that finds belong to
	finds   []find      // in the order of their places
	missed  bool        // the vault did not look through this text
	timer   *time.Timer // runs until the text has rested
}

// clientCan is what the editor said that it can do.
type clientCan struct {
	utf8      bool // it counts characters in bytes
	versions  bool // it takes the version of a text along with its marks
	versioned bool // it takes edits that name the version they are for
	applies   bool // it makes edits that the server asks for
	fixes     bool // it takes a fix with its edit in it
	markdown  bool // it shows Markdown when the pointer rests on something
	status    bool // it is a plugin of claimtag's own, and shows how the vault is
}

type message struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"` // of an answer
}

type responseError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Serve answers one editor until it ends the conversation.
func Serve(in io.Reader, out io.Writer, opt Options) error {
	s := &server{opt: opt, out: newOutbox(out), docs: map[string]*document{}, waiting: map[string]string{}}
	defer s.stop()
	r := newReader(in)
	for {
		body, err := r.next()
		var large *tooLarge
		switch {
		case errors.As(err, &large):
			// What it was cannot be said. If it was a change, the text here is
			// no longer the one in the editor: forget it all, and take marks
			// away that may stand in the wrong place.
			s.forget()
			continue
		case errors.Is(err, io.EOF):
			return nil // the editor is gone
		case err != nil:
			return err
		}
		var m message
		if json.Unmarshal(body, &m) != nil {
			s.reply(nil, nil, &responseError{codeInvalidRequest, "this is not a message of the protocol"})
			continue
		}
		if m.Method == "exit" {
			if s.stage != 2 {
				return ErrNoShutdown
			}
			return nil
		}
		s.handle(&m)
	}
}

// handle answers one message. Only this goroutine reads messages.
func (s *server) handle(m *message) {
	request := len(m.ID) > 0 && string(m.ID) != "null"
	switch {
	case m.Method == "":
		s.answered(m)
		return
	case s.stage == 0 && m.Method != "initialize":
		if request {
			s.reply(m.ID, nil, &responseError{codeNotInitialized, "the server was not initialized"})
		}
		return
	case s.stage == 2:
		if request {
			s.reply(m.ID, nil, &responseError{codeInvalidRequest, "the server was shut down"})
		}
		return
	}
	switch m.Method {
	case "initialize":
		if s.stage != 0 {
			s.reply(m.ID, nil, &responseError{codeInvalidRequest, "the server is initialized already"})
			return
		}
		s.reply(m.ID, s.initialize(m.Params), nil)
		s.stage = 1
	case "shutdown":
		s.stage = 2
		s.forget()
		s.reply(m.ID, nil, nil)
	case "textDocument/didOpen":
		var p struct {
			TextDocument struct {
				URI     string `json:"uri"`
				Version int    `json:"version"`
				Text    string `json:"text"`
			} `json:"textDocument"`
		}
		if json.Unmarshal(m.Params, &p) == nil {
			s.open(p.TextDocument.URI, p.TextDocument.Version, p.TextDocument.Text)
		}
	case "textDocument/didChange":
		var p struct {
			TextDocument   docID    `json:"textDocument"`
			ContentChanges []change `json:"contentChanges"`
		}
		if json.Unmarshal(m.Params, &p) == nil {
			s.change(p.TextDocument.URI, p.TextDocument.Version, p.ContentChanges)
		}
	case "textDocument/didSave":
		// The vault may have been opened since the text was looked at.
		var p struct {
			TextDocument docID `json:"textDocument"`
		}
		if json.Unmarshal(m.Params, &p) == nil {
			s.again(p.TextDocument.URI)
		}
	case "textDocument/willSaveWaitUntil":
		var p struct {
			TextDocument docID `json:"textDocument"`
		}
		json.Unmarshal(m.Params, &p)
		s.reply(m.ID, s.onSave(p.TextDocument.URI), nil)
	case "textDocument/didClose":
		var p struct {
			TextDocument docID `json:"textDocument"`
		}
		if json.Unmarshal(m.Params, &p) == nil {
			s.close(p.TextDocument.URI)
		}
	case "textDocument/hover":
		var p struct {
			TextDocument docID `json:"textDocument"`
			Position     place `json:"position"`
		}
		if json.Unmarshal(m.Params, &p) != nil {
			s.reply(m.ID, nil, &responseError{codeInvalidParams, "no position"})
			return
		}
		s.reply(m.ID, s.hover(p.TextDocument.URI, p.Position), nil)
	case "textDocument/codeAction":
		var p struct {
			TextDocument docID `json:"textDocument"`
			Range        span  `json:"range"`
			Context      struct {
				Only []string `json:"only"`
			} `json:"context"`
		}
		if json.Unmarshal(m.Params, &p) != nil {
			s.reply(m.ID, nil, &responseError{codeInvalidParams, "no range"})
			return
		}
		s.reply(m.ID, s.actions(p.TextDocument.URI, p.Range, p.Context.Only), nil)
	case statusMethod:
		s.reply(m.ID, s.status(), nil)
	case "workspace/executeCommand":
		var p struct {
			Command   string            `json:"command"`
			Arguments []json.RawMessage `json:"arguments"`
		}
		if json.Unmarshal(m.Params, &p) != nil || p.Command != storeCommand || len(p.Arguments) != 1 {
			s.reply(m.ID, nil, &responseError{codeInvalidParams, "claimtag has no such command"})
			return
		}
		s.reply(m.ID, nil, nil)
		s.store(p.Arguments[0])
	default:
		if request {
			s.reply(m.ID, nil, &responseError{codeNoMethod, "claimtag does not know the method"})
		}
	}
}

type docID struct {
	URI     string `json:"uri"`
	Version int    `json:"version"`
}

// place and span are a position and a range of the protocol.
type place struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

type span struct {
	Start place `json:"start"`
	End   place `json:"end"`
}

type change struct {
	Range *span  `json:"range"`
	Text  string `json:"text"`
}

func (s *server) initialize(params json.RawMessage) any {
	var p struct {
		Options struct {
			ShowsStatus bool `json:"showsStatus"`
		} `json:"initializationOptions"`
		Capabilities struct {
			General struct {
				PositionEncodings []string `json:"positionEncodings"`
			} `json:"general"`
			Workspace struct {
				ApplyEdit     bool `json:"applyEdit"`
				WorkspaceEdit struct {
					DocumentChanges bool `json:"documentChanges"`
				} `json:"workspaceEdit"`
			} `json:"workspace"`
			TextDocument struct {
				PublishDiagnostics struct {
					VersionSupport bool `json:"versionSupport"`
				} `json:"publishDiagnostics"`
				CodeAction struct {
					LiteralSupport *json.RawMessage `json:"codeActionLiteralSupport"`
				} `json:"codeAction"`
				Hover struct {
					ContentFormat []string `json:"contentFormat"`
				} `json:"hover"`
			} `json:"textDocument"`
		} `json:"capabilities"`
	}
	json.Unmarshal(params, &p)
	c := &s.client
	c.status = p.Options.ShowsStatus
	c.versions = p.Capabilities.TextDocument.PublishDiagnostics.VersionSupport
	c.versioned = p.Capabilities.Workspace.WorkspaceEdit.DocumentChanges
	c.applies = p.Capabilities.Workspace.ApplyEdit
	c.fixes = p.Capabilities.TextDocument.CodeAction.LiteralSupport != nil
	if f := p.Capabilities.TextDocument.Hover.ContentFormat; len(f) > 0 {
		c.markdown = f[0] == "markdown"
	}
	encoding := "utf-16" // what every editor can do
	for _, e := range p.Capabilities.General.PositionEncodings {
		if e == "utf-8" {
			encoding, c.utf8 = e, true
		}
	}
	can := map[string]any{
		"positionEncoding": encoding,
		"textDocumentSync": map[string]any{"openClose": true, "change": 1, "save": true, "willSaveWaitUntil": s.opt.MaskOnSave},
		"hoverProvider":    true,
	}
	if c.fixes {
		can["codeActionProvider"] = map[string]any{"codeActionKinds": []string{quickFix, fixAll}}
		if c.applies {
			can["executeCommandProvider"] = map[string]any{"commands": []string{storeCommand}}
		}
	}
	return map[string]any{"capabilities": can, "serverInfo": map[string]any{"name": "claimtag", "version": s.opt.Version}}
}

// open takes a text in, or in the place of the one there was.
func (s *server) open(uri string, version int, text string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.docs[uri]
	if d == nil {
		d = &document{uri: uri, seen: -1}
		s.docs[uri] = d
	}
	s.put(d, version, text)
}

func (s *server) change(uri string, version int, changes []change) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.docs[uri]
	if d == nil {
		return
	}
	text, at := d.text, d.lines
	for _, c := range changes {
		if c.Range == nil {
			text, at = c.Text, nil
			continue
		}
		// Not what the server asked for, and right all the same.
		if at == nil {
			at = newLines(text, s.client.utf8)
		}
		from, to := at.offset(c.Range.Start.Line, c.Range.Start.Character), at.offset(c.Range.End.Line, c.Range.End.Character)
		text, at = text[:from]+c.Text+text[max(from, to):], nil
	}
	s.put(d, version, text)
}

// put gives a document its new text, which is looked at when it has rested.
// The caller holds s.mu.
func (s *server) put(d *document, version int, text string) {
	d.version, d.text, d.lines = version, text, newLines(text, s.client.utf8)
	d.turn++
	s.later(d, s.opt.Rest)
}

// later has a document looked at after a while. The caller holds s.mu.
func (s *server) later(d *document, after time.Duration) {
	if d.timer != nil {
		d.timer.Stop()
	}
	d.timer = time.AfterFunc(after, func() { s.look(d) })
}

// again has a text looked at once more although it did not change.
func (s *server) again(uri string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d := s.docs[uri]; d != nil {
		d.turn++
		s.later(d, 0)
	}
}

func (s *server) close(uri string) {
	s.mu.Lock()
	d := s.docs[uri]
	delete(s.docs, uri)
	if d != nil && d.timer != nil {
		d.timer.Stop()
	}
	s.mu.Unlock()
	if d != nil {
		s.publish(uri, nil, []diagnostic{})
	}
}

// forget closes every document.
func (s *server) forget() {
	s.mu.Lock()
	var all []string
	for uri := range s.docs {
		all = append(all, uri)
	}
	s.mu.Unlock()
	for _, uri := range all {
		s.close(uri)
	}
}

// stop ends the timers, so that nothing is written after Serve has returned.
func (s *server) stop() {
	s.mu.Lock()
	for _, d := range s.docs {
		if d.timer != nil {
			d.timer.Stop()
		}
	}
	s.docs = map[string]*document{}
	s.mu.Unlock()
	s.out.end()
}

func (s *server) send(v map[string]any) {
	v["jsonrpc"] = "2.0"
	if body, err := json.Marshal(v); err == nil {
		s.out.add(frame(body))
	}
}

func (s *server) reply(id json.RawMessage, result any, failed *responseError) {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	if failed != nil {
		s.send(map[string]any{"id": id, "error": failed})
		return
	}
	s.send(map[string]any{"id": id, "result": result})
}

func (s *server) notify(method string, params any) {
	s.send(map[string]any{"method": method, "params": params})
}

func (s *server) show(kind int, text string) {
	s.notify("window/showMessage", map[string]any{"type": kind, "message": "claimtag: " + text})
}

func (s *server) publish(uri string, version *int, marks []diagnostic) {
	params := map[string]any{"uri": uri, "diagnostics": marks}
	if version != nil && s.client.versions {
		params["version"] = *version
	}
	s.notify("textDocument/publishDiagnostics", params)
}

// pathOf is the path of a file that an editor names by its address. A text that
// is in no file yet, or in one on another machine, has a path that does not
// begin at the root: its name counts, and no folder here is looked into.
func pathOf(uri string) string {
	// Not url.Parse: that refuses the host names VS Code gives other machines
	// (vscode-remote://ssh-remote%2Bbox/home).
	scheme, rest, _ := strings.Cut(uri, ":")
	if i := strings.IndexAny(rest, "?#"); i >= 0 {
		rest = rest[:i]
	}
	host := ""
	if after, ok := strings.CutPrefix(rest, "//"); ok {
		i := strings.IndexByte(after+"/", '/')
		host, rest = after[:i], after[i:]
	}
	path, err := url.PathUnescape(rest)
	switch {
	case err != nil:
		return ""
	case scheme != "file":
		return strings.TrimLeft(path, "/\\")
	}
	if runtime.GOOS == "windows" {
		path = strings.TrimPrefix(path, "/") // /c:/Users
		if host != "" {
			path = "//" + host + "/" + path
		}
	}
	return path
}
