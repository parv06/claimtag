// Package tpmtest is a stand-in for a security chip, for tests that must run
// where there is none. It answers the six commands that package tpm sends,
// with the layouts of the TPM 2.0 specification, and keeps no promise beyond
// that: what it "seals" is protected by a key in this process's memory.
//
// The tests that say whether package tpm speaks the chip's language run
// against swtpm, a full software chip; see packaging/test-tpm.sh.
package tpmtest

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"sync"
)

// Fake is one pretended chip. The zero value is not usable; call New.
type Fake struct {
	mu      sync.Mutex
	seed    []byte
	objects map[uint32]*object
	next    uint32

	// OwnerPassword makes the chip refuse the empty owner authorization.
	OwnerPassword bool
	// Gone makes every command fail, like a chip that stopped answering.
	Gone bool
	// Commands counts what was sent, by command code.
	Commands map[uint32]int
	// Wrong counts refused authorizations.
	Wrong int
	// Closed counts Close calls.
	Closed int
}

type object struct {
	parent bool
	key    []byte // a parent's wrapping key
	auth   []byte
	data   []byte
}

// New returns a chip with a seed of its own: what one Fake sealed, no other
// Fake loads.
func New() *Fake {
	f := &Fake{seed: make([]byte, 32), objects: map[uint32]*object{}, Commands: map[uint32]int{}}
	rand.Read(f.seed)
	return f
}

// Reset gives the chip a new seed, as clearing a real chip does.
func (f *Fake) Reset() {
	f.mu.Lock()
	defer f.mu.Unlock()
	rand.Read(f.seed)
	f.objects = map[uint32]*object{}
}

// Loaded returns how many objects are loaded. A careful client leaves none.
func (f *Fake) Loaded() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.objects)
}

// Close implements tpm.Transport. The chip stays usable: every connection
// to it is closed on its own.
func (f *Fake) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Closed++
	return nil
}

const (
	rcBadAuth   = 0x9A2 // TPM_RC_BAD_AUTH, first authorization
	rcIntegrity = 0x1DF // TPM_RC_INTEGRITY, first parameter
	rcHandle    = 0x18B // TPM_RC_HANDLE, first handle
	rcCommand   = 0x143
	rcSize      = 0x095
)

func answer(tag uint16, code uint32, body []byte) []byte {
	out := binary.BigEndian.AppendUint16(nil, tag)
	out = binary.BigEndian.AppendUint32(out, uint32(10+len(body)))
	out = binary.BigEndian.AppendUint32(out, code)
	return append(out, body...)
}

func fail(code uint32) []byte { return answer(0x8001, code, nil) }

type reader struct {
	b   []byte
	bad bool
}

func (r *reader) take(n int) []byte {
	if r.bad || n < 0 || n > len(r.b) {
		r.bad = true
		return nil
	}
	out := r.b[:n]
	r.b = r.b[n:]
	return out
}
func (r *reader) u16() uint16 {
	if p := r.take(2); p != nil {
		return binary.BigEndian.Uint16(p)
	}
	return 0
}
func (r *reader) u32() uint32 {
	if p := r.take(4); p != nil {
		return binary.BigEndian.Uint32(p)
	}
	return 0
}
func (r *reader) sized() []byte { return r.take(int(r.u16())) }

func sized(p []byte) []byte { return append(binary.BigEndian.AppendUint16(nil, uint16(len(p))), p...) }

func trim(a []byte) []byte {
	for len(a) > 0 && a[len(a)-1] == 0 {
		a = a[:len(a)-1]
	}
	return a
}

// withParams wraps the parameters of an answer that has an authorization
// area: handles, the size of the parameters, the parameters, and the area.
func withParams(handles, params []byte) []byte {
	out := append([]byte(nil), handles...)
	out = binary.BigEndian.AppendUint32(out, uint32(len(params)))
	out = append(out, params...)
	return append(out, 0, 0, 0, 0, 0) // no nonce, no attributes, no HMAC
}

func (f *Fake) gcm(key []byte) cipher.AEAD {
	block, _ := aes.NewCipher(key)
	aead, _ := cipher.NewGCM(block)
	return aead
}

