package detect

import (
	"bytes"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// This file finds values that stand under a name that says secret:
//
//	DB_PASSWORD=...            "apiKey": "..."          <password>...</password>
//	const token: string = "..."      --api-token ...    ;Password=...;
//	name: DB_PASSWORD, value: ...    define('KEY', '...')    my password is ...

const maxName = 100

// nameRune says whether r can be a part of a name.
func nameRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsMark(r) || r == '_' || r == '-' || r == '.'
}

// wholeName returns the name that the text at from..to is a part of, or an
// empty one when it is too long to be a name.
func (s *search) wholeName(from, to int) (int, int) {
	t := s.text
	for from > 0 {
		r, n := utf8.DecodeLastRune(t[:from])
		if !nameRune(r) || r == utf8.RuneError {
			break
		}
		from -= n
		if to-from > maxName {
			return 0, 0
		}
	}
	for to < len(t) {
		r, n := utf8.DecodeRune(t[to:])
		if !nameRune(r) || r == utf8.RuneError {
			break
		}
		to += n
		if to-from > maxName {
			return 0, 0
		}
	}
	return from, to
}

// name looks at the name that holds the hint at from..to.
func (s *search) name(from, to int) {
	for to > from && bytes.IndexByte([]byte("=: \""), s.text[to-1]) >= 0 {
		to-- // the sign that ends a short hint, such as _pat=
	}
	if from < s.nameEnd {
		return // a part of the name before
	}
	l, r := s.wholeName(from, to)
	if l == r {
		s.nameEnd = to
		return
	}
	s.nameEnd = r
	for l < r && (s.text[l] == '-' || s.text[l] == '.') {
		l++
	}
	for r > l && (s.text[r-1] == '-' || s.text[r-1] == '.') {
		r--
	}
	w := words(string(s.text[l:r]))
	c, many, doubt := classify(w)
	before := byte(0)
	if l > 0 {
		before = s.text[l-1]
	}
	if before == '/' && bytes.HasSuffix(s.text[:l], []byte("checksum/")) {
		return // checksum/secret: a hash that Helm charts put on what they start
	}
	// In a sentence a name has spaces: "API key", "mot de passe".
	at := l
	for n := 0; c == notSecret && n < 3 && before == ' ' && (s.kind != kindCode || s.comment(l)); n++ {
		pl, pr := at-1, at-1
		pl, _ = s.wholeName(pl, pr)
		if pl == pr || pl == 0 && pr == 0 {
			break
		}
		w = append(words(string(s.text[pl:pr])), w...)
		if c, many, doubt = classify(w); c != notSecret {
			l = pl
			before = 0
			if l > 0 {
				before = s.text[l-1]
			}
		}
		if at = pl; at == 0 || s.text[at-1] != ' ' {
			break
		}
	}
	// "key" alone is a secret where an address hands it to an API.
	inQuery := before == '?' || before == '&'
	if c == notSecret && inQuery && len(w) == 1 && (w[0] == "key" || w[0] == "sig" || w[0] == "auth") {
		c = made
		if v, ok := s.valueOf(l, r, before, many); !ok || !machineMade(string(s.text[v.from:v.to])) {
			return
		}
	}
	sideways := false
	if c == notSecret {
		weak := false
		if c, weak = mentions(w, s.kind == kindEnv); c == notSecret {
			return
		}
		sideways = weak || s.kind != kindEnv
	}
	if len(s.columns) < 64 && !sideways && s.endsCell(r) {
		s.columns = append(s.columns, column{l, r, c, doubt})
	}
	v, ok := s.valueOf(l, r, before, many)
	if !ok {
		return
	}
	if x := string(s.text[v.from:v.to]); sideways && !machineMade(x) && !(s.kind == kindEnv && chosen(x)) {
		return
	}
	s.nameEnd = max(s.nameEnd, v.from)
	under := string(s.text[l:r])
	if many && v.from == v.to {
		s.list(v, under, c, doubt)
		return
	}
	s.value(v, under, c, doubt)
}

