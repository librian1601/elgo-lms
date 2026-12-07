package rbac

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
)

type fakeStore struct {
	mu     sync.Mutex
	scopes map[string][]ContextRef // by userID + capability
	calls  int
	err    error
}

func (f *fakeStore) grant(userID uuid.UUID, capability string, refs ...ContextRef) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.scopes == nil {
		f.scopes = map[string][]ContextRef{}
	}
	f.scopes[userID.String()+capability] = refs
}

func (f *fakeStore) ListCapabilityScopes(_ context.Context, userID uuid.UUID, capability string) ([]ContextRef, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return f.scopes[userID.String()+capability], f.err
}

type fakeCache struct {
	mu     sync.Mutex
	values map[string]string
	ttls   map[string]time.Duration
	err    error
}

func newFakeCache() *fakeCache {
	return &fakeCache{values: map[string]string{}, ttls: map[string]time.Duration{}}
}

func (f *fakeCache) Get(_ context.Context, key string) (string, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	value, ok := f.values[key]
	return value, ok, f.err
}

func (f *fakeCache) Set(_ context.Context, key, value string, ttl time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.values[key], f.ttls[key] = value, ttl
	return nil
}

func (f *fakeCache) Incr(_ context.Context, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	n := 0
	if raw, ok := f.values[key]; ok {
		parsed, err := strconv.Atoi(raw)
		if err != nil {
			return err
		}
		n = parsed
	}
	f.values[key] = strconv.Itoa(n + 1)
	return nil
}

type resolverFunc func(ContextType, uuid.UUID) ([]ContextRef, error)

func (f resolverFunc) ResolveAncestors(_ context.Context, t ContextType, id uuid.UUID) ([]ContextRef, error) {
	return f(t, id)
}

var (
	categoryID    = uuid.MustParse("01900000-0000-7000-8000-00000000c001")
	courseID      = uuid.MustParse("01900000-0000-7000-8000-00000000c002")
	activityID    = uuid.MustParse("01900000-0000-7000-8000-00000000c003")
	otherCourseID = uuid.MustParse("01900000-0000-7000-8000-00000000c004")

	system   = ContextRef{Type: ContextSystem}
	category = ContextRef{Type: ContextCategory, ID: categoryID}
	course   = ContextRef{Type: ContextCourse, ID: courseID}
	activity = ContextRef{Type: ContextActivity, ID: activityID}
)

// tree is category -> course -> activity; otherCourseID is outside of it.
var tree = resolverFunc(func(t ContextType, id uuid.UUID) ([]ContextRef, error) {
	switch {
	case t == ContextActivity && id == activityID:
		return []ContextRef{course, category}, nil
	case t == ContextCourse && id == courseID:
		return []ContextRef{category}, nil
	default:
		return nil, nil
	}
})

func TestCanHierarchy(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		granted  []ContextRef
		target   ContextType
		targetID *uuid.UUID
		want     bool
	}{
		{"no grant", nil, ContextSystem, nil, false},
		{"system grants system", []ContextRef{system}, ContextSystem, nil, true},
		{"system grants category", []ContextRef{system}, ContextCategory, &categoryID, true},
		{"system grants course", []ContextRef{system}, ContextCourse, &courseID, true},
		{"system grants activity", []ContextRef{system}, ContextActivity, &activityID, true},
		{"category grants course", []ContextRef{category}, ContextCourse, &courseID, true},
		{"category grants activity", []ContextRef{category}, ContextActivity, &activityID, true},
		{"course grants itself", []ContextRef{course}, ContextCourse, &courseID, true},
		{"course grants activity", []ContextRef{course}, ContextActivity, &activityID, true},
		{"course does not grant its category", []ContextRef{course}, ContextCategory, &categoryID, false},
		{"course does not grant system", []ContextRef{course}, ContextSystem, nil, false},
		{"course does not grant a sibling", []ContextRef{course}, ContextCourse, &otherCourseID, false},
		{"activity does not grant its course", []ContextRef{activity}, ContextCourse, &courseID, false},
		{"category does not grant outside", []ContextRef{category}, ContextCourse, &otherCourseID, false},
		{"same id at another level", []ContextRef{{Type: ContextCategory, ID: courseID}}, ContextCourse, &courseID, false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			userID := uuid.New()
			store := &fakeStore{}
			store.grant(userID, "course:edit", tt.granted...)
			checker := NewChecker(store, newFakeCache(), tree, slog.New(slog.DiscardHandler))

			// The second round answers from the cache.
			for range 2 {
				got, err := checker.Can(t.Context(), userID, "course:edit", tt.target, tt.targetID)
				if err != nil {
					t.Fatalf("Can: %v", err)
				}
				if got != tt.want {
					t.Fatalf("Can = %v, want %v", got, tt.want)
				}
			}
			if store.calls != 1 {
				t.Errorf("store calls = %d, want 1", store.calls)
			}
		})
	}
}

func TestCanDefaultResolverInheritsFromSystem(t *testing.T) {
	t.Parallel()

	userID := uuid.New()
	store := &fakeStore{}
	store.grant(userID, "course:read", system)
	store.grant(userID, "course:edit", category)
	checker := NewChecker(store, newFakeCache(), nil, slog.New(slog.DiscardHandler))

	if ok, err := checker.Can(t.Context(), userID, "course:read", ContextCourse, &courseID); err != nil || !ok {
		t.Errorf("system grant: %v, %v", ok, err)
	}
	if ok, err := checker.Can(t.Context(), userID, "course:edit", ContextCourse, &courseID); err != nil || ok {
		t.Errorf("category grant without a hierarchy: %v, %v", ok, err)
	}
}

