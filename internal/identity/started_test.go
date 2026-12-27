package identity

import (
	"runtime"
	"testing"
)

func TestStartedAs(t *testing.T) {
	if words := StartedAs("no such program"); words != nil {
		t.Errorf("%q", words)
	}
	parents := Self().Parents
	if runtime.GOOS == "windows" || len(parents) == 0 || parents[0].Exe == "" {
		t.Skip("nothing is known here of the program that started this test")
	}
	words := StartedAs(baseName(parents[0].Exe))
	if len(words) == 0 || len(words) > 4 || words[0] == "" {
		t.Errorf("%s: %q", parents[0].Exe, words)
	}
}
