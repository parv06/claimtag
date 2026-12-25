//go:build !linux

package tpm

import (
	"errors"
	"fmt"
)

// DefaultDevice is empty where this version cannot reach a chip.
const DefaultDevice = ""

// ErrNoChip means that no chip can be reached. The reason is wrapped.
var ErrNoChip = errors.New("no security chip can be reached")

// Open fails: this version reaches a security chip on Linux only.
func Open(string) (*Chip, error) {
	return nil, fmt.Errorf("%w: this version of claimtag uses a security chip on Linux only", ErrNoChip)
}
