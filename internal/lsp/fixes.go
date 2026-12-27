package lsp

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"claimtag/internal/ipc"
	"claimtag/internal/vault"
)

// Kinds of fixes. An editor can be told to make those of the second kind each
// time a file is saved.
const (
	quickFix = "quickfix"
	fixAll   = "source.fixAll.claimtag"
)

// storeCommand puts a value that the vault does not know into it.
const storeCommand = "claimtag.store"

type textEdit struct {
	Range   span   `json:"range"`
	NewText string `json:"newText"`
}

type action struct {
	Title       string          `json:"title"`
	Kind        string          `json:"kind"`
	IsPreferred bool            `json:"isPreferred,omitempty"`
	Edit        any             `json:"edit,omitempty"`
	Command     *command        `json:"command,omitempty"`
	Diagnostics json.RawMessage `json:"diagnostics,omitempty"`
}

type command struct {
	Title     string `json:"title"`
	Command   string `json:"command"`
	Arguments []any  `json:"arguments"`
}

// storing is the argument of storeCommand. It says where the value stands and
// not what it is.
type storing struct {
	URI   string `json:"uri"`
	Range span   `json:"range"`
	Name  string `json:"name"`
}

// actions are the fixes for what is marked in a range.
func (s *server) actions(uri string, at span, only []string) any {
	out := []action{}
	if !s.client.fixes {
		return out
	}
	_, text, lines, finds, version := s.fresh(uri)
	if lines == nil {
		return out
	}
	wanted := func(kind string) bool {
		return len(only) == 0 || slices.ContainsFunc(only, func(o string) bool { return kind == o || strings.HasPrefix(kind, o+".") })
	}
	all := masks(lines, finds, "")
	if len(only) > 0 && wanted(fixAll) && len(all) > 0 {
		out = append(out, action{Title: "Replace every original with its mask", Kind: fixAll, Edit: s.edit(uri, version, all)})
	}
	if !wanted(quickFix) {
		return out
	}
	walk := lines.walk()
	from, to := lines.offset(at.Start.Line, at.Start.Character), lines.offset(at.End.Line, at.End.Character)
	known := 0
	for _, f := range finds {
		if f.end < from || f.start > to {
			continue
		}
		if f.known {
			known++
			out = append(out, action{Title: "Replace with the mask of " + f.name, Kind: quickFix, IsPreferred: true,
				Edit: s.edit(uri, version, []textEdit{{walk.span(f.start, f.end), f.with}})})
			continue
		}
		if name, ok := s.storable(f, text); ok {
			title := "Put it into the vault as " + name + ", and its mask here"
			out = append(out, action{Title: title, Kind: quickFix,
				Command: &command{title, storeCommand, []any{storing{uri, walk.span(f.start, f.end), name}}}})
		}
	}
	if known > 0 && len(all) > 1 {
		out = append(out, action{Title: fmt.Sprintf("Replace all %d originals in this file with their masks", len(all)), Kind: quickFix, Edit: s.edit(uri, version, all)})
	}
	return out
}

// masks are the changes that put the masks in the place of the originals: of
// one secret, or of all without a name.
func masks(lines *lines, finds []find, name string) (out []textEdit) {
	at := lines.walk()
	for _, f := range finds {
		if f.known && (name == "" || f.name == name) {
			out = append(out, textEdit{at.span(f.start, f.end), f.with})
		}
	}
	return out
}

// onSave is what is changed in a file before it is written, when the server
// was started for that.
func (s *server) onSave(uri string) any {
	_, _, lines, finds, _ := s.fresh(uri)
	if lines == nil || !s.opt.MaskOnSave {
		return nil
	}
	if out := masks(lines, finds, ""); len(out) > 0 {
		return out
	}
	return nil
}

// edit is a change of one file. An editor that can do so makes it only when the
// file is still what it was.
func (s *server) edit(uri string, version int, edits []textEdit) any {
	if s.client.versioned {
		return map[string]any{"documentChanges": []any{map[string]any{"textDocument": docID{uri, version}, "edits": edits}}}
	}
	return map[string]any{"changes": map[string]any{uri: edits}}
}

