package pkgserve

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// generatingSource adds a page and a script to the files of testHandler.
type generatingSource struct{ mapSource }

func (generatingSource) GeneratedFile(_ context.Context, claims Claims, basePath, name string) (Generated, bool, error) {
	switch name {
	case "play.html", "closed.html":
		if claims.Context == "gone" {
			return Generated{}, false, apperr.ErrNotFound
		}
		return Generated{
			Content: []byte("<p>" + basePath + "</p>"), ContentType: "text/html; charset=utf-8", Launched: true, LoadsPackage: name == "play.html",
		}, true, nil
	case "css/s.css":
		return Generated{Content: []byte("ours"), ContentType: "text/css; charset=utf-8"}, true, nil
	default:
		return Generated{}, false, nil
	}
}

func TestGeneratedFiles(t *testing.T) {
	t.Parallel()
	h, claims, _ := testHandler(t, func(s storage.Store) storage.Store { return s })
	uploaded, ok := h.sources["imscp"].(mapSource)
	if !ok {
		t.Fatal("testHandler serves something else")
	}
	h.sources["h5p"] = generatingSource{uploaded}
	claims.Kind = "h5p"
	token := sign(t, h.signer, claims)

	page := get(t, h, BasePath(token)+"play.html")
	if page.Code != http.StatusOK || page.Body.String() != "<p>"+BasePath(token)+"</p>" || page.Header().Get("Cache-Control") != "no-store" ||
		page.Header().Get("ETag") != "" || page.Header().Get("Cross-Origin-Resource-Policy") != "same-origin" ||
		page.Header().Get("X-Content-Type-Options") != "nosniff" || page.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Errorf("page = %d %s %v", page.Code, page.Body, page.Header())
	}
	// Exactly the files of this launch, on the host that was asked.
	policy := page.Header().Get("Content-Security-Policy")
	if want := strings.Replace(h.policy, "connect-src 'none'", "connect-src example.com"+BasePath(token), 1); policy != want ||
		!strings.Contains(policy, "sandbox allow-scripts allow-forms") || strings.Contains(policy, "allow-same-origin") ||
		!strings.Contains(policy, "frame-ancestors 'self' http://localhost:5173") {
		t.Errorf("policy = %q\nwant     %q", policy, want)
	}
	wantSecured(t, get(t, h, BasePath(token)+"closed.html"))

	script := get(t, h, BasePath(token)+"css/s.css")
	wantSecured(t, script)
	if script.Body.String() != "ours" || script.Header().Get("Access-Control-Allow-Origin") != "*" || script.Header().Get("ETag") == "" ||
		!strings.HasPrefix(script.Header().Get("Cache-Control"), "private, max-age=") {
		t.Errorf("added file = %s %v", script.Body, script.Header())
	}
	if again := get(t, h, BasePath(token)+"css/s.css", "If-None-Match", script.Header().Get("ETag")); again.Code != http.StatusNotModified {
		t.Errorf("unchanged file = %d", again.Code)
	}
	if file := get(t, h, BasePath(token)+"index.html"); file.Code != http.StatusOK || file.Body.String() != "<p>page</p>" {
		t.Errorf("uploaded file = %d %s", file.Code, file.Body)
	}

	claims.Context = "gone"
	if gone := get(t, h, BasePath(sign(t, h.signer, claims))+"play.html"); gone.Code != http.StatusNotFound {
		t.Errorf("page of a deleted activity = %d", gone.Code)
	}
}

func TestConnectToTrustsOnlyPlainHosts(t *testing.T) {
	t.Parallel()
	for host, opened := range map[string]bool{
		"lms.example.id": true, "127.0.0.1:8080": true, "[::1]:8080": true, "": false, "*": false, "a.example; script-src *": false,
		"a.example, b": false, "https://a.example": false, "a.example/": false, "'self'": false, "*.example.id": false,
	} {
		if plainHost.MatchString(host) != opened {
			t.Errorf("host %q is accepted: %t", host, !opened)
		}
	}
}
