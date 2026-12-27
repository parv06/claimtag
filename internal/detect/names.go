package detect

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// class says what kind of secret a name speaks of. It decides how the value
// beside the name is judged.
type class int

const (
	notSecret class = iota
	password        // often chosen by a person
	made            // a key or a token: made by a program
	phrase          // words: the recovery phrase of a wallet
)

// words splits a name such as awsSecretAccessKey, DB_PASSWORD or x-api-key
// into lower-case words. Digits at the end of a word are dropped: password2
// is the word password.
func words(name string) []string {
	var out []string
	var cur []rune
	flush := func() {
		w := strings.TrimRight(strings.ToLower(string(cur)), "0123456789")
		if w != "" {
			out = append(out, w)
		}
		cur = cur[:0]
	}
	rs := []rune(name)
	for i, r := range rs {
		switch {
		case !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsMark(r):
			flush()
		case unicode.IsUpper(r):
			if len(cur) > 0 {
				prev := rs[i-1]
				if unicode.IsLower(prev) || unicode.IsDigit(prev) || unicode.IsUpper(prev) && i+1 < len(rs) && unicode.IsLower(rs[i+1]) {
					flush()
				}
			}
			cur = append(cur, r)
		default:
			cur = append(cur, r)
		}
	}
	flush()
	return out
}

func set(words ...string) map[string]bool {
	m := make(map[string]bool, len(words))
	for _, w := range words {
		m[w] = true
	}
	return m
}

