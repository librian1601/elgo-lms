package storage

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/iotest"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

type fakeS3Object struct {
	data        []byte
	contentType string
	modifiedAt  time.Time
}

type fakeS3Server struct {
	mu      sync.Mutex
	buckets map[string]map[string]fakeS3Object
	// Optional failure hooks per operation ("head_bucket", "put_object", "get_object", "delete_object").
	failOp     map[string]fakeS3Failure
	delay      time.Duration
	lastReqLog []string
	server     *httptest.Server
}

type fakeS3Failure struct {
	status int
	code   string
}

func newFakeS3Server(t *testing.T, buckets ...string) *fakeS3Server {
	t.Helper()
	f := &fakeS3Server{
		buckets: map[string]map[string]fakeS3Object{},
		failOp:  map[string]fakeS3Failure{},
	}
	for _, b := range buckets {
		f.buckets[b] = map[string]fakeS3Object{}
	}
	f.server = httptest.NewServer(http.HandlerFunc(f.serveHTTP))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeS3Server) setFailure(op string, status int, code string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failOp[op] = fakeS3Failure{status: status, code: code}
}

func (f *fakeS3Server) snapshotKeys(bucket string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	objs := f.buckets[bucket]
	keys := make([]string, 0, len(objs))
	for k := range objs {
		keys = append(keys, k)
	}
	return keys
}

