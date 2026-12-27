package main

import (
	"errors"
	"slices"
	"sync/atomic"

	"claimtag/internal/atonce"
	"claimtag/internal/detect"
	"claimtag/internal/hook"
	"claimtag/internal/ipc"
	"claimtag/internal/match"
	"claimtag/internal/scrub"
	"claimtag/internal/vault"
)

const (
	// maxQuestion is how much text goes to the vault in one question.
	maxQuestion = 1 << 20
	// maxOpen is how many questions wait for an answer at a time.
	maxOpen = 4
	// maxKept bounds the texts that are kept to be asked about together. A
	// request can carry an archive with far more in it than it is long.
	maxKept = 64 << 20
	// overlap is by how much the pieces overlap when one text is asked about in
	// several. The longest original of all fits in as it is and in a simple
	// encoding, and one of 20 KiB in any (see streamWindow in package match).
	overlap = 256 << 10
)

// errLong is for a text that has to be changed and is too long for the vault
// to do it.
var errLong = errors.New("a single text in the request is longer than 8 MiB and holds an original of the vault, which cannot be replaced there")

// cleaner returns the function that takes the secrets out of a whole request
// before it goes to an AI service, for tools whose plugin gets to see one. kind
// is its content type; "" stands for JSON. The body comes back itself when
// there is nothing in it.
//
// The rules are those of the gate (see package scrub). The gate holds the
// matcher of the vault and asks it about every text by itself. Here the vault
// is another program, and a conversation has thousands of texts: a question for
// each would hold up every answer of the AI tool. So a request is gone through
// twice. The first time its texts are only written down. The vault gets them in
// a few long questions, and the second time each has its answer. It is the same
// answer that a question of its own would have got (see match.Join).
//
// When the vault does not answer, its originals are not recognised, and what
// looks like a secret is hidden all the same: this is what happens to the output
// of a single tool then. An error means that the request could not be looked
// at. It never holds a part of the request.
func cleaner(client *vaultClient, p hook.Policy) func(body []byte, kind string) (clean []byte, found []match.Hit, hidden []detect.Hidden, err error) {
	look := looker(client, p)
	return func(body []byte, kind string) ([]byte, []match.Hit, []detect.Hidden, error) {
		res, _, err := look(body, kind)
		return res.Body, res.Known, res.Hidden, err
	}
}

// looker is the cleaner with all that it knows: also where it changed the body,
// and whether the vault answered.
func looker(client *vaultClient, p hook.Policy) func(body []byte, kind string) (res scrub.Result, answered bool, err error) {
	return func(body []byte, kind string) (scrub.Result, bool, error) {
		claim := client.claim()
		q := newQuestions(func(text []byte) ([]byte, []match.Hit, error) {
			return maskedBy(func() (*ipc.Response, error) {
				return ipc.Call(socketPath(), &ipc.Request{Op: ipc.OpMaskText, Text: text, Claimed: claim})
			})
		})
		res, err := q.look(&scrub.Scrubber{IsMask: client.IsMask, KnownOnly: p.KnownOnly, Personal: p.Personal}, body, kind)
		return res, !q.down.Load(), err
	}
}

// maskedBy is the answer of the vault to one question. It says that it is
// locked, too, when secrets were added while the question waited, and then the
// rest of the request would go out without it. So it is asked again.
func maskedBy(call func() (*ipc.Response, error)) ([]byte, []match.Hit, error) {
	for try := 1; ; try++ {
		resp, err := call()
		switch {
		case err != nil:
			return nil, nil, err
		case resp.OK:
			return resp.Text, resp.Hits, nil
		case resp.Code != ipc.CodeLocked || try == 3:
			return nil, nil, errors.New(resp.Code)
		}
	}
}

// questions are those about one request.
type questions struct {
	// ask is one question to the vault.
	ask func(text []byte) ([]byte, []match.Hit, error)
	// joined is how much text is asked about together, and most is the
	// longest text that the vault takes.
	joined, most, overlap int

	texts [][]byte
	at    map[string]int // where a text stands in texts
	found []match.Found  // the answers; Text is nil where there is none
	down  atomic.Bool    // the vault did not answer: it is not asked again
	long  atomic.Bool    // there is something in a text that is too long
}

func newQuestions(ask func(text []byte) ([]byte, []match.Hit, error)) *questions {
	return &questions{ask: ask, joined: maxQuestion, most: hook.MaxText, overlap: overlap}
}

