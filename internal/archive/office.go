package archive

import (
	"archive/zip"
	"encoding/xml"
	"io"
	"path"
	"strconv"
	"strings"
)

// office is a zip archive that is a document. Its text is spread over XML
// files, in pieces: a program cuts a word in two when half of it was typed
// later. So the text is put together before it is looked at.
type office struct {
	z *zip.Reader
	// shared are the texts of a workbook. A cell names one by its number.
	// used are those that a cell has named.
	shared []string
	used   []bool
}

const (
	sharedStrings = "xl/sharedStrings.xml"
	maxCells      = 200     // columns of a sheet that are kept in their place
	maxText       = 8 << 20 // the text of one part
)

func officeOf(z *zip.Reader) *office {
	for _, f := range z.File {
		switch f.Name {
		case "word/document.xml", "word/document2.xml", "xl/workbook.xml", "xl/workbook.bin", "ppt/presentation.xml":
			return &office{z: z}
		case "mimetype":
			if r, err := f.Open(); err == nil {
				b := make([]byte, 64)
				n, _ := io.ReadFull(r, b)
				r.Close()
				if strings.HasPrefix(string(b[:n]), "application/vnd.oasis.opendocument") {
					return &office{z: z}
				}
			}
		}
	}
	return nil
}

// part returns how the text of a part is read, or nil when the part is to be
// looked at as it is: a list of links or of database connections has what
// matters in its attributes.
func (o *office) part(name string) func(io.Reader, io.StringWriter) error {
	if o == nil {
		return nil
	}
	dir, base := path.Split(name)
	if path.Ext(base) != ".xml" {
		return nil
	}
	switch {
	case name == sharedStrings:
		return func(io.Reader, io.StringWriter) error { return nil } // see strings and rest
	case dir == "xl/worksheets/":
		return o.sheet
	case strings.HasPrefix(name, "word/"), strings.HasPrefix(name, "ppt/"),
		strings.HasPrefix(base, "comments"), strings.HasPrefix(base, "threadedComment"), strings.HasPrefix(name, "xl/drawings/"),
		dir == "" && (base == "content.xml" || base == "styles.xml" || base == "meta.xml"):
		return paragraphs
	}
	return nil
}

// text gives fn a part as text. A sheet is named as a table, so that a
// column called "Password" is read as one.
func (w *walk) text(at string, r io.Reader, as func(io.Reader, io.StringWriter) error) error {
	if w.files++; w.files > w.Files {
		return errLimit
	}
	m := &meter{r: r, w: w}
	var b limited
	err := as(m, &b)
	if m.err == errLimit {
		return errLimit
	}
	name := strings.TrimSuffix(at, ".xml")
	switch {
	case b.full:
		w.leave(at, "more text than is looked at in one part")
	case err != nil:
		w.leave(at, "damaged")
	}
	if b.Len() == 0 {
		return nil
	}
	end := ".txt"
	if strings.Contains(name, "/worksheets/") {
		end = ".tsv"
	}
	return w.fn(name+end, strings.NewReader(b.String()))
}

// limited is a text that stops growing.
type limited struct {
	strings.Builder
	full bool
}

func (b *limited) WriteString(s string) (int, error) {
	if b.Len()+len(s) > maxText {
		b.full = true
		return 0, io.ErrShortBuffer
	}
	return b.Builder.WriteString(s)
}

func attr(e xml.StartElement, name string) string {
	for _, a := range e.Attr {
		if a.Name.Local == name {
			return a.Value
		}
	}
	return ""
}

func decoder(r io.Reader) *xml.Decoder {
	d := xml.NewDecoder(r)
	d.Strict = false
	d.CharsetReader = func(_ string, in io.Reader) (io.Reader, error) { return in, nil }
	return d
}

