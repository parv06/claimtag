package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// The shape of a token. It opens nothing.
var fakeToken = "ghp_" + strings.Repeat("FAKEEXAMPLE", 3) + "0000"

func TestMessageText(t *testing.T) {
	plain := "Fix the login\n\nIt failed on Mondays.\n"
	if got := string(messageText([]byte(plain))); got != plain {
		t.Errorf("a plain message was changed: %q", got)
	}
	// 'git commit -v' shows the changes below a line that is not recorded,
	// under whatever character the repository uses for comments.
	for _, char := range []string{"#", ";", "%"} {
		verbose := plain + char + " " + scissors + "\n" + char + " Do not modify or remove the line above.\ndiff --git a/x b/x\n+token=" + fakeToken + "\n"
		if got := string(messageText([]byte(verbose))); got != plain {
			t.Errorf("with %q as the comment character the message is %q", char, got)
		}
	}
	// The same words inside a line of the message are part of the message.
	inside := "see the line that says " + scissors + " in the editor\n"
	if got := string(messageText([]byte(inside))); got != inside {
		t.Errorf("a line that only mentions the scissors was cut: %q", got)
	}
	if got := string(messageText(nil)); got != "" {
		t.Errorf("an empty message: %q", got)
	}
}

func TestParsePushLines(t *testing.T) {
	a, b, zero := strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("0", 40)
	in := "refs/heads/main " + a + " refs/heads/main " + b + "\n" +
		"refs/heads/new " + a + " refs/heads/new " + zero + "\r\n" +
		"\n" +
		"(delete) " + zero + " refs/heads/old " + b + "\n"
	got, err := parsePushLines(strings.NewReader(in))
	want := []pushLine{
		{"refs/heads/main", a, "refs/heads/main", b},
		{"refs/heads/new", a, "refs/heads/new", zero},
		{"(delete)", zero, "refs/heads/old", b},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%v\n%+v", err, got)
	}
	if !zeroID(zero) || zeroID(a) || !zeroID(strings.Repeat("0", 64)) {
		t.Error("zeroID")
	}
	// A repository that names its objects with SHA-256 has longer ids.
	long := strings.Repeat("c", 64)
	if got, err := parsePushLines(strings.NewReader("refs/heads/m " + long + " refs/heads/m " + strings.Repeat("0", 64) + "\n")); err != nil || len(got) != 1 {
		t.Errorf("ids of 64 digits: %v", err)
	}
	for _, bad := range []string{"refs/heads/main " + a + "\n", "x y z w\n", "refs/heads/main " + a + " refs/heads/main " + b + " more\n", "refs/heads/m " + strings.ToUpper(a) + " refs/heads/m " + b + "\n"} {
		if _, err := parsePushLines(strings.NewReader(bad)); err == nil {
			t.Errorf("a line that is not what git writes was taken: %q", bad)
		}
	}
	if got, err := parsePushLines(strings.NewReader("")); err != nil || len(got) != 0 {
		t.Errorf("no lines: %v, %v", got, err)
	}
}

func TestParseHgStatus(t *testing.T) {
	out := "M src/app.py\x00A a new file.txt\x00R gone.txt\x00! missing.txt\x00? stray.txt\x00A caf\u00e9/\u00fc.env\x00"
	got, err := parseHgStatus([]byte(out))
	want := []string{"src/app.py", "a new file.txt", "caf\u00e9/\u00fc.env"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%v\n%q", err, got)
	}
	if got, err := parseHgStatus(nil); err != nil || len(got) != 0 {
		t.Errorf("nothing changed: %v, %v", got, err)
	}
	for _, bad := range []string{"Mx\x00", "M\x00", "abort: no repository found\x00"} {
		if _, err := parseHgStatus([]byte(bad)); err == nil {
			t.Errorf("an entry that is not a status was taken: %q", bad)
		}
	}
}