func (q *questions) look(s *scrub.Scrubber, body []byte, kind string) (scrub.Result, error) {
	if kind == "" {
		kind = "application/json"
	}
	if err := q.collect(body, kind); err != nil {
		return scrub.Result{}, err
	}
	if q.askAll(); q.long.Load() {
		return scrub.Result{}, errLong
	}
	s.Known = q.known
	res, err := s.Body(body, kind)
	if err == nil && q.long.Load() {
		err = errLong // the body is one text
	}
	switch {
	case err != nil:
		return scrub.Result{}, err
	case res.Changed() == 0:
		return scrub.Result{Body: body}, nil
	}
	return res, nil
}

// collect writes down the texts that the vault will be asked about. All but
// the body itself: that is asked about at the end, with its masks.
func (q *questions) collect(body []byte, kind string) error {
	q.at = map[string]int{}
	size := 0
	first := scrub.Scrubber{KnownOnly: true, Known: func(text []byte) ([]byte, []match.Hit, bool) {
		if len(text) < vault.MinValueLen || size > maxKept || len(text) == len(body) && &text[0] == &body[0] {
			return text, nil, true
		}
		if _, ok := q.at[string(text)]; !ok {
			q.at[string(text)] = len(q.texts)
			q.texts = append(q.texts, text)
			size += len(text)
		}
		return text, nil, true
	}}
	_, err := first.Body(body, kind)
	return err
}

func (q *questions) askAll() {
	q.found = make([]match.Found, len(q.texts))
	groups := match.Join(q.texts, vault.MinValueLen, q.joined)
	atonce.Each(len(groups), maxOpen, func(i int) { q.askGroup(groups[i]) })
}

func (q *questions) askGroup(j match.Joined) {
	masked, hits, ok := q.question(j.Text())
	if !ok {
		return
	}
	found, ok := j.Split(masked, hits)
	for k, i := range j.Parts {
		switch {
		case ok:
			q.found[i] = found[k]
		case len(j.Parts) == 1:
			q.found[i] = match.Found{Text: masked, Hits: hits}
		default:
			if masked, hits, ok := q.question(q.texts[i]); ok {
				q.found[i] = match.Found{Text: masked, Hits: hits}
			}
		}
	}
}

// question asks about one text and says no when the vault does not answer. A
// text that is too long for one question stays as it is, whatever is in it.
func (q *questions) question(text []byte) ([]byte, []match.Hit, bool) {
	if len(text) > q.most {
		hits := q.inPieces(text)
		if len(hits) > 0 {
			q.long.Store(true)
		}
		return text, hits, len(hits) > 0 || !q.down.Load()
	}
	if q.down.Load() {
		return nil, nil, false
	}
	masked, hits, err := q.ask(text)
	if err != nil {
		q.down.Store(true)
		return nil, nil, false
	}
	return masked, hits, true
}

// inPieces asks about a long text in pieces that overlap, several at a time. It
// returns what is in it, and not where.
func (q *questions) inPieces(text []byte) []match.Hit {
	length := min(max((len(text)-q.overlap)/maxOpen+q.overlap, 3*q.overlap), q.most)
	var pieces [][]byte
	for len(text) > length {
		pieces = append(pieces, text[:length])
		text = text[length-q.overlap:]
	}
	pieces = append(pieces, text)
	found := make([][]match.Hit, len(pieces))
	atonce.Each(len(pieces), maxOpen, func(i int) { _, found[i], _ = q.question(pieces[i]) })
	return slices.Concat(found...)
}

// known is the answer about one text, for the scrubber. Without the vault it
// goes on: what looks like a secret is still found.
func (q *questions) known(text []byte) ([]byte, []match.Hit, bool) {
	var f match.Found
	i, ok := q.at[string(text)]
	switch {
	case ok:
		f = q.found[i]
	case len(text) > 3*q.overlap:
		// The body as it goes out, to see whether anything is left in it.
		if f.Hits = q.inPieces(text); len(f.Hits) == 0 {
			return text, nil, true
		}
	}
	if f.Text == nil && len(text) >= vault.MinValueLen {
		f.Text, f.Hits, _ = q.question(text)
	}
	if len(f.Hits) == 0 {
		return text, nil, true
	}
	return f.Text, f.Hits, true
}
