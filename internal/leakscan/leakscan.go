// Package leakscan is used by tests to prove that an original is absent from
// a file, a log or a program's output, also in the ordinary encodings.
package leakscan

import (
	"bytes"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"strings"
)

// Forms returns the byte strings that would give away secret if any of them
// appeared in some data: the value itself and its ordinary encodings.
func Forms(secret []byte) map[string][]byte {
	out := map[string][]byte{"plain": secret}
	out["hex"] = []byte(hex.EncodeToString(secret))
	out["HEX"] = []byte(strings.ToUpper(hex.EncodeToString(secret)))
	if q := url.QueryEscape(string(secret)); q != string(secret) {
		out["url-encoded"] = []byte(q)
	}
	if j, err := json.Marshal(string(secret)); err == nil && len(j) > 2 && string(j[1:len(j)-1]) != string(secret) {
		out["json-escaped"] = j[1 : len(j)-1]
	}
	// Base64 of the secret inside other data depends on where it starts. For each
	// of the three alignments, the characters that depend only on the secret are
	// taken: the first and last few are dropped because neighbours change them.
	for shift := 0; shift < 3; shift++ {
		padded := append(bytes.Repeat([]byte{0}, shift), secret...)
		for name, enc := range map[string]*base64.Encoding{"base64": base64.RawStdEncoding, "base64url": base64.RawURLEncoding} {
			s := enc.EncodeToString(padded)
			from := (shift*8 + 5) / 6
			to := len(s) - 2
			if to-from >= 8 {
				out[name+"+"+string(rune('0'+shift))] = []byte(s[from:to])
			}
		}
	}
	return out
}

// Find returns the names of the forms of secret that appear in data.
func Find(data, secret []byte) []string {
	var found []string
	flat := bytes.Map(func(r rune) rune {
		if r == '\n' || r == '\r' {
			return -1
		}
		return r
	}, data)
	for name, form := range Forms(secret) {
		if bytes.Contains(data, form) || bytes.Contains(flat, form) {
			found = append(found, name)
		}
	}
	return found
}
