package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"claimtag/internal/broker"
	"claimtag/internal/identity"
	"claimtag/internal/ipc"
)

const runUsage = "usage: claimtag run [--gate | --isolated] [--mask NAME]... -- COMMAND [ARGS...]"

const runHelp = runUsage + `

Starts COMMAND with the addresses of the broker in its environment:

  CLAIMTAG_BROKER            the broker
  CLAIMTAG_URL_<ALIAS>       one for every binding
  CLAIMTAG_PGHOST, _PGPORT   the PostgreSQL broker

--gate            for an AI tool: all that it sends to its AI service goes
                  through claimtag, which takes the secrets out of it. Sets
                  ANTHROPIC_BASE_URL, OPENAI_BASE_URL, OPENAI_API_BASE,
                  GOOGLE_GEMINI_BASE_URL and CODE_ASSIST_ENDPOINT, and
                  CLAIMTAG_GATE_<NAME> for every service there is a gate for.
                  An address that one of them has already is kept when a gate
                  leads there, and is an error when none does. Claude Code and
                  Codex are told on their command line, too, because their
                  settings files come before the environment; Codex gets a
                  provider of its own named "claimtag". A tool that is set to a
                  provider without a gate is not started. The reports of both
                  tools to their makers (/feedback), which go past every gate,
                  are switched off.
--mask NAME       puts the mask of the secret NAME into a variable of the same
                  name (VARIABLE=NAME: into another one), for a program that
                  reads its key from there. A gate takes the mask of a tool's
                  own key when the secret is bound to the service:
                  claimtag run --gate --mask ANTHROPIC_API_KEY -- claude
                  May be given several times. CLAIMTAG_MASKED names the
                  variables that were set.
--isolated        starts an AI tool in a container that has no network (Linux,
                  with Docker). It can send something to its AI service through
                  the gate and to the hosts that you bound, and to nobody else.
                  It sees the folder you are in, and none of your other files:
                  claimtag run --isolated --mask ANTHROPIC_API_KEY -- claude
                  docs/ISOLATION.md says what the container gets.
  --image IMAGE   an image that has the tool. Without it, Claude Code, Codex
                  and Gemini CLI are taken from this machine
  --writable-git  let the tool commit. It can then also write a hook, which git
                  runs outside the container
  --show          print the command for Docker, and start nothing
--broker-socket PATH
                  for a container that you start yourself: reach the broker
                  through this socket, or the one in this folder. 'claimtag
                  status' shows the path.
`

type nameList []string

func (l *nameList) String() string { return "" }

func (l *nameList) Set(name string) error { *l = append(*l, name); return nil }

func cmdRun(args []string) error {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	gated := fs.Bool("gate", false, "")
	sock := fs.String("broker-socket", "", "")
	isolated := fs.Bool("isolated", false, "")
	var box isolation
	fs.StringVar(&box.image, "image", "", "")
	fs.BoolVar(&box.writableGit, "writable-git", false, "")
	fs.BoolVar(&box.show, "show", false, "")
	var masks nameList
	fs.Var(&masks, "mask", "")
	switch err := fs.Parse(args); {
	case errors.Is(err, flag.ErrHelp):
		fmt.Print(runHelp)
		return nil
	case err != nil:
		return err
	}
	switch args = fs.Args(); {
	case len(args) == 0:
		return errors.New(runUsage)
	case !*isolated && box != isolation{}:
		return errors.New("--image, --writable-git and --show belong to --isolated")
	case *isolated && *sock != "":
		return errors.New("--isolated and --broker-socket do not go together: the container gets the socket by itself")
	}
	var path string
	var err error
	if !*isolated {
		if path, err = exec.LookPath(args[0]); err != nil {
			return err
		}
	}
	var w *ways
	var relay *relay
	if *sock == "" {
		w, err = askVault()
	} else if relay, err = startRelay(*sock); err == nil {
		w, err = relay.ask()
	}
	if err != nil {
		return err
	}
	var masked, names []string
	for _, m := range masks {
		variable, name, two := strings.Cut(m, "=")
		if !two {
			name = variable
		}
		if relay != nil {
			return errors.New("--mask asks the vault, which a container cannot reach. Give the container the mask itself: docker run -e " + variable + "=ctag_...")
		}
		mask, found := w.masks[name]
		if !found {
			return fmt.Errorf("--mask: there is no secret %q in the vault", name)
		}
		masked, names = append(masked, variable+"="+mask), append(names, variable)
	}
	if len(masked) > 0 {
		masked = append(masked, maskedVar+"="+strings.Join(names, " "))
	}
	if *isolated {
		return w.runIsolated(args, masked, box)
	}
	env := append(append(w.env(), directly(os.LookupEnv)...), masked...)
	if *gated {
		if len(w.gates) == 0 {
			return errors.New("this service has no gates: it was started with --broker off or --gate off")
		}
		extra, line, err := w.toGates(args, ownSettings().with(masked), codexLogin(path))
		if err != nil {
			return err
		}
		env, args = append(env, extra...), line
		if name := toolName(args[0]); !slices.Contains(triedTools, name) {
			fmt.Fprintf(os.Stderr, "claimtag: %s was not tried with a gate. Look into 'claimtag log' after its first request: a line \"gate\" says that it came this way.\n", name)
		}
	}
	env = runEnv(os.Environ(), env, runtime.GOOS == "windows")
	if relay != nil {
		return runBehind(path, args, env, func() {}) // the relay has to stay
	}
	return execCommand(path, args, env)
}

