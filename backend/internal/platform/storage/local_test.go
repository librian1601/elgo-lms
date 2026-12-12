package storage

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"mime"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

const testSecret = "storage-unit-test-secret-32-chars!!"

// newTestStore returns a store whose root is a subdirectory of outside, so that
// tests can see whether anything escapes it.
func newTestStore(t *testing.T) (store *LocalStore, outside string) {
	t.Helper()
	outside = t.TempDir()
	store, err := NewLocal(filepath.Join(outside, "root"), testSecret)
	if err != nil {
		t.Fatalf("NewLocal: %v", err)
	}
	t.Cleanup(func() {
		if closeErr := store.Close(); closeErr != nil {
			t.Errorf("close: %v", closeErr)
		}
	})
	return store, outside
}

func put(t *testing.T, store *LocalStore, key, content string) {
	t.Helper()
	_, err := store.Put(t.Context(), key, strings.NewReader(content), int64(len(content)), "text/plain")
	if err != nil {
		t.Fatalf("Put %s: %v", key, err)
	}
}

func read(t *testing.T, store *LocalStore, key string) (string, ObjectInfo) {
	t.Helper()
	reader, info, err := store.Open(t.Context(), key)
	if err != nil {
		t.Fatalf("Open %s: %v", key, err)
	}
	content, err := io.ReadAll(reader)
	if err = errors.Join(err, reader.Close()); err != nil {
		t.Fatalf("read %s: %v", key, err)
	}
	return string(content), info
}

// files lists every file below dir.
func files(t *testing.T, dir string) []string {
	t.Helper()
	var found []string
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			found = append(found, path)
		}
		return err
	})
	if err != nil {
		t.Fatalf("walk: %v", err)
	}
	return found
}

func TestLocalPutOpenDelete(t *testing.T) {
	t.Parallel()
	store, root := newTestStore(t)
	const key = "courses/a/activities/b/file"

	info, err := store.Put(t.Context(), key, strings.NewReader("hello"), 5, "text/plain")
	if err != nil || info.Key != key || info.Size != 5 || info.ContentType != "text/plain" {
		t.Fatalf("Put = %+v, %v", info, err)
	}
	if content, got := read(t, store, key); content != "hello" || got.Size != 5 || got.ContentType != "text/plain" {
		t.Errorf("Open = %q, %+v", content, got)
	}

	put(t, store, key, "replaced")
	if content, _ := read(t, store, key); content != "replaced" {
		t.Errorf("after overwrite = %q", content)
	}
	if got := files(t, root); len(got) != 2 {
		t.Errorf("files = %v, want the object and its metadata only", got)
	}

	for range 2 { // deleting twice succeeds
		if err = store.Delete(t.Context(), key); err != nil {
			t.Fatalf("Delete: %v", err)
		}
	}
	if _, _, err = store.Open(t.Context(), key); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("Open after delete = %v, want ErrNotFound", err)
	}
	if got := files(t, root); len(got) != 0 {
		t.Errorf("files left behind: %v", got)
	}
}

func TestLocalMissingObjects(t *testing.T) {
	t.Parallel()
	store, _ := newTestStore(t)
	put(t, store, "dir/file", "x")

	for _, key := range []string{"missing", "dir", "dir/file/below"} {
		if _, _, err := store.Open(t.Context(), key); !errors.Is(err, apperr.ErrNotFound) {
			t.Errorf("Open(%q) = %v, want ErrNotFound", key, err)
		}
		if err := store.Delete(t.Context(), key); err != nil {
			t.Errorf("Delete(%q) = %v", key, err)
		}
	}
	if content, _ := read(t, store, "dir/file"); content != "x" {
		t.Errorf("content = %q", content)
	}
}

func TestLocalFailedPutKeepsNothing(t *testing.T) {
	t.Parallel()
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()

	tests := map[string]struct {
		ctx     context.Context
		content io.Reader
		size    int64
	}{
		"shorter than announced": {content: strings.NewReader("abc"), size: 10},
		"longer than announced":  {content: strings.NewReader("abcdef"), size: 3},
		"reader fails":           {content: iotest.ErrReader(io.ErrClosedPipe), size: 3},
		"cancelled":              {ctx: cancelled, content: strings.NewReader("abc"), size: 3},
		"negative size":          {content: strings.NewReader(""), size: -1},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			store, root := newTestStore(t)
			put(t, store, "existing", "old")
			ctx := tt.ctx
			if ctx == nil {
				ctx = t.Context()
			}

			if _, err := store.Put(ctx, "existing", tt.content, tt.size, "text/plain"); err == nil {
				t.Fatal("Put succeeded")
			}
			if content, _ := read(t, store, "existing"); content != "old" {
				t.Errorf("content = %q, want the old one", content)
			}
			if got := files(t, root); len(got) != 2 {
				t.Errorf("files = %v, want no temporary files", got)
			}
		})
	}
}

