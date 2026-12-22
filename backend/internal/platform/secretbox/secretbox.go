// Package secretbox encrypts the few secrets the server has to read back, such
// as the SMTP password, before they are stored in PostgreSQL.
//
// It uses AES-256-GCM with a key derived from the server's secret, so a leaked
// database alone does not reveal them. Changing JWT_SECRET makes stored secrets
// unreadable (ErrUnreadable): an administrator then enters them again.
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
)

const (
	minSecretLen = 32
	keyLen       = 32
	// keyPurpose separates this key from every other use of the same secret,
	// such as signing access tokens and download URLs.
	keyPurpose = "elgo-lms:settings-secret:v1"
)

// ErrUnreadable reports a sealed value that was changed, was sealed for another
// purpose, or was sealed under another secret.
var ErrUnreadable = errors.New("secretbox: sealed value cannot be opened")

// Box seals and opens secrets. It is safe for concurrent use.
type Box struct {
	aead cipher.AEAD
}

// New derives the key of a Box from the server's secret.
func New(secret string) (*Box, error) {
	if len(secret) < minSecretLen {
		return nil, fmt.Errorf("secretbox.New: the secret must be at least %d characters", minSecretLen)
	}
	key, err := hkdf.Key(sha256.New, []byte(secret), nil, keyPurpose, keyLen)
	if err != nil {
		return nil, fmt.Errorf("secretbox.New: derive key: %w", err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("secretbox.New: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("secretbox.New: %w", err)
	}
	return &Box{aead: aead}, nil
}

// Seal encrypts plaintext and returns a random nonce followed by the
// ciphertext. purpose names what the secret is, such as the column it is stored
// in: Open needs the same one, so a sealed value cannot be moved elsewhere.
func (b *Box) Seal(plaintext []byte, purpose string) ([]byte, error) {
	nonce := make([]byte, b.aead.NonceSize(), b.aead.NonceSize()+len(plaintext)+b.aead.Overhead())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("secretbox.Seal: nonce: %w", err)
	}
	return b.aead.Seal(nonce, nonce, plaintext, []byte(purpose)), nil
}

// Open decrypts what Seal returned for purpose. Every failure is ErrUnreadable.
func (b *Box) Open(sealed []byte, purpose string) ([]byte, error) {
	size := b.aead.NonceSize()
	if len(sealed) < size+b.aead.Overhead() {
		return nil, ErrUnreadable
	}
	plaintext, err := b.aead.Open(nil, sealed[:size], sealed[size:], []byte(purpose))
	if err != nil {
		return nil, ErrUnreadable
	}
	return plaintext, nil
}
