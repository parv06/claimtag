package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"claimtag/internal/audit"
	"claimtag/internal/daemon"
	"claimtag/internal/ipc"
	"claimtag/internal/secmem"
	"claimtag/internal/vault"
	"claimtag/rules"
)

func init() {
	register("scan", "scan [FILE...] | --project [DIR] | --staged | --changed | --commits | --ai-tools  [--strict] [--json | --sarif]",
		"report originals and strings that look like keys; changes nothing (see 'claimtag scan --help')", cmdScan)
}

const scanHelp = `usage: claimtag scan [FILE...]         the files, or standard input
       claimtag scan --project [DIR]   every text file under DIR (default: here)
       claimtag scan --staged          what 'git commit' would record
       claimtag scan --changed [DIR]   the files the next commit would hold, in a
                                       working copy of git, Mercurial or Subversion
       claimtag scan --commits [REV...]  every version of a file that these commits
                                       brought, and their messages; with no REV,
                                       the whole history of this git repository
       claimtag scan --ai-tools        the settings files AI tools keep in your
                                       home folder and in this project

For hooks ('claimtag precommit install' writes the first three; docs/VCS.md):

       claimtag scan --message FILE       the message of the commit being made
       claimtag scan --pushed REMOTE      git's pre-push: the commits on their way out
       claimtag scan --hg-commit          Mercurial's pretxncommit: the commit being made
       claimtag scan --received           git's pre-receive, on a server
       claimtag scan --svn-commit REPOS TXN   Subversion's pre-commit, on a server
       claimtag scan --tortoise-svn ...   TortoiseSVN's pre-commit, on your side

Reports three things and changes nothing:

  original     a secret the vault knows, in clear or in an ordinary encoding
  key-shape    a string with the shape of a well-known key that the vault
               does not know
  secret-name  in a .env file: a value under a name such as DB_PASSWORD that
               is neither a mask nor a placeholder

A value is never printed: a finding names the file, the line and the kind.

  --strict       exit with an error for key-shape and secret-name findings
                 too (an original always is one; every scan of something that
                 is about to be recorded or sent implies --strict)
  --json         print the findings as JSON
  --sarif        print the findings as SARIF 2.1.0, for code scanning
  --exclude GLOB skip paths that match; may be repeated
  --require-vault  fail when the vault is locked or not running, in place of
                 checking shapes and names only

A line that holds the words claimtag:allow is not reported, unless it holds an
original. A file named .claimtagignore at the top of the project lists paths
to set aside, one glob per line; a name that ends in / is a folder. Shapes
and names are not looked for in a file that is set aside. An original the
vault knows is reported in it all the same, as it is in a file that is not
text. Two things are left out by --project only: a folder that is set aside
is not walked, and a file that is not text and over 8 MiB is listed as
skipped. --staged leaves neither out, and fails when a staged file could
not be read.

With no vault running, or a locked one, only shapes and names are checked,
and the report says so.`

// A finding is one place worth a look. It never carries the text found.
type finding struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	// Kind is "original", "key-shape" or "secret-name".
	Kind string `json:"kind"`
	// What is the secret's name for an original, the kind of key for a
	// shape, and the variable's name for a secret-name.
	What string `json:"what"`
	// Form says how an original was written: plain, base64 and so on.
	Form string `json:"form,omitempty"`
	// Tool is the AI tool that writes this file, when it is one of theirs.
	Tool string `json:"ai_tool,omitempty"`
	// Commit is the start of the id of the commit that brought this version
	// of the file, or that the message belongs to, in a scan of commits.
	Commit string `json:"commit,omitempty"`
}

// place is the file as a report for people names it.
func (f finding) place() string {
	if f.Commit != "" {
		return f.Path + " (commit " + f.Commit + ")"
	}
	return f.Path
}

func (f finding) sentence() string {
	switch f.Kind {
	case "original":
		form := ""
		if f.Form != "" && f.Form != "plain" {
			form = ", written as " + f.Form
		}
		return "holds the original of " + f.What + form + ". Replace it with 'claimtag mask-file'."
	case "key-shape":
		return "looks like a " + f.What + " that the vault does not know. If it is real, add it with 'claimtag add'."
	}
	return "the value of " + f.What + " looks like a secret by its name. If it is real, store it with 'claimtag import'."
}

// scanner collects findings over many files.
type scanner struct {
	// vault says what the service could do: "unlocked" (originals are
	// recognised), "locked" (only masks are), or "absent".
	vault    string
	names    map[string]string // secret id to name
	findings []finding
	files    int
	scanned  []string // the names of the files looked at, in order
	skipped  []string // "path: reason": files that were not checked at all
	// ignored are the paths that .claimtagignore or --exclude names. A
	// file among them is still checked for originals the vault knows.
	ignored []string
	// commitCount is how many commits a scan of commits read.
	commitCount int
	// stopped says why a scan of commits ended before it had seen all of
	// them. Such a scan cannot say that the commits are clean.
	stopped string
	// lfsObjects is the folder where Git LFS keeps its files, once it was
	// asked for; lfsAway counts the pointers whose file is not in it.
	lfsObjects *string
	lfsAway    int
}

// how says how much of a file's content is checked.
type how int

