// Package crypto provides AES-256-GCM encryption for secrets stored at rest
// (integration credentials, storage keys). The master key comes from APP_KEY.
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"
)

// Prefix marks a value produced by Encrypt (format version 1).
const Prefix = "enc:v1:"

const keyLen = 32

var (
	ErrKeyMissing   = errors.New("APP_KEY is not set: generate one with `openssl rand -base64 32` and export it (see .env.example)")
	ErrKeyInvalid   = errors.New("APP_KEY must be base64 encoding of exactly 32 bytes (openssl rand -base64 32)")
	ErrNotEncrypted = errors.New("value is not an enc:v1 ciphertext")
	ErrDecrypt      = errors.New("decryption failed: wrong key or tampered data")
)

// Cipher encrypts and decrypts strings with a fixed 256-bit key.
type Cipher struct {
	aead cipher.AEAD
}

// New builds a Cipher from a raw 32-byte key.
func New(key []byte) (*Cipher, error) {
	if len(key) != keyLen {
		return nil, ErrKeyInvalid
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("crypto: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("crypto: %w", err)
	}
	return &Cipher{aead: aead}, nil
}

// FromBase64 builds a Cipher from a base64 encoded 32-byte key.
func FromBase64(s string) (*Cipher, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, ErrKeyMissing
	}
	key, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return nil, ErrKeyInvalid
	}
	return New(key)
}

// FromEnv builds a Cipher from APP_KEY. It never falls back to a built-in key,
// in any environment.
func FromEnv() (*Cipher, error) {
	return FromBase64(os.Getenv("APP_KEY"))
}

// IsEncrypted reports whether s looks like an Encrypt output.
func IsEncrypted(s string) bool {
	return strings.HasPrefix(s, Prefix)
}

// Encrypt returns "enc:v1:<base64(nonce||ciphertext)>" with a fresh random nonce.
func (c *Cipher) Encrypt(plaintext string) (string, error) {
	nonce := make([]byte, c.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", fmt.Errorf("crypto: nonce: %w", err)
	}
	sealed := c.aead.Seal(nonce, nonce, []byte(plaintext), nil)
	return Prefix + base64.StdEncoding.EncodeToString(sealed), nil
}

// Decrypt reverses Encrypt. Any tampering or key mismatch yields ErrDecrypt.
func (c *Cipher) Decrypt(value string) (string, error) {
	if !IsEncrypted(value) {
		return "", ErrNotEncrypted
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(value, Prefix))
	ns := c.aead.NonceSize()
	if err != nil || len(raw) < ns+c.aead.Overhead() {
		return "", ErrDecrypt
	}
	plain, err := c.aead.Open(nil, raw[:ns], raw[ns:], nil)
	if err != nil {
		return "", ErrDecrypt
	}
	return string(plain), nil
}
