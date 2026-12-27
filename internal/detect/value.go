package detect

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// maxValue is the length of the longest value that is judged under a name.
// What is longer is a file inside a file, and is found by what is in it.
const maxValue = 4096

// maxShape is the length up to which a value is compared with the shapes of
// other things. What is longer than this is no version, host or date.
const maxShape = 512

// judge says how sure it is that v is a secret, when it stands in a place
// where a secret of class c does. 0 means that it is plainly none. plain says
// that the text is the value itself for sure, and not the name of something
// that holds it, as an unquoted word in a program is.
func judge(v string, c class, plain bool) Sure {
	if len(v) < 6 || len(v) > maxValue || reference(v) || standIn(v) {
		return 0
	}
	if c == phrase {
		if recoveryPhrase(v) {
			return Likely
		}
		return 0
	}
	if otherThing(v) {
		if c == password && plain && digitsOnly(v) {
			return Possible // a PIN, or a number that is no password at all
		}
		return 0
	}
	if machineMade(v) {
		return Likely
	}
	if c == password {
		switch {
		case appPassword.MatchString(v):
			return Likely
		case strings.ContainsAny(v, " \t"):
			// A sentence in a form or a translation. A password of several
			// words looks the same, so it is not told apart.
			if plain && !wordy(v) && !advice.MatchString(v) && strings.Count(v, " ") <= 4 {
				return Possible
			}
			return 0
		case chosen(v):
			return Likely
		case plain && !wordy(v):
			return Possible
		}
		return 0
	}
	if len(v) < 8 || wordy(v) || strings.ContainsAny(v, " \t") || !plain {
		return 0
	}
	return Possible
}

// ---- values that are no secret ------------------------------------------------

// weak are passwords that every example uses. They are bad passwords, and
// reporting them would bury the finds that matter.
var weak = set("password", "passwd", "passwort", "postgres", "root", "admin", "administrator", "secret", "test", "guest",
	"mysql", "redis", "mongo", "mongodb", "user", "pass", "docker", "username", "token", "apikey", "api_key", "api-key",
	"key", "pwd", "pw", "password1", "password12", "password123", "password1234", "password!", "password123!", "passw0rd",
	"p@ssw0rd", "p@ssword", "p@$$w0rd", "pa$$w0rd", "pa$$word", "pa55w0rd", "pa55word", "passw0rd!", "p@ssw0rd!", "p@ssw0rd123",
	"admin123", "admin1234", "root123", "letmein", "qwerty", "qwerty123", "welcome", "welcome1", "secret123", "test123",
	"test1234", "test123!", "testtest", "asdfasdf", "asdf1234", "abc123", "abcd1234", "abc12345", "12345678", "123456789", "1234567890",
	"123456", "1234567", "abcdefgh", "abcdef", "foo", "bar", "baz", "foobar", "foobarbaz", "bazqux", "s3cr3t", "s3cret", "sekret", "sesame",
	"none", "null", "nil", "undefined", "empty", "default", "string", "hunter2", "hunter42", "tiger", "scott", "sa", "vagrant",
	"ubuntu", "toor", "minioadmin", "rabbitmq", "elastic", "kibana", "neo4j", "airflow", "rootpassword", "testpassword",
	"dbpassword", "adminpassword", "userpassword", "correct horse battery staple", "correcthorsebatterystaple", "opensesame",
	"trustno1", "iloveyou", "monkey", "dragon", "password2", "pass123", "pass1234", "user123", "demo1234", "changeme123")

// standInParts mark a value as one that stands in for the real one, wherever
// they are in it. Each is long enough that it is not in a random key by
// chance.
var standInParts = []string{"changeme", "change-me", "change_me", "change me", "changeit", "change-this", "change_this", "change this",
	"example", "placeholder", "redacted", "replace-", "replace_", "replaceme", "replace me", "replace with", "goes-here", "goes_here",
	"goes here", "secret-here", "yourkey", "yourpassword", "yourtoken", "yoursecret", "yourapikey", "your-", "your_", "your ",
	"removed by claimtag", "notasecret", "not-a-secret", "not_a_secret", "not-a-real", "notreal", "dummy", "lorem ipsum", "<your", "xxxxxx",
	"insert-", "insert_", "supersecret", "super-secret", "super_secret", "topsecret", "top-secret", "top_secret"}

