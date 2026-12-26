package main

import (
	"slices"
	"testing"
)

// A variable that 'run' sets replaces one of the same name that was already
// there. Left in, the older one would come first, and programs read the first.
func TestRunEnvReplacesWhatWasThere(t *testing.T) {
	given := []string{
		"PATH=/usr/bin",
		"CLAIMTAG_BROKER=http://127.0.0.1:9", // put there by somebody else, or left from an older start
		"CLAIMTAG_HOME=/home/ada/.claimtag",  // a setting of claimtag itself: kept
		"CLAIMTAG_PGHOST=10.0.0.9",
		"CLAIMTAG_PGPORT=1",
		"CLAIMTAG_URL_OLD=http://127.0.0.1:9/old", // a binding that is gone
		"CLAIMTAG_URL_STRIPE=http://127.0.0.1:9/stripe",
		"CLAIMTAG_BROKER_NOTE=mine", // another variable, whatever its name starts with
		"claimtag_broker=lower",     // another variable on Linux and macOS
		"EMPTY=",
	}
	extra := []string{"CLAIMTAG_BROKER=http://127.0.0.1:4100", "CLAIMTAG_URL_STRIPE=http://127.0.0.1:4100/stripe"}
	got := runEnv(given, extra, false)
	want := []string{
		"PATH=/usr/bin", "CLAIMTAG_HOME=/home/ada/.claimtag", "CLAIMTAG_BROKER_NOTE=mine", "claimtag_broker=lower", "EMPTY=",
		"CLAIMTAG_BROKER=http://127.0.0.1:4100", "CLAIMTAG_URL_STRIPE=http://127.0.0.1:4100/stripe",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the environment:\n got %q\nwant %q", got, want)
	}
	// The database address goes too when this service has no database
	// broker: an old one would point nowhere, or somewhere else.
	for _, e := range got {
		if e == "CLAIMTAG_PGHOST=10.0.0.9" || e == "CLAIMTAG_PGPORT=1" {
			t.Errorf("%s was left in", e)
		}
	}
	// On Windows a name is the same in any case.
	got = runEnv([]string{"Path=C:\\Windows", "Claimtag_Broker=http://127.0.0.1:9", "claimtag_url_old=x"}, extra[:1], true)
	if want := []string{"Path=C:\\Windows", "CLAIMTAG_BROKER=http://127.0.0.1:4100"}; !slices.Equal(got, want) {
		t.Errorf("with names in any case:\n got %q\nwant %q", got, want)
	}
}
