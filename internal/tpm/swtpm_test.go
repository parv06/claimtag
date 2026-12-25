//go:build linux

package tpm

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"claimtag/internal/tpm/tpmtest"
)

// loaded asks the chip how many objects are loaded.
func loaded(t *testing.T, c *Chip) int {
	t.Helper()
	w := &wr{}
	w.u32(1)          // TPM_CAP_HANDLES
	w.u32(0x80000000) // transient objects
	w.u32(32)
	body, err := c.run("TPM2_GetCapability", command(ccGetCapability, nil, nil, w.b))
	if err != nil {
		t.Fatal(err)
	}
	r := &rd{b: body}
	r.u8()
	r.u32()
	return int(r.u32())
}

// These run against swtpm, which is built from the specification's own
// reference code: they say whether this package speaks the chip's language.
func TestAgainstASoftwareChip(t *testing.T) {
	addr := tpmtest.Swtpm(t)
	// swtpm serves one connection at a time, so each is closed before the
	// next is opened. The vault service works the same way: it opens the
	// chip for one piece of work and closes it.
	open := func() *Chip {
		t.Helper()
		c, err := Open(addr)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	chip := open()

	info, err := chip.Info()
	if err != nil {
		t.Fatal(err)
	}
	if info.Family != "2.0" || info.Manufacturer == "" || info.OwnerPassword || !info.StorageEnabled || info.InLockout || info.FailedTries != 0 {
		t.Fatalf("a fresh software chip says: %+v", info)
	}

	secret := []byte("FAKE machine secret, 32 bytes...")
	auth := bytes.Repeat([]byte{0xA5}, 32)
	public, private, err := chip.Seal(secret, auth)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(public, secret) || bytes.Contains(private, secret) || bytes.Contains(private, auth) {
		t.Fatal("the sealed object holds the secret or the authorization in clear")
	}
	if n := loaded(t, chip); n != 0 {
		t.Fatalf("after Seal, %d object(s) are still loaded in the chip", n)
	}

	// On a new connection, as after a restart of the vault service.
	chip.Close()
	chip2 := open()
	got, err := chip2.Unseal(ParentV1, public, private, auth)
	if err != nil || !bytes.Equal(got, secret) {
		t.Fatalf("unseal: %q, %v", got, err)
	}

	// A wrong authorization is refused, and it does not count as a guess:
	// the chip's lock against guessing is never touched.
	for i := 0; i < 40; i++ {
		if _, err := chip2.Unseal(ParentV1, public, private, []byte("a wrong authorization")); !errors.Is(err, ErrAuth) {
			t.Fatalf("a wrong authorization: %v", err)
		}
	}
	if info, err := chip2.Info(); err != nil || info.FailedTries != 0 || info.InLockout {
		t.Errorf("after 40 wrong authorizations the chip says: %+v, %v", info, err)
	}
	if got, err := chip2.Unseal(ParentV1, public, private, auth); err != nil || !bytes.Equal(got, secret) {
		t.Errorf("the right authorization after wrong ones: %v", err)
	}
	if n := loaded(t, chip2); n != 0 {
		t.Errorf("after Unseal, %d object(s) are still loaded in the chip", n)
	}
	chip2.Close()
	chip = open()
	defer chip.Close()

	// Every size of secret and authorization that is allowed, and an
	// authorization that ends in zero bytes.
	for _, c := range []struct{ secret, auth, with []byte }{
		{[]byte{1}, []byte{2}, []byte{2}},
		{bytes.Repeat([]byte{3}, MaxSecret), bytes.Repeat([]byte{4}, MaxAuth), bytes.Repeat([]byte{4}, MaxAuth)},
		{secret, append(bytes.Repeat([]byte{5}, 30), 0, 0), bytes.Repeat([]byte{5}, 30)},
		{secret, bytes.Repeat([]byte{5}, 30), append(bytes.Repeat([]byte{5}, 30), 0, 0)},
	} {
		pub, priv, err := chip.Seal(c.secret, c.auth)
		if err != nil {
			t.Errorf("Seal with %d and %d bytes: %v", len(c.secret), len(c.auth), err)
			continue
		}
		if got, err := chip.Unseal(ParentV1, pub, priv, c.with); err != nil || !bytes.Equal(got, c.secret) {
			t.Errorf("Unseal with %d and %d bytes: %v", len(c.secret), len(c.with), err)
		}
	}

	// The parent is the same key every time: an object that was sealed long
	// ago loads after any number of other objects were made.
	if got, err := chip.Unseal(ParentV1, public, private, auth); err != nil || !bytes.Equal(got, secret) {
		t.Errorf("the first object, later: %v", err)
	}

	// A damaged object, and the parts of two objects mixed.
	bad := append([]byte(nil), private...)
	bad[len(bad)/2] ^= 1
	if _, err := chip.Unseal(ParentV1, public, bad, auth); !errors.Is(err, ErrOtherChip) {
		t.Errorf("a damaged private part: %v", err)
	}
	pub3, priv3, err := chip.Seal([]byte("another secret"), auth)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := chip.Unseal(ParentV1, pub3, private, auth); err == nil {
		t.Errorf("the parts of two objects mixed gave %q", got)
	}
	_ = priv3

	// Another chip does not accept the object.
	other, err := Open(tpmtest.Swtpm(t))
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if _, err := other.Unseal(ParentV1, public, private, auth); !errors.Is(err, ErrOtherChip) {
		t.Errorf("another chip: %v", err)
	}
	if n := loaded(t, other); n != 0 {
		t.Errorf("after a refused Unseal, %d object(s) are still loaded in the other chip", n)
	}

	// A chip whose owner password is set: said so, nothing guessed, and the
	// refusal is not counted as a wrong guess either.
	w := &wr{}
	w.sized([]byte("an owner password"))
	if _, err := other.run("TPM2_HierarchyChangeAuth", command(0x129, []uint32{rhOwner}, [][]byte{nil}, w.b)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := other.Seal(secret, auth); !errors.Is(err, ErrOwnerPassword) {
		t.Errorf("a chip with an owner password: %v", err)
	}
	if info, err := other.Info(); err != nil || !info.OwnerPassword || info.FailedTries != 0 {
		t.Errorf("the chip with an owner password says: %+v, %v", info, err)
	}
	if n := loaded(t, chip) + loaded(t, other); n != 0 {
		t.Errorf("at the end, %d object(s) are still loaded", n)
	}
}

func TestOpenSaysWhatIsWrong(t *testing.T) {
	plain := filepath.Join(t.TempDir(), "a-file")
	if err := os.WriteFile(plain, []byte("not a chip"), 0o600); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{
		"/dev/claimtag-no-such-chip": "does not exist",
		"/dev/null":                  "", // a device, but not a chip: found out at the first command
		plain:                        "is not a device",
		"unix:/nonexistent/socket":   "no such file",
	} {
		c, err := Open(path)
		if want == "" {
			if err != nil {
				t.Errorf("%s: %v", path, err)
				continue
			}
			if _, err := c.Info(); err == nil {
				t.Errorf("%s answered like a chip", path)
			}
			c.Close()
			continue
		}
		if err == nil || !errors.Is(err, ErrNoChip) || !bytes.Contains([]byte(err.Error()), []byte(want)) {
			t.Errorf("%s: %v", path, err)
		}
	}
}

// TestRealChip runs one round trip on a machine's own security chip, when
// CLAIMTAG_TEST_REAL_TPM names its device. It does only what the vault
// service does when everything is right: it never offers a wrong
// authorization, stores nothing in the chip, and stops before the first
// command that makes anything when the chip says it cannot be used.
func TestRealChip(t *testing.T) {
	path := os.Getenv("CLAIMTAG_TEST_REAL_TPM")
	if path == "" {
		t.Skip("set CLAIMTAG_TEST_REAL_TPM=/dev/tpmrm0 to run one round trip on this machine's own chip")
	}
	chip, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	before, err := chip.Info()
	if err != nil {
		chip.Close()
		t.Fatal(err)
	}
	t.Logf("the chip: made by %q, TPM %s, owner password %v, storage enabled %v, in lockout %v, %d failed tries counted",
		before.Manufacturer, before.Family, before.OwnerPassword, before.StorageEnabled, before.InLockout, before.FailedTries)
	if before.Family != "2.0" || before.OwnerPassword || !before.StorageEnabled {
		chip.Close()
		t.Fatal("this chip cannot be used, and nothing was asked of it")
	}
	secret := []byte("FAKE machine secret, 32 bytes...")
	auth := bytes.Repeat([]byte{0xA5}, 32)
	start := time.Now()
	public, private, err := chip.Seal(secret, auth)
	if err != nil {
		chip.Close()
		t.Fatal(err)
	}
	t.Logf("Seal took %v; the sealed object has %d and %d bytes", time.Since(start).Round(time.Millisecond), len(public), len(private))
	if n := loaded(t, chip); n != 0 {
		t.Errorf("after Seal, %d object(s) are still loaded", n)
	}
	chip.Close()

	// A second connection, as after a restart of the vault service.
	chip, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer chip.Close()
	start = time.Now()
	got, err := chip.Unseal(ParentV1, public, private, auth)
	if err != nil || !bytes.Equal(got, secret) {
		t.Fatalf("unseal: %v", err)
	}
	t.Logf("Unseal took %v", time.Since(start).Round(time.Millisecond))
	if n := loaded(t, chip); n != 0 {
		t.Errorf("after Unseal, %d object(s) are still loaded", n)
	}
	after, err := chip.Info()
	if err != nil {
		t.Fatal(err)
	}
	if after.FailedTries != before.FailedTries || after.InLockout != before.InLockout {
		t.Errorf("the chip's count of failed tries went from %d to %d", before.FailedTries, after.FailedTries)
	}
}
