package leakscan

import (
	"encoding/base64"
	"encoding/hex"
	"testing"
)

func TestFindsEveryOrdinaryForm(t *testing.T) {
	secret := []byte("FAKE-demo$/+@pass!#%&=?word/x+Z")
	cases := map[string]string{
		"plain":        "x=" + string(secret),
		"hex":          hex.EncodeToString(secret),
		"base64":       base64.StdEncoding.EncodeToString(secret),
		"base64 off 1": base64.StdEncoding.EncodeToString(append([]byte("a"), secret...)),
		"base64 off 2": base64.StdEncoding.EncodeToString(append([]byte("ab:"), secret...)),
		"base64url":    base64.RawURLEncoding.EncodeToString(append([]byte(`{"k":"`), secret...)),
		"wrapped":      base64.StdEncoding.EncodeToString(secret)[:20] + "\n" + base64.StdEncoding.EncodeToString(secret)[20:],
	}
	for name, data := range cases {
		if len(Find([]byte(data), secret)) == 0 {
			t.Errorf("%s: not found", name)
		}
	}
	if got := Find([]byte("nothing to see here, only a ctag_ mask"), secret); len(got) != 0 {
		t.Errorf("false alarm: %v", got)
	}
}
