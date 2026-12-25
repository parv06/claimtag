package ipc

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	if err := Write(&buf, &Request{Op: OpAdd, Name: "X", Value: []byte("FAKE-value-123")}); err != nil {
		t.Fatal(err)
	}
	var got Request
	if err := Read(&buf, &got); err != nil {
		t.Fatal(err)
	}
	if got.Op != OpAdd || got.Name != "X" || string(got.Value) != "FAKE-value-123" {
		t.Fatalf("got %+v", got)
	}
}

func TestOversizedAndBrokenFramesAreRefused(t *testing.T) {
	var head [4]byte
	binary.BigEndian.PutUint32(head[:], MaxFrame+1)
	var req Request
	if err := Read(bytes.NewReader(head[:]), &req); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Errorf("oversized frame: %v", err)
	}
	binary.BigEndian.PutUint32(head[:], 100)
	if err := Read(bytes.NewReader(append(head[:], []byte("short")...)), &req); err == nil {
		t.Error("a truncated frame was accepted")
	}
	binary.BigEndian.PutUint32(head[:], 5)
	if err := Read(bytes.NewReader(append(head[:], []byte("{nope")...)), &req); err == nil {
		t.Error("a frame that is not JSON was accepted")
	}
}
