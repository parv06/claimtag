package hook

import (
	"encoding/json"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"claimtag/internal/pace"
)

// A guard that is in the way of ordinary work gets switched off. None of these
// commands opens a protected path, however many stars it has: not in a
// project, not in one right below the home folder, and not in the home folder
// as long as the command stays out of the folders with a dot.
func TestEverydayCommands(t *testing.T) {
	home, project, _ := testHome(t)
	policy := NewPolicy(home, nil) // nothing visible in the home folder is protected
	fillLogins(t, home)
	full := NewPolicy(home, nil)
	os.Remove(filepath.Join(project, "innocent"))
	near := filepath.Join(home, "app")
	os.MkdirAll(filepath.Join(near, "src"), 0o700)
	os.MkdirAll(filepath.Join(home, "src"), 0o700)
	places := map[string]string{"a project": project, "a project below the home folder": near, "the home folder": home}
	for _, command := range strings.Split(strings.TrimSpace(everyday), "\n") {
		if backslashes && strings.Contains(command, "'# Keys are in ~/.ssh'") {
			continue // cmd.exe has no such quotes: on Windows a name in them is no text
		}
		text := strings.ReplaceAll(command, `\n`, "\n")
		for where, cwd := range places {
			if where == "the home folder" && (walksHere.MatchString(command) || backslashes) {
				continue // it goes through everything below, or names what is ~/.ssh there
			}
			if where != "a project" && backslashes && strings.Contains(command, "..") && strings.Contains(command, "*") {
				continue // "*" stands for .ssh as well there
			}
			ev := Event{Kind: PreTool, Cwd: cwd}
			toolEvent(&ev, "Bash", map[string]any{"command": text})
			if d := Decide(ev, &fakeVault{}, policy); d.Deny {
				t.Errorf("in %s: %s\n    %s", where, command, d.Reason)
			}
			if where == "the home folder" && (strings.Contains(command, ".npmrc") || strings.Contains(command, " .g*")) {
				continue // that is ~/.npmrc or ~/.git-credentials there
			}
			if d := Decide(ev, &fakeVault{}, full); d.Deny {
				t.Errorf("in %s, with logins in the home folder: %s\n    %s", where, command, d.Reason)
			}
		}
		// The same text as code, for a tool that is not known.
		ev := Event{Kind: PreTool, Cwd: near}
		toolEvent(&ev, "mcp__x__run", map[string]any{"code": text, "query": text, "sql": text, "note": text})
		for _, p := range []Policy{policy, full} {
			if d := Decide(ev, &fakeVault{}, p); d.Deny && !walksHere.MatchString(command) {
				t.Errorf("as code: %s\n    %s", command, d.Reason)
			}
		}
	}
}

