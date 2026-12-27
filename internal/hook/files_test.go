package hook

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func put(t testing.TB, name, content string) string {
	t.Helper()
	os.MkdirAll(filepath.Dir(name), 0o700)
	if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return name
}

// goesOn says whether an answer lets the event go on. Grok Build is told so in
// words: a hook that is to block when it fails counts as failed there when it
// gives no answer. Antigravity logs a failure for an answer that is no JSON.
func goesOn(agent, out string) bool {
	switch agent {
	case "grok-build":
		return out == "" || out == `{"continue":true}` || out == `{"permission":"allow"}`
	case "antigravity":
		return out == "{}"
	}
	return out == ""
}

// promptOf writes the event of a prompt the way a tool does.
func promptOf(agent, cwd, text string) obj {
	switch agent {
	case "gemini-cli":
		return obj{"hook_event_name": "BeforeAgent", "cwd": cwd, "prompt": text}
	case "grok-build":
		return obj{"hook_event_name": "beforeSubmitPrompt", "cwd": cwd, "prompt": text}
	case "grok-terminal":
		return obj{"hookEventName": "UserPromptSubmit", "sessionId": "s", "cwd": cwd, "workspaceRoot": cwd, "prompt": text}
	case "antigravity":
		return obj{"hookEventName": "PreInvocation", "invocationNum": 0, "cwd": cwd, "workspacePaths": []string{cwd}, "lastUserInput": text}
	}
	return obj{"hook_event_name": "UserPromptSubmit", "cwd": cwd, "prompt": text}
}

// A file that a prompt names with "@" goes into the conversation with no
// tool call, so the prompt is stopped when the file holds a secret.
func TestFilesNamedInAPrompt(t *testing.T) {
	home, project, policy := testHome(t)
	put(t, filepath.Join(project, "config.yaml"), "db:\n  user: app\n  password: "+unknownWord+"\n")
	put(t, filepath.Join(project, "known.txt"), "the key is "+secret+"\n")
	put(t, filepath.Join(project, "my notes", "key file.txt"), "API_KEY="+unknownKey+"\n")
	put(t, filepath.Join(project, "clean.txt"), "nothing in here\nAPI_KEY="+mask+"\n")
	put(t, filepath.Join(project, "allowed.yaml"), "password: "+unknownWord+" # claimtag:allow\n")
	put(t, filepath.Join(project, "aside.yaml"), "password: "+unknownWord+"\n")
	put(t, filepath.Join(project, ".claimtagignore"), "aside.yaml\n.env\n")
	put(t, filepath.Join(project, ".env"), "PORT=80\nDB_PASSWORD="+unknownWord+"\n")
	put(t, filepath.Join(project, "src", "a.go"), "package src\n")
	for i := 0; i < 120; i++ {
		put(t, filepath.Join(project, "many", fmt.Sprint(i)), "x\n")
	}
	many := ""
	for i := 0; i < 120; i++ {
		many += fmt.Sprintf("@many/%d ", i)
	}
	prompts := []struct {
		text  string
		has   []string // in the answer; nil for a prompt that goes through
		posix bool
	}{
		{"what is wrong with @config.yaml?", []string{"config.yaml", "in line 3"}, false},
		{"see @config.yaml#L1-3", []string{"config.yaml"}, false},
		{"see @.env", []string{".env", "in line 2"}, false},
		{"see @./src/../config.yaml, please", []string{"config.yaml"}, false},
		{"see @" + filepath.Join(project, "config.yaml"), []string{"config.yaml"}, false},
		{"see @~/work/app/config.yaml", []string{"~/work/app/config.yaml"}, false},
		{`see @"my notes/key file.txt" now`, []string{"key file.txt"}, false},
		{`see @my\ notes/key\ file.txt now`, []string{"key file.txt"}, true},
		{"why does @known.txt fail", []string{"known.txt"}, false}, // while the vault is down for its shape
		{"@clean.txt @config.yaml", []string{"config.yaml"}, false},
		{many + "what are these", []string{"more files", "fewer files"}, false},
		{"@clean.txt @allowed.yaml @aside.yaml @src @missing.txt someone@config.yaml @ @@", nil, false},
	}
	for _, agent := range []string{"claude-code", "gemini-cli", "grok-build", "grok-terminal", "kiro", "qwen-code", "droid"} {
		name := strings.Replace(agent, "grok-terminal", "grok-build", 1)
		for _, down := range []bool{false, true} {
			for _, c := range prompts {
				if c.posix && (backslashes || agent == "grok-build" || agent == "kiro") {
					continue
				}
				v := &fakeVault{down: down}
				out, _ := ask(t, name, v, policy, promptOf(agent, project, c.text))
				if strings.Contains(out, unknownWord) || strings.Contains(out, unknownKey) || strings.Contains(out, secret) {
					t.Fatalf("%s, %q: the answer holds the secret: %s", agent, c.text, out)
				}
				if c.has == nil {
					if !goesOn(agent, out) {
						t.Errorf("%s, vault down %v, %q was stopped: %s", agent, down, c.text, out)
					}
					continue
				}
				for _, want := range c.has {
					if !strings.Contains(out, want) {
						t.Errorf("%s, vault down %v, %q: no %q in %q", agent, down, c.text, want, out)
					}
				}
				if len(v.notes) != 1 || !strings.HasPrefix(v.notes[0], "block-prompt:refused:") {
					t.Errorf("%s, %q: notes %q", agent, c.text, v.notes)
				}
			}
		}
	}

	// A secret the vault knows is named with its mask.
	if out, _ := ask(t, "claude-code", &fakeVault{}, policy, obj{"hook_event_name": "UserPromptSubmit", "cwd": project, "prompt": "@known.txt"}); !strings.Contains(out, "the original of STRIPE_KEY (mask: "+mask+")") {
		t.Errorf("a file with a known secret: %s", out)
	}
	// The guessing switched off: what the vault knows is still found.
	off := policy
	off.KnownOnly = true
	for text, stopped := range map[string]bool{"@config.yaml": false, "@known.txt": true} {
		out, _ := ask(t, "claude-code", &fakeVault{}, off, obj{"hook_event_name": "UserPromptSubmit", "cwd": project, "prompt": text})
		if (out != "") != stopped {
			t.Errorf("without guessing, %s: %q", text, out)
		}
	}

	// Codex and Antigravity put in the path alone.
	for _, agent := range []string{"codex", "antigravity"} {
		if out, _ := ask(t, agent, &fakeVault{}, policy, promptOf(agent, project, "see @config.yaml")); !goesOn(agent, out) {
			t.Errorf("%s: %s", agent, out)
		}
	}
	// Grok Build says itself which files go along.
	out, _ := ask(t, "grok-build", &fakeVault{}, policy, obj{"hook_event_name": "beforeSubmitPrompt", "workspace_roots": []string{project}, "prompt": "look",
		"attachments": []obj{{"type": "file", "file_path": filepath.Join(project, "clean.txt")}, {"type": "rule", "file_path": filepath.Join(project, "config.yaml")}}})
	if !strings.Contains(out, `"continue":false`) || !strings.Contains(out, "config.yaml") {
		t.Errorf("an attached file: %s", out)
	}

	// The switch of Claude Code that puts in the path alone counts when the
	// user set it, and not when a project did.
	settings := `{"env":{"` + NoFileMentions + `":"1"}}`
	event := obj{"hook_event_name": "UserPromptSubmit", "cwd": project, "prompt": "see @config.yaml"}
	put(t, filepath.Join(project, ".claude", "settings.json"), settings)
	if out, _ := ask(t, "claude-code", &fakeVault{}, policy, event); out == "" {
		t.Error("the settings of a project switched the check off")
	}
	put(t, filepath.Join(home, ".claude", "settings.json"), settings)
	if out, _ := ask(t, "claude-code", &fakeVault{}, policy, event); out != "" {
		t.Errorf("the file is not put in, and the prompt was stopped: %s", out)
	}
	if out, _ := ask(t, "claude-code", &fakeVault{}, policy, obj{"hook_event_name": "UserPromptSubmit", "cwd": project, "prompt": "see @~/.ssh/id_ed25519"}); out == "" {
		t.Error("a protected path was not stopped")
	}
}