const (
	// full: originals the vault knows, shapes of keys, names in a .env file.
	full how = iota
	// knownOnly: only originals the vault knows. For a file that is not
	// text, and for one the ignore list names.
	knownOnly
)

func newScanner() *scanner {
	s := &scanner{vault: "absent", names: map[string]string{}}
	if resp, err := ipc.Call(socketPath(), &ipc.Request{Op: ipc.OpStatus}); err == nil && resp.OK && resp.Status != nil && resp.Status.Initialized {
		s.vault = "locked"
		if !resp.Status.Locked {
			s.vault = "unlocked"
			s.names = namesByID()
		}
	}
	return s
}

// aiToolFiles are the files AI tools write inside a project. They are easy to
// commit by accident, and they collect whatever was typed into the tool:
// a token for an MCP server, a permission rule with a key in a command line.
var aiToolFiles = map[string]string{
	".claude/settings.json":       "Claude Code",
	".claude/settings.local.json": "Claude Code",
	".mcp.json":                   "Claude Code",
	".codex/config.toml":          "Codex",
	".cursor/mcp.json":            "Grok Build",
	".cursor/hooks.json":          "Grok Build",
	".gemini/settings.json":       "Gemini CLI",
	".vscode/mcp.json":            "GitHub Copilot",
	".github/copilot/mcp.json":    "GitHub Copilot",
	".kiro/settings/mcp.json":     "Kiro",
	".windsurf/mcp_config.json":   "Windsurf",
	".devin/hooks.v1.json":        "Windsurf",
	".continue/config.json":       "Continue",
	".continue/config.yaml":       "Continue",
	".roo/mcp.json":               "Roo Code",
	".amazonq/mcp.json":           "Amazon Q",
	".aider.conf.yml":             "aider",
	".junie/mcp/mcp.json":         "Junie",
}

// aiToolHomeFiles are the same kind of file in the home folder.
var aiToolHomeFiles = map[string]string{
	".claude.json":                      "Claude Code",
	".claude/settings.json":             "Claude Code",
	".claude/settings.local.json":       "Claude Code",
	".codex/config.toml":                "Codex",
	".cursor/mcp.json":                  "Grok Build",
	".gemini/settings.json":             "Gemini CLI",
	".codeium/windsurf/mcp_config.json": "Windsurf",
	".kiro/settings/mcp.json":           "Kiro",
	".continue/config.json":             "Continue",
	".continue/config.yaml":             "Continue",
	".aider.conf.yml":                   "aider",
	".config/github-copilot/mcp.json":   "GitHub Copilot",
	".config/goose/config.yaml":         "goose",
	".config/opencode/opencode.json":    "opencode",
	".aws/amazonq/mcp.json":             "Amazon Q",
	"Library/Application Support/Claude/claude_desktop_config.json": "Claude Desktop",
	".config/Claude/claude_desktop_config.json":                     "Claude Desktop",
}

// skippedDirs are never walked: they hold other people's code or build
// output, in amounts that would drown the report.
var skippedDirs = map[string]bool{
	".git": true, "node_modules": true, ".venv": true, "venv": true, "__pycache__": true,
	".cache": true, ".gradle": true, ".tox": true, ".mypy_cache": true, ".pytest_cache": true,
	".next": true, ".nuxt": true, ".terraform": true, ".idea": true,
}

// placeholder says whether a value is a stand-in that nobody could log in
// with: empty, short, a reference to another variable, or a word like
// "changeme".
func placeholder(v string) bool {
	t := strings.ToLower(strings.TrimSpace(v))
	if len(t) < 8 || strings.ContainsAny(t, "<>") || strings.HasPrefix(t, "$") || strings.Contains(t, "${") {
		return true
	}
	if strings.Trim(t, "x*.-_ ") == "" {
		return true
	}
	for _, w := range []string{"changeme", "change-me", "change_me", "example", "placeholder", "your-", "your_", "yourkey", "dummy", "todo", "replace", "insert", "secret-here", "redacted"} {
		if strings.Contains(t, w) {
			return true
		}
	}
	return false
}

// envFile says whether a file is read as NAME=value lines, and whether it
// is a real one (as opposed to an example that is meant to hold stand-ins).
func envFile(name string) (env, real bool) {
	base := strings.ToLower(filepath.Base(name))
	if !strings.HasPrefix(base, ".env") && !strings.HasSuffix(base, ".env") {
		return false, false
	}
	for _, w := range []string{"example", "sample", "template", "dist", "defaults"} {
		if strings.Contains(base, w) {
			return true, false
		}
	}
	return true, true
}

func lineOf(data []byte, offset int) int {
	if offset < 0 || offset > len(data) {
		return 1
	}
	return 1 + bytes.Count(data[:offset], []byte("\n"))
}

func lineText(data []byte, line int) []byte {
	for i := 1; i < line; i++ {
		nl := bytes.IndexByte(data, '\n')
		if nl < 0 {
			return nil
		}
		data = data[nl+1:]
	}
	if nl := bytes.IndexByte(data, '\n'); nl >= 0 {
		data = data[:nl]
	}
	return data
}

var allowWord = []byte("claimtag:allow")

