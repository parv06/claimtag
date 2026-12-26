package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"claimtag/internal/ipc"
	"claimtag/internal/secmem"
	"claimtag/internal/vault"
	"claimtag/rules"
)

const importUsage = "import FILE|- [--all | --name A,B] [--prefix P] [--shape] [--yes]"

func init() {
	register("import", importUsage, "store the secrets of a .env file in the vault and put masks in the file ('-' reads NAME=value lines from standard input)", cmdImport)
}

// secretName matches names that usually hold a secret.
var secretName = regexp.MustCompile(`(?i)(key|secret|token|password|passwd|pwd|credential|private|auth)`)

var (
	schemeOnly = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*$`)
	prefixOK   = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]*$`)
	allDigits  = regexp.MustCompile(`^[0-9]*$`)
)

// looksSecret says whether a line is offered for import without being named:
// its name says so, its value has the shape of a well-known key, or it is an
// address with a password in it. These are the rules 'claimtag scan' reports by.
func looksSecret(e envEntry) bool {
	if secretName.MatchString(e.Name) && !notSecretName.MatchString(e.Name) {
		return true
	}
	if len(rules.Detect(e.Value)) > 0 {
		return true
	}
	_, yes := envSecret(e.Name, string(e.Value))
	return yes
}

const (
	doubtAt      = "it is an address whose password holds an @ that is not written as %40"
	doubtSlash   = "it is an address whose password seems to hold a /, ? or # that is not written as %2F, %3F or %23"
	doubtPercent = "it is an address whose password holds a % that is not part of %XX"
	doubtAddress = "it is an address with a password, written with escapes"
)

// addressPassword finds the password in an address such as
// postgres://user:PASSWORD@host/db. It says where the password stands in v,
// as it is written. ok is false when v is no address with a password. doubt
// is set when programs that read addresses would not agree on where the
// password ends.
func addressPassword(v []byte) (start, end int, ok bool, doubt string) {
	i := bytes.Index(v, []byte("://"))
	if i <= 0 || !schemeOnly.Match(v[:i]) || hasControl(v, false) || bytes.ContainsAny(v, " ") {
		return 0, 0, false, ""
	}
	auth, rest := v[i+3:], []byte(nil)
	if j := bytes.IndexAny(auth, "/?#"); j >= 0 {
		auth, rest = auth[:j], auth[j:]
	}
	at := bytes.LastIndexByte(auth, '@')
	colon := bytes.IndexByte(auth, ':')
	if at < 0 {
		// user:pa/ss@host is cut at the "/" by most programs, and not by all.
		if colon >= 0 && !allDigits.Match(auth[colon+1:]) && bytes.IndexByte(rest, '@') >= 0 {
			return 0, 0, true, doubtSlash
		}
		return 0, 0, false, ""
	}
	if colon < 0 || colon > at || colon+1 == at {
		return 0, 0, false, "" // no password, or an empty one
	}
	if bytes.Count(auth, []byte("@")) > 1 {
		return 0, 0, true, doubtAt
	}
	return i + 3 + colon + 1, i + 3 + at, true, ""
}

// unpercent reads %XX as the byte it stands for. ok is false when a % is
// not followed by two hexadecimal digits.
func unpercent(p []byte) (out []byte, ok bool) {
	hex := func(c byte) int {
		switch {
		case c >= '0' && c <= '9':
			return int(c - '0')
		case c >= 'a' && c <= 'f':
			return int(c-'a') + 10
		case c >= 'A' && c <= 'F':
			return int(c-'A') + 10
		}
		return -1
	}
	out = make([]byte, 0, len(p))
	for i := 0; i < len(p); i++ {
		if p[i] != '%' {
			out = append(out, p[i])
			continue
		}
		if i+2 >= len(p) || hex(p[i+1]) < 0 || hex(p[i+2]) < 0 {
			return nil, false
		}
		out = append(out, byte(hex(p[i+1])<<4|hex(p[i+2])))
		i += 2
	}
	return out, true
}

