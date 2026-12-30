package site

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

// ---- fakes ----

type fakeStore struct {
	mu        sync.Mutex
	record    *Record
	updatedBy uuid.UUID
	gets      int
	upserts   int
	getErr    error
	upsertErr error
	now       time.Time
}

func (f *fakeStore) Get(context.Context) (Record, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gets++
	if f.getErr != nil {
		return Record{}, f.getErr
	}
	if f.record == nil {
		return Record{}, fmt.Errorf("fake: %w", apperr.ErrNotFound)
	}
	return *f.record, nil
}

func (f *fakeStore) Upsert(_ context.Context, payload []byte, updatedBy uuid.UUID) (Record, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.upserts++
	if f.upsertErr != nil {
		return Record{}, f.upsertErr
	}
	f.record = &Record{Payload: payload, UpdatedAt: f.now}
	f.updatedBy = updatedBy
	return *f.record, nil
}

type fakeCache struct {
	mu      sync.Mutex
	entries map[string][]byte
	ops     []string
	getErr  error
	setErr  error
}

func newFakeCache() *fakeCache { return &fakeCache{entries: map[string][]byte{}} }

func (f *fakeCache) Get(_ context.Context, key string) ([]byte, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ops = append(f.ops, "get")
	if f.getErr != nil {
		return nil, false, f.getErr
	}
	value, ok := f.entries[key]
	return value, ok, nil
}

func (f *fakeCache) Set(_ context.Context, key string, value []byte, ttl time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ops = append(f.ops, "set")
	if ttl <= 0 {
		return errors.New("fake cache: entries must expire")
	}
	if f.setErr != nil {
		return f.setErr
	}
	f.entries[key] = value
	return nil
}

func (f *fakeCache) Delete(_ context.Context, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ops = append(f.ops, "delete")
	delete(f.entries, key)
	return nil
}

func (f *fakeCache) cached(t *testing.T) (Settings, bool) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	raw, ok := f.entries[CacheKey]
	if !ok {
		return Settings{}, false
	}
	var settings Settings
	if err := json.Unmarshal(raw, &settings); err != nil {
		t.Fatalf("cached entry %s: %v", raw, err)
	}
	return settings, true
}

// fakeAuthorizer grants system:manage in the system context to admins only.
type fakeAuthorizer struct {
	admins map[uuid.UUID]bool
	err    error
}

func (f fakeAuthorizer) Can(_ context.Context, userID uuid.UUID, capability string, contextType rbac.ContextType, contextID *uuid.UUID) (bool, error) {
	if f.err != nil {
		return false, f.err
	}
	return capability == CapSystemManage && contextType == rbac.ContextSystem && contextID == nil && f.admins[userID], nil
}

type fakePublisher struct {
	mu     sync.Mutex
	events []eventbus.Event
}

func (f *fakePublisher) PublishAsync(_ context.Context, event eventbus.Event) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, event)
	return nil
}

func (f *fakePublisher) published() []eventbus.Event {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]eventbus.Event(nil), f.events...)
}

type fixture struct {
	store     *fakeStore
	cache     *fakeCache
	publisher *fakePublisher
	service   *Service
	admin     uuid.UUID
	teacher   uuid.UUID
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{
		store:     &fakeStore{now: time.Date(2026, 12, 9, 12, 0, 0, 123456000, time.UTC)},
		cache:     newFakeCache(),
		publisher: &fakePublisher{},
		admin:     uuid.New(),
		teacher:   uuid.New(),
	}
	f.service = NewService(Dependencies{
		Store:      f.store,
		Cache:      f.cache,
		Authorizer: fakeAuthorizer{admins: map[uuid.UUID]bool{f.admin: true}},
		Publisher:  f.publisher,
		Logger:     slog.New(slog.DiscardHandler),
	})
	return f
}

// ---- service ----

