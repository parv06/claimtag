package main

// What a version-control system is about to record or to send: the message
// of a commit, the commits on their way out with a push, and the changed
// files of a working copy, for git, Mercurial and Subversion.

import (
	"bufio"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"claimtag/internal/secmem"
)

// ---- the message of a commit ----

// scissors is in the line that git puts above the changes it shows in the
// editor with 'git commit -v'. Nothing from that line on is recorded.
const scissors = "------------------------ >8 ------------------------"

// messageText is the part of a commit-message file that may be recorded:
// all of it, up to a scissors line.
func messageText(raw []byte) []byte {
	at := 0
	for at < len(raw) {
		end := bytes.IndexByte(raw[at:], '\n')
		line := raw[at:]
		if end >= 0 {
			line = raw[at : at+end]
		}
		// The line is the comment character, a space and the scissors.
		if i := bytes.Index(line, []byte(scissors)); i >= 0 && i <= 2 && len(bytes.TrimSpace(line[i+len(scissors):])) == 0 {
			return raw[:at]
		}
		if end < 0 {
			break
		}
		at += end + 1
	}
	return raw
}

// messageName is what a report calls the message of a commit.
const messageName = "(commit message)"

// message scans the file that holds the message of the commit being made.
func (s *scanner) message(file string) error {
	info, err := os.Stat(file)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > maxFileSize {
		return fmt.Errorf("%s: not a regular file of at most %d MiB", file, maxFileSize>>20)
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	defer secmem.Wipe(raw)
	return s.text(messageName, messageText(raw))
}

// text scans a short text that is no file: a message. It is not counted
// among the files.
func (s *scanner) text(show string, text []byte) error {
	if len(bytes.TrimSpace(text)) == 0 {
		return nil
	}
	data := append([]byte(nil), text...)
	defer secmem.Wipe(data)
	return s.part(show, "", data, full, nil)
}

// ---- the commits of a push ----

// pushLine is one line of what git writes for a pre-push hook: a branch or
// tag here, the commit it names, its name on the other side, and the commit
// the other side has under that name. An id of zeros stands for "none".
type pushLine struct {
	localRef, localID, remoteRef, remoteID string
}

func objectID(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func zeroID(id string) bool { return strings.Trim(id, "0") == "" }

// parsePushLines reads what git writes to a pre-push hook.
func parsePushLines(r io.Reader) ([]pushLine, error) {
	var out []pushLine
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 1<<16), 1<<20)
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		f := strings.Split(line, " ")
		if len(f) != 4 || !objectID(f[1]) || !objectID(f[3]) || f[0] == "" || f[2] == "" {
			return nil, fmt.Errorf("git gave the hook a line in a form this version does not know: %q", line)
		}
		out = append(out, pushLine{f[0], f[1], f[2], f[3]})
	}
	return out, sc.Err()
}

// pushedRevs turns the lines of a pre-push hook into what 'git rev-list'
// needs to name the commits that this push adds on the other side: what the
// pushed names lead to, less what the other side is known to have. Nothing
// is returned when the push sends nothing (it only deletes names, or has no
// lines).
func pushedRevs(dir, remote string, lines []pushLine) []string {
	var tips, have []string
	for _, l := range lines {
		if zeroID(l.localID) {
			continue // a name is deleted on the other side: nothing is sent
		}
		tips = append(tips, l.localID)
		if !zeroID(l.remoteID) {
			// What the other side has may be unknown here, after a push by
			// somebody else. Then it cannot be taken off.
			if _, err := git(dir, 1<<10, "cat-file", "-e", l.remoteID+"^{commit}"); err == nil {
				have = append(have, l.remoteID)
			}
		}
	}
	if len(tips) == 0 {
		return nil
	}
	// The names this copy keeps for the other side's branches say what it
	// had when it was last asked. The hook is given a name, or an address
	// when the push names none: only a name has such branches.
	if remote != "" && !strings.ContainsAny(remote, "*?[\\ \t\n") && !strings.HasPrefix(remote, "-") {
		if _, err := git(dir, 1<<12, "config", "--get", "remote."+remote+".url"); err == nil {
			have = append(have, "--remotes="+remote)
		}
	}
	if len(have) == 0 {
		return tips
	}
	return append(append(tips, "--not"), have...)
}

