package lsp

import (
	"regexp"
	"strings"

	"claimtag/internal/vault"
)

var standardMask = regexp.MustCompile(`ctag_[a-z2-7]{26}`)

// nearMask is how far around the pointer a mask is looked for. One in the
// shape of a key is as long as the key.
const nearMask = 8 << 10

// hover says what the mask under the pointer stands for. It answers nothing
// for everything else: marks are shown by the editor itself.
func (s *server) hover(uri string, at place) any {
	s.mu.Lock()
	d := s.docs[uri]
	if d == nil {
		s.mu.Unlock()
		return nil
	}
	text, lines := d.text, d.lines
	s.mu.Unlock()

	if at.Line < 0 || at.Line >= len(lines.starts) {
		return nil
	}
	pointer := lines.offset(at.Line, at.Character)
	start, end := lines.bounds(at.Line)
	from, to := max(start, pointer-nearMask), min(end, pointer+nearMask)

	first, last, _ := s.maskAt(text[from:to], pointer-from)
	if first < 0 {
		return nil
	}
	// Ask for the list anew: the secret can have been bound since.
	s.list(0)
	_, _, meta := s.maskAt(text[from:to], pointer-from)
	kind := "plaintext"
	if s.client.markdown {
		kind = "markdown"
	}
	return map[string]any{
		"contents": map[string]any{"kind": kind, "value": about(meta, s.client.markdown)},
		"range":    lines.walk().span(from+first, from+last),
	}
}

// maskAt returns where the mask is that covers a place in a piece of text, and
// the secret that it stands for when the vault has it. Without a mask there,
// start is -1.
func (s *server) maskAt(piece string, at int) (start, end int, meta *vault.Meta) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range standardMask.FindAllStringIndex(piece, -1) {
		if at < m[0] || at > m[1] {
			continue
		}
		for i := range s.secrets {
			if s.secrets[i].Mask == piece[m[0]:m[1]] {
				return m[0], m[1], &s.secrets[i]
			}
		}
		return m[0], m[1], nil
	}
	for i := range s.secrets {
		shape := s.secrets[i].ShapeMask
		if shape == "" {
			continue
		}
		for from := 0; ; from++ {
			k := strings.Index(piece[from:], shape)
			if k < 0 {
				break
			}
			if from += k; from <= at && at <= from+len(shape) {
				return from, from + len(shape), &s.secrets[i]
			}
		}
	}
	return -1, -1, nil
}

// about says what a mask is. Names and hosts come from the vault. In Markdown
// they stand in code spans, so that nothing in them is read as Markdown.
func about(m *vault.Meta, markdown bool) string {
	code, title := func(s string) string { return s }, "claimtag mask"
	if markdown {
		code, title = func(s string) string { return "`" + strings.ReplaceAll(s, "`", "'") + "`" }, "**claimtag mask**"
	}
	if m == nil {
		return title + "\n\nThis vault does not know it. It may belong to another vault, or its secret was removed."
	}
	out := title + " for " + code(m.Name) + "\n\nThis is not the secret. It opens nothing by itself."
	b := m.Binding
	switch {
	case b == nil:
		return out + "\n\nIts secret is not bound to an address yet. " + code("claimtag bind "+m.Name) + " in a terminal says where the vault may send it."
	case b.Scheme == vault.SchemePostgres:
		where := "\n\nThe vault puts the original in for a login to the PostgreSQL server " + code(b.Host)
		if b.Database != "" {
			where += ", database " + code(b.Database)
		}
		if b.User != "" {
			where += ", user " + code(b.User)
		}
		return out + where + "."
	}
	return out + "\n\nThe vault puts the original in for requests to " + code(b.Scheme+"://"+b.Host+b.PathPrefix) + " (" + strings.Join(b.Methods, ", ") +
		"), in the header " + code(b.Header) + ". A program reaches it at the address in " + code("CLAIMTAG_URL_"+strings.ToUpper(strings.ReplaceAll(b.Alias, "-", "_"))) + " when it is started with " + code("claimtag run") + "."
}
