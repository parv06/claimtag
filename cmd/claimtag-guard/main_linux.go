// claimtag-guard is the file-open guard. It runs as root and is asked by the
// kernel before a protected file is opened or read. A program that an AI
// tool started is refused; every attempt is logged.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"os/user"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"claimtag/internal/audit"
	"claimtag/internal/buildinfo"
	"claimtag/internal/guard"
)

// version is set when a release is built. Between releases it is the
// version the other programs carry: a test in internal/buildinfo compares.
var version = "0.1.0-dev"

const (
	defaultConfig = "/etc/claimtag/guard.conf"
	defaultOwner  = "/etc/claimtag/owner"
	defaultLog    = "/var/log/claimtag/guard.log"
	defaultStatus = guard.DefaultStatus
)

const usage = `claimtag-guard: refuse programs that an AI tool started when they open your key files.

  claimtag-guard run      guard until stopped (needs root; started by systemd)
  claimtag-guard check    read the settings and say what they cover; changes nothing
  claimtag-guard status   say whether the guard is running
  claimtag-guard log      show who opened protected files
  claimtag-guard version

Settings: ` + defaultConfig + `. Each command has --help.
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "run":
		err = run(os.Args[2:])
	case "check":
		err = check(os.Args[2:])
	case "status":
		err = status(os.Args[2:])
	case "log":
		err = showLog(os.Args[2:])
	case "version", "--version":
		fmt.Println("claimtag-guard", version)
		if commit := buildinfo.Commit(); commit != "" {
			fmt.Println(commit)
		}
	case "help", "--help", "-h":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "claimtag-guard: %q is not a command.\n\n%s", os.Args[1], usage)
		os.Exit(2)
	}
	if err != nil {
		if err != flag.ErrHelp {
			fmt.Fprintln(os.Stderr, "claimtag-guard:", err)
		}
		os.Exit(1)
	}
}

func flags(name, about string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprintf(fs.Output(), "claimtag-guard %s: %s\n", name, about)
		fs.PrintDefaults()
	}
	return fs
}

// load reads and resolves the settings.
func load(path, ownerFile string) (*guard.Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("the settings cannot be read: %w", err)
	}
	cfg, err := guard.Parse(string(raw))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	home := func(name string) (string, error) {
		u, err := user.Lookup(name)
		if err != nil {
			return "", err
		}
		return u.HomeDir, nil
	}
	if err := cfg.Resolve(home, ownerFile); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return cfg, nil
}

func run(args []string) error {
	fs := flags("run", "guard until stopped. Needs root.")
	config := fs.String("config", defaultConfig, "the settings file")
	ownerFile := fs.String("owner-file", defaultOwner, "the file that names the owner, for ~ in the settings")
	logPath := fs.String("log", defaultLog, "where attempts are logged")
	statusPath := fs.String("status", defaultStatus, "a small file that says the guard is running")
	observe := fs.Bool("observe", false, "refuse nothing; log what would be refused")
	if err := fs.Parse(args); err != nil {
		return flag.ErrHelp
	}
	if os.Geteuid() != 0 {
		return fmt.Errorf("this needs root, because only root may hold up another program's open. Start it with: sudo systemctl start claimtag-guard")
	}
	cfg, err := load(*config, *ownerFile)
	if err != nil {
		return err
	}
	cfg.Observe = cfg.Observe || *observe
	// Nothing of this process may be written to disk if it crashes.
	syscall.Setrlimit(syscall.RLIMIT_CORE, &syscall.Rlimit{})

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	g := &guard.Guard{Config: cfg, LogPath: *logPath, StatusPath: *statusPath,
		Logf: func(format string, a ...any) { fmt.Fprintf(os.Stderr, "claimtag-guard: "+format+"\n", a...) }}
	if err := g.Run(ctx, nil); err != nil {
		return err
	}
	fmt.Fprintln(os.Stderr, "claimtag-guard: stopped. Nothing is refused any more.")
	return nil
}

func check(args []string) error {
	fs := flags("check", "read the settings and say what they cover. Changes nothing.")
	config := fs.String("config", defaultConfig, "the settings file")
	ownerFile := fs.String("owner-file", defaultOwner, "the file that names the owner, for ~ in the settings")
	list := fs.Bool("list", false, "list every file and folder")
	if err := fs.Parse(args); err != nil {
		return flag.ErrHelp
	}
	cfg, err := load(*config, *ownerFile)
	if err != nil {
		return err
	}
	mode := "enforce: a program that an AI tool started is refused"
	if cfg.Observe {
		mode = "observe: nothing is refused; what would be is logged"
	}
	fmt.Println("mode:    ", mode)
	if len(cfg.Owners) > 0 {
		fmt.Println("owner:   ", strings.Join(cfg.Owners, ", "))
	}
	for name := range cfg.Agents {
		fmt.Println("also an AI tool:", name)
	}
	t := cfg.Targets(guard.DefaultLimit)
	fmt.Printf("covered now: %d file(s); %d folder(s) are watched for new ones\n", len(t.Files), len(t.Dirs))
	if os.Geteuid() != 0 {
		fmt.Println("(counted with your own rights; root may see more)")
	}
	if t.Cut {
		fmt.Printf("WARNING: more than %d files and folders. The rest would NOT be protected.\n", guard.DefaultLimit)
	}
	for _, p := range cfg.Include {
		matches, _ := filepath.Glob(p)
		n := 0
		for _, m := range matches {
			if cfg.Protects(m) {
				n++
			}
		}
		note := ""
		if n == 0 {
			note = "   (nothing there now; covered when it appears)"
		}
		fmt.Printf("  %s%s\n", p, note)
	}
	for _, p := range cfg.Exclude {
		fmt.Printf("  not: %s\n", p)
	}
	if *list {
		show := func(kind string, p guard.Place) {
			if p.As != p.Path {
				fmt.Printf("%s %s   (listed as %s)\n", kind, p.Path, p.As)
				return
			}
			fmt.Println(kind, p.Path)
		}
		for _, f := range t.Files {
			show("file:  ", f)
		}
		for _, d := range t.Dirs {
			show("folder:", d)
		}
	}
	return nil
}

func status(args []string) error {
	fs := flags("status", "say whether the guard is running.")
	path := fs.String("status", defaultStatus, "the guard's status file")
	if err := fs.Parse(args); err != nil {
		return flag.ErrHelp
	}
	s, err := guard.ReadStatus(*path)
	if err != nil {
		fmt.Println("The guard is not running. Start it with: sudo systemctl enable --now claimtag-guard")
		os.Exit(3)
	}
	fmt.Printf("running since %s (process %d), mode %s\n", s.Since, s.PID, s.Mode)
	fmt.Printf("%d file(s) protected, %d folder(s) watched\n", s.Files, s.Folders)
	fmt.Printf("%d attempt(s) seen, %d refused\n", s.Asked, s.Denied)
	if !s.ProcessEvents {
		fmt.Println("WARNING: the kernel gives no process events here. A program that detached from its AI tool is not recognised.")
	}
	if s.NotAll {
		fmt.Println("WARNING: too many files are listed. Not all of them are protected; see the guard's own messages.")
	}
	if !s.Watched {
		fmt.Println("WARNING: the folders cannot be watched for what appears in them. A new folder, and a file that is moved into place, are found only by the regular look.")
	}
	if s.Late > 0 {
		fmt.Printf("WARNING: %d time(s) a program could not be identified in time and was refused. See the log.\n", s.Late)
	}
	fmt.Println("log:", s.Log)
	return nil
}

func showLog(args []string) error {
	fs := flags("log", "show who opened protected files. Reading the log may need sudo.")
	path := fs.String("file", defaultLog, "the guard's log")
	n := fs.Int("n", 40, "how many lines, newest last; 0 for all")
	denied := fs.Bool("denied", false, "only what was refused, or would have been")
	asJSON := fs.Bool("json", false, "print the lines as they are stored")
	if err := fs.Parse(args); err != nil {
		return flag.ErrHelp
	}
	lines, err := audit.TailOf(*path, 0)
	if err != nil {
		if os.IsPermission(err) {
			return fmt.Errorf("you may not read %s. Try: sudo claimtag-guard log", *path)
		}
		return err
	}
	var keep []guard.Entry
	var raws []json.RawMessage
	for _, raw := range lines {
		var e guard.Entry
		if json.Unmarshal(raw, &e) != nil || (*denied && e.Result == guard.Allowed) {
			continue
		}
		keep, raws = append(keep, e), append(raws, raw)
	}
	if *n > 0 && len(keep) > *n {
		keep, raws = keep[len(keep)-*n:], raws[len(raws)-*n:]
	}
	for i, e := range keep {
		if *asJSON {
			fmt.Println(string(raws[i]))
			continue
		}
		when := e.Time
		if t, err := time.Parse(time.RFC3339Nano, e.Time); err == nil {
			when = t.Local().Format("2006-01-02 15:04:05")
		}
		who := fmt.Sprintf("%s (process %d, user %d)", e.Program, e.PID, e.UID)
		if e.Program == "" {
			who = fmt.Sprintf("process %d", e.PID)
		}
		line := fmt.Sprintf("%s  %-10s %-4s %s  by %s", when, e.Result, e.Event, e.Path, who)
		if len(e.StartedBy) > 0 {
			line += "  <- " + strings.Join(e.StartedBy, " <- ")
		}
		if e.Tool != "" {
			line += fmt.Sprintf("  [%s, process %d]", e.Tool, e.ToolPID)
		} else if e.Reason != "" {
			line += "  [" + e.Reason + "]"
		}
		if e.More > 0 {
			line += fmt.Sprintf("  (%d more of the same)", e.More)
		}
		fmt.Println(line)
	}
	if len(keep) == 0 {
		fmt.Println("Nothing is logged yet.")
	}
	return nil
}
