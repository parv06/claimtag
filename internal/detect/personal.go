package detect

import (
	"bytes"
	"regexp"
	"strings"
)

// The rules of this file are for numbers that belong to a person and not to a
// program: payment cards, bank accounts, identity numbers. They are looked for
// only when Options.Personal asks for it. Most of these numbers carry a check
// digit, which tells them from any other number.

// numbers looks for them all.
func (s *search) numbers() {
	t := s.text
	for i := 0; i < len(t); i++ {
		c := t[i]
		if i > 0 && inNumber(t[i-1]) {
			continue
		}
		switch {
		case digit(c):
			i = s.digits(i) - 1
		case letter(c) && i+3 < len(t) && letter(t[i+1]) && digit(t[i+2]) && digit(t[i+3]):
			if end := iban(t[i:]); end > 0 {
				s.add("iban", "a bank account number (IBAN)", "", Likely, i, i+end)
				i += end - 1
			}
		}
	}
	for _, m := range panForm.FindAllIndex(t, maxFinds) {
		if panWords.Match(before(t, m[0])) {
			s.add("identity-number", "an identity number (PAN)", "", Likely, m[0], m[1])
		}
	}
}

// inNumber says whether a number that follows this character is only a part of
// something: of a word, a fraction, a path.
func inNumber(c byte) bool {
	return digit(c) || letter(c) || c == '_' || c == '.' || c == '/' || c == '+'
}

func digit(c byte) bool  { return c >= '0' && c <= '9' }
func letter(c byte) bool { return c|0x20 >= 'a' && c|0x20 <= 'z' }

// group is a row of digits between two separators.
type group struct{ start, end int }

func (g group) len() int { return g.end - g.start }

// digits looks at the number that begins at i, with all its groups, and
// returns where it ends.
func (s *search) digits(i int) int {
	t := s.text
	var in []group
	end := i
	for sep := byte(0); ; {
		from := end
		for end < len(t) && digit(t[end]) {
			end++
		}
		in = append(in, group{from, end})
		if end+1 >= len(t) || t[end] != ' ' && t[end] != '-' || !digit(t[end+1]) || sep != 0 && t[end] != sep || len(in) == 64 {
			break
		}
		sep = t[end]
		end++
	}
	if end < len(t) && (letter(t[end]) || t[end] == '_' || t[end] == '.' && end+1 < len(t) && digit(t[end+1])) {
		return end
	}
	for g := 0; g < len(in); g++ {
		n := s.card(in, g)
		if n == 0 {
			n = s.identity(in, g)
		}
		if n > 0 {
			g += n - 1
		}
	}
	return end
}

// cardForms are the groups in which cards show their number.
var cardForms = [][]int{{4, 4, 4, 4, 3}, {4, 4, 4, 4}, {4, 6, 5}, {4, 6, 4}}

// card looks for the number of a payment card from group g on, and returns of
// how many groups it is made.
func (s *search) card(in []group, g int) int {
	if s.cardIn(in[g:g+1], Possible) {
		return 1
	}
	// Six groups of four in a row are a list of numbers. A fifth can be the
	// month and the year.
	from, to := g, g
	for from > 0 && in[from-1].len() == 4 {
		from--
	}
	for to < len(in) && in[to].len() == 4 {
		to++
	}
	if to-from > 5 {
		return 0
	}
	for _, form := range cardForms {
		if fits(in[g:], form) && s.cardIn(in[g:g+len(form)], Likely) {
			return len(form)
		}
	}
	return 0
}

// cardIn says whether these groups make a card number, and adds it. A row of
// digits without spaces is as often the number of something else, unless a
// word before it says what it is.
func (s *search) cardIn(in []group, sure Sure) bool {
	start, end := in[0].start, in[len(in)-1].end
	number := onlyDigits(s.text[start:end])
	if !issued(number) || !luhn(number) || forTests(number) {
		return false
	}
	if cardWords.Match(before(s.text, start)) || s.is != Piece && len(bytes.TrimSpace(s.text)) == end-start {
		sure = Likely
	}
	s.add("card-number", "a payment card number", "", sure, start, end)
	return true
}

func fits(in []group, form []int) bool {
	if len(in) < len(form) {
		return false
	}
	for i, n := range form {
		if in[i].len() != n {
			return false
		}
	}
	return true
}

