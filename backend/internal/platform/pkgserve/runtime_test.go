package pkgserve

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

const testScript = "window.API = {};"

// scriptedSource gives every page the runtime, and calls index.html launched.
type scriptedSource struct {
	mapSource
	state any
}

func (s scriptedSource) Runtime() Runtime {
	return Runtime{ScriptName: "__runtime.js", Script: []byte(testScript), StateID: "__state"}
}

func (s scriptedSource) RuntimePage(_ context.Context, claims Claims, name string) (Page, error) {
	if claims.Context == "gone" {
		return Page{}, apperr.ErrNotFound
	}
	return Page{State: map[string]any{"context": claims.Context, "state": s.state}, Launched: name == "index.html"}, nil
}

// scriptedHandler serves the given pages next to the imscp files of testHandler.
func scriptedHandler(t *testing.T, state any, pages map[string]string) (h *Handler, claims Claims, plain string) {
	t.Helper()
	h, claims, plain = testHandler(t, func(s storage.Store) storage.Store { return s })
	stored := pkgzip.StoredFiles{}
	for name, body := range pages {
		key := uuid.NewString()
		if _, err := h.files.Put(t.Context(), key, strings.NewReader(body), int64(len(body)), ""); err != nil {
			t.Fatalf("Put: %v", err)
		}
		stored[name] = pkgzip.StoredFile{Key: key, Size: int64(len(body)), ContentType: pkgzip.ContentType(name)}
	}
	claims.Kind, claims.Context = "scorm", "attempt"
	h.sources["scorm"] = scriptedSource{mapSource{claims.RevisionID, stored}, state}
	return h, claims, plain
}

func injected(token, state string) string {
	return `<script type="application/json" id="__state">` + state + `</script><script src="` + BasePath(token) + `__runtime.js"></script>`
}

func TestRuntimeRunsBeforeThePage(t *testing.T) {
	t.Parallel()
	hostile := "</script><script>alert(1)</script><!-- \u2028 ' \" & 🙂 Übung"
	h, claims, _ := scriptedHandler(t, hostile, map[string]string{
		"index.html":     "<!DOCTYPE html>\n<html lang=\"id\"><head><script>own()</script></head><body>isi</body></html>",
		"unit/b.html":    "<p>lanjut</p>",
		"unit/a.js":      "own()",
		"__runtime.js":   "fake()",
		"unit/utf16.htm": "\xff\xfe<\x00p\x00>\x00\xdc\x00b\x00",
	})
	token := sign(t, h.signer, claims)
	state := `{"context":"attempt","state":"\u003c/script\u003e\u003cscript\u003ealert(1)\u003c/script\u003e\u003c!-- \u2028 ' \" \u0026 \ud83d\ude42 \u00dcbung"}`

	page := get(t, h, BasePath(token)+"index.html")
	want := "<!DOCTYPE html>\n<html lang=\"id\"><head>" + injected(token, state) + "<script>own()</script></head><body>isi</body></html>"
	if page.Code != http.StatusOK || page.Body.String() != want {
		t.Errorf("page = %d\n%s\nwant\n%s", page.Code, page.Body, want)
	}
	wantSecured(t, page)
	if got := page.Header(); got.Get("Content-Length") != strconv.Itoa(len(want)) || got.Get("Cache-Control") != "no-store" ||
		got.Get("ETag") != "" || got.Get("Content-Type") != "text/html; charset=utf-8" || got.Get("Cross-Origin-Resource-Policy") != "same-origin" {
		t.Errorf("headers of a page = %v", got)
	}
	var decoded struct{ State string }
	if err := json.Unmarshal([]byte(state), &decoded); err != nil || decoded.State != hostile {
		t.Errorf("the state reads back as %q, %v", decoded.State, err)
	}

	// Pages that the package frames keep the whole sandbox, without the one
	// directive that would refuse them.
	nested := get(t, h, BasePath(token)+"unit/b.html")
	if nested.Body.String() != injected(token, state)+"<p>lanjut</p>" {
		t.Errorf("page without a head = %s", nested.Body)
	}
	if got := nested.Header().Get("Content-Security-Policy"); got != contentPolicy || !strings.Contains(got, "sandbox allow-scripts allow-forms") ||
		!strings.Contains(got, "connect-src 'none'") || strings.Contains(got, "allow-same-origin") {
		t.Errorf("policy of a nested page = %q", got)
	}
	if nested.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("headers of a nested page = %v", nested.Header())
	}

	if utf16 := get(t, h, BasePath(token)+"unit/utf16.htm"); utf16.Body.String() != injected(token, state)+"<p>Üb" {
		t.Errorf("UTF-16 page = %q", utf16.Body)
	}

	script := get(t, h, BasePath(token)+"__runtime.js")
	wantSecured(t, script)
	if script.Body.String() != testScript || script.Header().Get("Content-Type") != "text/javascript; charset=utf-8" ||
		script.Header().Get("Cross-Origin-Resource-Policy") != "cross-origin" {
		t.Errorf("runtime script = %q %v", script.Body, script.Header())
	}
	if file := get(t, h, BasePath(token)+"unit/a.js"); file.Body.String() != "own()" {
		t.Errorf("script of the package = %q", file.Body)
	}

	// No content for a HEAD request.
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodHead, BasePath(token)+"index.html", nil))
	if rec.Code != http.StatusOK || rec.Body.Len() != 0 || rec.Header().Get("Content-Length") != strconv.Itoa(len(want)) {
		t.Errorf("HEAD = %d %q %v", rec.Code, rec.Body, rec.Header())
	}
}

