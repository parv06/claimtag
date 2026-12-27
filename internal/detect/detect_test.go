package detect

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io/fs"
	"math/rand"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"claimtag/internal/pace"
)

// Every value here is made up and opens nothing. The parts of those that have
// the form of a provider's key are joined only when the test runs, so that no
// scanner takes this file for a leak.
const (
	made32 = "FAKEq7Zp2Kx9Vb4Nw8Rt6Ym3Lc5Hd1Sg" // as a program makes them
	made40 = "FAKE9f3Qz7Lm2Xc8Vb5Nt1Rk6Wp4Yj0Hs3Dg7Ua2"
	hex40  = "fa4e09c1d27b36e8a45f90bb12c7d3e8f6a10b57"
	human  = "FakeHarbor84!" // as a person makes them
)

func b64(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

var pem = "-----BEGIN " + "RSA PRIVATE KEY-----\n" + strings.Repeat("FAKEq7Zp2Kx9Vb4Nw8Rt6Ym3Lc5Hd1SgMIIEow+/IBAAKCAQEAx8Vb4Nw8Rt6Y\n", 4) + "-----END " + "RSA PRIVATE KEY-----"

// found are texts with one secret in them. value is what has to be found, to
// the letter.
var found = []struct {
	what, file, text, value, rule string
	sure                          Sure
}{
	// ---- under a name -------------------------------------------------------
	{"a word as a password in .env", ".env", "DB_PASSWORD=harborfakenutmeg\n", "harborfakenutmeg", "secret-name", Likely},
	{"a sentence as a password in .env", ".env", "SESSION_SECRET=fake keyboard cat\n", "fake keyboard cat", "secret-name", Likely},
	{"a comment after the value", ".env", "API_SECRET=" + human + " # rotate in May\n", human, "secret-name", Likely},
	{"an example file", ".env.example", "API_SECRET=" + made32 + "\n", made32, "secret-name", Possible},
	{"a test's own .env", ".env.test.local", "TEST_DB_PASSWORD=" + human + "\n", human, "secret-name", Likely},
	{"Rails", ".env", "SECRET_KEY_BASE=" + made40 + "\n", made40, "secret-name", Likely},
	{"Rails, not in .env", "a.yml", "production:\n  secret_key_base: " + made40 + "\n", made40, "secret-name", Likely},
	{"the kind of secret first", "a.sh", "export TOKEN_GITHUB=" + made40 + "\n", made40, "secret-name", Likely},
	{"for which system", ".env", "DB_PASSWORD_PROD=" + human + "\n", human, "secret-name", Likely},
	{"KEY alone", ".env", "KEY=" + made40 + "\n", made40, "secret-name", Likely},
	{"address with a name", ".env", "DATABASE_URL=postgres://app:" + human + "@db/shop\n", human, "url-password", Likely},
	{"bytes of Go", "main.go", `var jwtKey = []byte("` + made32 + `")`, made32, "secret-name", Likely},
	{"a buffer of Node", "a.js", `const secret = Buffer.from('` + made32 + `', 'utf8')`, made32, "secret-name", Likely},
	{"a class around it", "a.py", `db_password = SecretStr("` + human + `")`, human, "secret-name", Likely},
	{"a default of getenv", "a.py", `os.getenv("DB_PASSWORD", "` + human + `")`, human, "secret-name", Likely},
	{"an array of C", "a.c", `char password[32] = "` + human + `";`, human, "secret-name", Likely},
	{"a raw text of Python", "a.py", `API_KEY = r'` + made32 + `'`, made32, "secret-name", Likely},
	{"three quotation marks", "a.py", `API_KEY = """` + made32 + `"""`, made32, "secret-name", Likely},
	{"a list", "a.json", `{"tokens": ["` + made32 + `"]}`, made32, "secret-name", Likely},
	{"the line below, YAML", "a.yaml", "db:\n  password: |\n    " + human + "\n", human, "secret-name", Likely},
	{"the line below, folded", "a.yaml", "db:\n  password: >-\n    " + human + "\n  port: 1\n", human, "secret-name", Likely},
	{"CDATA", "a.xml", "<password><![CDATA[" + human + "]]></password>", human, "secret-name", Likely},
	{"XML with a prefix", "a.xml", "<db:password>" + human + "</db:password>", human, "secret-name", Likely},
	{"npm", ".npmrc", "//registry.shop.test/:_authToken=" + made32 + "\n", made32, "secret-name", Likely},
	{"PowerShell", "a.ps1", `$env:API_TOKEN = "` + made32 + `"`, made32, "secret-name", Likely},
	{"Windows", "a.bat", "set API_TOKEN=" + made32 + "\r\n", made32, "secret-name", Likely},
	{"Redis", "redis.conf", "requirepass " + made32 + "\n", made32, "secret-name", Likely},
	{"key in an address", "", "https://maps.shop.test/api?key=" + made40 + "&q=1", made40, "secret-name", Likely},
	{"German", "", "Das Passwort lautet " + human + " und gilt bis Mai.", human, "secret-name", Likely},
	{"German, a colon", "", "Kennwort: " + human, human, "secret-name", Likely},
	{"French", "", "mot de passe : " + human, human, "secret-name", Likely},
	{"Spanish", "", "la contraseña es " + human + ".", human, "secret-name", Likely},
	{"Portuguese", "", "senha: " + human, human, "secret-name", Likely},
	{"Polish", "", "hasło = " + human, human, "secret-name", Likely},
	{"Turkish", "", "Şifre: " + human, human, "secret-name", Likely},
	{"Russian", "", "Пароль: " + human, human, "secret-name", Likely},
	{"Russian, a dash", "", "пароль — " + human, human, "secret-name", Likely},
	{"English, words between", "", "the password for the test database: " + human, human, "secret-name", Likely},
	{"English, in a comment", "a.go", "x := 1 // the password is " + human, human, "secret-name", Likely},
	{"Ukrainian", "", "Пароль від бази: " + human, human, "secret-name", Likely},
	{"Chinese", "", "密码：" + human, human, "secret-name", Likely},
	{"Japanese", "", "パスワード: " + human, human, "secret-name", Likely},
	{"Korean", "", "비밀번호: " + human, human, "secret-name", Likely},
	{"Hindi", "", "पासवर्ड: " + human, human, "secret-name", Likely},

	// ---- in a form of its own -----------------------------------------------
	{"address", "a.py", `u = "postgres://app:` + human + `@db.shop.test:5432/x"`, human, "url-password", Likely},
	{"address, a / in the password", "", "amqp://app:Fake/Harbor84!@mq.shop.test/", "Fake/Harbor84!", "url-password", Likely},
	{"address with a token", "", "git clone https://" + made40 + "@git.shop.test/x.git", made40, "url-token", Likely},
	{"address with a token, GitHub's way", "", "https://" + made40 + ":x-oauth-basic@git.shop.test/x.git", made40, "url-token", Likely},
	{"Basic", "", "Authorization: Basic " + b64("anna:"+human), b64("anna:" + human), "auth-header", Likely},
	{"Bearer", "a.sh", `curl -H "Authorization: Bearer ` + made40 + `" https://api.shop.test`, made40, "auth-header", Likely},
	{"Bearer in JSON", "a.json", `{"headers": {"Authorization": "Bearer ` + made40 + `"}}`, made40, "auth-header", Likely},
	{"Bearer alone", "", "use Bearer " + made40 + " for now", made40, "auth-header", Likely},
	{"cookie", "", "Cookie: theme=dark; sessionid=" + made40 + "; lang=en", made40, "cookie", Likely},
	{"Docker", "config.json", `{"auths": {"ghcr.shop.test": {"auth": "` + b64("anna:"+human) + `"}}}`, b64("anna:" + human), "packed-login", Likely},
	{".netrc", ".netrc", "machine api.shop.test\n  login anna\n  password " + human + "\n", human, "netrc", Likely},
	{"a line for a .netrc in quotes", "a.md", "write `machine api.shop.test login anna password " + human + "`: that is all", human, "netrc", Likely},
	{"a line for a .netrc in a command", "a.sh", `echo "machine api.shop.test login anna password ` + human + `">>~/.netrc`, human, "netrc", Likely},
	{".pgpass", ".pgpass", "# host:port\ndb:5432:*:app:" + human + "\n", human, "pgpass", Likely},
	{".netrc, a bad password", ".netrc", "machine api.shop.test login anna password harborlantern\n", "harborlantern", "netrc", Likely},
	{".pgpass, a bad password", ".pgpass", "db:5432:*:app:harborlantern\n", "harborlantern", "pgpass", Likely},
	{"SQL", "a.sql", "CREATE USER app IDENTIFIED BY '" + human + "';", human, "sql-login", Likely},
	{"SQL with a plugin", "a.sql", "ALTER USER app IDENTIFIED WITH mysql_native_password BY '" + human + "';", human, "sql-login", Likely},
	{"Kubernetes", "a.yaml", "kind: Secret\ndata:\n  smtp: " + b64(human) + "\n", b64(human), "kube-secret", Likely},
	{"Kubernetes, plain", "a.yaml", "apiVersion: v1\nkind: Secret\nstringData:\n  smtp: " + human + "\n", human, "kube-secret", Likely},
	{"Kubernetes, JSON", "a.json", "{\n  \"kind\": \"Secret\",\n  \"data\": {\n    \"smtp\": \"" + b64(human) + "\"\n  }\n}\n", b64(human), "kube-secret", Likely},
	{"JSON Web Key", "a.json", `{"kty":"EC","crv":"P-256","x":"AA","y":"BB","d":"` + made40 + `"}`, made40, "web-key", Certain},
	{"PuTTY", "a.ppk", "PuTTY-User-Key-File-3: ssh-ed25519\nPrivate-Lines: 1\n" + made40 + "=\nPrivate-MAC: 00\n", made40 + "=\n", "putty-key", Certain},
	{"hash", "", "root:$6$FAKEsalt$" + strings.Repeat("aB3./", 17) + "x:19000:", "$6$FAKEsalt$" + strings.Repeat("aB3./", 17) + "x", "password-hash", Possible},
	{"both halves of an AWS key", "", "AKIA" + "FAKEFAKEFAKEFAKE\n" + made40, made40, "aws-secret", Likely},

	// ---- on a command line ----------------------------------------------------
	{"curl", "a.sh", "curl -s -u anna:" + human + " https://shop.test", human, "command-login", Likely},
	{"curl, long", "a.sh", "curl --user 'anna:" + human + "' https://shop.test", human, "command-login", Likely},
	{"mysql", "a.sh", "mysqldump -u root -p'" + human + "' shop", human, "command-login", Likely},
	{"sshpass", "", "sshpass -p" + human + " ssh a@b", human, "command-login", Likely},
	{"docker", "a.yml", "  - run: docker login -u bot -p " + human + " ghcr.shop.test", human, "command-login", Likely},
	{"redis-cli", "", "redis-cli -h c -a " + made32 + " ping", made32, "command-login", Likely},
	{"openssl", "a.sh", "openssl enc -aes-256-cbc -pass pass:" + human + " -in a", human, "command-login", Likely},
	{"keytool", "a.sh", "keytool -list -storepass " + human, human, "command-login", Likely},
	{"smbclient", "a.sh", "smbclient //s/x -U anna%" + human, human, "command-login", Likely},
	{"over two lines", "a.sh", "mysql -u root \\\n  -p" + human + " shop", human, "command-login", Likely},
	{"chpasswd", "Dockerfile", "RUN echo 'root:" + human + "' | chpasswd", human, "command-login", Likely},
	{"sudo", "a.sh", "echo " + human + " | sudo -S apt update", human, "command-login", Likely},

	// ---- in a table ------------------------------------------------------------
	{"exported passwords", "passwords.csv", "name,url,username,password\nShop,https://shop.test,anna," + human + "\n", human, "table-column", Likely},
	{"exported, in quotation marks", "x.csv", "\"name\",\"password\",\"note\"\n\"Shop\",\"" + human + "\",\"a, b\"\n", human, "table-column", Likely},
	{"a word in an exported table", "x.csv", "user;password\nanna;harbor77nutmeg\n", "harbor77nutmeg", "table-column", Likely},
	{"Markdown", "a.md", "| user | password |\n|---|---|\n| anna | `" + human + "` |\n", human, "table-column", Likely},
	// names that stand over something harmless as well
	{"a password that begins like a path", "a.config", `connectionString="Server=db;Uid=app;Pwd=/` + human + `;"`, "/" + human, "secret-name", Likely},
	{"a primary key of Azure", "a.json", `{"primaryKey": "` + made32 + `"}`, made32, "secret-name", Likely},
	{"a key for checksums", ".env", "PAY_CHECKSUM_KEY=" + made32 + "\n", made32, "secret-name", Likely},
	{"a signing key", "a.yaml", "signingKey: " + hex40 + "\n", hex40, "secret-name", Likely},

	// ---- keys with a form ------------------------------------------------------
	{"private key, all of it", "", "x\n" + pem + "\ny", pem, "format/private-key", Certain},
	{"private key in JSON", "", `{"key": "` + strings.ReplaceAll(pem, "\n", `\n`) + `"}`, strings.ReplaceAll(pem, "\n", `\n`), "format/private-key", Certain},
	{"private key without its end", "", pem[:200], pem[:200], "format/private-key", Certain},
	{"first line of a private key", "a.go", `if strings.HasPrefix(s, "-----BEGIN ` + `RSA PRIVATE KEY-----") {`, "-----BEGIN " + "RSA PRIVATE KEY", "format/private-key", Possible},
	{"GitHub", "", "t = gh" + "p_FAKEfakeFAKEfakeFAKEfakeFAKEfake0000", "gh" + "p_FAKEfakeFAKEfakeFAKEfakeFAKEfake0000", "format/github-token", Likely},
}

func TestFound(t *testing.T) {
	for _, c := range found {
		t.Run(c.what, func(t *testing.T) {
			finds := Search([]byte(c.text), Options{Name: c.file, Depth: DefaultDepth})
			var got []string
			for _, f := range finds {
				v := c.text[f.Start:f.End]
				got = append(got, fmt.Sprintf("%s %s %q", f.Rule, f.Sure, v))
				if v == c.value && f.Rule == c.rule && f.Sure == c.sure {
					return
				}
			}
			t.Errorf("%q\n want %s %s %q\n got  %s", c.text, c.rule, c.sure, c.value, strings.Join(got, "\n      "))
		})
	}
}

// quiet are lines from programs, settings and notes in which a search by name
// or by shape goes wrong. None holds a secret.
var quiet = []struct{ file, text string }{
	// a value that is kept somewhere else
	{".env", "DB_PASSWORD=${DB_PASSWORD}\nAPI_KEY=$API_KEY\nTOKEN=\nSECRET=\"\"\nKEY='{{ vault_key }}'\n"},
	{".env", "DB_PASSWORD=ctag_0123456789abcdefghijklmnop\n"},
	{".env", "API_KEY=your-api-key-here\nSECRET_KEY=changeme\nTOKEN=<paste it here>\nPASSWORD=********\nPASSPHRASE=xxxxxxxxxxxx\n"},
	{".env", "STRIPE_KEY=sk_" + "live_" + strings.Repeat("x", 24) + "\nAWS_ACCESS_KEY_ID=AKIA" + strings.Repeat("X", 16) + "\n"},
	{"", "Say in the README: export GITHUB_TOKEN=ghp_" + strings.Repeat("x", 36) + ", and OPENAI_API_KEY=sk-proj-" + strings.Repeat("x", 40)},
	{".env", "KEY_FILE=/etc/ssl/private/app.key\nTOKEN_URL=https://login.shop.test/oauth/token\nTOKEN_TTL=3600\nPASSWORD_MIN_LENGTH=12\nAUTH_ENABLED=true\n"},
	{".env", "DB_PASSWORD=op://Private/db/password\nAWS_SECRET=arn:aws:secretsmanager:eu-west-1:1:secret:db\n"},
	{"a.yml", "password: ${{ secrets.DB_PASSWORD }}\ntoken: !vault |\n  $ANSIBLE_VAULT;1.1;AES256\nsecretName: db-login\nkey: {{ .Values.key }}\n"},
	{"a.yaml", "env:\n  - name: DB_PASSWORD\n    valueFrom:\n      secretKeyRef:\n        name: db\n        key: password\n"},
	{"a.js", `const token = process.env.API_TOKEN; const key = config.get("app.secret.key"); const password = req.body.password;`},
	{"a.js", `localStorage.getItem("access_token"); getToken("https://management.azure.test/.default"); headers["X-Auth-Token"]`},
	{"a.py", `password = os.environ["DB_PASSWORD"]; password = getpass.getpass("Password for the database: ")`},
	{"a.go", "type Login struct {\n\tPassword string `json:\"password,omitempty\"`\n\tAPIKey string `yaml:\"apiKey\"`\n}\n"},
	{"a.go", `return fmt.Errorf("password %q is wrong for %s", p, user)`},
	{"a.java", `private static final String TOKEN_HEADER = "X-Csrf-Token"; @Value("${db.password}") String password;`},
	{"a.tf", `password = var.db_password` + "\n" + `secret_id = data.aws_secretsmanager_secret.db.id`},
	{"a.sh", `export TOKEN=$(cat /run/token); mysql -u root -p"$PASS" shop; curl -u "$USER:$PASS" https://shop.test`},
	{"a.sh", "docker run -p 8080:80 nginx; ssh -p 2222 host; mkdir -p build/out; mysql -p shop < a.sql; curl -u anna https://shop.test"},
	// labels and texts
	{"de.json", `{"password": "Passwort", "forgotPassword": "Passwort vergessen?", "token": "Token", "passwordHint": "Mindestens 12 Zeichen"}`},
	{"es.json", `{"password": "Contraseña", "newPassword": "Nueva contraseña", "secretKey": "Clave secreta"}`},
	{".env", "JWT_SECRET=generate-with-openssl-rand-hex-32\nAUTH_SECRET=openssl rand -base64 32\n"},
	{"es.json", `{"password": "Contraseña*", "secretKey": "Clave secreta *"}`},
	{"de.json", `{"password": "Kennwort*", "newPassword": "Neues Kennwort*", "apiKey": "API-Schlüssel:"}`},
	{"ru.json", `{"password": "Пароль", "enterPassword": "Введите пароль"}`},
	{"a.html", `<label for="password">Password</label><input type="password" name="password" placeholder="Enter your password" autocomplete="current-password">`},
	{"a.css", ".password-field { color: #a1b2c3 } .token.keyword { color: red }"},
	{"", "Password must be at least 8 characters. The password is wrong. My password is not working, please reset the token."},
	{"", "I lost my API key, how do I get a new one? The secret is to keep it simple. Token usage: 1234 tokens"},
	{"", "He said the password was changed yesterday and the key is under the mat."},
	{"a.md", "| Option | Type | Default |\n|---|---|---|\n| `password` | string | none |\n| `token` | string | |\n"},
	{"a.md", "| Key | Action |\n|---|---|\n| Ctrl+K | search |\n| Shift+F10 | menu |\n"},
	{"a.md", "| User | Password |\n|---|---|\n| anna | see 1Password |\n| ben | min. 8 characters |\n"},
	// names that only look like one
	{"a.json", `{"tokenizer": "cl100k_base", "keyboard": "us-intl-2024", "monkey": "george12345", "passive": "true12345678", "author": "anna12345678"}`},
	{"a.yaml", "primaryKey: user_id_2024\nkeyPrefix: cache_v2_2024\npublicKey: MFkwEwYHKoZIzj0CAQYIKoZIzj0DAQcDQgAE\nkeyId: 2024-key-01\nsortKey: created_at_2\n"},
	{"a.json", `{"token_endpoint": "https://login.shop.test/token", "token_type": "Bearer", "expires_in": 3600, "token_count": 81920}`},
	{"a.toml", "[tokens]\nmax = 200000\nmodel = \"claude-opus-5-6\"\n"},
	{"a.json", `{"primary_key": "550e8400-e29b-41d4-a716-446655440000", "sort_key": "2026-12-27#0001", "secondaryKey": "550E8400-E29B-41D4-A716-446655440001"}`},
	// digests, ids and the like
	{"a.yaml", "annotations:\n  checksum/secret: " + strings.Repeat("971766d645aa73e9", 4) + "\n  checksum/config: " + strings.Repeat("0b1766d645aa73e9", 4) + "\n"},
	{"a.txt", `ssh_key_fingerprint = "SHA256:+DiY3wvvV6TuJJhbpZisF/zLDA0zPMSvHdkr4UvCOqU"` + "\nhost_key: SHA256:+DiY3wvvV6TuJJhbpZisF/zLDA0zPMSvHdkr4UvCOqU\n"},
	{"a.txt", "key_thumbprint=" + strings.Repeat("8e5fA6305a", 4) + "\nGPG_KEY=" + strings.Repeat("7169605F62", 4) + "\nPYTHON_VERSION=3.12.4\n"},
	{".gitconfig", "[user]\n\tname = Anna\n\tsigningkey = 3AA5C34371567BD2\n[commit]\n\tgpgsign = true\n"},
	{"a.yaml", "kind: SealedSecret\nspec:\n  encryptedData:\n    password: AgB" + strings.Repeat("y3i4OJSWK+PiTySYZZA9rO43cGDEqZp2", 24) + "\n"},
	{"", "PWD=/Users/anna/Projects/shop\nHOME=/Users/anna\n"},
	{"", "HOME=/home/anna\nPWD=/workspace\nSHLVL=1\n"},
	{"a.json", `{"InstanceId": "i-0a1b2c3d4e5f67890", "ClientToken": "6f1d7a84-e1b2-43d4-9a6f-7b8c0d1e2f3a"}`},
	{"a.log", "INFO [main] Auth - token=com.acme.Token@6d06d69c user=anna\n"},
	{"", "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="},
	// lines of tests and examples in what a search, a diff or "head" shows
	{"", "src/auth/login.test.ts:3:  const password = '" + human + "'\ntests/api/conftest.py-12-    token = '" + made32 + "'\n"},
	{"", "diff --git a/web/login_test.go b/web/login_test.go\n--- a/web/login_test.go\n+++ b/web/login_test.go\n@@ -1,2 +1,2 @@\n-\tpassword := \"" + human + "\"\n+\tpassword := \"" + human + "2\"\n"},
	{"", "==> examples/config.yaml <==\npassword: " + human + "\n"},
	{"package-lock.json", `{"integrity": "sha512-` + b64(strings.Repeat("fake digest ", 5)) + `", "token": "` + made40 + `"}`},
	{"a.sum", "claimtag.test/x v1.2.3 h1:" + b64("fake digest fake digest fake dig") + "\n"},
	{"", "commit fa4e09c1d27b36e8a45f90bb12c7d3e8f6a10b57\nAuthor: Anna <anna@shop.test>"},
	{"", "https://shop.test/a?id=fa4e09c1-d27b-46e8-a45f-90bb12c7d3e8&page=2#key=1"},
	{"a.txt", "user@shop.test:22 http://shop.test:8080/path@2x.png https://shop.test/@anna/post ssh://git@shop.test/x.git"},
	{"a.xml", "<password></password><token/><apiKey>YOUR_API_KEY</apiKey>"},
	{"a.go", "// It reads \"machine NAME login USER password PASSWORD\": the pairs stand in any order."},
	{"a.md", "Write a line (machine HOST login USER password PASSWORD), or `machine HOST login USER password YOUR_PASSWORD`."},
	{"", "Authorization: Bearer <token>\nAuthorization: Bearer $TOKEN\nAuthorization: Bearer YOUR_TOKEN\nAuthorization: Basic <credentials>"},
	{"a.sql", "CREATE USER app IDENTIFIED BY '${DB_PASSWORD}'; ALTER USER postgres WITH PASSWORD 'postgres';"},
	{"a.csv", "name,token_count,password_policy\nanna,1200,strict-2024\n"},
	{"a.yaml", "kind: ConfigMap\ndata:\n  smtp: mail.shop.test\n---\nkind: Secret\nmetadata:\n  name: db\ndata:\n  username: " + b64("admin") + "\n"},
}

func TestQuiet(t *testing.T) {
	for _, c := range quiet {
		for _, f := range Search([]byte(c.text), Options{Name: c.file, Depth: DefaultDepth}) {
			if f.Sure >= Likely {
				t.Errorf("%s: %q\n found %q under %q by %s, %s", c.file, c.text, c.text[f.Start:f.End], f.Under, f.Rule, f.Sure)
			}
		}
	}
}

// TestPlaces packs a text with a secret in it in every way that is opened,
// and checks that the place that comes back holds the secret, and little more.
func TestPlaces(t *testing.T) {
	line := "DB_HOST=db\nAPI_SECRET=" + made32 + "\nPORT=80\n"
	utf16le := func(s string) string {
		b := []byte{0xff, 0xfe}
		for _, u := range utf16.Encode([]rune(s)) {
			b = append(b, byte(u), byte(u>>8))
		}
		return string(b)
	}
	zipped := func(s string) string {
		var b bytes.Buffer
		w := gzip.NewWriter(&b)
		w.Write([]byte(s))
		w.Close()
		return b.String()
	}
	for _, c := range []struct{ form, text, holds string }{
		{"", line, made32},
		{"utf16", utf16le(line), utf16le(made32)[2:]},
		{"base64", "x " + b64(line) + " y", b64(line)[32:72]},
		{"hex", "x " + hex.EncodeToString([]byte(line)) + " y", hex.EncodeToString([]byte(made32))},
		{"base64>base64", "x " + b64(b64(line)) + " y", ""},
		{"escape", `{"a": "` + strings.ReplaceAll(strings.ReplaceAll(line, "=", `\u003d`), "\n", `\n`) + `"}`, made32},
		{"gzip", zipped(line), ""},
		{"base64>gzip", b64(zipped(line)), ""},
	} {
		t.Run(c.form, func(t *testing.T) {
			var got []string
			for _, f := range Search([]byte(c.text), Options{Name: "a.reg", Depth: 2}) {
				piece := c.text[f.Start:f.End]
				got = append(got, fmt.Sprintf("%q by %s in %q at %d..%d", piece, f.Rule, f.Form, f.Start, f.End))
				if f.Sure >= Likely && f.Form == c.form && strings.Contains(piece, c.holds) {
					return
				}
			}
			t.Errorf("want a find in %q that holds %q\ngot %s", c.form, c.holds, strings.Join(got, "\n    "))
		})
	}
	if f := Search([]byte(b64(line)), Options{}); len(f) > 0 {
		t.Errorf("at depth 0 an encoding was opened: %+v", f)
	}
}

// TestAssigned judges single settings, as 'claimtag import' and the scan of a
// .env file read them.
func TestAssigned(t *testing.T) {
	for name, value := range map[string]string{
		"DB_PASSWORD":        "harbor\nfake\nnutmeg",
		"SESSION_SECRET":     "fake keyboard cat",
		"SECRET_KEY_BASE":    made40,
		"API_KEY_PROD":       made32,
		"TOKEN_GITHUB":       made32,
		"PASSWORD_ROOT":      human,
		"KEY":                made32,
		"TEST_API_KEY":       made32,
		"DATABASE_URL":       "postgres://app:" + human + "@db/shop",
		"THING":              "gh" + "p_FAKEfakeFAKEfakeFAKEfakeFAKEfake0000",
		"GOOGLE_CREDENTIALS": `{"private_key": "` + strings.ReplaceAll(pem, "\n", `\n`) + `"}`,
	} {
		if f, ok := Assigned(name, value); !ok || f.Under != name {
			t.Errorf("%s=%q was not taken for a secret: %+v", name, value, f)
		}
	}
	for name, value := range map[string]string{
		"AUTHOR":           "Anna Example",
		"KEYBOARD":         "us-intl-variant-2",
		"MONKEY":           made32,
		"KEY":              "enter-or-space",
		"AUTH_BACKEND":     "ldap-or-local",
		"TOKEN_GITHUB_URL": "https://shop.test/token",
		"API_KEY":          "ctag_0123456789abcdefghijklmnop",
		"DB_PASSWORD":      "changeme",
		"PASSWORD_HASH":    made40,
		"DATABASE_URL":     "postgres://postgres:postgres@localhost/shop",
		"BUILD_ID":         made40,
	} {
		if f, ok := Assigned(name, value); ok {
			t.Errorf("%s=%q was taken for a secret: %+v", name, value, f)
		}
	}
	if f, _ := Assigned("DATABASE_URL", "postgres://app:"+human+"@db/shop"); f.Rule != "url-password" {
		t.Errorf("a password in an address: %+v", f)
	}
	for _, f := range Search([]byte("DATABASE_URL=postgres://app:"+human+"@db/shop\n\"url\": \"amqp://app:"+human+"@mq/x\""), Options{Name: "a.yaml"}) {
		if f.Under != "DATABASE_URL" && f.Under != "url" {
			t.Errorf("the name before an address: %+v", f)
		}
	}
}

func TestLines(t *testing.T) {
	text := "\n\nAPI_SECRET=" + made32 + "\nx\r\nB_TOKEN=" + made40 + "\n"
	finds := Search([]byte(text), Options{Name: ".env"})
	if len(finds) != 2 || finds[0].Line != 3 || finds[1].Line != 5 {
		t.Errorf("want finds in lines 3 and 5, got %+v", finds)
	}
}

// TestOnePerPlace checks what callers rely on: the finds are in order, none
// is empty, and no two overlap.
func TestOnePerPlace(t *testing.T) {
	all := strings.Builder{}
	for _, c := range found {
		all.WriteString(c.text + "\n\n")
	}
	for _, c := range quiet {
		all.WriteString(c.text + "\n\n")
	}
	check(t, []byte(all.String()), "")
	r := rand.New(rand.NewSource(7))
	for n := 0; n < 300; n++ {
		c := found[r.Intn(len(found))]
		b := []byte(c.text)
		for k := 0; k < 3; k++ { // cut, double and change pieces
			i, j := r.Intn(len(b)), r.Intn(len(b))
			if i > j {
				i, j = j, i
			}
			switch r.Intn(3) {
			case 0:
				b = append(b[:i:i], b[j:]...)
			case 1:
				b = append(b[:j:j], b[i:]...)
			case 2:
				b[i] = byte(r.Intn(256))
			}
			if len(b) == 0 {
				b = []byte{'x'}
			}
		}
		check(t, b, c.file)
	}
}

func check(t *testing.T, text []byte, name string) {
	t.Helper()
	checkAs(t, text, Options{Name: name, Depth: DefaultDepth})
}

func checkAs(t *testing.T, text []byte, opt Options) {
	t.Helper()
	end := 0
	for _, f := range Search(text, opt) {
		if f.Start < end || f.Start >= f.End || f.End > len(text) || f.Sure < Possible || f.Sure > Certain || f.Rule == "" || f.Name == "" || f.Line < 1 {
			t.Fatalf("%q: bad find %+v, the one before ended at %d", text, f, end)
		}
		end = f.End
	}
}

func FuzzSearch(f *testing.F) {
	for _, c := range found {
		f.Add([]byte(c.text), c.file)
	}
	for _, c := range quiet {
		f.Add([]byte(c.text), c.file)
	}
	f.Fuzz(func(t *testing.T, text []byte, name string) { check(t, text, name) })
}

// TestTimeOfASearch gives the search texts that are made to be slow. The time
// may grow with the length of a text, and not faster: four times the text may
// not take more than about four times as long.
func TestTimeOfASearch(t *testing.T) {
	if testing.Short() {
		t.Skip("takes a few seconds")
	}
	for what, piece := range map[string]string{
		"names without a value":       "password ",
		"names in one long word":      "password",
		"names and signs":             "password=",
		"names in quotation marks":    `"password":"`,
		"open quotation marks":        `password = "aaaa `,
		"names with dots":             "token.key.",
		"columns":                     "password,token,",
		"rows":                        "a,password\n",
		"addresses":                   "://a:b",
		"addresses with a login":      "x://a:bcdefgh@",
		"headers":                     "authorization: bearer ",
		"cookies":                     "cookie: a=b; sess=",
		"commands":                    "curl -u a:b ",
		"one command":                 "curl " + strings.Repeat("-u x ", 50),
		"Kubernetes":                  "kind: Secret\ndata:\n  a: b\n",
		"private keys that never end": "-----BEGIN " + "RSA PRIVATE KEY-----\nAAAA",
		"JSON Web Keys":               `{"kty":"RSA",`,
		"base64":                      "QUFBQUFBQUFBQUFBQUFBQUFBQUFBQUFB",
		"hexadecimal":                 "70617373776f72643d",
		"escapes":                     `\u0070\u003d`,
		"spaces":                      "password                    ",
		"types":                       "password: a.b.c.d ",
		"brackets":                    "password[",
		"names and values":            "name: password, ",
	} {
		took := func(size int) time.Duration {
			text := []byte(strings.Repeat(piece, size/len(piece)))
			start := pace.Used()
			Search(text, Options{Depth: DefaultDepth})
			return pace.Used() - start
		}
		size := 1 << 16
		if raced {
			size = 1 << 13 // the growth shows there too, and in a tenth of the time
		}
		var small, large time.Duration
		grows, long := true, false
		for n := 0; n < 3 && grows; n++ { // another program on the same core can slow one of the two down, but not each time
			small = took(size)
			_, long = tooLong(5*time.Second, func() { large = took(4 * size) })
			grows = large > 300*time.Millisecond && large > 9*small
		}
		t.Logf("%-30s %3d KiB %8v   %3d KiB %8v", what, size>>10, small.Round(10*time.Microsecond), size>>8, large.Round(10*time.Microsecond))
		if grows || long && !raced {
			t.Errorf("%s: %d KiB took %v and four times as much %v", what, size>>10, small, large)
		}
	}
}

// TestFalseAlarms reads a part of Go's own source, in which there is no
// secret but a few keys made for tests. A rule that has gone too wide shows
// here.
func TestFalseAlarms(t *testing.T) {
	if testing.Short() {
		t.Skip("reads many files")
	}
	files, bytesRead, likely := 0, 0, 0
	for _, dir := range []string{"net", "crypto", "encoding", "os", "html", "text", "database", "log", "mime", "testing"} {
		filepath.WalkDir(filepath.Join(runtime.GOROOT(), "src", dir), func(p string, e fs.DirEntry, err error) error {
			if err != nil || e.IsDir() || filepath.Ext(p) != ".go" || strings.HasSuffix(p, "_test.go") {
				return nil
			}
			data, err := os.ReadFile(p)
			if err != nil || len(data) > 1<<20 {
				return nil
			}
			files++
			bytesRead += len(data)
			for _, f := range Search(data, Options{Name: e.Name(), Depth: DefaultDepth}) {
				if f.Sure >= Likely {
					likely++
					t.Logf("%s:%d: %s under %q", p, f.Line, f.Rule, f.Under)
				}
			}
			return nil
		})
	}
	if files < 500 {
		t.Skipf("the source of Go is not here (%d files)", files)
	}
	if likely > 5 {
		t.Errorf("%d likely finds in %d files of Go's library, want at most 5", likely, files)
	}
	t.Logf("%d files, %.1f MB, %d likely", files, float64(bytesRead)/1e6, likely)
}

func BenchmarkSearch(b *testing.B) {
	var text []byte
	for _, f := range []string{"detect.go", "named.go", "structure.go", "value.go", "names.go", "commands.go"} {
		data, err := os.ReadFile(f)
		if err != nil {
			b.Fatal(err)
		}
		text = append(text, data...)
	}
	b.SetBytes(int64(len(text)))
	for b.Loop() {
		Search(text, Options{Name: "a.go", Depth: DefaultDepth})
	}
}