// standInWords are the words that stand-ins are put together from. A value
// that has no other word in it, and no sign or digit that a person would add
// to a real password, is one.
var standInWords = set("a", "abc", "access", "account", "actual", "add", "admin", "all", "an", "any", "api", "app", "auth", "bar", "base", "baz",
	"bearer", "change", "client", "code", "credential", "credentials", "data", "database", "db", "default", "demo", "dev", "empty", "encoded",
	"encryption", "enter", "fake", "fill", "fixme", "foo", "for", "from", "generated", "github", "google", "here", "in", "insert", "is", "it", "jwt", "key", "keys",
	"later", "like", "local", "long", "me", "mock", "my", "mysql", "new", "no", "none", "not", "null", "of", "old", "one", "or", "our", "pass", "passphrase",
	"password", "passwort", "paste", "postgres", "prod", "production", "put", "random", "real", "redis", "replace", "root", "sample", "secret", "secure",
	"service", "set", "shared", "sign", "signing", "some", "something", "staging", "string", "strong", "super", "test", "testing", "that", "the", "this", "to", "todo",
	"token", "top", "tbd", "unset", "use", "user", "value", "very", "with", "you", "your")

// reference says whether v points at a value that is kept somewhere else: a
// variable, the environment, a secret manager, a template.
func reference(v string) bool {
	return pointer(v) || len(v) <= maxShape && accessor.MatchString(v) && !machineMade(v)
}

// pointer is what reference says of a file of settings. There is no program
// in it, so my.secret.pass is a password and not a way to one.
func pointer(v string) bool {
	if v == "" {
		return false
	}
	if len(v) <= maxShape && variable.MatchString(v) {
		return true
	}
	for _, m := range []string{"${", "$(", "{{", "<%", "#{", "%(", "ENC[", "$ANSIBLE_VAULT"} {
		if strings.Contains(v, m) {
			return true
		}
	}
	l := v
	if len(l) > 40 {
		l = l[:40]
	}
	l = strings.ToLower(l)
	for _, m := range []string{"[hidden by claimtag", "process.env", "os.environ", "os.getenv", "getenv(", "system.getenv", "env[", "env(", "env:", "env.",
		"environ[", "secrets.", "vault:", "op://", "bw://", "doppler://", "infisical://", "akv://", "gcp:secretmanager", "aws:secretsmanager",
		"arn:aws", "ssm:", "sm://", "projects/", "keyvault", "@microsoft.", "!ref", "!getatt", "!sub", "!secret", "!vault", "!env", "fn::",
		"file://", "file:", "secretref:", "kms:", "keychain:", "sops:", "secret://", "vault://", "resolve:"} {
		if strings.HasPrefix(l, m) {
			return true
		}
	}
	return false
}

var (
	// $NAME and ${NAME} of a shell, $name of PHP, %NAME% of Windows, @NAME@
	// and __NAME__ of templates, :name of SQL, <name> of documentation.
	variable = regexp.MustCompile(`^(?:\$[A-Za-z_]\w*(?:[/\\:.].*)?|%[A-Za-z_]\w*%[/\\].*|@(?:env|keychain|file):.*|\$\{[^}]*\}|%[A-Za-z_]\w*%|@[A-Za-z_]\w*@|__[A-Za-z]\w*__|:[A-Za-z_]\w*|<[^<>]*>|\[[^\[\]]*\]|\{[^{}]*\}|\?|%[sdvq])$`)
	// A way to a value inside a program: user.password, config["token"], getToken().
	accessor = regexp.MustCompile(`^[A-Za-z_$][\w$]*(?:(?:\.|->|::|\?\.)[A-Za-z_$][\w$]*|\[[^\[\]]*\]|\([^()]*\))+[!?;,]?$`)
)

// Unset says whether v is what stands in a file of settings until somebody
// puts the real value there: nothing, a variable, a mask, "<your key>",
// changeme. In a real .env file only such a value is passed over: a bad
// password, such as supersecret or password123, opens the door there too.
func Unset(v string) bool {
	if len(v) > maxShape {
		v = v[:maxShape]
	}
	t := strings.ToLower(strings.TrimSpace(v))
	if t == "" || strings.HasPrefix(t, "ctag_") || common[t] || pointer(v) || strings.Trim(t, "x*.-_ ") == "" || strings.Trim(t, t[:1]) == "" {
		return true
	}
	for _, w := range unsetParts {
		if strings.Contains(t, w) {
			return true
		}
	}
	return false
}