// endsCell says whether a name that ends at r could be alone in the cell of a
// table.
func (s *search) endsCell(r int) bool {
	for r < len(s.text) && (isQuote(s.text[r]) || s.text[r] == '*' || s.text[r] == ' ') {
		r++
	}
	return r < len(s.text) && bytes.IndexByte([]byte(",;|\t\r\n"), s.text[r]) >= 0
}

// span is where a value stands.
type span struct {
	from, to int
	plain    bool // it is the value itself for sure, and not the name of one
}

// value judges what stands under a name.
func (s *search) value(v span, under string, c class, doubt bool) {
	text := string(s.text[v.from:v.to])
	if s.kind == kindEnv && strings.EqualFold(text, under) || s.kind != kindEnv && sameName(text, under) || namedOther(under, text) {
		return
	}
	if v.from > 0 && s.text[v.from-1] == '`' && s.kind != kindCode && strings.Contains(text, " ") {
		return // a command whose output is the value
	}
	sure := judge(text, c, v.plain)
	if sure < Likely && v.plain && (s.kind == kindEnv || s.kind == kindData) {
		sure = max(sure, s.setting(text, c, doubt))
	}
	if sure == 0 {
		return
	}
	if doubt && s.kind != kindEnv {
		sure = Possible
	}
	s.add("secret-name", "a value under a name that says secret", under, sure, v.from, v.to)
}

// setting judges a value that does not look like a secret by itself, in a file
// of settings: DB_PASSWORD=harbornutmeg. In a file that is made for logins
// nothing else would stand under such a name. Elsewhere it may be a label.
func (s *search) setting(v string, c class, doubt bool) Sure {
	if c == phrase || len(v) < 6 {
		return 0
	}
	if s.kind == kindEnv {
		// A password can look like anything: Blue.42.Fox is no host here.
		if Unset(v) || c == password && setElsewhere(v) || c != password && otherThing(v) && !digitsOnly(v) {
			return 0
		}
		return Likely
	}
	if otherThing(v) || reference(v) || standIn(v) || SecretName(v) {
		return 0
	}
	if !doubt && c == password && len(v) >= 8 && !strings.ContainsAny(v, " \t") {
		return Possible
	}
	return 0
}

// list judges the quoted texts of a list: "tokens": ["...", "..."].
func (s *search) list(v span, under string, c class, doubt bool) {
	t := s.text
	i := v.from
	for n := 0; n < 64 && i < len(t); n++ {
		for i < len(t) && (t[i] == ' ' || t[i] == '\t' || t[i] == '\r' || t[i] == '\n' || t[i] == ',' || t[i] == '[') {
			i++
		}
		q, ok := s.quoted(i)
		if !ok || !machineMade(string(t[q.from:q.to])) {
			return
		}
		s.value(q, under, c, doubt)
		i = q.to + 1
	}
}

// blank skips spaces and tabs, at most max of them.
func (s *search) blank(i, max int) int {
	for n := 0; n < max && i < len(s.text) && (s.text[i] == ' ' || s.text[i] == '\t'); n++ {
		i++
	}
	return i
}

// has says whether what stands at i is one of the given texts, and how long
// it is.
func (s *search) has(i int, texts ...string) int {
	for _, t := range texts {
		if len(s.text)-i >= len(t) && string(s.text[i:i+len(t)]) == t {
			return len(t)
		}
	}
	return 0
}

func isQuote(b byte) bool { return b == '"' || b == '\'' || b == '`' }

