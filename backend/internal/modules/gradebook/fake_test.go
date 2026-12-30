package gradebook

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"log/slog"
	"math"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

// fakeStore keeps the tables in memory with the semantics of gradebook.sql:
// RecordSource keeps the later graded grade of a record, RefreshRawScore takes
// the highest percentage of an entry's records, and SetOverride never touches
// raw_score. Transactions are serialized.
type fakeStore struct {
	mu         sync.Mutex
	categories map[uuid.UUID]Category
	items      map[uuid.UUID]Item
	entries    map[[2]uuid.UUID]Entry        // item, user
	sources    map[[2]uuid.UUID]SourceRecord // item, record
	txMu       sync.Mutex
}

var _ Store = (*fakeStore)(nil)

func newFakeStore() *fakeStore {
	return &fakeStore{
		categories: map[uuid.UUID]Category{}, items: map[uuid.UUID]Item{},
		entries: map[[2]uuid.UUID]Entry{}, sources: map[[2]uuid.UUID]SourceRecord{},
	}
}

func (f *fakeStore) InTx(_ context.Context, fn func(Querier) error) error {
	f.txMu.Lock()
	defer f.txMu.Unlock()
	return fn(f)
}

func notFound(what string) error { return fmt.Errorf("fake %s: %w", what, apperr.ErrNotFound) }

func (f *fakeStore) ListCategories(_ context.Context, courseID uuid.UUID) ([]Category, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var found []Category
	for _, c := range f.categories {
		if c.CourseID == courseID {
			found = append(found, c)
		}
	}
	slices.SortFunc(found, func(a, b Category) int {
		return cmp.Or(cmp.Compare(a.SortOrder, b.SortOrder), cmp.Compare(a.ID.String(), b.ID.String()))
	})
	return found, nil
}

func (f *fakeStore) GetCategory(_ context.Context, id uuid.UUID) (Category, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.categories[id]
	if !ok {
		return Category{}, notFound("category")
	}
	return c, nil
}

func (f *fakeStore) CreateCategory(_ context.Context, c Category) (Category, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.categories[c.ID] = c
	return c, nil
}

func (f *fakeStore) UpdateCategory(_ context.Context, c Category) (Category, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.categories[c.ID]; !ok {
		return Category{}, notFound("category")
	}
	f.categories[c.ID] = c
	return c, nil
}

func (f *fakeStore) DeleteCategory(_ context.Context, id uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.categories[id]; !ok {
		return notFound("category")
	}
	delete(f.categories, id)
	for itemID, item := range f.items {
		if item.CategoryID != nil && *item.CategoryID == id {
			item.CategoryID = nil
			f.items[itemID] = item
		}
	}
	return nil
}

func (f *fakeStore) ListItems(_ context.Context, courseID uuid.UUID) ([]Item, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var found []Item
	for _, i := range f.items {
		if i.CourseID == courseID {
			found = append(found, i)
		}
	}
	slices.SortFunc(found, func(a, b Item) int {
		return cmp.Or(cmp.Compare(a.Position, b.Position), cmp.Compare(a.ID.String(), b.ID.String()))
	})
	return found, nil
}

func (f *fakeStore) GetItem(_ context.Context, id uuid.UUID) (Item, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	i, ok := f.items[id]
	if !ok {
		return Item{}, notFound("item")
	}
	return i, nil
}

func (f *fakeStore) LockItemForShare(ctx context.Context, id uuid.UUID) (Item, error) {
	return f.GetItem(ctx, id)
}

func (f *fakeStore) LockItemForUpdate(ctx context.Context, id uuid.UUID) (Item, error) {
	return f.GetItem(ctx, id)
}

func (f *fakeStore) FindSourceItem(_ context.Context, sourceType string, sourceID uuid.UUID) (Item, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, i := range f.items {
		if i.SourceType == sourceType && i.SourceID != nil && *i.SourceID == sourceID {
			return i, nil
		}
	}
	return Item{}, notFound("source item")
}

func (f *fakeStore) nextPosition(courseID uuid.UUID) int32 {
	next := int32(0)
	for _, i := range f.items {
		if i.CourseID == courseID && i.Position >= next {
			next = i.Position + 1
		}
	}
	return next
}

func (f *fakeStore) CreateSourceItem(_ context.Context, item Item) (Item, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, i := range f.items {
		if i.SourceType == item.SourceType && i.SourceID != nil && *i.SourceID == *item.SourceID {
			return Item{}, false, nil
		}
	}
	item.Weight, item.Position = DefaultItemWeight, f.nextPosition(item.CourseID)
	f.items[item.ID] = item
	return item, true, nil
}

func (f *fakeStore) CreateManualItem(_ context.Context, item Item, position *int32) (Item, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	item.Position = valueOr(position, f.nextPosition(item.CourseID))
	f.items[item.ID] = item
	return item, nil
}

func (f *fakeStore) UpdateItem(_ context.Context, item Item) (Item, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.items[item.ID]; !ok {
		return Item{}, notFound("item")
	}
	f.items[item.ID] = item
	return item, nil
}

