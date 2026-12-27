package detect

import (
	"bytes"
	"strings"
)

// command is a program that takes a password on its command line. Options
// with a telling name, such as --password, need no entry here: they are found
// as names.
type command struct {
	word  string
	needs string // another word that has to be on the line, or ""
	// alone are options whose value is the next word, joined those whose
	// value follows without a space (mysql -pPASSWORD).
	alone, joined []string
	// login are options that take user:password, or with a split sign of its
	// own user%password.
	login []string
	split string
	// any is a beginning that marks a value wherever it stands: pass:PASSWORD.
	any string
}

var commands = [...]command{
	{word: "curl", login: []string{"-u", "--user", "-U", "--proxy-user"}, alone: []string{"--pass", "--proxy-pass"}},
	{word: "wget", alone: []string{"--http-passwd"}},
	{word: "http -a", login: []string{"-a"}}, {word: "https -a", login: []string{"-a"}},
	{word: "mysql", joined: []string{"-p"}}, {word: "mysqldump", joined: []string{"-p"}}, {word: "mysqladmin", joined: []string{"-p"}},
	{word: "mysqlimport", joined: []string{"-p"}}, {word: "mariadb", joined: []string{"-p"}}, {word: "mariadb-dump", joined: []string{"-p"}},
	{word: "sshpass", alone: []string{"-p"}, joined: []string{"-p"}},
	{word: "docker", needs: "login", alone: []string{"-p"}}, {word: "podman", needs: "login", alone: []string{"-p"}},
	{word: "helm", needs: "login", alone: []string{"-p"}}, {word: "az", needs: "login", alone: []string{"-p"}},
	{word: "skopeo", alone: []string{"--creds", "--src-creds", "--dest-creds"}, split: ":"},
	{word: "redis-cli", alone: []string{"-a", "--pass"}},
	{word: "mongo", alone: []string{"-p"}}, {word: "mongosh", alone: []string{"-p"}}, {word: "mongodump", alone: []string{"-p"}}, {word: "mongorestore", alone: []string{"-p"}},
	{word: "openssl", any: "pass:", alone: []string{"-k", "-K"}},
	{word: "zip", alone: []string{"-P"}}, {word: "unzip", alone: []string{"-P"}}, {word: "7z", joined: []string{"-p"}}, {word: "7za", joined: []string{"-p"}},
	{word: "keytool", alone: []string{"-storepass", "-keypass", "-srcstorepass", "-deststorepass", "-srckeypass", "-destkeypass"}},
	{word: "jarsigner", alone: []string{"-storepass", "-keypass"}}, {word: "apksigner", any: "pass:"},
	{word: "smbclient", login: []string{"-U", "--user"}, split: "%"},
	{word: "ldapsearch", alone: []string{"-w"}}, {word: "ldapmodify", alone: []string{"-w"}}, {word: "ldapadd", alone: []string{"-w"}},
	{word: "sqlcmd", alone: []string{"-P"}, joined: []string{"-P"}}, {word: "bcp", alone: []string{"-P"}, joined: []string{"-P"}},
	{word: "ssh-keygen", alone: []string{"-N", "-P"}},
	{word: "xfreerdp", any: "/p:"},
	{word: "chpasswd"}, {word: "sudo -s"}, // what an echo before them says: see piped
}

// word is one word of a command line, without its quotation marks.
type word struct {
	text     string
	from, to int
}

// commandLine splits the text at i into words as a shell does, up to the end
// of the command. A line that ends with \ goes on.
func (s *search) commandLine(i int) []word {
	t := s.text
	stop := min(i+maxValue, len(t))
	var out []word
	for i < stop && len(out) < 200 {
		switch {
		case t[i] == ' ' || t[i] == '\t':
			i++
			continue
		case t[i] == '\\' && i+1 < stop && (t[i+1] == '\n' || t[i+1] == '\r' || t[i+1] == ' '):
			for i++; i < stop && (t[i] == '\n' || t[i] == '\r' || t[i] == ' '); i++ {
			}
			continue
		case bytes.IndexByte([]byte("\n\r|;&)`"), t[i]) >= 0:
			return out
		}
		from := i
		if t[i] == '"' || t[i] == '\'' {
			end := bytes.IndexByte(t[i+1:stop], t[i])
			if end < 0 {
				return out // the line itself stood in quotation marks, and ends
			}
			out = append(out, word{string(t[i+1 : i+1+end]), i + 1, i + 1 + end})
			i += end + 2
			continue
		}
		for i < stop && t[i] > ' ' && bytes.IndexByte([]byte("|;&`"), t[i]) < 0 {
			if t[i] == '"' || t[i] == '\'' { // --user="a b", or the end of a quoted line
				end := bytes.IndexByte(t[i+1:stop], t[i])
				if end < 0 || i > from && t[i-1] != '=' && t[i-1] != ':' && t[i-1] != 'p' && t[i-1] != 'P' {
					break
				}
				i += end + 1
			}
			i++
		}
		if i == from {
			return out
		}
		w := word{string(t[from:i]), from, i}
		out = append(out, w)
	}
	return out
}