func TestParseSvnStatus(t *testing.T) {
	doc := `<?xml version="1.0" encoding="UTF-8"?>
<status>
<target
   path=".">
<entry
   path="trunk/app.py">
<wc-status
   item="modified"
   revision="3"
   props="none">
<commit
   revision="2">
<author>someone</author>
<date>2026-12-01T10:00:00.000000Z</date>
</commit>
</wc-status>
</entry>
<entry
   path="trunk/new &amp; odd.txt">
<wc-status
   props="none"
   item="added"
   revision="-1">
</wc-status>
</entry>
<entry
   path="trunk/newdir">
<wc-status
   props="none"
   item="added"
   revision="-1">
</wc-status>
</entry>
<entry
   path="stray.txt">
<wc-status
   props="none"
   item="unversioned">
</wc-status>
</entry>
<entry
   path="trunk/gone.txt">
<wc-status
   props="none"
   item="deleted"
   revision="3">
</wc-status>
</entry>
<entry
   path="trunk/onlyprops.txt">
<wc-status
   props="modified"
   item="normal"
   revision="3">
</wc-status>
</entry>
</target>
<changelist
   name="mine">
<entry
   path="trunk/swapped.txt">
<wc-status
   props="none"
   item="replaced"
   revision="3">
</wc-status>
</entry>
</changelist>
</status>
`
	got, err := parseSvnStatus([]byte(doc))
	want := []string{"trunk/app.py", "trunk/new & odd.txt", "trunk/newdir", "trunk/swapped.txt"}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("%v\n%q", err, got)
	}
	if _, err := parseSvnStatus([]byte("svn: E155007: '/x' is not a working copy\n<status")); err == nil {
		t.Error("output that is not XML was taken")
	}
}

