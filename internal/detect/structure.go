package detect

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf8"

	"claimtag/internal/literal"
)

// This file goes through a text once and stops at every place that one of
// the rules begins at. A rule looks at the text around that place only, so
// the time the search takes does not grow with the length of a line.

// triggers are the texts that rules begin at, besides the hints of names.
var triggers = []struct {
	text string
	rule func(s *search, at int)
}{
	{"://", (*search).address},
	{"authorization", (*search).authorization},
	{"bearer ", (*search).bearer},
	{"cookie", (*search).cookie},
	{"machine ", (*search).netrc},
	{`"auth"`, (*search).packedLogin},
	{"_auth", (*search).packedLogin},
	{"kind", (*search).kubeSecret},
	{`"kty"`, (*search).webKey},
	{"identified by", (*search).identifiedBy},
	{"identified with", (*search).identifiedBy},
	{"$2a$", (*search).passwordHash}, {"$2b$", (*search).passwordHash}, {"$2y$", (*search).passwordHash},
	{"$6$", (*search).passwordHash}, {"$5$", (*search).passwordHash}, {"$y$", (*search).passwordHash},
	{"$argon2", (*search).passwordHash}, {"$apr1$", (*search).passwordHash},
	{"putty-user-key-file-", (*search).putty},
}

var spots, commandAt = func() (*literal.Set, int) {
	var texts []string
	for _, t := range triggers {
		texts = append(texts, t.text)
	}
	commandAt := len(texts)
	for _, c := range commands {
		texts = append(texts, c.word)
	}
	return literal.New(append(texts, hints...), true), commandAt
}()

func (s *search) structure() {
	spots.Each(s.text, func(t, at int) bool {
		switch {
		case t < commandAt:
			triggers[t].rule(s, at)
		case t < commandAt+len(commands):
			s.command(t-commandAt, at)
		case s.kind != kindLock:
			s.name(at, at+len(hints[t-commandAt-len(commands)]))
		}
		return len(s.out) < maxFinds
	})
	switch s.form {
	case formNetrc:
		s.netrcFile()
	case formPgpass, formS3fs:
		s.passwordFile()
	}
	if s.kind == kindEnv {
		s.hosts()
	}
	if !s.decoded {
		s.table()
	}
	s.awsSecret()
}

// login says how sure it is that pass is the password of user. The place is
// one for passwords, so little is asked of the value.
func login(user, pass string) Sure {
	if pass == user || strings.ContainsAny(pass, "{}") && !machineMade(pass) {
		return 0
	}
	sure := judge(pass, password, true)
	if sure == Possible && len(pass) >= 10 && !wordy(pass) && !otherThing(pass) {
		return Likely
	}
	if sure == 0 && len(pass) >= 8 && wordy(pass) && !standIn(pass) && !reference(pass) {
		return Possible
	}
	return sure
}

// login is the same for a place in this text. In a file made for logins, and
// after the option for it in a command that was typed, a bad password counts as
// well.
func (s *search) login(user, pass string) Sure {
	if (s.kind == kindEnv || s.form == formTyped) && len(pass) >= 6 && pass != user && !Unset(pass) {
		return Likely
	}
	return login(user, pass)
}

// ---- a login inside an address -------------------------------------------------

// maxAddress is how much of an address is read to find the login in it.
const maxAddress = 1024