func TestLocalRejectsTraversal(t *testing.T) {
	t.Parallel()
	store, outside := newTestStore(t)
	secret := filepath.Join(outside, "secret")
	if err := os.WriteFile(secret, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}

	keys := []string{
		"", "..", "../secret", "a/../../secret", "a/..", "/etc/passwd", secret, `..\secret`, `a\..\..\secret`,
		"a//b", "a/", "./a", ".hidden", "a/.tmp-x", "a\x00b", "a b", "%2e%2e/secret", strings.Repeat("a", maxSegmentLen+1),
		strings.Repeat("a/", maxKeyLen),
	}
	for _, key := range keys {
		if _, err := store.Put(t.Context(), key, strings.NewReader("x"), 1, ""); !errors.Is(err, apperr.ErrValidation) {
			t.Errorf("Put(%q) = %v, want ErrValidation", key, err)
		}
		if _, _, err := store.Open(t.Context(), key); !errors.Is(err, apperr.ErrValidation) {
			t.Errorf("Open(%q) = %v, want ErrValidation", key, err)
		}
		if err := store.Delete(t.Context(), key); !errors.Is(err, apperr.ErrValidation) {
			t.Errorf("Delete(%q) = %v, want ErrValidation", key, err)
		}
		if _, err := store.SignDownloadURL(key, "a", time.Minute); !errors.Is(err, apperr.ErrValidation) {
			t.Errorf("SignDownloadURL(%q) = %v, want ErrValidation", key, err)
		}
	}
	if got := files(t, outside); len(got) != 1 || got[0] != secret {
		t.Errorf("files = %v, want only the untouched secret", got)
	}
}

// A symlink placed inside the root must not become a way out of it.
func TestLocalDoesNotFollowSymlinksOutside(t *testing.T) {
	t.Parallel()
	store, outside := newTestStore(t)
	if err := os.WriteFile(filepath.Join(outside, "secret"), []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(outside, "root", "escape")); err != nil {
		t.Fatal(err)
	}

	if reader, _, err := store.Open(t.Context(), "escape/secret"); err == nil {
		t.Errorf("Open through a symlink succeeded: %v", reader.Close())
	}
	if _, err := store.Put(t.Context(), "escape/planted", strings.NewReader("x"), 1, ""); err == nil {
		t.Error("Put through a symlink succeeded")
	}
	if err := store.Delete(t.Context(), "escape/secret"); err == nil {
		t.Error("Delete through a symlink succeeded")
	}
	content, err := os.ReadFile(filepath.Join(outside, "secret"))
	if err != nil || !bytes.Equal(content, []byte("secret")) {
		t.Errorf("secret = %q, %v", content, err)
	}
}

type signed struct {
	key, filename string
	expires       int64
	signature     string
}

func parseSigned(t *testing.T, raw string) signed {
	t.Helper()
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Path != DownloadPath || parsed.IsAbs() {
		t.Fatalf("url = %q, %v", raw, err)
	}
	query := parsed.Query()
	expires, err := strconv.ParseInt(query.Get("expires"), 10, 64)
	if err != nil {
		t.Fatalf("expires: %v", err)
	}
	return signed{query.Get("key"), query.Get("filename"), expires, query.Get("signature")}
}

func TestSignedDownloadURL(t *testing.T) {
	t.Parallel()
	store, _ := newTestStore(t)
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	store.now = func() time.Time { return now }

	raw, err := store.SignDownloadURL("courses/a/file", "../Silabus & RPS.pdf", time.Minute)
	if err != nil {
		t.Fatalf("SignDownloadURL: %v", err)
	}
	valid := parseSigned(t, raw)
	if valid.key != "courses/a/file" || valid.filename != "Silabus & RPS.pdf" || valid.expires != now.Unix()+60 {
		t.Fatalf("signed = %+v", valid)
	}
	other, err := NewLocal(t.TempDir(), "another-secret-with-32-characters!!!")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := other.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	other.now = store.now

	verify := func(s signed) bool { return store.VerifyDownloadURL(s.key, s.filename, s.expires, s.signature) }
	if !verify(valid) {
		t.Fatal("a fresh URL does not verify")
	}
	if other.VerifyDownloadURL(valid.key, valid.filename, valid.expires, valid.signature) {
		t.Error("verifies with another secret")
	}

	tampered := map[string]func(s *signed){
		"key":             func(s *signed) { s.key = "courses/a/other" },
		"filename":        func(s *signed) { s.filename = "evil.html" },
		"later expiry":    func(s *signed) { s.expires += 3600 },
		"empty signature": func(s *signed) { s.signature = "" },
		"not base64":      func(s *signed) { s.signature = "!!!" },
		"truncated":       func(s *signed) { s.signature = s.signature[:len(s.signature)-4] },
		"changed": func(s *signed) {
			s.signature = strings.Map(func(r rune) rune {
				if r == 'A' {
					return 'B'
				}
				return 'A'
			}, s.signature)
		},
		// Moving characters between the signed parts must not keep the signature.
		"shifted boundary": func(s *signed) { s.key, s.filename = s.key+"S", s.filename[1:] },
	}
	for name, change := range tampered {
		changed := valid
		change(&changed)
		if verify(changed) {
			t.Errorf("tampered %s verifies", name)
		}
	}

	now = now.Add(59 * time.Second)
	if !verify(valid) {
		t.Error("expired too early")
	}
	now = now.Add(time.Second)
	if verify(valid) {
		t.Error("an expired URL verifies")
	}

	for _, ttl := range []time.Duration{0, -time.Minute, time.Millisecond, MaxURLTTL + time.Second} {
		if _, err := store.SignDownloadURL("a", "a", ttl); !errors.Is(err, apperr.ErrValidation) {
			t.Errorf("ttl %s = %v, want ErrValidation", ttl, err)
		}
	}
}