func TestGetServesDefaultsAndCachesThem(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	for range 3 {
		got, err := f.service.Get(t.Context())
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if got.ETag() != Default().ETag() {
			t.Fatalf("Get = %+v, want the defaults", got)
		}
	}
	if f.store.gets != 1 {
		t.Errorf("store reads = %d, want 1 (later reads hit the cache)", f.store.gets)
	}
	if cached, ok := f.cache.cached(t); !ok || cached.ETag() != Default().ETag() {
		t.Errorf("cached = %+v, %t, want the defaults", cached, ok)
	}
}

func TestGetSurvivesCacheFailures(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.cache.getErr = errors.New("redis down")
	f.cache.setErr = errors.New("redis down")
	f.store.record = &Record{Payload: []byte(`{"default_locale":"en"}`), UpdatedAt: f.store.now}

	got, err := f.service.Get(t.Context())
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.DefaultLocale != LocaleEN {
		t.Errorf("Get = %+v, want the stored settings", got)
	}
}

// Rows and cache entries written before the per-user override was removed
// still carry allow_user_locale_override; they must keep serving the locale.
func TestGetServesLegacyPayloads(t *testing.T) {
	t.Parallel()

	t.Run("stored row", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		f.store.record = &Record{
			Payload:   []byte(`{"default_locale":"en","allow_user_locale_override":false}`),
			UpdatedAt: f.store.now,
		}

		got, err := f.service.Get(t.Context())
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if got.DefaultLocale != LocaleEN || got.UpdatedAt == nil || !got.UpdatedAt.Equal(f.store.now) {
			t.Fatalf("Get = %+v, want en saved at %v", got, f.store.now)
		}
		// The entry it caches is in the current shape.
		f.cache.mu.Lock()
		raw := string(f.cache.entries[CacheKey])
		f.cache.mu.Unlock()
		if strings.Contains(raw, "allow_user_locale_override") {
			t.Errorf("cached entry %s still carries the removed key", raw)
		}
	})

	t.Run("cache entry", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		f.cache.entries[CacheKey] = []byte(`{"default_locale":"en","allow_user_locale_override":true,"updated_at":"2026-12-09T12:00:00Z"}`)

		got, err := f.service.Get(t.Context())
		if err != nil {
			t.Fatalf("Get: %v", err)
		}
		if got.DefaultLocale != LocaleEN || got.UpdatedAt == nil || f.store.gets != 0 {
			t.Fatalf("Get = %+v after %d store reads, want en from the cache", got, f.store.gets)
		}
	})
}

