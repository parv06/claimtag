package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"golang.org/x/term"

	"claimtag/internal/hook"
)

// "claimtag run --isolated" starts an AI tool in a container that has no
// network. Its one way out is the broker's socket: a gate takes the secrets out
// of what the tool sends to its AI service, and nothing can be sent to anybody
// else. docs/ISOLATION.md says what the container gets and what remains
// possible. packaging/test-isolation.sh tries it with the real tools.

const (
	// usualImage is Debian with git, Python, a C compiler and Node.js.
	usualImage  = "node:22-bookworm"
	insideHome  = "/home/isolated"
	insideShare = "/run/claimtag"
)

// isolation is what the command line says about the container.
type isolation struct {
	image       string
	writableGit bool
	show        bool
}

// A bind is a file or folder of this machine that the container sees.
type bind struct {
	from, to string
	writable bool
}

// text writes a bind as Docker reads it: one line of CSV.
func (b bind) text() string {
	fields := []string{"type=bind", "src=" + b.from, "dst=" + b.to}
	if !b.writable {
		fields = append(fields, "readonly")
	}
	var out bytes.Buffer
	w := csv.NewWriter(&out)
	w.Write(fields)
	w.Flush()
	return strings.TrimSuffix(out.String(), "\n")
}

// A container is what Docker is told.
type container struct {
	image    string
	uid, gid int
	project  string
	binds    []bind
	env      []string
	terminal bool
	line     []string // what is started inside
}

// options are Docker's, each with its value.
func (c container) options() [][]string {
	out := [][]string{{"--rm"}, {"--init"}, {"--interactive"}}
	if c.terminal {
		out = append(out, []string{"--tty"})
	}
	out = append(out,
		[]string{"--network", "none"},
		[]string{"--user", fmt.Sprintf("%d:%d", c.uid, c.gid)}, // the broker answers the owner and nobody else
		[]string{"--cap-drop", "ALL"},
		[]string{"--security-opt", "no-new-privileges"},
		[]string{"--read-only"},
		[]string{"--tmpfs", "/tmp:rw,exec,nosuid,nodev,mode=1777"},
		[]string{"--pids-limit", "4096"},
		[]string{"--log-driver", "none"}, // Docker would keep a copy of all that is printed
		[]string{"--workdir", c.project})
	for _, b := range c.binds {
		out = append(out, []string{"--mount", b.text()})
	}
	for _, e := range c.env {
		out = append(out, []string{"--env", e})
	}
	return out
}

// command is the whole command line.
func (c container) command() []string {
	out := []string{"docker", "run"}
	for _, o := range c.options() {
		out = append(out, o...)
	}
	return append(append(out, c.image), c.line...)
}

// String is the same for a shell, with one option to a line.
func (c container) String() string {
	out := "docker run"
	for _, o := range c.options() {
		out += " \\\n    " + shellWords(o)
	}
	return out + " \\\n    " + shellWords(append([]string{c.image}, c.line...))
}

var plainWord = regexp.MustCompile(`^[A-Za-z0-9_./:=,@+-]+$`)

func shellWords(words []string) string {
	out := make([]string, len(words))
	for i, w := range words {
		if out[i] = w; !plainWord.MatchString(w) {
			out[i] = "'" + strings.ReplaceAll(w, "'", `'\''`) + "'"
		}
	}
	return strings.Join(out, " ")
}