// maskedVar names the variables that hold the mask of a key and not a key. It
// tells a 'claimtag run' in a container what the one outside has put there.
const maskedVar = "CLAIMTAG_MASKED"

// The variables that lead a tool, or the library it is built on, to another
// address than its service's own. docs/GATE.md says where each is documented.
// One without a gate has no usual service, and is changed only when it is set.
var gateVars = []struct{ name, gate, path string }{
	{"ANTHROPIC_BASE_URL", "anthropic", ""},    // Claude Code, Anthropic's libraries
	{"OPENAI_BASE_URL", "openai", "/v1"},       // OpenAI's libraries
	{"OPENAI_API_BASE", "openai", "/v1"},       // Aider, and what is built on LiteLLM
	{"GOOGLE_GEMINI_BASE_URL", "gemini", ""},   // Gemini CLI with a key
	{"GOOGLE_VERTEX_BASE_URL", "", ""},         // Gemini CLI with Google Cloud
	{"CODE_ASSIST_ENDPOINT", "codeassist", ""}, // Gemini CLI signed in with Google
}

func (w *ways) gate(name string) (ipc.Gate, bool) {
	i := slices.IndexFunc(w.gates, func(g ipc.Gate) bool { return g.Name == name })
	if i < 0 {
		return ipc.Gate{}, false
	}
	return w.gates[i], true
}

// gateVar begins the names of the variables that give the address of a gate.
const gateVar = "CLAIMTAG_GATE_"

// gateEnv returns the variables that lead AI tools to the gates.
func (w *ways) gateEnv(look func(string) (string, bool)) (env []string, err error) {
	for _, v := range gateVars {
		to := ""
		if was, _ := look(v.name); was != "" {
			if to, err = w.through(was); err != nil {
				return nil, fmt.Errorf("%s in the environment %w", v.name, err)
			}
		} else if g, there := w.gate(v.gate); there {
			to = g.URL + v.path
		} else {
			continue
		}
		env = append(env, v.name+"="+to)
	}
	for _, g := range w.gates {
		env = append(env, gateVar+varName(g.Name)+"="+g.URL)
	}
	return env, nil
}

// through returns the way to an address that somebody has set, through the
// gate that leads there. The address may hold a login, so an error names its
// host alone. The error goes on from the name of what is set.
func (w *ways) through(was string) (string, error) {
	u, err := url.Parse(was)
	if err != nil || u.Host == "" {
		return "", errors.New("holds no address")
	}
	path := strings.TrimSuffix(u.EscapedPath(), "/")
	// The address of a gate, from a start before this one.
	if rest, ok := strings.CutPrefix(path, "/gate/"); ok && isLoopbackHost(u.Hostname()) {
		name, rest, _ := strings.Cut(rest, "/")
		if g, there := w.gate(name); there {
			if rest != "" {
				rest = "/" + rest
			}
			return g.URL + rest, nil
		}
	}
	for _, g := range w.gates {
		if up, err := url.Parse(g.Upstream); err == nil && strings.EqualFold(up.Scheme, u.Scheme) && strings.EqualFold(up.Host, u.Host) {
			return g.URL + path, nil
		}
	}
	return "", fmt.Errorf("leads to %s, and no gate leads there. Start the vault's service with: claimtagd --gate NAME=%s://%s", u.Host, u.Scheme, u.Host)
}

