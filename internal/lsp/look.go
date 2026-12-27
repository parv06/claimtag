package lsp

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"claimtag/internal/detect"
	"claimtag/internal/ipc"
	"claimtag/internal/match"
)

// find is one place in a text that is marked.
type find struct {
	start, end int // in bytes of the text
	known      bool
	name       string // of the secret in the vault, or what the value looks like
	form       string // the encoding it is written in, or ""

	with string // known: the mask that takes its place

	rule  string // not known: what found it
	under string // not known: the name that stands beside it
}

// What the vault can answer.
const (
	vaultOpen   = "open"
	vaultLocked = "locked"
	vaultNone   = "none"
	vaultDown   = "down"
)

// severities of the protocol
const (
	asError       = 1
	asWarning     = 2
	asInformation = 3
)

type diagnostic struct {
	Range    span   `json:"range"`
	Severity int    `json:"severity"`
	Code     string `json:"code"`
	Source   string `json:"source"`
	Message  string `json:"message"`
}

// maxMarks is how many places are marked in one file. A file with more is a
// list of secrets, and the first ones say so.
const maxMarks = 500

// look searches the text of a document and tells the editor what is in it.
func (s *server) look(d *document) {
	s.looking.Lock()
	defer s.looking.Unlock()
	s.mu.Lock()
	if s.docs[d.uri] != d || d.seen == d.turn {
		s.mu.Unlock()
		return
	}
	text, turn, heard := d.text, d.turn, s.heard
	s.mu.Unlock()

	path := pathOf(d.uri)
	finds, state, missed := s.search(text, path)

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.docs[d.uri] != d || d.turn != turn {
		return // closed, or changed, or to be looked at again: then its timer runs again
	}
	if state != "" && state != s.said && s.heard != heard {
		s.later(d, 0) // the vault has said something else since, and this is how it was before
		return
	}
	d.finds, d.missed, d.seen = finds, missed, turn
	s.publish(d.uri, &d.version, s.marks(d))
	s.tell(state, d)
}

// statusMethod asks how the vault is. It is no part of the protocol: the
// plugins of claimtag's own send it, and get it when that changes.
const statusMethod = "claimtag/status"

type status struct {
	State   string `json:"state"`
	Secrets int    `json:"secrets"`
}

// status asks the vault's service how the vault is, and has the open files
// looked at again when it has been opened since.
func (s *server) status() status {
	out := s.how()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.heard++
	s.tell(out.State, nil)
	return out
}

// how asks the vault's service how the vault is.
func (s *server) how() status {
	out := status{State: vaultDown}
	if resp, err := s.opt.Ask(&ipc.Request{Op: ipc.OpStatus}); err == nil && resp.Status != nil {
		out.Secrets = resp.Status.Secrets
		switch {
		case !resp.Status.Initialized:
			out.State = vaultNone
		case resp.Status.Locked:
			out.State = vaultLocked
		default:
			out.State = vaultOpen
		}
	}
	return out
}

// tell says how the vault is when that is another way than before. All files
// but the one that was just looked at are looked at again: they get the marks of
// its originals when it was opened, and lose them when it was locked. The caller
// holds s.mu.
func (s *server) tell(state string, but *document) {
	if state == s.said || state == "" {
		return
	}
	was := s.said
	s.said = state
	if was != "" {
		for _, d := range s.docs {
			if d != but {
				d.turn++
				s.later(d, 0)
			}
		}
	}
	if s.client.status {
		s.notify(statusMethod, map[string]any{"state": state})
		return
	}
	switch state {
	case vaultLocked:
		s.show(showWarning, "the vault is locked. Its secrets are not recognised in open files until you run 'claimtag unlock' in a terminal and save or change a file here.")
	case vaultNone:
		s.show(showInfo, "there is no vault yet; 'claimtag init' in a terminal makes one. Until then only what looks like a secret is marked.")
	case vaultDown:
		s.show(showWarning, "the vault's service (claimtagd) is not running. Its secrets are not recognised in open files.")
	case vaultOpen:
		if was != "" { // else it is as it should be
			s.show(showInfo, "the vault is open. Open files are checked for its secrets.")
		}
	}
}

