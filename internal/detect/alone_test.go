package detect

import (
	"math/rand"
	"strings"
	"testing"
)

// likely returns the values that are found for sure enough to hide them.
func likely(text string, opt Options) (out []string) {
	opt.Depth = DefaultDepth
	for _, f := range Search([]byte(text), opt) {
		if f.Sure == Likely {
			out = append(out, text[f.Start:f.End])
		}
	}
	return out
}

func TestValuesWithNoName(t *testing.T) {
	const (
		key   = "Xk29dLmQ81zPqR7vTb"
		hex32 = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
	)
	for _, tc := range []struct {
		name, text string
		opt        Options
		want       string
	}{
		{"a key alone", key + "\n", Options{Is: Message}, key},
		{"with signs", "vT9#kL2$mQ7!xR4z", Options{Is: Message}, "vT9#kL2$mQ7!xR4z"},
		{"as a browser makes them", "dumvyn-9kaRfy-semkuf", Options{Is: Message}, "dumvyn-9kaRfy-semkuf"},
		{"in a file", key, Options{Name: "notes/x", Is: Whole}, key},
		{"a login in base64", "YWRtaW46WGsyOWRMbVE4MXpQcVI3dg==", Options{Is: Message}, "YWRtaW46WGsyOWRMbVE4MXpQcVI3dg=="},
		{"in a sentence", "please use " + key + " to log in", Options{Is: Message}, key},
		{"in quotes, at the end", "it is \"" + key + "\".", Options{Is: Message}, key},
		{"two of them", "old: " + key + "\nnew: q8ZrT3nLw7YbK2vHs9", Options{Is: Message}, key + " q8ZrT3nLw7YbK2vHs9"},

		// The file says it.
		{"master.key", hex32 + "\n", Options{Name: "config/master.key", Is: Whole}, hex32},
		{"a container's secret", "sunny-day-4", Options{Name: "/run/secrets/db", Is: Whole}, "sunny-day-4"},
		{"db_password.txt", "sunny-day-4\n", Options{Name: "secrets/db_password.txt", Is: Whole}, "sunny-day-4"},
		{".vault_pass", "sunny-day-4\n", Options{Name: ".vault_pass", Is: Whole}, "sunny-day-4"},
		{"a public key", hex32, Options{Name: "signing.pub.key", Is: Whole}, ""},
		{"not a value but a place", "/run/secrets/db", Options{Name: "db_password.txt", Is: Whole}, ""},
		{"to be filled in", "changeme", Options{Name: "db_password.txt", Is: Whole}, ""},

		// The command says it.
		{"a password manager", "sunny-day-4\nuser: anna\nurl: https://example.org\n", Options{Is: Secret}, "sunny-day-4"},
		{"a number", "4711081542\n", Options{Is: Secret}, "4711081542"},
		{"new passwords", key + "\nq8ZrT3nLw7YbK2vHs9\n", Options{Is: Secret}, key + " q8ZrT3nLw7YbK2vHs9"},
		{"new keys", hex32 + "\n" + strings.ToUpper(hex32), Options{Is: Secret}, hex32 + " " + strings.ToUpper(hex32)},
		{"a table", "NAME   AGE\ndb     3d\n", Options{Is: Secret}, ""},
		{"nothing", "\n", Options{Is: Secret}, ""},

		// What looks the same and is shown to everybody.
		{"a commit", "3dc9f34a7be1c09d5f2e88a4b6f1d2c3e4f5a6b7\n", Options{Is: Whole}, ""},
		{"an id", "550e8400-e29b-41d4-a716-446655440000", Options{Is: Whole}, ""},
		{"the id of a customer", "cus_NffrFeUfNV2Hib", Options{Is: Message}, ""},
		{"an advisory", "GHSA-8p7f-9p54-8m3f", Options{Is: Message}, ""},
		{"a coin's address", "1BoatSLRHtKNngkdXEeobR76b53LETtpyT", Options{Is: Message}, ""},
		{"an address", "https://example.org/Xk29dLmQ81zPqR7vTb", Options{Is: Message}, ""},
		{"a digest", "sha256:9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08", Options{Is: Whole}, ""},
		{"a digest in base64", "h1:aGonu6LTnUqDBTzHfEFTtTcU4CQ8xUOPAbkkc4ehcTk=", Options{Is: Whole}, ""},
		{"text in base64", "SGVsbG8gd29ybGQsIHRoaXMgaXMgbm90aGluZw==", Options{Is: Message}, ""},
		{"a word of a program", "Float64UpDownCounter", Options{Is: Message}, ""},
		{"words in a sentence", "set GO111MODULE=auto and look at V8jsGcDurationName or detectedAsIso8859_1", Options{Is: Message}, ""},
		{"an id in a sentence", "the request id " + key + " failed", Options{Is: Message}, ""},
		{"a field of JSON", `{"rootHash": "` + key + `"}`, Options{Is: Message}, ""},
		{"a certificate", "-----BEGIN CERTIFICATE-----\n" + key + key + "\n-----END CERTIFICATE-----", Options{Is: Message}, ""},
		{"a mask", "ctag_9k2mxq7vz4w8r3t6y1p5", Options{Is: Message}, ""},
		{"a piece of an answer", key, Options{}, ""},
		{"a sentence that a program prints", "Deployed " + key + " in 3 s", Options{Is: Whole}, ""},
		{"a log", strings.Repeat("GET / 200 12 ms\n", 200) + key, Options{Is: Message}, ""},
		{"the sum of a module", key, Options{Name: "go.sum", Is: Whole}, ""},
		{"ids of GitHub", "PRRT_kwDOLxYz1M5kWvj7F and MDEwOlJlcG9zaXRvcnkxMjk2MjY5", Options{Is: Message}, ""},
		{"an id of GitHub", "PVTI_lADOABcdE84A0uvSwMFLZDe1\n", Options{Is: Whole}, ""},
		{"an old id of GitHub", "MDQ6VXNlcjU4MzIzMQ==\n", Options{Is: Whole}, ""},
		{"a pool of users", "eu-west-1_Q1okTBGzv\n", Options{Is: Whole}, ""},
		{"a row in Airtable", "rec93CJHLS45gqIO2\n", Options{Is: Whole}, ""},
		{"a folder", "/tmp/build-1000/Xk29dLmQ81zPq", Options{Is: Whole}, ""},
		{"the name of a cache", "Linux-node-20.11-" + hex32, Options{Is: Whole}, ""},
		{"a key of that form", "Prod-API-KEY-" + hex32, Options{Is: Whole}, "Prod-API-KEY-" + hex32},
		{"a key like a folder", "/tQ8ZrT3nLw7YbK2vHs9/" + key, Options{Is: Whole}, "/tQ8ZrT3nLw7YbK2vHs9/" + key},
		{"headers", "cf-ray: 8a1b2c3d4e5f6a7b-FRA\nX-Amz-Cf-Id: " + key + key + "==\nx-amz-id-2: " + key + key + "=", Options{Is: Message}, ""},
		{"a public key", "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAI" + key + key + key + " anna@laptop", Options{Is: Message}, ""},
		{"the second half of one", "AAAAB3NzaC1yc2EAAAADAQABAAABgQC" + strings.Repeat(key, 19) + "=", Options{Is: Whole}, ""},
		{"a public key of WireGuard", "the peer's public key is " + key + key + ", and here:\nPublicKey = " + key + key, Options{Is: Message}, ""},
		{"a private key of WireGuard", "the private key is " + key + key, Options{Is: Message}, key + key},
		{"an id that is a secret", "the secret_id is " + key, Options{Is: Message}, key},
	} {
		if got := strings.Join(likely(tc.text, tc.opt), " "); got != tc.want {
			t.Errorf("%s: found %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestPrintsSecret(t *testing.T) {
	for _, c := range []string{
		"pass show mail/work", "gopass show -o db", "bw get password github", "op read op://Private/db/password", "cd x && op item get db --fields password",
		"security find-generic-password -s db -w", "secret-tool lookup service db", "vault kv get -field=password secret/db", "TOKEN=$(vault print token); echo $TOKEN",
		"aws secretsmanager get-secret-value --secret-id db --query SecretString --output text", "aws ssm get-parameter --name db --with-decryption",
		"aws configure get aws_secret_access_key", "aws ecr get-login-password", "kubectl -n shop get secret db -o jsonpath='{.data.password}' | base64 -d",
		"kubectl create token deployer", "oc whoami -t", "gcloud secrets versions access latest --secret=db", "gcloud auth print-access-token",
		"az keyvault secret show --name db --vault-name v --query value -o tsv", "az storage account keys list -n x", "doppler secrets get DB --plain",
		"heroku config:get DATABASE_URL", "gh auth token", "sops -d --extract '[\"db\"]' x.yaml", "openssl rand -hex 32", "pwgen 20 1", "wg genkey",
		"head -c 32 /dev/urandom | base64", "python3 -c 'import secrets; print(secrets.token_urlsafe(32))'",
		"node -e \"console.log(require('crypto').randomBytes(32).toString('hex'))\"", "docker exec db cat /run/secrets/db", "sudo pass show x",
		"apg -n 1", "apg", "grep -q x y && openssl rand -hex 32", "pass show x | grep -v user", "kubectl get secret db -o yaml | grep password",
	} {
		if !PrintsSecret(c) {
			t.Errorf("not seen as one that prints a secret: %s", c)
		}
	}
	for _, c := range []string{
		"ls", "git rev-parse HEAD", "docker run -d nginx", "passwd", "bypass show", "npm run stop read", "kubectl get pods", "aws s3 ls", "gh pr list",
		"vault status", "openssl version", "uuidgen", "cat README.md", "go test ./...", "gcloud config list", "az account show", "make secrets",
		"grep -rl generateSecret src", `rg -l "openssl rand" scripts | head -3`, "git grep -l 'secrets.token_hex('", "cd x && grep -rln -e 'pwgen|apg' .",
		"kubectl get secrets -o name", "kubectl -n shop get secret --output=name | wc -l", "npm ls apg-js",
	} {
		if PrintsSecret(c) {
			t.Errorf("seen as one that prints a secret: %s", c)
		}
	}
}

// Values of letters and digits, as programs make them, and how many of them
// are known for what they are with nothing beside them.
func TestHowManyWithNoNameAreFound(t *testing.T) {
	const signs = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	r := rand.New(rand.NewSource(1))
	for _, tc := range []struct{ long, alone, words int }{{16, 92, 84}, {24, 97, 92}, {32, 98, 94}, {40, 99, 96}} {
		const all = 2000
		alone, words := 0, 0
		for range all {
			v := make([]byte, tc.long)
			for i := range v {
				v[i] = signs[r.Intn(len(signs))]
			}
			alone += len(likely(string(v), Options{Is: Message}))
			words += len(likely("this one: "+string(v)+" for the shop", Options{Is: Message}))
		}
		t.Logf("%d letters and digits: alone %.1f %%, in a sentence %.1f %%", tc.long, float64(alone)*100/all, float64(words)*100/all)
		if alone*100 < all*tc.alone || words*100 < all*tc.words {
			t.Errorf("%d letters and digits: %d and %d of %d are found, want %d %% and %d %%", tc.long, alone, words, all, tc.alone, tc.words)
		}
	}
}
