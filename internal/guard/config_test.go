package guard

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	c, err := Parse(`
# what an AI tool's programs may not open
mode observe
owner ada
agent MyAgent
rescan 30
~/.aws/credentials
/srv/keys/*.pem
!~/.ssh/*.pub
`)
	if err != nil {
		t.Fatal(err)
	}
	if !c.Observe || c.Rescan != 30*time.Second || c.Agents["myagent"] != "MyAgent" || strings.Join(c.Owners, ",") != "ada" {
		t.Errorf("settings read as %+v", c)
	}
	for text, want := range map[string]string{
		"":                     "no path is listed",
		"mode strict\n/x":      "must be enforce or observe",
		"relative/path":        "is not understood",
		"!relative":            "not a full path",
		"/a/**/b":              "** is not known",
		"/a/[b":                "not a valid pattern",
		"owner two names\n/x":  "one user name",
		"agent /usr/bin/x\n/x": "without its folder",
		"rescan 0\n/x":         "from 1 to 3600",
		"/x\nprotect /y":       "line 2",
		"~other/.ssh":          "not a full path",
	} {
		if _, err := Parse(text); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want an error with %q", text, err, want)
		}
	}
}

func TestResolve(t *testing.T) {
	needsLinuxPaths(t)
	home := func(name string) (string, error) {
		if name == "ada" || name == "bob" {
			return "/home/" + name, nil
		}
		return "", errors.New("no such user")
	}
	parse := func(text string) *Config {
		c, err := Parse(text)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	c := parse("owner ada\nowner bob\n~/.aws\n/etc/keys/\n!~/.aws/config")
	if err := c.Resolve(home, ""); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(c.Include, " "); got != "/home/ada/.aws /home/bob/.aws /etc/keys" {
		t.Errorf("include: %s", got)
	}
	if got := strings.Join(c.Exclude, " "); got != "/home/ada/.aws/config /home/bob/.aws/config" {
		t.Errorf("exclude: %s", got)
	}

	// The owner of the packaged vault is used when the settings name none.
	file := filepath.Join(t.TempDir(), "owner")
	os.WriteFile(file, []byte("# the owner\n\n  ada  \n"), 0o600)
	c = parse("~/.ssh/id_*")
	if err := c.Resolve(home, file); err != nil || strings.Join(c.Include, " ") != "/home/ada/.ssh/id_*" {
		t.Errorf("owner from the file: %v, %v", c.Include, err)
	}

	for text, want := range map[string]string{
		"~/.ssh":               "no owner is named",
		"owner eve\n~/.ssh":    "not a user",
		"owner ada\n~":         "whole home folder",
		"owner ada\n~/":        "whole home folder",
		"/":                    "the whole machine",
		"owner ada\n/home/ada": "whole home folder",
	} {
		if err := parse(text).Resolve(home, ""); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: got %v, want an error with %q", text, err, want)
		}
	}
	// Without ~ no owner is needed.
	if err := parse("/srv/keys").Resolve(home, ""); err != nil {
		t.Error(err)
	}
}

func TestProtects(t *testing.T) {
	needsLinuxPaths(t)
	c := &Config{Include: []string{"/h/.ssh/id_*", "/h/.aws", "/h/.netrc", "/p/*/.env"}, Exclude: []string{"/h/.ssh/*.pub", "/h/.aws/cli"}}
	for path, want := range map[string]bool{
		"/h/.ssh/id_ed25519":       true,
		"/h/.ssh/id_ed25519.pub":   false,
		"/h/.ssh/known_hosts":      false,
		"/h/.ssh":                  false,
		"/h/.aws":                  true,
		"/h/.aws/credentials":      true,
		"/h/.aws/sso/cache/a.json": true,
		"/h/.aws/cli/history":      false,
		"/h/.awsx":                 false,
		"/h/.netrc":                true,
		"/h/.netrc.bak":            false,
		"/p/shop/.env":             true,
		"/p/shop/sub/.env":         false,
		"/p/.env":                  false,
		"/":                        false,
	} {
		if got := c.Protects(path); got != want {
			t.Errorf("%s: protected %v, want %v", path, got, want)
		}
	}
}

