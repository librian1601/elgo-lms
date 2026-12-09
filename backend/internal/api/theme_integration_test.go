package api

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"testing"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/theme"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
)

func testPNGBytes(t *testing.T, r, g, b uint8) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	c := color.RGBA{R: r, G: g, B: b, A: 255}
	for y := range 16 {
		for x := range 16 {
			img.Set(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func (it *integration) getWithHeaders(t *testing.T, path string, headers map[string]string) reply {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, it.server.URL+path, nil)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := it.server.Client().Do(req)
	if err != nil {
		t.Fatalf("get %s: %v", path, err)
	}
	raw, err := io.ReadAll(res.Body)
	if err = errors.Join(err, res.Body.Close()); err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return reply{status: res.StatusCode, header: res.Header, body: raw}
}

func (it *integration) cleanThemeState(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()
	if _, err := it.pool.Exec(ctx, "DELETE FROM institution_settings WHERE key = $1", theme.SettingKeyActiveTheme); err != nil {
		t.Errorf("clean institution_settings: %v", err)
	}
	if err := it.redis.Del(ctx, "theme:active:v1").Err(); err != nil {
		t.Errorf("clean theme redis cache: %v", err)
	}
}

func TestIntegrationTheme(t *testing.T) {
	it := newIntegration(t, nil)
	it.cleanThemeState(t)
	t.Cleanup(func() { it.cleanThemeState(t) })

	admin := it.member(t, "system_admin")
	teacher := it.member(t, "teacher")
	student := it.member(t, "student")
	events := it.events(theme.EventThemeUpdated)

	// 1. Public boot access: anonymous GET /api/v1/theme returns Paper & Ink defaults + ETag.
	defReply := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: "/api/v1/theme"})
	defTheme := decode[generated.ThemeConfig](t, defReply)
	if !defTheme.IsDefault {
		t.Fatalf("expected is_default=true, got false")
	}
	if defTheme.InstitutionName != "elgo-lms" {
		t.Errorf("institution_name = %q, want elgo-lms", defTheme.InstitutionName)
	}
	if defTheme.Light.Primary != "#1F4E46" || defTheme.Dark.Bg != "#151513" {
		t.Errorf("unexpected default Paper & Ink tokens: light=%+v dark=%+v", defTheme.Light, defTheme.Dark)
	}
	defaultETag := defReply.header.Get("ETag")
	if defaultETag == "" {
		t.Fatal("expected non-empty ETag header on GET /api/v1/theme")
	}
	if cc := defReply.header.Get("Cache-Control"); cc == "" {
		t.Fatal("expected Cache-Control header on GET /api/v1/theme")
	}

	// 2. Conditional GET with matching If-None-Match returns 304 Not Modified.
	notModified := it.getWithHeaders(t, "/api/v1/theme", map[string]string{"If-None-Match": defaultETag})
	if notModified.status != http.StatusNotModified {
		t.Fatalf("GET /api/v1/theme with matching ETag = %d, want 304", notModified.status)
	}

	// 3. Authorization checks: anonymous -> 401, non-admin (teacher & student) -> 403.
	validUpdate := generated.UpdateThemeRequest{
		InstitutionName:    "Universitas Nusantara",
		InstitutionTagline: ptrString("Portal Akademik Terpadu"),
		RadiusPreset:       generated.Sharp,
		FontPreset:         generated.ClassicAcademic,
		Light: generated.ThemePalette{
			Primary: "#1E3A5F", PrimaryHover: "#162C49", Accent: "#B47B2B", Bg: "#F9F9F7", Surface: "#FFFFFF",
		},
		Dark: generated.ThemePalette{
			Primary: "#6FA0D8", PrimaryHover: "#83B0E2", Accent: "#DFAA55", Bg: "#141618", Surface: "#1C1F22",
		},
	}

	it.expect(t, http.StatusUnauthorized, call{method: http.MethodPut, path: "/api/v1/theme", body: validUpdate})
	it.expect(t, http.StatusUnauthorized, call{method: http.MethodDelete, path: "/api/v1/theme"})
	for _, nonAdmin := range []member{teacher, student} {
		it.expect(t, http.StatusForbidden, call{
			method: http.MethodPut, path: "/api/v1/theme", token: nonAdmin.token, body: validUpdate,
		})
		it.expect(t, http.StatusForbidden, call{
			method: http.MethodDelete, path: "/api/v1/theme", token: nonAdmin.token,
		})
		uploadDenied := it.upload(t, nonAdmin.token, "/api/v1/theme/logo", "crest.png", testPNGBytes(t, 30, 58, 95), nil)
		if uploadDenied.status != http.StatusForbidden {
			t.Fatalf("non-admin logo upload = %d, want 403", uploadDenied.status)
		}
	}

	// 4. Anti-CSS-injection & dangerous URL validation on PUT /api/v1/theme.
	badInputs := []struct {
		name      string
		mutate    func(*generated.UpdateThemeRequest)
		wantField string
	}{
		{
			name: "css injection in hex",
			mutate: func(r *generated.UpdateThemeRequest) {
				r.Light.Primary = "#1E3A5F; background:url(javascript:alert(1))"
			},
			wantField: "light.primary",
		},
		{
			name: "javascript logo url",
			mutate: func(r *generated.UpdateThemeRequest) {
				r.LogoUrl = ptrString("javascript:alert(1)")
			},
			wantField: "logo_url",
		},
		{
			name: "data html logo url",
			mutate: func(r *generated.UpdateThemeRequest) {
				r.LogoUrl = ptrString("data:text/html,<script>alert(1)</script>")
			},
			wantField: "logo_url",
		},
		{
			name: "raw svg logo url",
			mutate: func(r *generated.UpdateThemeRequest) {
				r.LogoUrl = ptrString("https://cdn.example.edu/brand.svg")
			},
			wantField: "logo_url",
		},
		{
			name: "low contrast light bg",
			mutate: func(r *generated.UpdateThemeRequest) {
				r.Light.Bg = "#111111"
			},
			wantField: "light.bg",
		},
	}
	for _, tc := range badInputs {
		reqBody := validUpdate
		tc.mutate(&reqBody)
		res := it.expect(t, http.StatusBadRequest, call{
			method: http.MethodPut, path: "/api/v1/theme", token: admin.token, body: reqBody,
		})
		p := decode[generated.ProblemDetail](t, res)
		if p.Details == nil {
			t.Fatalf("%s: expected validation details, got nil", tc.name)
		}
		if _, ok := (*p.Details)[tc.wantField]; !ok {
			t.Errorf("%s: expected field %q in details, got %v", tc.name, tc.wantField, *p.Details)
		}
	}

	// 5. Logo upload security: reject SVG, accept PNG, serve safely publicly.
	svgRejected := it.upload(t, admin.token, "/api/v1/theme/logo", "logo.svg",
		[]byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`), nil)
	if svgRejected.status != http.StatusBadRequest {
		t.Fatalf("SVG upload = %d, want 400", svgRejected.status)
	}

	firstPNG := testPNGBytes(t, 30, 58, 95)
	firstUploadReply := it.upload(t, admin.token, "/api/v1/theme/logo", "crest.png", firstPNG, nil)
	if firstUploadReply.status != http.StatusCreated {
		t.Fatalf("PNG logo upload = %d (%s), want 201", firstUploadReply.status, string(firstUploadReply.body))
	}
	firstUpload := decode[generated.ThemeLogoUploadResponse](t, firstUploadReply)
	if firstUpload.ContentType != "image/png" || firstUpload.FileSize != int64(len(firstPNG)) {
		t.Fatalf("unexpected upload response: %+v", firstUpload)
	}

	// Public fetch of uploaded logo succeeds with hardened headers.
	logoReply := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: firstUpload.LogoUrl})
	if !bytes.Equal(logoReply.body, firstPNG) {
		t.Fatalf("served logo bytes differ from uploaded PNG")
	}
	if got := logoReply.header.Get("Content-Type"); got != "image/png" {
		t.Errorf("logo Content-Type = %q, want image/png", got)
	}
	if got := logoReply.header.Get("X-Content-Type-Options"); got != "nosniff" {
		t.Errorf("logo X-Content-Type-Options = %q, want nosniff", got)
	}
	if got := logoReply.header.Get("Content-Security-Policy"); got != "default-src 'none'; sandbox" {
		t.Errorf("logo CSP = %q", got)
	}
	// Non-UUID / invalid filename is rejected.
	it.expect(t, http.StatusBadRequest, call{method: http.MethodGet, path: "/api/v1/theme/logo/not-a-uuid.svg"})

	// 6. Save custom theme with uploaded logo, verify persistence, cache, ETag, and event.
	validUpdate.LogoUrl = &firstUpload.LogoUrl
	updatedReply := it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: "/api/v1/theme", token: admin.token, body: validUpdate,
	})
	updatedTheme := decode[generated.ThemeConfig](t, updatedReply)
	if updatedTheme.IsDefault {
		t.Fatalf("expected is_default=false after update")
	}
	if updatedTheme.InstitutionName != "Universitas Nusantara" || updatedTheme.LogoUrl == nil || *updatedTheme.LogoUrl != firstUpload.LogoUrl {
		t.Fatalf("unexpected updated theme: %+v", updatedTheme)
	}
	updatedETag := updatedReply.header.Get("ETag")
	if updatedETag == "" || updatedETag == defaultETag {
		t.Fatalf("expected new ETag different from default: got %q", updatedETag)
	}

	// Public GET reflects updated theme; stale defaultETag gets 200, updatedETag gets 304.
	staleReply := it.getWithHeaders(t, "/api/v1/theme", map[string]string{"If-None-Match": defaultETag})
	if staleReply.status != http.StatusOK {
		t.Fatalf("GET with stale ETag = %d, want 200", staleReply.status)
	}
	fetched := decode[generated.ThemeConfig](t, staleReply)
	if fetched.InstitutionName != "Universitas Nusantara" || fetched.Light.Primary != "#1E3A5F" {
		t.Fatalf("public GET did not return persisted theme: %+v", fetched)
	}
	fresh304 := it.getWithHeaders(t, "/api/v1/theme", map[string]string{"If-None-Match": updatedETag})
	if fresh304.status != http.StatusNotModified {
		t.Fatalf("GET with updated ETag = %d, want 304", fresh304.status)
	}

	// Confirm event theme.updated was published with Reset=false.
	ev := nextThemeEvent(t, events)
	if ev.Reset || ev.InstitutionName != "Universitas Nusantara" || ev.ActorID != admin.ID {
		t.Fatalf("unexpected theme.updated event: %+v", ev)
	}

	// Confirm row persists in DB even if Redis cache is flushed.
	if err := it.redis.Del(t.Context(), "theme:active:v1").Err(); err != nil {
		t.Fatalf("flush redis theme cache: %v", err)
	}
	fromDB := decode[generated.ThemeConfig](t, it.expect(t, http.StatusOK, call{method: http.MethodGet, path: "/api/v1/theme"}))
	if fromDB.InstitutionName != "Universitas Nusantara" || fromDB.IsDefault {
		t.Fatalf("DB fallback returned unexpected theme: %+v", fromDB)
	}

	// 7. Reset theme -> restores Paper & Ink defaults, removes DB row, deletes uploaded logo, emits event.
	resetReply := it.expect(t, http.StatusOK, call{
		method: http.MethodDelete, path: "/api/v1/theme", token: admin.token,
	})
	resetTheme := decode[generated.ThemeConfig](t, resetReply)
	if !resetTheme.IsDefault || resetTheme.InstitutionName != "elgo-lms" || resetTheme.LogoUrl != nil {
		t.Fatalf("reset theme unexpected: %+v", resetTheme)
	}

	resetEvent := nextThemeEvent(t, events)
	if !resetEvent.Reset || resetEvent.ActorID != admin.ID {
		t.Fatalf("unexpected reset event: %+v", resetEvent)
	}

	// Old uploaded logo file should have been cleaned up.
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: firstUpload.LogoUrl})
	if count := it.storedFiles(t); count != 0 {
		t.Errorf("stored files after reset = %d, want 0", count)
	}

	// Verify DB table is clean (no active_theme row left).
	var rowCount int
	if err := it.pool.QueryRow(t.Context(),
		"SELECT COUNT(*) FROM institution_settings WHERE key = $1", theme.SettingKeyActiveTheme,
	).Scan(&rowCount); err != nil {
		t.Fatalf("count institution_settings: %v", err)
	}
	if rowCount != 0 {
		t.Errorf("institution_settings rows = %d, want 0", rowCount)
	}
}

func ptrString(s string) *string { return &s }

func nextThemeEvent(t *testing.T, ch <-chan eventbus.Event) theme.ThemeUpdated {
	t.Helper()
	raw := nextEvent(t, ch)
	ev, ok := raw.(theme.ThemeUpdated)
	if !ok {
		t.Fatalf("expected theme.ThemeUpdated event, got %T", raw)
	}
	return ev
}
