package pkgserve

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/httpserver"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

const secret = "a-test-secret-of-at-least-32-characters"

var now = time.Date(2026, 12, 27, 8, 0, 0, 0, time.UTC)

func newSigner(t *testing.T, secret string) *Signer {
	t.Helper()
	signer, err := NewSigner(secret)
	if err != nil {
		t.Fatalf("NewSigner: %v", err)
	}
	return signer
}

func testClaims() Claims {
	return Claims{
		Kind: "imscp", ActivityID: uuid.New(), RevisionID: uuid.New(), UserID: uuid.New(), ExpiresAt: now.Add(TokenTTL),
	}
}

func sign(t *testing.T, signer *Signer, claims Claims) string {
	t.Helper()
	token, err := signer.Sign(claims)
	if err != nil {
		t.Fatalf("Sign: %v", err)
	}
	return token
}

func TestTokens(t *testing.T) {
	t.Parallel()
	signer, claims := newSigner(t, secret), testClaims()
	token := sign(t, signer, claims)
	if strings.ContainsAny(token, "/?#%. ") {
		t.Errorf("token %q is not a plain path segment", token)
	}
	if got, err := signer.Verify(token, now); err != nil || got != claims {
		t.Fatalf("Verify = %+v, %v, want %+v", got, err, claims)
	}
	if _, err := signer.Verify(token, claims.ExpiresAt); !errors.Is(err, ErrExpiredToken) {
		t.Errorf("Verify at the expiry = %v, want %v", err, ErrExpiredToken)
	}
	if _, err := newSigner(t, secret+"x").Verify(token, now); !errors.Is(err, ErrInvalidToken) {
		t.Errorf("Verify with another secret = %v, want %v", err, ErrInvalidToken)
	}

	// Changing any byte breaks the signature.
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		t.Fatalf("decode: %v", err)
	}
	for i := range raw {
		raw[i] ^= 1
		if _, err = signer.Verify(base64.RawURLEncoding.EncodeToString(raw), now); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("Verify with byte %d changed = %v, want %v", i, err, ErrInvalidToken)
		}
		raw[i] ^= 1
	}
	for _, bad := range []string{"", "x", "!!!", token[:len(token)-2], token + "AA"} {
		if _, err = signer.Verify(bad, now); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("Verify(%q) = %v, want %v", bad, err, ErrInvalidToken)
		}
	}
	if _, err = signer.Sign(Claims{Kind: strings.Repeat("k", 33)}); !errors.Is(err, apperr.ErrValidation) {
		t.Errorf("Sign with a long kind = %v", err)
	}
	if _, err = NewSigner("short"); !errors.Is(err, apperr.ErrValidation) {
		t.Errorf("NewSigner(short) = %v", err)
	}
}

type mapSource struct {
	revision uuid.UUID
	files    pkgzip.StoredFiles
}

func (s mapSource) PackageFile(_ context.Context, claims Claims, name string) (pkgzip.StoredFile, error) {
	file, found := s.files[name]
	if !found || claims.RevisionID != s.revision {
		return pkgzip.StoredFile{}, apperr.ErrNotFound
	}
	return file, nil
}

// streamStore hides that the files of the local store can seek, like S3.
type streamStore struct{ storage.Store }

func (s streamStore) OpenRange(ctx context.Context, key string, offset int64) (io.ReadCloser, error) {
	content, _, err := s.Open(ctx, key)
	if err != nil {
		return nil, err
	}
	_, err = io.CopyN(io.Discard, content, offset)
	return struct {
		io.Reader
		io.Closer
	}{content, content}, err
}

func testHandler(t *testing.T, wrap func(storage.Store) storage.Store) (h *Handler, claims Claims, token string) {
	t.Helper()
	local, err := storage.NewLocal(t.TempDir(), secret)
	if err != nil {
		t.Fatalf("storage.NewLocal: %v", err)
	}
	stored := pkgzip.StoredFiles{}
	for name, body := range map[string]string{
		"index.html": "<p>page</p>", "css/s.css": "p{}", "unit 1/Übung.html": "<p>unit</p>", "v.mp4": "0123456789",
	} {
		key := uuid.NewString()
		if _, err = local.Put(t.Context(), key, strings.NewReader(body), int64(len(body)), ""); err != nil {
			t.Fatalf("Put: %v", err)
		}
		stored[name] = pkgzip.StoredFile{Key: key, Size: int64(len(body)), ContentType: pkgzip.ContentType(name)}
	}
	claims = testClaims()
	h = NewHandler(Options{
		Signer: newSigner(t, secret), Sources: map[string]Source{"imscp": mapSource{claims.RevisionID, stored}},
		Files: wrap(local), FrontendOrigin: "http://localhost:5173", Logger: slog.New(slog.DiscardHandler),
	})
	h.now = func() time.Time { return now }
	return h, claims, sign(t, h.signer, claims)
}