// runIsolated starts a tool in a container. masks are variables that hold the
// masks of keys.
func (w *ways) runIsolated(args, masks []string, opt isolation) error {
	if runtime.GOOS != "linux" {
		return errors.New("--isolated needs Linux: on other systems Docker runs in a virtual machine, which cannot be given a socket of this one. See docs/ISOLATION.md")
	}
	if w.socket == "" {
		return errors.New("the vault's service has no socket for containers: it was started with --broker-socket off")
	}
	project, err := os.Getwd()
	if err != nil {
		return err
	}
	c := container{image: opt.image, uid: os.Getuid(), gid: os.Getgid(), terminal: term.IsTerminal(int(os.Stdin.Fd())) && term.IsTerminal(int(os.Stdout.Fd()))}
	if c.project, err = projectFolder(policy(), project); err != nil {
		return err
	}
	own, err := os.Executable()
	if err != nil {
		return err
	}
	if own, err = filepath.EvalSymlinks(own); err != nil {
		return err
	}
	c.binds = []bind{{from: c.project, to: c.project, writable: true}, {from: filepath.Dir(w.socket), to: insideShare}, {from: own, to: "/usr/local/bin/claimtag"}}
	if !opt.writableGit {
		for _, g := range gitPlaces(c.project) {
			c.binds = append(c.binds, bind{from: g, to: g})
		}
	}
	tool := toolName(args[0])
	line := args
	if c.image == "" {
		path, err := exec.LookPath(args[0])
		if err != nil {
			return err
		}
		if path, err = filepath.EvalSymlinks(path); err != nil {
			return err
		}
		program, start, err := installed(tool, path)
		if err != nil {
			return err
		}
		c.image, c.binds, line = usualImage, append(c.binds, program), append([]string{start}, args[1:]...)
	}
	home, passwd, err := isolatedHome(tool, masks, c.uid, c.gid, opt.show)
	if err != nil {
		return err
	}
	c.binds = append(c.binds, bind{from: home, to: insideHome, writable: true}, bind{from: passwd, to: "/etc/passwd"})
	c.env = []string{"HOME=" + insideHome}
	if tool == "claude" {
		// It would wait for servers that it cannot reach.
		c.env = append(c.env, "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1", "DISABLE_AUTOUPDATER=1")
	}
	for _, name := range []string{"TERM", "COLORTERM", "LANG", "LC_ALL", "TZ"} {
		if v, there := os.LookupEnv(name); there {
			c.env = append(c.env, name+"="+v)
		}
	}
	c.env = append(c.env, masks...)
	c.line = append([]string{"claimtag", "run", "--gate", "--broker-socket", insideShare, "--"}, forContainer(tool, line, home)...)
	if opt.show {
		fmt.Println(c)
		return nil
	}
	docker, err := exec.LookPath("docker")
	if err != nil {
		return errors.New("--isolated needs Docker, and there is no program of that name")
	}
	if len(masks) == 0 {
		fmt.Fprintf(os.Stderr, "claimtag: no --mask was given. The tool in the container has no key of its own, and nobody can sign in there without a network. See docs/ISOLATION.md\n")
	}
	was := selfStarting(c.project)
	return runBehind(docker, c.command(), os.Environ(), func() {
		if now := newerThan(was, selfStarting(c.project)); len(now) > 0 {
			fmt.Fprintf(os.Stderr, "\nclaimtag: these are new or changed, and git, an editor or an AI tool does what they say without asking you:\n  %s\nLook at them before you go on in this folder.\n", strings.Join(now, "\n  "))
		}
	})
}

// forContainer changes a tool's command line where it would not work inside.
// home is the tool's home folder there. What the caller has said stays.
func forContainer(tool string, line []string, home string) []string {
	if tool != "codex" {
		return line
	}
	said := func(options ...string) bool {
		return slices.ContainsFunc(line[1:], func(arg string) bool {
			return slices.ContainsFunc(options, func(o string) bool {
				return arg == o || len(o) > 2 && strings.HasPrefix(strings.TrimPrefix(arg, "-c"), o)
			})
		})
	}
	var more []string
	// Codex starts each command in a sandbox of its own, which a container
	// without rights cannot make. The container is the sandbox here: like
	// Codex's own it lets a command write to the project and has no network.
	if !said("-s", "--sandbox", "--full-auto", "--yolo", "--dangerously-bypass", "sandbox_mode") {
		more = append(more, "-c", `sandbox_mode="danger-full-access"`)
	}
	// With its sandbox off Codex asks for a search that goes out into the web,
	// also where its settings say "cached" (seen with 0.164.0). No gate passes
	// that on for a container, so it would get no answer at all.
	data, _ := os.ReadFile(filepath.Join(home, ".codex", "config.toml"))
	if _, set := tomlStrings(data)["web_search"]; !set && !said("--search", "web_search") {
		more = append(more, "-c", `web_search="disabled"`)
	}
	return append(append([]string{line[0]}, more...), line[1:]...)
}

