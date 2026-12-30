package api

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/worker"
)

const (
	homepagePath      = "/api/v1/portal/homepage"
	adminHomepagePath = "/api/v1/admin/portal/homepage"
)

// cleanHomepage puts the only home page of the test database back.
func (it *integration) cleanHomepage(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()
	if _, err := it.pool.Exec(ctx, `UPDATE portal_homepage_layouts
		SET draft_layout = NULL, draft_updated_at = NULL, draft_updated_by = NULL,
		    published_layout = NULL, published_at = NULL, published_by = NULL`); err != nil {
		t.Errorf("clean the home page: %v", err)
	}
}

// homepageLayout is a layout with one section of the widgets given as JSON.
func homepageLayout(widgets ...string) json.RawMessage {
	return json.RawMessage(`{"schema_version":1,"sections":[{"id":"main","layout":"1-col","hidden":false,"surface":"subtle",` +
		`"columns":[{"widgets":[` + strings.Join(widgets, ",") + `]}]}]}`)
}

const (
	ctaWidget = `{"id":"cta","type":"cta_banner","hidden":false,"props":{"title":"Mulai belajar","description":"","button_label":"Buka","button_href":"/courses","variant":"primary"}}`
	// The hidden widget holds what no visitor may read.
	hiddenWidget = `{"id":"later","type":"cta_banner","hidden":true,"props":{"title":"Rahasia","description":"","button_label":"","button_href":"","variant":"subtle"}}`
	statsWidget  = `{"id":"stats","type":"institution_stats","hidden":false,"props":{"title":"","show_courses":true,"show_students":true,"show_instructors":false,"show_categories":false}}`
)

func (it *integration) publicHomepage(t *testing.T) (generated.PortalHomepage, string) {
	t.Helper()
	result := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: homepagePath})
	return decode[generated.PortalHomepage](t, result), string(result.body)
}

