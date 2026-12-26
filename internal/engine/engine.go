// Package engine is what the browser extension asks of the search: look at a
// text, and look into a file. It runs there as a WebAssembly module, see
// cmd/claimtag-engine.
package engine

import (
	"bytes"
	"io"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"claimtag/internal/archive"
	"claimtag/internal/detect"
	"claimtag/internal/edits"
)

// Look says what to put in the place of everything in text that looks like a
// secret, and of the numbers of people when personal is set. The places are
// counted as JavaScript counts them.
func Look(text, name string, personal bool) []edits.Edit {
	is := detect.Message
	if name != "" {
		is = detect.Whole // a file
	}
	return look(text, detect.Options{Name: name, Depth: detect.DefaultDepth, Is: is, Personal: personal})
}

func look(text string, opt detect.Options) []edits.Edit {
	found := detect.Edits(text, opt, nil)
	if len(found) == 0 {
		return []edits.Edit{} // an empty list in JSON, and not null
	}
	edits.ToUTF16(text, found)
	return found
}

// File is one file that Open found, as text.
type File struct {
	Path  string       `json:"path"`
	Text  string       `json:"text"`
	Finds []edits.Edit `json:"finds"`
}

// Opened is what is in a file that is not plain text.
type Opened struct {
	Files []File   `json:"files"`
	Left  []string `json:"left"` // "path: reason", for what was not looked through
}

// limits are smaller than on the command line: a browser waits for this.
var limits = archive.Limits{Bytes: 64 << 20, Files: 5000, Depth: 4, Inner: 32 << 20}

// maxText is how much text is taken out of one file.
var maxText = 16 << 20

// Open looks into a file that is not plain text. Of an archive or an Office
// document it gives the files in it, by the names they have there; of anything
// else, the readable characters. The text comes along because the vault has to
// look through it, too.
func Open(data []byte, name string, personal bool) Opened {
	out := Opened{Files: []File{}, Left: []string{}}
	room := maxText
	add := func(path string, body []byte) {
		opt := detect.Options{Name: path, Depth: detect.DefaultDepth, Is: detect.Whole, Personal: personal}
		text, ok := plain(body)
		if !ok {
			opt.Scraps = true
			text = string(detect.Readable(body))
		}
		if len(text) > room {
			out.Left = append(out.Left, path+": more text than is looked at in one file")
			return
		}
		room -= len(text)
		if len(text) >= 8 { // no secret is shorter
			out.Files = append(out.Files, File{path, text, look(text, opt)})
		}
	}
	if !archive.Is(data) {
		if what := archive.Closed(data); what != "" {
			out.Left = append(out.Left, name+": "+what)
		}
		add(name, data)
		return out
	}
	inner := func(path string) string { return strings.TrimPrefix(path, name+archive.Between) }
	left, _ := archive.Walk(bytes.NewReader(data), int64(len(data)), name, limits, func(path string, r io.Reader) error {
		body, err := io.ReadAll(r)
		if err == nil {
			add(inner(path), body)
		}
		return err
	})
	for _, l := range left {
		out.Left = append(out.Left, inner(l))
	}
	return out
}

// plain reads a file as text, in UTF-8 or UTF-16 with its mark. It says no
// when the file is something else.
func plain(body []byte) (string, bool) {
	big := bytes.HasPrefix(body, []byte{0xfe, 0xff})
	if big || bytes.HasPrefix(body, []byte{0xff, 0xfe}) {
		units := make([]uint16, 0, len(body)/2)
		for i := 2; i+1 < len(body); i += 2 {
			if big {
				units = append(units, uint16(body[i])<<8|uint16(body[i+1]))
			} else {
				units = append(units, uint16(body[i+1])<<8|uint16(body[i]))
			}
		}
		return string(utf16.Decode(units)), true
	}
	if bytes.IndexByte(body[:min(len(body), 8000)], 0) >= 0 {
		return "", false
	}
	if utf8.Valid(body) {
		return string(body), true
	}
	// An older encoding: every byte is a character, and what is a secret is
	// ASCII.
	r := make([]rune, len(body))
	for i, c := range body {
		r[i] = rune(c)
	}
	return string(r), true
}