// isMask says whether s is a mask: a plain one by its prefix, a same-shape
// one by asking the vault, when one answers.
func isMask(s string, ask bool) bool {
	if strings.HasPrefix(s, "ctag_") {
		return true
	}
	if !ask {
		return false
	}
	resp, err := ipc.Call(socketPath(), &ipc.Request{Op: ipc.OpLookupMask, Mask: s})
	return err == nil && resp.OK
}

// notSecretName matches names that sound like a secret and hold something
// else: an address, a file name, a setting, a public key.
var notSecretName = regexp.MustCompile(`(?i)(public|publishable|_(url|uri|host|path|file|dir|user|username|name|id|ids|ttl|timeout|enabled|algorithm|alg|region|type|mode|endpoint|port|domain|issuer|audience|scopes?|header|prefix|length|version|expir\w*|lifetime|size|count|limit)$)`)

// urlPassword finds a password written into an address: scheme://user:PASSWORD@host.
var urlPassword = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*://([^/\s:@]*):([^@\s/]+)@[^\s/@]+`)

// weakWords are passwords that every example uses. They are bad passwords,
// and reporting them would bury the findings that matter.
var weakWords = map[string]bool{"password": true, "postgres": true, "root": true, "admin": true, "secret": true,
	"test": true, "guest": true, "mysql": true, "redis": true, "mongo": true, "user": true, "pass": true, "docker": true}

// envSecret says whether the value under name in a .env file looks like a
// secret, and if so what to call it in the report.
func envSecret(name, value string) (what string, yes bool) {
	if m := urlPassword.FindStringSubmatch(value); m != nil {
		pass := m[2]
		if pass == m[1] || weakWords[strings.ToLower(pass)] || len(pass) < 6 || strings.ContainsAny(pass, "<>$*{}") || strings.HasPrefix(pass, "ctag_") {
			return "", false
		}
		return name + " (a password inside an address)", true
	}
	if !secretName.MatchString(name) || notSecretName.MatchString(name) || placeholder(value) {
		return "", false
	}
	return name, true
}

// one scans the content of a file that fits in one request. show is the
// path as the report gives it, and tool the AI tool the file belongs to, if
// any. data is wiped.
func (s *scanner) one(show, tool string, data []byte, depth how) error {
	defer secmem.Wipe(data)
	if depth == knownOnly && s.vault != "unlocked" {
		return nil // nothing to compare it with
	}
	if depth == full {
		s.files++
		s.scanned = append(s.scanned, show)
	}
	return s.part(show, tool, data, depth, nil)
}

// pieces is what a file that is read in pieces carries from one piece to
// the next.
type pieces struct {
	lines   int             // line breaks in the file before this piece
	seen    map[string]bool // what was reported: two pieces overlap, and each reads the overlap
	allowed map[int]bool    // the lines that hold the allow word
}

// part scans a whole file, or with pc one piece of a file.
func (s *scanner) part(show, tool string, data []byte, depth how, pc *pieces) error {
	add := func(f finding) {
		if pc != nil {
			f.Line += pc.lines
			key := f.Kind + "\x00" + f.What + "\x00" + strconv.Itoa(f.Line)
			if pc.seen[key] {
				return
			}
			pc.seen[key] = true
		}
		s.findings = append(s.findings, f)
	}
	text := data
	if s.vault == "unlocked" {
		resp, err := call(&ipc.Request{Op: ipc.OpMaskText, Text: data})
		if err != nil {
			return fmt.Errorf("%s: %w", show, err)
		}
		// What is left after masking is searched for shapes, so that a
		// known secret is reported once, as what it is.
		text = resp.Text
		defer secmem.Wipe(text) // it may still hold a secret the vault does not know
		at := map[string]int{}
		for _, h := range resp.Hits {
			name := s.names[h.ID]
			if name == "" {
				name = h.ID
			}
			// The mask stands where the original stood, so its line in
			// the masked text is the original's line, unless an encoded
			// original before it ran over several lines.
			line, from := 1, at[h.Mask]
			if i := bytes.Index(text[from:], []byte(h.Mask)); i >= 0 {
				line = lineOf(text, from+i)
				at[h.Mask] = from + i + len(h.Mask)
			}
			add(finding{Path: show, Line: line, Kind: "original", What: name, Form: h.Form, Tool: tool})
		}
	}
	if depth == knownOnly {
		return nil
	}
	if pc != nil {
		// A line may be cut where a piece ends, with the allow word in
		// the other part: large collects the lines and decides at the end.
		for i := 0; ; {
			j := bytes.Index(text[i:], allowWord)
			if j < 0 {
				break
			}
			pc.allowed[pc.lines+lineOf(text, i+j)] = true
			i += j + len(allowWord)
		}
	}
	reported := map[int]bool{}
	for _, f := range rules.Detect(text) {
		if bytes.Contains(lineText(text, f.Line), allowWord) {
			continue
		}
		// A same-shape mask has the shape of a key on purpose.
		if isMask(string(text[f.Start:f.End]), s.vault != "absent") {
			continue
		}
		reported[f.Line] = true
		add(finding{Path: show, Line: f.Line, Kind: "key-shape", What: f.Name, Tool: tool})
	}
	if pc != nil {
		return nil // the names in a .env file are not read piece by piece: see large
	}
	if env, real := envFile(show); env && real {
		for _, e := range parseEnv(text).Entries {
			// A value may run over several lines: a finding on any of
			// them, or the word that allows one, speaks for the whole value.
			told, allowed := false, false
			for l := e.Line; l < e.Line+e.Lines; l++ {
				told = told || reported[l]
				allowed = allowed || bytes.Contains(lineText(text, l), allowWord)
			}
			if told || allowed {
				continue
			}
			v := string(e.Value)
			what, yes := envSecret(e.Name, v)
			if !yes || isMask(v, s.vault != "absent") {
				continue
			}
			add(finding{Path: show, Line: e.Line, Kind: "secret-name", What: what, Tool: tool})
		}
	}
	return nil
}