// TestIntegrationHomepageBuilder is one test, because there is one home page.
func TestIntegrationHomepageBuilder(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	it.cleanHomepage(t)
	t.Cleanup(func() { it.cleanHomepage(t) })
	admin, teacher, student := it.member(t, "system_admin"), it.member(t, "teacher"), it.member(t, "student")

	admins := func(status int, method, path string, body any) generated.AdminHomepage {
		t.Helper()
		result := it.expect(t, status, call{method: method, path: adminHomepagePath + path, token: admin.token, body: body})
		if status != http.StatusOK {
			return generated.AdminHomepage{}
		}
		return decode[generated.AdminHomepage](t, result)
	}
	isDefault := func(when string) {
		t.Helper()
		page, body := it.publicHomepage(t)
		if page.IsCustom || !page.Layout.IsNull() || !page.PublishedAt.IsNull() || page.Stats != nil {
			t.Errorf("%s: %s, want the built-in home page", when, body)
		}
	}

	// ---- who may do what ----
	upload := func(token, name string, raw []byte) reply {
		t.Helper()
		return it.upload(t, token, adminHomepagePath+"/media", name, raw, nil)
	}
	for _, route := range []call{
		{method: http.MethodGet, path: adminHomepagePath},
		{method: http.MethodPut, path: adminHomepagePath + "/draft", body: generated.SaveHomepageDraftRequest{Layout: homepageLayout(ctaWidget)}},
		{method: http.MethodPost, path: adminHomepagePath + "/publish", body: map[string]any{"layout": homepageLayout(ctaWidget)}},
		{method: http.MethodPost, path: adminHomepagePath + "/reset"},
	} {
		it.expect(t, http.StatusUnauthorized, route)
		for _, other := range []member{teacher, student} {
			route.token = other.token
			it.expect(t, http.StatusForbidden, route)
		}
	}
	png := testPNGBytes(t, 20, 90, 80)
	for token, want := range map[string]int{"": http.StatusUnauthorized, teacher.token: http.StatusForbidden, student.token: http.StatusForbidden} {
		if got := upload(token, "a.png", png); got.status != want {
			t.Errorf("upload = %d %s, want %d", got.status, got.body, want)
		}
	}

	// ---- nothing published ----
	isDefault("at first")
	start := admins(http.StatusOK, http.MethodGet, "", nil)
	if !start.DraftLayout.IsNull() || !start.PublishedLayout.IsNull() || start.HasUnpublishedChanges ||
		!strings.Contains(string(start.DefaultLayout), `"hero_banner"`) || start.Stats.Students == nil || *start.Stats.Students < 1 {
		t.Fatalf("start = %+v", start)
	}
	admins(http.StatusConflict, http.MethodPost, "/publish", nil)

	// ---- the draft stays private ----
	media := upload(admin.token, "../../evil.svg.png", png)
	if media.status != http.StatusCreated {
		t.Fatalf("upload = %d %s", media.status, media.body)
	}
	image := decode[generated.HomepageMedia](t, media)
	text := `{"id":"text","type":"rich_text_media","hidden":false,"props":{"title":"Tentang","media_url":"` + image.MediaUrl + `","media_alt":"Gedung","media_position":"left",` +
		`"body_html":"<p onclick=\"x()\">Halo</p><script>steal()</script><img src=x onerror=alert(1)>"}}`
	video := `{"id":"video","type":"safe_video_embed","hidden":false,"props":{"title":"","caption":"","embed_url":"https://www.youtube.com/watch?v=dQw4w9WgXcQ&autoplay=1"}}`
	draft := admins(http.StatusOK, http.MethodPut, "/draft", generated.SaveHomepageDraftRequest{
		Layout: homepageLayout(ctaWidget, hiddenWidget, statsWidget, text, video), Version: &start.Version,
	})
	saved := string(draft.DraftLayout.MustGet())
	if !draft.HasUnpublishedChanges || draft.DraftUpdatedAt.IsNull() || !draft.PublishedLayout.IsNull() || draft.Version != start.Version+1 {
		t.Errorf("draft = %+v", draft)
	}
	for _, unsafe := range []string{`script\u003e`, "steal", "onclick", "onerror", "autoplay"} {
		if strings.Contains(saved, unsafe) {
			t.Errorf("the draft keeps %q: %s", unsafe, saved)
		}
	}
	if !strings.Contains(saved, "https://www.youtube-nocookie.com/embed/dQw4w9WgXcQ") {
		t.Errorf("the video is not normalized: %s", saved)
	}
	isDefault("with a draft")
	// Somebody else saved in the meantime.
	stale := it.expect(t, http.StatusConflict, call{
		method: http.MethodPut, path: adminHomepagePath + "/draft", token: admin.token,
		body: generated.SaveHomepageDraftRequest{Layout: homepageLayout(ctaWidget), Version: &start.Version},
	})
	if code := problemOf(t, stale).Code; code != "homepage_changed" {
		t.Errorf("code = %q, want homepage_changed", code)
	}

	// ---- refused layouts ----
	const at = "sections[0].columns[0].widgets[0]."
	videoAt := func(address string) string {
		return strings.Replace(video, "https://www.youtube.com/watch?v=dQw4w9WgXcQ&autoplay=1", address, 1)
	}
	for name, tt := range map[string]struct{ widget, field string }{
		"unknown widget":   {`{"id":"a","type":"raw_html","hidden":false,"props":{}}`, at + "type"},
		"unknown property": {`{"id":"a","type":"spacer_divider","hidden":false,"props":{"height":"sm","css":"*"}}`, at + "props"},
		"script link":      {strings.Replace(ctaWidget, "/courses", "javascript:alert(1)", 1), at + "props.button_href"},
		"other video host": {videoAt("https://evil.example/embed/dQw4w9WgXcQ"), at + "props.embed_url"},
		"data video":       {videoAt("data:text/html,x"), at + "props.embed_url"},
		"local video":      {videoAt("http://192.168.0.10/embed/dQw4w9WgXcQ"), at + "props.embed_url"},
		"SVG image":        {strings.Replace(text, image.MediaUrl, "data:image/svg+xml,<svg/>", 1), at + "props.media_url"},
	} {
		for path, method := range map[string]string{"/draft": http.MethodPut, "/publish": http.MethodPost} {
			problem := problemOf(t, it.expect(t, http.StatusBadRequest, call{
				method: method, path: adminHomepagePath + path, token: admin.token,
				body: map[string]any{"layout": homepageLayout(tt.widget)},
			}))
			if problem.Details == nil || len(*problem.Details) != 1 || (*problem.Details)[tt.field] == "" {
				t.Errorf("%s on %s: %+v, want a problem with %s", name, path, problem, tt.field)
			}
		}
	}
	isDefault("after refused layouts")

	// ---- published ----
	published := admins(http.StatusOK, http.MethodPost, "/publish", generated.PublishHomepageRequest{Version: &draft.Version})
	if !published.DraftLayout.IsNull() || published.HasUnpublishedChanges || published.PublishedAt.IsNull() ||
		!sameJSON(t, published.PublishedLayout.MustGet(), []byte(saved)) {
		t.Errorf("published = %+v", published)
	}
	page, body := it.publicHomepage(t)
	if !page.IsCustom || page.PublishedAt.IsNull() || !strings.Contains(body, "Mulai belajar") {
		t.Fatalf("public home page = %s", body)
	}
	if strings.Contains(body, "Rahasia") {
		t.Errorf("a hidden widget is public: %s", body)
	}
	if page.Stats == nil || page.Stats.Courses == nil || page.Stats.Students == nil || page.Stats.Instructors != nil || page.Stats.Categories != nil {
		t.Errorf("stats = %+v, want only what the widget shows", page.Stats)
	}
	// A new draft leaves what visitors see alone.
	next := admins(http.StatusOK, http.MethodPut, "/draft", generated.SaveHomepageDraftRequest{
		Layout: homepageLayout(strings.Replace(ctaWidget, "Mulai belajar", "Versi berikutnya", 1)),
	})
	if _, body = it.publicHomepage(t); !next.HasUnpublishedChanges || strings.Contains(body, "Versi berikutnya") {
		t.Errorf("the second draft is public: %s", body)
	}

	// ---- images ----
	if image.ContentType != "image/png" || image.Width != 16 || image.Height != 16 || !strings.HasPrefix(image.MediaUrl, homepagePath+"/media/") {
		t.Errorf("image = %+v", image)
	}
	served := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: image.MediaUrl})
	if served.header.Get("Content-Type") != "image/png" || served.header.Get("X-Content-Type-Options") != "nosniff" ||
		!strings.Contains(served.header.Get("Cache-Control"), "immutable") || !strings.Contains(served.header.Get("Content-Security-Policy"), "sandbox") ||
		!bytes.HasPrefix(served.body, []byte("\x89PNG")) {
		t.Errorf("image served as %v", served.header)
	}
	for _, missing := range []string{"nope.png", "0b5e1c52-3a4d-4c1e-9f57-0a1b2c3d4e5f.png", "..%2F..%2Ftheme%2Flogos%2Fa.png"} {
		it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: homepagePath + "/media/" + missing})
	}
	for name, raw := range map[string][]byte{
		"icon.svg":  []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
		"fake.png":  []byte("<html><script>alert(1)</script></html>"),
		"trick.png": []byte("\x89PNG\r\n\x1a\n<script>alert(1)</script>"),
		"empty.png": {},
		"huge.png":  append(slices.Clone(png), make([]byte, 5<<20)...),
	} {
		if got := upload(admin.token, name, raw); got.status != http.StatusBadRequest {
			t.Errorf("%s = %d %s, want 400", name, got.status, got.body)
		}
	}
	// The cleanup spares images a layout uses, and takes the others.
	unused := decode[generated.HomepageMedia](t, upload(admin.token, "b.png", testPNGBytes(t, 1, 2, 3)))
	cleaner := worker.NewOrphanCleaner(it.files, it.files, it.reporters, 0, nil)
	if _, err := cleaner.Run(t.Context()); err != nil {
		t.Fatalf("orphan cleanup: %v", err)
	}
	it.expect(t, http.StatusOK, call{method: http.MethodGet, path: image.MediaUrl})
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: unused.MediaUrl})

	// ---- back to the built-in home page ----
	reset := admins(http.StatusOK, http.MethodPost, "/reset", nil)
	if !reset.DraftLayout.IsNull() || !reset.PublishedLayout.IsNull() || !reset.PublishedAt.IsNull() || reset.HasUnpublishedChanges {
		t.Errorf("reset = %+v", reset)
	}
	isDefault("after the reset")

	want := map[string]int{"site.homepage.published": 1, "site.homepage.reset": 1}
	var entries []generated.AuditLogEntry
	eventually(t, "the audit log", func() bool {
		entries = it.auditLog(t, admin.token, url.Values{"actor_id": {admin.ID.String()}, "resource_type": {"homepage"}}).Items
		return len(entries) >= len(want)
	})
	counts := map[string]int{}
	for _, entry := range entries {
		counts[entry.Action]++
		if entry.ResourceId != "home" || entry.ContextType != "system" || entry.Summary == "" {
			t.Errorf("entry = %+v", entry)
		}
	}
	if !maps.Equal(counts, want) {
		t.Errorf("audit log = %v, want %v", counts, want)
	}
}

// sameJSON compares values: PostgreSQL orders the keys of JSONB its own way.
func sameJSON(t *testing.T, a, b []byte) bool {
	t.Helper()
	var compact [2]string
	for i, raw := range [][]byte{a, b} {
		var value any
		if err := json.Unmarshal(raw, &value); err != nil {
			t.Fatalf("JSON %s: %v", raw, err)
		}
		again, err := json.Marshal(value)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		compact[i] = string(again)
	}
	return compact[0] == compact[1]
}
