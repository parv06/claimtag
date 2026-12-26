package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// Entries that say the same and follow each other are one line. Whatever
// differs, by its program, its result or its secret, keeps its own.
func TestLogRows(t *testing.T) {
	entry := func(second int, op, result, exe string, pid int, ids ...string) json.RawMessage {
		quoted, _ := json.Marshal(append([]string{}, ids...))
		return json.RawMessage(fmt.Sprintf(`{"time":"2026-12-27T05:10:%02dZ","op":%q,"result":%q,"caller":{"pid":%d,"uid":1000,"exe":%q},"secret_ids":%s,"received":"masked text"}`, second, op, result, pid, exe, quoted))
	}
	id := strings.Repeat("a", 32)
	entries := []json.RawMessage{
		entry(1, "mask-text", "ok", "/usr/bin/claimtag", 7),
		entry(2, "mask-text", "ok", "/usr/bin/claimtag", 7),
		entry(3, "mask-text", "ok", "/usr/bin/claimtag", 7),
		entry(4, "mask-text", "ok", "/usr/bin/claimtag", 7, id), // it found something
		entry(5, "mask-text", "ok", "/usr/bin/claimtag", 8),     // another program
		json.RawMessage(`broken`),
		entry(6, "reveal", "refused", "/usr/bin/claimtag", 8),
		entry(7, "mask-text", "ok", "/usr/bin/claimtag", 7),
		entry(8, "mask-text", "ok", "/usr/bin/claimtag", 7),
	}
	want := []string{
		"2026-12-27T05:10:03\tmask-text\tok\tclaimtag (7)\t-\tmasked text (3 times)",
		"2026-12-27T05:10:04\tmask-text\tok\tclaimtag (7)\tSTRIPE_KEY\tmasked text",
		"2026-12-27T05:10:05\tmask-text\tok\tclaimtag (8)\t-\tmasked text",
		"2026-12-27T05:10:06\treveal\trefused\tclaimtag (8)\t-\tmasked text",
		"2026-12-27T05:10:08\tmask-text\tok\tclaimtag (7)\t-\tmasked text (2 times)",
	}
	got := logRows(entries, map[string]string{id: "STRIPE_KEY"})
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("the lines:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
