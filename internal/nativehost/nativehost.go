// Package nativehost is the bridge between the browser extension and the
// vault service. Chrome starts it and talks to it over standard input and
// output with Chrome's native-messaging framing: a 4-byte length in the
// machine's byte order, then one JSON message.
//
// The bridge can ask the vault what to mask in a text, which of some values
// are masks, and what its state is. It has no way to ask for an original.
package nativehost

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"

	"claimtag/internal/audit"
	"claimtag/internal/edits"
	"claimtag/internal/ipc"
	"claimtag/internal/match"
)

// MaxIn bounds one message from the browser: it is the browser's own limit.
// MaxOut is its limit for a message to the browser. MaxText bounds one text.
const (
	MaxIn     = 64 << 20
	MaxOut    = 1 << 20
	MaxText   = 8 << 20
	maxValues = 1000
)

// Request is one message from the extension.
type Request struct {
	ID     int      `json:"id"`
	Op     string   `json:"op"`     // "status", "mask" or "masks"
	Text   string   `json:"text"`   // mask
	Values []string `json:"values"` // masks
	Site   string   `json:"site"`   // host name of the page, for the log; a claim
	How    string   `json:"how"`    // "paste", "type", "drop" or "send"; a claim
}

// Response is one message to the extension. The text is not sent back: the
// extension has it, and is told what to put where.
type Response struct {
	ID      int          `json:"id"`
	OK      bool         `json:"ok"`
	Code    string       `json:"code,omitempty"` // "not-running", "locked", "too-large", "failed", "bad-request"
	Running bool         `json:"running"`
	Locked  bool         `json:"locked"`
	Secrets int          `json:"secrets"`
	Version string       `json:"version,omitempty"`
	Edits   []edits.Edit `json:"edits,omitempty"` // mask: in the order of their places, counted in UTF-16 code units
	Masks   []bool       `json:"masks,omitempty"` // masks: for each value, whether the vault made it as a mask
}

// Caller sends one request to the vault service.
type Caller func(*ipc.Request) (*ipc.Response, error)

// ReadMessage reads one framed message.
func ReadMessage(r io.Reader) ([]byte, error) {
	var head [4]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		return nil, err
	}
	n := binary.NativeEndian.Uint32(head[:])
	if n > MaxIn {
		return nil, errors.New("message too large")
	}
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		return nil, err
	}
	return buf, nil
}

// WriteMessage writes one framed message.
func WriteMessage(w io.Writer, v any) error {
	body, err := json.Marshal(v)
	if err != nil {
		return err
	}
	var head [4]byte
	binary.NativeEndian.PutUint32(head[:], uint32(len(body)))
	if _, err := w.Write(append(head[:], body...)); err != nil {
		return err
	}
	return nil
}

// Serve answers the extension until the browser closes the pipe.
func Serve(in io.Reader, out io.Writer, call Caller, extension string) error {
	b := &bridge{call: call, extension: extension}
	for {
		raw, err := ReadMessage(in)
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		var req Request
		if err := json.Unmarshal(raw, &req); err != nil {
			WriteMessage(out, Response{Code: "bad-request"})
			continue
		}
		if err := WriteMessage(out, b.handle(&req)); err != nil {
			return err
		}
	}
}

// bridge is one connection to the browser. It lives as long as the browser
// keeps it, which can be days.
type bridge struct {
	call      Caller
	extension string
	names     map[string]string // of secrets, by their id
	masks     map[string]bool
}

func (b *bridge) claim(req *Request) *audit.Claimed {
	event := strings.TrimSpace(req.How + " on " + req.Site)
	if req.Site == "" {
		event = req.How
	}
	return &audit.Claimed{Agent: "browser-extension " + b.extension, Event: event}
}

// list reads the names and masks in the vault again: secrets come and go
// while the bridge runs.
func (b *bridge) list(req *Request) {
	b.names, b.masks = map[string]string{}, map[string]bool{}
	list, err := b.call(&ipc.Request{Op: ipc.OpList, Claimed: b.claim(req)})
	if err != nil || !list.OK {
		return
	}
	for _, s := range list.Secrets {
		b.names[s.ID] = s.Name
		for _, mask := range []string{s.Mask, s.ShapeMask} {
			if mask != "" {
				b.masks[mask] = true
			}
		}
	}
}

func (b *bridge) handle(req *Request) Response {
	resp := Response{ID: req.ID}
	st, err := b.call(&ipc.Request{Op: ipc.OpStatus, Claimed: b.claim(req)})
	if err != nil || !st.OK || st.Status == nil {
		resp.Code = "not-running"
		return resp
	}
	resp.Running, resp.Version = true, st.Status.Version
	resp.Locked = st.Status.Locked || !st.Status.Initialized
	resp.Secrets = st.Status.Secrets

	switch req.Op {
	case "status":
		resp.OK = true
	case "mask", "masks":
		switch {
		case resp.Locked:
			resp.Code = "locked"
		case req.Op == "masks":
			resp.Masks, resp.OK = b.areMasks(req), true
		case len(req.Text) > MaxText:
			resp.Code = "too-large"
		default:
			resp.Edits, resp.Code = b.mask(req)
			resp.OK = resp.Code == ""
			resp.Locked = resp.Code == "locked"
		}
	default:
		resp.Code = "bad-request"
	}
	return resp
}