// file reads and scans one file on disk, or records why it was skipped.
func (s *scanner) file(path, show, tool string, depth how) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		if depth == full {
			s.skipped = append(s.skipped, show+": not a regular file")
		}
		return nil
	}
	if info.Size() > maxFileSize {
		f, err := os.Open(path)
		if err != nil {
			s.skipped = append(s.skipped, show+": "+err.Error())
			return nil
		}
		defer f.Close()
		// A film or an archive of gigabytes is not read when a folder is
		// walked. It is listed, where smaller files of its kind are
		// compared with the vault.
		head := make([]byte, 8000)
		if n, _ := f.ReadAt(head, 0); binary(head[:n]) {
			if s.vault == "unlocked" {
				s.skipped = append(s.skipped, fmt.Sprintf("%s: not text, and larger than %d MiB", show, maxFileSize>>20))
			}
			return nil
		}
		return s.large(show, tool, f, depth)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		s.skipped = append(s.skipped, show+": "+err.Error())
		return nil
	}
	if binary(data) {
		depth = knownOnly
	}
	return s.one(show, tool, data, depth)
}

// pieceSize and pieceOverlap are how a file over maxFileSize is read: in
// pieces, each of which begins with the end of the one before it, so that
// whatever lies across a border is whole in one of the two. The longest
// original has 64 KiB, and the ordinary encodings make it at most three
// times as long.
const (
	pieceSize    = 4 << 20
	pieceOverlap = 4 * vault.MaxValueLen
)

// large scans a file that is too long for one request, piece by piece:
// for the originals the vault knows and for the shapes of keys, like any
// other file. Three things differ. The names in a .env file of that size
// are not checked, and the file is listed for it. An original is counted
// once for each line it stands on. And a file that is not text is
// compared with the vault only, as a smaller one is.
func (s *scanner) large(show, tool string, r io.Reader, depth how) error {
	buf := make([]byte, pieceOverlap+pieceSize)
	defer secmem.Wipe(buf)
	pc := &pieces{seen: map[string]bool{}, allowed: map[int]bool{}}
	first := len(s.findings)
	have := 0 // how much of the piece before stands at the start of buf
	for n := 0; ; n++ {
		got, err := io.ReadFull(r, buf[have:have+pieceSize])
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			s.skipped = append(s.skipped, show+": "+err.Error())
			return nil
		}
		piece := buf[:have+got]
		if n == 0 {
			if binary(piece) {
				depth = knownOnly
			}
			if depth == knownOnly && s.vault != "unlocked" {
				return nil // nothing to compare it with
			}
		}
		if got > 0 {
			if err := s.part(show, tool, piece, depth, pc); err != nil {
				return err
			}
		}
		if got < pieceSize {
			break // the file ends here
		}
		keep := len(piece) - pieceOverlap
		pc.lines += bytes.Count(piece[:keep], []byte{'\n'})
		copy(buf, piece[keep:])
		have = pieceOverlap
	}
	// The allow word speaks for its whole line, wherever a piece ended.
	kept := s.findings[:first]
	for _, f := range s.findings[first:] {
		if f.Kind == "original" || !pc.allowed[f.Line] {
			kept = append(kept, f)
		}
	}
	s.findings = kept
	if depth == full {
		s.files++
		s.scanned = append(s.scanned, show)
		if env, real := envFile(show); env && real {
			s.skipped = append(s.skipped, fmt.Sprintf("%s: a .env file of more than %d MiB: the names in it were not checked", show, maxFileSize>>20))
		}
	}
	return nil
}

// binary says whether data is something other than text: a NUL byte early
// on is the usual sign. Such a file is compared with the originals the
// vault knows and not searched for shapes, which would be found in it by
// chance.
func binary(data []byte) bool {
	head := data
	if len(head) > 8000 {
		head = head[:8000]
	}
	return bytes.IndexByte(head, 0) >= 0
}

// ignoreList is the content of .claimtagignore and of --exclude.
type ignoreList []string

func readIgnore(root string, extra []string) ignoreList {
	out := ignoreList(extra)
	raw, err := os.ReadFile(filepath.Join(root, ".claimtagignore"))
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			out = append(out, line)
		}
	}
	return out
}