var (
	// A name that holds one of these is about something public or derived,
	// or about a form or a setting.
	neverWords = set("public", "publishable", "pub", "hashed", "hash", "encrypted", "bcrypt", "digest", "salt",
		"checksum", "fingerprint", "thumbprint",
		"csrf", "xsrf", "authenticity", "antiforgery", "nonce", "page", "next", "continuation", "continue", "pagination",
		"cursor", "cancellation", "cancel", "max", "min", "num", "count", "total", "is", "has", "use", "uses", "enable",
		"enabled", "disable", "disabled", "require", "required", "show", "hide", "forgot", "forgotten", "confirm",
		"confirmation", "invalid", "missing", "expired", "validate", "validation", "verify", "check", "strength",
		"policy", "length", "field", "label", "input", "prompt", "placeholder", "regex", "pattern", "error", "message",
		"msg", "hint", "title", "help", "syntax", "lexer", "parser", "separator", "delimiter")
	// The last word says what the value is. With one of these it is not the
	// secret itself: an address, a file, a setting about the secret.
	notLast = set("url", "uri", "host", "hostname", "path", "file", "filename", "dir", "user", "username", "name",
		"names", "id", "ids", "ttl", "timeout", "algorithm", "alg", "region", "type", "types", "mode", "endpoint",
		"port", "domain", "issuer", "audience", "scope", "scopes", "header", "headers", "prefix", "suffix", "len",
		"version", "expiry", "expires", "expiration", "expire", "lifetime", "size", "limit", "text", "format",
		"param", "parameter", "params", "env", "var", "variable", "ref", "reference", "location", "rounds", "cost",
		"validator", "reset", "kind", "class", "style", "color", "icon", "selector", "attr", "attribute", "column",
		"table", "index", "list", "map", "set", "provider", "source", "store", "manager", "service", "handler",
		"helper", "factory", "generator", "bits", "bytes", "usage", "exists", "present", "changed", "updated",
		"created", "at", "by", "from", "to", "in", "interval", "duration", "age", "status", "state", "level", "option",
		"options", "config", "settings", "description", "desc", "comment", "note", "arn", "alias", "tag", "tags",
		"group", "role", "claim", "claims", "payload", "body", "response", "request", "callback", "event", "action",
		"method")
	// A name that ends in one of these holds a secret.
	strongLast = map[string]class{
		"password": password, "passwd": password, "pwd": password, "pword": password, "passcode": password,
		"passphrase": password, "requirepass": password, "masterauth": password, "bindpw": password, "rootpw": password,
		"secret": made, "token": made, "apikey": made, "credential": made, "credentials": made, "bearer": made,
		"secretkey": made, "accesskey": made, "privatekey": made, "authkey": made, "masterkey": made, "appkey": made,
		"signingkey": made, "encryptionkey": made, "clientsecret": made, "authtoken": made, "accesstoken": made,
		"refreshtoken": made,
		"mnemonic":     phrase, "seedphrase": phrase,

		// The same in other languages. A name in a program is mostly English;
		// a note, a chat and a settings file of one's own often are not.
		"passwort": password, "kennwort": password, "geheimnis": made, // German
		"motdepasse": password, "mdp": password, "jeton": made, // French
		"contraseña": password, "contrasena": password, "contrasenya": password, "clave": password, // Spanish, Catalan
		"senha": password, "segredo": made, // Portuguese
		"wachtwoord": password, "geheim": made, // Dutch
		"lösenord": password, "losenord": password, "passord": password, "adgangskode": password, "kodeord": password, // Swedish, Norwegian, Danish
		"salasana": password, "parool": password, "salasõna": password, "parole": password, "slaptažodis": password, "slaptazodis": password, // Finnish, Estonian, Latvian, Lithuanian
		"hasło": password, "haslo": password, "heslo": password, "geslo": password, "lozinka": password, "лозинка": password, // Polish, Czech and Slovak, Slovene, Croatian and Serbian
		"parola": password, "parolă": password, "parol": password, "şifre": password, "sifre": password, "şifrə": password, // Romanian, Italian, Turkish, Azerbaijani, Uzbek
		"jelszó": password, "jelszo": password, // Hungarian
		"пароль": password, "парола": password, "парол": password, "сырсөз": password, "құпиясөз": password, "секрет": made, "токен": made, // Russian, Ukrainian, Belarusian, Bulgarian, Tajik, Kyrgyz, Kazakh
		"პაროლი": password, "գաղտնաբառ": password, "κωδικός": password, "סיסמה": password, "पासवर्ड": password, // Georgian, Armenian, Greek, Hebrew, Hindi
		"密码": password, "密碼": password, "口令": password, "密钥": made, "密鑰": made, "私钥": made, "私鑰": made, "令牌": made, // Chinese
		"パスワード": password, "暗証番号": password, "シークレット": made, "トークン": made, "シークレットキー": made, "秘密鍵": made, // Japanese
		"비밀번호": password, "암호": password, "토큰": made, // Korean
		"รหัสผ่าน": password, "sandi": password, // Thai, Indonesian
	}
	// Names of two and three words, as people write them in a sentence.
	strongPhrase = map[string]class{
		"mot de passe": password, "kata sandi": password, "mật khẩu": password, "mat khau": password,
		"كلمة المرور": password, "كلمة السر": password, "رمز عبور": password, "құпия сөз": password, "açar söz": password,
		"parola d ordine": password, "app password": password, "pass phrase": password,
		"clé api": made, "clé secrète": made, "clé d api": made, "cle api": made, "clave api": made, "clave secreta": made,
		"chave api": made, "chave secreta": made, "chave de api": made, "clave de api": made, "chiave api": made, "chiave segreta": made,
		"klucz api": made, "cheie api": made, "api anahtarı": made, "gizli anahtar": made, "api schlüssel": made,
		"api ключ": made, "ключ api": made, "секретный ключ": made, "секретний ключ": made, "сакрэтны ключ": made, "ключ доступа": made,
		"api キー": made, "api 密钥": made, "api 키": made,
		"seed phrase": phrase, "recovery phrase": phrase, "secret phrase": phrase, "secret recovery phrase": phrase,
		"auth salt": made, "in salt": made, "nonce salt": made, "token salt": made, "app salt": made, "hash salt": made, "hashids salt": made,
		"in key": made, "nonce key": made, "csrf key": made, "xsrf key": made, "api hash": made,
		"github pat": made, "gh pat": made, "gitlab pat": made, "azure pat": made, "devops pat": made, "ext pat": made, "airtable pat": made,
		"wallet phrase": phrase, "backup phrase": phrase, "seed words": phrase, "recovery words": phrase, "wallet seed": phrase,
	}
	// One word that ends like this holds a secret too: PGPASSWORD, authtoken.
	// In a script without spaces between words the last one is found this way
	// as well.
	strongEnd = []struct {
		end string
		c   class
	}{{"password", password}, {"passwd", password}, {"passphrase", password}, {"passwort", password}, {"kennwort", password},
		{"secret", made}, {"token", made}, {"apikey", made},
		{"密码", password}, {"密碼", password}, {"口令", password}, {"密钥", made}, {"密鑰", made}, {"パスワード", password},
		{"apiキー", made}, {"トークン", made}, {"비밀번호", password}, {"토큰", made}}
	// The word key holds a secret only after a word that says what kind.
	keyKinds = set("api", "access", "secret", "private", "auth", "signing", "sign", "encryption", "encrypt",
		"decryption", "master", "app", "application", "consumer", "account", "shared", "storage", "session",
		"service", "sas", "subscription", "client", "license", "licence", "deploy", "ssh", "rsa", "hmac", "aes",
		"crypto", "jwt", "admin", "root", "cipher", "primary", "secondary", "server", "bot", "webhook", "write",
		"read", "management", "integration", "live", "prod", "production", "rest", "function", "host", "bearer")
	authKinds = set("basic", "http", "registry", "proxy", "smtp", "npm", "docker", "redis", "rediscli", "api", "bearer")
	// More than one: a list of them, which is worth a look when it is
	// written as a list. "max_tokens = 4096" is not.
	manyLast = map[string]class{"tokens": made, "secrets": made, "passwords": password, "apikeys": made, "keys": made}
	// A name with one of these words is about an example or a test: a find
	// under it is never more than possible.
	doubtWords = set("example", "sample", "test", "testing", "mock", "dummy", "fake", "demo", "fixture", "stub")
	// Words that follow the one that says what the value is, and say which
	// of several it is or how it is written: SECRET_KEY_BASE, API_KEY_PROD.
	afterWords = set("base", "prod", "production", "live", "dev", "development", "stage", "staging", "sandbox", "test",
		"testing", "local", "old", "new", "current", "previous", "backup", "main", "primary", "secondary", "v", "value",
		"val", "string", "str", "plain", "plaintext", "raw", "b", "base64", "hex", "encoded", "default")
)

