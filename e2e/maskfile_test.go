//go:build e2e

package e2e

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A secret inside a compressed block cannot be replaced where it stands: the
// mask takes the place of the whole block. 'mask-file' keeps no copy of the
// file, so it does not do that unasked.
func TestMaskFileLeavesACompressedBlockUnlessAsked(t *testing.T) {
	w := start(t)
	w.setup()
	secret := fx.Secrets[0].Value
	dir := w.path("project")
	os.MkdirAll(dir, 0o700)

	inside := "first line of a packed config\ntoken = " + secret + "\nmany more lines that are nobody's secret\n"
	var packed bytes.Buffer
	zw := gzip.NewWriter(&packed)
	zw.Write([]byte(inside))
	zw.Close()
	content := "# deploy\nPLAIN=" + secret + "\nPACKED=" + base64.StdEncoding.EncodeToString(packed.Bytes()) + "\nNAME=demo\n"
	file := filepath.Join(dir, "deploy.env")
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	res := w.run("", "", "mask-file", file)
	if res.code == 0 {
		t.Fatalf("mask-file passed on a file it did not change:\n%s", res.stdout)
	}
	for _, want := range []string{"not changed", "holds 2 original(s)", "1 of them inside a compressed block (base64>gzip)", "--whole-blocks"} {
		if !strings.Contains(res.stdout, want) {
			t.Errorf("the report lacks %q:\n%s", want, res.stdout)
		}
	}
	if !strings.Contains(res.stderr, "1 file(s) were not changed and still hold an original") {
		t.Errorf("the error: %s", res.stderr)
	}
	if now, _ := os.ReadFile(file); string(now) != content {
		t.Fatal("the file was changed although the command said it was not")
	}

	// A file without such a block, given in the same call, is masked.
	other := filepath.Join(dir, "other.env")
	os.WriteFile(other, []byte("KEY="+secret+"\n"), 0o600)
	if res := w.run("", "", "mask-file", file, other); res.code == 0 {
		t.Error("two files, one of them not changed: the command passed")
	}
	masked, _ := os.ReadFile(other)
	assertNoOriginal(t, "the second file", masked)
	if now, _ := os.ReadFile(file); string(now) != content {
		t.Fatal("the first file was changed in the call with two files")
	}

	// Asked to, the block goes whole.
	res = w.ok("", "", "mask-file", "--whole-blocks", file)
	if !strings.Contains(res.stdout, "masked 2 original(s)") || !strings.Contains(res.stdout, "1 compressed block(s) were replaced whole") {
		t.Errorf("the report with --whole-blocks:\n%s", res.stdout)
	}
	masked, _ = os.ReadFile(file)
	assertNoOriginal(t, "the file after --whole-blocks", masked)
	if got := len(maskRE.FindAll(masked, -1)); got != 2 {
		t.Errorf("%d masks in the file, want 2", got)
	}
	if !strings.Contains(string(masked), "# deploy\nPLAIN=") || !strings.HasSuffix(string(masked), "\nNAME=demo\n") {
		t.Errorf("lines without a secret were changed")
	}
	w.ok("", "", "mask-file", "--check", file)

	// A secret in base64 text that is not compressed is replaced where it
	// stands, and the report says that the text no longer decodes.
	b64 := filepath.Join(dir, "b64.env")
	longer := "user=demo\npassword=" + secret + "\nregion=eu\n"
	os.WriteFile(b64, []byte("BLOB="+base64.StdEncoding.EncodeToString([]byte(longer))+"\n"), 0o600)
	res = w.ok("", "", "mask-file", b64)
	if !strings.Contains(res.stdout, "masked 1 original(s)") || !strings.Contains(res.stdout, "1 of them stood in base64, hex or base32 text") {
		t.Errorf("the report for base64 text:\n%s", res.stdout)
	}
	masked, _ = os.ReadFile(b64)
	assertNoOriginal(t, "the file with base64 text", masked)
	if !strings.Contains(string(masked), base64.StdEncoding.EncodeToString([]byte("user=demo\npass"))[:16]) {
		t.Error("the base64 text before the secret was not kept")
	}
	w.assertClean()
}