var (
	// password: string = "...", token *string = "...", String key = "..." is
	// read from the name on, so the type stands between the name and the sign.
	typed = regexp.MustCompile(`^[ \t]*([A-Za-z&*\[<(][\w&*'<>\[\]?.,:| ()-]{0,60}?)[ \t]*(?::=|=)[ \t]*[bBfFrRuU@$]{0,2}["'` + "`" + `]`)
	// The words that lead to a value in a sentence.
	leads = regexp.MustCompile(`^(?:[ \t]*(?:is|was|are|ist|lautet|est|es|è|é|jest|это|は|是|为|為|->|=>|→|–|—)|[ \t]+-)[ \t]*[:=]?[ \t]*`)
	// password for the test database: ...
	about = regexp.MustCompile(`^(?:[ \t]+[\p{L}\p{M}'’()/-]{1,30}){1,5}[ \t]*[:=][ \t]*`)
	// name: DB_PASSWORD, value: ... with a few other properties between.
	thenValue = regexp.MustCompile(`(?i)^["']?[ \t]*,?\s*(?:["']?[a-z_]{2,24}["']?\s*[:=]\s*(?:"[^"\n]{0,80}"|'[^'\n]{0,80}'|[\w.-]{1,40})\s*,?\s*){0,3}?["']?value["']?\s*[:=]\s*`)
	isNamed   = regexp.MustCompile(`(?i)(?:\bname|\bkey|\bid|\bvariable|\bproperty)["']?\s*[:=]\s*["']?$`)
	inElement = regexp.MustCompile(`<[A-Za-z][\w.-]*:$`)
	wrapped   = regexp.MustCompile("^(?:new[ \\t]+)?[\\w.:\\[\\]<>]{1,50}\\([ \\t]*[\"'`]")
	scheme    = regexp.MustCompile(`^(?i:bearer|basic|token|apikey|api-key|bot)[ \t]+`)
	envLine   = regexp.MustCompile(`^[ \t]*(?:-[ \t]+)?(?:export[ \t]+|set[ \t]+|setx[ \t]+|ENV[ \t]+|ARG[ \t]+)?["']?$`)
)

// valueOf finds the value that belongs to the name at l..r.
func (s *search) valueOf(l, r int, before byte, many bool) (v span, ok bool) {
	t := s.text
	i := r
	inQuotes := isQuote(before) && i < len(t) && t[i] == before
	switch {
	case before == '<' || before == ':' && inElement.Match(t[max(0, l-24):l]):
		return s.element(i)
	case inQuotes:
		i++
		before = 0 // the quotation marks are the name's own
	}
	if i < len(t) && t[i] == ']' { // config["password"] = ...
		i++
	} else if i < len(t) && t[i] == '[' { // char password[32] = ...
		if j := bytes.IndexByte(t[i:min(i+12, len(t))], ']'); j > 0 {
			i += j + 1
		}
	}
	// The name may itself be a value: {"key": "DB_PASSWORD", "value": "..."}.
	if isNamed.Match(t[max(0, l-24):l]) {
		if m := thenValue.FindIndex(t[r:min(r+400, len(t))]); m != nil {
			return s.valueAt(r+m[1], 0, false, false)
		}
	}
	spaced := s.blank(i, 120)
	if spaced >= len(t) {
		return v, false
	}
	atStart := envLine.Match(t[s.lineStart(l):l])
	program := s.kind == kindCode && !s.comment(l)
	mustQuote := false
	colon := false
	j := spaced
	switch c := t[j]; {
	case s.has(j, "：", "＝") > 0:
		j += 3
		colon = true
	case s.has(j, "::=") > 0:
		j += 3
	case before == '{' && s.has(j, ":-", ":=", "-", "=") > 0:
		// ${NAME:-VALUE}: what a shell or a compose file takes when the
		// variable is not set.
		j += s.has(j, ":-", ":=", "-", "=")
		k := j
		for k < len(t) && k-j < maxValue && t[k] > ' ' && t[k] != '}' && !isQuote(t[k]) {
			k++
		}
		return span{j, k, true}, k > j && k < len(t) && t[k] == '}'
	case s.has(j, "::", "!=", "+=", "=~", "-=") > 0:
		return v, false
	case s.has(j, "===", "?:=") > 0:
		j += 3
	case s.has(j, "=>", "==", ":=", "?=") > 0:
		j += 2
	case s.has(j, "->") > 0 && !program:
		j += 2
	case c == '=':
		j++
	case c == ':' || s.has(j, "?:", "!:") > 0:
		j++
		if c != ':' {
			j++
		}
		colon = true
		if !inQuotes && (s.kind == kindCode || s.kind == kindUnknown) {
			if m := s.typeAt(j); m > 0 {
				j += m - 1
				mustQuote = true
			}
		}
	case c == ',' && inQuotes, c == '(' && !asks(string(t[l:r])):
		j++
		mustQuote = true
	case (c == '"' || c == '\'' || s.has(j, "“", "«") > 0) && j > i && !inQuotes:
		mustQuote = true // PASSWORD '...', auth_token "...". In Go, `...` after a name is a tag.
	case before == '-' && j > i:
		// --api-token VALUE
		return s.unquoted(j, before, atStart, true)
	case j > i && atStart && s.has(s.blank(s.lineStart(l), 20), "ENV ", "requirepass ", "masterauth ", "rootpw ", "bindpw ") > 0:
		return s.unquoted(j, before, atStart, true)
	default:
		if program && j > i && !inQuotes {
			if m := s.typeAt(i); m > 0 {
				j = i + m - 1
				mustQuote = true
				break
			}
		}
		if s.kind != kindUnknown && !s.comment(l) || inQuotes {
			return v, false
		}
		m := leads.FindIndex(t[i:min(i+40, len(t))])
		if m == nil {
			m = about.FindIndex(t[i:min(i+80, len(t))])
		}
		if m != nil {
			j = i + m[1]
			if v, ok = s.quoted(j); ok {
				return v, ok
			}
			// The rest of the sentence is no value: "the password is wrong".
			v, ok = s.unquoted(j, 0, false, false)
			x := string(t[v.from:v.to])
			return v, ok && (machineMade(x) || chosen(x))
		}
		return v, false
	}

	j = s.blank(j, 120)
	if many && !(s.kind == kindEnv && atStart && j < len(t) && t[j] != '[') { // APP_KEYS=one,two is one value
		return span{j, j, true}, j < len(t) && t[j] == '['
	}
	if j < len(t) && (t[j] == '\n' || t[j] == '\r' || t[j] == '|' || t[j] == '>') && colon && !program && !mustQuote {
		return s.nextLine(j)
	}
	return s.valueAt(j, before, atStart, mustQuote)
}