// classify says what kind of secret the words of a name speak of, whether
// the name is one for several, and whether it says itself that the value is
// not a real one.
func classify(w []string) (c class, many, doubt bool) {
	if len(w) == 0 || len(w) > 10 {
		return notSecret, false, false
	}
	if never(w) {
		return notSecret, false, false
	}
	for _, x := range w {
		doubt = doubt || doubtWords[x]
	}
	for len(w) > 1 && afterWords[w[len(w)-1]] {
		w = w[:len(w)-1]
	}
	last, prev := w[len(w)-1], ""
	if len(w) > 1 {
		prev = w[len(w)-2]
	}
	if c := strongLast[last]; c != notSecret {
		return c, false, doubt
	}
	for n := 2; n <= 3 && n <= len(w); n++ {
		if c := strongPhrase[strings.Join(w[len(w)-n:], " ")]; c != notSecret {
			return c, false, doubt
		}
	}
	if notLast[last] {
		return notSecret, false, false
	}
	switch {
	case last == "pass" && prev != "":
		return password, false, doubt
	case last == "key" && keyKinds[prev], last == "auth" && authKinds[prev]:
		return made, false, doubt
	}
	if c := manyLast[last]; c != notSecret && (last != "keys" || keyKinds[prev]) {
		return c, true, doubt
	}
	for _, e := range strongEnd {
		if len(last) > len(e.end) && strings.HasSuffix(last, e.end) {
			return e.c, false, doubt
		}
	}
	return notSecret, false, false
}