func (f *fakeStore) RenameSourceItem(_ context.Context, id uuid.UUID, title string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	item := f.items[id]
	item.Title = title
	f.items[id] = item
	return nil
}

func (f *fakeStore) removeItemLocked(id uuid.UUID) {
	delete(f.items, id)
	for key := range f.entries {
		if key[0] == id {
			delete(f.entries, key)
		}
	}
	for key := range f.sources {
		if key[0] == id {
			delete(f.sources, key)
		}
	}
}

func (f *fakeStore) DeleteItem(_ context.Context, id uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.items[id]; !ok {
		return notFound("item")
	}
	f.removeItemLocked(id)
	return nil
}

func (f *fakeStore) DeleteSourceItems(_ context.Context, sourceType string, sourceID uuid.UUID) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var removed int64
	for id, i := range f.items {
		if i.SourceType == sourceType && i.SourceID != nil && *i.SourceID == sourceID {
			f.removeItemLocked(id)
			removed++
		}
	}
	return removed, nil
}

func scaled(score *float64, factor float64) *float64 {
	if score == nil {
		return nil
	}
	return ptr(round2(*score * factor))
}

func (f *fakeStore) RescaleEntries(_ context.Context, itemID uuid.UUID, oldMax, newMax float64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for key, e := range f.entries {
		if key[0] == itemID {
			e.RawScore, e.OverrideScore = scaled(e.RawScore, newMax/oldMax), scaled(e.OverrideScore, newMax/oldMax)
			f.entries[key] = e
		}
	}
	return nil
}

func (f *fakeStore) RefreshRawScores(_ context.Context, itemID uuid.UUID, itemMax float64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for key, e := range f.entries {
		best, found := 0.0, false
		for source, s := range f.sources {
			if source[0] == itemID && s.UserID == key[1] {
				best, found = math.Max(best, math.Min(s.Score/s.MaxScore, 1)), true
			}
		}
		if key[0] == itemID && found {
			e.RawScore = ptr(round2(best * itemMax))
			f.entries[key] = e
		}
	}
	return nil
}

func (f *fakeStore) LockEntrySlot(context.Context, uuid.UUID, uuid.UUID) error { return nil }

func (f *fakeStore) LatestUserSourceTime(_ context.Context, itemID, userID uuid.UUID) (time.Time, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var latest time.Time
	found := false
	for key, s := range f.sources {
		if key[0] != itemID || s.UserID != userID {
			continue
		}
		if !found || s.GradedAt.After(latest) {
			latest = s.GradedAt
			found = true
		}
	}
	return latest, found, nil
}

func (f *fakeStore) DeleteUserSources(_ context.Context, itemID, userID uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for key, s := range f.sources {
		if key[0] == itemID && s.UserID == userID {
			delete(f.sources, key)
		}
	}
	return nil
}

func (f *fakeStore) ClearUserRawScore(_ context.Context, itemID, userID uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := [2]uuid.UUID{itemID, userID}
	entry, ok := f.entries[key]
	if !ok {
		return nil
	}
	entry.RawScore = nil
	entry.SourceGradedAt = nil
	if entry.OverrideScore == nil && entry.Feedback == "" {
		delete(f.entries, key)
		return nil
	}
	f.entries[key] = entry
	return nil
}

func (f *fakeStore) RecordSource(_ context.Context, record SourceRecord) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.items[record.ItemID]; !ok {
		return false, notFound("item")
	}
	key := [2]uuid.UUID{record.ItemID, record.RecordID}
	if stored, ok := f.sources[key]; ok {
		if stored.GradedAt.After(record.GradedAt) {
			return false, nil
		}
		record.ID = stored.ID
	}
	f.sources[key] = record
	return true, nil
}

func (f *fakeStore) RefreshRawScore(_ context.Context, entryID, itemID, userID uuid.UUID, itemMax float64) (Entry, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	best, latest, found := 0.0, time.Time{}, false
	for key, s := range f.sources {
		if key[0] != itemID || s.UserID != userID {
			continue
		}
		best, found = math.Max(best, math.Min(s.Score/s.MaxScore, 1)), true
		if s.GradedAt.After(latest) {
			latest = s.GradedAt
		}
	}
	key := [2]uuid.UUID{itemID, userID}
	entry, ok := f.entries[key]
	if !ok {
		entry = Entry{ID: entryID, GradeItemID: itemID, UserID: userID}
	}
	if found {
		entry.RawScore, entry.SourceGradedAt = ptr(round2(best*itemMax)), &latest
	}
	f.entries[key] = entry
	return entry, nil
}

func (f *fakeStore) GetEntry(_ context.Context, itemID, userID uuid.UUID) (Entry, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	entry, ok := f.entries[[2]uuid.UUID{itemID, userID}]
	if !ok {
		return Entry{}, notFound("entry")
	}
	return entry, nil
}