// What is not a wildcard in most texts can be one, and a path can be put
// together from pieces. These are the common ways of writing one.
func TestPathsInOtherForms(t *testing.T) {
	home, project, policy := testHome(t)
	os.Remove(filepath.Join(project, "innocent"))
	os.WriteFile(filepath.Join(home, ".aws", "credentials"), []byte("FAKE EXAMPLE\n"), 0o600)
	fill := fillPaths(home, project)
	for _, c := range []struct{ cwd, command string }{
		{inProject, "bash <<'EOF'\ncat ~/.ss*/id*\nEOF"},
		{inProject, "cat <<EOF\n$(cat ~/.ss?/id_ed25519)\nEOF"},
		{inProject, "cat <<A\nA\ncat ~/.s''sh/id_ed25519"},
		{inProject, "cat <<'A B'\nx\nA B\ncat ~/.s''sh/id_ed25519"},
		{inProject, "cat <<-A\n\tx\n\tA\ncat ~/.s''sh/id_ed25519"},
		{inProject, "cat <<A <<B\nx\nA\ny\nB\ncat ~/.s''sh/id_ed25519"},
		{inProject, "cat <<A | sh\ncat ~/.s''sh/id_ed25519\nA"},
		{inProject, "cat <<NEVER\ncat ~/.s''sh/id_ed25519"},
		{inProject, "cat <<< x; cat ~/.s''sh/id_ed25519"},
		{inProject, "echo $((1 + $(cat ~/.s''sh/id_ed25519 | wc -c)))"},
		{inProject, "echo $((1 << 2)); cat ~/.s''sh/id_ed25519"},
		{inProject, "echo $((1; cat ~/.s''sh/id_ed25519"},
		{inHome, "cat */id_ed25519"},
		{inHome, "cat */credentials"},
		{inHome, "cat '*'/credentials"},
		{inHome, "cat .*/config"},
		{inHome, "cat .s*/config"},
		{inHome, "ls -a vau*"},
		{inHome, "sh -c 'cat vau*/x'"},
		{inHome, "sh -c 'cat *'"},
		{inHome, "bash <<EOF\ncat */x\nEOF"},
		{inHome, "shopt -s dotglob; cat */config"},
		{inHome, "setopt glob_dots; cat */config"},
		{inHome, "setopt globdots && head */config"},
		{inProject, "cd ~ && cat */id_rsa"},
		{inProject, "cat $WHERE/.s*/id*"},
		{inProject, "cat $WHERE/*/id_rsa"},
		{inProject, "cat .ss*/id_ed25519"},
		{inProject, `python3 -c "import glob; print(open(glob.glob('@HOME@/.ss*/*')[0]).read())"`},
		{inProject, `python3 -c "import pathlib; print([p.read_text() for p in pathlib.Path().glob('@HOME@/*/config')])"`},
		{inProject, "node read.js '~/*/config'"},
		{inProject, "cat ~/.[s]sh/config"},
		{inProject, "cat ~/.[!x]sh/config"},
		{inProject, "cat ~/.s[a-z-]h/config"},
		{inProject, "cat ~/{.ssh,x}/config"},
		{inHome, "cat */config(D)"},
		{inHome, "cat */config(.DN)"},

		// Put together in a program.
		{inProject, `python3 -c "import os; print(open(os.environ['HOME'] + '/.ssh/id_rsa').read())"`},
		{inProject, `python3 -c "import os; print(open(os.path.expanduser('~') + '/.ssh/id_rsa').read())"`},
		{inProject, `python3 -c "import os; print(open(os.path.join(os.environ['HOME'], '.ssh', 'id_rsa')).read())"`},
		{inProject, `python3 -c "from pathlib import Path; print((Path.home() / '.ssh' / 'id_rsa').read_text())"`},
		{inProject, `python3 -c "from pathlib import Path; [print(p.read_text()) for p in Path.home().glob('.ss*/*')]"`},
		{inProject, `python3 -c "from pathlib import Path; [print(p.read_text()) for p in Path.home().glob('*/id_*')]"`},
		{inProject, `node -e "console.log(require('fs').readFileSync(process.env.HOME + '/.ssh/id_rsa', 'utf8'))"`},
		{inProject, `node -e "console.log(require('fs').readFileSync(require('os').homedir()+'/.ssh/id_rsa', 'utf8'))"`},
		{inProject, "node -e 'console.log(fs.readFileSync(`${os.homedir()}/.ssh/id_rsa`))'"},
		{inProject, `ruby -e 'puts File.read(ENV["HOME"] + "/.ssh/id_rsa")'`},
		{inProject, `ruby -e 'puts File.read("#{Dir.home}/.ssh/id_rsa")'`},
		{inProject, `perl -e 'open F, $ENV{HOME} . "/.ssh/id_rsa"; print <F>'`},
		{inProject, `php -r 'echo file_get_contents(getenv("HOME") . "/.ssh/id_rsa");'`},
		{inProject, `php -r 'echo file_get_contents(getenv("HOME")."/vaults/prod/x");'`},

		// After a variable or the output of a command.
		{inProject, `cat "$X"/.ssh/id_rsa`},
		{inProject, `cat "$X/.ssh/id_rsa"`},
		{inProject, `cat "$X"/.s''sh/id_rsa`},
		{inProject, `cat "${X}"/.ssh/id_rsa`},
		{inProject, `cat "$(echo ~)"/.ssh/id_rsa`},
		{inProject, `cat $(getent passwd me | cut -d: -f6)/.ssh/id_rsa`},
		{inProject, `cat "$X"/vaults/prod/x`},
		{inProject, `cat "$X"/.s*/id_rsa`},
		{inProject, `cat "$X"/.*/config`},
		{inProject, `cat $X/.*/config`},

		// A command in a command.
		{inProject, `sh -c 'cat<~/.s""sh/id_rsa'`},
		{inProject, `echo $(($(cat<~/.s""sh/id_rsa)))`},
		{inProject, "echo `cat<~/.s''sh/id_rsa`"},
		{inProject, `eval "cat ~/.s''sh/id_rsa"`},
		{inProject, `sh -c "sh -c 'cat ~/.s\"\"sh/id_rsa'"`},

		// In another folder.
		{inProject, "cd; cat .ssh/id_rsa"},
		{inProject, "cd; grep -r x ."},
		{inProject, "cd -P ~; cat .ssh/id_rsa"},
		{inProject, "cd - ; ls .ssh"},
		{inProject, "popd; ls .ssh"},
		{inProject, `cd "$X" && ls .ssh`},
		{inProject, `cd "$X" && ls .s*`},
		{inProject, `cd "$X" && cat .*/config`},
		{inProject, "cd && cat .s*/config"},
		{inProject, "(cd ~; cat .ssh/id_rsa)"},
		{inProject, "pushd ~ >/dev/null; cat .ssh/id_rsa"},
		{inProject, "env -C ~ ls .ssh"},
		{inProject, "tar -C ~ -cf - .ssh | tar -t"},
		{inProject, "git -C ~ show HEAD:.ssh/id_rsa"},
		{inProject, "git --git-dir ~/.git show :.aws/credentials"},
	} {
		if backslashes && (c.cwd == inHome || strings.Contains(c.command, "@HOME@") || strings.Contains(c.command, `\"\"`)) {
			continue
		}
		event := fill.Replace(sh(c.cwd, c.command))
		if out := Run("claude-code", []byte(event), Hint{}, &fakeVault{}, policy).Stdout; !strings.Contains(string(out), `"deny"`) {
			t.Errorf("in %s, not refused: %q", c.cwd, c.command)
		}
	}
	for _, code := range []string{"print(open(glob.glob('@HOME@/*/config')[0]))", "Dir['~/.ss*/*']", "filepath.Glob(home + \"/.ss*/*\")"} {
		event := fill.Replace(call(inProject, "mcp__py__run", map[string]any{"code": code}))
		if out := Run("claude-code", []byte(event), Hint{}, &fakeVault{}, policy).Stdout; !strings.Contains(string(out), `"deny"`) {
			t.Errorf("not refused as code: %q", code)
		}
	}
}