// common are the words that a program is delivered with.
var common = set("password", "postgres", "root", "admin", "secret", "test", "guest", "mysql", "redis", "mongo", "user", "pass", "docker",
	"none", "null", "nil", "undefined", "false", "true")

var unsetParts = []string{"openssl rand", "openssl-rand", "changeme", "change-me", "change_me", "change me", "changeit", "change-this", "change_this", "change this",
	"example", "placeholder", "your-", "your_", "your ", "yourkey", "yourpassword", "yoursecret", "yourtoken", "dummy", "todo", "replace", "insert-",
	"insert_", "insert ", "secret-here", "goes-here", "goes_here", "goes here", "redacted", "removed by claimtag"}

// standIn says whether nobody could log in with v: empty, a mask of ours, a
// row of x, a word like changeme, a password every example uses.
func standIn(v string) bool {
	if len(v) > maxShape {
		v = v[:maxShape] // enough to tell
	}
	t := strings.ToLower(strings.TrimSpace(v))
	if t == "" || strings.HasPrefix(t, "ctag_") || weak[t] {
		return true
	}
	if strings.Trim(t, "x*.-_ #?0") == "" || strings.Contains(t, "...") || strings.Contains(t, "…") || strings.Contains(t, "***") {
		return true // nothing in it, or something left out of it
	}
	for _, w := range standInParts {
		if strings.Contains(t, w) {
			return true
		}
	}
	if counted(t) {
		return true
	}
	// Words only, and all of them ones that say "put yours here".
	ws := words(v)
	if len(ws) == 0 {
		return false
	}
	for _, w := range ws {
		if !standInWords[w] {
			return false
		}
	}
	return strings.IndexFunc(v, func(r rune) bool {
		return !unicode.IsLetter(r) && r != ' ' && r != '-' && r != '_' && r != '.' && r != '/'
	}) < 0 || len(ws) >= 3
}

// counted says whether t goes up or down in steps of one, or repeats itself,
// as what a person types for an example does: 1234567890, abcdef123456,
// a1b2c3d4e5, aaaaaaaa, 0123456789abcdef.
func counted(t string) bool {
	if len(t) < 6 {
		return false
	}
	steps := func(s []byte) (small, all int) {
		for i := 1; i < len(s); i++ {
			if d := int(s[i]) - int(s[i-1]); d >= -1 && d <= 1 || s[i-1] == '9' && (s[i] == 'a' || s[i] == '0') || s[i-1] == 'f' && s[i] == '0' {
				small++
			}
			all++
		}
		return small, all
	}
	if small, all := steps([]byte(t)); small*3 >= all*2 {
		return true
	}
	// Letters and digits by turns, each of them counting up.
	var letters, digits []byte
	for i := 0; i < len(t); i++ {
		switch c := t[i]; {
		case c >= '0' && c <= '9':
			digits = append(digits, c)
		case c >= 'a' && c <= 'z':
			letters = append(letters, c)
		}
	}
	if len(letters) >= 4 && len(digits) >= 4 {
		sl, al := steps(letters)
		sd, ad := steps(digits)
		if sl*5 >= al*4 && sd*5 >= ad*4 {
			return true
		}
	}
	// The same few characters again and again: abcabcabcabc.
	for n := 2; n <= 5 && n*3 <= len(t); n++ {
		if strings.Repeat(t[:n], len(t)/n) == t[:len(t)/n*n] {
			return true
		}
	}
	return false
}

// wordy says whether v is plainly words: the value of a setting, a sentence,
// a name. A digit or a sign other than one that separates ends that.
func wordy(v string) bool {
	letters := 0
	for _, r := range v {
		switch {
		case unicode.IsLetter(r) || unicode.IsMark(r):
			letters++
		case strings.ContainsRune(" -_./:,'’()", r):
		default:
			return false
		}
	}
	return letters > 0 && !(len(v) >= 16 && letters == len(v) && jumbled(v))
}

