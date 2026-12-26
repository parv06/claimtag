package paths

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOwnerInFile(t *testing.T) {
	dir := t.TempDir()
	write := func(text string) string {
		t.Helper()
		p := filepath.Join(dir, "owner")
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	for _, c := range []struct{ text, want string }{
		{"ada\n", "ada"},
		{"# The one user the vault answers.\n#\n\n  ada  \n", "ada"},
		{"ada", "ada"},
		{"1000\n", "1000"},
		{"", ""},
		{"# nobody yet\n\n", ""},
	} {
		if got, err := OwnerInFile(write(c.text)); err != nil || got != c.want {
			t.Errorf("%q: %q, %v; want %q", c.text, got, err, c.want)
		}
	}
	// Two names: the first is not quietly taken, nor the last.
	for _, text := range []string{"ada\ngrace\n", "# comment\ngrace\n\nada\n", "ada\nada\n"} {
		got, err := OwnerInFile(write(text))
		if err == nil || got != "" || !strings.Contains(err.Error(), "names 2 owners") || !strings.Contains(err.Error(), "leave one name") {
			t.Errorf("%q: %q, %v; want an error that says what to do", text, got, err)
		}
	}
	if _, err := OwnerInFile(filepath.Join(dir, "missing")); err == nil {
		t.Error("a missing file gave no error")
	}
}