func writeS3Error(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(status)
	body := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?><Error><Code>%s</Code><Message>%s</Message></Error>`, code, message)
	if _, err := io.WriteString(w, body); err != nil {
		return
	}
}

func (f *fakeS3Server) serveHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	delay := f.delay
	f.mu.Unlock()
	if delay > 0 {
		select {
		case <-time.After(delay):
		case <-r.Context().Done():
			return
		}
	}

	trimmed := strings.TrimPrefix(r.URL.Path, "/")
	bucket, key, hasKey := strings.Cut(trimmed, "/")

	f.mu.Lock()
	defer f.mu.Unlock()

	f.lastReqLog = append(f.lastReqLog, r.Method+" "+r.URL.Path)

	// Bucket-level HeadBucket: HEAD /{bucket}
	if r.Method == http.MethodHead && (!hasKey || key == "") {
		if fail, ok := f.failOp["head_bucket"]; ok {
			writeS3Error(w, fail.status, fail.code, fail.code)
			return
		}
		if _, exists := f.buckets[bucket]; !exists {
			writeS3Error(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist")
			return
		}
		w.WriteHeader(http.StatusOK)
		return
	}

	objs, exists := f.buckets[bucket]
	if !exists {
		writeS3Error(w, http.StatusNotFound, "NoSuchBucket", "The specified bucket does not exist")
		return
	}

	switch r.Method {
	case http.MethodPut:
		if fail, ok := f.failOp["put_object"]; ok {
			writeS3Error(w, fail.status, fail.code, fail.code)
			return
		}
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			writeS3Error(w, http.StatusBadRequest, "IncompleteBody", "incomplete upload body")
			return
		}
		if r.ContentLength >= 0 && int64(len(raw)) != r.ContentLength {
			writeS3Error(w, http.StatusBadRequest, "IncompleteBody", "content length mismatch")
			return
		}
		ct := r.Header.Get("Content-Type")
		if ct == "" {
			ct = defaultContentType
		}
		objs[key] = fakeS3Object{
			data:        raw,
			contentType: ct,
			modifiedAt:  time.Now().UTC().Truncate(time.Second),
		}
		w.Header().Set("ETag", `"fake-etag"`)
		w.WriteHeader(http.StatusOK)

	case http.MethodGet, http.MethodHead:
		if fail, ok := f.failOp["get_object"]; ok {
			writeS3Error(w, fail.status, fail.code, fail.code)
			return
		}
		obj, ok := objs[key]
		if !ok {
			writeS3Error(w, http.StatusNotFound, "NoSuchKey", "The specified key does not exist.")
			return
		}
		// Only the open-ended form that OpenRange sends.
		if spec, ranged := strings.CutPrefix(r.Header.Get("Range"), "bytes="); ranged {
			from, err := strconv.Atoi(strings.TrimSuffix(spec, "-"))
			if err != nil || from >= len(obj.data) {
				writeS3Error(w, http.StatusRequestedRangeNotSatisfiable, "InvalidRange", "invalid range")
				return
			}
			obj.data = obj.data[from:]
		}
		w.Header().Set("Content-Type", obj.contentType)
		w.Header().Set("Content-Length", fmt.Sprintf("%d", len(obj.data)))
		w.Header().Set("Last-Modified", obj.modifiedAt.UTC().Format(http.TimeFormat))
		if disp := r.URL.Query().Get("response-content-disposition"); disp != "" {
			w.Header().Set("Content-Disposition", disp)
		}
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodGet {
			if _, err := w.Write(obj.data); err != nil {
				return
			}
		}

	case http.MethodDelete:
		if fail, ok := f.failOp["delete_object"]; ok {
			writeS3Error(w, fail.status, fail.code, fail.code)
			return
		}
		delete(objs, key)
		w.WriteHeader(http.StatusNoContent)

	default:
		writeS3Error(w, http.StatusMethodNotAllowed, "MethodNotAllowed", "unsupported")
	}
}

func newTestS3Store(t *testing.T, srv *fakeS3Server, prefix string) *S3Store {
	t.Helper()
	store, err := NewS3(S3Options{
		Endpoint:        srv.server.URL,
		Region:          "us-east-1",
		Bucket:          "elgo-test",
		AccessKeyID:     "AKIAEXAMPLE123",
		SecretAccessKey: "super-secret-s3-key-never-leak",
		Prefix:          prefix,
		ForcePathStyle:  true,
		HTTPClient:      srv.server.Client(),
	})
	if err != nil {
		t.Fatalf("NewS3: %v", err)
	}
	return store
}

func TestS3PutOpenDeleteWithPrefix(t *testing.T) {
	t.Parallel()
	srv := newFakeS3Server(t, "elgo-test")
	store := newTestS3Store(t, srv, "/campus/uploads/")
	const key = "courses/c1/activities/a1/notes.txt"

	info, err := store.Put(t.Context(), key, strings.NewReader("hello s3"), 8, "text/plain")
	if err != nil || info.Key != key || info.Size != 8 || info.ContentType != "text/plain" {
		t.Fatalf("Put = %+v, %v", info, err)
	}

	// Verify prefix normalization placed the object under campus/uploads/<key>.
	keys := srv.snapshotKeys("elgo-test")
	if len(keys) != 1 || keys[0] != "campus/uploads/"+key {
		t.Fatalf("stored bucket keys = %v, want [campus/uploads/%s]", keys, key)
	}

	reader, gotInfo, err := store.Open(t.Context(), key)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	data, readErr := io.ReadAll(reader)
	if closeErr := errors.Join(readErr, reader.Close()); closeErr != nil {
		t.Fatalf("read/close: %v", closeErr)
	}
	if string(data) != "hello s3" || gotInfo.Key != key || gotInfo.Size != 8 || gotInfo.ContentType != "text/plain" {
		t.Errorf("Open = %q, %+v", string(data), gotInfo)
	}

	// Overwrite object and test zero-byte upload too.
	if _, err = store.Put(t.Context(), key, strings.NewReader(""), 0, ""); err != nil {
		t.Fatalf("zero Put: %v", err)
	}
	reader, gotInfo, err = store.Open(t.Context(), key)
	if err != nil {
		t.Fatalf("Open empty: %v", err)
	}
	data, readErr = io.ReadAll(reader)
	if closeErr := errors.Join(readErr, reader.Close()); closeErr != nil {
		t.Fatalf("read empty: %v", closeErr)
	}
	if len(data) != 0 || gotInfo.ContentType != defaultContentType {
		t.Errorf("empty object = %q, %+v", string(data), gotInfo)
	}

	// Deleting twice succeeds (idempotent).
	for range 2 {
		if err = store.Delete(t.Context(), key); err != nil {
			t.Fatalf("Delete: %v", err)
		}
	}
	if _, _, err = store.Open(t.Context(), key); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("Open after delete = %v, want ErrNotFound", err)
	}
}

func TestS3PutSizeValidationAndErrors(t *testing.T) {
	t.Parallel()
	srv := newFakeS3Server(t, "elgo-test")
	store := newTestS3Store(t, srv, "")

	if _, err := store.Put(t.Context(), "existing", strings.NewReader("old"), 3, "text/plain"); err != nil {
		t.Fatalf("seed Put: %v", err)
	}

	cancelled, cancel := context.WithCancel(t.Context())
	cancel()

	tests := []struct {
		name    string
		ctx     context.Context
		content io.Reader
		size    int64
		wantVal bool
	}{
		{name: "shorter than announced", content: strings.NewReader("ab"), size: 5, wantVal: true},
		{name: "longer than announced", content: strings.NewReader("abcdef"), size: 3, wantVal: true},
		{name: "zero size with extra bytes", content: strings.NewReader("x"), size: 0, wantVal: true},
		{name: "negative size", content: strings.NewReader(""), size: -1, wantVal: true},
		{name: "reader error", content: iotest.ErrReader(io.ErrClosedPipe), size: 3},
		{name: "cancelled context", ctx: cancelled, content: strings.NewReader("abc"), size: 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := tt.ctx
			if ctx == nil {
				ctx = t.Context()
			}
			_, err := store.Put(ctx, "existing", tt.content, tt.size, "text/plain")
			if err == nil {
				t.Fatal("Put succeeded, want error")
			}
			if tt.wantVal && !errors.Is(err, apperr.ErrValidation) {
				t.Errorf("err = %v, want ErrValidation", err)
			}
			// Existing object remains intact.
			r, _, openErr := store.Open(t.Context(), "existing")
			if openErr != nil {
				t.Fatalf("Open existing: %v", openErr)
			}
			body, readErr := io.ReadAll(r)
			if closeErr := errors.Join(readErr, r.Close()); closeErr != nil {
				t.Fatalf("read existing: %v", closeErr)
			}
			if !bytes.Equal(body, []byte("old")) {
				t.Errorf("existing object = %q, want old", string(body))
			}
		})
	}
}

func TestS3RejectsTraversalAndInvalidOptions(t *testing.T) {
	t.Parallel()
	srv := newFakeS3Server(t, "elgo-test")
	store := newTestS3Store(t, srv, "")

	for _, badKey := range []string{"", "..", "../secret", "a/../../b", "/abs", ".hidden", "a//b"} {
		if _, err := store.Put(t.Context(), badKey, strings.NewReader("x"), 1, ""); !errors.Is(err, apperr.ErrValidation) {
			t.Errorf("Put(%q) = %v, want ErrValidation", badKey, err)
		}
		if _, _, err := store.Open(t.Context(), badKey); !errors.Is(err, apperr.ErrValidation) {
			t.Errorf("Open(%q) = %v, want ErrValidation", badKey, err)
		}
		if err := store.Delete(t.Context(), badKey); !errors.Is(err, apperr.ErrValidation) {
			t.Errorf("Delete(%q) = %v, want ErrValidation", badKey, err)
		}
		if _, err := store.SignDownloadURL(badKey, "doc.pdf", time.Minute); !errors.Is(err, apperr.ErrValidation) {
			t.Errorf("SignDownloadURL(%q) = %v, want ErrValidation", badKey, err)
		}
	}

	for _, badPrefix := range []string{"../escape", "a/../b", "a//b", ".dot", "a/.dot", "has space"} {
		if _, err := NormalizePrefix(badPrefix); !errors.Is(err, apperr.ErrValidation) {
			t.Errorf("NormalizePrefix(%q) = %v, want ErrValidation", badPrefix, err)
		}
	}

	badOpts := []S3Options{
		{Region: "us-east-1", AccessKeyID: "k", SecretAccessKey: "s"},                               // missing bucket
		{Bucket: "b", Region: "us-east-1", SecretAccessKey: "s"},                                    // missing access key
		{Bucket: "b", Region: "us-east-1", AccessKeyID: "k"},                                        // missing secret
		{Bucket: "b", Endpoint: "ftp://s3.local", AccessKeyID: "k", SecretAccessKey: "s"},           // bad scheme
		{Bucket: "b", Endpoint: "https://user:pw@s3.local", AccessKeyID: "k", SecretAccessKey: "s"}, // credentials in URL
		{Bucket: "b", Region: "us east", AccessKeyID: "k", SecretAccessKey: "s"},                    // invalid region
		{Bucket: "b", Prefix: "../bad", AccessKeyID: "k", SecretAccessKey: "s"},                     // traversal prefix
	}
	for i, opts := range badOpts {
		if _, err := NewS3(opts); !errors.Is(err, apperr.ErrValidation) {
			t.Errorf("badOpts[%d] = %v, want ErrValidation", i, err)
		}
	}
}

func TestS3SignDownloadURL(t *testing.T) {
	t.Parallel()
	srv := newFakeS3Server(t, "elgo-test")
	store := newTestS3Store(t, srv, "elgo")

	if _, err := store.Put(t.Context(), "courses/c1/syllabus.pdf", strings.NewReader("%PDF-1.7"), 8, "application/pdf"); err != nil {
		t.Fatalf("Put: %v", err)
	}

	for _, badTTL := range []time.Duration{0, -time.Second, MaxURLTTL + time.Second} {
		if _, err := store.SignDownloadURL("courses/c1/syllabus.pdf", "file.pdf", badTTL); !errors.Is(err, apperr.ErrValidation) {
			t.Errorf("TTL %v = %v, want ErrValidation", badTTL, err)
		}
	}

	signedURL, err := store.SignDownloadURL("courses/c1/syllabus.pdf", "../Silabus & RPS.pdf", 5*time.Minute)
	if err != nil {
		t.Fatalf("SignDownloadURL: %v", err)
	}
	parsed, err := url.Parse(signedURL)
	if err != nil || !parsed.IsAbs() {
		t.Fatalf("signed URL = %q, %v", signedURL, err)
	}
	query := parsed.Query()
	if query.Get("X-Amz-Signature") == "" || query.Get("X-Amz-Expires") != "300" {
		t.Errorf("presigned query missing SigV4 params: %s", parsed.RawQuery)
	}
	if !strings.Contains(query.Get("response-content-disposition"), "attachment") {
		t.Errorf("response-content-disposition = %q", query.Get("response-content-disposition"))
	}

	// Verify the presigned URL downloads the object directly without extra auth headers.
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, signedURL, nil)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	resp, err := srv.server.Client().Do(req)
	if err != nil {
		t.Fatalf("GET presigned URL: %v", err)
	}
	body, readErr := io.ReadAll(resp.Body)
	if closeErr := errors.Join(readErr, resp.Body.Close()); closeErr != nil {
		t.Fatalf("read presigned response: %v", closeErr)
	}
	if resp.StatusCode != http.StatusOK || string(body) != "%PDF-1.7" {
		t.Errorf("GET presigned = %d %q", resp.StatusCode, string(body))
	}
}

func TestS3Probe(t *testing.T) {
	t.Parallel()

	t.Run("success writes and deletes probe object cleanly", func(t *testing.T) {
		t.Parallel()
		srv := newFakeS3Server(t, "elgo-test")
		store := newTestS3Store(t, srv, "uploads")

		if err := store.Probe(t.Context()); err != nil {
			t.Fatalf("Probe: %v", err)
		}
		if leftover := srv.snapshotKeys("elgo-test"); len(leftover) != 0 {
			t.Errorf("leftover probe objects: %v", leftover)
		}
	})

	t.Run("bucket missing", func(t *testing.T) {
		t.Parallel()
		srv := newFakeS3Server(t, "other-bucket")
		store := newTestS3Store(t, srv, "")

		err := store.Probe(t.Context())
		var probeErr *S3ProbeError
		if !errors.As(err, &probeErr) || probeErr.Kind != S3ErrorBucketMissing {
			t.Fatalf("err = %v, want S3ErrorBucketMissing", err)
		}
	})

	t.Run("auth failed on HeadBucket", func(t *testing.T) {
		t.Parallel()
		srv := newFakeS3Server(t, "elgo-test")
		srv.setFailure("head_bucket", http.StatusForbidden, "InvalidAccessKeyId")
		store := newTestS3Store(t, srv, "")

		err := store.Probe(t.Context())
		var probeErr *S3ProbeError
		if !errors.As(err, &probeErr) || probeErr.Kind != S3ErrorAuthFailed {
			t.Fatalf("err = %v, want S3ErrorAuthFailed", err)
		}
		if strings.Contains(err.Error(), "super-secret") {
			t.Errorf("error leaks secret: %v", err)
		}
	})

	t.Run("not writable when PutObject is denied", func(t *testing.T) {
		t.Parallel()
		srv := newFakeS3Server(t, "elgo-test")
		srv.setFailure("put_object", http.StatusForbidden, "AccessDenied")
		store := newTestS3Store(t, srv, "")

		err := store.Probe(t.Context())
		var probeErr *S3ProbeError
		if !errors.As(err, &probeErr) || probeErr.Kind != S3ErrorNotWritable {
			t.Fatalf("err = %v, want S3ErrorNotWritable", err)
		}
	})

	t.Run("not writable when DeleteObject is denied", func(t *testing.T) {
		t.Parallel()
		srv := newFakeS3Server(t, "elgo-test")
		srv.setFailure("delete_object", http.StatusForbidden, "AccessDenied")
		store := newTestS3Store(t, srv, "")

		err := store.Probe(t.Context())
		var probeErr *S3ProbeError
		if !errors.As(err, &probeErr) || probeErr.Kind != S3ErrorNotWritable {
			t.Fatalf("err = %v, want S3ErrorNotWritable", err)
		}
	})

	t.Run("timeout", func(t *testing.T) {
		t.Parallel()
		srv := newFakeS3Server(t, "elgo-test")
		srv.mu.Lock()
		srv.delay = 2 * time.Second
		srv.mu.Unlock()
		store := newTestS3Store(t, srv, "")

		ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
		defer cancel()

		err := store.Probe(ctx)
		var probeErr *S3ProbeError
		if !errors.As(err, &probeErr) || probeErr.Kind != S3ErrorTimeout {
			t.Fatalf("err = %v, want S3ErrorTimeout", err)
		}
	})

	t.Run("unreachable endpoint", func(t *testing.T) {
		t.Parallel()
		store, err := NewS3(S3Options{
			Endpoint:        "http://127.0.0.1:1",
			Region:          "us-east-1",
			Bucket:          "elgo-test",
			AccessKeyID:     "AKIAEXAMPLE123",
			SecretAccessKey: "super-secret-s3-key-never-leak",
			ForcePathStyle:  true,
		})
		if err != nil {
			t.Fatalf("NewS3: %v", err)
		}
		err = store.Probe(t.Context())
		var probeErr *S3ProbeError
		if !errors.As(err, &probeErr) || (probeErr.Kind != S3ErrorUnreachable && probeErr.Kind != S3ErrorTimeout) {
			t.Fatalf("err = %v, want S3ErrorUnreachable or S3ErrorTimeout", err)
		}
		if strings.Contains(err.Error(), "super-secret") {
			t.Errorf("error leaks secret: %v", err)
		}
	})
}

func TestS3StoreOpenRange(t *testing.T) {
	t.Parallel()
	store := newTestS3Store(t, newFakeS3Server(t, "elgo-test"), "")
	if _, err := store.Put(t.Context(), "a/video", strings.NewReader("0123456789"), 10, "video/mp4"); err != nil {
		t.Fatalf("Put: %v", err)
	}
	for offset, want := range map[int64]string{0: "0123456789", 7: "789"} {
		content, err := store.OpenRange(t.Context(), "a/video", offset)
		if err != nil {
			t.Fatalf("OpenRange(%d): %v", offset, err)
		}
		got, err := io.ReadAll(content)
		if err = errors.Join(err, content.Close()); err != nil || string(got) != want {
			t.Errorf("OpenRange(%d) = %q, %v, want %q", offset, got, err, want)
		}
	}
	if _, err := store.OpenRange(t.Context(), "a/missing", 0); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("OpenRange of a missing object = %v", err)
	}
	if _, err := store.OpenRange(t.Context(), "a/video", -1); !errors.Is(err, apperr.ErrValidation) {
		t.Errorf("OpenRange(-1) = %v", err)
	}
}
