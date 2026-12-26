package archive

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
	"testing"
)

// list is a set of files, in the order they are packed in.
type list []struct{ name, body string }

func zipped(t testing.TB, files list) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, f := range files {
		out, err := w.Create(f.name)
		if err == nil {
			_, err = io.WriteString(out, f.body)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func tarred(t testing.TB, files list) []byte {
	t.Helper()
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	w.WriteHeader(&tar.Header{Name: "folder/", Typeflag: tar.TypeDir, Mode: 0o755})
	w.WriteHeader(&tar.Header{Name: "link", Typeflag: tar.TypeSymlink, Linkname: "/etc/passwd"})
	for _, f := range files {
		if err := w.WriteHeader(&tar.Header{Name: f.name, Typeflag: tar.TypeReg, Mode: 0o644, Size: int64(len(f.body))}); err != nil {
			t.Fatal(err)
		}
		io.WriteString(w, f.body)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func gzipped(t testing.TB, body []byte) []byte {
	t.Helper()
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	w.Write(body)
	w.Close()
	return b.Bytes()
}

// open walks data and returns what it found by path.
func open(t testing.TB, data []byte, name string, lim Limits) (map[string]string, []string) {
	t.Helper()
	got := map[string]string{}
	left, err := Walk(bytes.NewReader(data), int64(len(data)), name, lim, func(path string, r io.Reader) error {
		body, err := io.ReadAll(r)
		if err != nil {
			return err
		}
		if _, twice := got[path]; twice {
			t.Errorf("%s came twice", path)
		}
		got[path] = string(body)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return got, left
}

func same(t *testing.T, got, want map[string]string) {
	t.Helper()
	if !maps.Equal(got, want) {
		for _, p := range slices.Sorted(maps.Keys(got)) {
			t.Logf("got  %q: %q", p, got[p])
		}
		for _, p := range slices.Sorted(maps.Keys(want)) {
			t.Logf("want %q: %q", p, want[p])
		}
		t.Fatal("not the files that were packed")
	}
}

func TestWalk(t *testing.T) {
	bz := []byte("BZh91AY&SY\xc1\xc0\x80\xe2\x00\x00\x01A\x00\x00\x10\x02D\xa0\x000\xcd\x00\xc3F)\x97\x17rE8P\x90\xc1\xc0\x80\xe2") // "hello\n", packed by bzip2
	inner := zipped(t, list{{"a/.env", "KEY=1"}, {"b.txt", "two"}})
	data := zipped(t, list{
		{"config/.env", "TOKEN=x"},
		{"../../etc/up", "no way out"},
		{`win\dows.txt`, "back"},
		{"folder/", ""},
		{"more/inner.jar", string(inner)},
		{"logs/app.log.gz", string(gzipped(t, []byte("a log")))},
		{"logs/word.txt.bz2", string(bz)},
		{"src.tgz", string(gzipped(t, tarred(t, list{{"src/main.go", "package main"}, {"src/x.zip", string(inner)}})))},
		{"old.tar", string(tarred(t, list{{"note", "in a tar"}}))},
		{"secret.7z", "7z\xbc\xaf\x27\x1c rest"},
	})
	got, left := open(t, data, "backup.zip", Default)
	same(t, got, map[string]string{
		"backup.zip!/config/.env":                 "TOKEN=x",
		"backup.zip!/etc/up":                      "no way out",
		"backup.zip!/win/dows.txt":                "back",
		"backup.zip!/more/inner.jar!/a/.env":      "KEY=1",
		"backup.zip!/more/inner.jar!/b.txt":       "two",
		"backup.zip!/logs/app.log.gz!/app.log":    "a log",
		"backup.zip!/logs/word.txt.bz2!/word.txt": "hello\n",
		"backup.zip!/src.tgz!/src/main.go":        "package main",
		"backup.zip!/src.tgz!/src/x.zip!/a/.env":  "KEY=1",
		"backup.zip!/src.tgz!/src/x.zip!/b.txt":   "two",
		"backup.zip!/old.tar!/note":               "in a tar",
		"backup.zip!/secret.7z":                   "7z\xbc\xaf\x27\x1c rest",
	})
	if want := []string{"backup.zip!/secret.7z: a 7z archive"}; !slices.Equal(left, want) {
		t.Errorf("left out: %q, want %q", left, want)
	}
}

// A small file can be made to unpack to a very large one, and an archive to
// hold itself. Each limit ends the walk, and the report says so.
func TestLimits(t *testing.T) {
	bomb := zipped(t, list{{"small.txt", "seen"}, {"zeros", strings.Repeat("\x00", 40<<20)}, {"after.txt", "not seen"}})
	if len(bomb) > 100<<10 {
		t.Fatalf("the test's own bomb has %d bytes", len(bomb))
	}
	read := 0
	left, err := Walk(bytes.NewReader(bomb), int64(len(bomb)), "bomb.zip", Limits{Bytes: 1 << 20, Files: 10, Depth: 3, Inner: 1 << 20}, func(_ string, r io.Reader) error {
		n, err := io.Copy(io.Discard, r)
		read += int(n)
		return err
	})
	if err != nil || read > 1<<20 || len(left) != 1 || !strings.Contains(left[0], "holds more than 1 MiB") {
		t.Errorf("%d bytes were unpacked, left %q, error %v", read, left, err)
	}

	deep := []byte("the end")
	for i := range 6 {
		deep = zipped(t, list{{fmt.Sprintf("%d.txt", i), "level"}, {"next.zip", string(deep)}})
	}
	got, left := open(t, deep, "deep.zip", Default)
	if len(got) != Default.Depth || len(left) != 1 || !strings.Contains(left[0], "too many others") {
		t.Errorf("%d levels were opened, left %q", len(got), left)
	}

	var many list
	for i := range 50 {
		many = append(many, struct{ name, body string }{fmt.Sprint(i), "x"})
	}
	few := Default
	few.Files = 20
	if got, left := open(t, zipped(t, many), "many.zip", few); len(got) != 20 || len(left) != 1 {
		t.Errorf("%d files were read, left %q", len(got), left)
	}

	few = Default
	few.Inner = 1000
	big := zipped(t, list{{"in.zip", string(zipped(t, many))}, {"b.txt", "after it"}})
	if got, left := open(t, big, "big.zip", few); len(got) != 1 || len(left) != 1 || !strings.Contains(left[0], "in another") {
		t.Errorf("got %q, left %q", got, left)
	}
}

// What cannot be read is named, and the files beside it are still read.
func TestDamagedAndLocked(t *testing.T) {
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	locked, err := w.CreateRaw(&zip.FileHeader{Name: "locked.env", Flags: 1, CompressedSize64: 5, UncompressedSize64: 5})
	if err != nil {
		t.Fatal(err)
	}
	io.WriteString(locked, "xxxxx")
	odd, _ := w.CreateRaw(&zip.FileHeader{Name: "odd.bin", Method: 99, CompressedSize64: 5, UncompressedSize64: 5})
	io.WriteString(odd, "xxxxx")
	wrong, _ := w.CreateRaw(&zip.FileHeader{Name: "wrong.txt", CRC32: 7, CompressedSize64: 5, UncompressedSize64: 5})
	io.WriteString(wrong, "xxxxx")
	half := gzipped(t, []byte(strings.Repeat("half of it is missing ", 500)))
	out, _ := w.Create("half.gz")
	out.Write(half[:len(half)/2])
	out, _ = w.Create("fine.txt")
	io.WriteString(out, "fine")
	w.Close()
	got, left := open(t, b.Bytes(), "x.zip", Default)
	same(t, got, map[string]string{"x.zip!/fine.txt": "fine"})
	want := []string{
		"x.zip!/locked.env: locked with a password",
		"x.zip!/odd.bin: damaged, or packed in a way that is not opened",
		"x.zip!/wrong.txt: damaged",
		"x.zip!/half.gz!/half: damaged",
	}
	if !slices.Equal(left, want) {
		t.Errorf("left out: %q, want %q", left, want)
	}
	for _, bad := range []string{"PK\x03\x04 nothing", "\x1f\x8b\x08 nothing", "BZh91AY&SY nothing"} {
		if got, left := open(t, []byte(bad), "bad", Default); len(got) != 0 || len(left) != 1 {
			t.Errorf("%q: got %q, left %q", bad, got, left)
		}
	}
}

// An error of the one who reads ends the walk, and is not taken for damage.
func TestReaderEndsTheWalk(t *testing.T) {
	stop := errors.New("the vault is gone")
	calls := 0
	data := zipped(t, list{{"a", "1"}, {"b", "2"}})
	left, err := Walk(bytes.NewReader(data), int64(len(data)), "x.zip", Default, func(string, io.Reader) error {
		calls++
		return stop
	})
	if err != stop || calls != 1 || left != nil {
		t.Errorf("error %v after %d calls, left %q", err, calls, left)
	}
}

const w = `xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"`

// The text of a document is put together before anyone looks at it: Word
// cuts a word in pieces where a part of it was typed later.
func TestOffice(t *testing.T) {
	docx := zipped(t, list{
		{"[Content_Types].xml", "<Types/>"},
		{"word/document.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><w:document ` + w + `><w:body>` +
			`<w:p><w:r><w:t xml:space="preserve">the key is </w:t></w:r><w:r><w:t>sk_FA</w:t></w:r><w:proofErr w:type="spellStart"/><w:r><w:t>KE&amp;1</w:t></w:r></w:p>` +
			`<w:p><w:del><w:r><w:delText>taken out later</w:delText></w:r></w:del></w:p>` +
			`<w:p><w:r><w:fldChar w:fldCharType="begin"/></w:r><w:r><w:instrText>HYPERLINK "https://a:b@</w:instrText></w:r><w:r><w:instrText>c.example"</w:instrText></w:r><w:r><w:fldChar w:fldCharType="separate"/></w:r><w:r><w:t>here</w:t></w:r></w:p>` +
			`<w:tbl><w:tr><w:tc><w:p><w:r><w:t>User</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>Pass</w:t></w:r><w:r><w:t>word</w:t></w:r></w:p></w:tc></w:tr>` +
			`<w:tr><w:tc><w:p><w:r><w:t>anna</w:t></w:r></w:p></w:tc><w:tc><w:p><w:r><w:t>Tulip84!</w:t></w:r></w:p></w:tc></w:tr></w:tbl></w:body></w:document>`},
		{"word/_rels/document.xml.rels", `<Relationships><Relationship Target="https://x.example/?key=1"/></Relationships>`},
		{"word/embeddings/sheet.xlsx", string(zipped(t, list{{"xl/workbook.xml", "<workbook/>"}, {"xl/worksheets/sheet1.xml", `<worksheet><sheetData><row r="1"><c r="A1" t="inlineStr"><is><t>in it</t></is></c></row></sheetData></worksheet>`}}))},
	})
	got, left := open(t, docx, "plan.docx", Default)
	same(t, got, map[string]string{
		"plan.docx!/[Content_Types].xml":                                  "<Types/>",
		"plan.docx!/word/document.txt":                                    "the key is sk_FAKE&1\ntaken out later\n HYPERLINK \"https://a:b@c.example\" here\nUser\tPassword\t\nanna\tTulip84!\t\n",
		"plan.docx!/word/_rels/document.xml.rels":                         `<Relationships><Relationship Target="https://x.example/?key=1"/></Relationships>`,
		"plan.docx!/word/embeddings/sheet.xlsx!/xl/workbook.xml":          "<workbook/>",
		"plan.docx!/word/embeddings/sheet.xlsx!/xl/worksheets/sheet1.tsv": "in it\t\n",
	})
	if left != nil {
		t.Errorf("left out: %q", left)
	}

	xlsx := zipped(t, list{
		{"xl/workbook.xml", "<workbook/>"},
		{"xl/worksheets/sheet1.xml", `<worksheet><sheetData>` +
			`<row r="1"><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c><c r="C1" t="s"><v>2</v></c></row>` +
			`<row r="2"><c r="A2" t="s"><v>3</v></c><c r="C2" t="s"><v>4</v></c></row>` +
			`<row r="3"><c r="C3"><f>WEBSERVICE("https://x.example/?key=2")</f><v>12.5</v></c></row></sheetData></worksheet>`},
		{"xl/sharedStrings.xml", `<sst><si><t>Site</t></si><si><t>User</t></si><si><r><t>Pass</t></r><r><t>word</t></r><rPh sb="0" eb="1"><t>reading</t></rPh></si><si><t>shop</t></si><si><t>Tulip84!</t></si><si><t>in a cell that is gone</t></si></sst>`},
		{"xl/comments1.xml", `<comments><commentList><comment ref="A1"><text><r><t>ask </t></r><r><t>Anna</t></r></text></comment></commentList></comments>`},
		{"xl/connections.xml", `<connections><connection><dbPr connection="Server=x;Password=y"/></connection></connections>`},
	})
	got, _ = open(t, xlsx, "logins.xlsx", Default)
	same(t, got, map[string]string{
		"logins.xlsx!/xl/workbook.xml":          "<workbook/>",
		"logins.xlsx!/xl/worksheets/sheet1.tsv": "Site\tUser\tPassword\t\nshop\t\tTulip84!\t\n\t\t12.5\t\nWEBSERVICE(\"https://x.example/?key=2\")\n",
		"logins.xlsx!/xl/sharedStrings.txt":     "in a cell that is gone\n",
		"logins.xlsx!/xl/comments1.txt":         "ask Anna\n",
		"logins.xlsx!/xl/connections.xml":       `<connections><connection><dbPr connection="Server=x;Password=y"/></connection></connections>`,
	})

	pptx := zipped(t, list{
		{"ppt/presentation.xml", "<p:presentation/>"},
		{"ppt/slides/slide1.xml", `<p:sld xmlns:a="x" xmlns:p="y"><p:txBody><a:p><a:r><a:t>Our to</a:t></a:r><a:r><a:t>ken</a:t></a:r></a:p><a:p><a:r><a:t>next</a:t></a:r></a:p></p:txBody></p:sld>`},
	})
	got, _ = open(t, pptx, "talk.pptx", Default)
	same(t, got, map[string]string{"talk.pptx!/ppt/slides/slide1.txt": "Our token\nnext\n"})

	ods := zipped(t, list{
		{"mimetype", "application/vnd.oasis.opendocument.spreadsheet"},
		{"content.xml", `<office:document-content xmlns:office="o" xmlns:table="t" xmlns:text="x" xmlns:xlink="l"><table:table>` +
			`<table:table-row><table:table-cell><text:p>Site</text:p></table:table-cell><table:table-cell table:number-columns-repeated="2"><text:p>User</text:p></table:table-cell><table:table-cell><text:p>Pass<text:span>word</text:span></text:p></table:table-cell><table:table-cell table:number-columns-repeated="16000"/></table:table-row>` +
			`</table:table><text:p>a<text:s text:c="3"/>b<text:tab/>c <text:a xlink:href="https://x.example/?key=3">link</text:a></text:p></office:document-content>`},
	})
	got, _ = open(t, ods, "logins.ods", Default)
	same(t, got, map[string]string{
		"logins.ods!/mimetype":    "application/vnd.oasis.opendocument.spreadsheet",
		"logins.ods!/content.txt": "Site\tUser\tUser\tPassword\t" + strings.Repeat("\t", 20) + "\na   b\tc https://x.example/?key=3 link\n",
	})
}

func FuzzWalk(f *testing.F) {
	f.Add(zipped(f, list{{"a", "b"}, {"word/document.xml", "<w:p><w:t>x</w:t></w:p>"}}))
	f.Add(zipped(f, list{{"xl/workbook.xml", ""}, {"xl/sharedStrings.xml", "<sst><si><t>x</t></si></sst>"}, {"xl/worksheets/sheet1.xml", `<row><c r="ZZZZZZ1" t="s"><v>0</v></c></row>`}}))
	f.Add(gzipped(f, tarred(f, list{{"a", "b"}})))
	f.Add(tarred(f, list{{"a.gz", string(gzipped(f, []byte("c")))}}))
	lim := Limits{Bytes: 1 << 20, Files: 100, Depth: 3, Inner: 1 << 20}
	f.Fuzz(func(t *testing.T, data []byte) {
		total := int64(0)
		_, err := Walk(bytes.NewReader(data), int64(len(data)), "x", lim, func(path string, r io.Reader) error {
			if !strings.HasPrefix(path, "x"+Between) || strings.Contains(path, "/../") {
				t.Errorf("a file is called %q", path)
			}
			n, err := io.Copy(io.Discard, r)
			total += n
			return err
		})
		if err != nil {
			t.Error(err)
		}
		// The text of a sheet may be longer than its file, by the empty
		// cells that are put in: each part is bounded on its own.
		if total > lim.Bytes+int64(lim.Files)*maxText {
			t.Errorf("%d bytes came out", total)
		}
	})
}
