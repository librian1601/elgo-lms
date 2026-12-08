package storage

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"net/url"
	"strconv"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

const (
	minSigningSecretLen = 32
	// signingPurpose separates this use of a secret from any other, so that the
	// server may share one secret between access tokens and download URLs.
	signingPurpose = "elgo-lms/storage/download-url/v1"
)

// signer creates and checks the HMAC-SHA256 of download URLs.
type signer struct {
	key []byte
}

func newSigner(secret string) (signer, error) {
	if len(secret) < minSigningSecretLen {
		return signer{}, fmt.Errorf("storage: signing secret must be at least %d characters: %w",
			minSigningSecretLen, apperr.ErrValidation)
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(signingPurpose))
	return signer{key: mac.Sum(nil)}, nil
}

// sum covers every part of a URL. The lengths keep two different pairs of key
// and filename from producing the same message.
func (s signer) sum(key, filename string, expires int64) []byte {
	mac := hmac.New(sha256.New, s.key)
	mac.Write(fmt.Appendf(nil, "%d:%s%d:%s%d", len(key), key, len(filename), filename, expires))
	return mac.Sum(nil)
}

func (s signer) downloadURL(key, filename string, expires time.Time) string {
	unix := expires.Unix()
	return DownloadPath + "?" + url.Values{
		"key":       {key},
		"filename":  {filename},
		"expires":   {strconv.FormatInt(unix, 10)},
		"signature": {base64.RawURLEncoding.EncodeToString(s.sum(key, filename, unix))},
	}.Encode()
}

func (s signer) verify(key, filename string, expires int64, signature string, now time.Time) bool {
	given, err := base64.RawURLEncoding.Strict().DecodeString(signature)
	if err != nil {
		return false
	}
	// Compared in constant time before the expiry is considered.
	return hmac.Equal(given, s.sum(key, filename, expires)) && now.Unix() < expires
}
