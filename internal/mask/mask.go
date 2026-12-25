// Package mask makes the stand-ins that project files hold in place of secrets.
//
// A mask is random. It holds no name and nothing derived from the secret,
// except that a same-shape mask copies the secret's length and the class of
// each character.
package mask

import (
	"crypto/rand"
	"encoding/base32"
	"errors"
	"math"
	"strings"
)

// Prefix starts every standard mask.
const Prefix = "ctag_"

// bodyLen is the number of base32 characters after the prefix: 26 * 5 = 130 random bits.
const bodyLen = 26

// MinShapeBits is the least randomness a same-shape mask may have.
const MinShapeBits = 128

var enc = base32.NewEncoding("abcdefghijklmnopqrstuvwxyz234567").WithPadding(base32.NoPadding)

// ErrShapeTooWeak means the original is too short or too uniform for a
// same-shape mask to be unguessable.
var ErrShapeTooWeak = errors.New("the value has too little room for a same-shape mask; use a standard mask")

// New returns a standard mask: "ctag_" and 26 random base32 characters.
func New() (string, error) {
	raw := make([]byte, 17) // 136 bits; the first 130 are used
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return Prefix + enc.EncodeToString(raw)[:bodyLen], nil
}

// IsStandard reports whether s is exactly one standard mask.
func IsStandard(s string) bool {
	if len(s) != len(Prefix)+bodyLen || !strings.HasPrefix(s, Prefix) {
		return false
	}
	for _, c := range []byte(s[len(Prefix):]) {
		if !(c >= 'a' && c <= 'z') && !(c >= '2' && c <= '7') {
			return false
		}
	}
	return true
}

// Len is the length of a standard mask.
const Len = len(Prefix) + bodyLen

const (
	upper  = "ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	lower  = "abcdefghijklmnopqrstuvwxyz"
	digits = "0123456789"
)

func class(c byte) string {
	switch {
	case c >= 'A' && c <= 'Z':
		return upper
	case c >= 'a' && c <= 'z':
		return lower
	case c >= '0' && c <= '9':
		return digits
	}
	return ""
}

// Shape returns a mask with the same length as original, where every letter
// is replaced by a random letter of the same case and every digit by a random
// digit. Other characters are kept. The first keep bytes are copied unchanged:
// that is for a public provider prefix such as "sk_test_", and for nothing else.
//
// It fails with ErrShapeTooWeak when the result would carry fewer than
// MinShapeBits random bits.
func Shape(original []byte, keep int) (string, error) {
	if keep < 0 || keep > len(original) {
		return "", errors.New("invalid prefix length")
	}
	var bits float64
	for _, c := range original[keep:] {
		if cl := class(c); cl != "" {
			bits += math.Log2(float64(len(cl)))
		}
	}
	if bits < MinShapeBits {
		return "", ErrShapeTooWeak
	}
	for {
		out := make([]byte, len(original))
		copy(out, original[:keep])
		for i := keep; i < len(original); i++ {
			cl := class(original[i])
			if cl == "" {
				out[i] = original[i]
				continue
			}
			j, err := randIndex(len(cl))
			if err != nil {
				return "", err
			}
			out[i] = cl[j]
		}
		// With 128 random bits this never repeats in practice, but a mask equal
		// to its original would be a disaster, so it is checked.
		if string(out) != string(original) {
			return string(out), nil
		}
	}
}

// randIndex returns a uniform random number in [0, n) for n <= 256.
func randIndex(n int) (int, error) {
	limit := 256 - 256%n
	var b [1]byte
	for {
		if _, err := rand.Read(b[:]); err != nil {
			return 0, err
		}
		if int(b[0]) < limit {
			return int(b[0]) % n, nil
		}
	}
}
