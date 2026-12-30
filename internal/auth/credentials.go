package auth

import (
	"crypto/rsa"
	"errors"
	"strings"

	"golang.org/x/crypto/ssh"

	"github.com/snskArora/koshpal/internal/secretbox"
)

const tokenPrefix = "kosh_"

var ErrKeyInvalid = errors.New("paste one public key: Ed25519, a hardware-backed Ed25519 key, or RSA with at least 3072 bits")

type PublicKey struct{ Line, Fingerprint, Comment string }

// ParsePublicKey accepts one line of a .pub file. Options in front of the key are refused, not ignored.
func ParsePublicKey(text string) (PublicKey, error) {
	text = strings.TrimSpace(text)
	if strings.ContainsAny(text, "\r\n") {
		return PublicKey{}, ErrKeyInvalid
	}
	key, comment, options, _, err := ssh.ParseAuthorizedKey([]byte(text))
	if err != nil || len(options) > 0 {
		return PublicKey{}, ErrKeyInvalid
	}
	switch key.Type() {
	case ssh.KeyAlgoED25519, ssh.KeyAlgoSKED25519:
	case ssh.KeyAlgoRSA:
		ck, ok := key.(ssh.CryptoPublicKey)
		if !ok {
			return PublicKey{}, ErrKeyInvalid
		}
		if k, ok := ck.CryptoPublicKey().(*rsa.PublicKey); !ok || k.N.BitLen() < 3072 {
			return PublicKey{}, ErrKeyInvalid
		}
	default:
		return PublicKey{}, ErrKeyInvalid
	}
	return PublicKey{Line: strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key))), Fingerprint: ssh.FingerprintSHA256(key), Comment: comment}, nil
}

// NewToken returns an access token and the hash to store. The prefix lets secret scanners recognise it.
func NewToken() (token string, hashed []byte) {
	token = tokenPrefix + secretbox.RandomToken()
	return token, hash(token)
}
