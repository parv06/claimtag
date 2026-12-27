package main

import (
	"strings"
	"testing"
)

// What is read and written back without a change is the same text, whatever
// the order of its keys, its indentation and its numbers.
func TestSettingsFileStaysAsItWas(t *testing.T) {
	for name, text := range map[string]string{
		"two spaces": "{\n  \"zeta\": 1,\n  \"alpha\": {\n    \"b\": [\n      1,\n      \"x\"\n    ],\n    \"a\": {}\n  },\n  \"none\": [],\n  \"nil\": null,\n  \"no\": false\n}\n",
		"four":       "{\n    \"b\": 1,\n    \"a\": [\n        2\n    ]\n}\n",
		"tabs":       "{\n\t\"b\": 1,\n\t\"a\": {\n\t\t\"c\": 2\n\t}\n}\n",
		"numbers":    "{\n  \"big\": 12345678901234567890,\n  \"one\": 1.0,\n  \"e\": 1e-7\n}\n",
		"a command":  "{\n  \"command\": \"a && b > c 2>&1 | d <e\",\n  \"text\": \"é ü 日本 \\\\ \\\" \\t\"\n}\n",
		"windows":    "{\r\n  \"b\": 1,\r\n  \"a\": 2\r\n}\r\n",
		"a mark":     "\xef\xbb\xbf{\n  \"b\": 1\n}\n",
		"empty":      "{}\n",
	} {
		doc, err := readObject([]byte(text))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		out, err := writeObject(doc, []byte(text))
		if err != nil || string(out) != text {
			t.Errorf("%s: %v\n%q\n%q", name, err, text, out)
		}
	}
	if doc, err := readObject(nil); err != nil || len(doc.keys) != 0 {
		t.Errorf("an empty file: %v %v", doc, err)
	}
	for name, text := range map[string]string{
		"a comment":    "{\n  // mine\n  \"a\": 1\n}",
		"a last comma": "{\"a\": 1,}",
		"a list":       "[1]",
		"two":          "{} {}",
		"cut off":      "{\"a\": {",
		"not UTF-8":    "{\"a\": \"\xff\xfe\"}",
		"very deep":    strings.Repeat(`{"a":`, 300) + "1" + strings.Repeat("}", 300),
	} {
		if doc, err := readObject([]byte(text)); err == nil {
			t.Errorf("%s was read as %v", name, doc)
		}
	}
}

func TestRenew(t *testing.T) {
	read := func(text string) []any {
		doc, err := readObject([]byte(`{"l":` + text + `}`))
		if err != nil {
			t.Fatal(err)
		}
		return doc.get("l").([]any)
	}
	show := func(v []any) string {
		out, _ := writeObject(obj("l", append([]any{}, v...)), nil)
		return strings.Join(strings.Fields(string(out)), "")
	}
	mine := []any{obj("new", 1)}
	for name, c := range map[string]struct {
		old, want string
		had       bool
	}{
		"nothing there":    {`[]`, `{"l":[{"new":1}]}`, false},
		"others alone":     {`[{"command":"./fmt.sh"}]`, `{"l":[{"command":"./fmt.sh"},{"new":1}]}`, false},
		"ours between":     {`[{"command":"a"},{"command":"claimtag hook --agent x"},{"command":"b"}]`, `{"l":[{"command":"a"},{"new":1},{"command":"b"}]}`, true},
		"ours twice":       {`[{"command":"claimtag hook --agent x"},{"command":"'/opt/my tools/claimtag' hook --agent x"}]`, `{"l":[{"new":1}]}`, true},
		"in a group":       {`[{"matcher":"*","hooks":[{"command":"claimtag","args":["hook","--agent","x"]}]}]`, `{"l":[{"new":1}]}`, true},
		"in a shared one":  {`[{"matcher":"*","hooks":[{"command":"a"},{"command":"claimtag","args":["hook","--agent","x"]}]}]`, `{"l":[{"new":1},{"matcher":"*","hooks":[{"command":"a"}]}]}`, true},
		"another claimtag": {`[{"command":"claimtag scan --staged"},{"command":"echo claimtag"}]`, `{"l":[{"command":"claimtagscan--staged"},{"command":"echoclaimtag"},{"new":1}]}`, false},
		"it only names us": {`[{"command":"./log.sh","statusMessage":"runs after claimtag hook --agent x"}]`, `{"l":[{"command":"./log.sh","statusMessage":"runsafterclaimtaghook--agentx"},{"new":1}]}`, false},
		"in two places":    {`[{"command":"echo claimtag","note":"hook --agent x"}]`, `{"l":[{"command":"echoclaimtag","note":"hook--agentx"},{"new":1}]}`, false},
		"our folder":       {`[{"command":"/src/claimtag/bin/notify hook --agent x"}]`, `{"l":[{"command":"/src/claimtag/bin/notifyhook--agentx"},{"new":1}]}`, false},
		"two commands":     {`[{"command":"claimtag scan; notify hook --agent x"}]`, `{"l":[{"command":"claimtagscan;notifyhook--agentx"},{"new":1}]}`, false},
		"other names":      {`[{"command":"C:\\Tools\\Claimtag.exe hook --agent x"},{"command":"'/tmp/claimtag (1)' hook --agent x"},{"args":["hook","--agent","x"],"exec":"/opt/claimtag-0.2"}]`, `{"l":[{"new":1}]}`, true},
		"Kiro's form":      {`[{"name":"claimtag-prompt","action":{"type":"command","command":"claimtag hook --agent kiro"}}]`, `{"l":[{"new":1}]}`, true},
		"Copilot's form":   {`[{"bash":"claimtag hook --agent copilot","powershell":"claimtag hook --agent copilot"}]`, `{"l":[{"new":1}]}`, true},
	} {
		got, had := renew(read(c.old), mine)
		if show(got) != c.want || had != c.had {
			t.Errorf("%s: %v\n  %s\n  %s", name, had, show(got), c.want)
		}
	}
}
