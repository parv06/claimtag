package vault

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"claimtag/internal/keyseal"
	"claimtag/internal/leakscan"
	"claimtag/internal/mask"
)

// All values in this file are made up.
const (
	pass    = "correct horse battery FAKE"
	secretA = "sk_" + "test_FAKEvaultTESTaaaa1111bbbb2222cccc33"
	secretB = "FAKE-demo$/+@pass!#%&=?word/x+Z"
)

func sealer(p string) keyseal.Sealer { return keyseal.NewPassphrase([]byte(p)) }

func newVault(t *testing.T) (*Vault, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "vault.json")
	v, err := Create(path, sealer(pass))
	if err != nil {
		t.Fatal(err)
	}
	return v, path
}

func reopen(t *testing.T, path string) *Vault {
	t.Helper()
	v, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func value(t *testing.T, v *Vault, name string) string {
	t.Helper()
	var got string
	if err := v.WithValue(name, func(_ Meta, b []byte) error { got = string(b); return nil }); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestAddReloadUnlockReveal(t *testing.T) {
	v, path := newVault(t)
	a, err := v.Add("STRIPE_KEY", []byte(secretA), -1)
	if err != nil {
		t.Fatal(err)
	}
	if !mask.IsStandard(a.Mask) || a.ShapeMask != "" {
		t.Fatalf("unexpected masks: %+v", a)
	}
	b, err := v.Add("DB_PASSWORD", []byte(secretB), -1)
	if err != nil {
		t.Fatal(err)
	}
	if a.Mask == b.Mask || a.ID == b.ID {
		t.Fatal("two secrets share a mask or an id")
	}

	w := reopen(t, path)
	if !w.Locked() {
		t.Fatal("a loaded vault must start locked")
	}
	if len(w.List()) != 2 {
		t.Fatal("list must work while locked")
	}
	if err := w.WithValue("STRIPE_KEY", func(Meta, []byte) error { return nil }); !errors.Is(err, ErrLocked) {
		t.Fatalf("value while locked: %v", err)
	}
	if err := w.Unlock(sealer("wrong passphrase")); !errors.Is(err, keyseal.ErrWrongKey) {
		t.Fatalf("wrong passphrase: %v", err)
	}
	if err := w.Unlock(sealer(pass)); err != nil {
		t.Fatal(err)
	}
	if value(t, w, "STRIPE_KEY") != secretA || value(t, w, "DB_PASSWORD") != secretB {
		t.Fatal("a value changed in the round trip")
	}
	if m, ok := w.ByMask(a.Mask); !ok || m.Name != "STRIPE_KEY" {
		t.Fatal("ByMask did not find the secret")
	}
	w.Lock()
	if err := w.WithValue("STRIPE_KEY", func(Meta, []byte) error { return nil }); !errors.Is(err, ErrLocked) {
		t.Fatalf("value after Lock: %v", err)
	}
}

func TestFileHoldsNoOriginal(t *testing.T) {
	v, path := newVault(t)
	if _, err := v.Add("STRIPE_KEY", []byte(secretA), 8); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Add("DB_PASSWORD", []byte(secretB), -1); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{secretA, secretB, pass} {
		if found := leakscan.Find(raw, []byte(s)); len(found) != 0 {
			t.Errorf("the vault file contains a secret in clear, as %v", found)
		}
	}
	// Windows has no mode bits. There the access list of the vault's folder
	// does this job; internal/paths creates and tests it.
	info, _ := os.Stat(path)
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Errorf("vault file mode is %o, want 600", info.Mode().Perm())
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Errorf("%d files next to the vault, want only the vault: no backup, no temporary file", len(entries))
	}
}

func TestSameShapeMask(t *testing.T) {
	v, _ := newVault(t)
	m, err := v.Add("STRIPE_KEY", []byte(secretA), 8)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.ShapeMask) != len(secretA) || !strings.HasPrefix(m.ShapeMask, "sk_test_") || m.ShapeMask == secretA {
		t.Fatalf("bad same-shape mask")
	}
	if got, ok := v.ByMask(m.ShapeMask); !ok || got.Name != "STRIPE_KEY" {
		t.Fatal("ByMask did not find the same-shape mask")
	}
	if _, err := v.Add("WEAK", []byte("short-FAKE-pw"), 0); !errors.Is(err, mask.ErrShapeTooWeak) {
		t.Fatalf("weak value with same-shape mask: %v", err)
	}
	if len(v.List()) != 1 {
		t.Fatal("a failed add left a record behind")
	}
}

func TestAddRefusals(t *testing.T) {
	v, _ := newVault(t)
	m, err := v.Add("ONE", []byte(secretA), 8)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, value string
		want        error
	}{
		{"ONE", "another-FAKE-value-123456", ErrExists},
		{"TWO", secretA, ErrDuplicate},
		{"TWO", m.Mask, ErrIsMask},
		{"TWO", m.ShapeMask, ErrIsMask},
		{"TWO", "short", ErrBadValue},
		{"2bad", "another-FAKE-value-123456", ErrBadName},
		{"has space", "another-FAKE-value-123456", ErrBadName},
		{"", "another-FAKE-value-123456", ErrBadName},
	}
	for _, c := range cases {
		if _, err := v.Add(c.name, []byte(c.value), -1); !errors.Is(err, c.want) {
			t.Errorf("Add(%q): %v, want %v", c.name, err, c.want)
		}
	}
	if len(v.List()) != 1 {
		t.Fatal("a refused add changed the vault")
	}
}

