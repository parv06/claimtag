package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Codex makes a recap of a session by itself once its window was left alone for
// half an hour. It is made of what stands in the window, and a prompt that
// claimtag has stopped stands there like any other. So the recap sends that
// prompt to a model after all: seen with Codex 0.164.0 on 27 December 2026.
// Codex switches the hooks off for a recap. It cannot do that where the switch
// is fixed for the machine (see pins.go), and then the hook for prompts stops
// the recap. In the other set-ups the switch auto_recap in the file config.toml
// turns such recaps off. /recap stays, and the refusal of a prompt says what it
// would do.
// https://learn.chatgpt.com/docs/config-file/config-reference

var recapPins = []pin{{table: "tui", name: "auto_recap", on: false,
	why:     "a prompt that claimtag stopped does not go out half an hour later, in a recap",
	without: "When the window of Codex was left alone for half an hour, Codex then makes a recap by itself, and a prompt that claimtag has stopped goes out with it.",
}}

// recapHead is the line above the switch in a user's own file.
const recapHead = "# Added by claimtag. To take it out: claimtag agents remove codex --user"

// ownRecap is the file with the settings of one user.
func ownRecap(at scope) string {
	return filepath.Join(at.movable("CODEX_HOME", ".codex"), "config.toml")
}

// recapChanges is the change that turns the recaps off, and a note for a user
// who has them on by a setting, because that stays.
func recapChanges(path, head string) (changes []change, notes []string) {
	if path == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return []change{{path: path, refused: err}}, nil
	}
	out, added, left, err := setPins(raw, recapPins, head)
	if err != nil {
		return []change{{path: path, refused: fmt.Errorf("%s was left alone: %w. Put this in by hand, so that a prompt that claimtag stopped does not go out later in a recap:\n\n    [tui]\n    %s\n", path, err, recapPins[0])}}, nil
	}
	for _, p := range left {
		p.on = !p.on
		notes = append(notes, path+" says "+p.String()+" under [tui], and that stays. "+p.without)
	}
	if len(added) == 0 {
		return nil, notes
	}
	c := change{path: path, mode: 0o600, content: out, was: &raw, summary: append([]string{"add to [tui]:"}, below(added)...)}
	if len(bytes.TrimSpace(raw)) > 0 {
		c.summary = append(c.summary, "everything else in the file stays as it is")
	}
	return []change{c}, notes
}

// recapRemovals takes the switch out again.
func recapRemovals(path, head string) []change {
	if path == "" {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil && cannotTell(err) {
		return []change{{path: path, refused: fmt.Errorf("claimtag cannot see whether its switch is in this file: %w", err)}}
	}
	if err != nil {
		return nil
	}
	out, took := takePins(raw, recapPins, head)
	if len(took) == 0 {
		return nil
	}
	c := change{path: path, mode: 0o600, content: out, was: &raw, summary: append(append([]string{"take out:"}, below(took)...), "everything else in the file stays as it is")}
	if info, err := os.Lstat(path); err == nil && info.Mode().IsRegular() && len(bytes.TrimSpace(out)) == 0 {
		c.content, c.gone, c.summary = nil, true, []string{"delete this file: it holds a switch that claimtag has set, and nothing else"}
	}
	return []change{c}
}

// codexRecap says what goes out as long as Codex makes recaps by itself. asked
// says that the hooks for the whole machine are set up and cannot be switched
// off: Codex then asks them about the prompt for a recap like any other.
func (d *doctor) codexRecap(own scope, asked bool) {
	p, path := recapPins[0], ownRecap(own)
	raw, _ := d.read(path)
	if _, right := p.in(readToml(raw)); right {
		d.add("ok", "Codex: a prompt that claimtag stopped does not go out later in a recap ("+path+")", "")
	} else if asked {
		d.add("ok", "Codex: a recap that holds a secret is stopped by the hooks for every user of this machine", "")
	} else {
		d.add("warn", "Codex: "+p.without, "Run 'claimtag agents install codex --user', which writes auto_recap = false under [tui] in "+path+". /recap by hand stays: do not use it after such a prompt.")
	}
}

// codexApproved says when nothing shows that the user has approved the hooks in
// the user's own settings. Codex skips them until then. It asks when it starts
// in a terminal. An editor starts it as a server ("codex app-server"), and no
// message says there that hooks are waiting: seen with Codex 0.164.0. Codex
// notes an approval in config.toml, under the name of the file with the hooks.
func (d *doctor) codexApproved(own scope) {
	settings := ownRecap(own)
	hooks := filepath.Join(filepath.Dir(settings), "hooks.json")
	if raw, _ := d.read(hooks); !bytes.Contains(raw, []byte("--agent codex")) {
		return
	}
	raw, _ := d.read(settings)
	for _, name := range []string{hooks, strings.ReplaceAll(hooks, `\`, `\\`)} {
		if bytes.Contains(raw, []byte(name+":")) {
			return
		}
	}
	d.add("warn", "Codex: nothing shows that you have approved the hooks in "+hooks+". Codex skips them until you do, and an editor that starts Codex does not say so",
		"Start codex in a terminal and trust the hooks: it asks when it starts, and so does /hooks. The hooks for every user of the machine need no approval: sudo claimtag agents install codex --system")
}
