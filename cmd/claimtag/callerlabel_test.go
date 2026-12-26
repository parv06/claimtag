package main

import (
	"testing"

	"claimtag/internal/identity"
)

// The log's table names a caller by the best the service could read of it.
func TestCallerLabel(t *testing.T) {
	for _, c := range []struct {
		peer identity.Peer
		want string
	}{
		{identity.Peer{PID: 41, UID: 1000, Exe: "/usr/bin/claimtag"}, "claimtag (41)"},
		// The program file wins when both are there.
		{identity.Peer{PID: 41, UID: 1000, Exe: "/usr/bin/claimtag", Name: "other"}, "claimtag (41)"},
		// The packaged service: no right to read the program file.
		{identity.Peer{PID: 42, UID: 1000, Name: "claimtag"}, "[claimtag] (42)"},
		{identity.Peer{PID: 43, UID: 1000}, "? (43)"},
		// A broker's caller whose process was not found.
		{identity.Peer{UID: 1000, GID: -1}, "? (user 1000)"},
	} {
		if got := callerLabel(&c.peer); got != c.want {
			t.Errorf("callerLabel(%+v) = %q, want %q", c.peer, got, c.want)
		}
	}
}
