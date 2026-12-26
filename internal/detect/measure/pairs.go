package main

import (
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// printPairs works out the table in internal/detect/letters.go: how often one
// letter follows another in the words of the comments of the Go files below
// dir. A word counts once for each time it is met, up to 50 times, so that no
// single word decides.
func printPairs(dir string) {
	comment, word, part := regexp.MustCompile(`//(.*)`), regexp.MustCompile(`[A-Za-z]{3,}`), regexp.MustCompile(`[A-Z]?[a-z]{2,}`)
	count := map[string]int{}
	filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(p, ".go") {
			return nil
		}
		data, _ := os.ReadFile(p)
		for _, m := range comment.FindAllSubmatch(data, -1) {
			for _, w := range word.FindAll(m[1], -1) {
				for _, x := range part.FindAll(w, -1) { // aNameLikeThis is three words and one letter
					if len(x) >= 3 {
						count[strings.ToLower(string(x))]++
					}
				}
			}
		}
		return nil
	})
	var pair [26][26]float64
	var first, last [26]float64
	var all, words float64
	for a := range pair {
		for b := range pair[a] {
			pair[a][b] = 0.3 // no pair is impossible
			all += 0.3
		}
	}
	for w, n := range count {
		if n < 3 {
			continue // a slip of the pen
		}
		c := float64(min(n, 50))
		for i := 1; i < len(w); i++ {
			pair[w[i-1]-'a'][w[i]-'a'] += c
			all += c
		}
		first[w[0]-'a'] += c
		last[w[len(w)-1]-'a'] += c
		words += c
	}
	for a := range pair {
		sum := 0.0
		for b := range pair[a] {
			// Where one word ends and the next begins, any two can meet.
			pair[a][b] += 0.15 * all * last[a] / words * first[b] / words
			sum += pair[a][b]
		}
		row := make([]byte, 26)
		for b := range pair[a] {
			q := math.Round((math.Log2(pair[a][b]/sum*26) + 7) * 2.5)
			row[b] = 'a' + byte(max(0, min(25, q)))
		}
		fmt.Printf("\t\"%s\" + // %c\n", row, 'a'+a)
	}
}
