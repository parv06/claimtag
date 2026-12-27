package hook

import (
	"encoding/base64"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A guard that is in the way of ordinary work gets switched off. Here are
// commands, tool calls, outputs and prompts as such work has them. None of them
// opens a protected path or holds a secret, so none may be refused or changed.
// All of it is made up. What gets in the way and is meant to do so is named in
// docs/INTEGRATIONS.md and docs/DETECTION.md, and left out.

// quietHome is a home folder with a project and the login of every program.
func quietHome(t *testing.T) (home, project string, policy Policy) {
	t.Helper()
	home, project, _ = testHome(t)
	fillLogins(t, home)
	os.Remove(filepath.Join(project, "innocent")) // a link to ~/.ssh
	return home, project, NewPolicy(home, nil)
}

// quietList reads a file of testdata. In the files, what would have the form of
// a key is in two pieces.
func quietList(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(raw), "<+>", "")
}

// passes gives an event to the adapter of a tool, with no limit of time, and
// fails when it is refused or changed.
func passes(t *testing.T, agent string, hint Hint, event obj, p Policy) {
	t.Helper()
	hint.Getenv = func(string) string { return "" }
	raw := mustJSON(event)
	ev, err := Adapters[agent].Parse(raw, hint)
	if err != nil {
		t.Errorf("%s cannot read %.300s: %v", agent, raw, err)
		return
	}
	if d := Decide(ev, &fakeVault{}, p); d.Deny || d.Replaced {
		out := string(mustJSON(d.Output))
		t.Errorf("%s: %.300s\n    %s%s %.300s", agent, raw, d.Reason, d.what(), out[max(0, strings.Index(out, "[hidden by claimtag")-100):])
	}
}

// skipped leaves three of four texts out when the race detector is on. It makes
// each of them take ten times as long, and here nothing runs side by side.
func skipped(n int) bool { return raced && n%4 != 0 }

// The tools that show a hook a shell command in a form of their own.
var shellCalls = []struct {
	agent, event, tool string
	input              func(command string) any
}{
	{"claude-code", "PreToolUse", "Bash", func(c string) any { return obj{"command": c, "description": "x"} }},
	{"gemini-cli", "BeforeTool", "run_shell_command", func(c string) any { return obj{"command": c, "description": "x"} }},
	{"opencode", "before", "bash", func(c string) any { return obj{"command": c, "description": "x"} }},
	{"kilo", "before", "bash", func(c string) any { return obj{"command": c, "timeout": 120000} }},
	{"amp", "before", "Bash", func(c string) any { return obj{"cmd": c} }},
	{"cline", "before", "run_commands", func(c string) any { return obj{"commands": []any{"git status", c}} }},
}

func TestQuietCommands(t *testing.T) {
	if backslashes {
		t.Skip("the commands are written for a shell that takes / alone between folders")
	}
	home, project, full := quietHome(t)
	near := filepath.Join(home, "app")
	os.MkdirAll(filepath.Join(near, "src"), 0o700)
	play := func(i int, command, cwd string) {
		c := shellCalls[i]
		passes(t, c.agent, Hint{Home: home}, obj{"hook_event_name": c.event, "event": c.event, "cwd": cwd,
			"tool_name": c.tool, "tool": c.tool, "tool_input": c.input(command), "input": c.input(command)}, full)
	}
	n := 0
	for _, line := range strings.Split(strings.TrimSpace(quietList(t, "commands.txt")), "\n") {
		if strings.HasPrefix(line, "# ") {
			continue
		}
		if n++; skipped(n) {
			continue
		}
		command := strings.ReplaceAll(line, `\n`, "\n")
		for i := range shellCalls {
			play(i, command, project)
		}
		play(0, command, near) // the folder does the same in every tool
	}
	if n < 800 {
		t.Errorf("only %d commands were read", n)
	}
}

