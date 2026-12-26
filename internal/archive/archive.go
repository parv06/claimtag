// Package archive opens files that hold other files, so that what is in them
// can be searched: zip and what is built on it (Word, Excel, PowerPoint,
// OpenDocument, jar, apk, wheel), tar, gzip and bzip2.
//
// It reads and never writes. Nothing is unpacked to the disk, because that
// could lay an original down in the open. A small file can be made to unpack
// to petabytes, so every walk has limits, and says what it left out.
package archive

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"bytes"
	"compress/bzip2"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
)

// Limits bound what one file may cost.
type Limits struct {
	Bytes int64 // unpacked, all together
	Files int
	Depth int   // 1 is the files of an archive, 2 those of an archive in it
	Inner int64 // a zip archive inside another: it has to be held in memory
}

// Default is for a program on the owner's machine.
var Default = Limits{Bytes: 256 << 20, Files: 20000, Depth: 4, Inner: 64 << 20}

// Between parts the path of an archive from the path of a file in it, as in
// backup.zip!/config/.env
const Between = "!/"

// Head is how many of the first bytes of a file say what it is.
const Head = 512

type kind int

const (
	none kind = iota
	isZip
	isGzip
	isBzip2
	isTar
)

func kindOf(head []byte) kind {
	switch {
	case bytes.HasPrefix(head, []byte("PK\x03\x04")), bytes.HasPrefix(head, []byte("PK\x05\x06")):
		return isZip
	case bytes.HasPrefix(head, []byte{0x1f, 0x8b, 8}):
		return isGzip
	case len(head) > 10 && bytes.HasPrefix(head, []byte("BZh")) && bytes.Equal(head[4:10], []byte{0x31, 0x41, 0x59, 0x26, 0x53, 0x59}):
		return isBzip2
	case len(head) > 262 && string(head[257:262]) == "ustar":
		return isTar
	}
	return none
}

// Is says whether Walk can open a file that begins with head.
func Is(head []byte) bool { return kindOf(head) != none }

// Closed names the kind of a file that holds text in a form this package
// does not open, or returns nothing. Such a file was not looked through, and
// whoever reports about it should say so.
func Closed(head []byte) string {
	for _, k := range []struct{ begins, what string }{
		{"7z\xbc\xaf\x27\x1c", "a 7z archive"},
		{"Rar!\x1a\x07", "a rar archive"},
		{"\xfd7zXZ\x00", "packed with xz"},
		{"\x28\xb5\x2f\xfd", "packed with zstd"},
		{"%PDF-", "a PDF"},
		{"\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1", "an Office file of the old kind, or one with a password"},
	} {
		if bytes.HasPrefix(head, []byte(k.begins)) {
			return k.what
		}
	}
	return ""
}

var errLimit = errors.New("limit reached")

type walk struct {
	Limits
	room  int64
	files int
	left  []string
	fn    func(string, io.Reader) error
}

// Walk opens the archive r, which is called name, and gives fn every file in
// it that is not an archive itself, with the path it has. The text of an
// Office file comes as plain text: a paragraph is a line, and so is a row of
// a table, with a tab between its cells.
//
// What could not be looked at is in left, one "path: reason" each. An error
// is one that fn returned.
func Walk(r io.ReaderAt, size int64, name string, lim Limits, fn func(path string, r io.Reader) error) (left []string, err error) {
	w := &walk{Limits: lim, room: lim.Bytes, fn: fn}
	head := make([]byte, Head)
	n, _ := r.ReadAt(head, 0)
	k := kindOf(head[:n])
	if k == isZip {
		err = w.zip(r, size, name, 1)
	} else {
		err = w.stream(k, io.NewSectionReader(r, 0, size), name, 1)
	}
	if errors.Is(err, errLimit) {
		w.leave(name, fmt.Sprintf("holds more than %d MiB or %d files when it is unpacked, and the rest was not looked at", lim.Bytes>>20, lim.Files))
		err = nil
	}
	return w.left, err
}

func (w *walk) leave(path, why string) { w.left = append(w.left, path+": "+why) }

// meter counts what comes out of a decompressor and stops at the limit. It
// keeps the error it ended with, to tell a damaged archive from an error of
// whoever reads.
type meter struct {
	r   io.Reader
	w   *walk
	err error
}

