package guard

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// What appears in a watched folder is reported with its name: a new file,
// a file moved in, a hard link, a new folder. What is only changed is not.
func TestNotices(t *testing.T) {
	root := t.TempDir()
	watched, other := filepath.Join(root, "watched"), filepath.Join(root, "other")
	os.Mkdir(watched, 0o700)
	os.Mkdir(other, 0o700)
	os.WriteFile(filepath.Join(watched, "old"), []byte("x"), 0o600)
	os.WriteFile(filepath.Join(other, "elsewhere"), []byte("x"), 0o600)

	n, err := openNotices()
	if err != nil {
		t.Skipf("inotify is not available here: %v", err)
	}
	defer n.close()
	if err := n.add(watched, Place{watched, "/as/listed"}); err != nil {
		t.Fatal(err)
	}
	if err := n.add(filepath.Join(watched, "old"), Place{}); err == nil {
		t.Error("a file was accepted as a folder to watch")
	}

	os.WriteFile(filepath.Join(watched, "old"), []byte("changed"), 0o600) // no notice
	os.WriteFile(filepath.Join(watched, "made"), []byte("x"), 0o600)
	os.Rename(filepath.Join(other, "elsewhere"), filepath.Join(watched, "moved-in"))
	os.Link(filepath.Join(watched, "old"), filepath.Join(watched, "linked"))
	os.Mkdir(filepath.Join(watched, "folder"), 0o700)
	os.WriteFile(filepath.Join(other, "not-watched"), []byte("x"), 0o600)

	var got []string
	buf := make([]byte, 4096)
	deadline := time.Now().Add(5 * time.Second)
	for len(got) < 4 && time.Now().Before(deadline) {
		evs, err := n.read(buf)
		if err != nil {
			t.Fatal(err)
		}
		for _, ev := range evs {
			p, ok := n.place(ev.wd)
			if !ok || p.As != "/as/listed" {
				t.Errorf("a notice for an unknown folder: %+v", ev)
			}
			kind := "file "
			if ev.dir {
				kind = "folder "
			}
			got = append(got, kind+ev.name)
		}
	}
	sort.Strings(got)
	if want := "file linked, file made, file moved-in, folder folder"; strings.Join(got, ", ") != want {
		t.Errorf("noticed:\n got  %s\n want %s", strings.Join(got, ", "), want)
	}

	// A closed watch ends the wait of whoever reads.
	done := make(chan error, 1)
	go func() { _, err := n.read(buf); done <- err }()
	time.Sleep(50 * time.Millisecond)
	n.close()
	select {
	case err := <-done:
		if err == nil {
			t.Error("reading a closed watch gave no error")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("closing did not end the read")
	}
	if err := n.add(watched, Place{}); err == nil {
		t.Error("a closed watch took a folder")
	}
}

func TestNoticesParse(t *testing.T) {
	n := &notices{by: map[int32]Place{3: {"/a", "/a"}}}
	rec := func(wd int32, mask uint32, name string) []byte {
		pad := (len(name)/16 + 1) * 16
		b := make([]byte, noticeLen+pad)
		b[0], b[4], b[5], b[6], b[7] = byte(wd), byte(mask), byte(mask>>8), byte(mask>>16), byte(mask>>24)
		b[12] = byte(pad)
		copy(b[noticeLen:], name)
		return b
	}
	const create, isDir, overflow, ignored = 0x100, 0x40000000, 0x4000, 0x8000
	var stream []byte
	stream = append(stream, rec(3, create, "new-file")...)
	stream = append(stream, rec(3, create|isDir, "new folder with a long name")...)
	stream = append(stream, rec(-1, overflow, "")...)
	stream = append(stream, rec(3, ignored, "")...)
	stream = append(stream, 1, 2, 3) // cut off: not read as a notice
	got := n.parse(stream)
	if len(got) != 3 || got[0].name != "new-file" || got[0].dir || got[1].name != "new folder with a long name" || !got[1].dir || !got[2].lost {
		t.Errorf("parsed: %+v", got)
	}
	if _, ok := n.place(3); ok {
		t.Error("a folder that is gone is still known")
	}
	// A length that points past the end.
	lies := rec(3, create, "x")
	lies[12], lies[13] = 0xff, 0xff
	if got := n.parse(lies); len(got) != 0 {
		t.Errorf("a notice with a wrong length was read: %+v", got)
	}
}