// search finds the originals of the vault in a text, and what looks like a
// secret and is not in the vault. It also says how the vault is, or "" when it
// was not asked. missed: the vault did not look through this text.
func (s *server) search(text, path string) (finds []find, state string, missed bool) {
	if len(text) > maxText || len(text) == 0 {
		return nil, "", false
	}
	finds, state, missed = s.known(text)
	if s.opt.KnownOnly || path != "" && filepath.IsAbs(path) && detect.SetAside(path) {
		return finds, state, missed
	}
	opt := detect.Options{Name: path, Depth: detect.DefaultDepth, Is: detect.Whole, Personal: s.opt.Personal}
	h := detect.Hider{Keep: s.isMask}
	h.Look(text, opt)
	if len(h.Hidden) > 0 && s.list(10*time.Second) {
		h = detect.Hider{Keep: s.isMask} // one of them may be a mask that is new
		h.Look(text, opt)
	}
	cuts := h.Cuts(text)
	if len(cuts) == 0 {
		return finds, state, missed
	}
	details := detect.Search([]byte(text), opt)
	known := finds
	for _, c := range cuts {
		// The vault knows this one, and says more about it.
		i, _ := slices.BinarySearchFunc(known, c.Start, func(f find, at int) int {
			if f.end <= at {
				return -1
			}
			return 1
		})
		if i < len(known) && known[i].start < c.End {
			continue
		}
		f := find{start: c.Start, end: c.End, name: c.Hidden.What}
		j, _ := slices.BinarySearchFunc(details, c.Start, func(f detect.Find, at int) int { return f.Start - at })
		if j < len(details) && details[j].Start < c.End {
			f.rule, f.under, f.form = details[j].Rule, details[j].Under, details[j].Form
		}
		finds = append(finds, f)
	}
	slices.SortStableFunc(finds, func(a, b find) int { return a.start - b.start })
	return finds, state, missed
}

// known asks the vault for its originals in a text.
func (s *server) known(text string) (finds []find, state string, missed bool) {
	resp, err := s.opt.Ask(&ipc.Request{Op: ipc.OpMaskText, Text: []byte(text)})
	switch {
	case errors.Is(err, ipc.ErrNotRunning):
		return nil, vaultDown, false
	case err == nil && resp.Code == ipc.CodeLocked:
		return nil, vaultLocked, false
	case err == nil && resp.Code == ipc.CodeNotInitialized:
		return nil, vaultNone, false
	case err != nil || !resp.OK:
		// That can be about this text alone: it is large, and the answer came too
		// late. If it made the vault "down" and the next file made it "open" again,
		// two files would have each other looked at without an end.
		if state = s.how().State; state == vaultOpen {
			state, missed = "", true
		}
		return nil, state, missed
	}
	names := s.names(resp.Hits)
	var out []find
	for _, h := range resp.Hits {
		if h.Start < 0 || h.End > len(text) || h.Start >= h.End {
			continue
		}
		form := h.Form
		if form == "plain" {
			form = ""
		}
		if n := len(out); n > 0 && out[n-1].start == h.Start {
			// Two secrets that share characters: both masks stand there.
			out[n-1].with += h.Mask
			out[n-1].name += " and of " + names[h.ID]
			continue
		}
		out = append(out, find{start: h.Start, end: h.End, known: true, name: names[h.ID], with: h.Mask, form: form})
	}
	slices.SortStableFunc(out, func(a, b find) int { return a.start - b.start })
	return out, vaultOpen, false
}