func isLoopbackHost(host string) bool {
	ip := net.ParseIP(host)
	return host == "localhost" || ip != nil && ip.IsLoopback()
}

// toolName is the name of a program as it is known on every system.
func toolName(program string) string {
	name := strings.ToLower(filepath.Base(program))
	for _, end := range []string{".exe", ".cmd", ".ps1", ".js"} {
		name = strings.TrimSuffix(name, end)
	}
	return name
}

// toGates returns the variables and the command line with which a tool sends
// everything to the gates. It fails when it sees that the tool would go another
// way. codex runs 'codex login status'; only the kind of login is looked at.
func (w *ways) toGates(args []string, s *toolSettings, codex func() string) (env, line []string, err error) {
	if env, err = w.gateEnv(s.look); err != nil {
		return nil, nil, err
	}
	add := func(more ...string) { line = append(append([]string{args[0]}, more...), args[1:]...) }
	set := func(name, to string) {
		env = append(slices.DeleteFunc(env, func(e string) bool { return strings.HasPrefix(e, name+"=") }), name+"="+to)
	}
	line = args
	switch toolName(args[0]) {
	case "claude":
		own := optionValues(args[1:], "--settings", "")
		last := ""
		if len(own) > 0 {
			last = own[len(own)-1]
		}
		is, err := s.claudeAddress(last)
		if err != nil {
			return nil, nil, err
		}
		to := valueOf(env, "ANTHROPIC_BASE_URL")
		if is.value != "" {
			if to, err = w.through(is.value); err != nil {
				return nil, nil, fmt.Errorf("ANTHROPIC_BASE_URL in %s %w", is.from, err)
			}
			if to != is.value && (is.fixed || last != "") {
				// It comes before anything that can be said here.
				return nil, nil, fmt.Errorf("ANTHROPIC_BASE_URL in %s comes before what this command sets. Change it there to %s", is.from, to)
			}
			set("ANTHROPIC_BASE_URL", to)
		}
		if to == "" {
			return nil, nil, errors.New("there is no gate to Anthropic in this service")
		}
		// A report to Anthropic holds the conversation and goes there
		// directly. One who wants to send it can say so: a variable that is
		// set already is left as it is.
		for _, name := range []string{"DISABLE_FEEDBACK_COMMAND", "CLAUDE_CODE_DISABLE_FEEDBACK_SURVEY"} {
			if _, there := s.look(name); !there {
				set(name, "1")
			}
		}
		if last == "" {
			// On the command line, because Claude Code reads its settings
			// files again while it runs: one that is changed then, by the
			// tool itself for one, does not lead it elsewhere.
			text, _ := json.Marshal(map[string]any{"env": map[string]string{"ANTHROPIC_BASE_URL": to}})
			add("--settings", string(text))
		}
	case "codex":
		more, err := w.codexOptions(s, args, codex)
		if err != nil {
			return nil, nil, err
		}
		add(more...)
	case "gemini":
		if err := s.geminiProblem(); err != nil {
			return nil, nil, err
		}
	}
	return env, line, nil
}

// triedTools are the tools that were started with a gate in a test, with the
// real program (packaging/test-agents.sh).
var triedTools = []string{"claude", "codex", "gemini"}

func valueOf(env []string, name string) string {
	for _, e := range env {
		if v, ok := strings.CutPrefix(e, name+"="); ok {
			return v
		}
	}
	return ""
}

// codexLogin asks Codex how it is signed in. The answer is looked at here and
// shown to nobody.
func codexLogin(path string) func() string {
	return func() string {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		out, _ := exec.CommandContext(ctx, path, "login", "status").CombinedOutput()
		return string(out)
	}
}

