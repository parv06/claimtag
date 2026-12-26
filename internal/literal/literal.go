// Package literal finds many short texts in one pass over the data, however
// many they are. It is the automaton of Aho and Corasick (1975), written out
// as a table.
//
// It serves the searches for secrets that are not known to the vault: which
// key formats can be in a text at all, and where a name such as "password"
// stands. The search for the originals themselves is in package match, which
// has other needs (it hides what it looks for, and reads encoded text).
package literal

import "sort"

// Set is a fixed set of texts to look for. It is safe for use by several
// goroutines at once.
type Set struct {
	class [256]uint8 // byte → its class; every byte that no text has is in class 0
	width int32      // how many classes there are
	// next leads from a state and a class to the next state. States are
	// numbered in steps of width, so that a state is also the place where
	// its row begins.
	next  []int32
	first int32     // the states from this one on each end a text
	ends  [][]int32 // for those states: the texts, longest first
	lens  []int
}

// New returns a set of texts. With fold, the case of the letters A to Z does
// not matter; other letters are taken as they are. An empty text is not
// allowed.
func New(texts []string, fold bool) *Set {
	s := &Set{width: 1, lens: make([]int, len(texts))}
	low := func(b byte) byte {
		if fold && b >= 'A' && b <= 'Z' {
			return b + 'a' - 'A'
		}
		return b
	}
	for i, t := range texts {
		if t == "" {
			panic("literal: an empty text is everywhere")
		}
		s.lens[i] = len(t)
		for j := 0; j < len(t); j++ {
			if b := low(t[j]); s.class[b] == 0 {
				if s.width == 256 {
					panic("literal: the texts use every byte there is")
				}
				s.class[b] = uint8(s.width)
				s.width++
			}
		}
	}
	if fold {
		for b := 'A'; b <= 'Z'; b++ {
			s.class[b] = s.class[b+'a'-'A']
		}
	}

	// The tree of all texts. Child 0 means none: nothing leads back to the root.
	w := int(s.width)
	child := make([]int32, w)
	out := [][]int32{nil}
	for i, t := range texts {
		at := 0
		for j := 0; j < len(t); j++ {
			c := int(s.class[t[j]])
			if child[at*w+c] == 0 {
				child[at*w+c] = int32(len(out))
				child = append(child, make([]int32, w)...)
				out = append(out, nil)
			}
			at = int(child[at*w+c])
		}
		out[at] = append(out[at], int32(i))
	}

	// Breadth first: where a state has no child, it goes on as the state of
	// its longest proper ending does, which is nearer to the root and done
	// already. After this every step is one look into the table.
	fail := make([]int32, len(out))
	queue := make([]int32, 0, len(out))
	for c := 0; c < w; c++ {
		if n := child[c]; n != 0 {
			queue = append(queue, n)
		}
	}
	for i := 0; i < len(queue); i++ {
		at := int(queue[i])
		f := int(fail[at])
		out[at] = append(out[at], out[f]...)
		for c := 0; c < w; c++ {
			if n := child[at*w+c]; n != 0 {
				fail[n] = child[f*w+c]
				queue = append(queue, n)
			} else {
				child[at*w+c] = child[f*w+c]
			}
		}
	}

	// States that end a text get the highest numbers, so that one
	// comparison for each byte is enough. The root keeps number 0.
	order := make([]int, len(out))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool { return len(out[order[i]]) == 0 && len(out[order[j]]) > 0 })
	number := make([]int32, len(out))
	for i, old := range order {
		number[old] = int32(i) * s.width
	}
	s.first = int32(len(out)) * s.width
	s.next = make([]int32, len(child))
	for i, old := range order {
		for c := 0; c < w; c++ {
			s.next[i*w+c] = number[child[old*w+c]]
		}
		if len(out[old]) > 0 {
			if n := int32(i) * s.width; n < s.first {
				s.first = n
			}
			s.ends = append(s.ends, out[old])
		}
	}
	return s
}

// Len is the length of a text of the set.
func (s *Set) Len(text int) int { return s.lens[text] }

// Each calls yield for every place where one of the texts stands in data, by
// the place where it ends, and for the same end the longer text first. text is
// the number of the text in the list given to New. Each stops when yield
// returns false.
func (s *Set) Each(data []byte, yield func(text, start int) bool) {
	next, class, first := s.next, &s.class, s.first
	at := int32(0)
	for i := 0; i < len(data); i++ {
		at = next[at+int32(class[data[i]])]
		if at < first {
			continue
		}
		for _, t := range s.ends[(at-first)/s.width] {
			if !yield(int(t), i+1-s.lens[t]) {
				return
			}
		}
	}
}
