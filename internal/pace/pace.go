// Package pace is for tests that say how long something may take. It counts the
// processor time that their own process has used, and not the time on the clock:
// on a computer with other work to do everything takes longer by the clock, and
// nothing has become slower. The programs do not use this package.
package pace

import "time"

// Took does f and returns the processor time that this process used meanwhile.
// ok is false when that was more than the limit. Then f may still be at work: the
// test has to end, and a test after it may be blamed for what f still uses.
//
// All threads count, also those that collect the garbage. That matters little:
// the slowest commands of the hook's tests use 3 to 4.5 seconds, and of that it
// was less than 0.2 with one thread and less than 0.5 with twelve. What matters
// more is that two threads share a core: on a busy computer the same work uses
// about half as much again.
//
// To wait takes no processor time. So it is too long as well when the clock has
// passed the limit and less than a hundredth of that was work. A test that gets
// so little of a busy computer would not end in time anyway.
func Took(limit time.Duration, f func()) (took time.Duration, ok bool) {
	begin, before := time.Now(), Used()
	inTime := func() bool {
		clock := time.Since(begin)
		took = Used() - before
		return took <= limit && (clock <= limit || clock <= 100*took)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		f()
	}()
	for {
		select {
		case <-done:
			ok = inTime()
			return took, ok
		case <-time.After(50 * time.Millisecond): // to look takes far less than a hundredth of that
			if !inTime() {
				return took, false
			}
		}
	}
}