// typeAt says how long the type and the sign after it are that stand between a
// name and its value, up to and with the quotation mark. 0 means that there
// is none: a value that ends in = and a quotation mark looks much the same.
func (s *search) typeAt(i int) int {
	m := typed.FindSubmatchIndex(s.text[i:min(i+200, len(s.text))])
	if m == nil || machineMade(string(s.text[i+m[2]:i+m[3]])) {
		return 0
	}
	return m[1]
}

// valueAt reads the value that begins at i, in quotation marks or without.
func (s *search) valueAt(i int, before byte, atStart, mustQuote bool) (v span, ok bool) {
	if v, ok = s.quoted(i); ok {
		if m := scheme.FindIndex(s.text[v.from:v.to]); m != nil {
			v.from += m[1]
		}
		return v, v.from < v.to
	}
	if mustQuote || i < len(s.text) && isQuote(s.text[i]) {
		return v, false
	}
	if s.kind == kindCode || s.kind == kindUnknown {
		// []byte("..."), Buffer.from("..."), SecretStr("..."): the text in the
		// brackets is as often the name of what is asked for, so it has to
		// look like a secret by itself.
		if m := wrapped.FindIndex(s.text[i:min(i+80, len(s.text))]); m != nil {
			v, ok = s.quoted(i + m[1] - 1)
			x := string(s.text[v.from:v.to])
			return v, ok && (machineMade(x) || chosen(x))
		}
	}
	return s.unquoted(i, before, atStart, false)
}

func (s *search) lineStart(i int) int {
	return max(bytes.LastIndexByte(s.text[max(0, i-400):i], '\n')+1+max(0, i-400), 0)
}

var commentLine = regexp.MustCompile(`^[ \t]*(?:#|//|/\*|\*|--|;|<!--|'|rem\b|REM\b|%)`)

// comment says whether the line that i is on is a comment. In a comment of a
// program people write as in a note.
func (s *search) comment(i int) bool {
	from := s.lineStart(i)
	if commentLine.Match(s.text[from:i]) {
		return true
	}
	// x = 1  // the password is ...
	line := s.text[from:i]
	return bytes.Contains(line, []byte(" // ")) || bytes.Contains(line, []byte(" # "))
}