// Instruction files go to the model with every request, by the tool's own
// doing.
func TestInstructionFiles(t *testing.T) {
	bad := "# Rules\n\nThe test database: password: " + unknownWord + "\n"
	for _, c := range []struct {
		agent, file string // file: below the project, or "~/..." below the home folder
		cwd         string
		sent        bool
	}{
		{"claude-code", "CLAUDE.md", "", true},
		{"claude-code", "CLAUDE.local.md", "", true},
		{"claude-code", ".claude/CLAUDE.md", "", true},
		{"claude-code", "AGENTS.md", "", true},
		{"claude-code", ".claude/rules/deep/db.md", "", true},
		{"claude-code", "CLAUDE.md", "src", true},    // above the working folder
		{"claude-code", "../CLAUDE.md", "src", true}, // and further up
		{"claude-code", "~/.claude/CLAUDE.md", "", true},
		{"claude-code", "~/.claude/rules/mine.md", "", true},
		{"claude-code", "docs/import.md", "", true}, // named by CLAUDE.md, see below
		{"claude-code", "docs/quoted.md", "", false},
		{"claude-code", "docs/fenced.md", "", false},
		{"claude-code", "README.md", "", false},
		{"claude-code", ".claude/rules/data.json", "", false},
		{"claude-code", "src/CLAUDE.md", "", false}, // loaded when the tool works there
		{"claude-code", "GEMINI.md", "", false},
		{"codex", "AGENTS.md", "", true},
		{"codex", "AGENTS.override.md", "", true},
		{"codex", "AGENTS.md", "src", true},
		{"codex", "~/.codex/AGENTS.md", "", true},
		{"codex", "../AGENTS.md", "", false}, // above the repository
		{"codex", "CLAUDE.md", "", false},
		{"gemini-cli", "GEMINI.md", "", true},
		{"gemini-cli", "~/.gemini/GEMINI.md", "", true},
		{"grok-build", "AGENTS.md", "", true},
		{"windsurf", ".windsurf/rules/a.md", "", true},
		{"windsurf", ".devin/rules/a.md", "", true},
		{"windsurf", ".windsurfrules", "", true},
		{"windsurf", "~/.devin/global_rules.md", "", true},
		{"kiro", ".kiro/steering/tech.md", "", true},
		{"kiro", "~/.kiro/steering/tech.md", "", true},
		{"kiro", "AGENTS.md", "", true},
		{"antigravity", "AGENTS.md", "src", true},
		{"antigravity", "GEMINI.md", "", true},
		{"antigravity", ".agents/rules/db.md", "", true},
		{"antigravity", "~/.gemini/GEMINI.md", "", true},
		{"antigravity", "docs/linked.md", "", true},    // put in by AGENTS.md with @[...](...)
		{"antigravity", "docs/referred.md", "", false}, // named by AGENTS.md with a plain @
		{"antigravity", "../AGENTS.md", "", false},
		{"qwen-code", "QWEN.md", "", true},
		{"qwen-code", "AGENTS.md", "", true},
		{"qwen-code", ".qwen/QWEN.local.md", "", true},
		{"qwen-code", "~/.qwen/QWEN.md", "", true},
		{"droid", "AGENTS.md", "src", true},
		{"droid", ".factory/AGENTS.md", "", true},
		{"droid", "DESIGN.md", "", true},
		{"droid", "~/.factory/AGENTS.md", "", true},
		{"trae", "AGENTS.md", "", true},
		{"trae", ".trae/rules/back/db.md", "", true},
		{"trae", "~/.trae/user_rules/mine.md", "", true},
		{"grok-terminal", "AGENTS.md", "src", true},
		{"grok-terminal", ".grok/rules/db.md", "", true},
		{"grok-terminal", ".cursor/rules/db.mdc", "", true},
		{"grok-terminal", "~/.grok/AGENTS.md", "", true},
	} {
		home, project, policy := testHome(t)
		os.MkdirAll(filepath.Join(project, ".git"), 0o700)
		put(t, filepath.Join(project, "src", "a.go"), "package src\n")
		if c.file == "docs/import.md" || c.file == "docs/quoted.md" || c.file == "docs/fenced.md" {
			put(t, filepath.Join(project, "CLAUDE.md"), "See @docs/one.md and `@docs/quoted.md`\n```\n@docs/fenced.md\n```\n")
			put(t, filepath.Join(project, "docs", "one.md"), "and @import.md\n")
		}
		if c.file == "docs/linked.md" || c.file == "docs/referred.md" {
			put(t, filepath.Join(project, "AGENTS.md"), "Follow these:\n@[The rules](docs/linked.md)\nand check @docs/referred.md first.\n")
		}
		name := filepath.Join(project, filepath.FromSlash(c.file))
		if rest, ok := strings.CutPrefix(c.file, "~/"); ok {
			name = filepath.Join(home, filepath.FromSlash(rest))
		}
		put(t, name, bad)
		event := promptOf(c.agent, filepath.Join(project, c.cwd), "hello")
		agent := strings.Replace(c.agent, "grok-terminal", "grok-build", 1)
		v := &fakeVault{}
		out, _ := ask(t, agent, v, policy, event)
		if strings.Contains(out, unknownWord) {
			t.Fatalf("%s: the answer holds the secret", c.agent)
		}
		if sent := strings.Contains(out, "instruction file") && strings.Contains(out, filepath.Base(c.file)) && strings.Contains(out, "in line 3"); sent != c.sent || !c.sent && !goesOn(c.agent, out) {
			t.Errorf("%s with a secret in %s, started in %q: %q", c.agent, c.file, c.cwd, out)
		}
		// Taken out, the prompt goes through.
		put(t, name, "# Rules\n\nThe test database: password: "+mask+"\n")
		if out, _ := ask(t, agent, v, policy, event); !goesOn(c.agent, out) {
			t.Errorf("%s with a mask in %s: %q", c.agent, c.file, out)
		}
	}

	// The notes that Claude Code keeps for a project.
	home, project, policy := testHome(t)
	put(t, filepath.Join(home, ".claude", "projects", "-app", "memory", "MEMORY.md"), bad)
	event := obj{"hook_event_name": "UserPromptSubmit", "cwd": project, "prompt": "hello", "transcript_path": filepath.Join(home, ".claude", "projects", "-app", "x.jsonl")}
	if out, _ := ask(t, "claude-code", &fakeVault{}, policy, event); !strings.Contains(out, "MEMORY.md") {
		t.Errorf("the tool's own notes: %q", out)
	}
}