func TestQuietCalls(t *testing.T) {
	if backslashes {
		t.Skip("the paths are written with /")
	}
	home, project, full := quietHome(t)
	in := func(p string) string { return filepath.Join(project, p) }
	hm := func(p string) string { return filepath.Join(home, p) }
	put(t, in("CLAUDE.md"), "# Project\n\nRun `npm test`.\n")
	put(t, in("README.md"), "# Hello\n")
	put(t, in("src/main.py"), "print(1)\n")
	put(t, in("src/app.ts"), "export const a = 1\n")
	put(t, in(".env"), "PORT=80\nDB_PASSWORD=ctag_aaaaaaaaaaaaaaaaaaaaaaaaaa\n")
	put(t, in(".env.example"), "PORT=80\nDB_PASSWORD=changeme\n")
	put(t, in("analysis.ipynb"), "{\"cells\":[],\"metadata\":{},\"nbformat\":4,\"nbformat_minor\":5}\n")
	put(t, in(".claude/settings.json"), "{\"permissions\":{\"allow\":[\"Bash(npm test)\"]}}\n")
	for _, c := range []struct {
		agent, event, tool string
		input              obj
	}{
		{"claude-code", "PreToolUse", "Read", obj{"file_path": in("src/main.py"), "offset": 10, "limit": 200}},
		{"claude-code", "PreToolUse", "Read", obj{"file_path": in(".env.example")}},
		{"claude-code", "PreToolUse", "Read", obj{"file_path": in(".env")}},
		{"claude-code", "PreToolUse", "Read", obj{"file_path": in("docs/a.pdf"), "pages": "1-5"}},
		{"claude-code", "PreToolUse", "Read", obj{"file_path": hm(".bashrc")}},
		{"claude-code", "PreToolUse", "Read", obj{"file_path": hm(".config/nvim/init.lua")}},
		{"claude-code", "PreToolUse", "Read", obj{"file_path": hm(".claude/CLAUDE.md")}},
		{"claude-code", "PreToolUse", "Read", obj{"file_path": hm(".claude/settings.json")}},
		{"claude-code", "PreToolUse", "Read", obj{"file_path": hm(".claude/projects/x/memory/MEMORY.md")}},
		{"claude-code", "PreToolUse", "Read", obj{"file_path": hm(".cargo/registry/src/index.crates.io-1/serde-1.0/src/lib.rs")}},
		{"claude-code", "PreToolUse", "Read", obj{"file_path": hm("go/pkg/mod/golang.org/x/crypto@v0.20.0/ssh/keys.go")}},
		{"claude-code", "PreToolUse", "Read", obj{"file_path": hm(".cache/pip/log.txt")}},
		{"claude-code", "PreToolUse", "Read", obj{"file_path": hm(".npm/_logs/2026-12-27T10_00_00_000Z-debug-0.log")}},
		{"claude-code", "PreToolUse", "Read", obj{"file_path": "/etc/hosts"}},
		{"claude-code", "PreToolUse", "Edit", obj{"file_path": in("src/app.ts"), "old_string": "const a = 1", "new_string": "const a = 2", "replace_all": false}},
		{"claude-code", "PreToolUse", "Edit", obj{"file_path": in("README.md"), "old_string": "# Hello", "new_string": "# Hello\n\nThe key lives in `~/.ssh/id_ed25519`, the AWS login in ~/.aws/credentials.\n"}},
		{"claude-code", "PreToolUse", "MultiEdit", obj{"file_path": in("src/app.ts"), "edits": []any{obj{"old_string": "a", "new_string": "b"}, obj{"old_string": "1", "new_string": "~/.ssh/config"}}}},
		{"claude-code", "PreToolUse", "Write", obj{"file_path": in("docs/ssh.md"), "content": "Put this into ~/.ssh/config:\n\n    Host x\n      IdentityFile ~/.ssh/id_x\n\nand `cat ~/.aws/credentials`.\n"}},
		{"claude-code", "PreToolUse", "Write", obj{"file_path": in("test/auth.test.ts"), "content": "const password = 'Test1234!'\nexpect(login('a@b.c', password)).toBe(true)\n"}},
		{"claude-code", "PreToolUse", "Write", obj{"file_path": in(".github/workflows/ci.yml"), "content": "env:\n  TOKEN: ${{ secrets.TOKEN }}\n"}},
		{"claude-code", "PreToolUse", "Write", obj{"file_path": in(".claude/settings.json"), "content": "{\"permissions\":{\"allow\":[\"Bash(npm test)\",\"Bash(npm run build)\"]}}\n"}},
		{"claude-code", "PreToolUse", "Edit", obj{"file_path": in(".claude/settings.json"), "old_string": "\"Bash(npm test)\"", "new_string": "\"Bash(npm test)\", \"Bash(npm run lint)\""}},
		{"claude-code", "PreToolUse", "Write", obj{"file_path": hm(".claude/projects/x/memory/MEMORY.md"), "content": "- the user prefers tabs\n"}},
		{"claude-code", "PreToolUse", "NotebookEdit", obj{"notebook_path": in("analysis.ipynb"), "cell_id": "a", "new_source": "import os\nprint(os.path.expanduser('~/data'))\n", "cell_type": "code", "edit_mode": "insert"}},
		{"claude-code", "PreToolUse", "NotebookEdit", obj{"notebook_path": in("analysis.ipynb"), "new_source": "# reads ~/.aws/credentials through boto3\nimport boto3\ns3 = boto3.client('s3')\n"}},
		{"claude-code", "PreToolUse", "Glob", obj{"pattern": "src/**/*.{ts,tsx}"}},
		{"claude-code", "PreToolUse", "Glob", obj{"pattern": "**/.env*"}},
		{"claude-code", "PreToolUse", "Glob", obj{"pattern": "*.md", "path": in("docs")}},
		{"claude-code", "PreToolUse", "Glob", obj{"pattern": "**/SKILL.md", "path": hm(".claude")}},
		{"claude-code", "PreToolUse", "Grep", obj{"pattern": "function\\s+\\w+", "glob": "*.{ts,tsx}", "output_mode": "content", "-n": true, "-C": 3, "head_limit": 50}},
		{"claude-code", "PreToolUse", "Grep", obj{"pattern": "~/\\.ssh/config", "path": in("docs")}},
		{"claude-code", "PreToolUse", "Grep", obj{"pattern": "password|secret|token", "type": "ts", "-i": true, "multiline": true}},
		{"claude-code", "PreToolUse", "Grep", obj{"pattern": "TODO", "path": hm("go/pkg/mod/github.com/x/y@v1.0.0")}},
		{"claude-code", "PreToolUse", "WebFetch", obj{"url": "https://docs.aws.amazon.com/cli/latest/userguide/cli-configure-files.html", "prompt": "Where is ~/.aws/credentials read from?"}},
		{"claude-code", "PreToolUse", "WebSearch", obj{"query": "ssh config IdentityFile ~/.ssh/config precedence", "allowed_domains": []any{"man.openbsd.org"}}},
		{"claude-code", "PreToolUse", "Task", obj{"description": "Look at auth", "prompt": "Read src/auth.ts and say how ~/.ssh/config is parsed. Do not open ~/.ssh.", "subagent_type": "general-purpose"}},
		{"claude-code", "PreToolUse", "Agent", obj{"description": "Look at auth", "prompt": "Find where the program reads ~/.aws/credentials", "subagent_type": "Explore"}},
		{"claude-code", "PreToolUse", "TodoWrite", obj{"todos": []any{obj{"content": "Document ~/.ssh/config", "status": "pending", "activeForm": "Documenting ~/.ssh/config"}}}},
		{"claude-code", "PreToolUse", "TaskCreate", obj{"subject": "Document ~/.ssh/config", "description": "say what ~/.ssh/config is for"}},
		{"claude-code", "PreToolUse", "ExitPlanMode", obj{"plan": "# Plan\n\n1. Read `~/.aws/credentials` through the SDK only\n2. Never open ~/.ssh\n"}},
		{"claude-code", "PreToolUse", "AskUserQuestion", obj{"questions": []any{obj{"question": "Shall I add a host to ~/.ssh/config?", "header": "SSH", "options": []any{obj{"label": "Yes", "description": "write ~/.ssh/config"}, obj{"label": "No", "description": "leave it"}}, "multiSelect": false}}}},
		{"claude-code", "PreToolUse", "BashOutput", obj{"bash_id": "bash_1", "filter": "error|warn"}},
		{"claude-code", "PreToolUse", "KillShell", obj{"shell_id": "bash_1"}},
		{"claude-code", "PreToolUse", "SlashCommand", obj{"command": "/review 12"}},
		{"claude-code", "PreToolUse", "Skill", obj{"skill": "pdf", "args": "in.pdf"}},
		{"claude-code", "PreToolUse", "LSP", obj{"operation": "goToDefinition", "filePath": in("src/app.ts"), "line": 1, "character": 5}},
		{"claude-code", "PreToolUse", "ToolSearch", obj{"query": "select:Read,Edit"}},
		{"claude-code", "PreToolUse", "SendMessage", obj{"to": "agent-1", "message": "look at ~/.ssh/config handling", "summary": "x"}},
		{"claude-code", "PreToolUse", "ScheduleWakeup", obj{"delaySeconds": 270, "reason": "ci", "prompt": "check"}},
		{"claude-code", "PreToolUse", "Monitor", obj{"command": "tail -f /tmp/dev.log | grep --line-buffered ERROR", "description": "errors"}},
		{"claude-code", "PreToolUse", "PowerShell", obj{"command": "Get-ChildItem -Recurse -Filter *.ts | Select-String 'foo'"}},
		{"claude-code", "PreToolUse", "PowerShell", obj{"command": "$env:NODE_ENV='test'; npm test"}},
		{"claude-code", "PreToolUse", "PowerShell", obj{"command": "(Get-Content package.json -Raw | ConvertFrom-Json).version"}},
		{"claude-code", "PreToolUse", "PowerShell", obj{"command": "Remove-Item -Recurse -Force node_modules, dist"}},
		{"claude-code", "PreToolUse", "PowerShell", obj{"command": "Get-Content src/a.ts | Select-Object -First 40"}},
		{"claude-code", "PreToolUse", "PowerShell", obj{"command": "git commit -m @'\nfix: read ~/.ssh/config once\n'@"}},
		{"claude-code", "PreToolUse", "PowerShell", obj{"command": "Test-Path .\\dist; New-Item -ItemType Directory -Force .\\dist | Out-Null"}},
		// MCP
		{"claude-code", "PreToolUse", "mcp__github__create_pull_request", obj{"owner": "a", "repo": "b", "title": "Read ~/.ssh/config once", "body": "The path ~/.ssh/config was read twice.\n\n- [x] tests", "head": "fix", "base": "main"}},
		{"claude-code", "PreToolUse", "mcp__github__get_file_contents", obj{"owner": "a", "repo": "b", "path": "src/main.go"}},
		{"claude-code", "PreToolUse", "mcp__github__get_file_contents", obj{"owner": "a", "repo": "b", "path": ".npmrc"}},
		{"claude-code", "PreToolUse", "mcp__github__search_code", obj{"query": "repo:a/b path:.aws/credentials"}},
		{"claude-code", "PreToolUse", "mcp__filesystem__read_text_file", obj{"path": in("README.md"), "head": 10}},
		{"claude-code", "PreToolUse", "mcp__filesystem__list_directory", obj{"path": home}},
		{"claude-code", "PreToolUse", "mcp__filesystem__list_directory", obj{"path": project}},
		{"claude-code", "PreToolUse", "mcp__filesystem__directory_tree", obj{"path": project}},
		{"claude-code", "PreToolUse", "mcp__filesystem__search_files", obj{"path": project, "pattern": "**/*.md", "excludePatterns": []any{"node_modules"}}},
		{"claude-code", "PreToolUse", "mcp__filesystem__edit_file", obj{"path": in("README.md"), "edits": []any{obj{"oldText": "# Hello", "newText": "# Hello ~/.ssh/config"}}, "dryRun": true}},
		{"claude-code", "PreToolUse", "mcp__playwright__browser_navigate", obj{"url": "http://localhost:3000/login"}},
		{"claude-code", "PreToolUse", "mcp__playwright__browser_type", obj{"element": "Password", "ref": "e12", "text": "Test1234!", "submit": true}},
		{"claude-code", "PreToolUse", "mcp__playwright__browser_evaluate", obj{"function": "() => document.title"}},
		{"claude-code", "PreToolUse", "mcp__linear__create_issue", obj{"title": "Docs for ~/.aws/config", "description": "Say how `~/.aws/config` is read.", "teamId": "abc"}},
		{"claude-code", "PreToolUse", "mcp__postgres__query", obj{"sql": "SELECT id, email FROM users WHERE email LIKE '%@example.com' LIMIT 10"}},
		{"claude-code", "PreToolUse", "mcp__context7__get-library-docs", obj{"context7CompatibleLibraryID": "/vercel/next.js", "topic": "routing", "tokens": 5000}},
		{"claude-code", "PreToolUse", "mcp__slack__post_message", obj{"channel": "C0123", "text": "Deploy done. The key in ~/.ssh was rotated."}},
		{"claude-code", "PreToolUse", "mcp__memory__create_entities", obj{"entities": []any{obj{"name": "SSH", "entityType": "note", "observations": []any{"config is in ~/.ssh/config"}}}}},
		{"claude-code", "PreToolUse", "mcp__sequential-thinking__sequentialthinking", obj{"thought": "First I look at ~/.aws/config handling.", "nextThoughtNeeded": true, "thoughtNumber": 1, "totalThoughts": 3}},
		{"claude-code", "PreToolUse", "mcp__serena__find_symbol", obj{"name_path": "Foo/bar", "relative_path": "src"}},
		{"claude-code", "PreToolUse", "mcp__ide__getDiagnostics", obj{"uri": "file://" + in("src/app.ts")}},
		{"claude-code", "PreToolUse", "mcp__ide__executeCode", obj{"code": "import pandas as pd\ndf = pd.read_csv('data/*.csv')\ndf.head()"}},
		// Codex
		{"codex", "PreToolUse", "Bash", obj{"command": "sed -n '1,200p' src/main.py"}},
		{"codex", "PreToolUse", "Bash", obj{"command": "rg --files -g '!node_modules' | head -200"}},
		{"codex", "PreToolUse", "Bash", obj{"command": "nl -ba src/app.ts | sed -n '1,120p'"}},
		{"codex", "PreToolUse", "Bash", obj{"command": "bash -lc 'cd " + project + " && ls -la'"}},
		{"codex", "PreToolUse", "apply_patch", obj{"command": "*** Begin Patch\n*** Update File: src/app.ts\n@@\n-export const a = 1\n+export const a = 2 // see ~/.ssh/config\n*** End Patch"}},
		{"codex", "PreToolUse", "apply_patch", obj{"command": "*** Begin Patch\n*** Add File: docs/ssh.md\n+Put it into ~/.ssh/config\n+*** not a header\n*** Delete File: old.md\n*** Update File: a.ts\n*** Move to: b.ts\n@@ class A\n a\n-b\n+c\n*** End of File\n*** End Patch"}},
		{"codex", "PreToolUse", "update_plan", obj{"explanation": "x", "plan": []any{obj{"step": "Read ~/.aws/config docs", "status": "in_progress"}}}},
		// Gemini
		{"gemini-cli", "BeforeTool", "run_shell_command", obj{"command": "npm run test -- --run", "description": "Runs the tests", "directory": "packages/app"}},
		{"gemini-cli", "BeforeTool", "run_shell_command", obj{"command": "git status && git diff HEAD && git log -n 3", "description": "Gathers information"}},
		{"gemini-cli", "BeforeTool", "run_shell_command", obj{"command": "git commit -m \"docs: say what ~/.ssh/config is for\"", "description": "Commits"}},
		{"gemini-cli", "BeforeTool", "read_file", obj{"file_path": in("README.md"), "offset": 0, "limit": 100}},
		{"gemini-cli", "BeforeTool", "read_many_files", obj{"include": []any{"src/**/*.ts", "README.md"}, "exclude": []any{"**/*.test.ts"}}},
		{"gemini-cli", "BeforeTool", "list_directory", obj{"dir_path": project}},
		{"gemini-cli", "BeforeTool", "glob", obj{"pattern": "**/*.ts", "dir_path": in("src")}},
		{"gemini-cli", "BeforeTool", "grep_search", obj{"pattern": "TODO", "include_pattern": "*.ts"}},
		{"gemini-cli", "BeforeTool", "replace", obj{"file_path": in("README.md"), "instruction": "Mention ~/.ssh/config", "old_string": "# Hello", "new_string": "# Hello\nsee ~/.ssh/config\n"}},
		{"gemini-cli", "BeforeTool", "write_file", obj{"file_path": in("docs/a.md"), "content": "see ~/.ssh/config\n"}},
		{"gemini-cli", "BeforeTool", "save_memory", obj{"fact": "The deploy key is in ~/.ssh/deploy"}},
		{"gemini-cli", "BeforeTool", "web_fetch", obj{"prompt": "Summarize https://example.com/ssh and compare with ~/.ssh/config"}},
		// Grok Build
		{"grok-build", "preToolUse", "Shell", obj{"command": "npm test", "working_directory": project}},
		{"grok-build", "preToolUse", "Read", obj{"file_path": in("README.md")}},
		// Copilot
		{"copilot", "preToolUse", "bash", obj{"command": "npm test", "description": "tests", "initial_wait": 30, "mode": "sync"}},
		{"copilot", "preToolUse", "view", obj{"path": in("README.md"), "view_range": []any{1, 20}}},
		{"copilot", "preToolUse", "edit", obj{"path": in("README.md"), "old_str": "# Hello", "new_str": "# ~/.ssh/config"}},
		{"copilot", "preToolUse", "create", obj{"path": in("x.md"), "file_text": "see ~/.ssh/config\n"}},
		{"copilot", "preToolUse", "report_intent", obj{"intent": "Exploring ~/.ssh/config handling"}},
		// others
		{"kiro", "PreToolUse", "execute_bash", obj{"command": "npm test", "cwd": project}},
		{"kiro", "PreToolUse", "fs_read", obj{"operations": []any{obj{"mode": "Line", "path": in("README.md"), "start_line": 1, "end_line": 50}}}},
		{"kiro", "PreToolUse", "fs_write", obj{"command": "create", "path": in("x.md"), "file_text": "see ~/.ssh/config\n"}},
		{"kiro", "PreToolUse", "fs_write", obj{"command": "str_replace", "path": in("README.md"), "old_str": "# Hello", "new_str": "# {a} ~/.ssh/config"}},
		{"windsurf", "PreToolUse", "exec", obj{"command": "npm test"}},
		{"droid", "PreToolUse", "Execute", obj{"command": "npm test", "summary": "runs tests", "riskLevel": "low"}},
		{"droid", "PreToolUse", "Create", obj{"file_path": in("x.md"), "content": "see ~/.ssh/config\n"}},
		{"droid", "PreToolUse", "TodoWrite", obj{"todos": "1. [in_progress] Read ~/.aws/config docs\n2. [pending] x"}},
		{"qwen-code", "PreToolUse", "run_shell_command", obj{"command": "npm test", "is_background": false}},
		{"qwen-code", "PreToolUse", "write_file", obj{"file_path": in("x.md"), "content": "see ~/.ssh/config\n"}},
		{"qwen-code", "PreToolUse", "todo_write", obj{"todos": []any{obj{"id": "1", "content": "Document ~/.ssh/config", "status": "pending"}}}},
		{"crush", "PreToolUse", "bash", obj{"command": "npm test", "description": "x"}},
		{"crush", "PreToolUse", "view", obj{"file_path": in("README.md")}},
		{"goose", "PreToolUse", "developer__shell", obj{"command": "npm test"}},
		{"goose", "PreToolUse", "developer__text_editor", obj{"command": "view", "path": in("README.md")}},
		{"auggie", "PreToolUse", "launch-process", obj{"command": "npm test", "cwd": project, "wait": true, "max_wait_seconds": 60}},
		{"trae", "PreToolUse", "RunCommand", obj{"command": "npm test"}},
		{"opencode", "before", "bash", obj{"command": "npm test", "workdir": project, "timeout": 60000, "description": "Runs the tests"}},
		{"opencode", "before", "shell", obj{"command": "npm test", "background": false}},
		{"opencode", "before", "read", obj{"filePath": in("README.md"), "offset": 0, "limit": 200}},
		{"opencode", "before", "edit", obj{"filePath": in("README.md"), "oldString": "# Hello", "newString": "# Hello\n\nRun npm test.", "replaceAll": false}},
		{"opencode", "before", "write", obj{"filePath": in("x.md"), "content": "Put this into config/app.yaml:\n\n    port: 80\n"}},
		{"opencode", "before", "glob", obj{"pattern": "src/**/*.{ts,tsx}"}},
		{"opencode", "before", "grep", obj{"pattern": "password|token", "include": "*.{ts,tsx}"}},
		{"opencode", "before", "list", obj{"path": in("src")}},
		{"opencode", "before", "webfetch", obj{"url": "https://opencode.ai/docs/build/plugins/", "format": "markdown"}},
		{"opencode", "before", "task", obj{"description": "Find the login", "prompt": "Where is the login? Look in src.", "subagent_type": "explore"}},
		{"opencode", "before", "todowrite", obj{"todos": []any{obj{"id": "1", "content": "Rotate the API key", "status": "pending", "priority": "high"}}}},
		{"opencode", "before", "apply_patch", obj{"patchText": "*** Begin Patch\n*** Update File: README.md\n@@\n-# Hello\n+# Hi\n*** End Patch"}},
		{"kilo", "before", "bash", obj{"command": "npm test", "workdir": project}},
		{"kilo", "before", "read", obj{"filePath": "README.md"}},
		{"kilo", "before", "todoread", nil},
		{"amp", "before", "shell_command", obj{"command": "npm test", "workdir": project}},
		{"amp", "before", "Read", obj{"path": in("README.md"), "read_range": []any{1, 50}}},
		{"amp", "before", "edit_file", obj{"path": in("README.md"), "old_str": "# Hello", "new_str": "# Hi"}},
		{"amp", "before", "create_file", obj{"path": in("x.md"), "content": "The port is 80.\n"}},
		{"amp", "before", "Grep", obj{"pattern": "password|token", "path": in("src")}},
		{"cline", "before", "run_commands", obj{"commands": []any{"npm ci", "npm test"}}},
		{"cline", "before", "read_files", obj{"files": []any{obj{"path": in("README.md")}, obj{"path": in("src/app.ts"), "start_line": 1, "end_line": 50}}}},
		{"cline", "before", "search_codebase", obj{"queries": []any{"password", `token\s*=`}}},
		{"cline", "before", "editor", obj{"path": in("README.md"), "old_text": "# Hello", "new_text": "# Hi"}},
	} {
		ev := obj{"hook_event_name": c.event, "cwd": project, "session_id": "s", "tool_name": c.tool, "tool_input": c.input, "tool_use_id": "t"}
		hint := Hint{Home: home}
		switch c.agent {
		case "copilot":
			ev, hint.Event = obj{"timestamp": 1704614600000, "cwd": project, "toolName": c.tool, "toolArgs": string(mustJSON(c.input))}, c.event
		case "opencode", "kilo", "amp", "cline":
			ev = obj{"event": c.event, "cwd": project, "tool": c.tool, "input": c.input}
		}
		passes(t, c.agent, hint, ev, full)
	}
}

