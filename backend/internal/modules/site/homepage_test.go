package site

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// fakeHomepageStore keeps the home page in memory.
type fakeHomepageStore struct {
	record HomepageRecord
	err    error
}

func (f *fakeHomepageStore) GetHomepage(context.Context) (HomepageRecord, error) {
	return f.record, f.err
}

func (f *fakeHomepageStore) GetPublishedHomepage(context.Context) ([]byte, *time.Time, error) {
	return f.record.Published, f.record.PublishedAt, f.err
}

func (f *fakeHomepageStore) write(version int, change func(*HomepageRecord)) (HomepageRecord, error) {
	if version != f.record.Version {
		return HomepageRecord{}, apperr.Conflict("homepage_changed", "changed")
	}
	change(&f.record)
	f.record.Version++
	f.record.HasUnpublishedChanges = f.record.Draft != nil && string(f.record.Draft) != string(f.record.Published)
	return f.record, nil
}

func (f *fakeHomepageStore) SaveHomepageDraft(_ context.Context, layout []byte, version int, _ uuid.UUID) (HomepageRecord, error) {
	return f.write(version, func(r *HomepageRecord) { r.Draft = layout })
}

func (f *fakeHomepageStore) PublishHomepage(_ context.Context, layout []byte, version int, _ uuid.UUID) (HomepageRecord, error) {
	at := time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC)
	return f.write(version, func(r *HomepageRecord) { r.Draft, r.Published, r.PublishedAt = nil, layout, &at })
}

func (f *fakeHomepageStore) ResetHomepage(_ context.Context, version int) (HomepageRecord, error) {
	return f.write(version, func(r *HomepageRecord) { r.Draft, r.Published, r.PublishedAt = nil, nil, nil })
}

type fakeCounter struct {
	calls int
	err   error
}

func (f *fakeCounter) CountInstitution(context.Context) (InstitutionCounts, error) {
	f.calls++
	return InstitutionCounts{Courses: 4, Students: 30, Instructors: 3, Categories: 2}, f.err
}

type homepageFixture struct {
	*fixture
	pages   *fakeHomepageStore
	counter *fakeCounter
}

func newHomepageFixture(t *testing.T) *homepageFixture {
	t.Helper()
	f := &homepageFixture{fixture: newFixture(t), pages: &fakeHomepageStore{record: HomepageRecord{Version: 1}}, counter: &fakeCounter{}}
	f.service = NewService(Dependencies{
		Store: f.store, Cache: f.cache, Publisher: f.publisher, Homepage: f.pages, Counter: f.counter,
		Authorizer: fakeAuthorizer{admins: map[uuid.UUID]bool{f.admin: true}},
		Logger:     slog.New(slog.DiscardHandler),
	})
	return f
}

func statsLayout() []byte {
	return []byte(layoutJSON(sectionJSON("s", widgetJSON("w", WidgetInstitutionStats, validProps[WidgetInstitutionStats]))))
}

func TestHomepageLifecycle(t *testing.T) {
	t.Parallel()
	f := newHomepageFixture(t)
	ctx := t.Context()

	if _, err := f.service.PublishHomepage(ctx, f.admin, nil, 0); !errors.Is(err, apperr.ErrConflict) {
		t.Errorf("publishing without a draft: %v", err)
	}
	draft, err := f.service.SaveHomepageDraft(ctx, f.admin, statsLayout(), 1)
	if err != nil || draft.Version != 2 || !draft.HasUnpublishedChanges || draft.Published != nil {
		t.Fatalf("draft = %+v, %v", draft, err)
	}
	if page, pageErr := f.service.GetPublicHomepage(ctx); pageErr != nil || page.Layout != nil || page.Stats != nil {
		t.Errorf("a visitor sees the draft: %+v, %v", page, pageErr)
	}
	if _, err = f.service.SaveHomepageDraft(ctx, f.admin, statsLayout(), 1); !errors.Is(err, apperr.ErrConflict) {
		t.Errorf("saving over a newer version: %v", err)
	}
	if len(f.publisher.published()) != 0 {
		t.Errorf("a draft was announced: %+v", f.publisher.published())
	}

	published, err := f.service.PublishHomepage(ctx, f.admin, nil, 0)
	if err != nil || published.Draft != nil || published.Published == nil || published.HasUnpublishedChanges {
		t.Fatalf("published = %+v, %v", published, err)
	}
	page, err := f.service.GetPublicHomepage(ctx)
	if err != nil || page.Layout == nil || page.PublishedAt == nil {
		t.Fatalf("public page = %+v, %v", page, err)
	}
	if _, err = f.service.ResetHomepage(ctx, f.admin); err != nil {
		t.Fatalf("reset: %v", err)
	}
	// Nothing is left to discard, so a second reset is no event.
	if _, err = f.service.ResetHomepage(ctx, f.admin); err != nil {
		t.Fatalf("second reset: %v", err)
	}
	if page, err = f.service.GetPublicHomepage(ctx); err != nil || page.Layout != nil {
		t.Errorf("after the reset: %+v, %v", page, err)
	}
	events := f.publisher.published()
	if len(events) != 2 {
		t.Fatalf("events = %+v", events)
	}
	if e, ok := events[0].(HomepagePublished); !ok || e.ActorID != f.admin || e.Sections != 1 || e.Widgets != 1 || e.Version != 3 {
		t.Errorf("first event = %+v", events[0])
	}
	if e, ok := events[1].(HomepageReset); !ok || !e.WasPublished || e.Version != 4 {
		t.Errorf("second event = %+v", events[1])
	}
}

