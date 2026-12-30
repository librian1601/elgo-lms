package opsbackup

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"

	"github.com/librian1601/elgo-lms/backend/internal/platform/config"
)

// Redacted stands in for every secret of a redacted elgo.yaml.
const Redacted = "***REDACTED***"

// MinPassphraseLen is the least number of characters of a passphrase: an archive
// can be attacked offline for as long as it exists.
const MinPassphraseLen = 12

// redactConfig returns elgo.yaml without its secrets. Empty values stay empty,
// so that a reader sees which ones were set.
func redactConfig(raw []byte) ([]byte, error) {
	file, err := config.ParseFile(raw)
	if err != nil {
		return nil, fmt.Errorf("parse elgo.yaml: %w", err)
	}
	for _, secret := range []*string{
		&file.Redis.Password, &file.JWT.Secret, &file.Storage.SigningSecret, &file.Storage.S3.SecretAccessKey,
	} {
		if *secret != "" {
			*secret = Redacted
		}
	}
	file.Database.URL = redactConnection(file.Database.URL)
	file.Storage.S3.Endpoint = redactConnection(file.Storage.S3.Endpoint)
	return config.EncodeFile(file)
}

// passwordSetting finds the password of a connection string of the form
// "host=… password=…", quoted or not.
var passwordSetting = regexp.MustCompile(`(?i)((?:ssl)?password\s*=\s*)('(?:[^'\\]|\\.)*'|\S+)`)

// redactConnection removes the passwords of a URL or of a list of settings.
func redactConnection(raw string) string {
	if raw == "" {
		return ""
	}
	if !strings.Contains(raw, "://") {
		return passwordSetting.ReplaceAllLiteralString(raw, "password="+Redacted)
	}
	u, err := url.Parse(raw)
	if err != nil {
		return Redacted
	}
	// The marker holds characters that a URL would escape.
	const marker = "REDACTED-MARKER"
	if u.User != nil {
		if _, set := u.User.Password(); set {
			u.User = url.UserPassword(u.User.Username(), marker)
		}
	}
	query := u.Query()
	for key := range query {
		if strings.Contains(strings.ToLower(key), "password") {
			query.Set(key, marker)
		}
	}
	if len(query) > 0 {
		u.RawQuery = query.Encode()
	}
	return strings.ReplaceAll(u.String(), marker, Redacted)
}

// ---- encryption ----

// sealedConfig is elgo.yaml.enc. Everything but the ciphertext is authenticated
// as additional data.
type sealedConfig struct {
	Format     string    `json:"format"`
	Version    int       `json:"version"`
	KDF        kdfParams `json:"kdf"`
	Cipher     string    `json:"cipher"`
	Nonce      []byte    `json:"nonce"`
	Ciphertext []byte    `json:"ciphertext,omitempty"`
}

type kdfParams struct {
	Name      string `json:"name"`
	Time      uint32 `json:"time"`
	MemoryKiB uint32 `json:"memory_kib"`
	Threads   uint8  `json:"threads"`
	Salt      []byte `json:"salt"`
}

const (
	sealedFormat  = "elgo-encrypted-config"
	sealedVersion = 1
	kdfName       = "argon2id"
	cipherName    = "aes-256-gcm"

	kdfTime      = 3
	kdfMemoryKiB = 64 * 1024
	kdfThreads   = 4
	saltLen      = 16
	keyLen       = 32

	// What restore accepts, so that an archive cannot exhaust the machine.
	maxKDFTime      = 16
	maxKDFMemoryKiB = 1024 * 1024
)

func checkPassphrase(passphrase string) error {
	if utf8.RuneCountInString(passphrase) < MinPassphraseLen {
		return fmt.Errorf("%w: it needs at least %d characters", ErrPassphrase, MinPassphraseLen)
	}
	return nil
}

func encryptConfig(raw []byte, passphrase string) ([]byte, error) {
	if err := checkPassphrase(passphrase); err != nil {
		return nil, err
	}
	sealed := sealedConfig{
		Format: sealedFormat, Version: sealedVersion, Cipher: cipherName,
		KDF: kdfParams{Name: kdfName, Time: kdfTime, MemoryKiB: kdfMemoryKiB, Threads: kdfThreads, Salt: make([]byte, saltLen)},
	}
	if _, err := rand.Read(sealed.KDF.Salt); err != nil {
		return nil, fmt.Errorf("encrypt elgo.yaml: %w", err)
	}
	aead, err := sealed.KDF.cipher(passphrase)
	if err != nil {
		return nil, err
	}
	sealed.Nonce = make([]byte, aead.NonceSize())
	if _, err = rand.Read(sealed.Nonce); err != nil {
		return nil, fmt.Errorf("encrypt elgo.yaml: %w", err)
	}
	header, err := json.Marshal(sealed)
	if err != nil {
		return nil, fmt.Errorf("encrypt elgo.yaml: %w", err)
	}
	sealed.Ciphertext = aead.Seal(nil, sealed.Nonce, raw, header)
	encoded, err := json.MarshalIndent(sealed, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encrypt elgo.yaml: %w", err)
	}
	return append(encoded, '\n'), nil
}

func decryptConfig(encoded []byte, passphrase string) ([]byte, error) {
	if passphrase == "" {
		return nil, fmt.Errorf("%w: elgo.yaml is encrypted", ErrPassphrase)
	}
	var sealed sealedConfig
	if err := decodeStrict(encryptedConfigPath, encoded, &sealed); err != nil {
		return nil, err
	}
	kdf := sealed.KDF
	if sealed.Format != sealedFormat || sealed.Version != sealedVersion || sealed.Cipher != cipherName || kdf.Name != kdfName ||
		kdf.Time < 1 || kdf.Time > maxKDFTime || kdf.Threads < 1 || kdf.MemoryKiB > maxKDFMemoryKiB || len(kdf.Salt) < saltLen {
		return nil, archiveErrorf("%s is encrypted in an unknown way", encryptedConfigPath)
	}
	aead, err := kdf.cipher(passphrase)
	if err != nil {
		return nil, err
	}
	if len(sealed.Nonce) != aead.NonceSize() {
		return nil, archiveErrorf("%s has a malformed nonce", encryptedConfigPath)
	}
	ciphertext := sealed.Ciphertext
	sealed.Ciphertext = nil
	header, err := json.Marshal(sealed)
	if err != nil {
		return nil, fmt.Errorf("decrypt elgo.yaml: %w", err)
	}
	raw, err := aead.Open(nil, sealed.Nonce, ciphertext, header)
	if err != nil {
		// Authentication fails alike for a wrong key and for a changed file.
		return nil, fmt.Errorf("%w: elgo.yaml cannot be decrypted with it", ErrPassphrase)
	}
	return raw, nil
}

func (k kdfParams) cipher(passphrase string) (cipher.AEAD, error) {
	block, err := aes.NewCipher(argon2.IDKey([]byte(passphrase), k.Salt, k.Time, k.MemoryKiB, k.Threads, keyLen))
	if err != nil {
		return nil, fmt.Errorf("derive the key: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("derive the key: %w", err)
	}
	return aead, nil
}