func TestCanRejectsInvalidContextAndFailsClosed(t *testing.T) {
	t.Parallel()

	userID := uuid.New()
	broken := errors.New("boom")
	failingResolver := resolverFunc(func(ContextType, uuid.UUID) ([]ContextRef, error) { return nil, broken })

	tests := []struct {
		name     string
		store    *fakeStore
		resolver ContextResolver
		target   ContextType
		targetID *uuid.UUID
		want     error
	}{
		{"system with id", &fakeStore{}, tree, ContextSystem, &courseID, apperr.ErrValidation},
		{"course without id", &fakeStore{}, tree, ContextCourse, nil, apperr.ErrValidation},
		{"nil uuid", &fakeStore{}, tree, ContextCourse, &uuid.Nil, apperr.ErrValidation},
		{"unknown type", &fakeStore{}, tree, "galaxy", &courseID, apperr.ErrValidation},
		{"store error", &fakeStore{err: broken}, tree, ContextSystem, nil, broken},
		{"resolver error", &fakeStore{}, failingResolver, ContextCourse, &courseID, broken},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tt.store.grant(userID, "x", category)
			checker := NewChecker(tt.store, newFakeCache(), tt.resolver, slog.New(slog.DiscardHandler))
			got, err := checker.Can(t.Context(), userID, "x", tt.target, tt.targetID)
			if got || !errors.Is(err, tt.want) {
				t.Errorf("Can = %v, %v; want false, %v", got, err, tt.want)
			}
		})
	}
}

func TestInvalidateUser(t *testing.T) {
	t.Parallel()

	userID, otherID := uuid.New(), uuid.New()
	store := &fakeStore{}
	store.grant(userID, "user:read", system)
	store.grant(otherID, "user:read", system)
	cache := newFakeCache()
	checker := NewChecker(store, cache, nil, slog.New(slog.DiscardHandler))

	can := func(id uuid.UUID) bool {
		t.Helper()
		ok, err := checker.Can(t.Context(), id, "user:read", ContextSystem, nil)
		if err != nil {
			t.Fatalf("Can: %v", err)
		}
		return ok
	}

	if !can(userID) || !can(otherID) {
		t.Fatal("expected both users to be allowed")
	}
	for key, ttl := range cache.ttls {
		if ttl != CacheTTL {
			t.Errorf("%s ttl = %v", key, ttl)
		}
	}

	store.grant(userID, "user:read")
	store.grant(otherID, "user:read")
	if !can(userID) {
		t.Fatal("expected the cached answer before invalidation")
	}

	// Invalidation must work even if the request that changed the role is gone.
	cancelled, cancel := context.WithCancel(t.Context())
	cancel()
	if err := checker.InvalidateUser(cancelled, userID); err != nil {
		t.Fatalf("InvalidateUser: %v", err)
	}
	if can(userID) {
		t.Error("invalidated user is still allowed")
	}
	if !can(otherID) {
		t.Error("invalidating one user affected another")
	}
}

func TestCacheOutageFallsBackToStore(t *testing.T) {
	t.Parallel()

	userID := uuid.New()
	store := &fakeStore{}
	store.grant(userID, "user:read", system)
	cache := newFakeCache()
	cache.err = errors.New("redis: connection refused")
	var logs strings.Builder
	checker := NewChecker(store, cache, nil, slog.New(slog.NewTextHandler(&logs, nil)))

	for range 2 {
		ok, err := checker.Can(t.Context(), userID, "user:read", ContextSystem, nil)
		if err != nil || !ok {
			t.Fatalf("Can = %v, %v", ok, err)
		}
	}
	if store.calls != 2 {
		t.Errorf("store calls = %d, want 2", store.calls)
	}
	if !strings.Contains(logs.String(), "level=WARN") {
		t.Errorf("no warning logged: %q", logs.String())
	}
	if err := checker.InvalidateUser(t.Context(), userID); err == nil {
		t.Error("InvalidateUser must report the failure")
	}
}

func TestRequireCapability(t *testing.T) {
	t.Parallel()

	allowedID, deniedID := uuid.New(), uuid.New()
	store := &fakeStore{}
	store.grant(allowedID, "user:read", system)
	checker := NewChecker(store, newFakeCache(), nil, slog.New(slog.DiscardHandler))

	tests := []struct {
		name   string
		userID *uuid.UUID
		want   error
	}{
		{"anonymous", nil, apperr.ErrUnauthorized},
		{"denied", &deniedID, apperr.ErrForbidden},
		{"allowed", &allowedID, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var got error
			reached := false
			handler := RequireCapability(checker, "user:read", func(_ http.ResponseWriter, _ *http.Request, err error) {
				got = err
			})(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))

			ctx := t.Context()
			if tt.userID != nil {
				ctx = authctx.WithUserID(ctx, *tt.userID)
			}
			handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, http.MethodGet, "/", nil))

			if !errors.Is(got, tt.want) || reached != (tt.want == nil) {
				t.Errorf("error = %v, reached = %v", got, reached)
			}
		})
	}
}
