package main

import "testing"

func TestParseEnv(t *testing.T) {
	in := "# a comment\n\nAPP_NAME=demo\nexport API_TOKEN = \"FAKE-token-value\"\nDB_PASSWORD='FAKE pass with spaces'\r\nEMPTY=\nnot a line\n  SPACED_KEY=FAKE=with=equals  \n"
	got := parseEnv([]byte(in))
	want := []envEntry{
		{"APP_NAME", []byte("demo")},
		{"API_TOKEN", []byte("FAKE-token-value")},
		{"DB_PASSWORD", []byte("FAKE pass with spaces")},
		{"EMPTY", nil},
		{"SPACED_KEY", []byte("FAKE=with=equals")},
	}
	if len(got) != len(want) {
		t.Fatalf("%d entries, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i].Name != want[i].Name || string(got[i].Value) != string(want[i].Value) {
			t.Errorf("entry %d: %s=%q, want %s=%q", i, got[i].Name, got[i].Value, want[i].Name, want[i].Value)
		}
	}
}

func TestLooksSecret(t *testing.T) {
	for name, want := range map[string]bool{
		"STRIPE_API_KEY": true, "DB_PASSWORD": true, "GITHUB_TOKEN": true, "client_secret": true,
		"APP_NAME": false, "PORT": false, "LOG_LEVEL": false,
	} {
		if got := looksSecret(envEntry{Name: name, Value: []byte("x")}); got != want {
			t.Errorf("%s: %v", name, got)
		}
	}
	// A plain name with a value in a well-known key format is still offered.
	if !looksSecret(envEntry{Name: "THING", Value: []byte("gh" + "p_FAKEEXAMPLEFAKEEXAMPLEFAKEEXAMPLE0000")}) {
		t.Error("a value in a known key format was not offered")
	}
}
