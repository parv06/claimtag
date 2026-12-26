package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestPlaceholder(t *testing.T) {
	for _, v := range []string{"", "short", "changeme-please", "<your key>", "${OTHER}", "$OTHER_VARIABLE", "xxxxxxxxxxxx", "************", "your-api-key-here", "EXAMPLE-value-1234", "TODO-fill-in-later"} {
		if !placeholder(v) {
			t.Errorf("%q was taken for a real value", v)
		}
	}
	for _, v := range []string{"hunter2hunter2", "S3cure-and-long-1234", "aB3dE6gH9jK2mN5p"} {
		if placeholder(v) {
			t.Errorf("%q was taken for a stand-in", v)
		}
	}
}

func TestEnvSecret(t *testing.T) {
	const real = "aB3dE6gH9jK2mN5p"
	yes := map[string]string{
		"DB_PASSWORD":        real,
		"API_KEY":            real,
		"SESSION_SECRET":     real,
		"GITHUB_TOKEN":       real,
		"DATABASE_URL":       "postgres://app:" + real + "@db.internal:5432/shop",
		"REDIS_URL":          "rediss://default:" + real + "@cache.internal:6379",
		"AMQP_ADDRESS":       "amqp://svc:" + real + "@mq.internal/vhost",
		"PRIVATE_KEY_PASSWD": real,
	}
	for name, v := range yes {
		if _, ok := envSecret(name, v); !ok {
			t.Errorf("%s was not taken for a secret", name)
		}
	}
	no := map[string]string{
		"APP_NAME":               "my-application",
		"AUTH_URL":               "https://login.internal/oauth/authorize",
		"TOKEN_TTL":              "3600-seconds",
		"JWT_ALGORITHM":          "HS256-with-padding",
		"NEXT_PUBLIC_API_KEY":    real,
		"STRIPE_PUBLISHABLE_KEY": real,
		"SSH_KEY_PATH":           "/home/app/.ssh/id_ed25519",
		"AWS_ACCESS_KEY_ID":      real,
		"PASSWORD":               "changeme-please",
		"AUTH_ENABLED":           "true",
		"DATABASE_URL":           "postgres://postgres:postgres@localhost:5432/dev",
		"OTHER_URL":              "postgres://app:${DB_PASSWORD}@db/shop",
		"MASKED_URL":             "postgres://app:ctag_abcdefghijklmnopqrstuvwxyz@db/shop",
		"PLAIN_URL":              "https://example.org/path?x=1",
	}
	for name, v := range no {
		if what, ok := envSecret(name, v); ok {
			t.Errorf("%s was taken for a secret (%s)", name, what)
		}
	}
	if what, _ := envSecret("DATABASE_URL", "postgres://app:"+real+"@db/shop"); !strings.Contains(what, "inside an address") || strings.Contains(what, real) {
		t.Errorf("a password in an address is reported as %q", what)
	}
}

func TestEnvFile(t *testing.T) {
	for name, want := range map[string][2]bool{
		".env": {true, true}, ".env.local": {true, true}, "prod.env": {true, true}, "config/.env.production": {true, true},
		".env.example": {true, false}, ".env.sample": {true, false}, ".env.template": {true, false},
		"environment.yml": {false, false}, "main.go": {false, false},
	} {
		env, real := envFile(name)
		if env != want[0] || real != want[1] {
			t.Errorf("%s: env file %v, real %v", name, env, real)
		}
	}
}

func TestIgnoreList(t *testing.T) {
	ig := ignoreList{"fixtures/", "*.pem", "docs/examples/*.env", "./vendor/", "testdata/keys.txt"}
	for _, p := range []string{"fixtures/a.env", "fixtures/deep/b.txt", "pkg/fixtures/c.json", "server.pem", "certs/ca.pem",
		"docs/examples/demo.env", "vendor/x/y.go", "testdata/keys.txt"} {
		if !ig.match(p) {
			t.Errorf("%s was not skipped", p)
		}
	}
	for _, p := range []string{"src/main.go", ".env", "docs/demo.env", "docs/examples/deep/demo.env", "myfixtures/a.env", "testdata/keys.txt.bak"} {
		if ig.match(p) {
			t.Errorf("%s was skipped", p)
		}
	}
}

func TestLinesAndBinary(t *testing.T) {
	data := []byte("one\ntwo\nthree")
	if lineOf(data, 0) != 1 || lineOf(data, 4) != 2 || lineOf(data, len(data)) != 3 || lineOf(data, 99) != 1 {
		t.Error("lineOf counts wrongly")
	}
	marked := allowedLines([]byte("a\nclaimtag:allow b claimtag:allow\n\nc # claimtag:allow"))
	if len(marked) != 2 || !marked[2] || !marked[4] {
		t.Errorf("the lines with the allow word are %v, want 2 and 4", marked)
	}
	if binary(data) || !binary([]byte("\x7fELF\x00\x01")) || binary([]byte("\xff\xfeA\x00=\x001\x00")) || binary([]byte("\xfe\xff\x00A\x00=\x001")) {
		t.Error("binary guesses wrongly")
	}
}

// The SARIF report is what a code scanning service reads. It must name the
// place and the rule, and it is checked here for its required fields.
func TestSARIF(t *testing.T) {
	s := &scanner{findings: []finding{
		{Path: "b/.env", Line: 3, Kind: "secret-name", What: "DB_PASSWORD"},
		{Path: "a.txt", Line: 7, Kind: "original", What: "API_KEY", Form: "base64"},
	}}
	raw, err := s.sarif()
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Version string
		Runs    []struct {
			Tool struct {
				Driver struct {
					Name  string
					Rules []struct{ ID string }
				}
			}
			Results []struct {
				RuleID    string
				Level     string
				Message   struct{ Text string }
				Locations []struct {
					PhysicalLocation struct {
						ArtifactLocation struct{ URI string }
						Region           struct{ StartLine int }
					}
				}
			}
		}
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Version != "2.1.0" || len(doc.Runs) != 1 || doc.Runs[0].Tool.Driver.Name != "claimtag" || len(doc.Runs[0].Tool.Driver.Rules) != 3 {
		t.Fatalf("header: %s", raw)
	}
	res := doc.Runs[0].Results
	if len(res) != 2 || res[0].RuleID != "claimtag/original" || res[0].Level != "error" || res[1].Level != "warning" {
		t.Fatalf("results: %+v", res)
	}
	loc := res[0].Locations[0].PhysicalLocation
	if loc.ArtifactLocation.URI != "a.txt" || loc.Region.StartLine != 7 || !strings.Contains(res[0].Message.Text, "API_KEY") {
		t.Errorf("first result: %+v", res[0])
	}
}
