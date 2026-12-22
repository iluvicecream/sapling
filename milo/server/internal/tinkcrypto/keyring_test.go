package tinkcrypto

import (
	"bytes"
	"testing"
	"time"
)

func TestKeyringAEADAndJWTRoundTripAndReload(t *testing.T) {
	dir := t.TempDir()

	kr1, err := LoadOrInit(dir)
	if err != nil {
		t.Fatalf("LoadOrInit 1: %v", err)
	}

	secret := []byte("super-secret-ca-private-key")
	aad := []byte("milo:ca-key")
	ct, err := kr1.Encrypt(secret, aad)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	if bytes.Equal(ct, secret) {
		t.Fatalf("ciphertext equals plaintext")
	}

	tok, _, err := kr1.SignSessionJWT("alice", "admin", time.Hour)
	if err != nil {
		t.Fatalf("SignSessionJWT: %v", err)
	}

	// Reload from disk to verify persistence across restarts.
	kr2, err := LoadOrInit(dir)
	if err != nil {
		t.Fatalf("LoadOrInit 2: %v", err)
	}

	pt, err := kr2.Decrypt(ct, aad)
	if err != nil {
		t.Fatalf("Decrypt after reload: %v", err)
	}
	if !bytes.Equal(pt, secret) {
		t.Fatalf("decrypted mismatch: got %q want %q", pt, secret)
	}

	if _, err := kr2.Decrypt(ct, []byte("wrong-aad")); err == nil {
		t.Fatalf("expected error with wrong AAD")
	}

	user, role, _, err := kr2.VerifySessionJWT(tok)
	if err != nil {
		t.Fatalf("VerifySessionJWT after reload: %v", err)
	}
	if user != "alice" || role != "admin" {
		t.Fatalf("unexpected claims: user=%q role=%q", user, role)
	}
}
