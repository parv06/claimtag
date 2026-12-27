package identity

import "testing"

func TestAgentOf(t *testing.T) {
	for _, c := range []struct {
		exe, name string
		argv      []string
		want      string
	}{
		// As seen on a machine with Claude Code's own installer: the program file is a version number.
		{"/home/u/.local/share/claude/versions/2.1.358", "claude", []string{"claude"}, "Claude Code"},
		{"/home/u/.local/share/claude/versions/2.1.358", "", nil, "Claude Code"},
		// Installed with npm: the program is node, the script gives it away.
		{"/usr/bin/node", "node", []string{"node", "/usr/lib/node_modules/@anthropic-ai/claude-code/cli.js"}, "Claude Code"},
		{"/usr/bin/node", "node", []string{"node", "/home/u/.npm-global/lib/node_modules/@openai/codex/bin/codex.js"}, "Codex"},
		{"/usr/bin/node", "node", []string{"/usr/bin/node", "/opt/x/node_modules/@google/gemini-cli/dist/index.js"}, "Gemini CLI"},
		{"/usr/local/bin/codex", "codex", nil, "Codex"},
		{`C:\Users\U\AppData\Local\Programs\cursor\Cursor.exe`, "", nil, "Cursor"},
		{"", "aider", nil, "aider"},
		{"/usr/bin/python3", "python3", []string{"python3", "/home/u/.local/bin/aider"}, "aider"},
		{"/usr/bin/node", "node", []string{"node", "/home/u/.vscode/extensions/saoudrizwan.claude-dev-3.2.1/dist/x.js"}, "Cline"},
		{"/usr/bin/node", "node", []string{"node", "/usr/lib/node_modules/@qwen-code/qwen-code/cli.js"}, "Qwen Code"},
		{"/usr/lib/node_modules/@charmland/crush/bin/crush-linux", "", nil, "Crush"},
		{"/usr/bin/node", "node", []string{"node", "/home/u/.vscode/extensions/kilocode.kilo-code-5.1.0/dist/x.js"}, "Kilo Code"},
		// Not AI tools.
		{"/usr/bin/zsh", "zsh", []string{"/usr/bin/zsh"}, ""},
		{"/usr/libexec/gnome-terminal-server", "gnome-terminal-", nil, ""},
		{"/usr/bin/node", "node", []string{"node", "server.js"}, ""},
		{"/usr/share/code/code", "code", nil, ""},
		// A project folder with a tool's name does not make its programs that tool.
		{"/home/u/projects/claude/bin/mytool", "mytool", []string{"/home/u/projects/claude/bin/mytool"}, ""},
		{"/home/u/codex/venv/bin/python3", "python3", []string{"python3", "manage.py"}, ""},
		// The second argument is a program only for a runtime that runs scripts.
		{"/usr/bin/vim", "vim", []string{"vim", "claude"}, ""},
		{"/usr/bin/cat", "cat", []string{"cat", "/usr/local/bin/codex"}, ""},
		{"/usr/bin/python3.12", "python3.12", []string{"python3.12", "/home/u/.local/bin/aider"}, "aider"},
		// Later arguments are not read: they can be anything the user typed.
		{"/usr/bin/grep", "grep", []string{"grep", "-r", "claude", "/usr/local/bin/codex"}, ""},
		{"", "", nil, ""},
	} {
		if got := agentOf(c.exe, c.name, c.argv); got != c.want {
			t.Errorf("agentOf(%q, %q, %q) = %q, want %q", c.exe, c.name, c.argv, got, c.want)
		}
	}
}

func TestAIToolWalksTheChain(t *testing.T) {
	p := Peer{PID: -1, Exe: "/usr/bin/claimtag", Parents: []Proc{
		{PID: -2, Exe: "/usr/bin/zsh"},
		{PID: -3, Exe: "/home/u/.local/share/claude/versions/2.1.358"},
		{PID: -4, Exe: "/usr/bin/zsh"},
	}}
	if got := AITool(p); got != "Claude Code" {
		t.Errorf("AITool = %q", got)
	}
	p.Parents[1].Exe = "/usr/bin/tmux"
	if got := AITool(p); got != "" {
		t.Errorf("AITool with no tool in the chain = %q", got)
	}
	// A caller that speaks to the socket itself.
	if got := AITool(Peer{PID: -1, Exe: "/usr/local/bin/codex"}); got != "Codex" {
		t.Errorf("AITool of the tool itself = %q", got)
	}
}

// Self must describe a process with at least one program above it.
func TestSelf(t *testing.T) {
	s := Self()
	if s.PID <= 0 || len(s.Parents) == 0 {
		t.Errorf("Self() = %+v", s)
	}
}