// projectFolder is the folder the container may write to. It must not be one
// that holds keys, or the home folder with all that is in it.
func projectFolder(p hook.Policy, dir string) (string, error) {
	dir = hook.Real(dir)
	inside := func(path, of string) bool {
		rel, err := filepath.Rel(of, path)
		return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}
	for _, prot := range slices.Concat(p.Protected, p.Logins) {
		if inside(dir, prot) {
			return "", fmt.Errorf("%s is a protected place, and is not given to a tool", prot)
		}
		if inside(prot, dir) {
			return "", fmt.Errorf("this folder holds %s, which is protected. Start the tool in the folder of one project", prot)
		}
	}
	if p.Home != "" && inside(hook.Real(p.Home), dir) {
		return "", errors.New("this folder is the home folder, or holds it. Start the tool in the folder of one project")
	}
	return dir, nil
}

// deepest is how many folders down the project is searched for the places
// below.
const deepest = 5

// eachPlace calls visit for every file and folder of the project down to that
// depth. What packages bring along is left out. visit says whether a folder is
// to be entered.
func eachPlace(project string, visit func(path, name string, dir bool) bool) {
	filepath.WalkDir(project, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil // what cannot be read is not read by the tool either
		}
		rel, _ := filepath.Rel(project, path)
		enter := path == project || visit(path, d.Name(), d.IsDir())
		if d.IsDir() && (!enter || d.Name() == "node_modules" || rel != "." && strings.Count(rel, string(filepath.Separator)) >= deepest-1) {
			return filepath.SkipDir
		}
		return nil
	})
}

// gitPlaces are the repositories of a project, by their .git: a folder, or a
// file in a worktree. Whoever can write there decides what git runs, with the
// owner's rights and outside the container, at the next "git status".
func gitPlaces(project string) (out []string) {
	eachPlace(project, func(path, name string, _ bool) bool {
		if name == ".git" {
			out = append(out, path)
		}
		return name != ".git"
	})
	return out
}

// starters are the names of files and folders that make another program run
// something without asking again: hooks of git, tasks of an editor, hooks and
// servers of an AI tool.
var starters = []string{".git", ".githooks", ".husky", ".vscode", ".idea", ".zed", ".claude", ".mcp.json", ".codex", ".gemini", ".cursor", ".kiro", ".windsurf", ".devcontainer", ".envrc"}

// selfStarting returns a sum for every such file, by its path in the project.
// Of git's own folder only what runs something counts, and not every commit.
func selfStarting(project string) map[string][32]byte {
	sums := map[string][32]byte{}
	put := func(path string, sum [32]byte) {
		rel, _ := filepath.Rel(project, path)
		sums[rel] = sum
	}
	add := func(path string) {
		if data, err := os.ReadFile(path); err == nil {
			put(path, sha256.Sum256(data))
		}
	}
	eachPlace(project, func(path, name string, dir bool) bool {
		switch {
		case !slices.Contains(starters, name):
			return true
		case !dir:
			add(path)
		case name == ".git":
			put(path, [32]byte{})
			add(filepath.Join(path, "config"))
			add(filepath.Join(path, "config.worktree"))
			hooks, _ := filepath.Glob(filepath.Join(path, "hooks", "*"))
			for _, h := range hooks {
				if !strings.HasSuffix(h, ".sample") { // git makes them in every repository, and runs none
					add(h)
				}
			}
		default:
			filepath.WalkDir(path, func(file string, d fs.DirEntry, err error) error {
				switch {
				case err != nil:
				case d.IsDir() && d.Name() == "worktrees": // whole copies of the project
					return filepath.SkipDir
				case d.Type().IsRegular():
					add(file)
				}
				return nil
			})
		}
		return false
	})
	return sums
}