func TestTargets(t *testing.T) {
	needsLinuxPaths(t)
	root := t.TempDir()
	root, _ = filepath.EvalSymlinks(root)
	file := func(rel string) {
		p := filepath.Join(root, rel)
		os.MkdirAll(filepath.Dir(p), 0o700)
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range []string{"keys/id_a", "keys/id_a.pub", "keys/known_hosts", "cloud/creds", "cloud/sub/deep/token", "cloud/skip/x", "other/file"} {
		file(f)
	}
	os.Symlink("/", filepath.Join(root, "cloud/everything"))                    // a link to a folder: not followed
	os.Symlink("../keys/known_hosts", filepath.Join(root, "cloud/alias"))       // a link to a file: that file
	os.Symlink(filepath.Join(root, "cloud"), filepath.Join(root, "cloud-link")) // named in the settings: followed
	c := &Config{
		Include: []string{root + "/keys/id_*", root + "/cloud", root + "/.netrc", root + "/cloud-link", root + "/nowhere/*/x"},
		Exclude: []string{root + "/keys/*.pub", root + "/cloud/skip"},
	}
	got := c.Targets(1000)
	rel := func(list []Place) string {
		var out []string
		for _, p := range list {
			r, _ := filepath.Rel(root, p.Path)
			out = append(out, r)
		}
		sort.Strings(out)
		return strings.Join(out, " ")
	}
	if want := "cloud/alias cloud/creds cloud/sub/deep/token keys/id_a"; rel(got.Files) != want {
		t.Errorf("files:\n got  %s\n want %s", rel(got.Files), want)
	}
	// "." is the folder that holds .netrc, cloud and cloud-link: a file
	// that appears there is asked about at once.
	if want := ". cloud cloud/sub cloud/sub/deep keys"; rel(got.Dirs) != want {
		t.Errorf("folders:\n got  %s\n want %s", rel(got.Dirs), want)
	}
	if got.Cut {
		t.Error("cut without need")
	}
	if few := c.Targets(3); !few.Cut || len(few.Files)+len(few.Dirs) != 3 {
		t.Errorf("with a limit of 3: %+v", few)
	}

	// A folder comes before what is in it: whoever marks it when it is
	// visited misses no file that is made later.
	seen := map[string]bool{}
	c.Each(func(p Place, dir bool) bool {
		if up := filepath.Dir(p.Path); strings.HasPrefix(up, root+"/cloud") && !seen[up] {
			t.Errorf("%s was visited before its folder", p.Path)
		}
		seen[p.Path] = seen[p.Path] || dir
		return true
	})

	// Reached through a link only: the place is where the files are, and
	// the name is the one the settings use. What the settings take out is
	// written for that name.
	linked := &Config{Include: []string{root + "/cloud-link"}, Exclude: []string{root + "/cloud-link/skip"}}
	as := map[string]string{}
	for _, p := range append(linked.Targets(1000).Files, linked.Targets(1000).Dirs...) {
		r, _ := filepath.Rel(root, p.Path)
		as[r], _ = filepath.Rel(root, p.As)
	}
	for path, want := range map[string]string{"cloud": "cloud-link", "cloud/creds": "cloud-link/creds", "cloud/sub/deep/token": "cloud-link/sub/deep/token"} {
		if as[path] != want {
			t.Errorf("%s is known to the settings as %q, want %q", path, as[path], want)
		}
	}
	if _, listed := as["cloud/skip/x"]; listed {
		t.Error("a folder that the settings take out, under the linked name, was listed")
	}
	if !linked.Protects(root+"/cloud-link/sub/new") || linked.Protects(root+"/cloud/sub/new") {
		t.Error("the settings cover the linked name, not the place")
	}
}

func TestOnTheWay(t *testing.T) {
	needsLinuxPaths(t)
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "home/ada/.config"), 0o700)
	os.MkdirAll(filepath.Join(root, "home/ada/.aws"), 0o700)
	c := &Config{Include: []string{
		root + "/home/ada/.aws/credentials",     // its folder is there: nothing to wait for
		root + "/home/ada/.config/gh/hosts.yml", // gh is not there yet
		root + "/home/*/.kube/cache/tokens",     // neither .kube nor cache
		root + "/srv/secrets/key",               // not even /srv
	}}
	got := c.OnTheWay()
	sort.Strings(got)
	want := []string{root, root + "/home/ada", root + "/home/ada/.config"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Errorf("folders on the way:\n got  %v\n want %v", got, want)
	}
	for path, want := range map[string]bool{
		root + "/home/ada/.config/gh":   true,
		root + "/home/ada/.kube":        true,
		root + "/home/bob/.kube/cache":  true,
		root + "/srv":                   true,
		root + "/home/ada/.config/else": false,
		root + "/home/ada/.aws/sub":     false,
	} {
		if got := c.LeadsTo(path); got != want {
			t.Errorf("%s leads to something listed: %v, want %v", path, got, want)
		}
	}
}

