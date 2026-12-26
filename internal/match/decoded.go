package match

// Decoded calls yield for every way a part of data decodes through one
// ordinary encoding, exactly as the matcher reads encoded text when it looks
// for a known secret (see peel). It is for a caller that looks for
// something else in the decoded text, such as the shape of a key.
//
// yield gets the name of the encoding, the decoded bytes, and a function
// that gives the place in data that a part of the decoded bytes came from.
// None of the three may be used after yield has returned.
//
// minLen is the length of the shortest decoded text that is worth
// reporting. room is how many bytes compressed data may still expand to;
// what is used is taken off it.
func Decoded(data []byte, minLen int, room *int, yield func(form string, decoded []byte, source func(start, end int) (int, int))) {
	peel(data, minLen, room, func(v *view) {
		yield(v.form, v.data, func(start, end int) (int, int) {
			if start < 0 || end > len(v.data) || start >= end {
				return 0, 0
			}
			return int(v.from[start]), int(v.to[end-1])
		})
	})
}