// identity looks for a number that a state gives to a person. Without a word
// that says so beside it, it is only counted as possible.
func (s *search) identity(in []group, g int) int {
	name, words, n := "", aadhaarWords, 0
	switch {
	case in[g].len() == 12:
		n = 1
	case fits(in[g:], []int{4, 4, 4}):
		n = 3
	case fits(in[g:], []int{3, 2, 4}) && s.text[in[g].end] == '-':
		name, words, n = "an identity number (US Social Security)", ssnWords, 3
	default:
		return 0
	}
	// A group more on either side: another kind of number.
	if n == 3 && (g > 0 || g+n < len(in)) {
		return 0
	}
	start, end := in[g].start, in[g+n-1].end
	number := onlyDigits(s.text[start:end])
	if name == "" {
		if name = "an identity number (Aadhaar)"; number[0] < '2' || !verhoeff(number) || differentDigits(number) < 4 {
			return 0
		}
	} else if a := number[:3]; a == "000" || a == "666" || a[0] == '9' || number[3:5] == "00" || number[5:] == "0000" || number == "123456789" {
		return 0
	}
	sure := Possible
	if words.Match(before(s.text, start)) {
		sure = Likely
	} else if n == 1 {
		return 0
	}
	s.add("identity-number", name, "", sure, start, end)
	return n
}

var (
	cardWords    = regexp.MustCompile(`(?i)card|credit|debit|visa|maestro|amex|american express|rupay|unionpay|\bcc(?:n|num|\b)|\bpan\b|\bpan_|карт|\bkart|\bcart[ae]|cartão|tarjeta|\bkaart|カード|卡|카드|कार्ड`)
	aadhaarWords = regexp.MustCompile(`(?i)aadh?aar|adhar|uidai|आधार`)
	ssnWords     = regexp.MustCompile(`(?i)\bssn|social.?security`)
	panWords     = regexp.MustCompile(`(?i)\bpan\b|\bpan_|permanent account|income.?tax`)
	panForm      = regexp.MustCompile(`\b[A-Z]{3}[ABCFGHJLPT][A-Z][0-9]{4}[A-Z]\b`)
)

// before returns what stands before a place on its line, as far as it says
// something about it.
func before(t []byte, at int) []byte {
	from := max(0, at-60)
	return t[from+bytes.LastIndexByte(t[from:at], '\n')+1 : at]
}

// ofPerson says whether the name a value stands under says what the number in
// it is.
func ofPerson(f Find, name string) bool {
	switch f.Rule {
	case "card-number":
		return cardWords.MatchString(name)
	case "identity-number":
		return aadhaarWords.MatchString(name) && strings.Contains(f.Name, "Aadhaar") || ssnWords.MatchString(name) && strings.Contains(f.Name, "Social")
	}
	return false
}

func onlyDigits(t []byte) string {
	out := make([]byte, 0, len(t))
	for _, c := range t {
		if digit(c) {
			out = append(out, c)
		}
	}
	return string(out)
}

// issued says whether numbers that begin like this one, and are as long, are
// given out for cards.
func issued(n string) bool {
	if len(n) < 13 || len(n) > 19 {
		return false
	}
	in := func(digits int, from, to string) bool { return n[:digits] >= from && n[:digits] <= to }
	switch l := len(n); {
	case in(1, "4", "4"): // Visa
		return l == 13 || l == 16 || l == 19
	case in(2, "51", "55"), in(4, "2221", "2720"): // Mastercard
		return l == 16
	case in(2, "34", "34"), in(2, "37", "37"): // American Express
		return l == 15
	case in(3, "300", "305"), in(2, "36", "36"), in(2, "38", "39"): // Diners Club
		return l == 14 || l == 16
	case in(4, "3528", "3589"), // JCB
		in(4, "6011", "6011"), in(3, "644", "649"), in(2, "65", "65"), // Discover
		in(2, "60", "60"), in(2, "81", "82"), in(3, "508", "508"), // RuPay
		in(2, "62", "62"),                                       // UnionPay
		in(4, "2200", "2204"),                                   // Mir
		in(4, "9792", "9792"),                                   // Troy
		in(2, "50", "50"), in(2, "56", "58"), in(2, "67", "67"): // Maestro
		return l >= 16
	}
	return false
}

// luhn says whether the last digit is the check digit of the others.
func luhn(n string) bool {
	sum := 0
	for i := range n {
		d := int(n[len(n)-1-i] - '0')
		if i%2 == 1 {
			if d *= 2; d > 9 {
				d -= 9
			}
		}
		sum += d
	}
	return sum%10 == 0
}

// forTests says whether a card number is one that the payment services give
// out for trying things. They have few digits that differ, long rows of
// zeros, or are in the list.
func forTests(n string) bool {
	return differentDigits(n) < 4 || strings.Contains(n, "000000") || testCards[n]
}

func differentDigits(n string) int {
	seen, count := [10]bool{}, 0
	for i := range n {
		if d := n[i] - '0'; !seen[d] {
			seen[d] = true
			count++
		}
	}
	return count
}