// paragraphs reads the text of a document, a presentation or a set of
// comments: Word, PowerPoint and OpenDocument name the parts of a text in
// nearly the same way. What was deleted while changes were tracked is still
// in the file, so it is text, too.
func paragraphs(r io.Reader, out io.StringWriter) error {
	d := decoder(r)
	cells, odf := 0, false
	inText := 0 // in an element whose characters are text
	repeat := 1
	var cell strings.Builder
	write := func(s string) error {
		if cells > 0 {
			if cell.Len()+len(s) <= maxText {
				cell.WriteString(s)
			}
			return nil
		}
		_, err := out.WriteString(s)
		return err
	}
	for {
		t, err := d.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		switch t := t.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "document-content", "document-styles", "document-meta":
				odf = true
			case "t", "delText", "instrText", "text":
				inText++
			case "tab":
				err = write("\t")
			case "br", "cr", "line-break":
				err = write("\n")
			case "s": // some spaces in a row
				if odf {
					n, _ := strconv.Atoi(attr(t, "c"))
					err = write(strings.Repeat(" ", min(max(n, 1), 100)))
				}
			case "tc", "table-cell", "covered-table-cell":
				if cells++; cells == 1 {
					cell.Reset()
					n, _ := strconv.Atoi(attr(t, "number-columns-repeated"))
					repeat = min(max(n, 1), maxCells)
				}
			case "fldChar":
				err = write(" ") // between the code of a field and what it shows
			case "a":
				if to := attr(t, "href"); strings.Contains(to, "://") {
					err = write(to + " ")
				}
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t", "delText", "instrText", "text":
				inText = max(inText-1, 0)
			case "p", "h", "comment", "threadedComment":
				if cells > 0 {
					err = write(" ")
				} else {
					err = write("\n")
				}
			case "tc", "table-cell", "covered-table-cell":
				if cells = max(cells-1, 0); cells == 0 {
					one := strings.TrimSpace(cell.String())
					if one == "" {
						repeat = min(repeat, 20) // the empty end of a row
					}
					for ; repeat > 0 && err == nil; repeat-- {
						_, err = out.WriteString(one + "\t")
					}
				} else {
					err = write("\t")
				}
			case "tr", "table-row":
				err = write("\n")
			}
		case xml.CharData:
			if inText > 0 || odf {
				err = write(string(t))
			}
		}
		if err != nil {
			return err
		}
	}
}

// strings reads the texts that the cells of a workbook name by number.
func (o *office) strings(w *walk) {
	for _, f := range o.z.File {
		if f.Name != sharedStrings || f.Flags&1 != 0 {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return
		}
		defer r.Close()
		d := decoder(&meter{r: r, w: w})
		var one strings.Builder
		inText, reading, size := false, false, 0
		for {
			t, err := d.Token()
			if err != nil || size > maxText {
				return
			}
			switch t := t.(type) {
			case xml.StartElement:
				switch t.Name.Local {
				case "si":
					one.Reset()
				case "rPh":
					reading = true // how a word in Japanese is read
				case "t":
					inText = !reading
				}
			case xml.EndElement:
				switch t.Name.Local {
				case "si":
					o.shared = append(o.shared, one.String())
					o.used = append(o.used, false)
				case "rPh":
					reading = false
				case "t":
					inText = false
				}
			case xml.CharData:
				if inText {
					one.Write(t)
					size += len(t)
				}
			}
		}
	}
}

// sheet reads one sheet of a workbook, each row on a line. A cell that is
// not in the file is left empty, so that a value stays under the name of its
// column. Formulas follow at the end: an address in one may hold a key.
func (o *office) sheet(r io.Reader, out io.StringWriter) error {
	d := decoder(r)
	var value, formula strings.Builder
	var formulas []string
	var kind string
	var into *strings.Builder
	at := 0 // the column that comes next
	for {
		t, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		switch t := t.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "row":
				at = 0
			case "c":
				value.Reset()
				formula.Reset()
				kind = attr(t, "t")
				if n := column(attr(t, "r")); n > at && n < maxCells {
					if _, err := out.WriteString(strings.Repeat("\t", n-at)); err != nil {
						return err
					}
					at = n
				}
			case "v", "t":
				into = &value
			case "f":
				into = &formula
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "v", "t", "f":
				into = nil
			case "c":
				s := value.String()
				if kind == "s" {
					if n, err := strconv.Atoi(strings.TrimSpace(s)); err == nil && n >= 0 && n < len(o.shared) {
						s, o.used[n] = o.shared[n], true
					}
				}
				if formula.Len() > 0 && len(formulas) < 10000 {
					formulas = append(formulas, formula.String())
				}
				if _, err := out.WriteString(strings.NewReplacer("\n", " ", "\t", " ").Replace(s) + "\t"); err != nil {
					return err
				}
				at++
			case "row":
				if _, err := out.WriteString("\n"); err != nil {
					return err
				}
			}
		case xml.CharData:
			if into != nil {
				into.Write(t)
			}
		}
	}
	for _, f := range formulas {
		if _, err := out.WriteString(f + "\n"); err != nil {
			return err
		}
	}
	return nil
}

// column is the place of a cell in its row, counted from 0: "C7" is 2. It is
// -1 for a cell that does not say.
func column(ref string) int {
	n := 0
	for _, c := range ref {
		if c < 'A' || c > 'Z' || n > 1<<20 {
			break
		}
		n = n*26 + int(c-'A') + 1
	}
	return n - 1
}

// rest gives fn the texts of a workbook that no cell names any more.
func (o *office) rest(w *walk, name string) error {
	if o == nil {
		return nil
	}
	var b strings.Builder
	for i, s := range o.shared {
		if !o.used[i] && s != "" {
			b.WriteString(s + "\n")
		}
	}
	if b.Len() == 0 {
		return nil
	}
	return w.fn(name+Between+strings.TrimSuffix(sharedStrings, ".xml")+".txt", strings.NewReader(b.String()))
}