// address looks at scheme://user:PASSWORD@host and scheme://TOKEN@host.
func (s *search) address(at int) {
	t := s.text
	begin := at
	for begin > 0 && at-begin < 32 && (wordish(t[begin-1]) || t[begin-1] == '+' || t[begin-1] == '.' || t[begin-1] == '-') {
		begin--
	}
	if begin == at {
		return
	}
	from := at + 3
	end := from
	for end < len(t) && end-from < maxAddress && t[end] > ' ' && bytes.IndexByte([]byte("\"'`<>\\"), t[end]) < 0 {
		end++
	}
	whole := t[from:end]
	auth := whole
	if i := bytes.IndexAny(whole, "/?#"); i >= 0 {
		auth = whole[:i]
	}
	sign := bytes.LastIndexByte(auth, '@')
	colon := bytes.IndexByte(whole, ':')
	if sign < 0 {
		// A password with a / in it ends the address too early for most
		// programs: user:pa/ss@host. After a port there is no password.
		if colon < 0 || colon > len(auth) || bytes.IndexByte(whole, '@') < 0 {
			return
		}
		sign = bytes.IndexByte(whole, '@')
		if rest := bytes.TrimLeft(whole[colon+1:sign], "0123456789"); len(rest) == 0 || rest[0] == '/' || rest[0] == '?' || rest[0] == '#' {
			return
		}
	}
	host := whole[sign+1:]
	if len(host) == 0 || !wordish(host[0]) && host[0] != '[' && host[0] != '$' && host[0] != '{' && host[0] != '%' {
		return
	}
	if colon >= 0 && colon < sign {
		user, pass := string(whole[:colon]), string(whole[colon+1:sign])
		if port.MatchString(pass) {
			return // host:5432;user=a@b
		}
		if pass == "" || pass == "x-oauth-basic" || pass == "x" {
			sign, pass = colon, "" // the token stands in the user's place
		} else {
			if sure := s.login(user, pass); sure > 0 {
				s.add("url-password", "a password inside an address", s.nameBefore(begin), sure, from+colon+1, from+sign)
			}
			return
		}
	}
	token := string(whole[:sign])
	// The key in the address of an error tracker is made to be seen.
	if len(token) >= 20 && machineMade(token) && !reference(token) && !standIn(token) && !bytes.Contains(host, []byte("sentry")) {
		s.add("url-token", "a token inside an address", s.nameBefore(begin), Likely, from, from+sign)
	}
}

// nameBefore returns the name that the value at i is given to, in the most
// common forms: NAME=..., "name": "...", name: '...'.
func (s *search) nameBefore(i int) string {
	back := func(set string) {
		for n := 0; n < 40 && i > 0 && strings.IndexByte(set, s.text[i-1]) >= 0; n++ {
			i--
		}
	}
	back("\"'` ")
	if i == 0 || s.text[i-1] != '=' && s.text[i-1] != ':' {
		return ""
	}
	i--
	back("\"'` ")
	l, _ := s.wholeName(i, i)
	if l == i {
		return ""
	}
	return string(s.text[l:i])
}

var port = regexp.MustCompile(`^\d{1,5}[;,/?#]`)

func wordish(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z' || b == '_'
}

// ---- headers of HTTP --------------------------------------------------------------

var authValue = regexp.MustCompile("(?i)^authorization[\"']?\\]?[ \\t]{0,3}(?:[:=,(]|=>)[ \\t]{0,3}[\"'`]?[ \\t]{0,3}(?:(bearer|basic|token|bot|apikey|api-key|digest|negotiate|ntlm|aws4-hmac-sha256|hawk|snowflake)(?:[ \\t]{1,3}|:|%20))?([^\\s\"'`,;<>\\\\]+)")

func (s *search) authorization(at int) {
	t := s.text
	window := t[at:min(at+maxValue, len(t))]
	m := authValue.FindSubmatchIndex(window)
	if m == nil {
		return
	}
	how := ""
	if m[2] >= 0 {
		how = strings.ToLower(string(window[m[2]:m[3]]))
	}
	from, to := at+m[4], at+m[5]
	v := string(t[from:to])
	switch how {
	case "digest", "negotiate", "ntlm", "aws4-hmac-sha256", "hawk":
		return // an answer worked out for one request, not a secret that can be used again
	case "basic":
		if user, pass, ok := unpack(v); ok {
			if sure := login(user, pass); sure > 0 {
				s.add("auth-header", "a login in an Authorization header", "", sure, from, to)
			}
		}
		return
	}
	s.token(v, from, to)
}

