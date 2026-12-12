package iam

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"runtime"
	"strings"

	"golang.org/x/crypto/argon2"
)

// Argon2id parameters, the OWASP recommendation of 19 MiB and two passes.
const (
	argonMemoryKiB = 19 * 1024
	argonTime      = 2
	argonThreads   = 1
	argonSaltLen   = 16
	argonKeyLen    = 32

	// Upper bounds for stored hashes, so a corrupted row cannot exhaust the host.
	maxArgonMemoryKiB = 1 << 20
	maxArgonTime      = 16
)

var errMalformedHash = errors.New("iam: malformed password hash")

// hashSlots bounds concurrent hashing: each one costs CPU and 19 MiB, and a
// whole class may log in at the same moment.
var hashSlots = make(chan struct{}, runtime.GOMAXPROCS(0))

func argonKey(ctx context.Context, password string, salt []byte, time, memory uint32, threads uint8, keyLen uint32) ([]byte, error) {
	select {
	case hashSlots <- struct{}{}:
	case <-ctx.Done():
		return nil, fmt.Errorf("iam: wait for a hashing slot: %w", ctx.Err())
	}
	defer func() { <-hashSlots }()
	return argon2.IDKey([]byte(password), salt, time, memory, threads, keyLen), nil
}

// PasswordHasher returns an Argon2id hash in PHC string format.
type PasswordHasher func(ctx context.Context, password string) (string, error)

func hashPasswordWithParams(ctx context.Context, password string, timeCost, memoryKiB uint32, threads uint8) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("iam.HashPassword: %w", err)
	}
	key, err := argonKey(ctx, password, salt, timeCost, memoryKiB, threads, argonKeyLen)
	if err != nil {
		return "", fmt.Errorf("iam.HashPassword: %w", err)
	}
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, memoryKiB, timeCost, threads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

// HashPassword returns an Argon2id hash in PHC string format using OWASP
// production parameters (19 MiB memory, 2 passes, 1 thread).
func HashPassword(ctx context.Context, password string) (string, error) {
	return hashPasswordWithParams(ctx, password, argonTime, argonMemoryKiB, argonThreads)
}

// HashPasswordFastForTest returns a valid PHC-encoded Argon2id hash using
// minimal cost parameters (64 KiB memory, 1 pass, 1 thread) so high-volume
// test fixtures (such as 1,000-row CSV imports under -race) finish in seconds
// while still exercising real Argon2id encoding and VerifyPassword.
// Never use outside tests.
func HashPasswordFastForTest(ctx context.Context, password string) (string, error) {
	return hashPasswordWithParams(ctx, password, 1, 64, 1)
}

// VerifyPassword reports whether password matches the PHC encoded hash. It uses
// the parameters stored in the hash and compares in constant time.
func VerifyPassword(ctx context.Context, password, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" {
		return false, errMalformedHash
	}

	var version int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errMalformedHash
	}
	var memory, time uint32
	var threads uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &time, &threads); err != nil {
		return false, errMalformedHash
	}
	// argon2.IDKey panics on zero passes or threads.
	if memory > maxArgonMemoryKiB || time < 1 || time > maxArgonTime || threads < 1 {
		return false, errMalformedHash
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return false, errMalformedHash
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) < 16 || len(want) > 128 {
		return false, errMalformedHash
	}

	got, err := argonKey(ctx, password, salt, time, memory, threads, uint32(len(want))) // #nosec G115 -- length checked above
	if err != nil {
		return false, fmt.Errorf("iam.VerifyPassword: %w", err)
	}
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}

// generatedPasswordLen characters of generatedAlphabet carry 96 bits.
const generatedPasswordLen = 16

// generatedAlphabet leaves out characters that are easily confused when the
// password is read out or copied by hand: 0 O o 1 l I.
const generatedAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnpqrstuvwxyz23456789!#%+-=?@"

// generatePassword returns a random password from crypto/rand. It is never
// logged or stored: only its hash is.
func generatePassword() (string, error) {
	// Rejection sampling keeps every character equally likely.
	limit := 256 - 256%len(generatedAlphabet)
	out := make([]byte, 0, generatedPasswordLen)
	buf := make([]byte, 2*generatedPasswordLen)
	for len(out) < generatedPasswordLen {
		if _, err := rand.Read(buf); err != nil {
			return "", fmt.Errorf("iam.generatePassword: %w", err)
		}
		for _, b := range buf {
			if int(b) < limit && len(out) < generatedPasswordLen {
				out = append(out, generatedAlphabet[int(b)%len(generatedAlphabet)])
			}
		}
	}
	return string(out), nil
}
