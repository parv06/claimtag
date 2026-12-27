//go:build ignore

// This program stands in for claimtag in the tests of the plugin files. What it
// does depends on the name of the folder that a question comes from. It writes
// down every question in that folder.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"
)

func main() {
	if os.Getenv("STANDIN") == "deaf" { // ends without reading the question
		fmt.Print(`{"note":"deaf"}`)
		return
	}
	raw, err := io.ReadAll(os.Stdin)
	var question map[string]any
	if err != nil || json.Unmarshal(raw, &question) != nil {
		os.Exit(4)
	}
	cwd, _ := question["cwd"].(string)
	line, _ := json.Marshal(map[string]any{"args": os.Args[1:], "pid": os.Getpid(), "question": json.RawMessage(raw)})
	if f, err := os.OpenFile(filepath.Join(cwd, "questions"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
		f.Write(append(line, '\n'))
		f.Close()
	}

	event := question["event"]
	mode := filepath.Base(cwd)
	switch mode {
	case "silent":
		return
	case "fail":
		fmt.Print(`{"output":"of a program that failed","text":"of a program that failed"}`)
		os.Exit(3)
	case "slow":
		time.Sleep(30 * time.Second)
		return
	case "garbage":
		fmt.Print(`{"output":`)
		return
	case "list":
		fmt.Print(`[{"output":"in a list"}]`)
		return
	}
	answer := map[string]any{}
	switch {
	case event == "session":
		answer["context"] = "GREETING"
	case mode == "warn":
		answer["warn"] = "WARNING"
	case (mode == "deny" || mode == "judge" && bytes.Contains(raw, []byte("FAKE-original"))) && event != "after":
		answer["deny"] = "REASON"
	case mode == "mask":
		for _, field := range []string{"output", "text", "files", "parts", "body", "messages", "system"} {
			if clean := masked(question[field]); !reflect.DeepEqual(clean, question[field]) {
				answer[field] = clean
				if event == "after" {
					answer["note"] = "NOTE"
				}
			}
		}
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.Encode(answer)
	os.Stdout.Write(out.Bytes())
}

// masked puts a mask in the place of the made-up secret, wherever it stands.
func masked(v any) any {
	switch v := v.(type) {
	case string:
		return strings.ReplaceAll(v, "FAKE-original", "ctag_FAKE")
	case []any:
		out := make([]any, len(v))
		for i := range v {
			out[i] = masked(v[i])
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(v))
		for name := range v {
			out[name] = masked(v[name])
		}
		return out
	}
	return v
}