func printGates(st *ipc.Status, asJSON bool) error {
	if asJSON {
		gates := st.Gates
		if gates == nil {
			gates = []ipc.Gate{}
		}
		return json.NewEncoder(os.Stdout).Encode(gates)
	}
	if len(st.Gates) == 0 {
		return errors.New("this service has no gates: it was started with --broker off or --gate off")
	}
	t := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(t, "NAME\tADDRESS FOR THE TOOL\tLEADS TO")
	for _, g := range st.Gates {
		fmt.Fprintf(t, "%s\t%s\t%s\n", g.Name, g.URL, g.Upstream)
	}
	if err := t.Flush(); err != nil {
		return err
	}
	if st.GateKeys == "vault" {
		fmt.Println("\nOnly keys from the vault are passed on: the tool shows the mask of one.")
	}
	if st.GateWeb == "off" {
		fmt.Println("\nNothing is passed on that has a service go out by itself: search the web, open an address, call a server.")
	}
	return nil
}

// ---- in a container ---------------------------------------------------------------

// A relay listens on an address of this machine, a container's own, and passes
// every connection on to the broker's socket. The broker is outside the
// container and does all the checking.
type relay struct {
	sock string
	ln   net.Listener
}

func startRelay(sock string) (*relay, error) {
	if there, err := os.Stat(sock); err == nil && there.IsDir() {
		sock = filepath.Join(sock, "broker.sock")
	}
	c, err := net.DialTimeout("unix", sock, 5*time.Second)
	if err != nil {
		return nil, fmt.Errorf("the broker's socket %s does not answer: %w", sock, reasonFor(err))
	}
	c.Close()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	r := &relay{sock: sock, ln: ln}
	go r.serve()
	return r, nil
}

// reasonFor leaves the path out of an error that names it twice.
func reasonFor(err error) error {
	var op *net.OpError
	if errors.As(err, &op) {
		return op.Err
	}
	return err
}

func (r *relay) serve() {
	for {
		c, err := r.ln.Accept()
		if errors.Is(err, net.ErrClosed) {
			return
		}
		if err != nil {
			time.Sleep(50 * time.Millisecond)
			continue
		}
		go r.pass(c)
	}
}

func (r *relay) pass(c net.Conn) {
	defer c.Close()
	// The broker sees this program at the other end of its socket, and this
	// program is the owner's. So the relay asks what the broker would ask:
	// is it the same user who calls.
	remote, _ := c.RemoteAddr().(*net.TCPAddr)
	local, _ := r.ln.Addr().(*net.TCPAddr)
	if peer, found := identity.FromLoopbackTCP(remote, local); !found || peer.UID != identity.CurrentUID() {
		return
	}
	up, err := net.Dial("unix", r.sock)
	if err != nil {
		return
	}
	defer up.Close()
	done := make(chan struct{}, 2)
	one := func(to, from net.Conn) {
		io.Copy(to, from)
		if half, ok := to.(interface{ CloseWrite() error }); ok {
			half.CloseWrite() // the other direction may still be busy
		}
		done <- struct{}{}
	}
	go one(up, c)
	go one(c, up)
	<-done
	<-done
}

// ask reads what the broker says about itself.
func (r *relay) ask() (*ways, error) {
	addr := r.ln.Addr().String()
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{Proxy: nil, DisableKeepAlives: true}}
	resp, err := client.Get("http://" + addr + "/gate")
	if err != nil {
		return nil, errors.New("the broker behind the socket does not answer")
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		var no struct {
			Error json.RawMessage `json:"error"`
		}
		json.Unmarshal(body, &no)
		return nil, fmt.Errorf("the broker behind the socket refused: %s. The command has to run as the same user as outside the container (docker run --user \"$(id -u):$(id -g)\")", strings.Trim(string(no.Error), `"`))
	}
	var said broker.Ways
	if err := json.Unmarshal(body, &said); err != nil {
		return nil, errors.New("what answers behind the socket is not a claimtag broker")
	}
	if said.Locked {
		return nil, errors.New("the vault is locked. Run, outside the container: claimtag unlock")
	}
	return &ways{broker: addr, bindings: said.Bindings, gates: said.Gates}, nil
}
