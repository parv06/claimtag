package match

import "testing"

func TestHitSaysHowTheSecretWasWritten(t *testing.T) {
	for _, c := range []struct {
		form           string
		block, encoded bool
	}{
		{"plain", false, false},
		{"url", false, false},
		{"html", false, false},
		{"base64", false, true},
		{"hex", false, true},
		{"base32", false, true},
		{"base64>hex", false, true},
		{"url>base64", false, true},
		{"gzip", true, false},
		{"zlib", true, false},
		{"base64>gzip", true, false},
		{"base64>gzip>base64", true, false},
		{"hex>zlib>url", true, false},
	} {
		h := Hit{Form: c.form}
		if h.WholeBlock() != c.block || h.InEncodedText() != c.encoded {
			t.Errorf("%s: whole block %v, encoded text %v", c.form, h.WholeBlock(), h.InEncodedText())
		}
	}
}