var (
	versionLike  = regexp.MustCompile(`^[~^<>=v ]{0,3}\d+(?:\.\d+){1,3}(?:[-+.][0-9A-Za-z.-]+)?$`)
	dateLike     = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}(?:[T ]\d{2}:\d{2}(?::\d{2}(?:\.\d+)?)?(?:Z|[+-]\d{2}:?\d{2})?)?$`)
	unitLike     = regexp.MustCompile(`^\d+(?:\.\d+)?\s?[A-Za-z%]{1,4}$`)
	schemeLike   = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]{1,30}://`)
	emailLike    = regexp.MustCompile(`^[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}$`)
	hostLike     = regexp.MustCompile(`^(?:[A-Za-z0-9-]+\.)+[A-Za-z]{2,}(?::\d{1,5})?(?:/[\w./-]*)?$|^\d{1,3}(?:\.\d{1,3}){3}(?::\d{1,5})?$`)
	pathLike     = regexp.MustCompile(`^(?:[A-Za-z]:[\\/]|\.{0,2}/|~/)`)
	pathTail     = regexp.MustCompile(`\.[a-z0-9]{2,5}$`)
	lowerPath    = regexp.MustCompile(`^[a-z0-9._/~{}:-]+$`)
	selectorLike = regexp.MustCompile(`^[#.][A-Za-z][\w-]*$|\[[a-z-]+[~|^$*]?=`)
	patternLike  = regexp.MustCompile(`^\^|\[[a-zA-Z0-9]-[a-zA-Z0-9]|\\[dwsb]|\(\?[:=!<]|\.\*|\.\+`)
	ruleLike     = regexp.MustCompile(`^[a-z_]+(?::[\w,.]+)?(?:[|,][a-z_]+(?:[:=][\w,.]+)?)+$`)
	verbLike     = regexp.MustCompile(`%[-+#0]?\d*[sdvqxT]|\{\d*\}|%@`)
	publicKey    = regexp.MustCompile(`^(?:ssh-(?:rsa|ed25519|dss)|ecdsa-sha2-|sk-(?:ssh|ecdsa)-|AAAA(?:[BC]3NzaC1|E2VjZHNh|[GI]nNrL)|-----BEGIN (?:PUBLIC|CERTIFICATE|RSA PUBLIC))`)
	prefixLike   = regexp.MustCompile(`^[A-Za-z_ .-]+[=:]$`)
	digestLike   = regexp.MustCompile(`^(?i:sha(?:1|256|384|512)|md5)[-:=]`)
	digestName   = regexp.MustCompile(`(?i)^(?:hmac-?)?(?:sha-?\d{1,3}|md5|aes-?\d{3}|rsa-?\w{0,8}|ed25519|hs\d{3}|rs\d{3}|es\d{3}|p-?\d{3})(?:-[a-z0-9-]{2,20})?$`)
	// The beginning of a picture in base64: PNG, JPEG, GIF, WebP, SVG, ICO.
	pictureLike = regexp.MustCompile(`^(?:iVBORw0KGgo|/9j/|R0lGOD[dl]h|UklGR|PHN2Z|AAABAA)`)
	// What Java prints for an object that says nothing of itself:
	// com.acme.Token@6d06d69c.
	objectLike = regexp.MustCompile(`^(?:[a-z][a-z0-9_]*\.)+[A-Z][\w$]*@[0-9a-f]{1,8}$`)
	// A value of a SealedSecret of Kubernetes, which is encrypted and made to
	// be kept with the program: two bytes that give the length of a key, and
	// the key of 512 bytes.
	sealed = regexp.MustCompile(`^Ag[A-D][A-Za-z0-9+/]{680}`)
)

// otherThing says whether v is plainly something that is not a secret: a
// number, a version, a date, an address, a path, a host, a pattern.
func otherThing(v string) bool {
	switch strings.ToLower(v) {
	case "true", "false", "yes", "no", "on", "off", "null", "nil", "none", "undefined", "nan":
		return true
	}
	if len(v) > maxShape {
		return schemeLike.MatchString(v) || publicKey.MatchString(v) || sealed.MatchString(v)
	}
	if _, err := strconv.ParseFloat(v, 64); err == nil {
		return true
	}
	for _, re := range []*regexp.Regexp{versionLike, dateLike, unitLike, schemeLike, emailLike, hostLike, selectorLike, patternLike,
		ruleLike, verbLike, publicKey, prefixLike, digestLike, digestName, pictureLike, objectLike} {
		if re.MatchString(v) {
			return true
		}
	}
	return pathLike.MatchString(v) && (pathTail.MatchString(v) || strings.Count(v, "/") >= 2 && lowerPath.MatchString(v))
}