// The check of a push stops by itself after this much, and says so. A first
// push of an old repository can hold more: then the owner decides.
var (
	maxPushFiles       = 20000
	maxPushBytes int64 = 1 << 30
)

// batch is one 'git cat-file --batch': it is asked for one object after the
// other, and answers each with a line and the object's content.
type batch struct {
	cmd  *exec.Cmd
	in   io.WriteCloser
	out  *bufio.Reader
	errb bytes.Buffer
}

func startBatch(dir string) (*batch, error) {
	b := &batch{cmd: exec.Command("git", "-C", dir, "cat-file", "--batch")}
	b.cmd.Stderr = &b.errb
	in, err := b.cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := b.cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := b.cmd.Start(); err != nil {
		return nil, errors.New("git could not be run: " + err.Error())
	}
	b.in, b.out = in, bufio.NewReaderSize(out, 1<<16)
	return b, nil
}

// object asks for an object. Its content follows on b.out: size bytes and
// a line break. kind is "missing" for an object this copy does not have.
func (b *batch) object(id string) (kind string, size int64, err error) {
	if _, err := io.WriteString(b.in, id+"\n"); err != nil {
		return "", 0, errors.New("git cat-file: " + err.Error())
	}
	line, err := b.out.ReadString('\n')
	if err != nil {
		return "", 0, errors.New("git cat-file ended early: " + strings.TrimSpace(b.errb.String()))
	}
	f := strings.Fields(line)
	if len(f) == 2 && f[1] == "missing" {
		return "missing", 0, nil
	}
	if len(f) != 3 {
		return "", 0, fmt.Errorf("git cat-file answered in a form this version does not know: %q", strings.TrimSpace(line))
	}
	size, err = strconv.ParseInt(f[2], 10, 64)
	return f[1], size, err
}

// rest reads past what is left of an object's content, and its line break.
func (b *batch) rest(body io.Reader) error {
	if _, err := io.Copy(io.Discard, body); err != nil {
		return err
	}
	_, err := b.out.Discard(1)
	return err
}

func (b *batch) close() {
	b.in.Close()
	io.Copy(io.Discard, b.out)
	b.cmd.Wait()
}

// content scans what r gives as the content of rel: in one request when it
// fits, in pieces when it does not.
func (s *scanner) content(rel, tool string, r io.Reader, depth how) error {
	head, err := io.ReadAll(io.LimitReader(r, maxFileSize+1))
	if err != nil {
		secmem.Wipe(head)
		return err
	}
	if len(head) <= maxFileSize {
		if binary(head) {
			depth = knownOnly
		}
		return s.one(rel, tool, head, depth)
	}
	defer secmem.Wipe(head)
	return s.large(rel, tool, io.MultiReader(bytes.NewReader(head), r), depth)
}