func TestRuntimeNeedsAValidToken(t *testing.T) {
	t.Parallel()
	h, claims, plain := scriptedHandler(t, nil, map[string]string{"index.html": "<p>isi</p>"})
	expired, gone := claims, claims
	expired.ExpiresAt, gone.Context = now, "gone"
	for name, tt := range map[string]struct {
		target string
		status int
	}{
		"forged token":         {BasePath(sign(t, newSigner(t, secret+"x"), claims)) + "index.html", http.StatusForbidden},
		"expired token":        {BasePath(sign(t, h.signer, expired)) + "index.html", http.StatusForbidden},
		"script, expired":      {BasePath(sign(t, h.signer, expired)) + "__runtime.js", http.StatusForbidden},
		"script, forged":       {"/pkg/token/__runtime.js", http.StatusForbidden},
		"no state":             {BasePath(sign(t, h.signer, gone)) + "index.html", http.StatusNotFound},
		"script of other kind": {BasePath(plain) + "__runtime.js", http.StatusNotFound},
	} {
		rec := get(t, h, tt.target)
		if rec.Code != tt.status || strings.Contains(rec.Body.String(), "<") {
			t.Errorf("%s = %d %q, want %d", name, rec.Code, rec.Body, tt.status)
		}
		wantSecured(t, rec)
	}

	// Packages of other kinds are served as they are.
	if page := get(t, h, BasePath(plain)+"index.html"); page.Body.String() != "<p>page</p>" {
		t.Errorf("page of another kind = %q", page.Body)
	}
}

func TestTokenContext(t *testing.T) {
	t.Parallel()
	signer, claims := newSigner(t, secret), testClaims()
	claims.Context = `{"a":"b/ü"}`
	token := sign(t, signer, claims)
	if got, err := signer.Verify(token, now); err != nil || got != claims || strings.ContainsAny(token, "/?#%. ") {
		t.Errorf("Verify = %+v, %v, want %+v", got, err, claims)
	}
	claims.Context = strings.Repeat("x", maxContextLen+1)
	if _, err := signer.Sign(claims); !errors.Is(err, apperr.ErrValidation) {
		t.Errorf("Sign with a long context = %v", err)
	}
}

func TestHeadOffset(t *testing.T) {
	t.Parallel()
	// The runtime goes where | stands.
	for _, page := range []string{
		"|",
		"|<p>x</p>",
		"|teks",
		"<!doctype html>|<title>x</title>",
		"<!DOCTYPE html PUBLIC \"-//W3C//DTD XHTML 1.0 Strict//EN\"\n \"http://www.w3.org/TR/xhtml1/DTD/xhtml1-strict.dtd\">\r\n<HTML><HEAD>|<META>",
		"\xEF\xBB\xBF<?xml version=\"1.0\"?>\n<!-- <head> --><html xmlns=\"x\" data-x='a>b'>\n <head id=\">\">|</head>",
		"<!--[if gt IE 8]><!--> <html class=\"no-js\"> <!--<![endif]-->\n<head>|<title>",
		"<!--><html>|<body>",
		"<html>|<header>x</header>",
		"<html>\n|<frameset>",
		"<head/>|x",
		"|<html lang=\"unclosed",
		"|<!-- unclosed <head>",
	} {
		before, after, _ := strings.Cut(page, "|")
		if got := headOffset([]byte(before + after)); got != len(before) {
			t.Errorf("headOffset(%q) = %d, want %d", before+after, got, len(before))
		}
	}
}