// percent writes a mask as it may stand in the password part of an address.
// A standard mask stays as it is. A same-shape mask keeps the punctuation of
// its original, which may not stand there unwritten.
func percent(mask string) string {
	var b strings.Builder
	for i := 0; i < len(mask); i++ {
		c := mask[i]
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || strings.IndexByte("-._~", c) >= 0 {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// item is one value that goes into the vault.
type item struct {
	name       string // its name in the vault
	value      []byte
	start, end int // where its text stands in the file
	line       int
	note       string // what the list says about it
	inAddress  bool   // it is the password inside an address
	mask       string // set once it is stored
}

// envItem makes the item for one assignment: its whole value, or, for an
// address with a password, the password. doubt says why it cannot be
// imported. address is true for an address that holds a password, also for
// one that is doubted.
func envItem(e envEntry, raw []byte) (it item, doubt string, address bool) {
	it = item{name: e.Name, value: e.Value, start: e.Start, end: e.End, line: e.Line}
	if e.Lines > 1 {
		it.note = fmt.Sprintf("a value of %d lines", e.Lines)
	}
	if e.Doubt != "" {
		return it, e.Doubt, false
	}
	from, to, isAddress, why := addressPassword(e.Value)
	switch {
	case !isAddress:
		return it, "", false
	case why != "":
		return it, why, true
	case string(raw) != string(e.Value):
		// Escapes changed the text, so the password's place in the file is not known.
		return it, doubtAddress, true
	}
	pass, ok := unpercent(e.Value[from:to])
	if !ok {
		return it, doubtPercent, true
	}
	return item{name: e.Name + "_PASSWORD", value: pass, start: e.Start + from, end: e.Start + to, line: e.Line,
		note: "the password inside the address of " + e.Name, inAddress: true}, "", true
}

func cmdImport(args []string) error {
	fs := flag.NewFlagSet("import", flag.ContinueOnError)
	all := fs.Bool("all", false, "store every value in the file, not only those that look like secrets (placeholders and values too short for a mask are left out)")
	names := fs.String("name", "", "store only these names, separated by commas")
	prefix := fs.String("prefix", "", "put this in front of every name, for example shop_, so that two projects can both have a DB_PASSWORD")
	shape := fs.Bool("shape", false, "use masks with the same length and character classes as the values")
	yes := fs.Bool("yes", false, "do not ask")
	pos, err := parse(fs, args)
	if err != nil || len(pos) != 1 {
		return errors.New("usage: claimtag " + importUsage)
	}
	if *prefix != "" && !prefixOK.MatchString(*prefix) {
		return errors.New("a prefix starts with a letter or underscore and may contain letters, digits, '_', '.' and '-'")
	}
	path := pos[0]
	// "-" takes NAME=value lines from another program, for example the
	// export command of a password manager. There is then no file to mask.
	fromStdin := path == "-"
	var (
		data []byte
		real string
		mode os.FileMode
	)
	if fromStdin {
		if stdinIsTerminal() {
			return errors.New("'import -' reads NAME=value lines from another program, for example: op inject -i .env.tpl | claimtag import - --yes")
		}
		path = "standard input"
		data, err = io.ReadAll(io.LimitReader(os.Stdin, maxFileSize+1))
	} else {
		if real, err = filepath.EvalSymlinks(path); err != nil {
			return err
		}
		info, serr := os.Stat(real)
		switch {
		case serr != nil:
			return serr
		case !info.Mode().IsRegular():
			return fmt.Errorf("%s is not a regular file", path)
		case info.Size() > maxFileSize:
			return fmt.Errorf("%s is larger than %d MiB", path, maxFileSize>>20)
		}
		mode = info.Mode().Perm()
		data, err = os.ReadFile(real)
	}
	if err != nil {
		return err
	}
	defer secmem.Wipe(data)
	if len(data) > maxFileSize {
		return fmt.Errorf("%s is larger than %d MiB", path, maxFileSize>>20)
	}
	// The vault has to be open, and it is better to hear that before the questions.
	if _, err := call(&ipc.Request{Op: ipc.OpMaskText, Text: []byte("claimtag")}); err != nil {
		return err
	}
	wanted := map[string]bool{}
	for _, n := range strings.Split(*names, ",") {
		if n = strings.TrimSpace(n); n != "" {
			wanted[n] = true
		}
	}

	file := parseEnv(data)
	var (
		take                    []item
		plain, weak, short, odd []string
		last                    = map[string]int{} // a name's latest place in take
	)
	for _, e := range file.Entries {
		if len(e.Value) == 0 || isMask(string(e.Value), true) {
			continue // nothing to store, or already a mask
		}
		it, doubt, address := envItem(e, data[e.Start:e.End])
		if it.inAddress && isMask(string(it.value), true) {
			continue // the address holds a mask already
		}
		named := wanted[e.Name] || wanted[it.name]
		v := string(it.value)
		// An address whose password cannot be told apart is never passed
		// over: it is named below, with the reason.
		unclear := address && doubt != ""
		switch {
		case len(wanted) > 0 && !named:
			continue
		case !named && !*all && !looksSecret(e) && !unclear:
			plain = append(plain, e.Name)
			continue
		case !named && !unclear && (weakWords[strings.ToLower(v)] || len(it.value) >= vault.MinValueLen && placeholder(v)):
			// A stand-in, or a word that every example uses: as a "secret"
			// it would be replaced by a mask wherever it stands in any text.
			weak = append(weak, e.Name)
			continue
		case !named && !unclear && len(it.value) < vault.MinValueLen:
			short = append(short, e.Name)
			continue
		case doubt != "":
			odd = append(odd, fmt.Sprintf("%s (line %d): %s", e.Name, e.Line, doubt))
			continue
		}
		it.name = *prefix + it.name
		if before, had := last[it.name]; had && string(take[before].value) != string(it.value) {
			// Programs use the last value of a name. The earlier one is
			// stored as well, under a name of its own, so that no
			// original stays behind in the file.
			take[before].name = fmt.Sprintf("%s_line%d", it.name, take[before].line)
			take[before].note = fmt.Sprintf("an earlier value of %s; programs use the one of line %d", e.Name, e.Line)
		}
		last[it.name] = len(take)
		take = append(take, it)
	}

	if len(file.Unread) > 0 {
		fmt.Printf("Not read as NAME=value, and left as they are: line %s of %s.\n", joinInts(file.Unread), path)
	}
	leftOut := func() {
		if len(plain) > 0 {
			fmt.Println("Left as they are (they do not look like secrets): " + strings.Join(plain, ", "))
		}
		if len(weak) > 0 {
			fmt.Println("Left as they are (a stand-in, or a word that every example uses; --name stores one anyway): " + strings.Join(weak, ", "))
		}
		if len(short) > 0 {
			fmt.Printf("Left as they are (shorter than %d characters, which is too short for a mask to stand for): %s\n", vault.MinValueLen, strings.Join(short, ", "))
		}
		if len(odd) > 0 {
			fmt.Println("NOT imported, because programs that read .env files do not agree on what these values are:")
			for _, o := range odd {
				fmt.Println("  " + o)
			}
			fmt.Println("  Where a value is meant just as it is written, put it in single quotes and run this again.")
			fmt.Println("  Or store it yourself with 'claimtag add NAME', and put the mask it prints in the file by hand.")
		}
	}
	if len(take) == 0 {
		fmt.Println("Nothing to import: no line of " + path + " looks like a secret. Name one with --name, or use --all.")
		leftOut()
		if len(odd) > 0 {
			return fmt.Errorf("%d value(s) were not imported", len(odd))
		}
		return nil
	}
	if fromStdin {
		fmt.Println("These values from standard input go into the vault:")
	} else {
		fmt.Println("These values of " + path + " go into the vault, and the file gets their masks:")
	}
	for _, it := range take {
		if it.note != "" {
			fmt.Printf("  %s (%s)\n", it.name, it.note)
		} else {
			fmt.Println("  " + it.name)
		}
	}
	leftOut()
	if fromStdin && !*yes {
		// Standard input is taken by the data, so there is nobody to ask.
		fmt.Println("Nothing was stored. Run it again with --yes to store them.")
		return nil
	}
	if !*yes && !confirm("\nStore these and change the file? [y/N] ") {
		fmt.Println("Nothing was changed.")
		return nil
	}

	known := namesByID()
	stored, failed := 0, 0
	for i := range take {
		it := &take[i]
		// A value that is in the vault already is not stored again, so
		// that the command can be run a second time after it was
		// interrupted, and two names with one value get one mask.
		if had, err := call(&ipc.Request{Op: ipc.OpMaskText, Text: append([]byte(nil), it.value...), Shape: *shape}); err == nil &&
			len(had.Hits) == 1 && had.Hits[0].Form == "plain" && string(had.Text) == had.Hits[0].Mask {
			it.mask = had.Hits[0].Mask
			stored++
			as := known[had.Hits[0].ID]
			if as == "" || as == it.name {
				as = "it"
			}
			fmt.Printf("  %s: the vault has %s already. Its mask is %s\n", it.name, as, it.mask)
			continue
		}
		resp, err := call(&ipc.Request{Op: ipc.OpAdd, Name: it.name, Value: it.value, Shape: *shape})
		if err != nil {
			// One refusal does not stop the rest.
			failed++
			fmt.Printf("  %s: NOT stored: %v\n", it.name, err)
			if strings.Contains(err.Error(), vault.ErrExists.Error()) {
				fmt.Println("    Another value has that name. With --prefix this file's values get names of their own.")
			}
			continue
		}
		stored++
		it.mask = resp.Secret.Mask
		if *shape && resp.Secret.ShapeMask != "" {
			it.mask = resp.Secret.ShapeMask
		}
		fmt.Printf("  %s is stored. Its mask is %s\n", resp.Secret.Name, it.mask)
	}
	if stored == 0 {
		return errors.New("nothing was stored")
	}
	if fromStdin {
		fmt.Println("Put each mask where its value was, for example in your .env file.")
	} else {
		throughVault := func(text []byte) ([]byte, int, error) {
			resp, err := call(&ipc.Request{Op: ipc.OpMaskText, Text: text, Shape: *shape})
			if err != nil {
				return nil, 0, err
			}
			return resp.Text, len(resp.Hits), nil
		}
		if err := maskImported(path, real, mode, data, take, throughVault); err != nil {
			return fmt.Errorf("the secrets are stored, but %s was not changed: %w", path, err)
		}
	}
	if n := failed + len(odd); n > 0 {
		if fromStdin {
			return fmt.Errorf("%d value(s) were not imported", n)
		}
		return fmt.Errorf("%d value(s) were not imported and are still in %s", n, path)
	}
	return nil
}

func joinInts(n []int) string {
	parts := make([]string, len(n))
	for i, v := range n {
		parts[i] = fmt.Sprint(v)
	}
	return strings.Join(parts, ", ")
}

// maskImported writes the file with a mask in the place of every value that
// was stored. The places are the ones the file was read at, so a value is
// replaced whole however it was written: over several lines, with escapes,
// with Windows line ends. Then the text goes through the vault once
// (throughVault, which also says how many originals it found), so that the
// same secrets are masked where they stand anywhere else in the file.
func maskImported(path, real string, mode os.FileMode, data []byte, items []item, throughVault func([]byte) ([]byte, int, error)) error {
	order := append([]item(nil), items...)
	sort.Slice(order, func(i, j int) bool { return order[i].start > order[j].start })
	out := append([]byte(nil), data...)
	defer func() { secmem.Wipe(out) }()
	for _, it := range order {
		if it.mask == "" {
			continue // not stored: its original stays, and the caller says so
		}
		m := it.mask
		if it.inAddress {
			m = percent(m)
		}
		next := make([]byte, 0, len(out)-(it.end-it.start)+len(m))
		next = append(append(append(next, out[:it.start]...), m...), out[it.end:]...)
		secmem.Wipe(out)
		out = next
	}
	masked, others, err := throughVault(out)
	if err != nil {
		return err
	}
	warnUnknownKeys(path, masked)
	// The file is replaced as a whole. If something else wrote to it since
	// it was read, that writing would be lost, so nothing is written.
	now, err := os.ReadFile(real)
	if err != nil {
		return err
	}
	same := bytes.Equal(now, data)
	secmem.Wipe(now)
	if !same {
		return errors.New("the file was changed by something else in the meantime. Run the command again: what is stored already is not stored twice")
	}
	if err := replaceFile(real, mode, masked); err != nil {
		return err
	}
	if others > 0 {
		fmt.Printf("%s: its values are masks now, and so are %d other place(s) where one of them stood.\n", path, others)
	} else {
		fmt.Printf("%s: its values are masks now.\n", path)
	}
	return nil
}
