package detect

import "claimtag/internal/edits"

// Edits says what to put in the place of everything in text that looks like
// a secret. The places are counted in bytes. opt says what is known of the
// text, and keep, when set, names the values that stay.
func Edits(text string, opt Options, keep func(value string) bool) []edits.Edit {
	h := Hider{Keep: keep}
	h.Look(text, opt)
	var out []edits.Edit
	for _, c := range h.Cuts(text) {
		out = append(out, edits.Edit{Start: c.Start, End: c.End, With: c.StandIn(text), Name: c.Hidden.What})
	}
	return out
}
