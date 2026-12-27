// Package scrub takes the secrets out of a request on its way to an AI
// service. What the vault knows is replaced by its mask, and what looks like a
// secret by a note.
//
// Everything else stays as it was, byte for byte. The services keep what they
// have read of a conversation and charge less for a request that begins like
// the last one, and they refuse a request whose signed parts were changed. For
// the same reason a secret is replaced in the same way each time: a mask is
// always the same, and the notes are numbered in the order of the text.
//
// What the model wrote itself is not searched for secrets that the vault does
// not know: the service has read it before anybody else. It is changed where it
// repeats a value that was found in another place.
package scrub

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"runtime"
	"strings"
	"unicode/utf8"

	"claimtag/internal/archive"
	"claimtag/internal/atonce"
	"claimtag/internal/detect"
	"claimtag/internal/match"
)

var (
	// ErrLocked: the vault does not answer, so nothing could be compared.
	ErrLocked = errors.New("the vault is locked")
	// ErrNotJSON: the body says it is JSON and is none.
	ErrNotJSON = errors.New("the request says it is JSON and is not valid JSON, so it cannot be checked value by value")
	// ErrAcross: no mask can stand in for an original there.
	ErrAcross = errors.New("the request holds an original that runs across more than one JSON value, where no mask can stand in for it")
	// ErrTooMany: more values than any real request has.
	ErrTooMany = fmt.Errorf("the request has more than %d values", maxTexts)
)

// InFile is the error for a file inside a request that holds a secret, and
// cannot be changed without breaking it.
type InFile struct{ What string }

func (e *InFile) Error() string {
	return "a file that the request uploads holds " + e.What + ". A file is not changed on its way"
}

// A Scrubber takes the secrets out of requests. It may be used from several
// goroutines.
type Scrubber struct {
	// Known replaces the originals of the vault in a text by their masks. It
	// says no when the vault is locked.
	Known func(text []byte) (masked []byte, hits []match.Hit, open bool)
	// IsMask says whether a value is a mask of the vault: one can be made in
	// the shape of a key.
	IsMask func(value string) bool
	// KnownOnly leaves alone what the vault does not know.
	KnownOnly bool
	// Personal treats the numbers of people like secrets.
	Personal bool

	memory detect.Memory
}

// Result is what became of a request.
type Result struct {
	Body []byte
	// Known has one entry for every place where an original was replaced.
	Known []match.Hit
	// Hidden is what looked like a secret and was not in the vault.
	Hidden []detect.Hidden
	// Edits are the changes that made Body out of a JSON document, in the order
	// of the text.
	Edits []Edit
}

// An Edit puts another text in the place of one part of a document, from the
// byte at Start to the one before End.
type Edit struct {
	Start, End int
	Text       []byte
}

// Changed is how many secrets were taken out.
func (r Result) Changed() int { return len(r.Known) + len(r.Hidden) }

// Body takes the secrets out of the body of a request, by its Content-Type.
func (s *Scrubber) Body(body []byte, contentType string) (Result, error) {
	if len(body) == 0 {
		return Result{Body: body}, nil
	}
	kind, params, err := mime.ParseMediaType(contentType)
	switch {
	case err == nil && (kind == "application/json" || strings.HasSuffix(kind, "+json")):
		return s.JSON(body)
	case err == nil && strings.HasPrefix(kind, "multipart/") && params["boundary"] != "":
		return Result{Body: body}, s.parts(body, params["boundary"])
	case text(body):
		return s.text(body)
	}
	return Result{Body: body}, s.file("", body)
}

// text is for a body that is neither JSON nor a file: a form, lines of JSON.
func (s *Scrubber) text(body []byte) (Result, error) {
	masked, hits, open := s.Known(body)
	if !open {
		return Result{}, ErrLocked
	}
	res := Result{Body: masked, Known: hits}
	if !s.KnownOnly {
		h := s.hider()
		if out := h.Text(string(masked), s.options()); h.Places > 0 {
			res.Body, res.Hidden = []byte(out), h.Hidden
		}
	}
	return res, nil
}

// hider leaves alone what a hook has hidden already. In a line of a .env that
// has its number in front, a value ends at the first space, and that is all
// there is to see of a note.
func (s *Scrubber) hider() *detect.Hider {
	keep := func(value string) bool { return value == "[hidden" || s.IsMask(value) }
	return &detect.Hider{Keep: keep, Memory: &s.memory}
}

func (s *Scrubber) options() detect.Options {
	return detect.Options{Depth: detect.DefaultDepth, Personal: s.Personal}
}