func TestErrorsNeverContainTheValue(t *testing.T) {
	v, _ := newVault(t)
	v.Add("ONE", []byte(secretA), -1)
	_, err := v.Add("TWO", []byte(secretA), -1)
	if err == nil || strings.Contains(err.Error(), secretA) {
		t.Fatalf("error must exist and must not hold the value: %v", err)
	}
}

func TestRemoveAndBinding(t *testing.T) {
	v, path := newVault(t)
	v.Add("ONE", []byte(secretA), -1)
	v.Add("TWO", []byte(secretB), -1)
	b := &Binding{Alias: "stripe", Scheme: "https", Host: "api.example.invalid", Methods: []string{"GET", "POST"}, PathPrefix: "/v1/", Header: "Authorization", HeaderScheme: "Bearer"}
	if _, err := v.SetBinding("ONE", b); err != nil {
		t.Fatal(err)
	}
	if _, err := v.SetBinding("TWO", b); err == nil {
		t.Fatal("two secrets got the same alias")
	}
	if _, err := v.Remove("TWO"); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Remove("TWO"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second remove: %v", err)
	}
	w := reopen(t, path)
	if err := w.Unlock(sealer(pass)); err != nil {
		t.Fatal(err)
	}
	l := w.List()
	if len(l) != 1 || l[0].Binding == nil || l[0].Binding.Host != "api.example.invalid" {
		t.Fatalf("binding lost: %+v", l)
	}
	if value(t, w, "ONE") != secretA {
		t.Fatal("value changed when the binding was set")
	}
}

func TestCheckAsksForTheSamePassphrase(t *testing.T) {
	v, _ := newVault(t)
	if err := v.Check(sealer(pass)); err != nil {
		t.Fatal(err)
	}
	if err := v.Check(sealer("wrong")); !errors.Is(err, keyseal.ErrWrongKey) {
		t.Fatalf("wrong passphrase: %v", err)
	}
}

// tamper edits the stored file as an attacker with write access would.
func tamper(t *testing.T, path string, f func(*fileData)) {
	t.Helper()
	raw, _ := os.ReadFile(path)
	var d fileData
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	f(&d)
	out, _ := json.Marshal(&d)
	if err := os.WriteFile(path, out, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestTamperingIsDetectedAtUnlock(t *testing.T) {
	edits := map[string]func(*fileData){
		"rename a secret":      func(d *fileData) { d.Records[0].Name = "RENAMED" },
		"change a mask":        func(d *fileData) { d.Records[0].Mask = d.Records[1].Mask },
		"redirect a binding":   func(d *fileData) { d.Records[0].Binding.Host = "evil.example.invalid" },
		"widen a binding":      func(d *fileData) { d.Records[0].Binding.PathPrefix = "/" },
		"add a method":         func(d *fileData) { d.Records[0].Binding.Methods = append(d.Records[0].Binding.Methods, "DELETE") },
		"allow private hosts":  func(d *fileData) { d.Records[0].Binding.AllowPrivate = true },
		"drop a binding":       func(d *fileData) { d.Records[0].Binding = nil },
		"move a binding":       func(d *fileData) { d.Records[1].Binding, d.Records[0].Binding = d.Records[0].Binding, nil },
		"swap two ciphertexts": func(d *fileData) { d.Records[0].CT, d.Records[1].CT = d.Records[1].CT, d.Records[0].CT },
		"swap values and nonce": func(d *fileData) {
			r := d.Records
			r[0].CT, r[1].CT, r[0].Nonce, r[1].Nonce = r[1].CT, r[0].CT, r[1].Nonce, r[0].Nonce
		},
		"flip a ciphertext bit": func(d *fileData) { d.Records[0].CT[3] ^= 1 },
		"delete a record":       func(d *fileData) { d.Records = d.Records[:1] },
		"duplicate a record":    func(d *fileData) { d.Records = append(d.Records, d.Records[0]) },
		"reorder records":       func(d *fileData) { d.Records[0], d.Records[1] = d.Records[1], d.Records[0] },
		"change the vault id":   func(d *fileData) { d.VaultID = strings.Repeat("0", 32) },
		"drop the mac":          func(d *fileData) { d.MAC = nil },
		"change a timestamp":    func(d *fileData) { d.Records[0].Updated = "2000-01-01T00:00:00Z" },
	}
	for name, edit := range edits {
		t.Run(name, func(t *testing.T) {
			v, path := newVault(t)
			v.Add("ONE", []byte(secretA), -1)
			v.Add("TWO", []byte(secretB), -1)
			v.SetBinding("ONE", &Binding{Alias: "one", Scheme: "https", Host: "api.example.invalid", Methods: []string{"GET"}, PathPrefix: "/v1/", Header: "Authorization"})
			before, _ := os.ReadFile(path)
			tamper(t, path, edit)
			after, _ := os.ReadFile(path)
			if bytes.Equal(before, after) {
				t.Fatal("the edit changed nothing")
			}
			w := reopen(t, path)
			if err := w.Unlock(sealer(pass)); err == nil {
				t.Fatal("unlock succeeded on a tampered file")
			}
			if !w.Locked() {
				t.Fatal("the vault stayed unlocked after a failed check")
			}
		})
	}
}

func TestCreateRefusesToOverwrite(t *testing.T) {
	_, path := newVault(t)
	if _, err := Create(path, sealer(pass)); err == nil {
		t.Fatal("Create overwrote an existing vault")
	}
}
