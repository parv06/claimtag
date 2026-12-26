// Command measure counts what package detect finds in folders of ordinary
// source code. In code that other people published, nearly every find is a
// false alarm or a key made for a test, so the counts say how often the
// detector would disturb somebody.
//
//	go run ./internal/detect/measure DIR...          counts by rule
//	go run ./internal/detect/measure -show 40 DIR... and some of the places
//	go run ./internal/detect/measure -message -ext .md DIR...  as if each file were pasted into a chat
//	go run ./internal/detect/measure -packed DIR...  what is not text: programs, archives and the files in them
//	go run ./internal/detect/measure -pairs DIR      the table in letters.go
//
// It prints places and the first characters of a find, never the whole.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"hash/fnv"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"claimtag/internal/archive"
	"claimtag/internal/detect"
)

type hit struct {
	path, text string
	f          detect.Find
}

func main() {
	show := flag.Int("show", 0, "print this many places for each rule and grade")
	least := flag.String("least", "possible", "possible, likely or certain: the lowest grade that is counted")
	ext := flag.String("ext", "", "only files with this ending, such as .md")
	depth := flag.Int("depth", detect.DefaultDepth, "how many encodings inside each other are opened")
	rule := flag.String("rule", "", "with -show: only this rule")
	message := flag.Bool("message", false, "judge every text file as if it were a message: without its name")
	personal := flag.Bool("personal", false, "look for the numbers of people, too")
	packed := flag.Bool("packed", false, "search what is not text, and the files in archives, in place of text files")
	pairs := flag.Bool("pairs", false, "work out the table of letter pairs from the comments of Go files below DIR")
	flag.Parse()
	if *pairs {
		printPairs(flag.Arg(0))
		return
	}
	lowest := map[string]detect.Sure{"possible": detect.Possible, "likely": detect.Likely, "certain": detect.Certain}[*least]

	files := make(chan string, 1024)
	var mu sync.Mutex
	var hits []hit
	var n int
	var size int64
	seen := map[uint64]bool{} // the same file under two versions of a module counts once
	var spent time.Duration
	var wg sync.WaitGroup
	notText := func(data []byte) bool { return bytes.IndexByte(data[:min(len(data), 8000)], 0) >= 0 }
	one := func(path string, data []byte) {
		h := fnv.New64a()
		h.Write(data)
		mu.Lock()
		had := seen[h.Sum64()]
		seen[h.Sum64()] = true
		mu.Unlock()
		if had || len(data) == 0 {
			return
		}
		start := time.Now()
		opt := detect.Options{Name: path, Depth: *depth, Is: detect.Whole, Personal: *personal}
		if *message {
			opt.Name, opt.Is = "", detect.Message
		}
		var finds []detect.Find
		if notText(data) {
			finds = detect.SearchBinary(data, opt)
		} else {
			finds = detect.Search(data, opt)
		}
		took := time.Since(start)
		mu.Lock()
		defer mu.Unlock()
		n++
		size += int64(len(data))
		spent += took
		for _, f := range finds {
			if f.Sure >= lowest {
				hits = append(hits, hit{path, string(data[f.Start:f.End]), f})
			}
		}
	}
	for range runtime.NumCPU() {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for path := range files {
				data, err := os.ReadFile(path)
				switch {
				case err != nil:
				case *packed && archive.Is(data):
					archive.Walk(bytes.NewReader(data), int64(len(data)), path, archive.Default, func(path string, r io.Reader) error {
						data, err := io.ReadAll(r)
						one(path, data)
						return err
					})
				case notText(data) == *packed:
					one(path, data)
				}
			}
		}()
	}
	for _, dir := range flag.Args() {
		filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
			if err != nil || !e.Type().IsRegular() {
				return nil
			}
			if info, err := e.Info(); err != nil || info.Size() > 2<<20 && !*packed || info.Size() > 16<<20 {
				return nil
			}
			if *ext == "" || strings.HasSuffix(p, *ext) {
				files <- p
			}
			return nil
		})
	}
	close(files)
	wg.Wait()

	mb := float64(size) / (1 << 20)
	fmt.Printf("%d different files, %.0f MiB, %.1f MiB/s on one core\n", n, mb, mb/spent.Seconds())
	count := map[string]int{}
	inFiles := map[string]map[string]bool{}
	for _, h := range hits {
		k := fmt.Sprintf("%-9s %s", h.f.Sure, h.f.Rule)
		count[k]++
		if inFiles[k] == nil {
			inFiles[k] = map[string]bool{}
		}
		inFiles[k][h.path] = true
	}
	var keys []string
	for k := range count {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return count[keys[i]] > count[keys[j]] })
	for _, k := range keys {
		fmt.Printf("%7d in %5d files  %s\n", count[k], len(inFiles[k]), k)
	}
	if *show == 0 {
		return
	}
	sort.Slice(hits, func(i, j int) bool { return hits[i].path < hits[j].path })
	printed := map[string]int{}
	step := map[string]int{}
	for _, h := range hits {
		if *rule != "" && h.f.Rule != *rule {
			continue
		}
		k := fmt.Sprintf("%-9s %s", h.f.Sure, h.f.Rule)
		// Spread over all places, not the first ones alone.
		step[k]++
		if every := count[k] / *show; every > 1 && step[k]%every != 0 || printed[k] >= *show {
			continue
		}
		printed[k]++
		t := h.text
		if len(t) > 14 {
			t = fmt.Sprintf("%s…(%d)", t[:10], len(t))
		}
		p := h.path
		if len(p) > 90 {
			p = "…" + p[len(p)-90:]
		}
		fmt.Printf("%s %q under %q form %q  %s:%d\n", k, t, h.f.Under, h.f.Form, p, h.f.Line)
	}
}
