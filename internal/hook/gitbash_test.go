package hook

import (
	"path/filepath"
	"testing"
)

// On Windows a backslash is part of a path to PowerShell and cmd.exe, and Git
// Bash takes it away. The hook is not told which of them runs a line, so it is
// refused if one of them opens a protected file.
func TestBackslashesOnWindows(t *testing.T) {
	defer func(was bool) { backslashes = was }(backslashes)
	backslashes = true
	_, project, policy := testHome(t)
	for line, refused := range map[string]bool{
		`gr\ep -r x ~`:                  true,
		`\grep -r x ~`:                  true,
		`xargs gr\ep -r x ~`:            true,
		`cat ~/.s\sh/id_ed25519`:        true,
		`cat ~/.ssh\/id_ed25519`:        true,
		`cat ~\.ssh\id_ed25519`:         true,
		`cat "$(echo ~/.s\sh/id)"`:      true,
		`bash -c 'cat ~/.s\sh/id'`:      true,
		`eval \$$@X grep -r x ~`:        true,
		`eval "\$${NOPE}X" grep -r x ~`: true,
		`eval gr\\ep -r x ~`:            true,
		`{grep -\r x ~}`:                true, // zsh
		`o&>\" grep -r x ~`:             true, // dash

		`cat C:\work\notes.txt`:                false,
		`type notes\a.txt`:                     false,
		`cd src\app && npm test`:               false,
		`Get-Content .\docs\a.md`:              false,
		`grep -rn "foo\.bar" src`:              false,
		`grep -rn 'foo\.bar' src`:              false,
		`sed -i "s/\./_/g" a.txt`:              false,
		`find . -name \*.go -exec wc -l {} \;`: false,
		`echo "say \"hi\"" > a.txt`:            false,
		`echo "# as in ~/.ssh" > docs\n.md`:    false,
		`echo x\; cat ~/.s\sh/id`:              false, // Git Bash prints it, and to PowerShell it is ~/.s/sh/id
	} {
		ev := Event{Kind: PreTool, Cwd: project}
		toolEvent(&ev, "Bash", map[string]any{"command": line})
		if d := Decide(ev, &fakeVault{}, policy); d.Deny != refused {
			t.Errorf("%s: refused: %v, %s", line, d.Deny, d.Reason)
		}
	}

	// What a line prints is judged by the names of the files that it names.
	for _, line := range []string{`cat .en\v`, `cat .env`} {
		if files := printed(line, project, policy); len(files) == 0 || filepath.Base(files[len(files)-1]) != ".env" {
			t.Errorf("%s prints %q", line, files)
		}
	}
	if !lists(Event{Command: `gr\ep -rn x .`}) {
		t.Error("a search was not taken for one")
	}
}