func TestHomepageNeedsSystemManage(t *testing.T) {
	t.Parallel()
	f := newHomepageFixture(t)
	for name, call := range map[string]func() error{
		"read": func() error { _, err := f.service.GetAdminHomepage(t.Context(), f.teacher); return err },
		"save": func() error {
			_, err := f.service.SaveHomepageDraft(t.Context(), f.teacher, statsLayout(), 0)
			return err
		},
		"publish": func() error {
			_, err := f.service.PublishHomepage(t.Context(), f.teacher, statsLayout(), 0)
			return err
		},
		"reset":  func() error { _, err := f.service.ResetHomepage(t.Context(), f.teacher); return err },
		"upload": func() error { _, err := f.service.UploadHomepageMedia(t.Context(), f.teacher, nil); return err },
	} {
		if err := call(); !errors.Is(err, apperr.ErrForbidden) {
			t.Errorf("%s: %v, want forbidden", name, err)
		}
	}
	if f.pages.record.Version != 1 {
		t.Errorf("the home page changed: %+v", f.pages.record)
	}
}

func TestHomepageCounts(t *testing.T) {
	t.Parallel()
	f := newHomepageFixture(t)
	now := time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC)
	f.service.now = func() time.Time { return now }
	if _, err := f.service.PublishHomepage(t.Context(), f.admin, statsLayout(), 0); err != nil {
		t.Fatalf("publish: %v", err)
	}
	f.counter.calls = 0
	now = now.Add(homepageCountsTTL)
	for range 3 {
		page, err := f.service.GetPublicHomepage(t.Context())
		if err != nil || page.Stats == nil || page.Stats.Courses == nil || *page.Stats.Courses != 4 || *page.Stats.Categories != 2 {
			t.Fatalf("stats = %+v, %v", page.Stats, err)
		}
		if page.Stats.Students != nil || page.Stats.Instructors != nil {
			t.Errorf("counts nobody asked for are public: %+v", page.Stats)
		}
	}
	if f.counter.calls != 1 {
		t.Errorf("counted %d times for 3 visitors", f.counter.calls)
	}

	f.counter.err = errors.New("no database")
	now = now.Add(homepageCountsTTL)
	page, err := f.service.GetPublicHomepage(t.Context())
	if err != nil || page.Layout == nil || page.Stats == nil || page.Stats.Courses != nil {
		t.Errorf("without counts: %+v, %v", page, err)
	}
}

func TestUnreadableHomepageFallsBack(t *testing.T) {
	t.Parallel()
	const name = "0b5e1c52-3a4d-4c1e-9f57-0a1b2c3d4e5f.png"
	f := newHomepageFixture(t)
	f.pages.record.Published = []byte(`{"schema_version": 9, "background": "` + HomepageMediaURLPrefix + name + `"}`)
	if page, err := f.service.GetPublicHomepage(t.Context()); err != nil || page.Layout != nil {
		t.Errorf("public page = %+v, %v", page, err)
	}
	if page, err := f.service.GetAdminHomepage(t.Context(), f.admin); err != nil || page.Published != nil {
		t.Errorf("admin page = %+v, %v", page, err)
	}
	// Its images stay: a later version may read it again.
	keys, err := f.service.ReferencedStorageKeys(t.Context())
	if want := []string{homepageMediaStoragePrefix + name}; err != nil || !slices.Equal(keys, want) {
		t.Errorf("keys = %v, %v, want %v", keys, err, want)
	}
	f.pages.err = errors.New("no database")
	if _, err = f.service.ReferencedStorageKeys(t.Context()); err == nil || !strings.Contains(err.Error(), "no database") {
		t.Errorf("an unreadable table reports no images: %v", err)
	}
}
