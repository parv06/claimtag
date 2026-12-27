//go:build unix || windows

package pace

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestTook(t *testing.T) {
	const limit = 100 * time.Millisecond // Windows counts in steps of 16
	var end atomic.Bool
	work := func(d time.Duration) func() {
		return func() {
			for start := Used(); Used()-start < d && !end.Load(); {
			}
		}
	}
	for _, c := range []struct {
		what string
		f    func()
		ok   bool
	}{
		{"half the limit at work", work(limit / 2), true},
		{"half the limit at work, and longer than it on the clock", func() { work(limit / 2)(); time.Sleep(limit) }, true},
		{"no end to waiting", func() { select {} }, false},
		// These go on after Took, and would count for the ones after them.
		{"twice the limit at work", work(2 * limit), false},
		{"no end to the work", work(time.Hour), false},
	} {
		took, ok := Took(limit, c.f)
		if ok != c.ok {
			t.Errorf("%s: %v after %v", c.what, ok, took)
		}
	}
	end.Store(true)
}
