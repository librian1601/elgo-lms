package secretbox

import (
	"bytes"
	"errors"
	"testing"
)

const (
	testSecret  = "a-test-secret-of-at-least-32-characters"
	testPurpose = "smtp_settings.password"
)

func newBox(t *testing.T, secret string) *Box {
	t.Helper()
	box, err := New(secret)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return box
}

func seal(t *testing.T, box *Box, plaintext string) []byte {
	t.Helper()
	sealed, err := box.Seal([]byte(plaintext), testPurpose)
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	return sealed
}

func TestRoundTrip(t *testing.T) {
	t.Parallel()
	for _, plaintext := range []string{"", "p", "hunter2 with spaces", "kata sandi – ünïcødé"} {
		sealed := seal(t, newBox(t, testSecret), plaintext)
		// Short plaintexts (e.g. 1 byte) legitimately appear by chance inside a
		// random 29-byte AES-GCM nonce+ciphertext+tag; only guard multi-byte values.
		if len(plaintext) >= 8 && bytes.Contains(sealed, []byte(plaintext)) {
			t.Errorf("sealed %q contains the plaintext", plaintext)
		}
		// Another Box of the same secret, such as after a restart, opens it.
		opened, err := newBox(t, testSecret).Open(sealed, testPurpose)
		if err != nil || string(opened) != plaintext {
			t.Errorf("Open = %q, %v; want %q", opened, err, plaintext)
		}
	}
}

func TestNonceIsUnique(t *testing.T) {
	t.Parallel()
	box := newBox(t, testSecret)
	seen := map[string]bool{}
	for range 1000 {
		sealed := seal(t, box, "same plaintext")
		nonce := string(sealed[:box.aead.NonceSize()])
		if len(nonce) != 12 {
			t.Fatalf("nonce has %d bytes, want 12", len(nonce))
		}
		if seen[nonce] {
			t.Fatal("a nonce was used twice")
		}
		seen[nonce] = true
	}
}

func TestOpenRefuses(t *testing.T) {
	t.Parallel()
	box := newBox(t, testSecret)
	sealed := seal(t, box, "secret")

	for i := range sealed {
		changed := bytes.Clone(sealed)
		changed[i] ^= 1
		if _, err := box.Open(changed, testPurpose); !errors.Is(err, ErrUnreadable) {
			t.Errorf("byte %d changed: err = %v, want ErrUnreadable", i, err)
		}
	}
	for name, open := range map[string]func() ([]byte, error){
		"another secret": func() ([]byte, error) {
			return newBox(t, "another-secret-of-at-least-32-characters").Open(sealed, testPurpose)
		},
		"another purpose": func() ([]byte, error) { return box.Open(sealed, "other_settings.secret") },
		"truncated":       func() ([]byte, error) { return box.Open(sealed[:len(sealed)-1], testPurpose) },
		"too short":       func() ([]byte, error) { return box.Open(sealed[:5], testPurpose) },
		"nothing":         func() ([]byte, error) { return box.Open(nil, testPurpose) },
	} {
		if opened, err := open(); !errors.Is(err, ErrUnreadable) || opened != nil {
			t.Errorf("%s: %q, %v; want ErrUnreadable", name, opened, err)
		}
	}
}

func TestNewRefusesShortSecret(t *testing.T) {
	t.Parallel()
	if _, err := New("too short"); err == nil {
		t.Error("a short secret was accepted")
	}
}
