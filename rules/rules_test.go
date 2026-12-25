package rules

import (
	"strings"
	"testing"
)

func TestEveryFormatMatchesItsExample(t *testing.T) {
	if len(Formats()) == 0 {
		t.Fatal("no formats loaded")
	}
	for _, f := range Formats() {
		if !strings.Contains(f.Example, "FAKE") && f.ID != "jwt" && f.ID != "private-key" {
			t.Errorf("%s: the example does not say FAKE", f.ID)
		}
		got := Detect([]byte("first line\nkey = " + f.Example + "\nlast line"))
		if len(got) != 1 || got[0].ID != f.ID || got[0].Line != 2 {
			t.Errorf("%s: findings %+v", f.ID, got)
		}
	}
}

func TestOrdinaryTextGivesNoFinding(t *testing.T) {
	text := `package main // sk_test_ is a prefix, ghp_ too; AKIA alone is nothing
func main() { fmt.Println("hello", 0xdeadbeef, "ctag_aaaaaaaaaaaaaaaaaaaaaaaaaa") }
commit 4f2a9c0d1e8b7a6f5c4d3e2b1a0f9e8d7c6b5a49 sha256:9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08
`
	if got := Detect([]byte(text)); len(got) != 0 {
		t.Fatalf("findings in ordinary text: %+v", got)
	}
}

func TestPublicPrefixLen(t *testing.T) {
	if n := PublicPrefixLen([]byte("sk_" + "test_FAKEEXAMPLE")); n != 8 {
		t.Errorf("sk_test_: %d", n)
	}
	if n := PublicPrefixLen([]byte("sk-ant-FAKEEXAMPLE")); n != 7 {
		t.Errorf("the longest prefix must win: %d", n)
	}
	if n := PublicPrefixLen([]byte("FAKE-password")); n != 0 {
		t.Errorf("no prefix: %d", n)
	}
}