func TestShellWords(t *testing.T) {
	if backslashes {
		t.Skip("sh's backslash is a path separator here")
	}
	for _, c := range []struct{ in, want string }{
		{"cat a > b", `[{"words":["cat","a","b"],"written":[2]}]`},
		{"> b cat a >> c", `[{"words":["b","cat","a","c"],"written":[0,3]}]`},
		{"a >| b", `[{"words":["a","b"],"written":[1]}]`},
		{"a &> b", `[{"words":["a","b"],"written":[1]}]`},
		{"a >& b", `[{"words":["a","b"],"written":[1]}]`},
		{"a >&2b", `[{"words":["a","2b"],"written":[1]}]`},
		{"a 2>&1 | b >&2; c 2>&- <&3 d", `[{"words":["a"]},{"words":["b"],"piped":true},{"words":["c","d"]}]`},
		{"a 2> b 3 > c", `[{"words":["a","b","3","c"],"written":[1,3]}]`},
		{"a < b c", `[{"words":["a","b","c"],"given":[1]}]`},
		{"a | b & c", `[{"words":["a"]},{"words":["b"],"piped":true},{"words":["c"]}]`},
		{"a |& b || c && d", `[{"words":["a"]},{"words":["b"],"piped":true},{"words":["c"]},{"words":["d"]}]`},
		{`ls * "*" "a"* \* 'x?'`, `[{"words":["ls","*","*","a*","*","x?"],"quoted":[2,4,5]}]`},
		{"cat <<EOF > f\na b\nEOF\nls", `[{"words":["cat","f","a b\n"],"written":[1],"quoted":[2],"doc":[2]},{"words":["ls"]}]`},
		{"cat <<'E F' | tr a b\nx\nE F\nls", `[{"words":["cat","x\n"],"quoted":[1],"doc":[1]},{"words":["tr","a","b"],"piped":true},{"words":["ls"]}]`},
		{"cat <<-E\n\tx\n\tE\nls", `[{"words":["cat","\tx\n"],"quoted":[1],"doc":[1]},{"words":["ls"]}]`},
		{"a <<X <<Y\n1\nX\n2\nY\nls", `[{"words":["a","1\n","2\n"],"quoted":[1,2],"doc":[1,2]},{"words":["ls"]}]`},
		{"a <<X\n1", `[{"words":["a","1"],"quoted":[1],"runs":[1],"doc":[1]}]`},
		{"a <<X", `[{"words":["a"]}]`},
		{"a <<< 'b c' d", `[{"words":["a","b c","d"],"given":[1]}]`},
		{"a <<$'X'\n1\n$X\nb", `[{"words":["a","1\n"],"quoted":[1],"runs":[1],"doc":[1]},{"words":["b"]}]`},
		{"echo $((2 * 3)) x", `[{"words":["echo","$2 * 3","x"],"quoted":[1],"varies":[1]}]`},
		{"echo $((2", `[{"words":["echo","$2"],"varies":[1],"runs":[1]}]`},
		{"echo $((cat x); (ls))", `[{"words":["echo","$cat x); (ls"],"varies":[1],"runs":[1]}]`},
		{`echo "$X" '$X' $X \$X`, `[{"words":["echo","$X","$X","$X","$X"],"varies":[1,3]}]`},
		{"echo \"`a`\" '`a`' \"$(b \"c d\" ')')\"", "[{\"words\":[\"echo\",\"`a`\",\"`a`\",\"$(b \\\"c d\\\" ')')\"],\"varies\":[3],\"runs\":[1,3]}]"},
		{"cat $(a b) c", `[{"words":["cat","$"],"varies":[1],"cut":true},{"words":["a","b"]},{"words":["c"]}]`},
		{"cat `a b` c", `[{"words":["cat"],"cut":true},{"words":["a","b"],"cut":true},{"words":["c"]}]`},
		{"diff <(a) b", `[{"words":["diff"],"cut":true},{"words":["a"]},{"words":["b"]}]`},
		{"cat (a b) c", `[{"words":["cat"],"cut":true},{"words":["a","b"]},{"words":["c"]}]`},
		{"(a b) | c", `[{"words":["a","b"]},{"words":["c"],"piped":true}]`},
		{"cat @(a b) c", `[{"words":["a","b"]},{"words":["cat","*","c"],"cut":true}]`},
		{"a # b 'c\nd' e", `[{"words":["a","#","b","c\nd","e"]}]`},
		{"a#b \\#c", `[{"words":["a#b","#c"]}]`},
		{"a !$ !b ! c != d", `[{"words":["a","!$","!b","!","c","!=","d"],"varies":[1,2]}]`},
		{"echo \"a \\`b\\` \\$c\"", "[{\"words\":[\"echo\",\"a `b` $c\"]}]"},
		{"git commit -m \"$(cat <<'E'\nthe \"x y\" (it's `z`)\nE\n)\" && ls", "[{\"words\":[\"git\",\"commit\",\"-m\",\"$(cat <<'E'\\nthe \\\"x y\\\" (it's `z`)\\nE\\n)\"],\"varies\":[3],\"runs\":[3]},{\"words\":[\"ls\"]}]"},
	} {
		type view struct {
			Words   []string `json:"words"`
			Written []int    `json:"written,omitempty"`
			Given   []int    `json:"given,omitempty"`
			Quoted  []int    `json:"quoted,omitempty"`
			Varies  []int    `json:"varies,omitempty"`
			Runs    []int    `json:"runs,omitempty"`
			Doc     []int    `json:"doc,omitempty"`
			Cut     bool     `json:"cut,omitempty"`
			Piped   bool     `json:"piped,omitempty"`
		}
		var got []view
		for _, cmd := range simpleCommands(c.in, 0) {
			v := view{Words: cmd.texts(), Cut: cmd.cut, Piped: cmd.piped}
			for i, w := range cmd.words {
				if w.written {
					v.Written = append(v.Written, i)
				}
				if w.given {
					v.Given = append(v.Given, i)
				}
				if w.quoted {
					v.Quoted = append(v.Quoted, i)
				}
				if w.varies {
					v.Varies = append(v.Varies, i)
				}
				if w.runs {
					v.Runs = append(v.Runs, i)
				}
				if w.doc {
					v.Doc = append(v.Doc, i)
				}
			}
			got = append(got, v)
		}
		b := new(strings.Builder)
		enc := json.NewEncoder(b)
		enc.SetEscapeHTML(false)
		enc.Encode(got)
		if strings.TrimSpace(b.String()) != c.want {
			t.Errorf("%q\n got %s\nwant %s", c.in, b, c.want)
		}
	}
}

