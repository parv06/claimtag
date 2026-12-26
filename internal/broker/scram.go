package broker

import (
	"crypto/hmac"
	"crypto/md5"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"

	"golang.org/x/crypto/pbkdf2"
)

// SCRAM-SHA-256 as a client, RFC 5802 and RFC 7677, the way PostgreSQL uses
// it: no channel binding, and the user name travels in the startup message.
// Every primitive comes from the standard library or golang.org/x/crypto; see
// docs/CRYPTO.md, "PostgreSQL".

// What a server may ask for. RFC 7677 names 4096 rounds as the least a
// server should use, and it is PostgreSQL's own default: with fewer, the
// proof that the broker sends would make the password cheap to guess for
// whoever receives it. The upper bound limits the work a server can ask for.
const (
	minScramIterations = 4096
	maxScramIterations = 1_000_000
)

// The steps of a login, in the only order in which they may come.
const (
	scramIdle     = iota // nothing was sent; the zero value
	scramFirst           // the client-first message is out
	scramFinal           // the proof is out
	scramVerified        // the server proved that it knows the password too
	scramBroken   = -1   // a message was wrong: nothing more is accepted
)

var errScramOrder = errors.New("the server's login messages came out of order")

type scramClient struct {
	stage     int
	nonce     string // ours
	firstBare string
	serverSig []byte
}

func hmacSHA256(key, msg []byte) []byte {
	m := hmac.New(sha256.New, key)
	m.Write(msg)
	return m.Sum(nil)
}

// first returns the client-first message.
func (c *scramClient) first(user, nonce string) []byte {
	c.stage = scramFirst
	c.nonce = nonce
	c.firstBare = "n=" + user + ",r=" + nonce
	return []byte("n,," + c.firstBare)
}

// final reads the server-first message and returns the client-final message.
// password is used only inside this call.
func (c *scramClient) final(serverFirst string, password []byte) ([]byte, error) {
	// Once, and only after the first message: a server that could ask again
	// would collect a proof for every salt it likes.
	if c.stage != scramFirst {
		c.stage = scramBroken
		return nil, errScramOrder
	}
	c.stage = scramBroken // until every check below has passed
	var nonce, saltB64 string
	iter := 0
	for _, part := range strings.Split(serverFirst, ",") {
		switch {
		case strings.HasPrefix(part, "r="):
			nonce = part[2:]
		case strings.HasPrefix(part, "s="):
			saltB64 = part[2:]
		case strings.HasPrefix(part, "i="):
			iter, _ = strconv.Atoi(part[2:])
		case strings.HasPrefix(part, "m="):
			return nil, errors.New("the server asked for an extension the broker does not know")
		}
	}
	if len(nonce) <= len(c.nonce) || !strings.HasPrefix(nonce, c.nonce) {
		return nil, errors.New("the server's nonce does not continue ours")
	}
	salt, err := base64.StdEncoding.DecodeString(saltB64)
	if err != nil || len(salt) == 0 {
		return nil, errors.New("the server sent no usable salt")
	}
	if iter < minScramIterations {
		return nil, errors.New("the server asked for fewer than 4096 rounds of password hashing (scram_iterations), which would make the password easy to guess from this login")
	}
	if iter > maxScramIterations {
		return nil, errors.New("the server asked for more than 1,000,000 rounds of password hashing")
	}
	for _, ch := range password {
		if ch >= 0x80 {
			// A non-ASCII password must be normalised (SASLprep) first, and
			// the broker does not do that; a wrong guess would lock nothing
			// but would fail in a confusing way.
			return nil, errors.New("passwords with non-ASCII characters are not supported over SCRAM yet")
		}
	}
	withoutProof := "c=biws,r=" + nonce
	authMessage := []byte(c.firstBare + "," + serverFirst + "," + withoutProof)

	salted := pbkdf2.Key(password, salt, iter, sha256.Size, sha256.New)
	clientKey := hmacSHA256(salted, []byte("Client Key"))
	storedKey := sha256.Sum256(clientKey)
	clientSig := hmacSHA256(storedKey[:], authMessage)
	proof := make([]byte, len(clientKey))
	for i := range proof {
		proof[i] = clientKey[i] ^ clientSig[i]
	}
	serverKey := hmacSHA256(salted, []byte("Server Key"))
	c.serverSig = hmacSHA256(serverKey, authMessage)
	for _, b := range [][]byte{salted, clientKey, storedKey[:], serverKey} {
		for i := range b {
			b[i] = 0
		}
	}
	c.stage = scramFinal
	return []byte(withoutProof + ",p=" + base64.StdEncoding.EncodeToString(proof)), nil
}

// verify checks the server-final message: a server that does not know the
// password cannot produce it.
func (c *scramClient) verify(serverFinal string) error {
	// Only as the answer to the proof. Before it there is no signature to
	// compare with, and two empty ones would be equal.
	if c.stage != scramFinal {
		c.stage = scramBroken
		return errScramOrder
	}
	c.stage = scramBroken
	if strings.HasPrefix(serverFinal, "e=") {
		return errors.New("the server refused the login")
	}
	if !strings.HasPrefix(serverFinal, "v=") {
		return errors.New("the server's last login message is malformed")
	}
	sig, err := base64.StdEncoding.DecodeString(strings.SplitN(serverFinal[2:], ",", 2)[0])
	if err != nil || len(sig) != sha256.Size || len(c.serverSig) != sha256.Size || subtle.ConstantTimeCompare(sig, c.serverSig) != 1 {
		return errors.New("the server could not prove that it knows the password")
	}
	c.stage = scramVerified
	return nil
}

// md5Password builds the answer to PostgreSQL's older MD5 challenge:
// "md5" + hex(md5(hex(md5(password + user)) + salt)).
func md5Password(password []byte, user string, salt []byte) []byte {
	h := md5.New()
	h.Write(password)
	h.Write([]byte(user))
	inner := make([]byte, hex.EncodedLen(md5.Size))
	hex.Encode(inner, h.Sum(nil))
	h.Reset()
	h.Write(inner)
	h.Write(salt)
	out := make([]byte, 3+hex.EncodedLen(md5.Size))
	copy(out, "md5")
	hex.Encode(out[3:], h.Sum(nil))
	return out
}