// names returns the names of the secrets that were found. The list of the
// vault is asked for when it has one that is new.
func (s *server) names(hits []match.Hit) map[string]string {
	out := map[string]string{}
	for try := 0; try < 2; try++ {
		s.mu.Lock()
		for _, m := range s.secrets {
			out[m.ID] = m.Name
		}
		s.mu.Unlock()
		if !slices.ContainsFunc(hits, func(h match.Hit) bool { return out[h.ID] == "" }) {
			return out
		}
		if try == 0 {
			s.list(0)
		}
	}
	for _, h := range hits {
		if out[h.ID] == "" {
			out[h.ID] = "a secret"
		}
	}
	return out
}

// list asks the vault for its names and masks, unless that was done a moment
// ago. The vault gives them locked, too.
func (s *server) list(moment time.Duration) bool {
	s.mu.Lock()
	recent := moment > 0 && time.Since(s.listed) < moment
	s.mu.Unlock()
	if recent {
		return false
	}
	resp, err := s.opt.Ask(&ipc.Request{Op: ipc.OpList})
	if err != nil || !resp.OK {
		return false
	}
	s.mu.Lock()
	s.secrets, s.listed = resp.Secrets, time.Now()
	s.mu.Unlock()
	return true
}

// isMask says whether a value is a mask of the vault. One can have the shape of
// a key.
func (s *server) isMask(value string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range s.secrets {
		if m.ShapeMask != "" && value == m.ShapeMask || value == m.Mask {
			return true
		}
	}
	return false
}

// marks says of a document what the editor is to show. The caller holds s.mu.
func (s *server) marks(d *document) []diagnostic {
	out := []diagnostic{} // an empty list, which takes older marks away
	first := span{End: place{Character: 1}}
	if len(d.text) > maxText {
		return append(out, diagnostic{first, asInformation, "claimtag.too-large", "claimtag",
			fmt.Sprintf("This file is larger than %d MiB. claimtag does not look for secrets in it.", maxText>>20)})
	}
	if d.missed {
		out = append(out, diagnostic{first, asInformation, "claimtag.too-large", "claimtag",
			"The vault could not look through this file, so its secrets are not marked in it. What looks like a secret is. Save or change the file to try again."})
	}
	at := d.lines.walk()
	for i, f := range d.finds {
		if i == maxMarks {
			return append(out, diagnostic{first, asWarning, "claimtag.many", "claimtag",
				fmt.Sprintf("%d more places in this file hold a secret, or look like one. They are not marked.", len(d.finds)-i)})
		}
		m := diagnostic{Range: at.span(f.start, f.end), Source: "claimtag"}
		if f.known {
			m.Severity, m.Code = asError, "claimtag.original"
			m.Message = "The original of " + f.name + " stands here" + written(f.form) + ". Whoever reads this file has it. Its mask can take its place."
		} else {
			m.Severity, m.Code = asWarning, "claimtag.looks-like-a-secret"
			m.Message = "This looks like a secret" + written(f.form) + ": " + f.name + ". The vault does not know it. If it is none, write " + detect.AllowWord + " on the line."
		}
		out = append(out, m)
	}
	return out
}

func written(form string) string {
	if form == "" {
		return ""
	}
	parts := strings.Split(form, ">") // the outermost first
	slices.Reverse(parts)
	return ", written as " + strings.Join(parts, " in ")
}

// fresh returns what is in a document as it is now, and does not wait for the
// text to rest. The text and its lines belong to the finds.
func (s *server) fresh(uri string) (d *document, text string, at *lines, finds []find, version int) {
	s.mu.Lock()
	d = s.docs[uri]
	if d == nil {
		s.mu.Unlock()
		return nil, "", nil, nil, 0
	}
	if d.timer != nil {
		d.timer.Stop()
	}
	s.mu.Unlock()
	s.look(d) // only this goroutine changes a document
	s.mu.Lock()
	defer s.mu.Unlock()
	return d, d.text, d.lines, d.finds, d.version
}