func get(t *testing.T, h http.Handler, target string, header ...string) *httptest.ResponseRecorder {
	t.Helper()
	router := httpserver.NewRouter(slog.New(slog.DiscardHandler), "http://localhost:5173")
	router.Method(http.MethodGet, Route, h)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, target, nil)
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func wantSecured(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	policy := rec.Header().Get("Content-Security-Policy")
	for _, directive := range []string{
		"default-src 'self'", "script-src 'self' 'unsafe-inline'", "connect-src 'none'", "object-src 'none'",
		"base-uri 'self'", "form-action 'none'", "sandbox allow-scripts allow-forms", "frame-ancestors 'self' http://localhost:5173",
	} {
		if !strings.Contains(policy+";", directive+";") {
			t.Errorf("Content-Security-Policy %q lacks %q", policy, directive)
		}
	}
	if strings.Contains(policy, "allow-same-origin") {
		t.Errorf("Content-Security-Policy %q gives the package an origin", policy)
	}
	for name, want := range map[string]string{
		"X-Content-Type-Options": "nosniff", "Referrer-Policy": "no-referrer", "Access-Control-Allow-Credentials": "",
	} {
		if got := rec.Header().Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func TestHandlerServesFiles(t *testing.T) {
	t.Parallel()
	for name, wrap := range map[string]func(storage.Store) storage.Store{
		"seekable store":  func(s storage.Store) storage.Store { return s },
		"streaming store": func(s storage.Store) storage.Store { return streamStore{s} },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h, _, token := testHandler(t, wrap)

			// The application's own origin gets no credentialed access either.
			page := get(t, h, BasePath(token)+"index.html", "Origin", "http://localhost:5173")
			wantSecured(t, page)
			if page.Code != http.StatusOK || page.Body.String() != "<p>page</p>" ||
				page.Header().Get("Content-Type") != "text/html; charset=utf-8" ||
				page.Header().Get("Cross-Origin-Resource-Policy") != "same-origin" ||
				page.Header().Get("Access-Control-Allow-Origin") != "" ||
				page.Header().Get("Cache-Control") != "private, max-age=600" {
				t.Errorf("page = %d %q %v", page.Code, page.Body, page.Header())
			}

			// An opaque origin loads these as cross-origin requests.
			style := get(t, h, BasePath(token)+"css/s.css", "Origin", "null")
			wantSecured(t, style)
			if style.Code != http.StatusOK || style.Body.String() != "p{}" ||
				style.Header().Get("Cross-Origin-Resource-Policy") != "cross-origin" ||
				style.Header().Get("Access-Control-Allow-Origin") != "*" {
				t.Errorf("style sheet = %d %q %v", style.Code, style.Body, style.Header())
			}
			if unit := get(t, h, BasePath(token)+"unit%201/%C3%9Cbung.html?q=1"); unit.Code != http.StatusOK || unit.Body.String() != "<p>unit</p>" {
				t.Errorf("escaped path = %d %q", unit.Code, unit.Body)
			}

			part := get(t, h, BasePath(token)+"v.mp4", "Range", "bytes=3-5")
			if part.Code != http.StatusPartialContent || part.Body.String() != "345" || part.Header().Get("Content-Range") != "bytes 3-5/10" {
				t.Errorf("range = %d %q %v", part.Code, part.Body, part.Header())
			}
			cached := get(t, h, BasePath(token)+"css/s.css", "If-None-Match", style.Header().Get("ETag"))
			if cached.Code != http.StatusNotModified {
				t.Errorf("with ETag = %d", cached.Code)
			}
		})
	}
}

func TestHandlerRefuses(t *testing.T) {
	t.Parallel()
	h, claims, token := testHandler(t, func(s storage.Store) storage.Store { return s })
	change := func(edit func(*Claims)) string {
		changed := claims
		edit(&changed)
		return sign(t, h.signer, changed)
	}
	for name, tt := range map[string]struct {
		target string
		status int
	}{
		"forged token":      {BasePath(sign(t, newSigner(t, secret+"x"), claims)) + "index.html", http.StatusForbidden},
		"garbage token":     {"/pkg/token/index.html", http.StatusForbidden},
		"expired token":     {BasePath(change(func(c *Claims) { c.ExpiresAt = now })) + "index.html", http.StatusForbidden},
		"other revision":    {BasePath(change(func(c *Claims) { c.RevisionID = uuid.New() })) + "index.html", http.StatusNotFound},
		"other kind":        {BasePath(change(func(c *Claims) { c.Kind = "scorm" })) + "index.html", http.StatusNotFound},
		"missing file":      {BasePath(token) + "nope.html", http.StatusNotFound},
		"no file":           {BasePath(token), http.StatusNotFound},
		"traversal":         {BasePath(token) + "css/../index.html", http.StatusNotFound},
		"escaped traversal": {BasePath(token) + "..%2f..%2fetc%2fpasswd", http.StatusNotFound},
		"escaped dots":      {BasePath(token) + "%2e%2e/index.html", http.StatusNotFound},
		"backslash":         {BasePath(token) + "..%5cindex.html", http.StatusNotFound},
		"absolute":          {BasePath(token) + "/index.html", http.StatusNotFound},
		"unclean":           {BasePath(token) + "css//s.css", http.StatusNotFound},
		"null byte":         {BasePath(token) + "index.html%00.css", http.StatusNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			rec := get(t, h, tt.target)
			if rec.Code != tt.status {
				t.Errorf("status = %d, want %d", rec.Code, tt.status)
			}
			if strings.Contains(rec.Body.String(), "<") || rec.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
				t.Errorf("body = %q (%s), want plain text", rec.Body, rec.Header().Get("Content-Type"))
			}
			wantSecured(t, rec)
		})
	}
}