// match reports whether rel, a path with forward slashes below the top of
// the project, is to be skipped.
func (ig ignoreList) match(rel string) bool {
	for _, p := range ig {
		p = strings.TrimPrefix(filepath.ToSlash(p), "./")
		if dir := strings.TrimSuffix(p, "/"); dir != p {
			if rel == dir || strings.HasPrefix(rel, dir+"/") || strings.Contains("/"+rel+"/", "/"+dir+"/") && !strings.Contains(dir, "/") {
				return true
			}
			continue
		}
		if ok, _ := path.Match(p, rel); ok {
			return true
		}
		if ok, _ := path.Match(p, path.Base(rel)); ok && !strings.Contains(p, "/") {
			return true
		}
		if strings.HasPrefix(rel, p+"/") {
			return true
		}
	}
	return false
}

// project walks a folder.
func (s *scanner) project(root string, ig ignoreList) error {
	// The folder may be named by a link: walk the folder it leads to.
	if real, err := filepath.EvalSymlinks(root); err == nil {
		root = real
	}
	return filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if err != nil {
			s.skipped = append(s.skipped, rel+": "+err.Error())
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if rel == "." {
			return nil
		}
		if d.IsDir() {
			if skippedDirs[d.Name()] {
				return fs.SkipDir
			}
			if ig.match(rel) {
				// A whole folder that the owner set aside is not walked.
				s.ignored = append(s.ignored, rel+"/")
				return fs.SkipDir
			}
			if _, err := os.Stat(filepath.Join(p, "CACHEDIR.TAG")); err == nil {
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if ig.match(rel) {
			s.ignored = append(s.ignored, rel)
			return s.file(p, rel, aiToolFiles[rel], knownOnly)
		}
		return s.file(p, rel, aiToolFiles[rel], full)
	})
}

// git runs a git command in dir and returns what it printed.
func git(dir string, limit int64, args ...string) ([]byte, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	var errb bytes.Buffer
	cmd.Stderr = &errb
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, errors.New("git could not be run: " + err.Error())
	}
	data, _ := io.ReadAll(io.LimitReader(out, limit))
	io.Copy(io.Discard, out)
	if err := cmd.Wait(); err != nil {
		return nil, errors.New("git " + args[0] + ": " + strings.TrimSpace(errb.String()))
	}
	return data, nil
}

// gitStream runs a git command in dir and hands what it prints to read.
func gitStream(dir string, read func(io.Reader) error, args ...string) error {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	var errb bytes.Buffer
	cmd.Stderr = &errb
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return errors.New("git could not be run: " + err.Error())
	}
	rerr := read(out)
	io.Copy(io.Discard, out)
	if err := cmd.Wait(); err != nil {
		return errors.New("git " + args[0] + ": " + strings.TrimSpace(errb.String()))
	}
	return rerr
}

// staged scans what the next commit would record: the staged content of
// every file that was added or changed, not the file on disk.
//
// A commit waits for this scan, so nothing staged is passed over in
// silence. A file the ignore list names, and one that is not text, are
// still compared with the originals the vault knows. A file that could not
// be read is listed as skipped, and that fails the scan.
func (s *scanner) staged(dir string, ig ignoreList) error {
	top, err := git(dir, 1<<16, "rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	root := strings.TrimRight(string(top), "\r\n")
	ig = append(ig, readIgnore(root, nil)...)
	// T is a change of kind: a file that takes the place of a link, for
	// one. With --no-renames a renamed file is listed as an added one.
	list, err := git(root, 64<<20, "diff", "--cached", "--raw", "--no-renames", "--no-abbrev", "--diff-filter=ACMRT", "-z")
	if err != nil {
		return err
	}
	// Each entry is ":oldmode newmode oldid newid status", then the path.
	fields := strings.Split(strings.TrimRight(string(list), "\x00"), "\x00")
	for i := 0; i+1 < len(fields); i += 2 {
		meta, rel := strings.Fields(fields[i]), fields[i+1]
		if len(meta) != 5 || rel == "" {
			return fmt.Errorf("git listed a staged file in a form this version does not know: %q", fields[i])
		}
		if meta[1] == "160000" {
			continue // another repository inside this one: the commit records its version, not its files
		}
		depth := full
		if ig.match(rel) {
			s.ignored = append(s.ignored, rel)
			depth = knownOnly
		}
		// The content is read by its id in the index. It is scanned once
		// git has said that it gave all of it; a large file is scanned
		// while it comes, and is not counted when git fails at its end.
		tool := aiToolFiles[rel]
		var data []byte
		var small bool
		var scanErr error
		files, scanned := s.files, len(s.scanned)
		gitErr := gitStream(root, func(r io.Reader) error {
			head, err := io.ReadAll(io.LimitReader(r, maxFileSize+1))
			if err != nil {
				return err
			}
			if len(head) <= maxFileSize {
				data, small = head, true
				return nil
			}
			defer secmem.Wipe(head)
			scanErr = s.large(rel, tool, io.MultiReader(bytes.NewReader(head), r), depth)
			return nil
		}, "cat-file", "blob", meta[3])
		switch {
		case scanErr != nil:
			secmem.Wipe(data)
			return scanErr
		case gitErr != nil:
			secmem.Wipe(data)
			s.files, s.scanned = files, s.scanned[:scanned]
			s.skipped = append(s.skipped, rel+": "+gitErr.Error())
		case small:
			if id, ok := lfsPointer(data); ok {
				if f, _ := s.lfs(root, id); f != nil {
					err := s.content(rel, tool, f, depth)
					f.Close()
					if err != nil {
						return err
					}
					continue
				}
			}
			if binary(data) {
				depth = knownOnly
			}
			if err := s.one(rel, tool, data, depth); err != nil {
				return err
			}
		}
	}
	return nil
}

// aiTools scans the settings files AI tools keep in the home folder and in
// the project.
func (s *scanner) aiTools(home, project string) error {
	type target struct{ path, show, tool string }
	var all []target
	for rel, tool := range aiToolHomeFiles {
		all = append(all, target{filepath.Join(home, filepath.FromSlash(rel)), "~/" + rel, tool})
	}
	for rel, tool := range aiToolFiles {
		all = append(all, target{filepath.Join(project, filepath.FromSlash(rel)), rel, tool})
	}
	sort.Slice(all, func(i, j int) bool { return all[i].show < all[j].show })
	for _, t := range all {
		if _, err := os.Stat(t.path); err != nil {
			continue
		}
		if err := s.file(t.path, t.show, t.tool, full); err != nil {
			return err
		}
	}
	return nil
}

func (s *scanner) count(kind string) int {
	n := 0
	for _, f := range s.findings {
		if f.Kind == kind {
			n++
		}
	}
	return n
}

func (s *scanner) sorted() []finding {
	out := append([]finding(nil), s.findings...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		return out[i].Line < out[j].Line
	})
	return out
}

