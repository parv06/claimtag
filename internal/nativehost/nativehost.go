// Package nativehost is the bridge between the browser extension and the
// vault service. Chrome starts it and talks to it over standard input and
// output with Chrome's native-messaging framing: a 4-byte length in the
// machine's byte order, then one JSON message.
//
// The bridge can ask the vault to mask text and to report its state. It has
// no way to ask for an original.
package nativehost

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"io"
	"strings"

	"claimtag/internal/audit"
	"claimtag/internal/ipc"
)

// MaxIn bounds one message from the browser. MaxOut is Chrome's own limit
// for a message to the browser.
const (
	MaxIn  = 8 << 20
	MaxOut = 1 << 20
)

// Request is one message from the extension.
type Request struct {
	ID   int    `json:"id"`
	Op   string `json:"op"`   // "status" or "mask"
	Text string `json:"text"` // mask
	Site string `json:"site"` // host name of the page, for the log; a claim
	How  string `json:"how"`  // "paste", "type", "drop" or "send"; a claim
}

// Found names a secret that was replaced.
type Found struct {
	Name string `json:"name"`
	Mask string `json:"mask"`
}

// Response is one message to the extension.
type Response struct {
	ID      int     `json:"id"`
	OK      bool    `json:"ok"`
	Code    string  `json:"code,omitempty"` // "not-running", "locked", "too-large", "bad-request"
	Running bool    `json:"running"`
	Locked  bool    `json:"locked"`
	Secrets int     `json:"secrets"`
	Text    string  `json:"text,omitempty"`
	Found   []Found `json:"found,omitempty"`
	Version string  `json:"version,omitempty"`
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
	names := map[string]string{}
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
		if err := WriteMessage(out, handle(&req, call, extension, names)); err != nil {
			return err
		}
	}
}

func claim(req *Request, extension string) *audit.Claimed {
	event := strings.TrimSpace(req.How + " on " + req.Site)
	if req.Site == "" {
		event = req.How
	}
	return &audit.Claimed{Agent: "browser-extension " + extension, Event: event}
}

func handle(req *Request, call Caller, extension string, names map[string]string) Response {
	resp := Response{ID: req.ID}
	st, err := call(&ipc.Request{Op: ipc.OpStatus, Claimed: claim(req, extension)})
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
	case "mask":
		if resp.Locked {
			resp.Code = "locked"
			return resp
		}
		m, err := call(&ipc.Request{Op: ipc.OpMaskText, Text: []byte(req.Text), Claimed: claim(req, extension)})
		if err != nil || !m.OK {
			resp.Code = "locked"
			return resp
		}
		if len(m.Hits) > 0 && len(names) == 0 {
			if list, err := call(&ipc.Request{Op: ipc.OpList, Claimed: claim(req, extension)}); err == nil && list.OK {
				for _, s := range list.Secrets {
					names[s.ID] = s.Name
				}
			}
		}
		seen := map[string]bool{}
		for _, h := range m.Hits {
			if seen[h.ID] {
				continue
			}
			seen[h.ID] = true
			name := names[h.ID]
			if name == "" {
				name = "a secret"
			}
			resp.Found = append(resp.Found, Found{Name: name, Mask: h.Mask})
		}
		resp.Text = string(m.Text)
		// Chrome refuses a message over 1 MB. A text that large is not sent
		// back at all, so the page never gets it unexamined by mistake.
		if len(resp.Text) > MaxOut-4096 {
			resp.Text, resp.Found, resp.Code = "", nil, "too-large"
			return resp
		}
		resp.OK = true
	default:
		resp.Code = "bad-request"
	}
	return resp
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
