package x11

import (
	"errors"
	"testing"
)

func TestAllowedServer(t *testing.T) {
	for _, c := range []struct {
		uid, self int
		ok        bool
	}{
		{1000, 1000, true}, // the user's own server
		{0, 1000, true},    // a server that runs as root
		{1001, 1000, false},
		{65534, 1000, false}, // a user id that this container cannot name
		{1000, 0, true},      // root uses the display it chooses
		{0, 0, true},
	} {
		err := allowedServer(c.uid, c.self)
		if (err == nil) != c.ok {
			t.Errorf("a display of user %d, used by user %d: %v", c.uid, c.self, err)
		}
		if err != nil && !errors.Is(err, errOtherUser) {
			t.Errorf("the refusal is not the one for another user's display: %v", err)
		}
	}
}