// setElsewhere says whether v, where a password is expected, only says where
// the password is, or that there is none: a file, an address, off.
func setElsewhere(v string) bool {
	switch strings.ToLower(v) {
	case "true", "false", "disabled", "enabled", "disable", "enable", "undefined":
		return true
	}
	return schemeLike.MatchString(v) || publicKey.MatchString(v) || pathLike.MatchString(v) && strings.Count(v, "/") >= 2 && lowerPath.MatchString(v)
}

// namedOther says whether v is what has to stand under a name although the name
// speaks of a secret: the folder that a shell is in, the id of a key of GnuPG,
// the key of a row in a database, the label of a field that has to be filled in
// ("Kennwort*").
func namedOther(name, v string) bool {
	switch name {
	case "PWD":
		return pathLike.MatchString(v)
	case "ClientToken": // with it AWS knows a request that was sent twice
		return uuidLike.MatchString(v)
	}
	if label := strings.TrimRight(v, " *:?"); label != v && !strings.ContainsAny(label, "0123456789") && SecretName(label) {
		return true
	}
	w := words(name)
	last, prev := len(w)-1, len(w)-2
	switch {
	case last < 0:
	case w[last] == "signingkey", w[last] == "key" && (slices.Contains(w, "gpg") || slices.Contains(w, "pgp")):
		return pgpID.MatchString(v)
	case w[last] == "key" && prev >= 0 && (w[prev] == "primary" || w[prev] == "secondary"):
		return uuidLike.MatchString(v)
	}
	return false
}

var (
	pgpID    = regexp.MustCompile(`^(?:0x)?(?:[0-9A-F]{8}|[0-9A-F]{16}|[0-9A-F]{40})!?$`)
	uuidLike = regexp.MustCompile(`^(?i:[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12})$`)
	// advice is what stands in the place of a password and speaks of it: "min. 8
	// characters", "see 1Password".
	advice = regexp.MustCompile(`(?i)\b(?:min|max|chars?|characters?|letters?|digits?|signs?|symbols?|see|ask|same|1password|bitwarden|keepass|vault)\b`)
)

func digitsOnly(v string) bool {
	return strings.Trim(v, "0123456789") == ""
}

// ---- values that look like a secret ----------------------------------------------

// manySigns says whether v is a long value of letters, digits and all the
// other signs of a keyboard, a space among them, as the keys and salts of
// WordPress are.
func manySigns(v string) bool {
	n := len(v)
	if n < 32 || n > maxShape {
		return false
	}
	var seen [256]bool
	var lower, upper, digits, signs, spaces, distinct int
	for i := 0; i < n; i++ {
		c := v[i]
		if !seen[c] {
			seen[c] = true
			distinct++
		}
		switch {
		case c >= 'a' && c <= 'z':
			lower++
		case c >= 'A' && c <= 'Z':
			upper++
		case c >= '0' && c <= '9':
			digits++
		case c == ' ':
			spaces++
		case c > ' ' && c < 0x7f:
			signs++
		default:
			return false
		}
	}
	return lower*10 >= n && upper*10 >= n && digits*20 >= n && signs*6 >= n && spaces*16 <= n && distinct*2 >= min(n, 64)
}

// machineMade says whether v looks as if a program made it: long enough, and
// without the order that words and names have.
func machineMade(v string) bool {
	return manySigns(v) || len(v) >= 16 && unordered(v)
}

