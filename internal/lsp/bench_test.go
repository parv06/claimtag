package lsp

import (
	"os"
	"strings"
	"testing"
)

// How long an editor waits for its marks: one look at 1 MiB of source code,
// the vault's answer included.
func BenchmarkSearch(b *testing.B) {
	raw, err := os.ReadFile("server.go")
	if err != nil {
		b.Fatal(err)
	}
	text := strings.Repeat(string(raw), 1<<20/len(raw)) + "key = '" + stripe + "'\npassword = '" + unknown + "'\n"
	s := &server{opt: Options{Ask: newFakeVault().ask}, docs: map[string]*document{}}
	b.SetBytes(int64(len(text)))
	for b.Loop() {
		if finds, _, _ := s.search(text, "/home/dev/a.go"); len(finds) != 2 {
			b.Fatalf("%d finds", len(finds))
		}
	}
}