// commits scans what the commits named by revs add: every version of a file
// that they bring, and their messages. revs is what 'git rev-list' takes.
//
// It reads the objects themselves and not the files of the working copy, so
// it also sees a commit that was made without the hooks, or before they
// were there. With limited, it stops after maxPushFiles versions or
// maxPushBytes and says so in s.stopped.
func (s *scanner) commits(dir string, revs []string, ig ignoreList, limited bool) error {
	if top, err := git(dir, 1<<16, "rev-parse", "--show-toplevel"); err == nil {
		ig = append(ig, readIgnore(strings.TrimRight(string(top), "\r\n"), nil)...)
	}
	b, err := startBatch(dir)
	if err != nil {
		return err
	}
	defer b.close()

	list := exec.Command("git", append([]string{"-C", dir, "rev-list", "--objects"}, revs...)...)
	var errb bytes.Buffer
	list.Stderr = &errb
	out, err := list.StdoutPipe()
	if err != nil {
		return err
	}
	if err := list.Start(); err != nil {
		return errors.New("git could not be run: " + err.Error())
	}
	stop := func(err error) error {
		list.Process.Kill()
		io.Copy(io.Discard, out)
		list.Wait()
		return err
	}

	var files int
	var size int64
	setAside := map[string]bool{}
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 1<<16), 1<<20)
	for sc.Scan() {
		id, rel, _ := strings.Cut(sc.Text(), " ")
		if !objectID(id) {
			continue // the second line of a name with a line break in it
		}
		kind, n, err := b.object(id)
		if err != nil {
			return stop(err)
		}
		body := io.LimitReader(b.out, n)
		first := len(s.findings)
		switch kind {
		case "missing":
			s.skipped = append(s.skipped, id[:10]+": this copy of the repository does not hold it")
			continue
		case "commit", "tag":
			// The message is what follows the first empty line. The lines
			// before it name other objects and people, and a signature.
			name := messageName
			if kind == "tag" {
				name = "(tag message)"
			} else {
				s.commitCount++
			}
			if n > maxFileSize {
				s.skipped = append(s.skipped, fmt.Sprintf("%s of %s: larger than %d MiB", name, id[:10], maxFileSize>>20))
				break
			}
			raw, err := io.ReadAll(body)
			if err != nil {
				return stop(err)
			}
			_, msg, _ := bytes.Cut(raw, []byte("\n\n"))
			err = s.text(name, msg)
			secmem.Wipe(raw)
			if err != nil {
				return stop(err)
			}
			for i := first; i < len(s.findings); i++ {
				s.findings[i].Commit = id[:10]
			}
		case "blob":
			if limited && (files >= maxPushFiles || size+n > maxPushBytes) {
				s.stopped = fmt.Sprintf("the commits add more than this check takes on by itself: it stopped after %d version(s) of files and %d MiB, and did not look at the rest. To check all of it, however long that takes, run the same command with CLAIMTAG_NO_SCAN_LIMIT=1 set", files, size>>20)
				return stop(nil)
			}
			files++
			size += n
			depth := full
			if rel == "" {
				rel = id[:10]
			}
			if ig.match(rel) {
				if !setAside[rel] {
					setAside[rel] = true
					s.ignored = append(s.ignored, rel)
				}
				depth = knownOnly
			}
			if err := s.content(rel, aiToolFiles[rel], body, depth); err != nil {
				return stop(err)
			}
			if len(s.findings) > first {
				in := commitOf(dir, id, revs)
				for i := first; i < len(s.findings); i++ {
					s.findings[i].Commit = in
				}
			}
		}
		if err := b.rest(body); err != nil {
			return stop(errors.New("git cat-file ended early: " + strings.TrimSpace(b.errb.String())))
		}
	}
	if err := sc.Err(); err != nil {
		return stop(err)
	}
	if err := list.Wait(); err != nil {
		return errors.New("git rev-list: " + strings.TrimSpace(errb.String()))
	}
	return nil
}

// commitOf names the commit among revs that brought the file version id:
// the oldest one, when several did. It is asked only for a version that a
// finding was made in.
func commitOf(dir, id string, revs []string) string {
	args := append([]string{"log", "-m", "--format=%H", "--find-object=" + id}, revs...)
	out, err := git(dir, 1<<20, args...)
	if err != nil {
		return ""
	}
	lines := strings.Fields(string(out))
	if len(lines) == 0 || !objectID(lines[len(lines)-1]) {
		return ""
	}
	return lines[len(lines)-1][:10]
}

// ---- which version control a folder is under ----

// findVCS walks up from dir to the nearest folder that a version-control
// system has marked as the top of a working copy, and says which system.
// kind is "" when there is none.
func findVCS(dir string) (kind, root string) {
	at, err := filepath.Abs(dir)
	if err != nil {
		return "", ""
	}
	for {
		for _, m := range []struct{ mark, kind string }{{".git", "git"}, {".hg", "hg"}, {".svn", "svn"}} {
			info, err := os.Lstat(filepath.Join(at, m.mark))
			// A second working tree of git, and a repository inside
			// another, have a file of that name.
			if err == nil && (info.IsDir() || m.kind == "git" && info.Mode().IsRegular()) {
				return m.kind, at
			}
		}
		up := filepath.Dir(at)
		if up == at {
			return "", ""
		}
		at = up
	}
}

var vcsNames = map[string]string{"git": "git", "hg": "Mercurial", "svn": "Subversion"}

