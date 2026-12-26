//go:build e2e

package e2e

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

// A secret that nobody told the vault about, in the kinds of files a
// project is made of. Each has to stop the commit it is in. The values are
// made up, and are put together here so that no scanner takes this file for
// a leak.
func TestScanStopsUnknownSecretsAtTheCommit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	key := "Zq7Lk2" + "FAKE" + "Xw9Rt4Vn8Pc3Bh6Md"
	word := "Nutmeg" + "84!FAKE"
	w := start(t)
	w.setup()
	repo, git := newRepo(t, w)
	files := map[string]struct{ text, rule string }{
		"config/app.yaml":       {"db:\n  host: db\n  password: " + word + "\n", "secret-name"},
		"config/app.json":       {`{"port": 80, "apiKey": "` + key + `"}` + "\n", "secret-name"},
		"src/client.ts":         {"const clientSecret = '" + key + "';\n", "secret-name"},
		"src/db.py":             {"conn = connect(host='db', password='" + word + "')\n", "secret-name"},
		"src/main.go":           {"package main\n\nconst dsn = \"postgres://app:" + key + "@db.shop.test/shop\"\n", "url-password"},
		"deploy.sh":             {"curl -u admin:" + word + " https://api.shop.test/v1\n", "command-login"},
		"notes.md":              {"To log in, the admin password is " + word + " for now.\n", "secret-name"},
		"docker-compose.yml":    {"services:\n  db:\n    environment:\n      POSTGRES_PASSWORD: " + word + "\n", "secret-name"},
		"k8s/secret.yaml":       {"apiVersion: v1\nkind: Secret\nmetadata:\n  name: db\nstringData:\n  login: " + key + "\n", "kube-secret"},
		"init.sql":              {"CREATE USER 'app'@'%' IDENTIFIED BY '" + word + "';\n", "sql-login"},
		"roles.sql":             {"CREATE ROLE app LOGIN PASSWORD '" + word + "';\n", "secret-name"},
		".netrc":                {"machine api.shop.test login app password " + key + "\n", "netrc"},
		"requests.http":         {"GET https://api.shop.test/v1\nAuthorization: Bearer " + key + "\n", "auth-header"},
		"people.csv":            {"name,url,password\nshop,https://shop.test," + word + "\n", "table-column"},
		"terraform/prod.tfvars": {"db_password = \"" + word + "\"\n", "secret-name"},
	}
	for name, f := range files {
		tree(t, repo, map[string]string{name: f.text})
		git("add", name)
		res := w.run("", "", "scan", "--staged", repo, "--json")
		var r struct {
			Findings []struct {
				Path, Kind, What, Rule, Sure string
				Line                         int
			}
			Possible int
		}
		if err := json.Unmarshal([]byte(res.stdout), &r); err != nil {
			t.Fatalf("%s: %v\n%s%s", name, err, res.stdout, res.stderr)
		}
		if res.code == 0 || len(r.Findings) != 1 || r.Findings[0].Path != name || r.Findings[0].Rule != f.rule || r.Findings[0].Sure != "likely" {
			t.Errorf("%s: exit %d, %s", name, res.code, res.stdout)
		}
		if out := res.stdout + res.stderr; strings.Contains(out, key) || strings.Contains(out, word) {
			t.Errorf("%s: the report holds the value", name)
		}
		git("rm", "-q", "--cached", name)
	}

	// What more often is no secret is counted, listed when asked for, and
	// never stops anything.
	tree(t, repo, map[string]string{"src/login_test.go": "package src\n\nvar password = \"" + word + "\"\n"})
	git("add", "src/login_test.go")
	res := w.run("", "", "scan", "--staged", repo)
	if res.code != 0 || !strings.Contains(res.stderr, "1 more place(s) may hold a secret") || strings.Contains(res.stdout, "login_test.go") {
		t.Errorf("a test: exit %d\n%s%s", res.code, res.stdout, res.stderr)
	}
	res = w.run("", "", "scan", "--staged", repo, "--possible")
	if res.code != 0 || !strings.Contains(res.stderr, "src/login_test.go:3: note: may be a secret") {
		t.Errorf("a test, with --possible: exit %d\n%s%s", res.code, res.stdout, res.stderr)
	}
	res = w.run("", "", "scan", "--staged", repo, "--possible", "--sarif")
	if res.code != 0 || !strings.Contains(res.stdout, `"level": "note"`) || !strings.Contains(res.stdout, `"rule": "secret-name"`) {
		t.Errorf("a test, as SARIF: exit %d\n%s%s", res.code, res.stdout, res.stderr)
	}
	// The allow word on a line speaks for that line only.
	tree(t, repo, map[string]string{"src/client.ts": "const apiKey = '" + key + "'; // claimtag:allow\nconst clientSecret = '" + key + "';\n"})
	git("add", "src/client.ts")
	if res := w.run("", "", "scan", "--staged", repo); res.code == 0 || !strings.Contains(res.stderr, "src/client.ts:2:") || strings.Contains(res.stderr, "src/client.ts:1:") {
		t.Errorf("the allow word: exit %d\n%s%s", res.code, res.stdout, res.stderr)
	}
}

// Payment cards, bank accounts and identity numbers are looked for when that
// is asked for: with the option, or with the variable that reaches the hooks.
func TestScanForNumbersOfPeople(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	w := start(t)
	w.setup()
	repo, git := newRepo(t, w)
	const card, account = "4532 0198 7654 3215", "DE10 1234 5678 0987 6543 21" // made up; the check digits are right
	tree(t, repo, map[string]string{"orders.txt": "card " + card + "\nIBAN " + account + "\n"})
	git("add", "orders.txt")
	if res := w.run("", "", "scan", "--staged", repo); res.code != 0 {
		t.Errorf("not asked for: exit %d\n%s%s", res.code, res.stdout, res.stderr)
	}
	res := w.run("", "", "scan", "--staged", repo, "--personal")
	if all := res.stdout + res.stderr; res.code == 0 || !strings.Contains(all, "orders.txt:1") || !strings.Contains(all, "a payment card number") ||
		!strings.Contains(all, "orders.txt:2") || !strings.Contains(all, "(IBAN)") || strings.Contains(all, "7654") || strings.Contains(all, "0987") {
		t.Errorf("--personal: exit %d\n%s", res.code, all)
	}
	w.extraEnv = append(w.extraEnv, "CLAIMTAG_PERSONAL=on")
	if res := w.run("", "", "scan", "--staged", repo); res.code == 0 {
		t.Errorf("CLAIMTAG_PERSONAL=on: exit 0\n%s%s", res.stdout, res.stderr)
	}
}