// never says whether a name holds a word that no secret has in its name.
func never(w []string) bool {
	last := w[len(w)-1]
	for i, x := range w {
		if !neverWords[x] {
			continue
		}
		switch x {
		case "csrf", "xsrf", "nonce":
			// The token for one form is no secret for long. The key that
			// all of them are made with is one.
			if last == "key" || last == "secret" || last == "salt" {
				continue
			}
		case "checksum":
			if last == "key" { // what checksums are signed with
				continue
			}
		case "salt":
			// The salts of a program, as in WordPress and Strapi, are
			// secrets. The salt of one password is not.
			if x == last && i > 0 && saltOf[w[i-1]] {
				continue
			}
		case "hash":
			if x == last && i > 0 && w[i-1] == "api" || i+2 == len(w) && last == "salt" { // Telegram, Umami
				continue
			}
			if i == 0 && (last == "token" || last == "key" || last == "secret") { // HASH_KEY: what hashes are made with
				continue
			}
		case "field", "msg":
			if i == 0 && last == "key" { // FIELD_ENCRYPTION_KEY, MSG91_AUTH_KEY
				continue
			}
		}
		return true
	}
	// The key that a page shows to a service against robots.
	return last == "key" && len(w) > 1 && w[len(w)-2] == "site"
}

var saltOf = set("auth", "token", "in", "nonce", "app", "hash", "hashids")

// mentions says what kind of secret a name speaks of when the word for it is
// not the last one: TOKEN_GITHUB, API_KEY_OPENAI, PASSWORD_ROOT. In a file
// made for logins it also takes a word that means a secret only at times: KEY,
// AUTH, PRIVATE. weak says that it is one of those: such a name says little,
// and the value has to look like a secret by itself.
func mentions(w []string, logins bool) (c class, weak bool) {
	if len(w) == 0 || len(w) > 10 || notLast[w[len(w)-1]] || never(w) {
		return notSecret, false
	}
	for i, x := range w {
		switch {
		case c != notSecret:
		case strongLast[x] != notSecret:
			c = strongLast[x]
		case x == "pass":
			c = password
		case x == "key" && i > 0 && keyKinds[w[i-1]]:
			c = made
		}
	}
	if c == notSecret && logins && weakLast[w[len(w)-1]] {
		return made, true
	}
	return c, false
}

var weakLast = set("key", "auth", "authorization", "private", "pw", "creds", "salt", "hash", "pepper", "pin", "keys", "salts", "cookie", "webhook",
	"dsn", "seed", "login", "pat", "access", "license", "licence", "signature", "otp", "totp")

// SecretName says whether a name is one that a secret usually stands under:
// DB_PASSWORD, apiKey, "mot de passe".
func SecretName(name string) bool {
	c, _, _ := classify(words(name))
	return c != notSecret
}

// hints are parts of which every name that classify knows has at least one.
// They say where in a text a name is worth reading. The case of the letters A
// to Z does not matter in the search for them. A word with other letters is
// given in the three ways it is written, because folding the case of a whole
// text can change its length, and with it every place in it.
var hints = func() []string {
	out := []string{"pass", "pwd", "pword", "bindpw", "rootpw", "secret", "token", "key", "credential", "auth", "bearer"}
	short := len(out)
	seen := set(out...)
	add := func(w string) {
		for _, h := range out[:short] {
			if strings.Contains(w, h) {
				return // found by the shorter one
			}
		}
		forms := []string{w}
		if strings.IndexFunc(w, func(r rune) bool { return r >= utf8.RuneSelf }) >= 0 {
			first, n := utf8.DecodeRuneInString(w)
			forms = append(forms, strings.ToUpper(w), string(unicode.ToUpper(first))+w[n:])
		}
		for _, f := range forms {
			if !seen[f] {
				seen[f] = true
				out = append(out, f)
			}
		}
	}
	for w := range strongLast {
		add(w)
	}
	for w := range strongPhrase {
		switch last := w[strings.LastIndexByte(w, ' ')+1:]; last {
		case "hash", "pat":
			// Too common a piece of other words to look at each of them.
		default:
			add(last) // the words before it are read from there
		}
	}
	out = append(out, "api_hash", "apihash", "api-hash", "_pat=", "_pat:", "_pat ", "_pat\"", "-pat:", "-pat\"", "pepper")
	for _, e := range strongEnd {
		add(e.end)
	}
	return out
}()