// parts looks through a form with files in it. It is not changed: how long a
// file is can stand in another part, or in a request that was made before.
func (s *Scrubber) parts(body []byte, boundary string) error {
	form := multipart.NewReader(bytes.NewReader(body), boundary)
	for {
		part, err := form.NextRawPart()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return errors.New("the request says it is a form with files and cannot be read as one")
		}
		data, err := io.ReadAll(part)
		if err != nil {
			return errors.New("the request says it is a form with files and cannot be read as one")
		}
		if err := s.file(part.FileName(), data); err != nil {
			return err
		}
	}
}

// file looks into one file, also into an archive or an Office document.
func (s *Scrubber) file(name string, data []byte) error {
	if name == "" {
		name = "file"
	}
	one := func(name string, data []byte) error {
		_, hits, open := s.Known(data)
		if !open {
			return ErrLocked
		}
		if len(hits) > 0 {
			return &InFile{"an original of the vault"}
		}
		if s.KnownOnly {
			return nil
		}
		opt := s.options()
		opt.Name, opt.Is = name, detect.Whole
		search := detect.Search
		if !text(data) {
			search = detect.SearchBinary
		}
		allowed := detect.Allowed(data)
		for _, f := range search(data, opt) {
			if f.Sure >= detect.Likely && !allowed(f) && !s.IsMask(string(data[f.Start:f.End])) {
				return &InFile{f.Name + " (it looks like a secret, and the vault does not know it)"}
			}
		}
		return nil
	}
	if !archive.Is(data) {
		return one(name, data)
	}
	_, err := archive.Walk(bytes.NewReader(data), int64(len(data)), name, archive.Default, func(path string, r io.Reader) error {
		inner, err := io.ReadAll(r)
		if err != nil {
			return err
		}
		return one(path, inner)
	})
	return err
}

// text says whether bytes are text.
func text(data []byte) bool {
	return bytes.IndexByte(data[:min(len(data), 8000)], 0) < 0 && utf8.Valid(data)
}

// ahead searches the texts of a long document at the same time. What it finds
// stays in the memory, where the search in their order has it from.
func (s *Scrubber) ahead(texts []item) {
	var todo []*item
	size := 0
	for i := range texts {
		if t := &texts[i]; t.read && !t.own && len(t.value) > 500 {
			todo = append(todo, t)
			size += len(t.value)
		}
	}
	if size < 50_000 {
		return
	}
	atonce.Each(len(todo), min(runtime.GOMAXPROCS(0), 8), func(i int) {
		h := detect.Hider{Memory: &s.memory}
		h.LookUnder(todo[i].name, todo[i].value, todo[i].opt)
	})
}

// The order in which the texts of a document are looked at.
const (
	instructions = iota // and all else that is no part of the conversation
	conversation
	beside
)

// JSON takes the secrets out of a JSON document.
func (s *Scrubber) JSON(doc []byte) (Result, error) {
	if !json.Valid(doc) {
		return Result{}, ErrNotJSON
	}
	w := &walker{s: s, doc: doc, calls: map[string]call{}}
	w.value(w.space(0), "", place{}, 0)
	if w.err != nil {
		return Result{}, w.err
	}
	res := Result{Known: w.hits}
	h := s.hider()
	// What stands before the conversation is looked at first, wherever the
	// document has it: a secret in a later message must not change the number
	// of a note in the instructions, which the service has read already. What
	// an AI tool keeps beside a message comes last. It is not sent, and can
	// change after the message was.
	s.ahead(w.texts)
	for when := instructions; when <= beside; when++ {
		for i := range w.texts {
			if t := &w.texts[i]; t.read && !t.own && t.when == when {
				h.LookUnder(t.name, t.value, t.opt)
			}
		}
	}
	var out []byte // nil until something is changed
	done := 0      // doc[:done] is in out, once out exists
	for i := range w.texts {
		t := &w.texts[i]
		value := t.value
		if t.read {
			value = h.Hide(value)
		}
		if !t.masked && value == t.value {
			continue
		}
		if out == nil {
			out = make([]byte, 0, len(doc)+256)
		}
		out = append(out, doc[done:t.start]...)
		from := len(out)
		out = appendString(out, value)
		res.Edits = append(res.Edits, Edit{Start: t.start, End: t.end, Text: out[from:len(out):len(out)]})
		done = t.end
	}
	if h.Places > 0 {
		res.Hidden = h.Hidden
	}
	if out == nil {
		res.Body = doc
	} else {
		res.Body = append(out, doc[done:]...)
	}
	// The same comparison once more, over the whole text as it goes out. Value
	// by value nothing is left; what this finds runs across values.
	_, left, open := s.Known(res.Body)
	switch {
	case !open:
		return Result{}, ErrLocked
	case len(left) > 0:
		return Result{}, ErrAcross
	}
	return res, nil
}