// newerThan names what is in now and was not there before, or was different.
func newerThan(was, now map[string][32]byte) (out []string) {
	for path, sum := range now {
		if before, there := was[path]; !there || before != sum {
			out = append(out, path)
		}
	}
	slices.Sort(out)
	return out
}

// installed says how a tool that is installed on this machine gets into the
// container: what is mounted, and what is started. It knows how the tools
// come that were tried.
func installed(tool, path string) (bind, string, error) {
	inside := "/opt/" + tool
	if at := packageFolder(path); at != "" {
		rel, _ := filepath.Rel(at, path)
		return bind{from: at, to: inside}, inside + "/" + filepath.ToSlash(rel), nil
	}
	head := make([]byte, 4)
	if f, err := os.Open(path); err == nil {
		f.Read(head)
		f.Close()
	}
	if !slices.Contains(triedTools, tool) || string(head) != "\x7fELF" {
		return bind{}, "", fmt.Errorf("claimtag does not know how %s is installed here. Name an image that has it: --image IMAGE", tool)
	}
	return bind{from: path, to: "/usr/local/bin/" + tool}, tool, nil
}

// packageFolder is the folder of the package that a program belongs to, when it
// needs the files beside it: one that npm installed, or Codex as its own
// installer puts it down.
func packageFolder(path string) string {
	const modules = "/node_modules/"
	if i := strings.LastIndex(path, modules); i >= 0 {
		rest := strings.Split(path[i+len(modules):], "/")
		n := 1
		if strings.HasPrefix(rest[0], "@") {
			n = 2
		}
		if len(rest) > n {
			return path[:i] + modules + strings.Join(rest[:n], "/")
		}
	}
	above := filepath.Dir(filepath.Dir(path))
	if _, err := os.Stat(filepath.Join(above, "codex-package.json")); err == nil {
		return above
	}
	return ""
}

// isolatedHome makes the home folder that a tool has in its container, and a
// list of users with the owner in it. Several programs end when their user has
// no name. The folder stays, with the tool's sessions and settings.
func isolatedHome(tool string, masks []string, uid, gid int, only bool) (home, passwd string, err error) {
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		own, err := os.UserHomeDir()
		if err != nil {
			return "", "", err
		}
		base = filepath.Join(own, ".local", "share")
	}
	base = filepath.Join(base, "claimtag-isolated")
	if !plainName.MatchString(tool) {
		tool = "tool"
	}
	home, passwd = filepath.Join(base, tool), filepath.Join(base, "passwd")
	if only {
		return home, passwd, nil
	}
	if err := os.MkdirAll(home, 0o700); err != nil {
		return "", "", err
	}
	if tool == "claude" {
		// At its first start Claude Code asks for a theme and a login, and ends
		// when it cannot reach its service directly (seen with 2.1.358). It
		// also asks whether it may use the key in the variable, by its last 20
		// characters. That was said on the command line.
		first := map[string]any{"hasCompletedOnboarding": true}
		if mask := valueOf(masks, "ANTHROPIC_API_KEY"); mask != "" {
			first["customApiKeyResponses"] = map[string]any{"approved": []string{mask[max(0, len(mask)-20):]}, "rejected": []string{}}
		}
		text, _ := json.Marshal(first)
		begun, err := os.OpenFile(filepath.Join(home, ".claude.json"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			_, err = begun.Write(append(text, '\n'))
			err = errors.Join(err, begun.Close())
		}
		if err != nil && !errors.Is(err, fs.ErrExist) {
			return "", "", err
		}
	}
	users := fmt.Sprintf("root:x:0:0:root:/root:/bin/sh\nisolated:x:%d:%d::%s:/bin/bash\n", uid, gid, insideHome)
	return home, passwd, os.WriteFile(passwd, []byte(users), 0o600)
}
