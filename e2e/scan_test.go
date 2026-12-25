//go:build e2e

package e2e

import (
	"encoding/base64"
	"os"
	"strings"
	"testing"
)

// Encoded originals are masked in files too, and a string with the shape of a
// key that the vault does not know gives a warning without being repeated.
func TestScanAndEncodedOriginals(t *testing.T) {
	w := start(t)
	w.setup()
	secret := fx.Secrets[0]
	unknown := "ghp_" + strings.Repeat("FAKEEXAMPLE", 3) + "0000" // has the shape of a token; not in the vault
	file := w.path("notes.txt")
	content := "auth: Basic " + base64.StdEncoding.EncodeToString([]byte("user:"+secret.Value)) + "\n" +
		"token = " + unknown + "\nnothing here\n"
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	res := w.run("", "", "scan", file)
	if res.code == 0 {
		t.Fatal("scan passed on a file that holds an encoded original")
	}
	if !strings.Contains(res.stdout, secret.Name) {
		t.Errorf("scan did not name the secret it found: %s", res.stdout)
	}
	if !strings.Contains(res.stderr, "notes.txt:2: warning") || strings.Count(res.stderr, "warning") != 1 {
		t.Errorf("want exactly one warning, for line 2: %s", res.stderr)
	}
	if strings.Contains(res.stdout+res.stderr, unknown) {
		t.Error("the warning repeats the string it warns about")
	}
	if now, _ := os.ReadFile(file); string(now) != content {
		t.Fatal("scan changed the file")
	}

	w.ok("", "", "mask-file", "--shape", file)
	masked, _ := os.ReadFile(file)
	assertNoOriginal(t, "the masked file", masked)
	if !strings.Contains(string(masked), "auth: Basic ") || !strings.Contains(string(masked), unknown) {
		t.Errorf("text around the secret was changed:\n%s", masked)
	}

	// A same-shape mask has the shape of a key, and must not be warned about.
	plain := w.path("plain.env")
	shaped := "sk_" + "test_FAKEshapeE2E0000aaaa1111bbbb2222"
	w.ok(shaped+"\n", "", "add", "SHAPED_KEY", "--shape")
	os.WriteFile(plain, []byte("KEY="+shaped+"\n"), 0o600)
	w.ok("", "", "mask-file", "--shape", plain)
	after, _ := os.ReadFile(plain)
	if strings.Contains(string(after), shaped) || !strings.HasPrefix(string(after), "KEY=sk_test_") || len(after) != len("KEY="+shaped+"\n") {
		t.Fatalf("the file does not hold a same-shape mask")
	}
	res = w.ok("", "", "scan", plain)
	if strings.Contains(res.stderr, "warning") || !strings.Contains(res.stdout, "clean") {
		t.Errorf("a same-shape mask gave a warning: %s%s", res.stdout, res.stderr)
	}
	w.assertClean()
}
