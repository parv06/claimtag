package secmem

import "testing"

func TestBufHoldsAndWipes(t *testing.T) {
	b, err := From([]byte("FAKE-secret-bytes"))
	if err != nil {
		t.Fatal(err)
	}
	if string(b.Bytes()) != "FAKE-secret-bytes" {
		t.Fatal("content changed")
	}
	view := b.Bytes()
	Wipe(view)
	for _, c := range b.Bytes() {
		if c != 0 {
			t.Fatal("Wipe left data behind")
		}
	}
	b.Free()
	b.Free() // a second Free must be harmless
	if b.Bytes() != nil {
		t.Fatal("a freed buffer still gives bytes")
	}
	var nilBuf *Buf
	nilBuf.Free()
}

func TestZeroLength(t *testing.T) {
	b, err := New(0)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Free()
	if len(b.Bytes()) != 0 {
		t.Fatal("want an empty buffer")
	}
}