var tokenLike = regexp.MustCompile(`^[A-Za-z0-9._~+/=|:%-]+$`)

func (s *search) token(v string, from, to int) {
	if !tokenLike.MatchString(v) {
		return // a piece of a program
	}
	if sure := judge(v, made, true); sure > 0 {
		s.add("auth-header", "a token in an Authorization header", "", sure, from, to)
	}
}

// bearer looks at "Bearer TOKEN" without the header's name before it.
func (s *search) bearer(at int) {
	t := s.text
	from := at + len("bearer ")
	to := from
	for to < len(t) && to-from < maxValue && (wordish(t[to]) || bytes.IndexByte([]byte("-._~+/="), t[to]) >= 0) {
		to++
	}
	if v := string(t[from:to]); machineMade(v) {
		s.token(v, from, to)
	}
}

var (
	cookieLine  = regexp.MustCompile("(?i)^cookies?[\"']?[ \\t]{0,3}[:=,][ \\t]{0,3}[\"'`]?")
	cookiePair  = regexp.MustCompile(`([A-Za-z0-9_.-]{2,60})=([^;\s"'<>\\]{16,})`)
	cookieNames = regexp.MustCompile(`(?i)sess|sid\b|^sid|auth|token|jwt|login|remember|sso|psid|identity|credential`)
)

// cookie looks at the cookies of a request, as a browser's developer tools
// copy them. Whoever has the one of a session is logged in.
func (s *search) cookie(at int) {
	t := s.text
	if at < s.cookieEnd || at > 0 && wordish(t[at-1]) {
		return
	}
	window := t[at:min(at+2*maxValue, len(t))]
	if nl := bytes.IndexByte(window, '\n'); nl >= 0 {
		window = window[:nl]
	}
	m := cookieLine.FindIndex(window)
	if m == nil {
		return
	}
	s.cookieEnd = at + len(window)
	for _, p := range cookiePair.FindAllSubmatchIndex(window[m[1]:], 64) {
		name := string(window[m[1]+p[2] : m[1]+p[3]])
		v := string(window[m[1]+p[4] : m[1]+p[5]])
		if !cookieNames.MatchString(name) || strings.Contains(strings.ToLower(name), "csrf") || !machineMade(v) || standIn(v) {
			continue
		}
		s.add("cookie", "the cookie of a session", name, Likely, at+m[1]+p[4], at+m[1]+p[5])
	}
}

// ---- user and password packed or side by side ------------------------------------

// unpack opens user:password written as base64.
func unpack(packed string) (user, pass string, ok bool) {
	packed = strings.TrimRight(packed, "=")
	if len(packed) < 6 || len(packed) > maxValue {
		return "", "", false
	}
	raw, err := base64.RawStdEncoding.DecodeString(packed)
	if err != nil {
		raw, err = base64.RawURLEncoding.DecodeString(packed)
	}
	if err != nil || !utf8.Valid(raw) {
		return "", "", false
	}
	for _, c := range raw {
		if c < 0x20 || c == 0x7f {
			return "", "", false
		}
	}
	user, pass, ok = strings.Cut(string(raw), ":")
	return user, pass, ok && user != "" && pass != ""
}

var packed = regexp.MustCompile(`^(?:"auth"[ \t]*:[ \t]*"|_auth[ \t]*=[ \t]*"?)([A-Za-z0-9+/_-]+={0,2})`)

// packedLogin looks at "auth" in Docker's config.json and _auth in .npmrc.
func (s *search) packedLogin(at int) {
	window := s.text[at:min(at+maxValue, len(s.text))]
	m := packed.FindSubmatchIndex(window)
	if m == nil {
		return
	}
	if user, pass, ok := unpack(string(window[m[2]:m[3]])); ok {
		if sure := login(user, pass); sure > 0 {
			s.add("packed-login", "a login written as base64", "auth", sure, at+m[2], at+m[3])
		}
	}
}

