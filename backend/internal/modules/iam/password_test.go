package iam

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestPassword(t *testing.T) {
	t.Parallel()

	encoded, err := HashPassword(t.Context(), "correct horse")
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	if !strings.HasPrefix(encoded, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Errorf("not a PHC argon2id string: %s", encoded)
	}
	again, err := HashPassword(t.Context(), "correct horse")
	if err != nil || again == encoded {
		t.Errorf("salt is not random: %v", err)
	}

	tests := []struct {
		name, password string
		want           bool
	}{
		{"match", "correct horse", true},
		{"wrong", "battery staple", false},
		{"case differs", "Correct horse", false},
		{"empty", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := VerifyPassword(t.Context(), tt.password, encoded)
			if err != nil || got != tt.want {
				t.Errorf("VerifyPassword = %v, %v; want %v", got, err, tt.want)
			}
		})
	}
}

func TestVerifyPasswordMalformedHash(t *testing.T) {
	t.Parallel()

	const salt, key = "c2FsdHNhbHRzYWx0c2FsdA", "a2V5a2V5a2V5a2V5a2V5a2V5"
	tests := map[string]string{
		"empty":        "",
		"bcrypt":       "$2a$10$abcdefghijklmnopqrstuv",
		"argon2i":      "$argon2i$v=19$m=19456,t=2,p=1$" + salt + "$" + key,
		"old version":  "$argon2id$v=16$m=19456,t=2,p=1$" + salt + "$" + key,
		"zero passes":  "$argon2id$v=19$m=19456,t=0,p=1$" + salt + "$" + key,
		"zero threads": "$argon2id$v=19$m=19456,t=2,p=0$" + salt + "$" + key,
		"huge memory":  "$argon2id$v=19$m=4294967295,t=2,p=1$" + salt + "$" + key,
		"bad salt":     "$argon2id$v=19$m=19456,t=2,p=1$!!$" + key,
		"empty key":    "$argon2id$v=19$m=19456,t=2,p=1$" + salt + "$",
	}
	for name, encoded := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			ok, err := VerifyPassword(t.Context(), "x", encoded)
			if ok || !errors.Is(err, errMalformedHash) {
				t.Errorf("VerifyPassword = %v, %v", ok, err)
			}
		})
	}
}

func TestHashPasswordFastForTest(t *testing.T) {
	t.Parallel()

	encoded, err := HashPasswordFastForTest(t.Context(), "fixture-secret")
	if err != nil {
		t.Fatalf("HashPasswordFastForTest: %v", err)
	}
	if !strings.HasPrefix(encoded, "$argon2id$v=19$m=64,t=1,p=1$") {
		t.Errorf("unexpected test PHC argon2id prefix: %s", encoded)
	}
	again, err := HashPasswordFastForTest(t.Context(), "fixture-secret")
	if err != nil || again == encoded {
		t.Errorf("salt is not random: %v", err)
	}
	ok, err := VerifyPassword(t.Context(), "fixture-secret", encoded)
	if err != nil || !ok {
		t.Errorf("VerifyPassword(match) = %v, %v; want true, nil", ok, err)
	}
	ok, err = VerifyPassword(t.Context(), "wrong-secret", encoded)
	if err != nil || ok {
		t.Errorf("VerifyPassword(wrong) = %v, %v; want false, nil", ok, err)
	}
}

func TestHashPasswordStopsWaitingWhenCancelled(t *testing.T) {
	// Not parallel: it occupies every hashing slot.
	for range cap(hashSlots) {
		hashSlots <- struct{}{}
	}
	defer func() {
		for range cap(hashSlots) {
			<-hashSlots
		}
	}()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := HashPassword(ctx, "x"); !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v", err)
	}
}
