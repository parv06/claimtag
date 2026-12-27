package detect

import (
	"bytes"
	"encoding/base64"
	"path"
	"regexp"
	"strings"
)

// alone judges the values that have no name beside them. A text can be one
// value and nothing else: a key that was pasted by itself, a file such as
// master.key. Nothing in it says what it is, so more is asked of the value
// than elsewhere.
func (s *search) alone() {
	t := s.text
	from := len(t) - len(bytes.TrimLeft(t, " \t\r\n"))
	to := len(bytes.TrimRight(t, " \t\r\n"))
	if from >= to {
		return
	}
	switch {
	case s.is == Secret:
		s.printed(from, to)
	case s.inListing(from) && s.inListing(to-1) && len(s.listings) == 1:
		return
	case !bytes.ContainsAny(t[from:to], " \t\r\n"):
		if v, ok := s.unnamed(from, to); !ok {
			return
		} else if random(v) && words100(v) < 75 {
			s.add("bare-value", madeByProgram, "", Likely, from, to)
		} else if len(v) >= 16 && (hexLike.MatchString(v) || plainSigns.MatchString(v) && machineMade(v)) {
			// A hash, an id, the name of a machine in a cloud. A key of
			// nothing but hexadecimal digits looks the same.
			s.add("bare-value", madeByProgram, "", Possible, from, to)
		}
	case s.is == Message && s.kind == kindUnknown && to-from <= maxMessage:
		s.inWords(from, to)
	}
}

const (
	madeByProgram = "a value that looks made by a program"
	// maxMessage is how long a text is that a person writes by hand. A longer
	// one is a log or a program, with ids in it.
	maxMessage = 1500
)

// unnamed returns the value at a place when it may be a secret and has not
// been found by its name or its form already.
func (s *search) unnamed(from, to int) (string, bool) {
	if to-from < 6 || to-from > maxShape {
		return "", false
	}
	for _, f := range s.out {
		if f.Start < to && f.End > from {
			return "", false
		}
	}
	v := string(s.text[from:to])
	return v, !pointer(v) && !standIn(v) && (!otherThing(v) || s.is == Secret && digitsOnly(v))
}

// printed takes what a password manager printed, or what is in a file of
// which the name says that it holds a secret. The first line is the secret.
// What follows is about it, or is more of the same: new passwords, one to a
// line.
func (s *search) printed(from, to int) {
	for at, n := from, 0; at < to && n < 100; n++ {
		end := to
		if i := bytes.IndexByte(s.text[at:to], '\n'); i >= 0 {
			end = at + i
		}
		stop := at + len(bytes.TrimRight(s.text[at:end], " \t\r"))
		if s.inListing(at) {
			at = end + 1
			continue
		}
		if line := s.text[at:stop]; !bytes.ContainsAny(line, " \t") && (len(line) == 0 || bytes.IndexByte([]byte("{[<#"), line[0]) < 0) {
			if v, ok := s.unnamed(at, stop); ok && (n == 0 || random(v) || len(v) >= 32 && hexLike.MatchString(v)) {
				s.add("bare-value", "a value that stands where a secret is kept", "", Likely, at, stop)
			}
		}
		at = end + 1
	}
}

// inWords looks at a short message for a value among its words: "use
// Xk29dLmQ81zPqR7v to log in".
func (s *search) inWords(from, to int) {
	if bytes.Contains(s.text[from:to], []byte("-----BEGIN ")) {
		return // a certificate or a public key: a private one was found by its form
	}
	before := ""
	for at := from; at < to; {
		if s.text[at] <= ' ' {
			at++
			continue
		}
		end := at
		for end < to && s.text[end] > ' ' {
			end++
		}
		a, b := at, end
		for a < b && strings.IndexByte("\"'`(<[*_", s.text[a]) >= 0 {
			a++
		}
		for a < b && strings.IndexByte("\"'`)>]*_.,;:!?", s.text[b-1]) >= 0 {
			b--
		}
		if v, ok := s.unnamed(a, b); ok && len(v) >= 16 && random(v) && words100(v) < 55 && !idWords[before] && !s.afterID(a) {
			s.add("bare-value", madeByProgram, "", Likely, a, b)
		}
		before = strings.ToLower(string(s.text[at:end]))
		if !strings.HasSuffix(before, "\":") && !strings.HasSuffix(before, "':") {
			before = strings.Trim(before, "\"'`()<>[]*_.,;:!?#=")
		} else {
			before = "id" // {"digest": "..."}: a name that was looked at, and says nothing of a secret
		}
		at = end
	}
}