// tool runs a program of a version-control system in dir and returns what
// it printed. A plain sentence says when the program is not installed.
func tool(dir string, limit int64, name string, args ...string) ([]byte, error) {
	var data []byte
	err := toolStream(dir, func(r io.Reader) error {
		var err error
		data, err = io.ReadAll(io.LimitReader(r, limit))
		return err
	}, name, args...)
	return data, err
}

// toolStream is tool for output that is read while it comes.
func toolStream(dir string, read func(io.Reader) error, name string, args ...string) error {
	if _, err := exec.LookPath(name); err != nil {
		return fmt.Errorf("the %s command was not found, and this folder is under %s. Install it, or name the files to check: claimtag scan FILE", name, vcsNames[name])
	}
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	// Mercurial: no settings of the user change what is printed.
	cmd.Env = append(os.Environ(), "HGPLAIN=1")
	var errb bytes.Buffer
	cmd.Stderr = &errb
	out, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("%s could not be run: %w", name, err)
	}
	rerr := read(out)
	io.Copy(io.Discard, out)
	if err := cmd.Wait(); err != nil {
		first := ""
		if len(args) > 0 {
			first = " " + args[0]
		}
		return errors.New(name + first + ": " + strings.TrimSpace(errb.String()))
	}
	return rerr
}

// parseHgStatus reads 'hg status -0': entries that end in a NUL byte, each a
// letter, a space and a path. It returns the modified and the added files,
// which are what a commit records anew.
func parseHgStatus(out []byte) ([]string, error) {
	var paths []string
	for _, e := range bytes.Split(out, []byte{0}) {
		if len(e) == 0 {
			continue
		}
		if len(e) < 3 || e[1] != ' ' {
			return nil, fmt.Errorf("hg status printed an entry in a form this version does not know: %q", e)
		}
		if e[0] == 'M' || e[0] == 'A' {
			paths = append(paths, string(e[2:]))
		}
	}
	return paths, nil
}

// parseSvnStatus reads 'svn status --xml' and returns the paths that are
// added, modified or replaced: what a commit records anew. A folder among
// them is sorted out later, by looking at it.
func parseSvnStatus(doc []byte) ([]string, error) {
	var paths []string
	dec := xml.NewDecoder(bytes.NewReader(doc))
	path := ""
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return paths, nil
		}
		if err != nil {
			return nil, fmt.Errorf("svn status printed something that is not the XML it promised: %w", err)
		}
		el, ok := tok.(xml.StartElement)
		if !ok {
			continue
		}
		switch el.Name.Local {
		case "entry":
			path = ""
			for _, a := range el.Attr {
				if a.Name.Local == "path" {
					path = a.Value
				}
			}
		case "wc-status":
			for _, a := range el.Attr {
				if a.Name.Local == "item" && (a.Value == "added" || a.Value == "modified" || a.Value == "replaced") && path != "" {
					paths = append(paths, path)
				}
			}
		}
	}
}

// changed scans the files that the next commit of this working copy would
// record, whichever system it is under, and returns a line that says what
// it looked at.
//
// For git that is what is staged, as --staged reads it, and the files that
// are changed and not staged, as they are on disk: 'git commit -a' records
// those. Mercurial and Subversion have no stage: a commit records the
// modified and the added files as they are on disk.
func (s *scanner) changed(dir string, ig ignoreList) (string, error) {
	kind, root := findVCS(dir)
	switch kind {
	case "":
		return "", errors.New("this folder is not under git, Mercurial or Subversion (no .git, .hg or .svn here or above). To check files by name: claimtag scan FILE; a whole folder: claimtag scan --project")
	case "git":
		if err := s.staged(dir, ig); err != nil {
			return "", err
		}
		staged := s.files
		top, err := git(dir, 1<<16, "rev-parse", "--show-toplevel")
		if err != nil {
			return "", err
		}
		root = strings.TrimRight(string(top), "\r\n")
		list, err := git(root, 64<<20, "diff", "--name-only", "--no-renames", "--diff-filter=ACMRT", "-z")
		if err != nil {
			return "", err
		}
		onDisk, err := s.onDisk(root, strings.Split(strings.TrimRight(string(list), "\x00"), "\x00"), append(ig, readIgnore(root, nil)...))
		if err != nil {
			return "", err
		}
		more, _ := git(root, 64<<20, "ls-files", "--others", "--exclude-standard", "-z")
		line := fmt.Sprintf("git, %s: %d staged file(s) as staged, %d changed and not staged as on disk.", root, staged, onDisk)
		if n := bytes.Count(more, []byte{0}); n > 0 {
			line += fmt.Sprintf(" %d file(s) that git does not track yet were not looked at.", n)
		}
		return line, nil
	case "hg":
		out, err := tool(root, 64<<20, "hg", "status", "--modified", "--added", "-0")
		if err != nil {
			return "", err
		}
		paths, err := parseHgStatus(out)
		if err != nil {
			return "", err
		}
		n, err := s.onDisk(root, paths, append(ig, readIgnore(root, nil)...))
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Mercurial, %s: %d modified or added file(s). Files it does not track were not looked at.", root, n), nil
	}
	out, err := tool(root, 64<<20, "svn", "status", "--xml", "--non-interactive")
	if err != nil {
		return "", err
	}
	paths, err := parseSvnStatus(out)
	if err != nil {
		return "", err
	}
	n, err := s.onDisk(root, paths, append(ig, readIgnore(root, nil)...))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Subversion, %s: %d added, modified or replaced file(s). Files it does not track were not looked at.", root, n), nil
}