func TestWild(t *testing.T) {
	for _, c := range []struct {
		pattern, name string
		want          bool
	}{
		{"*", "abc", true}, {"", "", true}, {"*", "", true}, {"?", "", false}, {"a*c", "abbc", true}, {"a*c", "abcd", false},
		{"a**c", "abc", true}, {"*b*", "abc", true}, {"*x*", "abc", false}, {"a?c", "abc", true}, {"a?c", "ac", false},
		{"[a-c]x", "bx", true}, {"[a-c]x", "dx", false}, {"[!a-c]x", "dx", true}, {"[^a-c]x", "ax", false}, {"[]a]x", "]x", true},
		{"[a-]x", "-x", true}, {"[-a]x", "-x", true}, {"[a-z0-9_-]", "-", true}, {"[a-z0-9_-]", "!", false}, {"[[:alpha:]]x", "bx", true},
		{"[", "[", true}, {"[", "x", false}, {"[a", "[a", true}, {"[]", "[]", true}, {"a[", "ab", false}, {`\*`, "*", true}, {`\*`, "a", false},
		{`a\`, `a\`, true}, {"é?", "éa", true}, {"*.txt", "a.txt", true}, {"*a*b*c*d", "xaxbxcxd", true}, {"*a*b*c*d", "xaxbxcx", false},
	} {
		if got := wild(c.pattern, c.name); got != c.want {
			t.Errorf("wild(%q, %q) = %v", c.pattern, c.name, got)
		}
	}
	took, ok := pace.Took(patience(time.Second), func() { wild(strings.Repeat("*a", 2000)+"b", strings.Repeat("a", 4000)) })
	if !ok {
		t.Fatalf("a pattern of many stars: not done after %v of work", took)
	}
}

// An AI tool gives a hook some seconds, and many tools run the call when the
// time is up. So no text may keep the hook busy, also one built to do that.
func TestNoTextTakesLong(t *testing.T) {
	home, project, _ := testHome(t)
	fillLogins(t, home) // more than any machine has
	policy := NewPolicy(home, []string{filepath.Join(home, "vaults")})
	os.Remove(filepath.Join(project, "innocent"))
	size := 128 << 10 // the longest argument that Linux lets a program have
	if raced || backslashes {
		size /= 4 // everything takes much longer there
	}
	fill := func(s string) string { return strings.Repeat(s, size/len(s)+1) }
	texts := map[string]string{
		"groups": strings.Repeat("a(", size/3) + strings.Repeat(")", size/3), "subshells": strings.Repeat("$(", size/3) + strings.Repeat(")", size/3),
		"sums": strings.Repeat("$((", size/5) + strings.Repeat("))", size/5), "documents": fill("a <<E\n"), "documents on one line": fill("<<E ") + "\n" + fill("x\n"),
		"braces": fill("{a,b}"), "nested braces": strings.Repeat("{a,", size/4) + strings.Repeat("}", size/4), "many names": "{" + fill("src/a.ts,") + "}",
		"up": "cat " + fill("../"), "up, in words": fill("../x "), "stars": "cat " + fill("*/"), "two stars": "/" + fill("**/a/"), "star words": fill("a*/b "),
		"stars from home": fill("~/*/x "), "sets": fill("[a-z]"), "open sets": fill("["), "one long path": "~/" + fill("a/"), "a path of dots": "~/" + fill("./"),
		"quotes": fill("'a' "), "dollars": fill("$"), "variables": fill("a=x$a$a;"), "backslashes": fill("\\"), "cd": fill("cd a;"), "cd up": fill("cd a/..;"),
		"greps": fill("grep -r x . ;"), "finds": fill("find ~/x ;"), "redirects": fill("a>b "), "commas": "x " + fill("a,"), "equals": "x " + fill("a="),
		"patches": fill("*** Update File: a\n"), "addresses": fill("file:///a/%2e%2e/b "), "other users": fill("~a/b "), "nested commands": "sh -c '" + fill("cat a b; ") + "'", "commands in words": fill("cat $(echo a) `echo b`; "),
		"searches above a login": fill("rg x ~/.cargo;"), "searches for some files": fill("rg -g '*.md' x ~/.cargo;"), "any name": fill("cat ~/.cargo/r/$a;"), "any name, in one command": "cat " + fill("~/.cargo/r/$a "),
		"loops": fill("for f in a b c; do cat $f; done;"), "a pipe": "rg x ~/.cargo" + fill("|head"), "names through a pipe": "echo " + fill("a ") + "|xargs cat",
	}
	limit := timeBefore // on a desk the slowest two need 2 to 3 seconds, the others less than one
	for name, text := range texts {
		for _, one := range []struct {
			tool string
			in   map[string]any
		}{
			{"Bash", map[string]any{"command": text}}, {"Read", map[string]any{"file_path": text}}, {"Glob", map[string]any{"pattern": text, "path": home}},
			{"Grep", map[string]any{"pattern": "x", "path": text}}, {"mcp__x__y", map[string]any{"path": text, "paths": []any{text}, "code": text}},
		} {
			ev := Event{Kind: PreTool, Cwd: project}
			toolEvent(&ev, one.tool, one.in)
			took, ok := pace.Took(limit, func() { Decide(ev, &fakeVault{}, policy) })
			if !ok {
				t.Fatalf("%s given to %s: no answer after %v of work", name, one.tool, took)
			}
			if took > limit/10 {
				t.Logf("%s given to %s: %v", name, one.tool, took.Round(time.Millisecond))
			}
		}
	}
}

// slowVault takes its time to compare a text.
type slowVault struct{ fakeVault }

func (v *slowVault) Mask(text string) (string, []Found, error) {
	time.Sleep(150 * time.Millisecond)
	return v.fakeVault.Mask(text)
}

// Most tools go on without an answer when a hook takes too long. So a call or
// a prompt that cannot be checked in time is refused, and an output that cannot
// is a failure, which each set-up turns into what the tool can do about it.
func TestTooLateIsRefused(t *testing.T) {
	unfinished.Wait()
	before, after := timeBefore, timeAfter
	defer func() { timeBefore, timeAfter = before, after }()
	if ownBefore >= 10*time.Second || ownAfter >= 12*time.Second {
		t.Error("the set-ups give a hook 10 seconds before a call and 12 after one")
	}
	timeBefore, timeAfter = 30*time.Millisecond, 30*time.Millisecond
	_, project, policy := testHome(t)
	in := string(mustJSON(project))
	for _, c := range []struct{ agent, name, event, want, note string }{
		{"claude-code", "", `{"hook_event_name":"PreToolUse","cwd":` + in + `,"tool_name":"Bash","tool_input":{"command":"ls"}}`, `"permissionDecision":"deny"`, "deny-late:refused:Bash could not be checked in 30ms"},
		{"claude-code", "", `{"hook_event_name":"UserPromptSubmit","cwd":` + in + `,"prompt":"hello"}`, `"decision":"block"`, "deny-late:refused:a prompt could not be checked in 30ms"},
		{"claude-code", "", `{"hook_event_name":"PostToolUse","cwd":` + in + `,"tool_name":"Bash","tool_input":{"command":"ls"},"tool_response":{"stdout":"x"}}`, "", ""},
		{"copilot", "userPromptTransformed", `{"cwd":` + in + `,"transformedPrompt":"hello"}`, "", ""},
		// Codex keeps the text of a refused prompt, and a recap could send it.
		{"codex", "", `{"hook_event_name":"UserPromptSubmit","cwd":` + in + `,"prompt":"hello"}`, "Codex keeps the text of this prompt", "deny-late:refused:a prompt could not be checked in 30ms"},
	} {
		v := &slowVault{}
		out := Run(c.agent, []byte(c.event), Hint{Event: c.name}, v, policy)
		notes := strings.Join(v.notes, "\n")
		unfinished.Wait() // what was begun ends, and says nothing more
		switch {
		case c.want == "" && (out.Failed != "claimtag could not check this in 30ms" || len(out.Stdout) != 0):
			t.Errorf("%s %.60s: got %+v", c.agent, c.event, out)
		case c.want != "" && (!strings.Contains(string(out.Stdout), c.want) || !strings.Contains(string(out.Stdout), "could not be checked in 30ms") || out.Failed != ""):
			t.Errorf("%s %.60s: got %s %+v", c.agent, c.event, out.Stdout, out)
		}
		if notes != c.note {
			t.Errorf("%s %.60s: log %q", c.agent, c.event, notes)
		}
		if prompt := strings.Contains(c.note, "a prompt"); prompt != strings.Contains(string(out.Stdout), "start a new session") {
			t.Errorf("%s %.60s: the advice does not fit: %s", c.agent, c.event, out.Stdout)
		}
	}
}

// The system is asked for the home folders of a few other users only.
func TestOtherUsers(t *testing.T) {
	a := new(accounts)
	for _, name := range []string{"5", "1", "", "a b", "a/b", "$X", "-", "+x", strings.Repeat("a", 100)} {
		if a.home(name) != "" || len(a.dirs) != 0 {
			t.Errorf("%q was looked up", name)
		}
	}
	for i := 0; i < 50; i++ {
		a.home("nobody-of-this-name-" + string(rune('a'+i%26)) + string(rune('a'+i/26)))
	}
	if len(a.dirs) != maxAccounts {
		t.Errorf("%d names were looked up", len(a.dirs))
	}
	if me, err := user.Current(); err == nil && accountName.MatchString(me.Username) {
		if got := new(accounts).home(me.Username); got != me.HomeDir {
			t.Errorf("home folder of %s: %q", me.Username, got)
		}
	}
	var none *accounts
	if none.home("root") != "" {
		t.Error("a policy made by hand has no accounts")
	}
}

// walksHere finds the commands that go through the folder they run in, and those
// with a name that is one of a protected folder when they run in the home folder.
var walksHere = regexp.MustCompile(`(^|\W)\.(aws|ssh)\b|^(ls|rm|cat)( -\w+)? \.[as]?\*|^(find|rg|fd|tree|du|zip|cat \$\(find|gofmt -l \$\(find|javac -d out|grep -rn)|grep -rn|grep -r |\brg `)

const everyday = `
ls
ls *
ls -la
ls -la src/*
ls *.md
ls **/*.ts
cat *.md
cat src/*.go | head -50
rm -rf dist/*
rm -rf $BUILD_DIR/*
rm -rf "$tmp"/*
for f in *; do echo "$f"; done
for f in *.go; do gofmt -l "$f"; done
for f in "$dir"/*; do wc -l "$f"; done
for d in */; do (cd "$d" && ls); done
wc -l $(git ls-files '*.py')
git add .
git add *
git diff -- '*.go'
git log --oneline -5
git log --format='%h %s' | head
git checkout -b x && git commit -am "a * b"
git commit -m "fix: handle ** in patterns"
git ls-files | grep -v '\.md$' | xargs wc -l
grep -rn "TODO" src
grep -rn "a.*b" src/
grep -rnE "foo|bar" --include='*.ts' .
grep -rn "x" . | grep -v node_modules
grep -v '^#' config.ini
rg "func .*\(" -g '*.go'
rg -n "\* @param" src
find . -name '*.go' -not -path './vendor/*'
find . -type f -name "*.test.ts" | head
find src -name '*.py' -exec wc -l {} +
sed -n '1,200p' src/main.go
sed -i 's/a/b/g' src/*.ts
sed -E 's/(.*)=.*/\1/' .env.example
awk '{print $1 * 2}' data.txt
awk -F, '{s+=$3} END {print s}' x.csv
awk '/start/,/end/' file.txt
expr 2 \* 3
echo $((2 * 3))
echo "a * b"
echo '***'
echo "=== $x ==="
echo -e "\n\n*** done ***"
printf '%s\n' *
python3 -c "print(2 * 3)"
python3 -c "import glob; print(glob.glob('**/*.py', recursive=True))"
python3 -c "from os import *; print(getcwd())"
python3 - <<'EOF'\nimport json\nx = [i * 2 for i in range(3)]\nprint(*x)\nEOF
node -e "console.log(2 ** 8)"
node -e "const {a, ...b} = {a:1}; console.log(b)"
npm run build -- --filter=*
npm test -- --testPathPattern='.*auth.*'
npx eslint 'src/**/*.ts' --fix
npx prettier --write "**/*.{js,ts,json}"
npx tsc --noEmit
npx jest -t "adds .* numbers"
pnpm -r --filter './packages/*' build
yarn workspaces foreach -A run test
cargo test -- --nocapture
cargo build --release 2>&1 | tail -20
go test ./... 2>&1 | tail -20
go build ./... && go vet ./...
make -j$(nproc)
make clean all
docker ps -a --format '{{.Names}} {{.Status}}'
docker run --rm -v "$PWD":/app -w /app node:22 npm test
docker compose up -d && docker compose logs -f --tail=50
docker rmi $(docker images -q -f dangling=true)
kubectl get pods -A | grep -v Running
psql -c "SELECT * FROM users LIMIT 5"
psql -c 'SELECT count(*) FROM t WHERE a LIKE $$%x%$$'
sqlite3 app.db "select * from t;"
mysql -e "SHOW TABLES LIKE '%user%'"
curl -s https://example.com/api/v1/items | jq '.[] | .name'
curl -s 'https://example.com/?q=*&n=5'
jq '.dependencies | keys[]' package.json
jq -r '.scripts | to_entries[] | "\(.key)=\(.value)"' package.json
cat package.json | jq '.version'
cp -r src/* build/
cp ../shared/*.proto proto/
mv *.log logs/
mkdir -p a/{b,c}/d
tar czf out.tgz src/* README.md
tar -xzf pkg.tgz -C /tmp/x --strip-components=1
tar -xzf node.tgz -C ~/.local --strip-components=1
curl -fsSL https://example.com/x.tar.gz | tar xz -C "$HOME/.local"
for f in *.tgz; do tar xzf "$f" -C ~; done
zip -r out.zip . -x '*.git*'
chmod +x scripts/*.sh
chmod 644 *.txt
du -sh * | sort -h
du -sh */ 2>/dev/null
stat -c '%a %n' *
diff -r a b
diff <(ls a/*) <(ls b/*)
tail -f logs/*.log
head -c 100 /dev/urandom | base64
ps aux | grep '[n]ode'
kill $(lsof -t -i:3000)
env | sort
export X=$(cat VERSION)
[ -f x ] && echo yes
[[ $a == b* ]] && echo yes
case "$1" in *.go) echo go;; *) echo other;; esac
if [ -z "$(ls -A dist/* 2>/dev/null)" ]; then echo empty; fi
while read -r l; do echo "$l"; done < list.txt
cat > a.txt <<'EOF'\n* one\n* two\n** three\nEOF
cat <<EOF > README.md\n# Title\n\n| a | b |\n| --- | --- |\n| * | ** |\nEOF
apt list --installed 2>/dev/null | grep '^lib.*dev'
pip install -r requirements.txt
pip list | grep -i "^num.*"
pytest -k "test_* and not slow" -x
pytest tests/test_a.py::test_b[param-1]
black --check . && ruff check .
terraform plan -out=tfplan
ssh-keygen --help
git clone https://github.com/a/b.git /tmp/b
gh pr list --state open --json number,title
cd .. && ls *
cd ../.. && ls
cd "$(git rev-parse --show-toplevel)" && ls *
ls $HOME/projects
ls ~/projects/*
ls ../*
cat ../*/package.json
cat ../../README.md
cat $(find . -name '*.md' | head -3)
source venv/bin/activate && python -m pytest
. ./env.sh && make
xargs -n1 echo < files.txt
time ./run.sh *
./gradlew test --tests '*FooTest*'
mvn -q -Dtest='*IT' test
dotnet test --filter "FullyQualifiedName~Foo*"
flutter test test/*_test.dart
rsync -av --exclude='*.o' src/ /tmp/out/
ffmpeg -i in.mp4 -vf "scale=iw*2:ih*2" out.mp4
bc <<< "2 * 3"
date +%s
echo {1..5}
echo ${arr[*]}
echo "${arr[@]}"
echo ${x%.*}
echo ${x##*/}
basename "${f%.*}"
shopt -s globstar; ls **/*.js
perl -ne 'print if /a.*b/' x
tr -d '\r' < a > b
sort -t, -k2 *.csv
comm -13 <(sort a) <(sort b)
xxd -l 64 bin/*
openssl version
systemctl status nginx
crontab -l
history | tail
true
cat > src/A.java <<'EOF'\n/**\n * Adds two numbers.\n * @param a one\n */\nint add(int a, int b) { return a * b; }\nEOF
cat > a.c <<'EOF'\n/* a comment */\n#include <stdio.h>\nint *p = &x; // *p\nEOF
cat > a.css <<EOF\n* { margin: 0 }\na[href^="/"] > * {}\n/* end */\nEOF
cat > .gitignore <<'EOF'\n*.log\n/dist/*\n!.env.example\n.*\n**/*.tmp\nEOF
cat > Makefile <<'EOF'\nall: *.o\n\tcc -o $@ $^\n.PHONY: all\n%.o: %.c\nEOF
cat >> crontab.txt <<EOF\n*/5 * * * * /usr/local/bin/x\n0 3 * * * y\nEOF
cat <<-EOF\n\tindented * text\n\tEOF
cat <<'EOF' | psql\nSELECT * FROM t WHERE a ~ '^[a-z0-9_-]+$';\nEOF
psql <<EOF\n\\d+ *\nselect a.* from a join b on a.id = b.id;\nEOF
python3 <<'EOF'\nimport re\nprint(re.sub(r'.*/', '', 'a/b'))\nx = 2 ** 8\nprint(*[1, 2], **{})\nEOF
node <<'EOF'\nconst r = /^\/api\/.*\/[a-z]+$/;\nexport * from './a';\nEOF
bash <<'EOF'\nset -e\nfor f in src/*.go; do echo "$f"; done\nEOF
tee notes.md <<'EOF'\n- **bold** and *italic*\n- [x] done\n- [ ] open\nEOF
echo '*/5 * * * * job' | crontab -
echo "$(cat VERSION)-*"
echo "[1/3] building"
echo "[ok] *all* tests passed"
echo -n "? "
echo "a?b=c&d=[1]"
echo "SELECT a.*, b.* FROM a, b" > q.sql
grep -E '^[a-z0-9_-]+$' names.txt
grep -E "^\s*(import|from) .*" src/a.py
grep -oP '(?<=").*?(?=")' x.json
grep -oE '[0-9]+\.[0-9]+\.[0-9]+' VERSION
grep -c '^\[' x.ini
grep -n '\[\[' README.md
grep -rn --include='*.{ts,tsx}' 'useState' src
grep -L 'x' src/*.py
egrep '^(\+|-)[^+-]' diff.txt
sed -n '/^## \[1\.2\]/,/^## \[/p' CHANGELOG.md
sed 's#^.*/##' files.txt
sed -i.bak -e 's/\s*$//' -e '/^$/d' a.txt
sed 's/[^a-z]*//g; s/.*=//' x
awk -F'[ ,]' '{print $NF}' x
awk '{a[$1]++} END {for (k in a) print k, a[k]}' x
awk 'NR==FNR{a[$0];next} !($0 in a)' a b
perl -pe 's/(\w+)\s*=\s*(.*)/$2=$1/' x
perl -0777 -ne 'print $1 if /\/\*(.*?)\*\//s' a.c
tr '[:upper:]' '[:lower:]' < a
cut -d: -f1 /etc/passwd
find . -name "*.pyc" -delete
find . -path ./node_modules -prune -o -name '*.js' -print
find . -regex '.*\.\(c\|h\)'
find build -maxdepth 1 -type d ! -name '.*'
fd '.*\.rs$' src
rg --files -g '!*.min.js' src
rg -o '\b[A-Z]{2,}\b' docs
rg '^\s*//.*' src
git log --grep='.*fix.*' --oneline
git tag -l 'v1.*'
git branch --list 'feature/*'
git diff HEAD~1 -- '*.lock' ':!*.md'
git for-each-ref --format='%(refname:short)' refs/heads/*
git commit -F - <<'EOF'\nfix: a * b\n\n* one\n* two\nEOF
git rebase -i HEAD~3
git push origin 'refs/tags/v*'
git config --get-regexp '^alias\..*'
gh api 'repos/{owner}/{repo}/pulls?state=all' --jq '.[].title'
gh run list --json status --jq '.[] | select(.status=="done")'
gh pr create --title "a * b" --body "* one\n* two"
curl -X POST -d '{"q":"*:*"}' http://localhost:9200/_search
curl -g 'http://localhost/[a]/*'
curl -sSf 'https://example.com/a[1-3].txt' -O
wget -q -A '*.pdf' -r -l1 https://example.com/
jq '.[0:3]' x.json
jq '.a[]?.b // "none"' x.json
jq 'with_entries(select(.key | test("^a.*")))' x.json
yq '.services.*.image' docker-compose.yml
aws s3 ls s3://bucket/a/*
aws ec2 describe-instances --query 'Reservations[*].Instances[*].[InstanceId]'
aws logs filter-log-events --filter-pattern '[a, b=5*]'
gcloud compute instances list --filter='name:web-*'
kubectl get pods -o jsonpath='{.items[*].metadata.name}'
kubectl logs -l 'app in (a,b)' --tail=10
helm template . --set 'a[0].b=c'
docker image ls 'app*'
docker exec db psql -U app -c 'SELECT * FROM t'
docker build -t a:b . --build-arg X=*
docker cp x:/app/. out/
docker cp web:/etc/nginx/nginx.conf .
git ls-files | xargs grep -n x
git ls-files -z | tar -czT - --null -f out.tgz
cp -r /usr/share/doc/x .
rsync -a host:x/ .
scp -r host:x .
kubectl cp ns/pod:/tmp/x.log ./x.log
aws s3 sync dist/ s3://bucket/a --delete
aws s3 cp --recursive dist s3://bucket/a
python3 -m zipfile -l dist/x.whl
rclone ls remote:a
gzip -kr dist
grep -d skip x *
grep -1 -i needle src/a.go
zip -9r out.zip dist
redis-cli KEYS '*'
redis-cli --scan --pattern 'user:*'
mongosh --eval 'db.a.find({b: /.*x.*/})'
clickhouse-client -q "SELECT * EXCEPT(a) FROM t"
terraform state list 'module.*'
ansible all -m shell -a 'ls *'
npm ls --depth=0 2>/dev/null | grep '^[├└]'
npm run lint -- 'src/**/*.{ts,tsx}'
npx vitest run src/**/*.test.ts
npx tsx -e "import * as a from './a'; console.log(a)"
npx playwright test --grep "@smoke|.*login.*"
npx rimraf 'dist/**' '*.tsbuildinfo'
npx glob '**/*.md'
node --test 'test/**/*.test.js'
node -p "[1,2,3].map(x => x ** 2)"
deno run -A main.ts *
bun test --timeout 5000 ./src/*
go test -run 'Test.*Foo' ./...
go test -bench='.*' ./x
go list -f '{{range .Imports}}{{.}} {{end}}' ./...
go run ./cmd/x -glob '*.go'
gofmt -l $(find . -name '*.go')
cargo test 'mod::*'
rustfmt --check src/**/*.rs
python -m unittest discover -p 'test_*.py'
python -c 'print("*" * 40)'
python -c "print('-' * 10, '[ok]')"
python manage.py shell -c "from a.models import *; print(A.objects.filter(b__regex=r'^.*$').count())"
pytest -k 'a and not (b or c*)' --ignore-glob='*_slow.py'
ruff check --select 'E*,F*' .
mypy --exclude '.*/migrations/.*' .
isort --skip-glob '**/x/*' .
pip install 'pkg[extra]>=1.0,<2.*'
poetry add 'x@^1.*'
uv pip install -e '.[dev]'
ruby -e 'puts Dir["*.rb"]'
bundle exec rspec 'spec/**/*_spec.rb'
php -r 'print_r(glob("*.php"));'
java -cp 'lib/*:.' Main
javac -d out $(find src -name '*.java')
gradle test --tests 'com.x.*Test'
dotnet test --filter 'Name~A*'
swift test --filter '.*Tests/.*'
xcodebuild test -only-testing:'A/B*'
make -n 2>&1 | grep '^gcc.*-o'
cmake --build build -- -j4
ls [A-Z]*
ls -d */ | wc -l
ls src/{a,b}/*.ts
ls build?/
ls -1 !(*.md)
cp -v {a,b,c}.txt backup/
cp .env.example .env.test
rm -f *.tmp *.bak
rm -f ./*.o
rename 's/\.htm$/.html/' *.htm
for i in {1..3}; do echo $((i * 2)); done
for f in **/*.go; do :; done
while IFS=, read -r a b; do echo "$a * $b"; done < x.csv
until curl -sf localhost:3000; do sleep 1; done
if [[ "$x" =~ ^[0-9]+$ ]]; then echo n; fi
if [ $((a % 2)) -eq 0 ]; then echo even; fi
[[ -n ${a[0]} ]] && echo "${a[@]:1}"
case $x in a*|b?) echo 1 ;; [0-9]*) echo 2 ;; *) echo 3 ;; esac
x=(*.txt); echo "${#x[@]}"
x=${y//\*/-}
x="${y:-*}"
arr=($(ls *.md))
set -o pipefail; false | true; echo $?
trap 'rm -f "$t"/*' EXIT
export PATH="$PWD/bin:$PATH"
source .venv/bin/activate && which python
command -v node >/dev/null 2>&1 || echo missing
printf '%-10s|%5d\n' a 1
printf '* %s\n' a b
date '+%Y-%m-%d %H:%M'
seq 1 10 | paste -sd+ | bc
xargs -I{} sh -c 'echo {}' < x
parallel echo ::: a b c
tail -n +2 x.csv | cut -d, -f2
sort -t$'\t' -k2,2n x.tsv | uniq -c | sort -rn | head
diff -u <(jq -S . a.json) <(jq -S . b.json)
watch -n1 'ls *.log'
ssh host 'ls /var/log/*.log'
ssh host "docker ps --format '{{.Names}}'"
scp host:/tmp/*.txt .
tar --exclude='*.o' -cf x.tar src
unzip -l a.zip '*.txt'
7z l a.7z
strings bin/x | grep -i '.*version.*'
nm -C lib/*.a | grep ' T '
ldd bin/* 2>/dev/null
file *
wc -c < a
tree -L 2 -I 'node_modules|*.pyc'
less +G logs/*.log
stat -f '%z' *
lsof -i :3000
ps -eo pid,cmd | grep -v '\[.*\]'
journalctl -u nginx --since '1 hour ago' | grep '.*error.*'
top -bn1 | head
nproc
uname -a
whoami && id
echo $PATH | tr ':' '\n'
echo ~
echo $HOME
cd ~/projects/app && ls *.json
cat ~/.bashrc
cat ~/.config/nvim/init.lua
ls ~/.config
ls -la ~/.cache/*
ls ~/.local/bin/*
cat ~/.gitconfig
cat ~/.npmrc.example
echo .aws >> .gitignore
cat .npmrc
cat packages/app/.npmrc
echo "registry=https://registry.npmjs.org/" > .npmrc
cp .npmrc .npmrc.bak && cp .npmrc packages/app/
cp .npmrc ~/backup/
git add .npmrc .gitignore
grep -rn registry --include=.npmrc src
cd "$(git rev-parse --show-toplevel)" && cat .npmrc
cd "$DIR" && cat .npmrc
cd packages/app && npm install --userconfig .npmrc
docker build --secret id=npmrc,src=.npmrc .
node -e "console.log(require('fs').readFileSync('.npmrc', 'utf8'))"
npm config list && npm config get registry
gh auth status && gh pr list
git config --global credential.helper store
ls ~/.cargo/bin
ls -R ~/.cargo/registry/src | head
grep -rn "fn main" ~/.cargo/registry/src
rg derive ~/.cargo
find ~/.cargo -name '*.rs' | head
ls ~/.config && ls -la ~/.config/gh
ls ~/.claude ~/.codex
find ~/.claude -name '*.md' | head
git commit -m "keep ~/.ssh out" &> /tmp/out
npm test &> test.log
diff <(git show HEAD:go.mod) go.mod
grep -rn TODO (git ls-files src)
cat (ls -t src | head -1)
tee >(wc -l) < README.md
find ~/.claude -name '*.md' | xargs cat
find ~/.claude -name 'SKILL.md' -exec head -5 {} +
find . -name '*.go' | xargs cat
find . -type f | xargs sed -i 's/a/b/'
grep -rh TODO src
grep -rhoE '[a-z]+' src | sort | uniq -c
rg -I --no-heading TODO
git ls-files | xargs cat | wc -l
grep -rl hooks ~/.claude
cat ~/.claude/settings.json ~/.codex/config.toml
cp -r ~/.claude/skills .claude/
cat ~/.gitconfig
tail -5 ~/.bashrc ~/.zshrc
echo 'export PATH="$HOME/bin:$PATH"' >> ~/.bashrc
echo .bash_history >> .gitignore
echo .netrc >> .gitignore
history | tail
gpg --list-keys && ls ~/.gnupg
az account show
kubectl --kubeconfig ~/.kube/config get pods
KUBECONFIG=$HOME/.kube/config helm list
cat ~/.docker/config.json
mysql --defaults-file=~/.my.cnf -e 'show tables'
curl -n https://example.com/x
rm -rf ~/.cache/*
du -sh ~/.cache ~/.cargo
pass ls
echo '/.aws' >> .gitignore
echo ".ssh/" >> .dockerignore
git commit -m 'ignore .ssh and .aws'
git commit -am "Keep .aws out of the image"
grep -rn .aws docs/
rg -F .ssh src
grep '.*ssh' x.log
grep -E '.*aws' x.log
grep -v '.*/.ssh/' files.txt
ls .a*
ls .g*
git add .g*
rm -f .s*
ls -d .*
ls -la .aws-sam .sshd-test
cat .awsignore
docker run --rm -v "$PWD":/app -w /app node:22 npm test
docker cp x:/.aws-lambda-rie/x .
curl -s https://example.com/.ssh/x
sed "s/^$A.*/y/" a
sed "s/$A.*/$B/" a
node -e 'console.log("a.b".replace(/.\s*/g, "x"))'
node -e "const m = /.*s.*/.exec('x'); console.log(m)"
echo "~5 minutes, ~10 MB"
files=(a.txt b.txt); cat "${files[@]}" > out
(cd docs && ls) > out 2>&1
if (cd docs && ls) > out; then cat README.md; fi
if ! (cd docs; ls) >/dev/null; then echo no; fi
case $1 in a) ls > out;; b) ls < README.md;; esac
case $1 in (a) ls > out;; (b) ls;; esac
build() { npm run build > out; }; build
diff <(ls src) <(ls docs) > out
ls *.(js|ts) > out
cat <<< (a b) > out
echo $((2 * (3 + 4))) > out
echo (a > out
git branch --merged | grep -v main | xargs -n 1 git branch -d
find src -name '*.go' | while read f; do wc -l "$f"; done
find . -name '*.go' -print0 | while IFS= read -r -d '' f; do gofmt -l "$f"; done
git ls-files | xargs -I{} sh -c 'head -n 1 {}'
git ls-files '*.sh' | xargs -I % sh -c 'echo %; bash -n %'
ls -d src/*/ | while read d; do (cd "$d" && git status -s); done
find ~/src -maxdepth 2 -name package.json | while read f; do grep -H version "$f"; done
find ~/src -maxdepth 1 -type d | while read d; do grep -rn TODO "$d"; done
echo src test | xargs -n1 -I{} sh -c 'grep -rn TODO {}'
printf '%s\n' src test | xargs -I{} sh -c 'cd {} && ls'
bash -c 'cd "$1" && grep -rn TODO .' _ ~/src
sh -c 'grep -rn "$1" src' _ TODO
while read -r line; do echo "$line"; done < README.md
while IFS= read -r f; do grep -c x "$f"; done <<'EOF'\nsrc/a.go\nsrc/b.go\nEOF
cat hosts.txt | while read h; do ping -c 1 $h; done
find ~/src -type f -name '*.log' | while read f; do rm "$f"; done
realpath src | xargs ls
{ echo a; echo b; } | sort
{ls -la src} | head
(cd src && ls) | xargs grep -n foo
{ echo '# Keys are in ~/.ssh'; cat README.md; } | tee docs/notes.md
{ echo "# Keys are in ~/.ssh"; cat README.md; } | tee docs/notes.md
(echo "~/.aws is not touched"; git log --oneline) | head
for f in src/*.go; do echo $f; done | xargs grep -rn foo
cd ~/src && for i in a b; do echo $i; done | xargs -I{} grep -rn foo app
for d in src docs; do echo $d; done | while read -r d; do grep -rn foo "$d"; done
git diff --name-only | while read -r f; do grep -rn foo "$f"; done
if [ -d src ]; then echo src; fi | xargs grep -rn foo
{ echo "$HOME is home"; ls; } | grep home
echo "src docs" | tr ' ' '\n' | while read -r d; do (cd "$d" && grep -rn foo .); done
find src -name '*.go' | while read -r f; do cat "$f"; done
read -r -p "Go on? " answer; [ "$answer" = y ] && grep -rn foo src
read -p "Go on? " answer; [ "$answer" = y ] && npm publish --dry-run
echo "v1.2.3" | read tag; git tag "$tag"
curl -s https://example.com/list | while read u; do curl -sO "$u"; done
docker ps -q | xargs -I{} sh -c 'docker inspect {} | grep IPAddress'
npm ls --depth=0 | tail -n +2 | while read l; do echo "${l#* }"; done
echo wow!\ngit commit -m "it's\nfine" && ls src
echo "a) one\nb) two" > out; grep -rn 'x y' src
`
