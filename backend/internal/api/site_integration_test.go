package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/site"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
)

const sitePath = "/api/v1/site"

// legacyOverrideKey is the per-user override flag that earlier releases stored
// and served. It must never appear in a response again.
const legacyOverrideKey = "allow_user_locale_override"

// siteSnapshot is the state the site test must leave as it found it: the other
// rows of institution_settings (such as the theme's) and the test Redis keys.
type siteSnapshot struct {
	otherRows string
	redisKeys []string
}

func (it *integration) snapshotSite(t *testing.T) siteSnapshot {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()
	var snapshot siteSnapshot
	err := it.pool.QueryRow(ctx,
		`SELECT COALESCE(string_agg(key || '@' || updated_at::text, ',' ORDER BY key), '')
		 FROM institution_settings WHERE key <> $1`, site.SettingKey,
	).Scan(&snapshot.otherRows)
	if err != nil {
		t.Fatalf("snapshot institution_settings: %v", err)
	}
	snapshot.redisKeys = it.scanKeys(ctx, t, "*")
	slices.Sort(snapshot.redisKeys)
	return snapshot
}

func (it *integration) cleanSiteState(t *testing.T) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()
	if _, err := it.pool.Exec(ctx, "DELETE FROM institution_settings WHERE key = $1", site.SettingKey); err != nil {
		t.Errorf("clean site settings row: %v", err)
	}
	if err := it.redis.Del(ctx, site.CacheKey).Err(); err != nil {
		t.Errorf("clean site settings cache: %v", err)
	}
}

// assertSiteLeftNothing checks that the site row and cache entry are gone and
// that nothing else in institution_settings or the test Redis database changed.
func (it *integration) assertSiteLeftNothing(t *testing.T, before siteSnapshot) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
	defer cancel()

	if rows := it.siteRows(ctx, t); rows != 0 {
		t.Errorf("site_settings rows after the test = %d, want 0", rows)
	}
	cached, err := it.redis.Exists(ctx, site.CacheKey).Result()
	if err != nil || cached != 0 {
		t.Errorf("%s after the test: exists = %d, err = %v", site.CacheKey, cached, err)
	}
	after := it.snapshotSite(t)
	if after.otherRows != before.otherRows {
		t.Errorf("other institution_settings rows changed: %q, want %q", after.otherRows, before.otherRows)
	}
	for _, key := range after.redisKeys {
		if _, found := slices.BinarySearch(before.redisKeys, key); !found {
			t.Errorf("redis key %q was left behind", key)
		}
	}
}

func (it *integration) siteRows(ctx context.Context, t *testing.T) int {
	t.Helper()
	var rows int
	if err := it.pool.QueryRow(ctx,
		"SELECT COUNT(*) FROM institution_settings WHERE key = $1", site.SettingKey,
	).Scan(&rows); err != nil {
		t.Fatalf("count site_settings rows: %v", err)
	}
	return rows
}

func assertSite(t *testing.T, step string, r reply, locale generated.SiteLocale) generated.SiteSettings {
	t.Helper()
	got := decode[generated.SiteSettings](t, r)
	if got.DefaultLocale != locale {
		t.Fatalf("%s: default_locale = %s, want %s", step, got.DefaultLocale, locale)
	}
	if got.SupportedLocales == nil || !slices.Equal(*got.SupportedLocales, []generated.SiteLocale{generated.Id, generated.En}) {
		t.Fatalf("%s: supported_locales = %v, want [id en]", step, got.SupportedLocales)
	}
	if bytes.Contains(r.body, []byte(legacyOverrideKey)) {
		t.Fatalf("%s: body still carries %s: %s", step, legacyOverrideKey, r.body)
	}
	return got
}

// storedSite returns the site_settings payload and who saved it.
func (it *integration) storedSite(t *testing.T) (map[string]any, uuid.UUID) {
	t.Helper()
	var updatedBy uuid.UUID
	var payload []byte
	if err := it.pool.QueryRow(t.Context(),
		"SELECT updated_by, payload FROM institution_settings WHERE key = $1", site.SettingKey,
	).Scan(&updatedBy, &payload); err != nil {
		t.Fatalf("read site_settings row: %v", err)
	}
	var stored map[string]any
	if err := json.Unmarshal(payload, &stored); err != nil {
		t.Fatalf("stored payload %s: %v", payload, err)
	}
	return stored, updatedBy
}

func nextSiteEvent(t *testing.T, ch <-chan eventbus.Event) site.SettingsUpdated {
	t.Helper()
	raw := nextEvent(t, ch)
	event, ok := raw.(site.SettingsUpdated)
	if !ok {
		t.Fatalf("event = %T, want site.SettingsUpdated", raw)
	}
	return event
}

