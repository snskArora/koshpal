package auth

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func line(t *testing.T, pub any) string {
	t.Helper()
	k, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k)))
}

func TestParsePublicKey(t *testing.T) {
	ed, _, _ := ed25519.GenerateKey(rand.Reader)
	ec, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	small, _ := rsa.GenerateKey(rand.Reader, 2048)
	big, _ := rsa.GenerateKey(rand.Reader, 3072)
	good := line(t, ed)
	sk := string(ssh.MarshalAuthorizedKey(mustSK(t, ed)))

	for name, tc := range map[string]struct {
		in string
		ok bool
	}{
		"ed25519":     {good + " me@laptop\n", true},
		"hardware":    {sk, true},
		"rsa 3072":    {line(t, &big.PublicKey), true},
		"rsa 2048":    {line(t, &small.PublicKey), false},
		"ecdsa":       {line(t, &ec.PublicKey), false},
		"options":     {`command="x" ` + good, false},
		"two keys":    {good + "\n" + good, false},
		"private key": {"-----BEGIN OPENSSH PRIVATE KEY-----\nx", false},
		"empty":       {"", false},
	} {
		k, err := ParsePublicKey(tc.in)
		if (err == nil) != tc.ok {
			t.Errorf("%s: %v", name, err)
		}
		if err == nil && (!strings.HasPrefix(k.Fingerprint, "SHA256:") || strings.Contains(k.Line, "laptop")) {
			t.Errorf("%s: %+v", name, k)
		}
	}
}

func mustSK(t *testing.T, ed ed25519.PublicKey) ssh.PublicKey {
	t.Helper()
	k, err := ssh.ParsePublicKey(ssh.Marshal(struct {
		Name string
		Key  []byte
		App  string
	}{ssh.KeyAlgoSKED25519, ed, "ssh:"}))
	if err != nil {
		t.Fatal(err)
	}
	return k
}