type lines struct {
	mu  sync.Mutex
	all []Entry
}

func (l *lines) Append(line []byte) error {
	var e Entry
	if err := json.Unmarshal(line, &e); err != nil {
		return err
	}
	l.mu.Lock()
	l.all = append(l.all, e)
	l.mu.Unlock()
	return nil
}

func (l *lines) get() []Entry {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]Entry(nil), l.all...)
}

func TestRecorderCountsRepeats(t *testing.T) {
	out := &lines{}
	r := newRecorder(out, 150*time.Millisecond, 8192)
	open := Entry{Event: "open", Path: "/k/id", PID: 7, Result: Denied, Program: "/bin/cat"}
	for i := 0; i < 50; i++ {
		r.add(open)
	}
	r.add(Entry{Event: "open", Path: "/k/id", PID: 8, Result: Denied}) // another process: its own line
	r.add(Entry{Event: "read", Path: "/k/id", PID: 7, Result: Denied}) // another kind: its own line
	time.Sleep(400 * time.Millisecond)                                 // the window passes: the count is written
	r.add(open)                                                        // and the same attempt is a new line again
	r.close()
	got := out.get()
	var first, counted, again int
	for _, e := range got {
		switch {
		case e.PID == 7 && e.Event == "open" && e.More == 0:
			first++
		case e.PID == 7 && e.Event == "open" && e.More == 49:
			counted++
			if e.Program != "/bin/cat" || e.Result != Denied {
				t.Errorf("the counting line lost its details: %+v", e)
			}
		}
		if e.PID == 8 || e.Event == "read" {
			again++
		}
	}
	if first != 2 || counted != 1 || again != 2 || len(got) != 5 {
		t.Errorf("50 repeats, two others and one later repeat were written as %d lines: %+v", len(got), got)
	}
}

type slow struct{ lines }

func (s *slow) Append(line []byte) error {
	time.Sleep(time.Millisecond)
	return s.lines.Append(line)
}

func TestRecorderNeverWaits(t *testing.T) {
	out := &slow{}
	r := newRecorder(out, 50*time.Millisecond, 200)
	start := time.Now()
	for i := 0; i < 20000; i++ {
		r.add(Entry{Event: "open", Path: "/k/id", PID: i, Result: Allowed}) // each one a line of its own
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Errorf("adding 20000 entries to a slow log took %v: the answer to the kernel would have waited", took)
	}
	r.close()
	lost := 0
	for _, e := range out.get() {
		if e.Event == "note" {
			lost += e.More
		}
	}
	if written := len(out.get()); lost == 0 || written+lost < 20000 {
		t.Errorf("%d lines written and %d counted as lost, of 20000", written, lost)
	}
}

// With no owner line, ~ stands for the home of the owner in the vault's
// owner file. A file that names two owners is refused, not guessed from.
func TestResolveReadsTheOwnerFile(t *testing.T) {
	needsLinuxPaths(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "owner")
	home := func(user string) (string, error) { return "/home/" + user, nil }
	parse := func() *Config {
		t.Helper()
		c, err := Parse("~/.aws/credentials\n")
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	os.WriteFile(file, []byte("# the owner\nada\n"), 0o644)
	c := parse()
	if err := c.Resolve(home, file); err != nil || strings.Join(c.Owners, ",") != "ada" {
		t.Fatalf("one name: %v, owners %v", err, c.Owners)
	}
	os.WriteFile(file, []byte("ada\ngrace\n"), 0o644)
	if err := parse().Resolve(home, file); err == nil || !strings.Contains(err.Error(), "names 2 owners") {
		t.Errorf("two names: %v; want a refusal", err)
	}
	if err := parse().Resolve(home, filepath.Join(dir, "missing")); err == nil || !strings.Contains(err.Error(), "no owner is named") {
		t.Errorf("no file: %v", err)
	}
}

// The guard runs on Linux only, and its settings name paths that begin with
// "/". On Windows that is not a full path and the folders in it are divided
// by another sign, so a test of such settings has nothing to say there.
func needsLinuxPaths(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the guard's settings name Linux paths, and the guard runs on Linux only")
	}
}
