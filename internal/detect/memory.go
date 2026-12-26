package detect

import (
	"hash/maphash"
	"sync"
)

// Memory keeps what was found in texts that come again: a conversation with
// an AI service is sent as a whole with every request, a little longer each
// time. A text is known by its hash. What is kept are the places of the finds
// and the names of the rules, never a part of the text.
//
// The zero value is ready, and may be used from several goroutines.
type Memory struct {
	mu         sync.Mutex
	seeds      [2]maphash.Seed
	young, old map[memoryKey]remembered
}

type memoryKey [2]uint64

type remembered struct {
	finds []Find
	more  bool
}

// memorySize is how many texts are kept before the older half is dropped.
const memorySize = 1 << 14

// search is searchAll, or searchUnder when name is not empty, from memory
// where the same text was searched in the same way before.
func (m *Memory) search(name, text string, opt Options) ([]Find, bool) {
	if m == nil {
		return searchUnder(name, text, opt)
	}
	m.mu.Lock()
	if m.young == nil {
		m.seeds = [2]maphash.Seed{maphash.MakeSeed(), maphash.MakeSeed()}
		m.young = map[memoryKey]remembered{}
	}
	var key memoryKey
	for i := range key {
		var h maphash.Hash
		h.SetSeed(m.seeds[i])
		maphash.WriteComparable(&h, opt)
		h.WriteString(name)
		h.WriteByte(0)
		h.WriteString(text)
		key[i] = h.Sum64()
	}
	got, ok := m.young[key]
	if !ok {
		if got, ok = m.old[key]; ok {
			m.keep(key, got)
		}
	}
	m.mu.Unlock()
	if ok {
		return got.finds, got.more
	}
	finds, more := searchUnder(name, text, opt)
	kept := make([]Find, 0, len(finds))
	for _, f := range finds {
		if f.Sure >= Likely { // the others change nothing
			f.Under = "" // it comes from the text
			kept = append(kept, f)
		}
	}
	m.mu.Lock()
	m.keep(key, remembered{kept, more})
	m.mu.Unlock()
	return kept, more
}

// keep adds one entry. The caller holds the lock.
func (m *Memory) keep(key memoryKey, r remembered) {
	if len(m.young) >= memorySize {
		m.old, m.young = m.young, make(map[memoryKey]remembered, memorySize)
	}
	m.young[key] = r
}
