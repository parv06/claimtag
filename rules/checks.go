package rules

import (
	"bytes"
	"crypto/sha256"
	"strings"
)

// checks are for formats that a pattern alone describes too loosely. Each
// says whether a text that has the shape of the key can be one.
var checks = map[string]func([]byte) bool{
	"base58check": base58check,
}

// base58check says whether the last four bytes of a text in base58 are the
// checksum of the others, as in the private keys of Bitcoin and of the coins
// made after it. A random text passes once in 4,000 million times.
func base58check(key []byte) bool {
	const digits = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
	raw := make([]byte, 0, len(key))
	for _, c := range key {
		carry := strings.IndexByte(digits, c)
		if carry < 0 {
			return false
		}
		for i := range raw { // raw is the number so far, the last byte first
			carry += int(raw[i]) * 58
			raw[i] = byte(carry)
			carry >>= 8
		}
		for carry > 0 {
			raw = append(raw, byte(carry))
			carry >>= 8
		}
	}
	for i := 0; i < len(key) && key[i] == '1'; i++ {
		raw = append(raw, 0) // each 1 at the beginning is a zero byte
	}
	for i, j := 0, len(raw)-1; i < j; i, j = i+1, j-1 {
		raw[i], raw[j] = raw[j], raw[i]
	}
	if len(raw) < 5 {
		return false
	}
	body, sum := raw[:len(raw)-4], raw[len(raw)-4:]
	once := sha256.Sum256(body)
	twice := sha256.Sum256(once[:])
	return bytes.Equal(twice[:4], sum)
}
