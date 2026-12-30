package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
)

type Box struct{ aead cipher.AEAD }

func New(key string) (*Box, error) {
	raw, err := base64.StdEncoding.DecodeString(key)
	if err != nil || len(raw) != 32 {
		return nil, errors.New("the key must be 32 bytes, base64 encoded")
	}
	block, err := aes.NewCipher(raw)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

// Seal encrypts plain. The purpose is bound to the result, so a value sealed for one use cannot be opened as another.
func (b *Box) Seal(purpose string, plain []byte) []byte {
	return b.aead.Seal(nil, nil, plain, []byte(purpose))
}

func (b *Box) Open(purpose string, sealed []byte) ([]byte, error) {
	return b.aead.Open(nil, nil, sealed, []byte(purpose))
}

func RandomToken() string {
	raw := make([]byte, 32)
	rand.Read(raw)
	return base64.RawURLEncoding.EncodeToString(raw)
}