// mask says what to put where, or why that cannot be said.
func (b *bridge) mask(req *Request) ([]edits.Edit, string) {
	m, err := b.call(&ipc.Request{Op: ipc.OpMaskText, Text: []byte(req.Text), Claimed: b.claim(req)})
	switch {
	case err != nil:
		return nil, "failed"
	case !m.OK && (m.Code == ipc.CodeLocked || m.Code == ipc.CodeNotInitialized):
		return nil, "locked" // since the status was asked for
	case !m.OK:
		return nil, "failed"
	}
	if slices.ContainsFunc(m.Hits, func(h match.Hit) bool { return b.names[h.ID] == "" }) {
		b.list(req)
	}
	var list []edits.Edit
	for _, h := range m.Hits {
		name := b.names[h.ID]
		if name == "" {
			name = "a secret"
		}
		if n := len(list); n > 0 && list[n-1].Start == h.Start {
			// Two secrets that share characters: both masks stand there.
			list[n-1].With += h.Mask
			list[n-1].Name += " and " + name
			continue
		}
		list = append(list, edits.Edit{Start: h.Start, End: h.End, With: h.Mask, Name: name})
	}
	edits.ToUTF16(req.Text, list)
	// The browser takes no message over 1 MB. A text with that many secrets
	// in it goes as a whole.
	if raw, err := json.Marshal(list); err != nil || len(raw) > MaxOut-4096 {
		all := edits.Edit{Start: 0, End: len(req.Text), With: "[hidden by claimtag: a list of many secrets (1)]", Name: "a list of many secrets"}
		list = []edits.Edit{all}
		edits.ToUTF16(req.Text, list)
	}
	return list, ""
}

// areMasks says for each value whether the vault made it as a mask. A mask
// can have the shape of a key, and is none.
func (b *bridge) areMasks(req *Request) []bool {
	out := make([]bool, min(len(req.Values), maxValues))
	fresh := false
	for i := range out {
		if !b.masks[req.Values[i]] && !fresh {
			b.list(req)
			fresh = true
		}
		out[i] = b.masks[req.Values[i]]
	}
	return out
}

// FirefoxID is the fixed id of the Firefox build of the extension.
const FirefoxID = "claimtag@claimtag.local"

// Manifest is the file that tells a Chromium browser where the bridge is and
// which extension may start it.
func Manifest(hostPath string, extensionIDs []string) ([]byte, error) {
	var origins []string
	for _, id := range extensionIDs {
		if !ValidExtensionID(id) {
			return nil, errors.New("an extension id is 32 letters from a to p")
		}
		origins = append(origins, "chrome-extension://"+id+"/")
	}
	if len(origins) == 0 {
		return nil, errors.New("at least one extension id is needed")
	}
	return manifest(hostPath, "allowed_origins", origins)
}

// FirefoxManifest is the same file in the form Firefox reads.
func FirefoxManifest(hostPath string) ([]byte, error) {
	return manifest(hostPath, "allowed_extensions", []string{FirefoxID})
}

func manifest(hostPath, allowKey string, allowed []string) ([]byte, error) {
	out, err := json.MarshalIndent(map[string]any{
		"name":        HostName,
		"description": "claimtag: lets the claimtag extension ask the local vault to mask text",
		"path":        hostPath,
		"type":        "stdio",
		allowKey:      allowed,
	}, "", "  ")
	return append(out, '\n'), err
}

// StartedBy works out which extension started the bridge from the arguments
// the browser passes. Chromium passes the extension's origin; Firefox passes
// the path of the manifest and then the extension's id.
func StartedBy(args []string) (string, bool) {
	if len(args) >= 1 {
		if id, ok := ExtensionFromOrigin(args[0]); ok {
			return id, true
		}
	}
	if len(args) >= 2 && args[1] == FirefoxID {
		return FirefoxID, true
	}
	return "", false
}

// HostName is the name the extension asks Chrome for.
const HostName = "io.claimtag.host"

// ValidExtensionID reports whether id has the form of a Chrome extension id.
func ValidExtensionID(id string) bool {
	if len(id) != 32 {
		return false
	}
	for _, c := range id {
		if c < 'a' || c > 'p' {
			return false
		}
	}
	return true
}

// ExtensionFromOrigin takes the id out of the origin Chrome passes to the
// bridge as its first argument: chrome-extension://<id>/
func ExtensionFromOrigin(origin string) (string, bool) {
	id, ok := strings.CutPrefix(origin, "chrome-extension://")
	id = strings.TrimSuffix(id, "/")
	return id, ok && ValidExtensionID(id)
}
