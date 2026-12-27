package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"unicode/utf8"

	"claimtag/internal/detect"
	"claimtag/internal/hook"
	"claimtag/internal/ipc"
	"claimtag/internal/match"
	"claimtag/internal/scrub"
	"claimtag/internal/secmem"
)

// claimtag's module for Claude Code (plugins/claude-code/hooks/register.js) is
// shown every request that Claude Code itself sends. It gives the body to
// "claimtag filter --request", and is told what has to be changed in it. The
// body does not come back: a module reads no more than 4 MiB of what a program
// prints, and a conversation can be longer.

// requestAnswer is what the module is told, as JSON.
type requestAnswer struct {
	// Length is how long the body is, in the unit that JavaScript counts in.
	// The module compares it with its own. Where they differ, the places below
	// are not the ones that are meant.
	Length int `json:"length"`
	// Edits come in the order of the text and do not overlap.
	Edits []requestEdit `json:"edits"`
	// Gates are the addresses of claimtag's gate, for a tool that was started
	// behind it. What is sent there is looked at there.
	Gates []string `json:"gates,omitempty"`
	// Warn is for the person.
	Warn string `json:"warn,omitempty"`
}

// requestEdit puts Text in the place of what stands from Start to End.
type requestEdit struct {
	Start int    `json:"start"`
	End   int    `json:"end"`
	Text  string `json:"text"`
}

const requestUnknown = "the vault is locked or not running, so its secrets are not recognised in what goes to the model. What looks like a secret is still taken out. 'claimtag unlock' opens the vault, and 'claimtag doctor' says more."

// filterRequest answers about the request on standard input. It fails when the
// request could not be looked at, or must not go out. Neither the answer nor an
// error holds a part of the request.
func filterRequest(agent string) error {
	body, err := io.ReadAll(io.LimitReader(os.Stdin, hook.MaxEvent+1))
	defer secmem.Wipe(body)
	if err != nil {
		return errors.New("this request could not be read")
	}
	cwd, _ := os.Getwd()
	dropProjectVariables(cwd)
	var notes []*ipc.Note
	client := &vaultClient{agent: agent, event: "request", later: &notes}
	p := policy()
	p.KnownOnly = os.Getenv("CLAIMTAG_HIDE_UNKNOWN") == "off"
	p.Personal = personal
	answer, stopped := lookAt(body, client, p)
	if stopped == "" {
		if slices.ContainsFunc(os.Environ(), func(v string) bool { return strings.HasPrefix(v, gateVar) }) {
			answer.Gates = client.gates()
		}
		out := json.NewEncoder(os.Stdout)
		out.SetEscapeHTML(false)
		err = out.Encode(answer)
	}
	client.sendNotes(notes)
	if stopped != "" {
		return errors.New(strings.TrimPrefix(stopped, "claimtag "))
	}
	return err
}

// lookAt works out the answer about one request. stopped is the reason why it
// must not go out.
func lookAt(body []byte, client *vaultClient, p hook.Policy) (answer requestAnswer, stopped string) {
	switch {
	case len(body) > hook.MaxEvent:
		client.Note("stop-request", "refused", fmt.Sprintf("a request of more than %d MiB could not be checked", hook.MaxEvent>>20))
		return answer, fmt.Sprintf("claimtag stopped this request before it went to the model: it is larger than %d MiB and could not be checked.", hook.MaxEvent>>20)
	case !utf8.Valid(body):
		client.Note("stop-request", "refused", "a request could not be checked: it is no valid UTF-8")
		return answer, "claimtag stopped this request before it went to the model: it is no valid UTF-8 and could not be checked."
	}
	var edits []scrub.Edit
	answered := true
	look := looker(client, p)
	p.Clean = func(body []byte, kind string) ([]byte, []match.Hit, []detect.Hidden, error) {
		res, there, err := look(body, kind)
		edits, answered = res.Edits, there
		return res.Body, res.Known, res.Hidden, err
	}
	if stopped = hook.Outgoing(body, client, p); stopped != "" {
		return answer, stopped
	}
	answer.Edits, answer.Length = inUTF16(body, edits)
	if !answered {
		answer.Warn = requestUnknown
	}
	return answer, ""
}

// gates are the addresses of the gate that this vault has.
func (c *vaultClient) gates() (addresses []string) {
	resp, err := ipc.Call(socketPath(), &ipc.Request{Op: ipc.OpStatus, Claimed: c.claim()})
	if err != nil || !resp.OK || resp.Status == nil {
		return nil
	}
	for _, g := range resp.Status.Gates {
		addresses = append(addresses, g.URL)
	}
	return addresses
}

// inUTF16 gives the changes in a text the way JavaScript counts: a character
// outside the first 65,536 has the length two. Every change is as short as it
// can be, because a long text may differ in one word.
func inUTF16(body []byte, edits []scrub.Edit) (out []requestEdit, length int) {
	out = []requestEdit{}
	at := 0
	to := func(end int) int {
		for ; at < end; at++ {
			switch b := body[at]; {
			case b >= 0xF0:
				length += 2
			case b < 0x80 || b >= 0xC0:
				length++
			}
		}
		return length
	}
	for _, e := range edits {
		was, now := body[e.Start:e.End], e.Text
		head := same(was, now)
		tail := sameEnd(was[head:], now[head:])
		if len(was) == head+tail && len(now) == head+tail {
			continue
		}
		start := to(e.Start + head)
		out = append(out, requestEdit{Start: start, End: to(e.End - tail), Text: string(now[head : len(now)-tail])})
	}
	return out, to(len(body))
}

// same is how many bytes two texts have in common at the beginning, in whole
// characters.
func same(a, b []byte) int {
	n := 0
	for n < min(len(a), len(b)) && a[n] == b[n] {
		n++
	}
	for n > 0 && (n < len(a) && !utf8.RuneStart(a[n]) || n < len(b) && !utf8.RuneStart(b[n])) {
		n--
	}
	return n
}

// sameEnd is the same for the end.
func sameEnd(a, b []byte) int {
	n := 0
	for n < min(len(a), len(b)) && a[len(a)-1-n] == b[len(b)-1-n] {
		n++
	}
	for n > 0 && !utf8.RuneStart(a[len(a)-n]) {
		n--
	}
	return n
}
