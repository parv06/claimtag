package detect

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

// Some tests are to show when a search has become slow. Their limits were set on
// a desk. The clock alone would blame the search for a slower machine, or for
// other programs on the same one. So when a limit is passed, the search is timed
// again between two pieces of a fixed work: a regular expression of Go's own
// library, which nothing in this project makes faster or slower. The limit is
// then as much longer as that work takes longer here than on the desk.
var (
	onDesk     = 50 * time.Millisecond // 33 when nothing else runs: a little slower is no excuse
	fixedText  = strings.Repeat("The quick brown fox: jumps=over the lazy_dog 4711 times.\n", 11000)
	fixedRule  = regexp.MustCompile(`(?i)\b[a-z_]+\s*[:=]\s*[a-z0-9]{3,}`)
	fixedPiece = func() { fixedRule.FindAllStringIndex(fixedText, -1) }
)

// tooLong does f, and up to three times again while it is over the limit. It
// returns how long the last run took and whether all of them were too long.
func tooLong(limit time.Duration, f func()) (time.Duration, bool) {
	timed := func(f func()) time.Duration {
		start := time.Now()
		f()
		return time.Since(start)
	}
	took := timed(f)
	for range 3 {
		if took <= limit || took > 20*limit {
			break
		}
		before := timed(fixedPiece)
		took = timed(f)
		slower := max(1, float64(min(before, timed(fixedPiece)))/float64(onDesk))
		if took <= time.Duration(slower*float64(limit)) {
			return took, false
		}
	}
	return took, took > limit
}

func TestTooLong(t *testing.T) {
	desk, work := onDesk, fixedPiece
	defer func() { onDesk, fixedPiece = desk, work }()
	onDesk = 10 * time.Millisecond
	lasts := func(n int) func() { return func() { time.Sleep(time.Duration(n) * onDesk) } }
	for _, c := range []struct {
		piece, f int
		want     bool
	}{
		{1, 1, false}, {1, 5, true}, {1, 100, true}, // on the desk the limit is 2
		{4, 5, false}, {4, 12, true}, // a machine that takes four times as long: it is 8
	} {
		fixedPiece = lasts(c.piece)
		if took, long := tooLong(2*onDesk, lasts(c.f)); long != c.want {
			t.Errorf("%d where a piece takes %d: %v after %v", c.f, c.piece, long, took)
		}
	}
}