var testCards = map[string]bool{
	"4012888888881881": true, "4000056655665556": true, "4917610000000000": true, "4462030000000000": true,
	"5200828282828210": true, "5105105105105100": true, "2223003122003222": true, "5425233430109903": true,
	"5555341244441115": true, "2222405343248877": true, "378282246310005": true, "371449635398431": true,
	"378734493671000": true, "6011111111111117": true, "6011000990139424": true, "6011981111111113": true,
	"30569309025904": true, "38520000023237": true, "3056930009020004": true, "36227206271667": true,
	"3530111333300000": true, "3566002020360505": true, "6205500000000000004": true, "4539578763621486": true,
	"4532015112830366": true, "4916338506082832": true, "4556737586899855": true, "4929939187355598": true,
}

// verhoeff says the same for the check digit of an Aadhaar number, which is
// worked out by the method of J. Verhoeff.
func verhoeff(n string) bool {
	c := 0
	for i := range n {
		d := int(n[len(n)-1-i] - '0')
		for range i % 8 {
			d = int("1576283094"[d] - '0')
		}
		c = verhoeffTable(c, d)
	}
	return c == 0
}

// verhoeffTable multiplies two elements of the group of the turns and flips of
// a regular pentagon: 0 to 4 are the turns, 5 to 9 the flips.
func verhoeffTable(a, b int) int {
	switch {
	case a < 5 && b < 5:
		return (a + b) % 5
	case a < 5:
		return (a+b)%5 + 5
	case b < 5:
		return (a-b)%5 + 5
	}
	return (a - b + 5) % 5
}

// ibanSizes is how long the account number of each country is, from the
// registry that SWIFT keeps.
var ibanSizes = map[string]int{
	"AD": 24, "AE": 23, "AL": 28, "AT": 20, "AZ": 28, "BA": 20, "BE": 16, "BG": 22, "BH": 22, "BI": 27, "BR": 29, "BY": 28,
	"CH": 21, "CR": 22, "CY": 28, "CZ": 24, "DE": 22, "DJ": 27, "DK": 18, "DO": 28, "EE": 20, "EG": 29, "ES": 24, "FI": 18,
	"FK": 18, "FO": 18, "FR": 27, "GB": 22, "GE": 22, "GI": 23, "GL": 18, "GR": 27, "GT": 28, "HN": 28, "HR": 21, "HU": 28,
	"IE": 22, "IL": 23, "IQ": 23, "IS": 26, "IT": 27, "JO": 30, "KW": 30, "KZ": 20, "LB": 28, "LC": 32, "LI": 21, "LT": 20,
	"LU": 20, "LV": 21, "LY": 25, "MC": 27, "MD": 24, "ME": 22, "MK": 19, "MN": 20, "MR": 27, "MT": 31, "MU": 30, "NI": 28,
	"NL": 18, "NO": 15, "OM": 23, "PK": 24, "PL": 28, "PS": 29, "PT": 25, "QA": 29, "RO": 24, "RS": 22, "RU": 33, "SA": 24,
	"SC": 31, "SD": 18, "SE": 24, "SI": 19, "SK": 24, "SM": 27, "SO": 23, "ST": 25, "SV": 28, "TL": 23, "TN": 24, "TR": 26,
	"UA": 29, "VA": 22, "VG": 24, "XK": 20, "YE": 30,
}

// iban returns how long the account number at the beginning of t is, with the
// spaces in it, or 0 when there is none. The check digits leave one text in a
// hundred.
func iban(t []byte) int {
	size := ibanSizes[strings.ToUpper(string(t[:2]))]
	if size == 0 {
		return 0
	}
	var number []byte
	end := 0
	for end < len(t) && len(number) < size {
		c := t[end]
		if c == ' ' && len(number)%4 == 0 && len(number) > 0 && t[end-1] != ' ' {
			end++
			continue
		}
		if !digit(c) && !letter(c) {
			return 0
		}
		if letter(c) {
			c &^= 0x20
		}
		number = append(number, c)
		end++
	}
	if len(number) < size || end < len(t) && (digit(t[end]) || letter(t[end]) || t[end] == '_') || exampleIBANs[string(number)] {
		return 0
	}
	// The first four characters go to the end, letters are 10 to 35, and the
	// number that this makes leaves 1 when it is divided by 97.
	rest := 0
	for i := range number {
		if c := number[(i+4)%size]; digit(c) {
			rest = (rest*10 + int(c-'0')) % 97
		} else {
			rest = (rest*100 + int(c-'A') + 10) % 97
		}
	}
	if rest != 1 {
		return 0
	}
	return end
}

// exampleIBANs stand in the documents of banks and programs.
var exampleIBANs = map[string]bool{
	"DE89370400440532013000": true, "GB82WEST12345698765432": true, "GB29NWBK60161331926819": true, "GB33BUKB20201555555555": true,
	"FR1420041010050500013M02606": true, "FR7630006000011234567890189": true, "ES9121000418450200051332": true,
	"NL91ABNA0417164300": true, "CH9300762011623852957": true, "AT611904300234573201": true, "BE68539007547034": true,
	"IT60X0542811101000000123456": true, "PL61109010140000071219812874": true, "SE4550000000058398257466": true,
}