// Send implements tpm.Transport.
func (f *Fake) Send(cmd []byte) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Gone {
		return nil, errors.New("the pretended chip is gone")
	}
	r := &reader{b: cmd}
	tag, size, code := r.u16(), r.u32(), r.u32()
	if r.bad || int(size) != len(cmd) {
		return fail(0x142), nil // TPM_RC_COMMAND_SIZE
	}
	f.Commands[code]++
	// The password of the first authorization, where there is one.
	password := func() []byte {
		area := &reader{b: r.take(int(r.u32()))}
		area.u32()   // the session: a password
		area.sized() // nonce
		area.take(1) // attributes
		return trim(area.sized())
	}
	switch code {
	case 0x17A: // TPM2_GetCapability
		r.u32()
		first, count := r.u32(), r.u32()
		perm := uint32(0)
		if f.OwnerPassword {
			perm = 1
		}
		all := [][2]uint32{{0x100, 0x322E3000}, {0x105, 0x46414B45}, {0x200, perm}, {0x201, 2}, {0x20E, uint32(f.Wrong)}}
		var list []byte
		n := uint32(0)
		for _, p := range all {
			if p[0] >= first && p[0]>>8 == first>>8 && n < count {
				list = binary.BigEndian.AppendUint32(list, p[0])
				list = binary.BigEndian.AppendUint32(list, p[1])
				n++
			}
		}
		body := []byte{0}
		body = binary.BigEndian.AppendUint32(body, 6)
		body = binary.BigEndian.AppendUint32(body, n)
		return answer(0x8001, 0, append(body, list...)), nil

	case 0x131: // TPM2_CreatePrimary
		if tag != 0x8002 || r.u32() != 0x40000001 {
			return fail(rcHandle), nil
		}
		if pw := password(); len(pw) != 0 || f.OwnerPassword {
			return fail(rcBadAuth), nil
		}
		r.sized()
		public := r.sized()
		if r.bad {
			return fail(rcSize), nil
		}
		key := sha256.Sum256(append(append([]byte("parent"), f.seed...), public...))
		h := 0x80000000 + f.next
		f.next++
		f.objects[h] = &object{parent: true, key: key[:]}
		handle := binary.BigEndian.AppendUint32(nil, h)
		// The public area, then creation data, hash, ticket and name, all
		// empty: the client reads the handle only.
		params := append(sized(public), 0, 0, 0, 0, 0x80, 0x21, 0x40, 0, 0, 7, 0, 0, 0, 0)
		return answer(0x8002, 0, withParams(handle, params)), nil

	case 0x153: // TPM2_Create
		p := f.objects[r.u32()]
		if tag != 0x8002 || p == nil || !p.parent {
			return fail(rcHandle), nil
		}
		password()
		sens := &reader{b: r.sized()}
		auth, data := trim(sens.sized()), sens.sized()
		public := r.sized()
		if r.bad || sens.bad || len(data) == 0 {
			return fail(rcSize), nil
		}
		plain := append(sized(auth), sized(data)...)
		aead := f.gcm(p.key)
		nonce := make([]byte, aead.NonceSize())
		rand.Read(nonce)
		private := aead.Seal(nonce, nonce, plain, public)
		params := append(sized(private), sized(public)...)
		params = append(params, 0, 0, 0, 0, 0x80, 0x21, 0x40, 0, 0, 7, 0, 0)
		return answer(0x8002, 0, withParams(nil, params)), nil

	case 0x157: // TPM2_Load
		p := f.objects[r.u32()]
		if tag != 0x8002 || p == nil || !p.parent {
			return fail(rcHandle), nil
		}
		password()
		private, public := r.sized(), r.sized()
		aead := f.gcm(p.key)
		if r.bad || len(private) < aead.NonceSize() {
			return fail(rcIntegrity), nil
		}
		plain, err := aead.Open(nil, private[:aead.NonceSize()], private[aead.NonceSize():], public)
		if err != nil {
			return fail(rcIntegrity), nil
		}
		pr := &reader{b: plain}
		o := &object{auth: append([]byte(nil), pr.sized()...), data: append([]byte(nil), pr.sized()...)}
		h := 0x80000000 + f.next
		f.next++
		f.objects[h] = o
		return answer(0x8002, 0, withParams(binary.BigEndian.AppendUint32(nil, h), sized(nil))), nil

	case 0x15E: // TPM2_Unseal
		o := f.objects[r.u32()]
		if tag != 0x8002 || o == nil || o.parent {
			return fail(rcHandle), nil
		}
		if subtle.ConstantTimeCompare(password(), o.auth) != 1 {
			f.Wrong++
			return fail(rcBadAuth), nil
		}
		return answer(0x8002, 0, withParams(nil, sized(o.data))), nil

	case 0x165: // TPM2_FlushContext
		h := r.u32()
		if f.objects[h] == nil {
			return fail(rcHandle), nil
		}
		delete(f.objects, h)
		return answer(0x8001, 0, nil), nil
	}
	return fail(rcCommand), nil
}