// unordered is the part of machineMade that looks at the order of the characters.
func unordered(v string) bool {
	n := len(v)
	if strings.ContainsAny(v, " \t") {
		return false
	}
	var count [256]int
	var digits, letters int
	for i := 0; i < n; i++ {
		c := v[i]
		count[c]++
		switch {
		case c >= '0' && c <= '9':
			digits++
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z':
			letters++
		}
	}
	if letters == 0 || (digits+letters)*4 < n*3 {
		return false
	}
	var h float64
	for _, k := range count {
		if k > 0 {
			p := float64(k) / float64(n)
			h -= p * math.Log2(p)
		}
	}
	if h < 2.8 || n >= 24 && h < 3.0 {
		return false
	}
	if base64Like(v) && jumbled(v) {
		return true // few digits, or none
	}
	if digits == 0 {
		return false
	}
	// Words keep letters with letters and digits with digits, and change
	// case at the start of a word. What a program makes mixes them.
	kind := func(c byte) int {
		switch {
		case c >= '0' && c <= '9':
			return 1
		case c >= 'a' && c <= 'z':
			return 2
		case c >= 'A' && c <= 'Z':
			return 3
		}
		return 0
	}
	var mix, pairs, flips, letterPairs int
	// In aNameLikeThis a small letter has another one beside it. In a random
	// text half of them stand alone.
	var small, alone int
	for i := 0; i < n; i++ {
		b := kind(v[i])
		if b == 2 && (i == 0 || kind(v[i-1]) != 2) {
			small++
			if i+1 == n || kind(v[i+1]) != 2 {
				alone++
			}
		}
		if i == 0 {
			continue
		}
		a := kind(v[i-1])
		if a == 0 || b == 0 {
			continue
		}
		pairs++
		if (a == 1) != (b == 1) {
			mix++
		}
		if a >= 2 && b >= 2 {
			letterPairs++
			if a != b {
				flips++
			}
		}
	}
	return pairs > 0 && (mix*100 >= pairs*15 || letterPairs >= 6 && flips*100 >= letterPairs*25 && small >= 3 && alone*4 >= small)
}

// base64Like says whether v has letters and digits only, or the few signs of
// base64 among them. A name of several words has other signs.
func base64Like(v string) bool {
	v = strings.TrimRight(v, "=")
	signs := 0
	for i := 0; i < len(v); i++ {
		if v[i] == '+' || v[i] == '/' {
			signs++
		} else if !wordish(v[i]) || v[i] == '_' {
			return false
		}
	}
	return signs*8 <= len(v)
}

// chosen says whether v looks like a password that a person made up: letters
// with digits and with the signs or capitals that sites ask for.
func chosen(v string) bool {
	if len(v) < 8 || len(v) > 40 || weakest.MatchString(v) {
		return false
	}
	var lower, upper, digit, sign, other int
	for _, r := range v {
		switch {
		case r >= '0' && r <= '9':
			digit++
		case unicode.IsUpper(r):
			upper++
		case unicode.IsLetter(r):
			lower++
		case strings.ContainsRune("!@#$%^&*+=?~|;", r):
			sign++
		case r < 0x20 || r == utf8.RuneError || strings.ContainsRune("\\\"'`<>(){}[]", r):
			return false // a piece of a program, or of a text with escapes
		default:
			other++ // - _ . , / : and the like, which names have too
		}
	}
	letters := lower + upper
	switch {
	case letters < 3 || digit+sign == 0 || other > 2:
		return false
	case sign > 0 && digit > 0:
		return true
	case sign > 0 && upper > 0 && lower > 0:
		return true
	case digit > 0 && upper > 0 && lower > 0:
		return other == 0 || digit >= 2
	}
	// Small letters and digits: dragonfly77. As often the name of a thing.
	return digit >= 2 && other == 0 && len(v) >= 12 && letters >= 3
}

// weakest are Password123!, Admin@2024 and the like: what an example or a
// test asks for as often as somebody uses it.
var weakest = regexp.MustCompile(`(?i)^(?:my|the|new|old|your|test|user|db|root|admin)?(?:pass|password|passwd|passwort|p[a@4][s5$]{2}w[o0]rd|admin|root|user|test|welcome|secret|qwerty|letmein|demo|guest)[!@#$%&*._-]{0,2}\d{0,4}[!@#$%&*?._-]{0,3}$`)

// appPassword is what Google and Yahoo show for an app: sixteen small letters
// in groups of four.
var appPassword = regexp.MustCompile(`^[a-z]{4} [a-z]{4} [a-z]{4} [a-z]{4}$`)

// recoveryPhrase says whether v has the form of the words that open a wallet:
// 12, 15, 18, 21 or 24 of them, each of three to eight small letters.
func recoveryPhrase(v string) bool {
	ws := strings.FieldsFunc(v, func(r rune) bool { return r == ' ' || r == ',' })
	if n := len(ws); n < 12 || n > 24 || n%3 != 0 {
		return false
	}
	for _, w := range ws {
		if len(w) < 3 || len(w) > 8 || strings.Trim(w, "abcdefghijklmnopqrstuvwxyz") != "" {
			return false
		}
	}
	return true
}
