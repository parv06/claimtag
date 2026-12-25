package tpm_test

import (
	"bytes"
	"errors"
	"testing"

	"claimtag/internal/tpm"
	"claimtag/internal/tpm/tpmtest"
)

func TestSealAndUnsealAgainstTheStandIn(t *testing.T) {
	fake := tpmtest.New()
	chip := tpm.New(fake)
	secret := bytes.Repeat([]byte{0x5a}, 32)
	auth := []byte("an authorization of 32 bytes ...")

	info, err := chip.Info()
	if err != nil || info.Family != "2.0" || info.Manufacturer != "FAKE" || info.OwnerPassword || !info.StorageEnabled {
		t.Fatalf("info: %+v, %v", info, err)
	}
	public, private, err := chip.Seal(secret, auth)
	if err != nil {
		t.Fatal(err)
	}
	got, err := chip.Unseal(tpm.ParentV1, public, private, auth)
	if err != nil || !bytes.Equal(got, secret) {
		t.Fatalf("unseal: %x, %v", got, err)
	}
	if _, err := chip.Unseal(tpm.ParentV1, public, private, []byte("another authorization")); !errors.Is(err, tpm.ErrAuth) {
		t.Errorf("a wrong authorization: %v", err)
	}
	if n := fake.Loaded(); n != 0 {
		t.Errorf("%d object(s) were left loaded in the chip", n)
	}

	// Zero bytes at the end of an authorization do not count, on either side.
	padded := append([]byte("ends in zeros"), 0, 0)
	public2, private2, err := chip.Seal(secret, padded)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := chip.Unseal(tpm.ParentV1, public2, private2, []byte("ends in zeros")); err != nil || !bytes.Equal(got, secret) {
		t.Errorf("an authorization with zeros at the end: %v", err)
	}

	// Another chip, and this chip after a reset, do not accept the object.
	other := tpm.New(tpmtest.New())
	if _, err := other.Unseal(tpm.ParentV1, public, private, auth); !errors.Is(err, tpm.ErrOtherChip) {
		t.Errorf("another chip: %v", err)
	}
	fake.Reset()
	if _, err := chip.Unseal(tpm.ParentV1, public, private, auth); !errors.Is(err, tpm.ErrOtherChip) {
		t.Errorf("the chip after a reset: %v", err)
	}
	// A parent that this version does not know is refused before the chip is asked.
	if _, err := chip.Unseal("owner-rsa-2048-v9", public, private, auth); err == nil {
		t.Error("an unknown parent was accepted")
	}

	fake.OwnerPassword = true
	if _, _, err := chip.Seal(secret, auth); !errors.Is(err, tpm.ErrOwnerPassword) {
		t.Errorf("a chip with an owner password: %v", err)
	}
	if info, err := chip.Info(); err != nil || !info.OwnerPassword {
		t.Errorf("info with an owner password: %+v, %v", info, err)
	}
	fake.OwnerPassword = false

	for _, bad := range [][2][]byte{{nil, auth}, {bytes.Repeat([]byte{1}, tpm.MaxSecret+1), auth}, {secret, nil}, {secret, {0, 0}}, {secret, bytes.Repeat([]byte{1}, tpm.MaxAuth+1)}} {
		if _, _, err := chip.Seal(bad[0], bad[1]); err == nil {
			t.Errorf("Seal accepted a secret of %d and an authorization of %d bytes", len(bad[0]), len(bad[1]))
		}
	}

	fake.Gone = true
	if _, _, err := chip.Seal(secret, auth); err == nil {
		t.Error("a chip that is gone: no error")
	}
}

// What the chip answers is not trusted to be well formed.
func TestDamagedAnswers(t *testing.T) {
	for _, resp := range [][]byte{nil, {0x80}, {0x80, 0x01, 0, 0, 0, 10, 0, 0, 0}, {0x80, 0x01, 0, 0, 0, 99, 0, 0, 0, 0},
		{0x80, 0x01, 0, 0, 0, 10, 0, 0, 0, 0}, {0x80, 0x02, 0, 0, 0, 14, 0, 0, 0, 0, 0xff, 0xff, 0xff, 0xff},
		{0x12, 0x34, 0, 0, 0, 10, 0, 0, 0, 0}} {
		chip := tpm.New(fixed(resp))
		if _, err := chip.Info(); err == nil {
			t.Errorf("Info accepted the answer %x", resp)
		}
		if _, _, err := chip.Seal([]byte("secret"), []byte("auth")); err == nil {
			t.Errorf("Seal accepted the answer %x", resp)
		}
		if _, err := chip.Unseal(tpm.ParentV1, []byte("p"), []byte("q"), []byte("auth")); err == nil {
			t.Errorf("Unseal accepted the answer %x", resp)
		}
	}
}

type fixed []byte

func (f fixed) Send([]byte) ([]byte, error) { return append([]byte(nil), f...), nil }
func (f fixed) Close() error                { return nil }

func TestErrorsNameTheCode(t *testing.T) {
	for code, want := range map[uint32]string{0x9A2: "TPM_RC_BAD_AUTH, authorization 1", 0x1DF: "TPM_RC_INTEGRITY, parameter 1",
		0x18B: "TPM_RC_HANDLE, handle 1", 0x921: "TPM_RC_LOCKOUT", 0x100: "TPM_RC_INITIALIZE"} {
		if got := (&tpm.Error{Command: "X", Code: code}).Error(); !bytes.Contains([]byte(got), []byte(want)) {
			t.Errorf("code 0x%x: %q does not name %q", code, got, want)
		}
	}
}
