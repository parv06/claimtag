package match

import (
	"encoding/base64"
	"encoding/hex"
	"strings"
	"testing"
)

// Decoded hands out what the matcher itself reads, and the place a decoded
// part came from is the encoded text that holds it.
func TestDecoded(t *testing.T) {
	inner := "the words inside, long enough to count"
	for form, enc := range map[string]string{
		"base64": base64.StdEncoding.EncodeToString([]byte(inner)),
		"hex":    hex.EncodeToString([]byte(inner)),
		"url":    strings.ReplaceAll(inner, " ", "%20"),
	} {
		text := "before " + enc + " after"
		room := 1 << 20
		seen := false
		Decoded([]byte(text), 8, &room, func(got string, decoded []byte, source func(int, int) (int, int)) {
			i := strings.Index(string(decoded), "words inside")
			if got != form || i < 0 {
				return
			}
			seen = true
			from, to := source(i, i+len("words inside"))
			if from < len("before ") || to > len("before ")+len(enc) || from >= to {
				t.Errorf("%s: the place %d..%d is not inside the encoded text", form, from, to)
			}
			if a, b := source(3, 3); a != 0 || b != 0 {
				t.Errorf("%s: an empty part has the place %d..%d", form, a, b)
			}
		})
		if !seen {
			t.Errorf("%s: the decoded text was not handed out", form)
		}
	}
}