// onDisk scans files of a working copy as they are on disk. Each path is
// below root. It returns how many were looked at: a folder and a link are
// none.
func (s *scanner) onDisk(root string, paths []string, ig ignoreList) (int, error) {
	n := 0
	for _, rel := range paths {
		if rel == "" {
			continue
		}
		p := filepath.Join(root, filepath.FromSlash(rel))
		info, err := os.Lstat(p)
		if err != nil {
			s.skipped = append(s.skipped, rel+": "+err.Error())
			continue
		}
		if !info.Mode().IsRegular() {
			continue
		}
		rel = filepath.ToSlash(rel)
		depth := full
		if ig.match(rel) {
			s.ignored = append(s.ignored, rel)
			depth = knownOnly
		}
		if err := s.file(p, rel, aiToolFiles[rel], depth); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// ---- a commit of Mercurial, seen from its hook ----

// hgCommit scans what a commit of Mercurial records: the content of every
// file it adds or changes, and its message. node names the commit. It is
// made for the pretxncommit hook, which runs when the commit exists and can
// still be taken back: only there is it certain what a commit holds, also
// one of chosen files or chosen lines.
func (s *scanner) hgCommit(dir, node string, ig ignoreList) error {
	for _, c := range node {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return errors.New("the commit that Mercurial named is not an id of hexadecimal digits")
		}
	}
	if node == "" {
		return errors.New("--hg-commit is for Mercurial's pretxncommit hook, which names the commit in HG_NODE. HG_NODE is not set")
	}
	top, err := tool(dir, 1<<16, "hg", "root")
	if err != nil {
		return err
	}
	root := strings.TrimRight(string(top), "\r\n")
	ig = append(ig, readIgnore(root, nil)...)
	msg, err := tool(root, maxFileSize, "hg", "log", "-r", node, "--template", "{desc}")
	if err != nil {
		return err
	}
	err = s.text(messageName, msg)
	secmem.Wipe(msg)
	if err != nil {
		return err
	}
	out, err := tool(root, 64<<20, "hg", "status", "--change", node, "--modified", "--added", "-0")
	if err != nil {
		return err
	}
	paths, err := parseHgStatus(out)
	if err != nil {
		return err
	}
	for _, rel := range paths {
		depth := full
		if ig.match(rel) {
			s.ignored = append(s.ignored, rel)
			depth = knownOnly
		}
		files, scanned := s.files, len(s.scanned)
		var scanErr error
		hgErr := toolStream(root, func(r io.Reader) error {
			scanErr = s.content(rel, aiToolFiles[rel], r, depth)
			return nil
		}, "hg", "cat", "-r", node, "--", rel)
		if scanErr != nil {
			return scanErr
		}
		if hgErr != nil {
			// What was read is not known to be all of the file.
			s.files, s.scanned = files, s.scanned[:scanned]
			s.skipped = append(s.skipped, rel+": "+hgErr.Error())
		}
	}
	return nil
}
