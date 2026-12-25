package main

import (
	"strings"
	"testing"
)

func TestHookBlock(t *testing.T) {
	block := hookBlock(false)
	// A new hook.
	fresh, err := hookWithBlock("", block)
	if err != nil || !strings.HasPrefix(fresh, "#!/bin/sh\n"+hookBegin) || !strings.Contains(fresh, "claimtag scan --staged || exit 1") {
		t.Fatalf("a new hook: %v\n%s", err, fresh)
	}
	if hookWithoutBlock(fresh) != "#!/bin/sh\n" {
		t.Errorf("taking the block out of a new hook leaves %q", hookWithoutBlock(fresh))
	}
	// An existing shell hook keeps its lines, and the check runs first:
	// the hook below hands over to another program on its last line.
	old := "#!/usr/bin/env bash\nset -e\nexec npx lint-staged\n"
	merged, err := hookWithBlock(old, block)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(merged, "#!/usr/bin/env bash\n"+hookBegin) || !strings.HasSuffix(merged, hookEnd+"\nset -e\nexec npx lint-staged\n") {
		t.Errorf("merged hook:\n%s", merged)
	}
	if hookWithoutBlock(merged) != old {
		t.Errorf("taking the block out does not give the old hook back:\n%s", hookWithoutBlock(merged))
	}
	// Installing twice changes nothing, and a new option replaces the block.
	if again, _ := hookWithBlock(merged, block); again != merged {
		t.Errorf("a second install changed the hook:\n%s", again)
	}
	strict, _ := hookWithBlock(merged, hookBlock(true))
	if strings.Count(strict, hookBegin) != 1 || !strings.Contains(strict, "--require-vault") || !strings.HasSuffix(strict, "exec npx lint-staged\n") {
		t.Errorf("replacing the block:\n%s", strict)
	}
	// A hook in another language is left alone.
	for _, other := range []string{"#!/usr/bin/env python3\nprint('x')\n", "#!/usr/bin/env node\n", "no first line\n"} {
		if _, err := hookWithBlock(other, block); err == nil {
			t.Errorf("a hook that is not a shell script was changed: %q", other)
		}
	}
}