// vaultNote says what could not be checked.
func (s *scanner) vaultNote() string {
	switch s.vault {
	case "locked":
		return "The vault is locked, so known secrets could not be recognised: only shapes and names were checked. Run 'claimtag unlock' for the full check."
	case "absent":
		return "No vault answered, so known secrets could not be recognised: only shapes and names were checked."
	}
	return ""
}

func (s *scanner) sarif() ([]byte, error) {
	type msg struct {
		Text string `json:"text"`
	}
	type rule struct {
		ID               string `json:"id"`
		Name             string `json:"name"`
		ShortDescription msg    `json:"shortDescription"`
		HelpURI          string `json:"helpUri"`
	}
	type region struct {
		StartLine int `json:"startLine"`
	}
	type location struct {
		PhysicalLocation struct {
			ArtifactLocation struct {
				URI string `json:"uri"`
			} `json:"artifactLocation"`
			Region region `json:"region"`
		} `json:"physicalLocation"`
	}
	type result struct {
		RuleID    string     `json:"ruleId"`
		Level     string     `json:"level"`
		Message   msg        `json:"message"`
		Locations []location `json:"locations"`
	}
	const uri = "https://github.com/parv06/claimtag"
	results := []result{}
	for _, f := range s.sorted() {
		level := "warning"
		if f.Kind == "original" {
			level = "error"
		}
		var loc location
		loc.PhysicalLocation.ArtifactLocation.URI = filepath.ToSlash(f.Path)
		loc.PhysicalLocation.Region.StartLine = f.Line
		text := "This line " + f.sentence()
		if f.Commit != "" {
			text += " (commit " + f.Commit + ")"
		}
		results = append(results, result{RuleID: "claimtag/" + f.Kind, Level: level,
			Message: msg{text}, Locations: []location{loc}})
	}
	doc := map[string]any{
		"$schema": "https://json.schemastore.org/sarif-2.1.0.json",
		"version": "2.1.0",
		"runs": []any{map[string]any{
			"tool": map[string]any{"driver": map[string]any{
				"name": "claimtag", "informationUri": uri, "version": daemon.Version,
				"rules": []rule{
					{"claimtag/original", "KnownSecretInFile", msg{"A secret the vault knows is written in a file"}, uri + "/blob/main/docs/SPEC.md"},
					{"claimtag/key-shape", "KeyShapedString", msg{"A string has the shape of a well-known key"}, uri + "/blob/main/docs/SPEC.md"},
					{"claimtag/secret-name", "SecretByName", msg{"A value in a .env file sits under a name that usually holds a secret"}, uri + "/blob/main/docs/SPEC.md"},
				},
			}},
			"results": results,
		}},
	}
	return json.MarshalIndent(doc, "", "  ")
}

type excludeFlag []string

func (e *excludeFlag) String() string     { return strings.Join(*e, ",") }
func (e *excludeFlag) Set(v string) error { *e = append(*e, v); return nil }