func TestSanitizeFilename(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("ä", 300) + ".pdf"
	tests := map[string]string{
		"report.pdf":                "report.pdf",
		"/etc/passwd":               "passwd",
		`C:\Users\a\tugas.docx`:     "tugas.docx",
		"a\r\nSet-Cookie: x=1":      "aSet-Cookie: x=1",
		"gpj.\u202eexe":             "gpj.exe",
		"  spaced name.txt  ":       "spaced name.txt",
		"":                          "",
		"..":                        "",
		"folder/":                   "",
		"bad\xffbytes.txt":          "badbytes.txt",
		long:                        strings.Repeat("ä", maxFilenameRunes-4) + ".pdf",
		"Materi Kuliah – Bab 1.pdf": "Materi Kuliah – Bab 1.pdf",
	}
	for input, want := range tests {
		if got := SanitizeFilename(input); got != want {
			t.Errorf("SanitizeFilename(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestContentDisposition(t *testing.T) {
	t.Parallel()
	tests := map[string]string{
		`a "quoted"; name.pdf`: `a "quoted"; name.pdf`,
		"Bab – 1.pdf":          "Bab – 1.pdf",
		"x\r\ny.pdf":           "xy.pdf",
		"":                     fallbackFilename,
	}
	for input, want := range tests {
		header := ContentDisposition(input)
		if strings.ContainsAny(header, "\r\n") {
			t.Errorf("header of %q has a line break", input)
		}
		kind, params, err := mime.ParseMediaType(header)
		if err != nil || kind != "attachment" || params["filename"] != want {
			t.Errorf("ContentDisposition(%q) = %q (%v), want filename %q", input, header, err, want)
		}
	}
}

func TestNew(t *testing.T) {
	t.Parallel()

	if _, err := New(Options{Driver: DriverS3, S3: S3Options{Bucket: "b", Region: "r"}}); !errors.Is(err, apperr.ErrValidation) {
		t.Errorf("incomplete s3 = %v, want ErrValidation", err)
	}
	s3Store, err := New(Options{Driver: DriverS3, S3: S3Options{
		Bucket: "b", Region: "us-east-1", AccessKeyID: "AKIAEXAMPLE", SecretAccessKey: "secret",
	}})
	if err != nil {
		t.Fatalf("s3: %v", err)
	}
	if _, ok := s3Store.(SelfServed); ok {
		t.Error("the s3 store must not be self served")
	}
	if _, err = New(Options{Driver: "ftp"}); !errors.Is(err, apperr.ErrValidation) {
		t.Errorf("unknown driver = %v", err)
	}
	if _, err = New(Options{Driver: DriverLocal, LocalDir: t.TempDir(), SigningSecret: "short"}); !errors.Is(err, apperr.ErrValidation) {
		t.Errorf("short secret = %v", err)
	}
	store, err := New(Options{Driver: DriverLocal, LocalDir: t.TempDir(), SigningSecret: testSecret})
	if err != nil {
		t.Fatalf("local: %v", err)
	}
	if _, ok := store.(SelfServed); !ok {
		t.Error("the local store must be self served")
	}
}

func TestContentType(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct{ declared, filename, want string }{
		{"application/pdf", "a.pdf", "application/pdf"},
		{"", "a.pdf", "application/pdf"},
		{"application/octet-stream", "a.pdf", "application/pdf"},
		{"not a type\r\n", "a.unknown-extension", "application/octet-stream"},
		{"", "noextension", "application/octet-stream"},
	} {
		if got := ContentType(tt.declared, tt.filename); got != tt.want {
			t.Errorf("ContentType(%q, %q) = %q, want %q", tt.declared, tt.filename, got, tt.want)
		}
	}
}