// element reads <password>...</password>, with the text at i standing right
// after the name.
func (s *search) element(i int) (v span, ok bool) {
	t := s.text
	stop := min(i+300, len(t))
	for i < stop && t[i] != '>' && t[i] != '<' && t[i] != '\n' {
		i++
	}
	if i >= stop || t[i] != '>' || t[i-1] == '/' {
		return v, false
	}
	i++
	if n := s.has(i, "<![CDATA["); n > 0 {
		end := bytes.Index(t[i+n:min(i+n+maxValue, len(t))], []byte("]]>"))
		return span{i + n, i + n + end, true}, end > 0
	}
	end := bytes.IndexAny(t[i:min(i+maxValue, len(t))], "<\n")
	if end < 0 || t[i+end] != '<' || s.has(i+end, "</") == 0 {
		return v, false
	}
	from, to := s.trim(i, i+end)
	return span{from, to, true}, from < to
}

func (s *search) trim(from, to int) (int, int) {
	for from < to && (s.text[from] == ' ' || s.text[from] == '\t' || s.text[from] == '\r') {
		from++
	}
	for to > from && (s.text[to-1] == ' ' || s.text[to-1] == '\t' || s.text[to-1] == '\r') {
		to--
	}
	return from, to
}

// quoted reads a text in quotation marks that begins at i.
func (s *search) quoted(i int) (v span, ok bool) {
	t := s.text
	// Some languages put a letter or a sign before it: f"..", b'..', @"..", $"..".
	for n := 0; n < 2 && i+1 < len(t) && bytes.IndexByte([]byte("bBfFrRuUL@$"), t[i]) >= 0 && (isQuote(t[i+1]) || n == 0 && i+2 < len(t) && isQuote(t[i+2])); n++ {
		i++
	}
	if i >= len(t) {
		return v, false
	}
	stop := min(i+maxValue+8, len(t))
	for _, q := range [][2]string{{`"""`, `"""`}, {"'''", "'''"}, {"“", "”"}, {"„", "“"}, {"«", "»"}, {`\"`, `\"`}, {`\'`, `\'`}} {
		if n := s.has(i, q[0]); n > 0 {
			end := bytes.Index(t[i+n:stop], []byte(q[1]))
			if end < 0 {
				return v, false
			}
			from, to := s.trim(i+n, i+n+end)
			return span{from, to, true}, true
		}
	}
	if !isQuote(t[i]) {
		return v, false
	}
	q := t[i]
	for k := i + 1; k < stop && t[k] != '\n'; k++ {
		switch t[k] {
		case '\\':
			k++
		case q:
			return span{i + 1, k, true}, true
		}
	}
	return v, false // it does not end on this line
}

// unquoted reads a value without quotation marks that begins at i.
func (s *search) unquoted(i int, before byte, atStart, plain bool) (v span, ok bool) {
	t := s.text
	stop := min(i+maxValue+1, len(t))
	k := i
	inQuery := before == '?' || before == '&'
	inList := before == ';' || before == '"' || before == '\'' || before == ' ' && !atStart && s.connection(i)
	switch {
	case inQuery:
		for k < stop && t[k] > ' ' && bytes.IndexByte([]byte("&#\"'`<>\\),;"), t[k]) < 0 {
			k++
		}
		return span{i, k, true}, k > i
	case inList && !s.flagged(before):
		// Server=db;User=app;Password=...; ends at the next ; or at the quote.
		for k < stop && t[k] != ';' && t[k] != '"' && t[k] != '\'' && t[k] != '\n' && t[k] != '\r' && t[k] != '<' && t[k] != '`' {
			k++
		}
		from, to := s.trim(i, k)
		if bytes.IndexByte(t[from:to], ' ') >= 0 {
			to = from + bytes.IndexByte(t[from:to], ' ')
		}
		return span{from, to, true}, from < to
	case s.kind == kindCode && !plain && !s.comment(i):
		return v, false // the name of a value, not the value
	case s.kind == kindEnv && atStart:
		// The value goes to the end of the line, less a comment.
		for k < stop && t[k] != '\n' {
			k++
		}
		if c := bytes.Index(t[i:k], []byte(" #")); c >= 0 {
			k = i + c
		}
		from, to := s.trim(i, k)
		return span{from, to, true}, from < to
	}
	for k < stop && t[k] > ' ' && t[k] != '"' && t[k] != '\'' && t[k] != '`' && t[k] != '<' {
		if t[k] >= utf8.RuneSelf && s.has(k, "，", "。", "；", "、", "」", "）", "\u00a0") > 0 {
			break
		}
		k++
	}
	for k > i && bytes.IndexByte([]byte(",;)}]"), t[k-1]) >= 0 {
		k--
	}
	if s.kind == kindUnknown && k > i && t[k-1] == '.' {
		k-- // the end of a sentence
	}
	v = span{i, k, plain || s.kind == kindEnv || s.kind == kindData}
	if k == i {
		return v, false
	}
	x := string(t[i:k])
	if !v.plain {
		// It may be a piece of a program: a name, a call, a type.
		if bytes.ContainsAny(t[i:k], "()[]{}|") || s.kind == kindUnknown && nameLike.MatchString(x) && !machineMade(x) && !chosen(x) {
			return v, false
		}
		v.plain = !nameLike.MatchString(x)
	}
	return v, true
}