func (f *fakeStore) SetOverride(_ context.Context, e Entry) (Entry, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := [2]uuid.UUID{e.GradeItemID, e.UserID}
	entry, ok := f.entries[key]
	if !ok {
		entry = Entry{ID: e.ID, GradeItemID: e.GradeItemID, UserID: e.UserID}
	}
	entry.OverrideScore, entry.Feedback = e.OverrideScore, e.Feedback
	entry.OverriddenBy, entry.OverriddenAt = e.OverriddenBy, e.OverriddenAt
	f.entries[key] = entry
	return entry, nil
}

func (f *fakeStore) ListCourseEntries(_ context.Context, courseID uuid.UUID) ([]Entry, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var found []Entry
	for key, e := range f.entries {
		if f.items[key[0]].CourseID == courseID {
			found = append(found, e)
		}
	}
	return found, nil
}

func (f *fakeStore) ListUserEntries(ctx context.Context, courseID, userID uuid.UUID) ([]Entry, error) {
	all, err := f.ListCourseEntries(ctx, courseID)
	return slices.DeleteFunc(all, func(e Entry) bool { return e.UserID != userID }), err
}

func (f *fakeStore) entry(itemID, userID uuid.UUID) (Entry, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	e, ok := f.entries[[2]uuid.UUID{itemID, userID}]
	return e, ok
}

// ---- collaborators ----

type fakeCourses map[uuid.UUID]Course

func (c fakeCourses) Find(_ context.Context, id uuid.UUID) (Course, error) {
	found, ok := c[id]
	if !ok {
		return Course{}, notFound("course")
	}
	return found, nil
}

// fakeRoster holds the role of every active enrolment by course.
type fakeRoster map[uuid.UUID]map[uuid.UUID]string

func (r fakeRoster) ActiveStudents(_ context.Context, courseID uuid.UUID) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	for id, role := range r[courseID] {
		if role == "student" {
			ids = append(ids, id)
		}
	}
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return cmp.Compare(a.String(), b.String()) })
	return ids, nil
}

func (r fakeRoster) IsActiveStudent(_ context.Context, courseID, userID uuid.UUID) (bool, error) {
	return r[courseID][userID] == "student", nil
}

func (r fakeRoster) ActivelyEnrolled(_ context.Context, courseID, userID uuid.UUID) (bool, error) {
	_, ok := r[courseID][userID]
	return ok, nil
}

type fakeDirectory map[uuid.UUID]Participant

func (d fakeDirectory) Participants(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]Participant, error) {
	found := make(map[uuid.UUID]Participant, len(ids))
	for _, id := range ids {
		if p, ok := d[id]; ok {
			found[id] = p
		}
	}
	return found, nil
}

// fakeActivities is the set of live activities.
type fakeActivities struct {
	mu   sync.Mutex
	live map[uuid.UUID]bool
}

func (a *fakeActivities) Live(_ context.Context, id uuid.UUID) (bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.live[id], nil
}

// fakeAuthorizer holds the capabilities of users, in any course.
type fakeAuthorizer map[uuid.UUID][]string

func (a fakeAuthorizer) Can(_ context.Context, userID uuid.UUID, capability string, _ rbac.ContextType, _ *uuid.UUID) (bool, error) {
	return slices.Contains(a[userID], capability), nil
}

// ---- fixture ----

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

type fixture struct {
	publisher  *fakePublisher
	service    *Service
	store      *fakeStore
	activities *fakeActivities
	course     uuid.UUID
	teacher    uuid.UUID
	student    uuid.UUID
	other      uuid.UUID
	outsider   uuid.UUID
}

func newFixture() fixture {
	f := fixture{
		publisher: &fakePublisher{},
		store:     newFakeStore(), activities: &fakeActivities{live: map[uuid.UUID]bool{}},
		course: uuid.New(), teacher: uuid.New(), student: uuid.New(), other: uuid.New(), outsider: uuid.New(),
	}
	f.service = NewService(Dependencies{
		Store:   f.store,
		Courses: fakeCourses{f.course: {ID: f.course, Code: "IF-101", Title: "Algoritma"}},
		Roster: fakeRoster{f.course: {
			f.teacher: "teacher", f.student: "student", f.other: "student",
		}},
		Directory: fakeDirectory{
			f.student: {ID: f.student, Username: "sari", FullName: "Sari"},
			f.other:   {ID: f.other, Username: "budi", FullName: "Budi"},
		},
		Activities: f.activities,
		Authorizer: fakeAuthorizer{
			f.teacher:  {CapViewAll, CapEdit},
			f.student:  {CapViewOwn},
			f.other:    {CapViewOwn},
			f.outsider: {CapViewOwn},
		},
		Publisher: f.publisher,
		Logger:    slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	return f
}

// newActivity makes a live activity.
func (f fixture) newActivity() uuid.UUID {
	id := uuid.New()
	f.activities.mu.Lock()
	defer f.activities.mu.Unlock()
	f.activities.live[id] = true
	return id
}