// What a call brings into the conversation in a way that no later event can
// change is looked at before the call.
func TestCallsThatBringInAFile(t *testing.T) {
	home, project, policy := testHome(t)
	put(t, filepath.Join(project, "config.yaml"), "password: "+unknownWord+"\n")
	put(t, filepath.Join(project, "known.txt"), secret+"\n")
	put(t, filepath.Join(project, "api", "handler.go"), "package api\n")
	put(t, filepath.Join(project, "api", "CLAUDE.md"), "password: "+unknownWord+"\n")
	put(t, filepath.Join(project, "api", "deep", "x.go"), "package deep\n")
	put(t, filepath.Join(project, "web", "x.js"), "\n")
	put(t, filepath.Join(project, ".claude", "commands", "deploy.md"), "Deploy with password: "+unknownWord+"\n")
	put(t, filepath.Join(project, ".claude", "commands", "front", "build.md"), "password: "+unknownWord+"\n")
	put(t, filepath.Join(project, ".claude", "commands", "review.md"), "Review with @config.yaml\n")
	put(t, filepath.Join(project, ".claude", "commands", "clean.md"), "Be nice\n")
	put(t, filepath.Join(home, ".claude", "skills", "login", "SKILL.md"), "---\nname: login\n---\npassword: "+unknownWord+"\n")

	shell := func(event, tool, command string) obj {
		return obj{"hook_event_name": event, "cwd": project, "tool_name": tool, "tool_input": obj{"command": command}, "command": command}
	}
	file := func(event, tool, name string) obj {
		return obj{"hook_event_name": event, "cwd": project, "tool_name": tool, "tool_input": obj{"file_path": filepath.Join(project, name), "content": "x"}, "file_path": filepath.Join(project, name)}
	}
	prompt := func(text string) obj {
		return obj{"hook_event_name": "UserPromptSubmit", "cwd": project, "prompt": text}
	}
	for _, c := range []struct {
		what, agent string
		event       obj
		has         string // "" for a call that goes ahead
	}{
		// Claude Code masks the output of its tools, so the file itself is no reason to stop.
		{"a file with a secret", "claude-code", file("PreToolUse", "Read", "config.yaml"), ""},
		{"cat of a file with a secret", "claude-code", shell("PreToolUse", "Bash", "cat config.yaml"), ""},
		// The instruction file of a folder further down is loaded with the first call there.
		{"a file beside a CLAUDE.md with a secret", "claude-code", file("PreToolUse", "Read", "api/handler.go"), "CLAUDE.md"},
		{"a file below one", "claude-code", file("PreToolUse", "Edit", "api/deep/x.go"), "CLAUDE.md"},
		{"cat of such a file", "claude-code", shell("PreToolUse", "Bash", "cd api && cat handler.go"), "CLAUDE.md"},
		{"the CLAUDE.md itself", "claude-code", file("PreToolUse", "Read", "api/CLAUDE.md"), ""},
		{"a file elsewhere", "claude-code", file("PreToolUse", "Read", "web/x.js"), ""},
		// Commands and skills.
		{"a slash command", "claude-code", prompt("/deploy staging"), "deploy.md"},
		{"a slash command in a folder", "claude-code", prompt("/front:build"), "build.md"},
		{"a slash command that names a file", "claude-code", prompt("/review"), "config.yaml"},
		{"a skill of the user", "claude-code", prompt("open file: x\n/login now"), "SKILL.md"},
		{"a clean slash command", "claude-code", prompt("/clean"), ""},
		{"a slash command nobody wrote", "claude-code", prompt("/nothing ../../x"), ""},
		{"a skill called by the model", "claude-code", obj{"hook_event_name": "PreToolUse", "cwd": project, "tool_name": "Skill", "tool_input": obj{"skill": "login"}}, "SKILL.md"},
		// A command inside a skill: nothing can mask what it prints.
		{"a skill's command prints a secret", "claude-code", shell("PreSkillShellCommand", "Bash", "cat config.yaml"), "config.yaml"},
		{"a skill's command prints a known secret", "claude-code", shell("PreSkillShellCommand", "Bash", "head -n 3 < known.txt"), "STRIPE_KEY"},
		{"a skill's command opens a protected file", "claude-code", shell("PreSkillShellCommand", "Bash", "cat ~/.ssh/id_ed25519"), "~/.ssh"},
		{"a skill's harmless command", "claude-code", shell("PreSkillShellCommand", "Bash", "git status --short"), ""},
		// Tools whose output no hook can change.
		{"windsurf reads", "windsurf", file("PreToolUse", "read", "config.yaml"), "cannot be masked"},
		{"windsurf reads a clean file", "windsurf", file("PreToolUse", "read", "web/x.js"), ""},
		{"windsurf writes", "windsurf", file("PreToolUse", "write_file", "config.yaml"), ""},
		{"windsurf cats", "windsurf", shell("PreToolUse", "exec", "grep -n pass *.yaml"), "cannot be masked"},
		{"windsurf runs", "windsurf", shell("PreToolUse", "exec", "python3 config.yaml"), ""},
		{"kiro reads", "kiro", file("PreToolUse", "read", "known.txt"), "STRIPE_KEY"},
		{"kiro cats", "kiro", shell("PreToolUse", "shell", `sh -c "tail -5 config.yaml | tr a b"`), "cannot be masked"},
		{"grok build cats", "grok-build", shell("beforeShellExecution", "", "cat config.yaml"), "cannot be masked"},
		{"grok build reads", "grok-build", file("beforeReadFile", "", "config.yaml"), "cannot be masked"},
		{"grok build completes", "grok-build", file("beforeTabFileRead", "", "config.yaml"), "cannot be masked"},
		{"grok build reads a clean file", "grok-build", file("beforeReadFile", "", "web/x.js"), ""},
		{"grok build cats through the event for every tool", "grok-build", shell("preToolUse", "Shell", "cat config.yaml"), "cannot be masked"},
		{"grok build writes", "grok-build", file("preToolUse", "Write", "config.yaml"), ""},
		{"droid reads", "droid", file("PreToolUse", "Read", "config.yaml"), "cannot be masked"},
		{"droid cats", "droid", shell("PreToolUse", "Execute", "cat known.txt"), "STRIPE_KEY"},
		{"droid creates", "droid", file("PreToolUse", "Create", "config.yaml"), ""},
		{"droid works beside a CLAUDE.md with a secret", "droid", file("PreToolUse", "Create", "api/new.go"), "CLAUDE.md"},
		{"trae reads", "trae", file("PreToolUse", "Read", "config.yaml"), "cannot be masked"},
		{"trae works beside a CLAUDE.md with a secret", "trae", file("PreToolUse", "Edit", "api/handler.go"), "CLAUDE.md"},
		{"goose cats", "goose", shell("PreToolUse", "shell", "cat config.yaml"), "cannot be masked"},
		{"auggie views", "auggie", file("PreToolUse", "read", "config.yaml"), "cannot be masked"},
		{"qwen reads: its output is masked", "qwen-code", file("PreToolUse", "read_file", "config.yaml"), ""},
		{"crush reads: its output is masked", "crush", file("PreToolUse", "view", "config.yaml"), ""},
	} {
		v := &fakeVault{}
		out, _ := ask(t, c.agent, v, policy, c.event)
		if strings.Contains(out, unknownWord) || strings.Contains(out, secret) {
			t.Fatalf("%s: the answer holds the secret: %s", c.what, out)
		}
		if c.has == "" && !goesOn(c.agent, out) || c.has != "" && !strings.Contains(out, c.has) {
			t.Errorf("%s: %q", c.what, out)
		}
		if c.has != "" && len(v.notes) == 0 {
			t.Errorf("%s: nothing was logged", c.what)
		}
	}
}

