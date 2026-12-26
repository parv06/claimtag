package detect

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"testing"
)

// complete puts the digit behind n that makes check true.
func complete(t *testing.T, n string, check func(string) bool) string {
	t.Helper()
	for d := range 10 {
		if whole := n + fmt.Sprint(d); check(whole) {
			return whole
		}
	}
	t.Fatalf("no check digit fits %s", n)
	return ""
}

func grouped(n, sep string, sizes ...int) string {
	var parts []string
	for _, size := range sizes {
		parts = append(parts, n[:size])
		n = n[size:]
	}
	return strings.Join(parts, sep)
}

// madeIBAN works the check digits out for a country and an account.
func madeIBAN(t *testing.T, country, account string) string {
	t.Helper()
	for i := range 97 {
		if n := fmt.Sprintf("%s%02d%s", country, i+2, account); iban([]byte(n)) == len(n) {
			return n
		}
	}
	t.Fatalf("no check digits fit %s %s", country, account)
	return ""
}

func TestNumbersOfPeople(t *testing.T) {
	visa := complete(t, "453201987654321", luhn)
	amex := complete(t, "37144963512987", luhn)
	long := complete(t, "621234567890123456", luhn)
	aadhaar := complete(t, "49876543219", verhoeff)
	german, malta := madeIBAN(t, "DE", "123456780987654321"), madeIBAN(t, "MT", "MALT011000012345MTLCAST001S")
	for _, c := range []struct {
		text, rule, found string
		sure              Sure
	}{
		{"pay with " + grouped(visa, " ", 4, 4, 4, 4) + " 12/28 123", "card-number", grouped(visa, " ", 4, 4, 4, 4), Likely},
		{"pay with " + grouped(visa, "-", 4, 4, 4, 4) + ".", "card-number", grouped(visa, "-", 4, 4, 4, 4), Likely},
		{grouped(visa, " ", 4, 4, 4, 4) + " 1228", "card-number", grouped(visa, " ", 4, 4, 4, 4), Likely},
		// With three other digits the 19 can pass as one number, too.
		{grouped(visa, " ", 4, 4, 4, 4) + " 124", "card-number", grouped(visa, " ", 4, 4, 4, 4), Likely},
		{"on 2026-12-27 " + grouped(amex, " ", 4, 6, 5), "card-number", grouped(amex, " ", 4, 6, 5), Likely},
		{grouped(long, " ", 4, 4, 4, 4, 3), "card-number", grouped(long, " ", 4, 4, 4, 4, 3), Likely},
		{"card_number = " + visa, "card-number", visa, Likely},
		{"My credit card: " + visa + ", valid until 12/28", "card-number", visa, Likely},
		{"カード番号" + visa, "card-number", visa, Likely},
		{"order " + visa + " has shipped", "card-number", visa, Possible},
		{"Aadhaar no. " + grouped(aadhaar, " ", 4, 4, 4), "identity-number", grouped(aadhaar, " ", 4, 4, 4), Likely},
		{"uidai=" + aadhaar, "identity-number", aadhaar, Likely},
		{"call " + grouped(aadhaar, " ", 4, 4, 4), "identity-number", grouped(aadhaar, " ", 4, 4, 4), Possible},
		{"SSN: 212-34-5679", "identity-number", "212-34-5679", Likely},
		{"part 212-34-5679", "identity-number", "212-34-5679", Possible},
		{"PAN: ABCPE1234F", "identity-number", "ABCPE1234F", Likely},
		{"IBAN " + german, "iban", german, Likely},
		{"to " + grouped(german, " ", 4, 4, 4, 4, 4, 2) + ", please", "iban", grouped(german, " ", 4, 4, 4, 4, 4, 2), Likely},
		{"to " + strings.ToLower(malta), "iban", strings.ToLower(malta), Likely},
	} {
		if got := Search([]byte(c.text), Options{Depth: DefaultDepth}); slicesHave(got, c.rule) {
			t.Errorf("%q: %+v without being asked for", c.text, got)
		}
		got := Search([]byte(c.text), Options{Depth: DefaultDepth, Personal: true})
		if len(got) != 1 || got[0].Rule != c.rule || got[0].Sure != c.sure || c.text[got[0].Start:got[0].End] != c.found {
			t.Errorf("%q: %+v, want %s %s %q", c.text, got, c.sure, c.rule, c.found)
		}
	}
	for name, value := range map[string]string{"cardNumber": visa, "aadhaar": grouped(aadhaar, " ", 4, 4, 4), "ssn": "212-34-5679"} {
		if got := SearchUnder(name, value, Options{Personal: true}); len(got) != 1 || got[0].Sure != Likely {
			t.Errorf("%s: %+v", name, got)
		}
	}
	h := Hider{}
	h.Look("My credit card is "+visa+".", Options{Personal: true})
	if got, want := h.Hide("My credit card is "+visa+"."), "My credit card is [hidden by claimtag: a payment card number (1)]."; got != want {
		t.Errorf("hidden: %q", got)
	}
}

func slicesHave(finds []Find, rule string) bool {
	for _, f := range finds {
		if f.Rule == rule {
			return true
		}
	}
	return false
}

func TestOtherNumbersAreNotOfPeople(t *testing.T) {
	visa := complete(t, "453201987654321", luhn)
	four := grouped(visa, " ", 4, 4, 4, 4)
	for _, text := range []string{
		"card 4242 4242 4242 4242, or 4111-1111-1111-1111 or 378282246310005", // the numbers for trying things
		"card 4000 0000 0000 3220",
		"card " + visa[:15] + string('0'+(visa[15]-'0'+1)%10), // a wrong check digit
		"card 0." + visa,
		"https://example.com/card/" + visa,
		"card" + visa,
		"card " + visa + "a",
		four + " " + four,
		"2026-12-27 10:15:00", "+91 98765 43210", "10.0.12.255", "1700000000000",
		"IBAN DE89 3704 0044 0532 0130 00", "IBAN DE12 3456 7809 8765 4321 00", "DE1234", "AB12CD34EF56",
		"SSN: 000-12-3456, 123-45-6789, 666-12-3456, 912-12-3456",
		"the panel ABCPE1234F", "SPAN: ABCPE1234F",
		"aadhaar 1234 5678 9012", "aadhaar 2222 2222 2222",
	} {
		if got := Search([]byte(text), Options{Depth: DefaultDepth, Personal: true, Is: Message}); len(got) != 0 {
			t.Errorf("%q: %+v", text, got)
		}
	}
}

// Every wrong digit and nearly every swap of two neighbours is noticed: that
// is what check digits are for.
func TestCheckDigits(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for range 200 {
		n := fmt.Sprintf("%011d", rng.Int64N(1e11))
		for name, check := range map[string]func(string) bool{"luhn": luhn, "verhoeff": verhoeff} {
			whole := []byte(complete(t, n, check))
			for i := range whole {
				was := whole[i]
				for d := byte('0'); d <= '9'; d++ {
					if whole[i] = d; d != was && check(string(whole)) {
						t.Fatalf("%s: %s passes with %c at %d", name, whole, d, i)
					}
				}
				whole[i] = was
			}
		}
	}
	// An example that the literature gives for Verhoeff's method.
	if !verhoeff("2363") || verhoeff("2364") || !luhn("79927398713") || luhn("79927398710") {
		t.Error("a well-known example is judged wrongly")
	}
}