func TestGetReadsThroughUnusableCacheEntries(t *testing.T) {
	t.Parallel()

	for name, entry := range map[string]string{
		"garbage":            `not json`,
		"unsupported locale": `{"default_locale":"ar"}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.cache.entries[CacheKey] = []byte(entry)

			got, err := f.service.Get(t.Context())
			if err != nil {
				t.Fatalf("Get: %v", err)
			}
			if got.ETag() != Default().ETag() || f.store.gets != 1 {
				t.Errorf("Get = %+v after %d store reads, want the defaults from the store", got, f.store.gets)
			}
		})
	}
}

func TestGetFailsWhenTheStoreFails(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.store.getErr = errors.New("connection refused")

	if _, err := f.service.Get(t.Context()); err == nil || errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("Get = %v, want the store error", err)
	}
	if _, ok := f.cache.cached(t); ok {
		t.Error("a failed read was cached")
	}
}

func TestUpdate(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	// Warm the cache with the defaults, as a public visitor would.
	if _, err := f.service.Get(t.Context()); err != nil {
		t.Fatalf("Get: %v", err)
	}

	saved, err := f.service.Update(t.Context(), f.admin, Input{DefaultLocale: LocaleEN})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if saved.DefaultLocale != LocaleEN || saved.UpdatedAt == nil || !saved.UpdatedAt.Equal(f.store.now) {
		t.Fatalf("Update = %+v", saved)
	}
	if f.store.updatedBy != f.admin {
		t.Errorf("updated_by = %s, want the admin %s", f.store.updatedBy, f.admin)
	}
	var stored map[string]any
	if err = json.Unmarshal(f.store.record.Payload, &stored); err != nil {
		t.Fatalf("stored payload: %v", err)
	}
	if len(stored) != 1 || stored["default_locale"] != "en" {
		t.Errorf("stored payload = %v, want only default_locale", stored)
	}

	// The stale defaults were dropped and replaced by what was saved.
	ops := f.cache.ops
	if n := len(ops); n < 2 || ops[n-2] != "delete" || ops[n-1] != "set" {
		t.Errorf("cache operations = %v, want to end with delete, set", ops)
	}
	if cached, ok := f.cache.cached(t); !ok || cached.ETag() != saved.ETag() {
		t.Errorf("cached = %+v, want %+v", cached, saved)
	}
	got, err := f.service.Get(t.Context())
	if err != nil || got.ETag() != saved.ETag() {
		t.Errorf("Get after Update = %+v, %v, want %+v", got, err, saved)
	}

	events := f.publisher.published()
	if len(events) != 1 {
		t.Fatalf("events = %v, want one", events)
	}
	event, ok := events[0].(SettingsUpdated)
	if !ok || event.EventName() != "site.settings_updated" || event.ActorID != f.admin ||
		event.DefaultLocale != LocaleEN || !event.OccurredAt.Equal(f.store.now) ||
		!slices.Equal(event.ChangedFields, []string{"default_locale"}) {
		t.Errorf("event = %#v", events[0])
	}
}

func TestUpdateRejections(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		actor   func(*fixture) uuid.UUID
		input   Input
		setup   func(*fixture)
		wantErr error
	}{
		{
			name:    "non-admin",
			actor:   func(f *fixture) uuid.UUID { return f.teacher },
			input:   Input{DefaultLocale: LocaleEN},
			wantErr: apperr.ErrForbidden,
		},
		{
			// Authorization comes first, so a non-admin learns nothing about the rules.
			name:    "non-admin with an invalid locale",
			actor:   func(f *fixture) uuid.UUID { return f.teacher },
			input:   Input{DefaultLocale: "fr"},
			wantErr: apperr.ErrForbidden,
		},
		{
			name:    "unknown locale",
			actor:   func(f *fixture) uuid.UUID { return f.admin },
			input:   Input{DefaultLocale: "fr"},
			wantErr: apperr.ErrValidation,
		},
		{
			name:    "missing locale",
			actor:   func(f *fixture) uuid.UUID { return f.admin },
			input:   Input{},
			wantErr: apperr.ErrValidation,
		},
		{
			name:  "authorizer failure",
			actor: func(f *fixture) uuid.UUID { return f.admin },
			input: Input{DefaultLocale: LocaleEN},
			setup: func(f *fixture) {
				f.service.authorizer = fakeAuthorizer{err: errors.New("rbac unavailable")}
			},
		},
		{
			name:  "store failure",
			actor: func(f *fixture) uuid.UUID { return f.admin },
			input: Input{DefaultLocale: LocaleEN},
			setup: func(f *fixture) { f.store.upsertErr = errors.New("connection reset") },
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			if tt.setup != nil {
				tt.setup(f)
			}

			_, err := f.service.Update(t.Context(), tt.actor(f), tt.input)
			switch {
			case err == nil:
				t.Fatal("Update succeeded")
			case tt.wantErr != nil && !errors.Is(err, tt.wantErr):
				t.Fatalf("Update = %v, want %v", err, tt.wantErr)
			case tt.wantErr == nil && (errors.Is(err, apperr.ErrForbidden) || errors.Is(err, apperr.ErrValidation)):
				t.Fatalf("Update = %v, want an internal error", err)
			}
			if f.store.record != nil {
				t.Errorf("rejected update was stored: %s", f.store.record.Payload)
			}
			if len(f.cache.ops) != 0 {
				t.Errorf("rejected update touched the cache: %v", f.cache.ops)
			}
			if events := f.publisher.published(); len(events) != 0 {
				t.Errorf("rejected update published %v", events)
			}
		})
	}
}

// ---- handler ----

func TestGetSiteSettingsHandler(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	h := NewHandler(f.service)

	response, err := h.GetSiteSettings(t.Context(), generated.GetSiteSettingsRequestObject{})
	if err != nil {
		t.Fatalf("GetSiteSettings: %v", err)
	}
	rec := httptest.NewRecorder()
	if err = response.VisitGetSiteSettingsResponse(rec); err != nil {
		t.Fatalf("write: %v", err)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("code = %d, want 200", rec.Code)
	}
	etag := rec.Header().Get("ETag")
	if etag != Default().ETag() || rec.Header().Get("Cache-Control") != cacheControl {
		t.Errorf("headers = %v", rec.Header())
	}
	var parsed generated.SiteSettings
	if err = json.Unmarshal(rec.Body.Bytes(), &parsed); err != nil {
		t.Fatalf("decode %s: %v", rec.Body, err)
	}
	if parsed.DefaultLocale != "id" || parsed.UpdatedAt != nil {
		t.Errorf("parsed = %+v, want default_locale=id and nil updated_at", parsed)
	}
	if parsed.SupportedLocales == nil || len(*parsed.SupportedLocales) != 2 ||
		(*parsed.SupportedLocales)[0].Code != "id" || (*parsed.SupportedLocales)[1].Code != "en" ||
		!(*parsed.SupportedLocales)[0].IsBuiltin || !(*parsed.SupportedLocales)[1].IsBuiltin {
		t.Errorf("supported_locales = %+v, want built-in [id en]", parsed.SupportedLocales)
	}

	for _, header := range []string{etag, "W/" + etag, `"stale", ` + etag, "*"} {
		response, err = h.GetSiteSettings(t.Context(), generated.GetSiteSettingsRequestObject{
			Params: generated.GetSiteSettingsParams{IfNoneMatch: &header},
		})
		if err != nil {
			t.Fatalf("GetSiteSettings: %v", err)
		}
		rec = httptest.NewRecorder()
		if err = response.VisitGetSiteSettingsResponse(rec); err != nil {
			t.Fatalf("write: %v", err)
		}
		if rec.Code != http.StatusNotModified || rec.Body.Len() != 0 || rec.Header().Get("ETag") != etag {
			t.Errorf("If-None-Match %s: code = %d, body = %q, ETag = %q", header, rec.Code, rec.Body, rec.Header().Get("ETag"))
		}
	}
}

func TestUpdateSiteSettingsHandler(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	h := NewHandler(f.service)
	body := &generated.UpdateSiteSettingsRequest{DefaultLocale: "en"}

	if _, err := h.UpdateSiteSettings(t.Context(), generated.UpdateSiteSettingsRequestObject{Body: body}); !errors.Is(err, apperr.ErrUnauthorized) {
		t.Errorf("anonymous update = %v, want ErrUnauthorized", err)
	}
	adminCtx := authctx.WithUserID(t.Context(), f.admin)
	if _, err := h.UpdateSiteSettings(adminCtx, generated.UpdateSiteSettingsRequestObject{}); !errors.Is(err, apperr.ErrValidation) {
		t.Errorf("update without body = %v, want ErrValidation", err)
	}

	response, err := h.UpdateSiteSettings(adminCtx, generated.UpdateSiteSettingsRequestObject{Body: body})
	if err != nil {
		t.Fatalf("UpdateSiteSettings: %v", err)
	}
	updated, isOK := response.(generated.UpdateSiteSettings200JSONResponse)
	if !isOK {
		t.Fatalf("response = %T", response)
	}
	if updated.Body.DefaultLocale != "en" ||
		updated.Body.UpdatedAt == nil || updated.Body.SupportedLocales == nil || len(*updated.Body.SupportedLocales) != 2 {
		t.Errorf("body = %+v", updated.Body)
	}
	saved, err := f.service.Get(t.Context())
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if updated.Headers.ETag == nil || *updated.Headers.ETag != saved.ETag() || *updated.Headers.ETag == Default().ETag() {
		t.Errorf("ETag = %v, want %s", updated.Headers.ETag, saved.ETag())
	}
}
