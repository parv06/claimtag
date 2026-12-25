package mcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"claimtag/internal/vault"
)

type fake struct {
	list []vault.Meta
	st   Status
	err  error
}

func (f fake) List() ([]vault.Meta, error) { return f.list, f.err }
func (f fake) Status() (Status, error)     { return f.st, f.err }

func talk(t *testing.T, b Backend, lines ...string) []map[string]any {
	t.Helper()
	var out bytes.Buffer
	if err := Serve(strings.NewReader(strings.Join(lines, "\n")+"\n"), &out, b, "test"); err != nil {
		t.Fatal(err)
	}
	var answers []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("answer is not JSON: %s", line)
		}
		answers = append(answers, m)
	}
	return answers
}

func text(answer map[string]any) string {
	content := answer["result"].(map[string]any)["content"].([]any)
	return content[0].(map[string]any)["text"].(string)
}

var backend = fake{
	st: Status{Version: "test", Running: true, Secrets: 2, Broker: "127.0.0.1:7777"},
	list: []vault.Meta{
		{ID: "1", Name: "STRIPE_KEY", Mask: "ctag_aaaaaaaaaaaaaaaaaaaaaaaaaa", Binding: &vault.Binding{Alias: "stripe", Scheme: "https",
			Host: "api.stripe.com", Methods: []string{"GET", "POST"}, PathPrefix: "/v1", Header: "Authorization", HeaderScheme: "Bearer"}},
		{ID: "2", Name: "DB_PASSWORD", Mask: "ctag_bbbbbbbbbbbbbbbbbbbbbbbbbb"},
	},
}

func TestHandshakeAndToolList(t *testing.T) {
	a := talk(t, backend,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":"p","method":"ping"}`,
		`{"jsonrpc":"2.0","id":3,"method":"resources/list"}`,
		`not json`)
	if len(a) != 5 {
		t.Fatalf("%d answers, want 5 (the notification gets none)", len(a))
	}
	init := a[0]["result"].(map[string]any)
	if init["protocolVersion"] != "2025-06-18" || init["serverInfo"].(map[string]any)["name"] != "claimtag" {
		t.Errorf("initialize: %v", init)
	}
	list := a[1]["result"].(map[string]any)["tools"].([]any)
	if len(list) != 3 {
		t.Fatalf("%d tools", len(list))
	}
	for _, raw := range list {
		tl := raw.(map[string]any)
		if !strings.HasPrefix(tl["name"].(string), "claimtag_") || tl["inputSchema"].(map[string]any)["type"] != "object" {
			t.Errorf("tool: %v", tl)
		}
		if tl["annotations"].(map[string]any)["readOnlyHint"] != true {
			t.Errorf("%s is not marked read-only", tl["name"])
		}
	}
	if a[2]["id"] != "p" {
		t.Errorf("ping id: %v", a[2]["id"])
	}
	if a[3]["error"].(map[string]any)["code"].(float64) != -32601 || a[4]["error"].(map[string]any)["code"].(float64) != -32700 {
		t.Errorf("errors: %v %v", a[3], a[4])
	}
}

func TestTools(t *testing.T) {
	a := talk(t, backend,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"claimtag_list_secrets","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"claimtag_how_to_call","arguments":{"name":"STRIPE_KEY"}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"claimtag_how_to_call","arguments":{"name":"DB_PASSWORD"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"claimtag_how_to_call","arguments":{"name":"NOPE"}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"claimtag_status"}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"reveal","arguments":{"name":"STRIPE_KEY"}}}`)
	if got := text(a[0]); !strings.Contains(got, "STRIPE_KEY") || !strings.Contains(got, "ctag_bbbbbbbbbbbbbbbbbbbbbbbbbb") || !strings.Contains(got, "api.stripe.com") {
		t.Errorf("list: %s", got)
	}
	if got := text(a[1]); !strings.Contains(got, "http://127.0.0.1:7777/stripe/v1") || !strings.Contains(got, "Authorization: Bearer ctag_aaaaaaaaaaaaaaaaaaaaaaaaaa") || !strings.Contains(got, "CLAIMTAG_URL_STRIPE") {
		t.Errorf("how to call: %s", got)
	}
	if got := text(a[2]); !strings.Contains(got, "no binding") {
		t.Errorf("unbound: %s", got)
	}
	if a[3]["result"].(map[string]any)["isError"] != true {
		t.Error("an unknown name is not reported as an error")
	}
	if got := text(a[4]); !strings.Contains(got, "unlocked") || !strings.Contains(got, "2 secret(s)") {
		t.Errorf("status: %s", got)
	}
	if a[5]["error"] == nil {
		t.Error("a tool that does not exist was answered")
	}
}

func TestVaultNotRunning(t *testing.T) {
	a := talk(t, fake{err: errors.New("down")},
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"claimtag_list_secrets"}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"claimtag_status"}}`)
	if !strings.Contains(text(a[0]), "not running or is locked") || !strings.Contains(text(a[1]), "not running") {
		t.Errorf("answers: %v", a)
	}
}