// afterID says whether the value that begins at a stands behind a name of more
// than one word that says it is shown to everybody: "public key is ...",
// "x-amz-cf-id: ...". The secret_id of Vault is a password.
func (s *search) afterID(a int) bool {
	m := idName.FindSubmatch(s.text[max(0, a-60):a])
	return m != nil && !bytes.Contains(bytes.ToLower(m[1]), []byte("secret"))
}

var idName = regexp.MustCompile(`(?i)([a-z0-9_-]*[_-]id(?:-2)?|public[ _-]?key)["'` + "`" + `]?(?:\s+is|\s*[:=])?[\s"'` + "`" + `]*$`)

// words100 says how much of v, in percent, looks like words, as most of
// Float64UpDownCounter does. NAME=value is all words.
func words100(v string) int {
	if groups.MatchString(v) {
		return 0 // made to be read, so there are syllables in it
	}
	if strings.Contains(strings.TrimRight(v, "="), "=") {
		return 100
	}
	in := 0
	for i := 0; i < len(v); {
		n := 0
		for i+n < len(v) && v[i+n] >= 'A' && v[i+n] <= 'Z' {
			n++
		}
		if n <= 1 {
			for i+n < len(v) && v[i+n] >= 'a' && v[i+n] <= 'z' {
				n++
			}
		}
		if n >= 3 && strings.ContainsAny(v[i:i+n], "aeiouyAEIOUY") {
			in += n
		}
		i += max(n, 1)
	}
	return in * 100 / len(v)
}

// idWords say that what comes next is shown to everybody.
var idWords = set("id", "ids", "uuid", "guid", "request", "commit", "hash", "sha", "sha1", "sha256", "sha512", "md5", "digest", "checksum", "integrity", "etag",
	"fingerprint", "address", "video", "document", "file", "folder", "class", "function", "method", "variable", "component", "type", "build", "deployment",
	"version", "revision", "nonce", "trace", "span", "session-id", "request-id", "public", "pubkey")

var (
	hexLike = regexp.MustCompile(`^(?:0x)?[0-9A-Fa-f]{16,}$|^[0-9A-Fa-f]{8}(?:-[0-9A-Fa-f]{4}){3}-[0-9A-Fa-f]{12}$`)
	// What a browser or a phone makes up: dumvyn-9kaRfy-semkuf.
	groups = regexp.MustCompile(`^[A-Za-z0-9]{6}-[A-Za-z0-9]{6}-[A-Za-z0-9]{6}$`)
	// What a program makes that is shown to everybody: cus_NffrFeUfNV2Hib, a
	// coin's address, the name of a file in IPFS. The second line: ids of GitHub,
	// of a pool of users at AWS, of a row in Airtable, of a request at Cloudflare.
	shown = regexp.MustCompile(`^[a-z][a-z0-9]{1,11}[_-][0-9A-Za-z]{8,}$|^GHSA(?:-[0-9a-z]{4}){3}$|^0x[0-9A-Fa-f]{40}$|^[13][1-9A-HJ-NP-Za-km-z]{25,33}$|^Qm[1-9A-HJ-NP-Za-km-z]{44}$` +
		`|^[A-Z]{1,8}_(?:kg|kw|lA|lQ)[0-9A-Za-z_-]{6,}$|^[a-z]{2}(?:-[a-z]+){1,2}-\d_[0-9A-Za-z]{9}$|^(?:app|tbl|viw|fld|rec)[0-9A-Za-z]{14}$|^[0-9a-f]{16}-[A-Z]{3}$`)
	// A folder, however the last one in it is called: /tmp/build/Xk29dLm.
	folder = regexp.MustCompile(`^(?:~|\.{0,2})/[a-z][a-z0-9_.-]+/`)
	// An id of GitHub as it was until 2021, in base64: 04:User583231.
	oldID = regexp.MustCompile(`^0\d{1,2}:[A-Z][A-Za-z]+\d+(?::[0-9a-f]+)?$`)
	// Words and a hash, as a build names what it keeps: Linux-node-20.11-9f86d0...
	hashed = regexp.MustCompile(`^((?:(?:[A-Za-z]+\d{0,4}|\d{1,4}(?:\.\d{1,4})*)[_-])+)[0-9a-f]{32,64}$`)
	// The signs that keys and made-up passwords have. A bracket, a colon or a
	// quotation mark is a piece of something else, and a dot is in names.
	plainSigns = regexp.MustCompile(`^[0-9A-Za-z+/=_~!@#$%^&*?-]+$`)
)