// storable says under which name a value can be put into the vault, and whether
// what stands in the file is the value: with a backslash in it, or more spaces
// at the beginning of its lines, it is written in the way of some language, and
// the program that uses it reads something else.
func (s *server) storable(f find, text string) (string, bool) {
	value := text[f.start:f.end]
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.said != vaultOpen || !s.client.applies || f.form != "" || len(value) < vault.MinValueLen || len(value) > vault.MaxValueLen ||
		strings.ContainsAny(value, "\\\x00") || strings.Contains(value, "\n ") || strings.Contains(value, "\n\t") ||
		strings.HasPrefix(f.rule, "url") && strings.Contains(value, "%") {
		return "", false
	}
	name := vaultName(f)
	taken := func(n string) bool {
		return slices.ContainsFunc(s.secrets, func(m vault.Meta) bool { return m.Name == n })
	}
	for n, first := 2, name; taken(name); n++ {
		name = fmt.Sprintf("%.60s_%d", first, n)
	}
	return name, true
}

var notInNames = regexp.MustCompile(`[^A-Za-z0-9_.-]+`)

// vaultName makes a name for the vault from the one that stands beside a value,
// or from what the value is.
func vaultName(f find) string {
	name := strings.Trim(notInNames.ReplaceAllString(f.under, "_"), "_.-")
	if name == "" {
		if kind, ok := strings.CutPrefix(f.rule, "format/"); ok {
			name = strings.ToUpper(notInNames.ReplaceAllString(strings.ReplaceAll(kind, "-", "_"), "_"))
		}
	}
	if name == "" {
		name = "SECRET"
	}
	if name[0] >= '0' && name[0] <= '9' {
		name = "_" + name
	}
	return name[:min(len(name), 64)]
}

// store puts a value into the vault and has the editor write the mask in its
// place, everywhere in the file.
func (s *server) store(raw json.RawMessage) {
	var a storing
	json.Unmarshal(raw, &a)
	_, text, lines, finds, _ := s.fresh(a.URI)
	i := -1
	if lines != nil {
		walk := lines.walk()
		i = slices.IndexFunc(finds, func(f find) bool { return !f.known && walk.span(f.start, f.end) == a.Range })
	}
	if i < 0 {
		s.show(showWarning, "the text has changed meanwhile. Nothing was put into the vault.")
		return
	}
	if name, ok := s.storable(finds[i], text); !ok || name != a.Name {
		s.show(showWarning, "the vault has changed meanwhile. Nothing was put into it; ask for the fixes once more.")
		return
	}
	resp, err := s.opt.Ask(&ipc.Request{Op: ipc.OpAdd, Name: a.Name, Value: []byte(text[finds[i].start:finds[i].end])})
	switch {
	case err != nil:
		s.show(showWarning, "the vault did not answer. Nothing was put into it.")
		return
	case !resp.OK:
		s.show(showWarning, "it was not put into the vault: "+resp.Error)
		return
	}
	// The vault knows it now, in every place and encoding.
	s.list(0)
	s.mu.Lock()
	if d := s.docs[a.URI]; d != nil {
		d.seen = -1
	}
	s.mu.Unlock()
	_, _, lines, finds, version := s.fresh(a.URI)
	edits := masks(lines, finds, a.Name)
	s.mu.Lock()
	s.asked++
	id := fmt.Sprintf("claimtag-%d", s.asked)
	s.waiting[id] = a.Name
	s.mu.Unlock()
	s.send(map[string]any{"id": id, "method": "workspace/applyEdit", "params": map[string]any{
		"label": "claimtag: the mask of " + a.Name, "edit": s.edit(a.URI, version, edits)}})
}

// answered takes the editor's answer to an edit it was asked to make.
func (s *server) answered(m *message) {
	var id string
	json.Unmarshal(m.ID, &id)
	s.mu.Lock()
	name := s.waiting[id]
	delete(s.waiting, id)
	s.mu.Unlock()
	if name == "" {
		return
	}
	var r struct {
		Applied bool `json:"applied"`
	}
	json.Unmarshal(m.Result, &r)
	if !r.Applied {
		s.show(showWarning, name+" is in the vault, but the editor did not put its mask into the file. The original still stands there, and is marked.")
		return
	}
	s.show(showInfo, name+" is in the vault, and its mask is in the file. A program gets the original through the broker: 'claimtag bind "+name+"' says where it may go.")
}
