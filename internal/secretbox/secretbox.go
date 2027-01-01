package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"

	"golang.org/x/crypto/scrypt"
)

const (
	// Prefix marks an authenticated AES-256-GCM encrypted secret value safe for config files or env vars.
	Prefix = "enc:v1:"

	// MinKeyLength enforces a minimum length on encryption keys/passphrases.
	MinKeyLength = 16

	aad       = "tourify:secret:v1"
	saltSize  = 16
	nonceSize = 12
	keySize   = 32

	scryptN = 1 << 15 // 32768 (~25ms per startup decrypt)
	scryptR = 8
	scryptP = 1
)

var (
	ErrNotEncrypted = errors.New("secret value is not encrypted (expected enc:v1:... prefix)")
	ErrMissingKey   = errors.New("encryption key is required")
	ErrWeakKey      = fmt.Errorf("encryption key must be at least %d characters", MinKeyLength)
	ErrDecrypt      = errors.New("failed to decrypt secret (wrong encryption key or corrupted ciphertext)")
)

// GenerateKey returns a cryptographically random 256-bit key encoded as base64url (43 chars).
func GenerateKey() (string, error) {
	buf := make([]byte, keySize)
	if _, err := io.ReadFull(rand.Reader, buf); err != nil {
		return "", fmt.Errorf("generate random encryption key: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

// IsEncrypted reports whether value uses the enc:v1: encrypted secret format.
func IsEncrypted(value string) bool {
	return strings.HasPrefix(strings.TrimSpace(value), Prefix)
}

// Encrypt encrypts plaintext using AES-256-GCM with a per-secret random scrypt salt and nonce.
// The returned string has the form "enc:v1:<base64url(salt || nonce || ciphertext+tag)>".
func Encrypt(plaintext, key string) (string, error) {
	if strings.TrimSpace(plaintext) == "" {
		return "", errors.New("plaintext secret must not be empty")
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return "", ErrMissingKey
	}
	if len(key) < MinKeyLength {
		return "", ErrWeakKey
	}

	salt := make([]byte, saltSize)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return "", fmt.Errorf("generate salt: %w", err)
	}
	derivedKey, err := scrypt.Key([]byte(key), salt, scryptN, scryptR, scryptP, keySize)
	if err != nil {
		return "", fmt.Errorf("derive encryption key: %w", err)
	}
	defer zeroBytes(derivedKey)

	block, err := aes.NewCipher(derivedKey)
	if err != nil {
		return "", fmt.Errorf("create cipher: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", fmt.Errorf("create gcm: %w", err)
	}

	nonce := make([]byte, nonceSize)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", fmt.Errorf("generate nonce: %w", err)
	}

	ciphertext := gcm.Seal(nil, nonce, []byte(plaintext), []byte(aad))
	payload := make([]byte, 0, saltSize+nonceSize+len(ciphertext))
	payload = append(payload, salt...)
	payload = append(payload, nonce...)
	payload = append(payload, ciphertext...)

	return Prefix + base64.RawURLEncoding.EncodeToString(payload), nil
}

// Decrypt verifies and decrypts an "enc:v1:..." secret value using key.
// Plaintext inputs without the enc:v1: prefix are rejected with ErrNotEncrypted.
func Decrypt(encoded, key string) (string, error) {
	trimmed := strings.TrimSpace(encoded)
	if !strings.HasPrefix(trimmed, Prefix) {
		return "", ErrNotEncrypted
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return "", ErrMissingKey
	}

	rawB64 := strings.TrimPrefix(trimmed, Prefix)
	payload, err := base64.RawURLEncoding.DecodeString(rawB64)
	if err != nil {
		// Also tolerate padded base64url if copied through tools that add '='.
		payload, err = base64.URLEncoding.DecodeString(rawB64)
		if err != nil {
			return "", ErrDecrypt
		}
	}
	if len(payload) < saltSize+nonceSize+16 {
		return "", ErrDecrypt
	}

	salt := payload[:saltSize]
	nonce := payload[saltSize : saltSize+nonceSize]
	ciphertext := payload[saltSize+nonceSize:]

	derivedKey, err := scrypt.Key([]byte(key), salt, scryptN, scryptR, scryptP, keySize)
	if err != nil {
		return "", ErrDecrypt
	}
	defer zeroBytes(derivedKey)

	block, err := aes.NewCipher(derivedKey)
	if err != nil {
		return "", ErrDecrypt
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", ErrDecrypt
	}

	plain, err := gcm.Open(nil, nonce, ciphertext, []byte(aad))
	if err != nil {
		return "", ErrDecrypt
	}
	return string(plain), nil
}

// RedactURL strips credentials, query parameters, and fragments from a database URL for safe logging.
func RedactURL(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme == "" || u.Host == "" {
		if idx := strings.IndexAny(trimmed, "?#"); idx >= 0 {
			return trimmed[:idx]
		}
		return trimmed
	}
	u.User = nil
	u.RawQuery = ""
	u.Fragment = ""
	return u.String()
}

func zeroBytes(b []byte) {
	for i := range b {
		b[i] = 0
	}
}
