package guard

import (
	"errors"
	"fmt"
	"time"
)

var (
	// errBusy: as many calls as there are places did not come back yet.
	errBusy = errors.New("everything that could answer is still waiting")
	// errLate: the call was started and did not come back in time.
	errLate = errors.New("no answer in time")
)

// within runs f and waits for it for at most d.
//
// It is for work that asks the system about a program that may be hostile.
// Nothing here is known to make the system wait, but the guard's whole
// worth rests on answering: if it stops, the kernel lets every waiting
// program through. So no question may take longer than d, whatever the
// reason. A call that does not come back is left behind and keeps its place
// in slots until it does; when every place is taken, f is not started at
// all and the error is errBusy. A fault inside f is returned as an error
// too, not passed on.
func within[T any](d time.Duration, slots chan struct{}, f func() T) (v T, err error) {
	select {
	case slots <- struct{}{}:
	default:
		return v, errBusy
	}
	type out struct {
		v   T
		err error
	}
	done := make(chan out, 1)
	go func() {
		var o out
		defer func() {
			if r := recover(); r != nil {
				o.err = fmt.Errorf("a fault: %v", r)
			}
			<-slots
			done <- o
		}()
		o.v = f()
	}()
	wait := time.NewTimer(d)
	defer wait.Stop()
	select {
	case o := <-done:
		return o.v, o.err
	case <-wait.C:
		return v, errLate
	}
}