func TestMentions(t *testing.T) {
	for text, want := range map[string][]string{
		"@a.txt": {"a.txt"}, "see (@a/b.txt), @c.": {"a/b.txt", "c"}, "me@host.com": nil, "@": nil, "@ x": nil,
		`@"a b.txt" @"open`: {"a b.txt"}, "`@a` '@b'": {"a", "b"}, "@a@b": {"a@b"}, "x\n@a\n": {"a"},
	} {
		if got := mentions(text); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}

// What no hook could mask stays in the session as it came: the output of a
// call that failed, and of a command that the user typed with "!". It must not
// go out with the next prompt.
func TestSessionsThatHoldASecret(t *testing.T) {
	_, project, policy := testHome(t)
	n := 0
	entry := func(kind, parent, content string) string {
		n++
		return fmt.Sprintf(`{"parentUuid":%s,"isSidechain":false,"type":%q,"message":{"role":%q,"content":%s},"uuid":"u%d"}`+"\n", parent, kind, kind, content, n)
	}
	// next hangs an entry on the one before it.
	next := func(kind, content string) string { return entry(kind, fmt.Sprintf(`"u%d"`, n), content) }
	call := func(id, tool, input string) string {
		return next("assistant", fmt.Sprintf(`[{"type":"tool_use","id":%q,"name":%q,"input":%s}]`, id, tool, input))
	}
	result := func(id, text string, failed bool) string {
		return next("user", fmt.Sprintf(`[{"type":"tool_result","content":%q,"is_error":%v,"tool_use_id":%q}]`, text, failed, id))
	}
	typed := func(command, out string) string {
		return next("user", fmt.Sprintf("%q", "<bash-input>"+command+"</bash-input>")) + next("user", fmt.Sprintf("%q", "<bash-stdout>"+out+"</bash-stdout><bash-stderr></bash-stderr>"))
	}
	start := func() string { n = 0; return entry("user", "null", `"hello"`) }
	bash := func() string { return call("t1", "Bash", `{"command":"cat config.yaml; false"}`) }
	for _, c := range []struct {
		what, transcript, has string // has: "" for a prompt that goes through
	}{
		{"no failure", start() + bash() + result("t1", "password: "+unknownWord, false), ""}, // the hook after the call saw it
		{"a failed command with an unknown secret", start() + bash() + result("t1", "Exit code 1\npassword: "+unknownWord, true), "a Bash call that failed"},
		{"a failed command with a known secret", start() + bash() + result("t1", "Exit code 1\n"+secret, true) + next("assistant", `"what now"`), "STRIPE_KEY"},
		{"a failed command, masked", start() + bash() + result("t1", "Exit code 1\npassword: [hidden by claimtag: a value (1)]\n"+mask, true), ""},
		{"a failure in the conversation of a subagent", start() + strings.Replace(bash()+result("t1", secret, true), `"isSidechain":false`, `"isSidechain":true`, -1), ""},
		{"the secret in the words of the model", start() + next("assistant", fmt.Sprintf(`[{"type":"text","text":%q}]`, `"is_error":true password: `+unknownWord)), ""},
		{"a list of texts", start() + bash() + next("user", `[{"type":"tool_result","is_error":true,"tool_use_id":"t1","content":[{"type":"text","text":"password: `+unknownWord+`"}]}]`), "failed"},
		{"a failed read of a real .env", start() + call("t2", "Bash", `{"command":"cat .env; false"}`) + result("t2", "DB_PASSWORD=supersecret", true), "failed"},
		{"a broken line before it", start() + "{\"is_error\":true\n" + bash() + result("t1", secret, true), "STRIPE_KEY"},
		{"no line break at the end", strings.TrimSpace(start() + bash() + result("t1", secret, true)), "STRIPE_KEY"},
		{"a typed command", start() + typed("cat config.yaml", "db:\n  password: "+unknownWord), `you typed with \"!\"`},
		{"a typed command that shows a real .env", start() + typed("cat .env", "DB_PASSWORD=supersecret"), "typed"},
		{"a typed command that shows nothing", start() + typed("ls", "config.yaml\nnotes.txt"), ""},
		// The user went back to before it, and the next entry says so.
		{"gone back", start() + typed("cat config.yaml", secret) + entry("user", `"u1"`, `"<bash-stdout></bash-stdout>"`), ""},
		{"gone back, and then another", start() + typed("cat config.yaml", secret) + entry("user", `"u1"`, `"<bash-stdout>`+secret+`</bash-stdout>"`), "STRIPE_KEY"},
		// After /compact the conversation starts from an entry of its own.
		{"made shorter", start() + bash() + result("t1", secret, true) + entry("system", "null", `"a summary"`) + next("user", `"go on"`), ""},
		// Two calls side by side: the result of the first hangs one step off the line.
		{"side by side", start() + bash() + entry("assistant", `"u2"`, `[{"type":"tool_use","id":"t3","name":"Read","input":{}}]`) +
			entry("user", `"u2"`, `[{"type":"tool_result","is_error":true,"tool_use_id":"t1","content":"`+secret+`"}]`) + entry("user", `"u3"`, `[{"type":"tool_result","tool_use_id":"t3","content":"x"}]`), "STRIPE_KEY"},
	} {
		file := put(t, filepath.Join(t.TempDir(), "session.jsonl"), c.transcript)
		old := time.Now().Add(-time.Minute)
		os.Chtimes(file, old, old)
		out, _ := ask(t, "claude-code", &fakeVault{}, policy, obj{"hook_event_name": "UserPromptSubmit", "cwd": project, "prompt": "go on", "transcript_path": file})
		if (out != "") != (c.has != "") || !strings.Contains(out, c.has) || strings.Contains(out, secret) || strings.Contains(out, unknownWord) || strings.Contains(out, "supersecret") {
			t.Errorf("%s: %s", c.what, out)
		}
	}
}

// A prompt waits for the look through its session, and a long session is
// mostly outputs that a hook has seen. What stands in those is not taken apart.
func TestLongSessions(t *testing.T) {
	line := `{"parentUuid":%s,"isSidechain":false,"type":"user","message":{"role":"user","content":[%s{"type":"tool_result","is_error":%v,"tool_use_id":"t1","content":"Exit code 1"}]},"uuid":%q}` + "\n"
	seen := strings.Repeat(`{"type":"tool_result","tool_use_id":"t0","content":"ok"},`, 20_000)
	file := put(t, filepath.Join(t.TempDir(), "session.jsonl"), fmt.Sprintf(line, "null", "", true, "u1")+fmt.Sprintf(line, `"u1"`, seen, false, "u2"))
	old := time.Now().Add(-time.Minute)
	os.Chtimes(file, old, old)
	var found []Event
	if n := testing.AllocsPerRun(1, func() { found = claudeUnmasked(file) }); n > 10_000 || len(found) != 1 {
		t.Errorf("%d outputs found with %.0f allocations", len(found), n)
	}
}

// Codex keeps the output of a command typed with "!" until the next prompt.
// Its session may be spread over several files, one for each step back.
func TestCodexSessionsThatHoldASecret(t *testing.T) {
	_, project, policy := testHome(t)
	const id = "01a2b3ef-9006-79d1-aad3-f2eb4c04be9e"
	n := 0
	line := func(kind string, payload string) string {
		n++
		return fmt.Sprintf(`{"timestamp":"2026-12-27T01:02:03.000Z","ordinal":%d,"type":%q,"payload":%s}`+"\n", n-1, kind, payload)
	}
	message := func(text string) string {
		return fmt.Sprintf(`{"type":"message","role":"user","content":[{"type":"input_text","text":%q}]}`, text)
	}
	typed := func(out string) string {
		return message("<user_shell_command>\n<command>\ncat config.yaml\n</command>\n<result>\nExit code: 0\nOutput:\n" + out + "\n\n</result>\n</user_shell_command>")
	}
	meta := func(rest string) string { return line("session_meta", `{"session_id":"`+id+`"`+rest+`}`) }
	start := func() string {
		n = 0
		return meta("") + line("response_item", message("<environment_context>\n</environment_context>")) + line("response_item", message("hello"))
	}
	base := func(before, end int) string {
		return fmt.Sprintf(`,"history_base":{"thread_id":%q,"end_ordinal_exclusive":%d,"end_byte_offset":%d}`, id, before, end)
	}
	leak := "db:\n  password: " + unknownWord
	type file struct{ name, content string }
	one := func(content string) []file { return []file{{"rollout-2026-12-27T01-00-00-" + id + ".jsonl", content}} }
	second := "rollout-2026-12-27T02-00-00-" + id + "_01a2b3ef-f969-77c0-951b-39e9970e055d.jsonl"
	third := "rollout-2026-12-27T03-00-00-" + id + "_01a2b3f0-3837-73d0-ba06-ce400787c850.jsonl"

	kept := start() + line("response_item", typed(leak))
	keptLines := n
	abandoned := start()
	abandonedLines := n
	for _, c := range []struct {
		what  string
		files []file // the last one is the current one
		stop  bool
	}{
		{"nothing typed", one(start()), false},
		{"an unknown secret", one(kept), true},
		{"a known secret", one(start() + line("response_item", typed(secret))), true},
		{"a harmless command", one(start() + line("response_item", typed("config.yaml\nnotes.txt"))), false},
		{"a mask", one(start() + line("response_item", typed("password: "+mask))), false},
		{"a summary took its place", one(kept + line("compacted", `{"message":"a summary","replacement_history":[`+message("hello")+`]}`)), false},
		{"it is part of the summary", one(kept + line("compacted", `{"message":"a summary","replacement_history":[`+typed(leak)+`]}`)), true},
		{"gone back before it, one file", one(kept + line("response_item", message("second")) + line("event_msg", `{"type":"thread_rolled_back","num_turns":2}`)), false},
		{"gone back after it, one file", one(kept + line("response_item", message("second")) + line("event_msg", `{"type":"thread_rolled_back","num_turns":1}`)), true},
		{"gone back after it", append(one(kept+line("response_item", message("second"))), file{second, meta(base(keptLines, len(kept)))}), true},
		{"gone back before it", append(one(abandoned+line("response_item", typed(leak))), file{second, meta(base(abandonedLines, len(abandoned)))}), false},
		// The third file goes on from the second, and the second from a
		// place in the first before the secret.
		{"gone back twice", append(one(abandoned+line("response_item", typed(leak))), file{second, "@2"}, file{third, "@3"}), false},
		{"the earlier file is not there", []file{{second, meta(base(keptLines, len(kept)))}}, false},
	} {
		dir := filepath.Join(t.TempDir(), "sessions", "2026", "12", "27")
		name, secondSize, secondLines := "", 0, 0
		for _, f := range c.files {
			switch f.content {
			case "@2":
				n = abandonedLines
				f.content = meta(base(abandonedLines, len(abandoned))) + line("response_item", message("second"))
				secondSize, secondLines = len(f.content), n
				f.content += line("response_item", message("third"))
			case "@3":
				f.content = meta(base(secondLines, secondSize))
			}
			name = put(t, filepath.Join(dir, f.name), f.content)
			old := time.Now().Add(-time.Minute)
			os.Chtimes(name, old, old)
		}
		for _, event := range []string{"UserPromptSubmit", "PreCompact"} {
			out, m := ask(t, "codex", &fakeVault{}, policy, obj{"hook_event_name": event, "cwd": project, "prompt": "go on", "trigger": "manual", "transcript_path": name})
			if (out != "") != c.stop || strings.Contains(out, secret) || strings.Contains(out, unknownWord) || strings.Contains(out, "/clear") {
				t.Errorf("%s, %s: %s", c.what, event, out)
			}
			if c.stop && (event == "PreCompact") != (m["continue"] == false) || c.stop && (event == "PreCompact") == (m["decision"] == "block") {
				t.Errorf("%s, %s: the wrong kind of answer: %s", c.what, event, out)
			}
		}
	}
}

func TestCompactClaudeCode(t *testing.T) {
	_, project, policy := testHome(t)
	file := put(t, filepath.Join(t.TempDir(), "session.jsonl"), fmt.Sprintf(`{"parentUuid":null,"isSidechain":false,"type":"user","message":{"role":"user","content":%q},"uuid":"u1"}`, "<bash-stdout>"+secret+"</bash-stdout>"))
	clean := put(t, filepath.Join(t.TempDir(), "clean.jsonl"), "{}\n")
	for _, c := range []struct {
		what, file, instructions, has string
	}{
		{"nothing", clean, "", ""},
		{"an instruction", clean, "keep the names of the tables", ""},
		{"a secret in the instruction", clean, "keep password: " + unknownWord, "line 1"},
		{"a secret in the session", file, "", "STRIPE_KEY"},
	} {
		in := obj{"hook_event_name": "PreCompact", "cwd": project, "trigger": "manual", "transcript_path": c.file, "custom_instructions": nil}
		if c.instructions != "" {
			in["custom_instructions"] = c.instructions
		}
		out, m := ask(t, "claude-code", &fakeVault{}, policy, in)
		if (out != "") != (c.has != "") || !strings.Contains(out, c.has) || strings.Contains(out, secret) || strings.Contains(out, unknownWord) {
			t.Errorf("%s: %s", c.what, out)
		}
		if _, other := m["hookSpecificOutput"]; c.has != "" && (m["decision"] != "block" || other) {
			t.Errorf("%s: the wrong kind of answer: %s", c.what, out)
		}
	}
}

// Codex puts the text of a skill into the conversation when a prompt names it.
func TestSkillsOfCodex(t *testing.T) {
	home, project, policy := testHome(t)
	os.MkdirAll(filepath.Join(project, ".git"), 0o700)
	os.MkdirAll(filepath.Join(project, "api"), 0o700)
	skill := func(name string) string {
		return "---\nname: " + name + "\ndescription: how to log in\n---\npassword: " + unknownWord + "\n"
	}
	for _, c := range []struct {
		what, file, content, cwd, prompt string
		stop                             bool
	}{
		{"by its folder", "@.agents/skills/login/SKILL.md", skill("other"), "", "$login now", true},
		{"by its name", "@.agents/skills/a-folder/SKILL.md", skill("login"), "", "please use $login.", true},
		{"by a quoted name", "@.agents/skills/a-folder/SKILL.md", skill(`"login"`), "", "[$login](skill)", true},
		{"from a folder below", "@.agents/skills/login/SKILL.md", skill("login"), "api", "$login", true},
		{"of the user", "~/.agents/skills/login/SKILL.md", skill("login"), "", "$login", true},
		{"in the folder of Codex", "~/.codex/skills/.system/login/SKILL.md", skill("login"), "", "$login", true},
		{"an old prompt", "~/.codex/prompts/login.md", "password: " + unknownWord, "", "/prompts:login", true},
		{"not called", "@.agents/skills/login/SKILL.md", skill("login"), "", "login please, $HOME and $5", false},
		{"without a secret", "@.agents/skills/login/SKILL.md", "---\nname: login\n---\nAsk the user.\n", "", "$login", false},
	} {
		name := strings.Replace(strings.Replace(c.file, "@", project+"/", 1), "~", home, 1)
		put(t, name, c.content)
		out, _ := ask(t, "codex", &fakeVault{}, policy, obj{"hook_event_name": "UserPromptSubmit", "cwd": filepath.Join(project, c.cwd), "prompt": c.prompt})
		if (out != "") != c.stop || strings.Contains(out, unknownWord) {
			t.Errorf("%s: %s", c.what, out)
		}
		os.Remove(name)
	}
}

// Gemini CLI shows a hook the texts of every request before it is sent.
func TestRequestsOfGeminiCLI(t *testing.T) {
	_, project, policy := testHome(t)
	for _, c := range []struct {
		what string
		text []obj
		has  string
	}{
		{"nothing", []obj{{"role": "user", "content": "hello"}}, ""},
		{"a known secret", []obj{{"role": "user", "content": "hello"}, {"role": "model", "content": "hi"}, {"role": "user", "content": "I ran the following shell command:\n" + secret}}, "STRIPE_KEY"},
		{"an unknown secret", []obj{{"role": "user", "content": "I ran the following shell command:\npassword: " + unknownWord}}, "a value"},
		{"a mask and a note", []obj{{"role": "user", "content": "password: " + mask + "\npassword: [hidden by claimtag: a value (1)]"}}, ""},
		{"an example that the model made up", []obj{{"role": "model", "content": "password: " + unknownWord}}, ""},
		{"a known secret in the words of the model", []obj{{"role": "model", "content": secret}}, "STRIPE_KEY"},
		{"content of another form", []obj{{"role": "user", "content": []any{obj{"text": "password: " + unknownWord}}}}, "a value"},
	} {
		v := &fakeVault{}
		out, m := ask(t, "gemini-cli", v, policy, obj{"hook_event_name": "BeforeModel", "cwd": project, "llm_request": obj{"model": "x", "messages": c.text}})
		if (out != "") != (c.has != "") || !strings.Contains(out, c.has) || out != "" && m["decision"] != "deny" {
			t.Errorf("%s: %s", c.what, out)
		}
		if all := out + strings.Join(v.notes, ""); strings.Contains(all, secret) || strings.Contains(all, unknownWord) || len(v.notes) > 0 != (c.has != "") {
			t.Errorf("%s: the answer or the log holds the secret, or there is no note: %s %q", c.what, out, v.notes)
		}
	}
}