// netrc reads "machine NAME login USER password PASSWORD": the pairs stand in
// any order, on one line or on several.
func (s *search) netrc(at int) {
	if s.form == formNetrc || at > 0 && wordish(s.text[at-1]) {
		return
	}
	window := s.text[at:min(at+2000, len(s.text))]
	words := netrcWord.FindAllIndex(window, 10)
	user, from, to := "", 0, 0
pairs:
	for i := 2; i+1 < len(words); i += 2 {
		value := words[i+1]
		switch strings.ToLower(string(window[words[i][0]:words[i][1]])) {
		case "login":
			user = string(window[value[0]:value[1]])
		case "password":
			from, to = value[0], value[1]
		case "account":
		default:
			break pairs
		}
	}
	if user == "" || to == 0 || bytes.HasPrefix(window[from:], []byte("[hidden by claimtag: ")) { // a note has spaces in it
		return
	}
	if at > 0 { // in quotes, the last word has their end on it, and what follows in the sentence
		if last, quoted := closing[s.text[at-1]]; quoted {
			if end := bytes.LastIndexByte(window[from:to], last); end > 0 && window[from+end-1] != '\\' {
				to = from + end
			}
		}
	}
	if sure := s.login(user, string(window[from:to])); sure > 0 {
		s.add("netrc", "a password in a .netrc entry", "", sure, at+from, at+to)
	}
}

var closing = map[byte]byte{'"': '"', '\'': '\'', '`': '`', '(': ')', '<': '>'}

var (
	netrcWord     = regexp.MustCompile(`\S+`)
	netrcPassword = regexp.MustCompile(`(?im)(?:^|[ \t])passw(?:or)?d[ \t]+(?:"([^"\n]+)"|(\S+))`)
)

// netrcFile reads a whole .netrc, or some of its lines.
func (s *search) netrcFile() {
	for _, m := range netrcPassword.FindAllSubmatchIndex(s.text, maxFinds) {
		from, to := m[4], m[5]
		if m[2] >= 0 {
			from, to = m[2], m[3]
		}
		if value := string(s.text[from:to]); !strings.HasPrefix(value, "[hidden") {
			if sure := s.login("", value); sure > 0 {
				s.add("netrc", "a password in a .netrc entry", "", sure, from, to)
			}
		}
	}
}

// passwordFile reads PostgreSQL's .pgpass, host:port:database:user:password,
// and s3fs's .passwd-s3fs, bucket:key:secret, where the bucket may be missing.
func (s *search) passwordFile() {
	for start := 0; start < len(s.text); {
		end := lineEnd(s.text, start)
		line := bytes.TrimRight(s.text[start:end], "\r")
		parts := bytes.SplitN(line, []byte(":"), 5)
		n := len(parts)
		if s.inListing(start) && (n != 2 || bytes.HasPrefix(parts[1], []byte(" "))) {
			n = 0 // judged without its number, which may end with a colon as well
		}
		if len(line) > 0 && line[0] != '#' && (n == 5 || s.form == formS3fs && (n == 2 || n == 3)) {
			if sure := s.login(string(parts[n-2]), string(parts[n-1])); sure > 0 {
				rule, name := "pgpass", "a password in a .pgpass entry"
				if s.form == formS3fs {
					rule, name = "s3fs", "a secret key in a .passwd-s3fs entry"
				}
				s.add(rule, name, "", sure, start+len(line)-len(parts[n-1]), start+len(line))
			}
		}
		start = end + 1
	}
}

// hosts finds the tokens that a file made for logins keeps under the names of
// hosts: "gitlab.example.com": "TOKEN".
func (s *search) hosts() {
	for _, m := range hostToken.FindAllSubmatchIndex(s.text, maxFinds) {
		if v := string(s.text[m[2]:m[3]]); machineMade(v) && !reference(v) && !otherThing(v) {
			s.add("host-token", "a token kept for a host", "", Likely, m[2], m[3])
		}
	}
}