func cmdScan(args []string) error {
	fset := flag.NewFlagSet("scan", flag.ContinueOnError)
	fset.SetOutput(io.Discard)
	project := fset.Bool("project", false, "")
	staged := fset.Bool("staged", false, "")
	changed := fset.Bool("changed", false, "")
	commits := fset.Bool("commits", false, "")
	message := fset.String("message", "", "")
	pushed := fset.String("pushed", "", "")
	received := fset.Bool("received", false, "")
	hgCommit := fset.Bool("hg-commit", false, "")
	svnCommit := fset.Bool("svn-commit", false, "")
	tortoise := fset.Bool("tortoise-svn", false, "")
	ai := fset.Bool("ai-tools", false, "")
	strict := fset.Bool("strict", false, "")
	needVault := fset.Bool("require-vault", false, "")
	asJSON := fset.Bool("json", false, "")
	asSARIF := fset.Bool("sarif", false, "")
	help := fset.Bool("help", false, "")
	var exclude excludeFlag
	fset.Var(&exclude, "exclude", "")
	files, err := parse(fset, args)
	if err != nil || *help {
		fmt.Fprintln(os.Stderr, scanHelp)
		if *help {
			return nil
		}
		return err
	}
	given := map[string]bool{}
	fset.Visit(func(f *flag.Flag) { given[f.Name] = true })
	modes := 0
	for _, on := range []bool{*project, *staged, *changed, *commits, given["message"], given["pushed"], *received, *hgCommit, *svnCommit, *tortoise, *ai} {
		if on {
			modes++
		}
	}
	if modes > 1 {
		return errors.New("--project, --staged, --changed, --commits, --ai-tools and the scans for hooks are different scans: give one")
	}
	if *asJSON && *asSARIF {
		return errors.New("--json and --sarif are two formats: give one")
	}
	dir := "."
	switch {
	case *svnCommit:
		if len(files) != 2 {
			return errors.New("usage: claimtag scan --svn-commit REPOS TXN, the two values that Subversion gives its pre-commit hook")
		}
	case *commits, *tortoise: // any number: the names of commits, or what the hook is given
	case given["message"] || given["pushed"] || *received || *hgCommit:
		if len(files) > 0 {
			return fmt.Errorf("this scan takes no further argument, and was given %q", files[0])
		}
	case modes == 1 && len(files) > 1:
		return errors.New("give one folder at most")
	case modes == 1 && len(files) == 1:
		dir = files[0]
	}

	s := newScanner()
	whole := modes == 1 // a whole tree: the report lists findings, not every clean file
	// waits is set when something is recorded or sent if this scan ends well.
	// Then what could not be checked counts as a finding.
	waits := *staged || *changed || given["message"] || given["pushed"] || *received || *hgCommit || *svnCommit || *tortoise
	if waits {
		*strict = true
	}
	lookedAt := ""
	switch {
	case *project:
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			return fmt.Errorf("%s is not a folder", dir)
		}
		err = s.project(dir, readIgnore(dir, exclude))
		if err != nil {
			return err
		}
	case *staged:
		if err := s.staged(dir, ignoreList(exclude)); err != nil {
			return err
		}
	case *changed:
		if lookedAt, err = s.changed(dir, ignoreList(exclude)); err != nil {
			return err
		}
	case given["message"]:
		if err := s.message(*message); err != nil {
			return err
		}
	case given["pushed"]:
		lines, err := parsePushLines(os.Stdin)
		if err != nil {
			return err
		}
		if err := s.revs(dir, pushedRevs(dir, *pushed, lines), exclude); err != nil {
			return err
		}
	case *received:
		tips, err := parseReceived(os.Stdin)
		if err != nil {
			return err
		}
		if err := s.revs(dir, receivedRevs(tips), exclude); err != nil {
			return err
		}
	case *commits:
		revs, err := namedRevs(files)
		if err != nil {
			return err
		}
		if err := s.commits(dir, revs, ignoreList(exclude), false); err != nil {
			return err
		}
	case *hgCommit:
		if err := s.hgCommit(dir, os.Getenv("HG_NODE"), ignoreList(exclude)); err != nil {
			return err
		}
	case *tortoise:
		if err := s.tortoise(files, ignoreList(exclude)); err != nil {
			return err
		}
	case *svnCommit:
		if err := s.svnCommit(files[0], files[1], ignoreList(exclude)); err != nil {
			return err
		}
	case *ai:
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		if err := s.aiTools(home, dir); err != nil {
			return err
		}
	case len(files) == 0:
		data, err := io.ReadAll(io.LimitReader(os.Stdin, maxFileSize+1))
		if err != nil {
			return err
		}
		if len(data) > maxFileSize {
			return fmt.Errorf("the input is larger than %d MiB", maxFileSize>>20)
		}
		if err := s.one("(standard input)", "", data, full); err != nil {
			return err
		}
	default:
		for _, p := range files {
			info, err := os.Stat(p)
			if err != nil {
				return err
			}
			if !info.Mode().IsRegular() || info.Size() > maxFileSize {
				return fmt.Errorf("%s: not a regular file of at most %d MiB", p, maxFileSize>>20)
			}
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			if err := s.one(p, "", data, full); err != nil {
				return err
			}
		}
	}

	originals, others := s.count("original"), len(s.findings)-s.count("original")
	switch {
	case *asJSON:
		out := map[string]any{"vault": s.vault, "files": s.files, "skipped": s.skipped, "ignored": s.ignored, "findings": s.sorted()}
		if s.findings == nil {
			out["findings"] = []finding{}
		}
		if s.skipped == nil {
			out["skipped"] = []string{}
		}
		if s.ignored == nil {
			out["ignored"] = []string{}
		}
		if s.commitCount > 0 {
			out["commits"] = s.commitCount
		}
		if s.stopped != "" {
			out["stopped"] = s.stopped
		}
		if s.lfsAway > 0 {
			out["lfs_not_here"] = s.lfsAway
		}
		if lookedAt != "" {
			out["looked_at"] = lookedAt
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(out); err != nil {
			return err
		}
	case *asSARIF:
		doc, err := s.sarif()
		if err != nil {
			return err
		}
		fmt.Println(string(doc))
	default:
		if lookedAt != "" {
			fmt.Println(lookedAt)
		}
		s.print(whole)
	}
	if s.lfsAway > 0 {
		fmt.Fprintf(os.Stderr, "note: %d file(s) are kept by Git LFS and are not on this machine: only the pointers in their place were read.\n", s.lfsAway)
	}
	if note := s.vaultNote(); note != "" {
		// A scan of named files that cannot see originals must not look
		// like a clean one. A scan of a whole tree is also run where no
		// vault exists, in CI for one, so there it is a note.
		if !whole || *needVault {
			return errors.New(strings.ToLower(note[:1]) + note[1:])
		}
		fmt.Fprintln(os.Stderr, "note: "+note)
	}
	switch {
	case originals > 0:
		return errors.New("originals found")
	case others > 0 && *strict:
		return errors.New("strings that look like secrets found")
	case s.stopped != "":
		return errors.New(s.stopped)
	case *staged && len(s.skipped) > 0:
		// A commit waits for this scan: a file it could not check is not a
		// file it found clean.
		return fmt.Errorf("%d staged file(s) could not be checked, so this scan cannot say that the commit is clean. They are listed as skipped", len(s.skipped))
	case waits && len(s.skipped) > 0:
		return fmt.Errorf("%d file(s) could not be checked, so this scan cannot say that they are clean. They are listed as skipped", len(s.skipped))
	}
	return nil
}