func (s *search) command(nth, at int) {
	t, c := s.text, &commands[nth]
	after := at + len(c.word)
	if at < s.commandEnd[nth] || at > 0 && (wordish(t[at-1]) || t[at-1] == '-' || t[at-1] == '.') || after < len(t) && (wordish(t[after]) || t[after] == '-' && c.word != "http -a") {
		return
	}
	if c.word == "chpasswd" || c.word == "sudo -s" {
		s.piped(at, c.word == "chpasswd")
		return
	}
	line := s.commandLine(at)
	if len(line) < 2 {
		return
	}
	s.commandEnd[nth] = line[len(line)-1].to
	if c.needs != "" {
		found := false
		for _, w := range line {
			found = found || w.text == c.needs
		}
		if !found {
			return
		}
	}
	found := func(user string, w word, skip int) {
		pass := w.text[skip:]
		sure := login(user, pass)
		if s.form == formTyped && !reference(pass) {
			sure = s.login(user, pass)
		}
		if sure > 0 && w.from+skip < w.to {
			s.add("command-login", "a password on a command line", "", sure, w.from+skip, w.from+len(w.text))
		}
	}
	for i := 1; i < len(line); i++ {
		w := line[i]
		if c.any != "" && strings.HasPrefix(w.text, c.any) {
			found("", w, len(c.any))
			continue
		}
		for _, o := range c.joined {
			if len(w.text) > len(o)+3 && strings.HasPrefix(w.text, o) && !strings.HasPrefix(w.text, "--") {
				v := word{unquote(w.text[len(o):]), w.from + len(o), w.to}
				if v.text != w.text[len(o):] {
					v.from++
				}
				found("", v, 0)
			}
		}
		for _, o := range append(append([]string(nil), c.alone...), c.login...) {
			v, ok := word{}, false
			if w.text == o && i+1 < len(line) {
				v, ok = line[i+1], true
			} else if strings.HasPrefix(o, "--") && strings.HasPrefix(w.text, o+"=") {
				v, ok = word{unquote(w.text[len(o)+1:]), w.from + len(o) + 1, w.to}, true
				if v.text != w.text[len(o)+1:] {
					v.from++
				}
			}
			if !ok || strings.HasPrefix(v.text, "-") {
				continue
			}
			split := c.split
			if split == "" {
				split = ":"
			}
			if user, pass, both := strings.Cut(v.text, split); both && (c.split != "" || contains(c.login, o)) {
				if pass != "" {
					found(user, v, len(user)+len(split))
				}
			} else if !contains(c.login, o) {
				found("", v, 0)
			}
		}
	}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func unquote(v string) string {
	if len(v) >= 2 && isQuote(v[0]) && v[len(v)-1] == v[0] {
		return v[1 : len(v)-1]
	}
	return v
}

// piped looks at what an echo gives to a program that reads a password:
//
//	echo 'root:PASSWORD' | chpasswd        echo PASSWORD | sudo -S ...
func (s *search) piped(at int, withUser bool) {
	from := s.lineStart(at)
	line := s.text[from:at]
	bar := bytes.LastIndexByte(line, '|')
	echo := bytes.LastIndex(line, []byte("echo "))
	if bar < 0 || echo < 0 || echo > bar {
		return
	}
	for _, w := range s.commandLine(from + echo)[1:] {
		if strings.HasPrefix(w.text, "-") {
			continue
		}
		user, pass, ok := "", w.text, true
		if withUser {
			user, pass, ok = strings.Cut(w.text, ":")
		}
		if sure := login(user, pass); ok && sure > 0 {
			s.add("command-login", "a password on a command line", "", sure, w.to-len(pass), w.to)
		}
		return
	}
}