var hostToken = regexp.MustCompile(`"(?:https?://)?[A-Za-z0-9][A-Za-z0-9.-]*\.[A-Za-z]{2,}(?::\d+)?/?"[ \t]*:[ \t]*"([^"\s]{16,1000})"`)

var sqlLogin = regexp.MustCompile(`(?i)^identified (?:by|with [\w']{3,40} (?:by|as))[ \t]+(?:password[ \t]+)?(?:'([^'\n]{1,200})'|"([^"\n]{1,200})")`)

func (s *search) identifiedBy(at int) {
	window := s.text[at:min(at+600, len(s.text))]
	m := sqlLogin.FindSubmatchIndex(window)
	if m == nil {
		return
	}
	from, to := m[2], m[3]
	if from < 0 {
		from, to = m[4], m[5]
	}
	if sure := login("", string(window[from:to])); sure > 0 {
		s.add("sql-login", "a password in a statement of SQL", "", sure, at+from, at+to)
	}
}

// ---- the data of a Kubernetes Secret -----------------------------------------------

var (
	kubeKind  = regexp.MustCompile(`^kind["']?[ \t]*:[ \t]*["']?Secret["']?[ \t]*[,\r\n}]`)
	kubeBlock = regexp.MustCompile(`(?m)^([ \t]*)["']?(data|stringData)["']?:[ \t]*\{?[ \t]*\r?\n`)
	kubeEntry = regexp.MustCompile(`^([ \t]+)["']?([A-Za-z0-9_.-]{1,200})["']?:[ \t]*(?:"([^"]+)"|'([^']+)'|([^\s"'#|>&*{\[][^\s#]*))[ \t]*,?[ \t]*(?:#.*)?$`)
)

func (s *search) kubeSecret(at int) {
	t := s.text
	if at < s.kubeEnd || !kubeKind.Match(t[at:min(at+60, len(t))]) {
		return
	}
	// A file may hold several documents: only the one around this place. It
	// may be a list of Secrets, and is read once.
	from, to := max(s.kubeEnd, at-1<<16), min(at+1<<18, len(t))
	if i := bytes.LastIndex(t[from:at], []byte("\n---")); i >= 0 {
		from += i + 1
	}
	if i := bytes.Index(t[at:to], []byte("\n---")); i >= 0 {
		to = at + i + 1
	}
	doc := t[from:to]
	s.kubeEnd = to
	for _, b := range kubeBlock.FindAllSubmatchIndex(doc, -1) {
		indent, plain := b[3]-b[2], string(doc[b[4]:b[5]]) == "stringData"
		for start := b[1]; start < len(doc); {
			end := len(doc)
			if i := bytes.IndexByte(doc[start:], '\n'); i >= 0 {
				end = start + i
			}
			line := bytes.TrimRight(doc[start:end], "\r")
			m := kubeEntry.FindSubmatchIndex(line)
			if len(bytes.TrimSpace(line)) > 0 && m == nil && indentOf(line) <= indent {
				break // the block is over
			}
			if m != nil {
				if m[3]-m[2] <= indent {
					break
				}
				for g := 6; g <= 10; g += 2 {
					if m[g] >= 0 {
						s.kept(string(line[m[4]:m[5]]), plain, from+start+m[g], from+start+m[g+1])
					}
				}
			}
			start = end + 1
		}
	}
}

func indentOf(line []byte) int {
	return len(line) - len(bytes.TrimLeft(line, " \t"))
}

// kept judges a value in a place that is made for keeping secrets. The name
// beside it need not say so.
func (s *search) kept(key string, plain bool, start, end int) {
	v := string(s.text[start:end])
	if !plain {
		raw, err := base64.StdEncoding.DecodeString(v)
		if err != nil || !texty(raw) {
			return // not base64, or not text. A key block inside is found as what it is.
		}
		v = strings.TrimSpace(string(raw))
	}
	if strings.Contains(v, "-----BEGIN ") {
		return
	}
	c, _, _ := classify(words(key))
	if c == notSecret {
		c = password // whatever is kept here is kept as a secret
	}
	sure := judge(v, c, true)
	if sure == Possible && len(v) >= 10 {
		sure = Likely
	}
	if sure > 0 {
		s.add("kube-secret", "a value in a Kubernetes Secret", key, sure, start, end)
	}
}