// print writes the report for people. Findings about originals go to
// standard output and warnings to standard error, as they always did.
func (s *scanner) print(whole bool) {
	byPath := map[string][]finding{}
	var order []string
	for _, f := range s.sorted() {
		if byPath[f.place()] == nil {
			order = append(order, f.place())
		}
		byPath[f.place()] = append(byPath[f.place()], f)
	}
	for _, p := range order {
		count := map[string]int{}
		tool := ""
		for _, f := range byPath[p] {
			tool = f.Tool
			if f.Kind == "original" {
				count[f.What]++
				continue
			}
			fmt.Fprintf(os.Stderr, "%s:%d: warning: %s\n", audit.Printable(p), f.Line, f.sentence())
		}
		if len(count) > 0 {
			var parts []string
			total := 0
			for name, n := range count {
				parts = append(parts, fmt.Sprintf("%s x%d", name, n))
				total += n
			}
			sort.Strings(parts)
			fmt.Printf("%s: holds %d original(s): %s\n", audit.Printable(p), total, strings.Join(parts, ", "))
		}
		if tool != "" {
			fmt.Fprintf(os.Stderr, "%s: note: %s writes this file, and it is easy to commit by accident.\n", audit.Printable(p), tool)
		}
	}
	if !whole {
		// Named files: say so for each one that has nothing.
		seen := map[string]bool{}
		for _, p := range order {
			seen[p] = true
		}
		for _, p := range s.scanned {
			if !seen[p] {
				fmt.Printf("%s: clean\n", audit.Printable(p))
			}
		}
		return
	}
	for _, sk := range s.skipped {
		fmt.Fprintf(os.Stderr, "skipped %s\n", audit.Printable(sk))
	}
	if n := len(s.ignored); n > 0 {
		// By name, so that a path nobody meant to set aside is seen.
		shown, more := s.ignored, ""
		if n > 5 {
			shown, more = shown[:5], fmt.Sprintf(" and %d more", n-5)
		}
		for i, p := range shown {
			shown[i] = audit.Printable(p)
		}
		known := "They were not compared with the vault, which is locked or not running."
		if s.vault == "unlocked" {
			known = "The files among them were still compared with the originals the vault knows."
		}
		fmt.Fprintf(os.Stderr, "note: set aside by .claimtagignore or --exclude: %s%s. %s\n", strings.Join(shown, ", "), more, known)
	}
	what := fmt.Sprintf("%d file(s)", s.files)
	if s.commitCount > 0 {
		what = fmt.Sprintf("%d commit(s) and the %d version(s) of files they bring", s.commitCount, s.files)
	}
	fmt.Printf("%s checked: %d original(s), %d string(s) that look like secrets.\n",
		what, s.count("original"), len(s.findings)-s.count("original"))
}

// warnUnknownKeys prints one warning for every place in masked text that has
// the shape of a well-known key and is not a mask of the vault. It prints the
// place and the kind, never the text: the string may be a real secret that
// was not added yet.
func warnUnknownKeys(path string, masked []byte) int {
	n := 0
	for _, f := range rules.Detect(masked) {
		// A same-shape mask has the shape of a key on purpose.
		if isMask(string(masked[f.Start:f.End]), true) {
			continue
		}
		fmt.Fprintf(os.Stderr, "%s:%d: warning: looks like a %s that the vault does not know. If it is real, add it with 'claimtag add'.\n", path, f.Line, f.Name)
		n++
	}
	return n
}