// random says whether a value with no name beside it is one that only a
// program makes, and makes for keys and passwords: large and small letters and
// digits in no order.
func random(v string) bool {
	if len(v) < 14 || !plainSigns.MatchString(v) || hexLike.MatchString(v) || shown.MatchString(v) || folder.MatchString(v) {
		return false
	}
	if m := hashed.FindStringSubmatch(v); m != nil && !SecretName(m[1]) {
		return false
	}
	var upper, lower, digit bool
	for i := 0; i < len(v); i++ {
		c := v[i]
		upper = upper || c >= 'A' && c <= 'Z'
		lower = lower || c >= 'a' && c <= 'z'
		digit = digit || c >= '0' && c <= '9'
	}
	if groups.MatchString(v) && upper && digit {
		return true
	}
	if !upper || !lower || !digit || !unordered(v) {
		return false
	}
	// Text in base64 is letters and digits in no order, too.
	if raw, err := base64.StdEncoding.DecodeString(v + strings.Repeat("=", -len(v)&3)); err == nil && texty(raw) && !bytes.ContainsFunc(raw, func(r rune) bool { return r > '~' }) {
		return !oldID.Match(raw) && (machineMade(string(raw)) || chosen(string(raw)))
	}
	return true
}

var secretExt = set(".key", ".secret", ".secrets", ".token", ".pass", ".password", ".passwd", ".pwd", ".pw")

// secretFile says whether a file's name says that its content is a secret:
// config/master.key, secrets/db_password.txt, /run/secrets/token.
func secretFile(name string) bool {
	name = strings.ToLower(strings.ReplaceAll(name, "\\", "/"))
	base := path.Base(name)
	if name == "" || strings.Contains(base, "pub") {
		return false
	}
	if strings.Contains(name, "run/secrets/") {
		return true
	}
	ext := path.Ext(base)
	switch {
	case secretExt[ext]:
		return true
	case ext == base: // .vault_pass
		return SecretName(base[1:])
	case ext == "" || ext == ".txt" || ext == ".b64" || ext == ".hex":
		return SecretName(strings.TrimSuffix(base, ext))
	}
	return false
}

// PrintsSecret says whether a shell command is made to print a secret: what a
// password manager or a cloud keeps, or a new one.
func PrintsSecret(command string) bool {
	return printsSecret.MatchString(command) && printsSecret.MatchString(namesOnly.ReplaceAllString(command, "$1"))
}

// namesOnly are calls that hold such a command and print something else: a
// search for it (grep -rl "openssl rand" scripts), or a list of names.
var namesOnly = regexp.MustCompile(`((?:^|[;&|(\n])\s*)(?:(?:git\s+)?(?:grep|[efz]grep|rg|ag|ack)\s(?:'[^']*'|"(?:[^"\\$` + "`" + `]|\\.)*"|[^'";&|)\n])*|(?:kubectl|oc|k)\s[^|;&\n]*\s(?:-o[\s=]?|--output[\s=])name\b[^|;&\n]*)`)

var printsSecret = regexp.MustCompile(`(?:^|[\s;&|('"/=])(?:` + strings.Join([]string{
	`(?:go)?pass\s+show`, `r?bw\s+get`, `op\s+(?:read|item\s+get)`, `security\s+find-(?:generic|internet)-password`, `secret-tool\s+lookup`,
	`keepassxc-cli\s+(?:show|clip)`, `lpass\s+show`, `vault\s+(?:kv\s+get|read|print\s+token|token\s+create)`,
	`aws\s[^|;&]*(?:get-secret-value|get-parameters?|get-login-password|get-session-token|aws_secret_access_key)`,
	`(?:kubectl|oc|k)\s[^|;&]*\bsecrets?[\s/]`, `oc\s+whoami\s+(?:-t|--show-token)`, `kubectl\s[^|;&]*create\s+token`,
	`gcloud\s[^|;&]*(?:secrets\s+versions\s+access|print-access-token|print-identity-token)`,
	`az\s[^|;&]*(?:secret\s+show|get-access-token|credential\s+show|keys\s+list|show-connection-string)`,
	`doppler\s+secrets\s+get`, `infisical\s+secrets\s+get`, `heroku\s+config:get`, `(?:gh|glab|fly|flyctl)\s+auth\s+token`, `chamber\s+read`, `sops\s[^|;&]*--extract`,
	`openssl\s+rand`, `pwgen`, `apg(?:[\s;&|)]|$)`, `wg\s+gen(?:key|psk)`, `docker\s[^|;&]*\brun/secrets/`,
}, "|") + `)|/dev/u?random|\bsecrets\.token_|\brandomBytes\(|\bgenerateSecret`)