func TestIntegrationSiteSettings(t *testing.T) {
	it := newIntegration(t, nil)
	it.cleanSiteState(t)
	before := it.snapshotSite(t)
	// Registered before the users exist, so it runs after they are removed.
	t.Cleanup(func() {
		it.cleanSiteState(t)
		// The harness removes these later still; the snapshot needs them gone now.
		it.removeLoginCounters(t)
		it.assertSiteLeftNothing(t, before)
	})

	admin := it.member(t, "system_admin")
	teacher := it.member(t, "teacher")
	student := it.member(t, "student")
	events := it.events(site.EventSettingsUpdated)

	// 1. Anonymous visitors get the built-in defaults, with a validator.
	defaultReply := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: sitePath})
	defaults := assertSite(t, "defaults", defaultReply, generated.Id)
	if defaults.UpdatedAt != nil || bytes.Contains(defaultReply.body, []byte("updated_at")) {
		t.Errorf("defaults carry updated_at: %s", defaultReply.body)
	}
	defaultETag := defaultReply.header.Get("ETag")
	if defaultETag == "" || defaultReply.header.Get("Cache-Control") == "" {
		t.Fatalf("GET %s headers = %v, want ETag and Cache-Control", sitePath, defaultReply.header)
	}
	if cached, err := it.redis.Exists(t.Context(), site.CacheKey).Result(); err != nil || cached != 1 {
		t.Errorf("%s after the first read: exists = %d, err = %v", site.CacheKey, cached, err)
	}
	notModified := it.getWithHeaders(t, sitePath, map[string]string{"If-None-Match": defaultETag})
	if notModified.status != http.StatusNotModified || len(notModified.body) != 0 || notModified.header.Get("ETag") != defaultETag {
		t.Fatalf("GET with the default ETag = %d %q (ETag %q), want an empty 304", notModified.status, notModified.body, notModified.header.Get("ETag"))
	}

	// 2. Only system:manage may change the settings.
	english := generated.UpdateSiteSettingsRequest{DefaultLocale: generated.En}
	it.expect(t, http.StatusUnauthorized, call{method: http.MethodPut, path: sitePath, body: english})
	for _, nonAdmin := range []member{teacher, student} {
		it.expect(t, http.StatusForbidden, call{method: http.MethodPut, path: sitePath, token: nonAdmin.token, body: english})
	}
	if rows := it.siteRows(t.Context(), t); rows != 0 {
		t.Fatalf("refused updates stored %d rows", rows)
	}
	assertNoEvent(t, events)

	// 3. The admin switches the whole site to English.
	savedReply := it.expect(t, http.StatusOK, call{method: http.MethodPut, path: sitePath, token: admin.token, body: english})
	saved := assertSite(t, "saved", savedReply, generated.En)
	if saved.UpdatedAt == nil {
		t.Fatal("saved settings have no updated_at")
	}
	savedETag := savedReply.header.Get("ETag")
	if savedETag == "" || savedETag == defaultETag {
		t.Fatalf("ETag after saving = %q, want a new one (default %q)", savedETag, defaultETag)
	}
	event := nextSiteEvent(t, events)
	if event.ActorID != admin.ID || event.DefaultLocale != site.LocaleEN || !event.OccurredAt.Equal(*saved.UpdatedAt) {
		t.Errorf("site.settings_updated = %+v", event)
	}
	if stored, updatedBy := it.storedSite(t); updatedBy != admin.ID || len(stored) != 1 || stored["default_locale"] != "en" {
		t.Errorf("stored row = %v by %s, want only default_locale en by %s", stored, updatedBy, admin.ID)
	}

	// 4. Visitors see the change: the old ETag misses, the new one is 304.
	stale := it.getWithHeaders(t, sitePath, map[string]string{"If-None-Match": defaultETag})
	if stale.status != http.StatusOK || stale.header.Get("ETag") != savedETag {
		t.Fatalf("GET with the stale ETag = %d (ETag %q), want 200 with %q", stale.status, stale.header.Get("ETag"), savedETag)
	}
	assertSite(t, "after saving", stale, generated.En)
	fresh := it.getWithHeaders(t, sitePath, map[string]string{"If-None-Match": `W/"other", ` + savedETag})
	if fresh.status != http.StatusNotModified {
		t.Fatalf("GET with the saved ETag = %d, want 304", fresh.status)
	}
	// PostgreSQL alone yields the same representation as the cache.
	if err := it.redis.Del(t.Context(), site.CacheKey).Err(); err != nil {
		t.Fatalf("flush %s: %v", site.CacheKey, err)
	}
	fromDB := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: sitePath})
	assertSite(t, "from PostgreSQL", fromDB, generated.En)
	if fromDB.header.Get("ETag") != savedETag {
		t.Errorf("ETag from PostgreSQL = %q, want %q", fromDB.header.Get("ETag"), savedETag)
	}

	// 5. Saving again updates the existing row.
	indonesian := generated.UpdateSiteSettingsRequest{DefaultLocale: generated.Id}
	resavedReply := it.expect(t, http.StatusOK, call{method: http.MethodPut, path: sitePath, token: admin.token, body: indonesian})
	assertSite(t, "saved again", resavedReply, generated.Id)
	resavedETag := resavedReply.header.Get("ETag")
	// The values equal the defaults, but updated_at tells them apart.
	if resavedETag == savedETag || resavedETag == defaultETag {
		t.Errorf("ETag after saving again = %q, want a new one", resavedETag)
	}
	if event = nextSiteEvent(t, events); event.DefaultLocale != site.LocaleID {
		t.Errorf("second site.settings_updated = %+v", event)
	}
	if rows := it.siteRows(t.Context(), t); rows != 1 {
		t.Errorf("site_settings rows = %d, want 1", rows)
	}

	// 6. Unknown locales are refused and change nothing.
	for _, locale := range []string{"fr", "ar", "EN", "en-US", " en", ""} {
		refused := it.expect(t, http.StatusBadRequest, call{
			method: http.MethodPut, path: sitePath, token: admin.token,
			body: generated.UpdateSiteSettingsRequest{DefaultLocale: generated.SiteLocale(locale)},
		})
		problem := decode[generated.ProblemDetail](t, refused)
		if problem.Details == nil || (*problem.Details)["default_locale"] == "" {
			t.Errorf("locale %q: problem = %s, want details for default_locale", locale, refused.body)
		}
	}
	// Not a string at all: refused before it reaches the handler.
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPut, path: sitePath, token: admin.token,
		body: map[string]any{"default_locale": 7},
	})
	assertNoEvent(t, events)
	unchanged := it.getWithHeaders(t, sitePath, map[string]string{"If-None-Match": resavedETag})
	if unchanged.status != http.StatusNotModified {
		t.Errorf("refused updates changed the settings: GET = %d %s", unchanged.status, unchanged.body)
	}

	// 7. Rows and cache entries written by earlier releases still carry the
	// per-user override flag. They keep serving the locale, without the flag,
	// and the next save drops it from the row.
	if _, err := it.pool.Exec(t.Context(),
		"UPDATE institution_settings SET payload = $2 WHERE key = $1",
		site.SettingKey, []byte(`{"default_locale":"en","`+legacyOverrideKey+`":false}`),
	); err != nil {
		t.Fatalf("store a legacy payload: %v", err)
	}
	if err := it.redis.Del(t.Context(), site.CacheKey).Err(); err != nil {
		t.Fatalf("flush %s: %v", site.CacheKey, err)
	}
	legacyRow := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: sitePath})
	assertSite(t, "legacy row", legacyRow, generated.En)

	cachedRaw, err := it.redis.Get(t.Context(), site.CacheKey).Bytes()
	if err != nil {
		t.Fatalf("read %s: %v", site.CacheKey, err)
	}
	var cachedEntry map[string]any
	if err = json.Unmarshal(cachedRaw, &cachedEntry); err != nil {
		t.Fatalf("cached entry %s: %v", cachedRaw, err)
	}
	if _, found := cachedEntry[legacyOverrideKey]; found {
		t.Errorf("cached entry %s still carries %s", cachedRaw, legacyOverrideKey)
	}
	cachedEntry[legacyOverrideKey] = true
	legacyEntry, err := json.Marshal(cachedEntry)
	if err != nil {
		t.Fatalf("encode legacy cache entry: %v", err)
	}
	if err = it.redis.Set(t.Context(), site.CacheKey, legacyEntry, time.Minute).Err(); err != nil {
		t.Fatalf("store a legacy cache entry: %v", err)
	}
	legacyCached := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: sitePath})
	assertSite(t, "legacy cache entry", legacyCached, generated.En)
	if legacyCached.header.Get("ETag") != legacyRow.header.Get("ETag") {
		t.Errorf("ETag from the legacy cache entry = %q, want %q", legacyCached.header.Get("ETag"), legacyRow.header.Get("ETag"))
	}

	it.expect(t, http.StatusOK, call{method: http.MethodPut, path: sitePath, token: admin.token, body: indonesian})
	if event = nextSiteEvent(t, events); event.DefaultLocale != site.LocaleID {
		t.Errorf("site.settings_updated after the legacy row = %+v", event)
	}
	if stored, _ := it.storedSite(t); len(stored) != 1 || stored["default_locale"] != "id" {
		t.Errorf("stored row after saving over the legacy row = %v, want only default_locale id", stored)
	}
}
