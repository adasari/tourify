package secretbox

import (
	"errors"
	"strings"
	"testing"
)

func TestGenerateKeyAndEncryptDecryptRoundTrip(t *testing.T) {
	key, err := GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	if len(key) < MinKeyLength {
		t.Fatalf("expected key length >= %d, got %d", MinKeyLength, len(key))
	}

	secret := "eyJhbGciOiJFZERTQSIsInR5cCI6IkpXVCJ9.sample-payload.sample-sig"
	enc1, err := Encrypt(secret, key)
	if err != nil {
		t.Fatalf("Encrypt #1: %v", err)
	}
	enc2, err := Encrypt(secret, key)
	if err != nil {
		t.Fatalf("Encrypt #2: %v", err)
	}
	if !IsEncrypted(enc1) || !IsEncrypted(enc2) {
		t.Fatalf("expected enc:v1: prefix on encrypted values")
	}
	if enc1 == enc2 {
		t.Fatalf("expected fresh random salt/nonce per encryption")
	}
	if strings.Contains(enc1, secret) || strings.Contains(enc1, "eyJhbGci") {
		t.Fatalf("encrypted value must not contain plaintext")
	}

	dec1, err := Decrypt(enc1, key)
	if err != nil {
		t.Fatalf("Decrypt #1: %v", err)
	}
	dec2, err := Decrypt(enc2, key)
	if err != nil {
		t.Fatalf("Decrypt #2: %v", err)
	}
	if dec1 != secret || dec2 != secret {
		t.Fatalf("decrypted values do not match original secret")
	}
}

func TestDecryptRejectsPlaintextWrongKeyAndTampering(t *testing.T) {
	key, err := GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	otherKey, err := GenerateKey()
	if err != nil {
		t.Fatalf("GenerateKey other: %v", err)
	}

	if _, err := Decrypt("eyJhbGciOiJFZERTQSIsInR5cCI6IkpXVCJ9.plain.sig", key); !errors.Is(err, ErrNotEncrypted) {
		t.Fatalf("expected ErrNotEncrypted for plaintext token, got %v", err)
	}

	enc, err := Encrypt("my-remote-token", key)
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}

	if _, err := Decrypt(enc, ""); !errors.Is(err, ErrMissingKey) {
		t.Fatalf("expected ErrMissingKey when key missing, got %v", err)
	}
	if _, err := Decrypt(enc, otherKey); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("expected ErrDecrypt for wrong key, got %v", err)
	}

	// Flip last character to tamper ciphertext/GCM tag
	tampered := enc[:len(enc)-1]
	if enc[len(enc)-1] == 'A' {
		tampered += "B"
	} else {
		tampered += "A"
	}
	if _, err := Decrypt(tampered, key); !errors.Is(err, ErrDecrypt) {
		t.Fatalf("expected ErrDecrypt for tampered ciphertext, got %v", err)
	}
}

func TestEncryptRejectsWeakKeyAndEmptyPlaintext(t *testing.T) {
	if _, err := Encrypt("", "0123456789abcdef0123456789abcdef"); err == nil {
		t.Fatalf("expected error for empty plaintext")
	}
	if _, err := Encrypt("token", "short"); !errors.Is(err, ErrWeakKey) {
		t.Fatalf("expected ErrWeakKey for short key, got %v", err)
	}
}

func TestRedactURL(t *testing.T) {
	got := RedactURL("libsql://user:secret@example.turso.io/db?authToken=super-secret#frag")
	want := "libsql://example.turso.io/db"
	if got != want {
		t.Fatalf("RedactURL got %q, want %q", got, want)
	}
}
