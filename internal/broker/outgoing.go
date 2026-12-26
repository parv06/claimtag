package broker

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"

	"claimtag/internal/match"
	"claimtag/internal/vault"
)

// An original goes to the host it is bound to, and to no other. The broker puts
// in only the one that a request has the mask of. A program can have another
// one from somewhere else, and send it along: a tool that attaches its log to a
// bug report, or one that was tricked. What goes through the broker is searched
// for that, wherever the caller is.

// errStray ends a request in whose body such an original was seen.
var errStray = errors.New("an original of the vault that is not bound to this host")

// strays are the secrets among hits that have no business at a host.
func strays(v *vault.Vault, hits []match.Hit, scheme, host string) (ids []string) {
	if len(hits) == 0 {
		return nil
	}
	at := map[string]bool{}
	for _, m := range v.List() {
		at[m.ID] = m.Binding != nil && m.Binding.Scheme == scheme && strings.EqualFold(m.Binding.Host, host)
	}
	for _, id := range hitIDs(hits) {
		if !at[id] {
			ids = append(ids, id)
		}
	}
	return ids
}

// strayInHead looks for such an original in the address and in the headers of
// a request.
func (b *Broker) strayInHead(v *vault.Vault, r *http.Request, bd *vault.Binding, path string) ([]string, *refusal) {
	look := []string{path, r.URL.Query().Encode()}
	for _, values := range r.Header {
		look = append(look, values...)
	}
	for _, text := range look {
		_, hits, open := b.srv.MaskBytes([]byte(text))
		if !open {
			return nil, refused(http.StatusServiceUnavailable, "the vault is locked")
		}
		if ids := strays(v, hits, bd.Scheme, bd.Host); len(ids) > 0 {
			return ids, refused(http.StatusUnprocessableEntity, "the address or a header of the request holds "+errStray.Error()+"; nothing was sent")
		}
	}
	return nil, nil
}

// readFirst is how much of a body is read before the host is called. A body
// that is no longer is known to be clean before anything goes out.
const readFirst = 1 << 20

// A checkedBody passes a request's body on, byte for byte, as far as it has been
// searched. It ends with errStray before an original goes out whole.
type checkedBody struct {
	src   io.ReadCloser
	seen  *match.Writer
	stray func([]match.Hit) []string
	ids   []string // the secrets that ended it

	buf    []byte // for reading
	raw    []byte // read and not yet passed on
	passed int    // how much of the body has left raw
	ready  int    // how much of raw may go
	err    error
}

func (b *Broker) checkBody(v *vault.Vault, body io.ReadCloser, bd *vault.Binding) (*checkedBody, bool) {
	seen, open := b.srv.MaskWriter(io.Discard)
	if !open {
		return nil, false
	}
	return &checkedBody{src: body, seen: seen, buf: make([]byte, 32<<10), stray: func(hits []match.Hit) []string { return strays(v, hits, bd.Scheme, bd.Host) }}, true
}

// fill reads and searches one piece more.
func (c *checkedBody) fill() {
	n, err := c.src.Read(c.buf)
	c.raw = append(c.raw, c.buf[:n]...)
	was := len(c.seen.Hits())
	_, looked := c.seen.Write(c.buf[:n])
	if err != nil && looked == nil {
		looked = c.seen.Close()
	}
	if hits := c.seen.Hits(); len(hits) > was {
		if c.ids = c.stray(hits[was:]); len(c.ids) > 0 {
			c.err, c.ready = errStray, 0
			clear(c.raw)
			return
		}
	}
	switch {
	case looked != nil: // the vault locked meanwhile
		c.err, c.ready = looked, 0
	default:
		c.err, c.ready = err, c.seen.Passed()-c.passed
	}
}

func (c *checkedBody) Read(p []byte) (int, error) {
	for c.ready == 0 && c.err == nil {
		c.fill()
	}
	if c.ready == 0 {
		return 0, c.err
	}
	n := copy(p, c.raw[:c.ready])
	rest := copy(c.raw, c.raw[n:])
	c.raw = c.raw[:rest]
	c.passed, c.ready = c.passed+n, c.ready-n
	return n, nil
}

func (c *checkedBody) Close() error { return c.src.Close() }

// first returns the body for the outgoing request once its beginning has been
// read, and the error that its beginning ended with.
func (c *checkedBody) first() (io.ReadCloser, error) {
	var head bytes.Buffer
	_, err := io.CopyN(&head, c, readFirst)
	switch {
	case errors.Is(err, io.EOF):
		return io.NopCloser(&head), nil
	case err != nil:
		return nil, err
	}
	return struct {
		io.Reader
		io.Closer
	}{io.MultiReader(&head, c), c}, nil
}