func (m *meter) Read(p []byte) (int, error) {
	if m.err != nil {
		return 0, m.err
	}
	if m.w.room <= 0 {
		m.err = errLimit
		return 0, m.err
	}
	n, err := m.r.Read(p[:min(int64(len(p)), m.w.room)])
	m.w.room -= int64(n)
	m.err = err
	return n, err
}

// damaged says whether err is the archive's fault.
func (m *meter) damaged(err error) bool {
	return err != nil && m.err != nil && m.err != io.EOF && m.err != errLimit && errors.Is(err, m.err)
}

// file handles one file of an archive.
func (w *walk) file(path string, r io.Reader, depth int) error {
	if w.files++; w.files > w.Files {
		return errLimit
	}
	m := &meter{r: r, w: w}
	in := bufio.NewReaderSize(m, 4096)
	head, err := in.Peek(Head)
	if err != nil && err != io.EOF {
		if m.damaged(err) {
			w.leave(path, "damaged")
			return nil
		}
		return err
	}
	switch k := kindOf(head); {
	case k == none:
		if what := Closed(head); what != "" {
			w.leave(path, what)
		}
		err = w.fn(path, in)
	case depth >= w.Depth:
		w.leave(path, "an archive in too many others")
		return nil
	case k == isZip:
		var data []byte
		if data, err = io.ReadAll(io.LimitReader(in, w.Inner+1)); err != nil {
			break
		}
		if int64(len(data)) > w.Inner {
			w.leave(path, fmt.Sprintf("an archive of more than %d MiB in another", w.Inner>>20))
			return nil
		}
		return w.zip(bytes.NewReader(data), int64(len(data)), path, depth+1)
	default:
		return w.stream(k, in, path, depth+1)
	}
	if m.damaged(err) {
		w.leave(path, "damaged")
		return nil
	}
	return err
}

// stream opens what is read from its beginning to its end.
func (w *walk) stream(k kind, r io.Reader, name string, depth int) error {
	switch k {
	case isTar:
		return w.tar(r, name, depth)
	case isGzip:
		z, err := gzip.NewReader(r)
		if err != nil {
			w.leave(name, "damaged")
			return nil
		}
		r = z
	case isBzip2:
		r = bzip2.NewReader(r)
	default:
		return nil
	}
	m := &meter{r: r, w: w}
	in := bufio.NewReaderSize(m, 4096)
	if head, _ := in.Peek(Head); kindOf(head) == isTar {
		return w.tar(in, name, depth) // .tgz is one archive and not two
	}
	base := path.Base(strings.ReplaceAll(name, `\`, "/"))
	for _, end := range []string{".gz", ".bz2", ".tgz", ".tbz2"} {
		if len(base) > len(end) && strings.EqualFold(base[len(base)-len(end):], end) {
			base = base[:len(base)-len(end)]
		}
	}
	return w.file(name+Between+base, in, depth)
}

func (w *walk) tar(r io.Reader, name string, depth int) error {
	t := tar.NewReader(r)
	for {
		h, err := t.Next()
		switch {
		case err == io.EOF:
			return nil
		case errors.Is(err, errLimit):
			return err
		case err != nil && !errors.Is(err, tar.ErrInsecurePath):
			w.leave(name, "damaged")
			return nil
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		if err := w.file(name+Between+clean(h.Name), t, depth); err != nil {
			return err
		}
	}
}

func (w *walk) zip(r io.ReaderAt, size int64, name string, depth int) error {
	z, err := zip.NewReader(r, size)
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		w.leave(name, "damaged")
		return nil
	}
	doc := officeOf(z)
	if doc != nil {
		doc.strings(w)
	}
	for _, f := range z.File {
		if strings.HasSuffix(f.Name, "/") {
			continue
		}
		at := name + Between + clean(f.Name)
		if f.Flags&1 != 0 {
			w.leave(at, "locked with a password")
			continue
		}
		in, err := f.Open()
		if err != nil {
			w.leave(at, "damaged, or packed in a way that is not opened")
			continue
		}
		if as := doc.part(f.Name); as != nil {
			err = w.text(at, in, as)
		} else {
			err = w.file(at, in, depth)
		}
		in.Close()
		if err != nil {
			return err
		}
	}
	return doc.rest(w, name)
}

// clean is the name of a file in an archive, without a way out of it.
func clean(name string) string {
	return strings.TrimPrefix(path.Clean("/"+strings.ReplaceAll(name, `\`, "/")), "/")
}
