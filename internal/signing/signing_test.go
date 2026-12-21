package signing

import (
	"bytes"
	"crypto/rand"
	"strings"
	"testing"

	"aead.dev/minisign"
)

func TestSignTrustedMessageRejectsWrongReleaseKey(t *testing.T) {
	trusted, trustedPrivate, err := minisign.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	_, wrongPrivate, err := minisign.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := trusted.MarshalText()
	if err != nil {
		t.Fatal(err)
	}
	original := trustedPublicKeyText
	trustedPublicKeyText = encoded
	t.Cleanup(func() { trustedPublicKeyText = original })

	message := []byte("release checksum preflight")
	signature, err := SignTrustedMessage(trustedPrivate, message, "test")
	if err != nil {
		t.Fatalf("matching key rejected: %v", err)
	}
	if err := VerifyTrustedMessage(message, signature); err != nil {
		t.Fatalf("matching signature does not verify: %v", err)
	}
	if signature, err := SignTrustedMessage(wrongPrivate, message, "test"); err == nil || signature != nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("wrong key: signature=%v error=%v", signature != nil, err)
	}
}

func TestTrustedPublicKeyParses(t *testing.T) {
	key, err := TrustedPublicKey()
	if err != nil {
		t.Fatal(err)
	}
	if key.ID() == 0 {
		t.Fatal("expected non-zero key id")
	}
	// Existing updaters contain this full key. A rotation requires a separate
	// compatibility plan, even if a new signing secret matches a new key.
	const installedUpdaterKey = "RWR/5L7ggumY8vZ5pHk8AejzTz0I5Tu8nYp8y42yHF1f8BJinQFj4WDY"
	if key.String() != installedUpdaterKey {
		t.Fatal("bundled updater key changed; review upgrade compatibility before rotation")
	}
}

func TestSignAndVerifyMessage(t *testing.T) {
	publicKey, privateKey, err := minisign.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	message := []byte("raph release integrity")
	signature, err := SignMessage(privateKey, message, "test signature")
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyMessage(publicKey, message, signature); err != nil {
		t.Fatal(err)
	}
	if err := VerifyMessage(publicKey, append([]byte(nil), message...), signature); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyMessageRejectsTampering(t *testing.T) {
	publicKey, privateKey, err := minisign.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	message := []byte("raph release integrity")
	signature, err := SignMessage(privateKey, message, "test signature")
	if err != nil {
		t.Fatal(err)
	}

	tampered := bytes.ReplaceAll(message, []byte("integrity"), []byte("tampering"))
	if err := VerifyMessage(publicKey, tampered, signature); err == nil {
		t.Fatal("expected verification failure for tampered message")
	}
}

func TestDerivePublicKeyTextMatchesKeypair(t *testing.T) {
	publicKey, privateKey, err := minisign.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	encrypted, err := minisign.EncryptKey("pw", privateKey)
	if err != nil {
		t.Fatal(err)
	}

	got, err := DerivePublicKeyText(encrypted, "pw")
	if err != nil {
		t.Fatal(err)
	}
	want, err := publicKey.MarshalText()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("derived public key %q, want %q", got, want)
	}
}