func TestQuietOutputs(t *testing.T) {
	home, project, full := quietHome(t)
	after := func(agent, tool string, input obj, output any) {
		t.Helper()
		passes(t, agent, Hint{Home: home}, obj{"hook_event_name": "PostToolUse", "event": "after", "cwd": project,
			"tool_name": tool, "tool": tool, "tool_input": input, "input": input, "tool_response": output, "output": output}, full)
	}
	blocks := strings.Split(quietList(t, "outputs.txt"), "\n=== ")[1:]
	if len(blocks) < 350 {
		t.Errorf("only %d outputs were read", len(blocks))
	}
	for n, block := range blocks {
		if skipped(n) {
			continue
		}
		command, text, _ := strings.Cut(block, "\n")
		name, read := strings.CutPrefix(command, "read:")
		if !read {
			after("claude-code", "Bash", obj{"command": command}, obj{"stdout": text, "stderr": "", "interrupted": false, "isImage": false})
			after("opencode", "bash", obj{"command": command}, obj{"title": command, "output": text, "metadata": obj{"output": text, "exit": 0, "description": "x"}})
			after("kilo", "bash", obj{"command": command}, obj{"title": command, "output": text, "metadata": obj{"exit": 0}})
			after("amp", "shell_command", obj{"command": command}, text)
			after("cline", "run_commands", obj{"commands": []any{"ls", command}}, []any{obj{"query": "ls", "result": "src", "success": true}, obj{"query": command, "result": text, "success": true}})
			continue
		}
		at := filepath.Join(project, filepath.FromSlash(name))
		after("claude-code", "Read", obj{"file_path": at}, obj{"type": "text", "file": obj{"filePath": at, "content": text, "startLine": 1}})
		after("opencode", "read", obj{"filePath": at}, obj{"title": name, "metadata": obj{"preview": text, "truncated": false},
			"output": "<path>" + at + "</path>\n<type>file</type>\n<content>\n" + numbered(text, "%d: ") + "\n\n(End of file - total 9 lines)\n</content>"})
		after("kilo", "read", obj{"filePath": at}, obj{"title": name, "output": "<path>" + at + "</path>\n<content>\n" + numbered(text, "%d: ") + "\n</content>"})
		after("amp", "Read", obj{"path": at}, numbered(text, "%d: "))
		after("cline", "read_files", obj{"files": []any{obj{"path": at}}}, []any{obj{"query": at, "result": numbered(text, "%d | "), "success": true}})
	}
}

