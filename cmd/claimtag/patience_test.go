package main

import "time"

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