func TestFindVCS(t *testing.T) {
	top := t.TempDir()
	mk := func(parts ...string) string {
		p := filepath.Join(append([]string{top}, parts...)...)
		if err := os.MkdirAll(p, 0o755); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if kind, _ := findVCS(mk("plain", "deep")); kind != "" && !strings.HasPrefix(top, "/home") {
		// A temporary folder inside somebody's repository would be found:
		// only a folder under none is asserted.
		t.Logf("the temporary folder is itself under %s", kind)
	}
	mk("g", ".git")
	deep := mk("g", "a", "b")
	if kind, root := findVCS(deep); kind != "git" || root != filepath.Join(top, "g") {
		t.Errorf("git from below: %q %q", kind, root)
	}
	// The nearest one wins: a Mercurial copy inside a git repository.
	mk("g", "a", "h", ".hg")
	if kind, root := findVCS(mk("g", "a", "h", "x")); kind != "hg" || root != filepath.Join(top, "g", "a", "h") {
		t.Errorf("the nearer Mercurial copy: %q %q", kind, root)
	}
	mk("s", ".svn")
	if kind, root := findVCS(mk("s", "trunk")); kind != "svn" || root != filepath.Join(top, "s") {
		t.Errorf("Subversion: %q %q", kind, root)
	}
	// A second working tree of git has a file named .git, not a folder.
	wt := mk("w")
	os.WriteFile(filepath.Join(wt, ".git"), []byte("gitdir: /elsewhere\n"), 0o644)
	if kind, root := findVCS(wt); kind != "git" || root != wt {
		t.Errorf("a .git file: %q %q", kind, root)
	}
	// A file named .hg is nothing.
	odd := mk("o")
	os.WriteFile(filepath.Join(odd, ".hg"), []byte("x"), 0o644)
	if kind, root := findVCS(odd); kind == "hg" && root == odd {
		t.Error("a file named .hg was taken for a Mercurial copy")
	}
}

// testRepo makes a git repository that reads no settings but its own.
func testRepo(t *testing.T) (dir string, run func(args ...string) string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	dir = t.TempDir()
	for _, kv := range [][2]string{{"GIT_CONFIG_NOSYSTEM", "1"}, {"GIT_CONFIG_GLOBAL", os.DevNull},
		{"GIT_AUTHOR_NAME", "Test"}, {"GIT_AUTHOR_EMAIL", "test@example.invalid"},
		{"GIT_COMMITTER_NAME", "Test"}, {"GIT_COMMITTER_EMAIL", "test@example.invalid"}} {
		t.Setenv(kv[0], kv[1])
	}
	run = func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	run("init", "-q", "-b", "main")
	return dir, run
}

func write(t *testing.T, dir, rel, content string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func has(s *scanner, path, kind string, line int, commit string) bool {
	for _, f := range s.findings {
		if f.Path == path && f.Kind == kind && (line == 0 || f.Line == line) && (commit == "" || f.Commit == commit) {
			return true
		}
	}
	return false
}

// A scan of commits reads what the commits themselves hold: a key that was
// committed and taken out again in the next commit is still on its way out
// with a push, and so is one in a message.
func TestScanOfCommits(t *testing.T) {
	dir, git := testRepo(t)
	write(t, dir, "README.md", "hello\n")
	git("add", ".")
	git("commit", "-q", "-m", "first")
	first := git("rev-parse", "HEAD")

	write(t, dir, "deploy/run.sh", "#!/bin/sh\nTOKEN="+fakeToken+"\n")
	git("add", ".")
	git("commit", "-q", "-m", "add the script")
	withKey := git("rev-parse", "HEAD")
	write(t, dir, "deploy/run.sh", "#!/bin/sh\nTOKEN=$TOKEN\n")
	git("add", ".")
	git("commit", "-q", "-m", "take the key out again\n\nit was "+fakeToken+"\n")
	inMessage := git("rev-parse", "HEAD")

	// The working copy is clean now. The commits are not.
	s := &scanner{vault: "absent", names: map[string]string{}}
	if err := s.commits(dir, []string{first + "..HEAD"}, nil, true); err != nil {
		t.Fatal(err)
	}
	if len(s.findings) != 2 || !has(s, "deploy/run.sh", "key-shape", 2, withKey[:10]) || !has(s, messageName, "key-shape", 3, inMessage[:10]) {
		t.Fatalf("findings: %+v", s.findings)
	}
	if s.commitCount != 2 || s.files != 2 || s.stopped != "" || len(s.skipped) != 0 {
		t.Errorf("%d commits, %d versions of files, stopped %q, skipped %v", s.commitCount, s.files, s.stopped, s.skipped)
	}
	// A report for people names the commit beside the file.
	if got := s.findings[0].place(); !strings.Contains(got, "(commit ") {
		t.Errorf("place: %q", got)
	}

	// Commits the other side already has are not read again.
	s = &scanner{vault: "absent", names: map[string]string{}}
	if err := s.commits(dir, []string{"HEAD", "--not", inMessage}, nil, true); err != nil || len(s.findings) != 0 || s.commitCount != 0 {
		t.Errorf("nothing new: %v, %+v", err, s.findings)
	}
	// The allow word and the ignore file hold for commits as for files.
	write(t, dir, ".claimtagignore", "deploy/\n")
	s = &scanner{vault: "absent", names: map[string]string{}}
	if err := s.commits(dir, []string{first + ".." + withKey}, nil, true); err != nil || len(s.findings) != 0 || len(s.ignored) != 1 {
		t.Errorf("with the folder set aside: %v, %+v, ignored %v", err, s.findings, s.ignored)
	}
	os.Remove(filepath.Join(dir, ".claimtagignore"))
	// A name git does not know is an error, not a clean scan.
	s = &scanner{vault: "absent", names: map[string]string{}}
	if err := s.commits(dir, []string{"no-such-branch"}, nil, true); err == nil {
		t.Error("a revision that does not exist gave a clean scan")
	}
}

// The message of an annotated tag is published with it.
func TestScanOfATagMessage(t *testing.T) {
	dir, git := testRepo(t)
	write(t, dir, "README.md", "hello\n")
	git("add", ".")
	git("commit", "-q", "-m", "first")
	git("tag", "-a", "v1", "-m", "release\n\nsigned with "+fakeToken)
	s := &scanner{vault: "absent", names: map[string]string{}}
	if err := s.commits(dir, []string{"v1"}, nil, true); err != nil {
		t.Fatal(err)
	}
	if len(s.findings) != 1 || s.findings[0].Path != "(tag message)" || s.findings[0].Kind != "key-shape" {
		t.Errorf("findings: %+v", s.findings)
	}
}

// What git hands a pre-push hook is turned into the commits that the other
// side does not have yet.
func TestPushedRevs(t *testing.T) {
	dir, git := testRepo(t)
	zero := strings.Repeat("0", 40)
	write(t, dir, "a.txt", "a\n")
	git("add", ".")
	git("commit", "-q", "-m", "one")
	one := git("rev-parse", "HEAD")
	write(t, dir, "b.txt", "b\n")
	git("add", ".")
	git("commit", "-q", "-m", "two")
	two := git("rev-parse", "HEAD")
	unknown := strings.Repeat("d", 40)

	// Nothing is sent: the push deletes a name, or has no lines.
	if revs := pushedRevs(dir, "origin", []pushLine{{"(delete)", zero, "refs/heads/old", one}}); revs != nil {
		t.Errorf("a push that only deletes: %v", revs)
	}
	if revs := pushedRevs(dir, "origin", nil); revs != nil {
		t.Errorf("a push of nothing: %v", revs)
	}
	// An update: what the other side has is taken off.
	if revs := pushedRevs(dir, "origin", []pushLine{{"refs/heads/main", two, "refs/heads/main", one}}); !reflect.DeepEqual(revs, []string{two, "--not", one}) {
		t.Errorf("an update: %v", revs)
	}
	// What the other side has is not known here (somebody else pushed), and
	// the remote has no name here: everything the name leads to is checked.
	if revs := pushedRevs(dir, "https://example.invalid/x.git", []pushLine{{"refs/heads/main", two, "refs/heads/main", unknown}}); !reflect.DeepEqual(revs, []string{two}) {
		t.Errorf("an unknown commit on the other side: %v", revs)
	}
	// A new branch on a remote with a name: what this copy remembers of
	// that remote's branches is taken off.
	git("remote", "add", "origin", "https://example.invalid/x.git")
	git("update-ref", "refs/remotes/origin/main", one)
	revs := pushedRevs(dir, "origin", []pushLine{{"refs/heads/topic", two, "refs/heads/topic", zero}})
	if !reflect.DeepEqual(revs, []string{two, "--not", "--remotes=origin"}) {
		t.Fatalf("a new branch: %v", revs)
	}
	s := &scanner{vault: "absent", names: map[string]string{}}
	if err := s.commits(dir, revs, nil, true); err != nil || s.commitCount != 1 || s.files != 1 {
		t.Errorf("the new branch brings one commit with one file: %v, %d, %d", err, s.commitCount, s.files)
	}
	// A name that could be taken for an option or a pattern is not used.
	for _, odd := range []string{"-x", "ori*", ""} {
		if revs := pushedRevs(dir, odd, []pushLine{{"refs/heads/topic", two, "refs/heads/topic", zero}}); !reflect.DeepEqual(revs, []string{two}) {
			t.Errorf("remote %q: %v", odd, revs)
		}
	}
}

// The check of a push stops by itself after a set amount and says so: it
// does not go on for an hour, and it does not call the rest clean.
func TestScanOfCommitsStopsAtItsLimit(t *testing.T) {
	defer func(files int, bytes int64) { maxPushFiles, maxPushBytes = files, bytes }(maxPushFiles, maxPushBytes)
	if maxPushFiles < 1000 || maxPushBytes < 100<<20 {
		t.Errorf("the limits are %d versions and %d bytes: a push of ordinary size would not be checked in full", maxPushFiles, maxPushBytes)
	}
	dir, git := testRepo(t)
	for i := 0; i < 40; i++ {
		// Each file has its own content, so each is its own object.
		write(t, dir, filepath.Join("d"+strconv.Itoa(i%7), "f"+strconv.Itoa(i)+".txt"), "file "+strconv.Itoa(i)+strings.Repeat(".", 1000)+"\n")
	}
	git("add", ".")
	git("commit", "-q", "-m", "many files")
	scan := func(limited bool) *scanner {
		s := &scanner{vault: "absent", names: map[string]string{}}
		if err := s.commits(dir, []string{"HEAD"}, nil, limited); err != nil {
			t.Fatal(err)
		}
		return s
	}
	// By the number of versions.
	maxPushFiles = 25
	if s := scan(true); s.stopped == "" || s.files != 25 || !strings.Contains(s.stopped, "CLAIMTAG_NO_SCAN_LIMIT") {
		t.Errorf("stopped %q after %d versions", s.stopped, s.files)
	}
	// By their size: each has a little over 1000 bytes.
	maxPushFiles, maxPushBytes = 1000, 10500
	if s := scan(true); s.stopped == "" || s.files != 10 {
		t.Errorf("stopped %q after %d versions", s.stopped, s.files)
	}
	// Told to go on, it reads all of them.
	if s := scan(false); s.stopped != "" || s.files != 40 {
		t.Errorf("without the limit: stopped %q after %d versions", s.stopped, s.files)
	}
}

// The changed files of a git working copy: the staged ones as staged, and
// the ones that are changed and not staged as they are on disk.
func TestChangedFilesOfGit(t *testing.T) {
	dir, git := testRepo(t)
	write(t, dir, "tracked.txt", "one\n")
	write(t, dir, "other.txt", "one\n")
	git("add", ".")
	git("commit", "-q", "-m", "first")

	write(t, dir, "tracked.txt", "token="+fakeToken+"\n") // changed, not staged
	write(t, dir, "staged.txt", "token="+fakeToken+"\n")
	git("add", "staged.txt")
	write(t, dir, "staged.txt", "clean again on disk\n") // the staged version still holds it
	write(t, dir, "stray.txt", "token="+fakeToken+"\n")  // not tracked: no commit records it

	s := &scanner{vault: "absent", names: map[string]string{}}
	line, err := s.changed(dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !has(s, "tracked.txt", "key-shape", 1, "") || !has(s, "staged.txt", "key-shape", 1, "") || has(s, "stray.txt", "key-shape", 0, "") {
		t.Errorf("findings: %+v", s.findings)
	}
	for _, want := range []string{"git, ", "1 staged file(s)", "1 file(s) that git does not track yet"} {
		if !strings.Contains(line, want) {
			t.Errorf("the line that says what was looked at lacks %q: %s", want, line)
		}
	}
	// From a folder below the top it is the same working copy.
	sub := filepath.Join(dir, "sub")
	os.Mkdir(sub, 0o755)
	s = &scanner{vault: "absent", names: map[string]string{}}
	if _, err := s.changed(sub, nil); err != nil || !has(s, "tracked.txt", "key-shape", 1, "") {
		t.Errorf("from a folder below: %v, %+v", err, s.findings)
	}
}

// Under no version control the command says so. Under one whose program is
// missing it says which program.
func TestChangedFilesWithoutTheProgram(t *testing.T) {
	top := t.TempDir()
	if kind, _ := findVCS(top); kind != "" {
		t.Skip("the temporary folder is inside a working copy")
	}
	s := &scanner{vault: "absent", names: map[string]string{}}
	if _, err := s.changed(top, nil); err == nil || !strings.Contains(err.Error(), "not under git, Mercurial or Subversion") {
		t.Errorf("under nothing: %v", err)
	}
	for _, c := range []struct{ mark, program, name string }{{".hg", "hg", "Mercurial"}, {".svn", "svn", "Subversion"}} {
		if _, err := exec.LookPath(c.program); err == nil {
			continue // it is installed: the tests in packaging/test-vcs.sh run it
		}
		dir := filepath.Join(top, c.program)
		os.MkdirAll(filepath.Join(dir, c.mark), 0o755)
		s := &scanner{vault: "absent", names: map[string]string{}}
		_, err := s.changed(dir, nil)
		if err == nil || !strings.Contains(err.Error(), "the "+c.program+" command was not found") || !strings.Contains(err.Error(), c.name) {
			t.Errorf("%s without its program: %v", c.name, err)
		}
	}
}