// ---- keys in forms of their own -----------------------------------------------------

// webKey looks at the private part of a JSON Web Key.
func (s *search) webKey(at int) {
	t := s.text
	open := bytes.LastIndexByte(t[max(0, at-maxValue):at], '{')
	if open < 0 {
		return
	}
	open += max(0, at-maxValue)
	end := bytes.IndexByte(t[at:min(at+2*maxValue, len(t))], '}')
	if end < 0 {
		return
	}
	end += at + 1
	var key struct {
		Kty, D, K string
	}
	if json.Unmarshal(t[open:end], &key) != nil {
		return
	}
	secret, name := key.D, `"d"`
	if key.Kty == "oct" {
		secret, name = key.K, `"k"`
	}
	if len(secret) < 16 || standIn(secret) {
		return
	}
	i := bytes.Index(t[open:end], []byte(name))
	if i < 0 {
		return
	}
	if j := bytes.Index(t[open+i+3:end], []byte(secret)); j >= 0 {
		s.add("web-key", "the private part of a JSON Web Key", "", Certain, open+i+3+j, open+i+3+j+len(secret))
	}
}

var puttyPrivate = regexp.MustCompile(`(?m)^Private-Lines:[ \t]*\d+[ \t]*\r?\n((?:[A-Za-z0-9+/=]{1,80}[ \t]*(?:\r?\n|$))+)`)

func (s *search) putty(at int) {
	window := s.text[at:min(at+1<<15, len(s.text))]
	if m := puttyPrivate.FindSubmatchIndex(window); m != nil {
		s.add("putty-key", "a private key of PuTTY", "", Certain, at+m[2], at+m[3])
	}
}

var hashForm = regexp.MustCompile(`^\$(?:2[aby]\$\d\d\$[./A-Za-z0-9]{53}|(?:5|6)\$(?:rounds=\d+\$)?[./A-Za-z0-9]{1,16}\$[./A-Za-z0-9]{43,86}|y\$[./A-Za-z0-9]{3,16}\$[./A-Za-z0-9]{8,64}\$[./A-Za-z0-9]{43}|argon2(?:id|i|d)\$v=\d+\$m=\d+,t=\d+,p=\d+\$[A-Za-z0-9+/]{8,}\$[A-Za-z0-9+/]{16,}|apr1\$[./A-Za-z0-9]{1,8}\$[./A-Za-z0-9]{22})`)

// passwordHash looks at what a system keeps in place of a password. The
// password is not in it, but it can be guessed at with it.
func (s *search) passwordHash(at int) {
	if m := hashForm.FindIndex(s.text[at:min(at+400, len(s.text))]); m != nil {
		s.add("password-hash", "the hash of a password", "", Possible, at, at+m[1])
	}
}

var fortyLong = regexp.MustCompile(`(?:^|[^A-Za-z0-9/+=])([A-Za-z0-9/+]{40})(?:[^A-Za-z0-9/+=]|$)`)

// awsSecret looks for the secret half of an AWS key near the half that has a
// form of its own.
func (s *search) awsSecret() {
	for _, f := range s.out[:len(s.out):len(s.out)] {
		if f.Rule != "format/aws-access-key-id" {
			continue
		}
		from, to := max(0, f.Start-300), min(f.End+300, len(s.text))
		for _, m := range fortyLong.FindAllSubmatchIndex(s.text[from:to], 8) {
			v := string(s.text[from+m[2] : from+m[3]])
			if machineMade(v) && strings.ToLower(v) != v && strings.ToUpper(v) != v && !standIn(v) {
				s.add("aws-secret", "an AWS secret access key", "", Likely, from+m[2], from+m[3])
			}
		}
	}
}