func numbered(text, form string) string {
	lines := strings.Split(text, "\n")
	for i := range lines {
		lines[i] = fmt.Sprintf(form, i+1) + lines[i]
	}
	return strings.Join(lines, "\n")
}

func TestQuietAnswers(t *testing.T) {
	home, project, full := quietHome(t)
	in := func(p string) string { return filepath.Join(project, p) }
	raw := make([]byte, 200<<10)
	rand.New(rand.NewSource(3)).Read(raw)
	picture := base64.StdEncoding.EncodeToString(raw)
	parts := func(texts ...string) []any {
		var out []any
		for _, s := range texts {
			out = append(out, obj{"type": "text", "text": s})
		}
		return out
	}
	edit := func(name, before, old, now string) obj {
		return obj{"filePath": in(name), "oldString": old, "newString": now, "originalFile": before, "replaceAll": false, "userModified": false,
			"structuredPatch": []any{obj{"oldStart": 1, "oldLines": 3, "newStart": 1, "newLines": 3, "lines": []any{" " + strings.SplitN(before, "\n", 2)[0], "-" + old, "+" + now}}}}
	}
	compose := "services:\n  db:\n    image: postgres:16\n    environment:\n      POSTGRES_USER: postgres\n      POSTGRES_PASSWORD: postgres\n      POSTGRES_DB: shop\n    ports: [\"5432:5432\"]\n"
	issue := `{"id":2345678901,"node_id":"I_kwDOLxYz1M6Ac9QeW","number":42,"title":"Login fails with an expired token","user":{"login":"anna","id":583231,"node_id":"MDQ6VXNlcjU4MzIzMQ==","avatar_url":"https://avatars.githubusercontent.com/u/583231?v=4"},"labels":[{"id":208045946,"node_id":"MDU6TGFiZWwyMDgwNDU5NDY=","name":"bug"}],"state":"open","comments":3,"created_at":"2026-12-27T10:00:00Z","body":"The refresh token is not used.\n\n1. log in\n2. wait 60 minutes\n"}`
	for _, c := range []struct {
		tool   string
		input  obj
		output any
	}{
		{"Grep", obj{"pattern": "password", "output_mode": "content", "-n": true}, obj{"mode": "content", "numFiles": 0, "filenames": []any{}, "numLines": 5, "content": "src/auth/login.ts:12:  const { email, password } = await req.json()\nsrc/auth/login.ts:20:  if (!(await verify(user.passwordHash, password))) {\nsrc/locales/de.json:5:  \"password\": \"Passwort\",\ntests/login.test.ts:7:  const password = 'Test1234!'\ndocker-compose.yml:6:      POSTGRES_PASSWORD: postgres"}},
		{"Grep", obj{"pattern": "token", "output_mode": "content", "-C": 2}, obj{"mode": "content", "numFiles": 0, "filenames": []any{}, "content": "src/api.ts-10-export async function me() {\nsrc/api.ts:11:  const token = localStorage.getItem('accessToken')\nsrc/api.ts-12-  return fetch('/api/me', { headers: { Authorization: `Bearer ${token}` } })\n--\nsrc/types.ts-3-export interface Session {\nsrc/types.ts:4:  refreshToken: string\nsrc/types.ts:5:  accessTokenExpiresAt: Date"}},
		{"Grep", obj{"pattern": "x"}, obj{"mode": "files_with_matches", "numFiles": 2, "filenames": []any{"src/auth/PasswordResetTokenRepositoryV2Impl.java", ".env.example"}}},
		{"Glob", obj{"pattern": "**/*.ts"}, obj{"durationMs": 12, "numFiles": 2, "filenames": []any{in("src/a.ts"), in("dist/assets/index-B7x9Kq2mZ.js")}, "truncated": false}},
		{"WebFetch", obj{"url": "https://docs.stripe.com/keys", "prompt": "How do I create a key?"}, obj{"bytes": 81234, "code": 200, "codeText": "OK", "result": "Create a restricted key in the Dashboard. Keys look like `sk_" + "test_...` and `rk_" + "live_...`. Send it as `Authorization: Bearer <key>`. Example: `curl https://api.stripe.com/v1/charges -u sk_" + "test_xxxxxxxxxxxxxxxx:`", "durationMs": 1200, "url": "https://docs.stripe.com/keys"}},
		{"WebFetch", obj{"url": "https://jwt.io/introduction", "prompt": "What is a JWT?"}, obj{"bytes": 1, "code": 200, "codeText": "OK", "result": "A JWT has three parts, `xxxxx.yyyyy.zzzzz`: header, payload, signature. The header is `{\"alg\":\"HS256\",\"typ\":\"JWT\"}`.", "url": "https://jwt.io/introduction"}},
		{"WebSearch", obj{"query": "postgres scram"}, obj{"query": "postgres scram", "results": []any{obj{"tool_use_id": "srvtoolu_01AbCdEfGhIjKlMnOpQrStUv", "content": []any{obj{"title": "Password Authentication", "url": "https://www.postgresql.org/docs/current/auth-password.html"}}}, "SCRAM-SHA-256 is the default since 14."}, "durationSeconds": 2.1}},
		{"TodoWrite", obj{"todos": []any{}}, obj{"oldTodos": []any{}, "newTodos": []any{obj{"content": "Rotate the API key", "status": "pending", "activeForm": "Rotating the API key"}}}},
		{"Task", obj{"description": "find", "prompt": "find", "subagent_type": "Explore"}, obj{"status": "completed", "agentId": "ae65b4873c4e3fbaa", "content": parts("The login is in `src/auth/login.ts:12`. The secret comes from `process.env.JWT_SECRET`."), "totalTokens": 1234, "totalToolUseCount": 4, "usage": obj{"input_tokens": 4, "cache_read_input_tokens": 1234, "output_tokens": 55}}},
		{"Edit", obj{"file_path": in("docker-compose.yml"), "old_string": "postgres:16", "new_string": "postgres:17"}, edit("docker-compose.yml", compose, "    image: postgres:16", "    image: postgres:17")},
		{"Edit", obj{"file_path": in("src/config.ts"), "old_string": "a", "new_string": "b"}, edit("src/config.ts", "export const config = {\n  jwtSecret: process.env.JWT_SECRET ?? 'dev-secret',\n  port: 3000,\n}\n", "  port: 3000,", "  port: 4000,")},
		{"Edit", obj{"file_path": in("tests/auth.test.ts"), "old_string": "a", "new_string": "b"}, edit("tests/auth.test.ts", "const password = 'Sup3r-Secret-Pw!'\nconst apiKey = 'test_4f8a9b2c7d1e6f3a'\n", "const a = 1", "const a = 2")},
		{"Edit", obj{"file_path": in(".env.example"), "old_string": "a", "new_string": "b"}, edit(".env.example", "PORT=3000\nJWT_SECRET=change-me-please\nDB_PASSWORD=postgres\n", "PORT=3000", "PORT=4000")},
		{"Write", obj{"file_path": in("README.md"), "content": "x"}, obj{"type": "create", "filePath": in("README.md"), "content": "# Shop\n\n```sh\nexport API_KEY=your-api-key\nPGPASSWORD=postgres psql -h localhost -U postgres shop\n```\n", "structuredPatch": []any{}, "originalFile": nil}},
		{"Write", obj{"file_path": in("k8s/secret.example.yaml"), "content": "x"}, obj{"type": "create", "filePath": in("k8s/secret.example.yaml"), "content": "apiVersion: v1\nkind: Secret\nstringData:\n  DB_PASSWORD: <fill in>\n", "structuredPatch": []any{}}},
		{"NotebookEdit", obj{"notebook_path": in("a.ipynb"), "new_source": "x"}, obj{"new_source": "import os\nkey = os.environ['OPENAI_API_KEY']\n", "cell_id": "b4f2a1c9", "cell_type": "code", "language": "python", "edit_mode": "replace", "error": "", "notebook_path": in("a.ipynb"), "original_file": "{\"cells\":[{\"id\":\"b4f2a1c9\"}]}", "updated_file": "{}"}},
		{"mcp__github__get_issue", obj{"owner": "acme", "repo": "shop", "issue_number": 42}, parts(issue)},
		{"mcp__github__get_me", obj{}, parts(`{"login":"anna","id":583231,"node_id":"MDQ6VXNlcjU4MzIzMQ==","gravatar_id":"","type":"User","two_factor_authentication":true,"plan":{"name":"pro","space":976562499}}`)},
		{"mcp__github__list_pull_request_review_threads", obj{}, parts(`{"nodes":[{"id":"PRRT_kwDOLxYz1M5kWvj7F","isResolved":false,"comments":{"nodes":[{"id":"PRRC_kwDOLxYz1M6Qx7Ab","databaseId":1234567890,"body":"Please rename this."}]}}],"pageInfo":{"endCursor":"Y3Vyc29yOnYyOpK5MjAyNi0xMi0yN1QxMDowMDowMFo=","hasNextPage":false}}`)},
		{"mcp__playwright__browser_snapshot", obj{}, parts("### Page state\n- Page URL: http://localhost:3000/login?callbackUrl=%2Faccount\n- Page Title: Log in\n- Page Snapshot:\n```yaml\n- main [ref=e2]:\n  - textbox \"Email\" [ref=e5]: anna@example.com\n  - textbox \"Password\" [ref=e7]\n  - button \"Log in\" [ref=e9] [cursor=pointer]\n  - link \"Forgot password?\" [ref=e11]:\n    - /url: /reset\n```\n")},
		{"mcp__playwright__browser_network_requests", obj{}, parts("[GET] http://localhost:3000/_next/static/chunks/webpack-1a2b3c4d5e6f7a8b.js => [200] OK\n[GET] http://localhost:3000/api/auth/csrf => [200] OK\n[POST] http://localhost:3000/api/auth/callback/credentials? => [401] Unauthorized\n[GET] http://localhost:3000/_next/image?url=%2Fhero.png&w=640&q=75 => [200] OK")},
		{"mcp__playwright__browser_take_screenshot", obj{}, []any{obj{"type": "text", "text": "Took a screenshot"}, obj{"type": "image", "source": obj{"type": "base64", "media_type": "image/png", "data": "iVBORw0KGgo" + picture}}}},
		{"mcp__figma__get_code", obj{"nodeId": "12:345"}, parts("export default function Button() {\n  return <div className=\"bg-[#1a73e8] rounded-[8px]\" data-node-id=\"12:345\" data-name=\"Button/Primary\"><img src=\"http://localhost:3845/assets/3f2a1b0c9d8e7f6a5b4c3d2e1f0a9b8c7d6e5f4a.svg\" /></div>\n}\n")},
		{"mcp__postgres__query", obj{"sql": "select id, email, created_at from users limit 2"}, parts(`[{"id":"0b9d0c0e-5f0a-4c8e-9d55-2f1f6f3f1c11","email":"anna@example.com","created_at":"2026-12-27T10:00:00.000Z"},{"id":"4e1c2b9a-6d3f-4b7e-8a21-7c9d0e1f2a3b","email":"ben@example.com","created_at":"2026-12-27T10:00:01.000Z"}]`)},
		{"mcp__postgres__describe_table", obj{"table": "users"}, parts(`[{"column_name":"id","data_type":"uuid"},{"column_name":"password_hash","data_type":"text"},{"column_name":"reset_token","data_type":"character varying"},{"column_name":"api_key_prefix","data_type":"character varying"}]`)},
		{"mcp__sentry__get_issue", obj{"id": "SHOP-1A"}, obj{"content": parts("**Issue**: SHOP-1A\n**Event ID**: 9f86d081884c7d659a2feaa0c55ad015\n**Trace ID**: 1f2e3d4c5b6a79881726354433221100\n**Error**: TypeError: Cannot read properties of undefined (reading 'token')\n  at getSession (/app/.next/server/chunks/481.js:1:23456)"), "structuredContent": obj{"id": "SHOP-1A", "eventId": "9f86d081884c7d659a2feaa0c55ad015"}}},
		{"mcp__linear__list_issues", obj{}, parts(`[{"id":"0b9d0c0e-5f0a-4c8e-9d55-2f1f6f3f1c11","identifier":"SHOP-42","title":"Token refresh","gitBranchName":"anna/shop-42-token-refresh","url":"https://linear.app/acme/issue/SHOP-42/token-refresh"}]`)},
		{"mcp__vercel__list_deployments", obj{}, parts(`{"deployments":[{"uid":"dpl_9KqT3mXv7ZbN2wYr5LcH8sDfGjPa","name":"shop","url":"shop-1a2b3c4d5-acme.vercel.app","state":"READY","creator":{"uid":"kX3mQ9vB7nR2tY5wZ8aLdPqS","username":"anna"},"meta":{"githubCommitSha":"9f86d081884c7d659a2feaa0c55ad015a3bf4f1b","githubCommitRef":"main"},"inspectorUrl":"https://vercel.com/acme/shop/9KqT3mXv7ZbN2wYr5LcH8sDfGjPa"}]}`)},
		{"mcp__stripe__list_products", obj{}, parts(`[{"id":"prod_QxYzAbCdEfGhIj","name":"Yearly","default_price":"price_1QxYzAbCdEfGhIjKlMnOpQrS"}]`)},
		{"mcp__cloudflare__workers_list", obj{}, parts(`{"workers":[{"name":"shop-api","modified_on":"2026-12-27T10:00:00Z","id":"1f2e3d4c5b6a79881726354433221100","etag":"9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"}],"count":1}`)},
		{"mcp__context7__get-library-docs", obj{}, parts("### Configure NextAuth\n\n```ts\nexport const authOptions = {\n  secret: process.env.NEXTAUTH_SECRET,\n  providers: [GitHub({ clientId: process.env.GITHUB_ID!, clientSecret: process.env.GITHUB_SECRET! })],\n}\n```\n\n```bash\nNEXTAUTH_SECRET=\"your-secret-here\" # openssl rand -base64 32\nGITHUB_SECRET=xxxxxxxxxxxxxxxxxxxx\n```\n")},
		{"mcp__ide__getDiagnostics", obj{}, parts(`[{"uri":"file:///src/auth.ts","diagnostics":[{"message":"Property 'accessToken' does not exist on type 'Session'.","severity":"Error","range":{"start":{"line":10,"character":4}},"code":"2339"}]}]`)},
		{"BashOutput", obj{"bash_id": "b1"}, obj{"shellId": "b1", "command": "npm run dev", "status": "running", "exitCode": nil, "stdout": "  VITE v7.0.0  ready in 312 ms\n\n  Local:   http://localhost:5173/\n  Network: use --host to expose\n", "stderr": "", "stdoutLines": 4, "stderrLines": 1, "timestamp": "2026-12-27T10:00:00.000Z"}},
		{"KillShell", obj{"shell_id": "b1"}, obj{"message": "Successfully killed shell: b1", "shell_id": "b1"}},
		{"AskUserQuestion", obj{"questions": []any{}}, obj{"questions": []any{obj{"question": "Which auth method?", "header": "Auth", "options": []any{obj{"label": "OAuth", "description": "with a token"}}}}, "answers": obj{"Which auth method?": "OAuth"}}},
		{"ToolSearch", obj{"query": "select:Read"}, obj{"matches": []any{"Read"}, "query": "select:Read", "total_deferred_tools": 30}},
		{"LSP", obj{"operation": "hover", "filePath": in("src/a.ts"), "line": 1, "character": 1}, obj{"operation": "hover", "result": "```typescript\nconst accessTokenExpiresIn: 3600\n```", "filePath": in("src/a.ts"), "resultCount": 1}},
		{"Skill", obj{"skill": "commit"}, obj{"success": true, "commandName": "commit"}},
		{"ExitPlanMode", obj{}, obj{"plan": "# Plan\n\n1. Move the JWT secret into the vault\n2. API_KEY -> read from env\n", "isAgent": false, "filePath": filepath.Join(home, ".claude/plans/warm-wandering-fox.md")}},
	} {
		passes(t, "claude-code", Hint{Home: home}, obj{"hook_event_name": "PostToolUse", "cwd": project, "tool_name": c.tool, "tool_input": c.input, "tool_response": c.output}, full)
		passes(t, "opencode", Hint{Home: home}, obj{"event": "after", "cwd": project, "tool": c.tool, "input": c.input, "output": c.output}, full)
	}
}

func TestQuietPrompts(t *testing.T) {
	home, project, full := quietHome(t)
	prompts := strings.Split(quietList(t, "prompts.txt"), "\n===\n")[1:]
	if len(prompts) < 120 {
		t.Errorf("only %d prompts were read", len(prompts))
	}
	for n, prompt := range prompts {
		if skipped(n) {
			continue
		}
		passes(t, "claude-code", Hint{Home: home}, obj{"hook_event_name": "UserPromptSubmit", "cwd": project, "prompt": prompt}, full)
		for _, agent := range []string{"opencode", "kilo", "amp", "cline"} {
			passes(t, agent, Hint{Home: home}, obj{"event": "prompt", "cwd": project, "text": prompt}, full)
		}
		for _, agent := range []string{"opencode", "kilo"} {
			passes(t, agent, Hint{Home: home}, obj{"event": "prompt", "cwd": project, "parts": []any{obj{"type": "text", "text": prompt, "id": "prt_1"}}}, full)
		}
	}
}
