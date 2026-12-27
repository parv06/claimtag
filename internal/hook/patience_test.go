package hook

import (
	"testing"
	"time"
)

// patience is a time limit as this build can keep it. CI runs the tests with the
// race detector on a small machine, where a limit made for a desk is too short;
// eight times as long still finds what would take minutes. The limits themselves
// are checked in a run without the detector.
func patience(limit time.Duration) time.Duration {
	if raced {
		return 8 * limit
	}
	return limit
}

// The limits that the program sets itself count for its tests as well.
var ownBefore, ownAfter = timeBefore, timeAfter

func init() { timeBefore, timeAfter = patience(ownBefore), patience(ownAfter) }

// noClock switches those limits off for a test that measures the work itself:
// they go by the clock. TestTooLateIsRefused is about them.
func noClock(t *testing.T) {
	before, after := timeBefore, timeAfter
	timeBefore, timeAfter = time.Hour, time.Hour
	t.Cleanup(func() { timeBefore, timeAfter = before, after })
}