// asks says whether a name is that of a function that gives a secret back:
// getToken("..."), parseKey("..."). What stands in its brackets is what it is
// asked for. setPassword("...") takes one.
func asks(name string) bool {
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		name = name[i+1:]
	}
	w := words(name)
	return len(w) > 1 && asking[w[0]]
}

var asking = set("get", "fetch", "find", "read", "load", "generate", "create", "make", "parse", "decode", "encode", "lookup", "resolve",
	"request", "refresh", "revoke", "delete", "remove", "acquire", "extract", "derive", "import", "export", "issue", "obtain", "retrieve",
	"compute", "build", "list", "rotate", "clear", "mask", "redact", "format", "print", "log")

// sameName says whether a value only repeats its name, as the constants of a
// program do: AuthKeyNameAuthKey1 = "authKey1". Digits do not count, so a
// value that is mostly digits and signs is never the same.
func sameName(v, name string) bool {
	if len(v) > 4*maxName {
		return false
	}
	letters := func(s string) string {
		return strings.Map(func(r rune) rune {
			if unicode.IsLetter(r) {
				return unicode.ToLower(r)
			}
			return -1
		}, s)
	}
	a, b := letters(v), letters(name)
	if len(a) < 4 || len(a)*10 < len(v)*7 {
		return false
	}
	return strings.Contains(b, a) || len(b) >= 8 && strings.Contains(a, b) && len(a) < 2*len(b)
}

var nameLike = regexp.MustCompile(`^[A-Za-z_$][\w$]*(?:\.[A-Za-z_$][\w$]*)*[?!]?$`)

func (s *search) flagged(before byte) bool { return before == '-' }

// connection says whether the text before i, on its line, is the beginning of
// a connection string: "Server=db; User Id=app; Password=".
func (s *search) connection(i int) bool {
	line := s.text[s.lineStart(i):i]
	return bytes.Count(line, []byte(";")) > 0 && bytes.Count(line, []byte("=")) > 1
}

// nextLine reads a value that stands alone on the line below its name.
func (s *search) nextLine(i int) (v span, ok bool) {
	t := s.text
	// Only a sign of YAML may follow the colon: | > |- >+ |2.
	for n := 0; i < len(t) && t[i] != '\n'; n++ {
		if n > 4 || bytes.IndexByte([]byte("|>+-\r 0123456789"), t[i]) < 0 {
			return v, false
		}
		i++
	}
	if i >= len(t) {
		return v, false
	}
	i++
	end := bytes.IndexByte(t[i:min(i+maxValue, len(t))], '\n')
	if end < 0 {
		end = min(i+maxValue, len(t)) - i
	}
	from, to := s.trim(i, i+end)
	if from == to || bytes.IndexByte(t[from:to], ' ') >= 0 || t[to-1] == ':' || isQuote(t[from]) {
		return v, false
	}
	x := string(t[from:to])
	return span{from, to, true}, machineMade(x) || chosen(x)
}
