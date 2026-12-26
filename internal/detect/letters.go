package detect

// pairs says how often one letter follows another in words, as a letter from
// a (never) to z (all the time): 26 rows, one for each first letter. It was
// worked out from the comments in Go's standard library with
//
//	go run ./internal/detect/measure -pairs "$(go env GOROOT)/src"
//
// The words are English. Words of other languages with the same alphabet get
// by as well: of made-up rows of 20 such letters, 1 in 100 is taken for
// random.
const pairs = "" +
	"hrutgmqfrcnwrvdscvtxoojjog" + // a
	"vppnvnkgvogyljuobtuqvljdpe" + // b
	"wkrlvklvsausljxnispvrlhdma" + // c
	"tostyqomwlirqosrisuqsnommg" + // d
	"smuwqqpkoghsrvmrmwwtmonrif" + // e
	"ukqrvwlmyafumlvoctsstgkdqd" + // f
	"tosqxprrvgirqturiuuqsmnhji" + // g
	"xkooynkiwcgormvoetrsrhkenc" + // h
	"roussrrbdcistzvpeqtvcramaq" + // i
	"xjkryogfraihpkwobkvpxelbaa" + // j
	"toqqzpqlwekqpsorkpwqplnhof" + // k
	"vlorxnmjxbjvlkvodnsrqnkcve" + // l
	"xrnoyljjwanosluwhlsnshheha" + // m
	"umuuuqxktgoonosohnvwopkekg" + // n
	"pptslopfofnsuyqsawsstrrjfc" + // o
	"wjonwlmptbkulivtcxsusijdkb" + // p
	"lirpkkiipbcrnijmdpsozghcal" + // q
	"vmqqzoojvdoorpuoerusqnldqe" + // r
	"sntpwposvgnqqnrtkqvxtlohpi" + // s
	"vlqoyomsxdgqoltqevurqjljqh" + // t
	"sstosqpdsaautxnsavvvhdelaj" + // u
	"xkolznkhwadloksnemqlijhjfd" + // v
	"xkopwmluwbhqntvpdvtnjgmfib" + // w
	"uoupwqmovefnpnnyfoqxnrkqmd" + // x
	"sqtrsqpouijrutqwjswspnqjjn" + // y
	"vknqziimvabqklsocnokkgibmr" // z

// jumbled says whether the letters of v follow each other as they do in no
// word. Digits and signs between them are passed over, and capitals count as
// small letters. In 100 random rows of 20 letters it sees about 95.
func jumbled(v string) bool {
	sum, n := 0, 0
	for i := 1; i < len(v); i++ {
		a, b := v[i-1]|0x20, v[i]|0x20
		if a >= 'a' && a <= 'z' && b >= 'a' && b <= 'z' {
			sum += int(pairs[int(a-'a')*26+int(b-'a')] - 'a')
			n++
		}
	}
	return n >= 10 && sum < 16*n
}
