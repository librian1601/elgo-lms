package trash

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

var testNow = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

// ---- fakes ----

// journal records the module calls of a test in order.
type journal struct {
	mu    sync.Mutex
	calls []string
}

func (j *journal) add(format string, args ...any) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.calls = append(j.calls, fmt.Sprintf(format, args...))
}

func (j *journal) with(prefix string) []string {
	j.mu.Lock()
	defer j.mu.Unlock()
	var found []string
	for _, call := range j.calls {
		if strings.HasPrefix(call, prefix) {
			found = append(found, call)
		}
	}
	return found
}

type fakeBin struct {
	t       EntityType
	log     *journal
	entries []Entry
	// blocked makes Purge of an entry fail with its error.
	blocked map[uuid.UUID]error
	// restoreErr is returned by Restore.
	restoreErr error
	// patterns records the patterns List and Count were given.
	patterns []string
}

func (b *fakeBin) find(id uuid.UUID) int {
	return slices.IndexFunc(b.entries, func(e Entry) bool { return e.ID == id })
}

func (b *fakeBin) matching(pattern string) []Entry {
	b.patterns = append(b.patterns, pattern)
	sorted := slices.Clone(b.entries)
	slices.SortFunc(sorted, func(x, y Entry) int { return y.DeletedAt.Compare(x.DeletedAt) })
	return sorted
}

func (b *fakeBin) List(_ context.Context, _ pgx.Tx, pattern string, limit, offset int32) ([]Entry, error) {
	sorted := b.matching(pattern)
	if int(offset) >= len(sorted) {
		return nil, nil
	}
	return sorted[offset:min(int(offset+limit), len(sorted))], nil
}

func (b *fakeBin) Count(_ context.Context, _ pgx.Tx, pattern string) (int64, error) {
	return int64(len(b.matching(pattern))), nil
}

func (b *fakeBin) DeletedBefore(_ context.Context, _ pgx.Tx, cutoff time.Time, limit int32) ([]uuid.UUID, error) {
	b.log.add("before %s", b.t)
	sorted := slices.Clone(b.entries)
	slices.SortFunc(sorted, func(x, y Entry) int { return x.DeletedAt.Compare(y.DeletedAt) })
	var ids []uuid.UUID
	for _, e := range sorted {
		if e.DeletedAt.Before(cutoff) && len(ids) < int(limit) {
			ids = append(ids, e.ID)
		}
	}
	return ids, nil
}

func (b *fakeBin) Restore(_ context.Context, _, id uuid.UUID) error {
	if b.restoreErr != nil {
		return b.restoreErr
	}
	i := b.find(id)
	if i < 0 {
		return apperr.ErrNotFound
	}
	b.log.add("restore %s %s", b.t, b.entries[i].Title)
	b.entries = slices.Delete(b.entries, i, i+1)
	return nil
}

func (b *fakeBin) Lock(_ context.Context, _ pgx.Tx, id uuid.UUID) (string, error) {
	i := b.find(id)
	if i < 0 {
		return "", apperr.ErrNotFound
	}
	return b.entries[i].Title, nil
}

func (b *fakeBin) Purge(_ context.Context, _ pgx.Tx, id uuid.UUID) error {
	if err := b.blocked[id]; err != nil {
		return err
	}
	i := b.find(id)
	if i < 0 {
		return apperr.ErrNotFound
	}
	b.log.add("purge %s %s", b.t, b.entries[i].Title)
	b.entries = slices.Delete(b.entries, i, i+1)
	return nil
}

type fakeStore struct {
	settings Settings
	// commitErr fails the commit of every transaction.
	commitErr error
	saved     []int
}

func (s *fakeStore) GetSettings(context.Context) (Settings, error) { return s.settings, nil }

func (s *fakeStore) SaveSettings(_ context.Context, days int, by uuid.UUID) (Settings, error) {
	s.saved = append(s.saved, days)
	s.settings = Settings{RetentionDays: days, UpdatedBy: &by}
	return s.settings, nil
}

func (s *fakeStore) InTx(_ context.Context, fn func(pgx.Tx) error) error {
	if err := fn(nil); err != nil {
		return err
	}
	return s.commitErr
}

type fakeAuthorizer struct{ admins map[uuid.UUID]bool }

func (a fakeAuthorizer) Can(_ context.Context, userID uuid.UUID, capability string, contextType rbac.ContextType, _ *uuid.UUID) (bool, error) {
	return capability == CapSystemManage && contextType == rbac.ContextSystem && a.admins[userID], nil
}

// fakeActivities places activities in sections and courses.
type fakeActivities struct{ all []ScopedActivity }

func (a fakeActivities) ScopeActivities(_ context.Context, _ pgx.Tx, scope Scope) ([]ScopedActivity, error) {
	var found []ScopedActivity
	for _, activity := range a.all {
		if slices.Contains(scope.ActivityIDs, activity.ID) || slices.Contains(scope.SectionIDs, activity.SectionID) ||
			slices.Contains(scope.CourseIDs, activity.CourseID) {
			found = append(found, activity)
		}
	}
	return found, nil
}

// fakeSource reports the files of activities, courses and users.
type fakeSource struct{ files []StoredFile }

func (s fakeSource) Files(_ context.Context, _ pgx.Tx, scope Scope) ([]StoredFile, error) {
	var found []StoredFile
	for _, file := range s.files {
		if (file.ActivityID != uuid.Nil && slices.Contains(scope.ActivityIDs, file.ActivityID)) ||
			(file.CourseID != uuid.Nil && slices.Contains(scope.CourseIDs, file.CourseID)) ||
			(file.UserID != uuid.Nil && slices.Contains(scope.UserIDs, file.UserID)) {
			found = append(found, file)
		}
	}
	return found, nil
}

type fakeFiles struct {
	mu      sync.Mutex
	deleted []string
	failing map[string]bool
}

func (f *fakeFiles) Delete(_ context.Context, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failing[key] {
		return errors.New("storage unavailable")
	}
	f.deleted = append(f.deleted, key)
	return nil
}

type fixture struct {
	service    *Service
	store      *fakeStore
	bins       map[EntityType]*fakeBin
	files      *fakeFiles
	source     *fakeSource
	activities *fakeActivities
	log        *journal
	admin      uuid.UUID
	teacher    uuid.UUID
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{
		store: &fakeStore{}, files: &fakeFiles{failing: map[string]bool{}}, source: &fakeSource{},
		activities: &fakeActivities{}, log: &journal{}, bins: map[EntityType]*fakeBin{},
		admin: uuid.New(), teacher: uuid.New(),
	}
	bins := map[EntityType]Bin{}
	for _, typ := range displayOrder {
		f.bins[typ] = &fakeBin{t: typ, log: f.log, blocked: map[uuid.UUID]error{}}
		bins[typ] = f.bins[typ]
	}
	service, err := NewService(Dependencies{
		Store: f.store, Authorizer: fakeAuthorizer{admins: map[uuid.UUID]bool{f.admin: true}},
		Bins: bins, Activities: activitiesOf{f.activities}, Sources: []FileSource{sourceOf{f.source}}, Files: f.files,
	})
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	service.SetClock(func() time.Time { return testNow })
	f.service = service
	return f
}

// activitiesOf and sourceOf read the fixture's fakes when called, so a test
// can fill them after the service is built.
type activitiesOf struct{ a *fakeActivities }

func (a activitiesOf) ScopeActivities(ctx context.Context, tx pgx.Tx, scope Scope) ([]ScopedActivity, error) {
	return a.a.ScopeActivities(ctx, tx, scope)
}

type sourceOf struct{ s *fakeSource }

func (s sourceOf) Files(ctx context.Context, tx pgx.Tx, scope Scope) ([]StoredFile, error) {
	return s.s.Files(ctx, tx, scope)
}

// put adds a deleted entity deleted the given time before testNow.
func (f *fixture) put(t EntityType, title string, ago time.Duration) uuid.UUID {
	id := uuid.New()
	f.bins[t].entries = append(f.bins[t].entries, Entry{ID: id, Title: title, DeletedAt: testNow.Add(-ago)})
	return id
}

func titles(items []Item) []string {
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = string(item.Type) + ":" + item.Title
	}
	return out
}

// ---- tests ----

func TestNewServiceNeedsEveryBin(t *testing.T) {
	t.Parallel()
	_, err := NewService(Dependencies{Bins: map[EntityType]Bin{TypeCourse: &fakeBin{}}})
	if err == nil {
		t.Fatal("NewService accepted a recycle bin without its other types")
	}
}

func TestEveryOperationNeedsSystemManage(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.put(TypeActivity, "Quiz", time.Hour)
	ctx := t.Context()

	operations := map[string]func() error{
		"list": func() error { _, err := f.service.List(ctx, f.teacher, Query{}); return err },
		"restore": func() error {
			return f.service.Restore(ctx, f.teacher, TypeActivity, id)
		},
		"purge": func() error { _, err := f.service.Purge(ctx, f.teacher, TypeActivity, id); return err },
		"empty": func() error { _, err := f.service.Empty(ctx, f.teacher, EmptyRequest{}); return err },
		"settings": func() error {
			_, err := f.service.Settings(ctx, f.teacher)
			return err
		},
		"update settings": func() error {
			_, err := f.service.UpdateSettings(ctx, f.teacher, 30)
			return err
		},
	}
	for name, operation := range operations {
		if err := operation(); !errors.Is(err, apperr.ErrForbidden) {
			t.Errorf("%s by a teacher: %v, want forbidden", name, err)
		}
	}
	if len(f.bins[TypeActivity].entries) != 1 || len(f.store.saved) != 0 || len(f.log.calls) != 0 {
		t.Errorf("a refused operation changed something: entries %v, saved %v, calls %v",
			f.bins[TypeActivity].entries, f.store.saved, f.log.calls)
	}
}

func TestListMergesTypesNewestFirst(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.put(TypeCourse, "Old course", 5*time.Hour)
	f.put(TypeActivity, "Quiz", time.Hour)
	f.put(TypeUser, "Rina", 2*time.Hour)
	f.put(TypeSection, "Week 1", 3*time.Hour)
	f.put(TypeCategory, "Science", 4*time.Hour)
	f.put(TypeActivity, "Forum", 6*time.Hour)

	all, err := f.service.List(t.Context(), f.admin, Query{})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	want := []string{"activity:Quiz", "user:Rina", "section:Week 1", "category:Science", "course:Old course", "activity:Forum"}
	if got := titles(all.Items); !slices.Equal(got, want) {
		t.Errorf("items = %v, want %v", got, want)
	}
	if all.Total != 6 || all.Counts[TypeActivity] != 2 || all.Counts[TypeUser] != 1 || all.Limit != DefaultPageSize {
		t.Errorf("total %d, counts %v, limit %d", all.Total, all.Counts, all.Limit)
	}

	page, err := f.service.List(t.Context(), f.admin, Query{Limit: 2, Offset: 2})
	if err != nil {
		t.Fatalf("List page 2: %v", err)
	}
	if got := titles(page.Items); !slices.Equal(got, want[2:4]) || page.Total != 6 {
		t.Errorf("page 2 = %v (total %d), want %v", got, page.Total, want[2:4])
	}

	beyond, err := f.service.List(t.Context(), f.admin, Query{Limit: 10, Offset: 50})
	if err != nil || len(beyond.Items) != 0 || beyond.Items == nil {
		t.Errorf("past the end: %v, %v (want an empty, non-nil page)", beyond.Items, err)
	}

	activities, err := f.service.List(t.Context(), f.admin, Query{Type: TypeActivity})
	if err != nil {
		t.Fatalf("List activities: %v", err)
	}
	if got := titles(activities.Items); !slices.Equal(got, []string{"activity:Quiz", "activity:Forum"}) ||
		activities.Total != 2 || activities.Counts[TypeCourse] != 1 {
		t.Errorf("activities = %v, total %d, counts %v", got, activities.Total, activities.Counts)
	}
}

func TestListEscapesTheSearch(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if _, err := f.service.List(t.Context(), f.admin, Query{Search: `  50%_off\  `}); err != nil {
		t.Fatalf("List: %v", err)
	}
	if got := f.bins[TypeCourse].patterns[0]; got != `%50\%\_off\\%` {
		t.Errorf("pattern = %q", got)
	}
	if _, err := f.service.List(t.Context(), f.admin, Query{Search: "   "}); err != nil {
		t.Fatalf("List: %v", err)
	}
	if got := f.bins[TypeCourse].patterns[len(f.bins[TypeCourse].patterns)-1]; got != "" {
		t.Errorf("blank search pattern = %q, want none", got)
	}
}

func TestListRejectsBadQueries(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	for name, query := range map[string]Query{
		"unknown type":    {Type: "lesson"},
		"limit too large": {Limit: MaxPageSize + 1},
		"negative limit":  {Limit: -1},
		"negative offset": {Offset: -1},
		"offset too far":  {Offset: MaxPageOffset + 1},
		"long search":     {Search: strings.Repeat("ü", MaxSearchLength+1)},
	} {
		if _, err := f.service.List(t.Context(), f.admin, query); !errors.Is(err, apperr.ErrValidation) {
			t.Errorf("%s: %v, want a validation error", name, err)
		}
	}
}

func TestListEstimatesSizes(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	courseID := f.put(TypeCourse, "Biology", time.Hour)
	sectionID := f.put(TypeSection, "Week 2", 2*time.Hour)
	userID := f.put(TypeUser, "Budi", 3*time.Hour)
	inCourse, inSection := uuid.New(), uuid.New()
	f.activities.all = []ScopedActivity{
		{ID: inCourse, CourseID: courseID, SectionID: uuid.New()},
		{ID: inSection, CourseID: uuid.New(), SectionID: sectionID},
	}
	f.source.files = []StoredFile{
		{Key: "course/cover.png", CourseID: courseID},
		{Key: "activity/slides.pdf", Size: 1000, ActivityID: inCourse},
		{Key: "activity/notes.pdf", Size: 300, ActivityID: inSection},
		// The same object reported twice is counted once.
		{Key: "activity/notes.pdf", Size: 300, ActivityID: inSection},
		{Key: "submission/essay.docx", Size: 50, ActivityID: inSection, UserID: userID},
		{Key: "avatar/budi.png", UserID: userID},
	}

	list, err := f.service.List(t.Context(), f.admin, Query{})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	sizes := map[string]int64{}
	for _, item := range list.Items {
		sizes[item.Title] = item.EstimatedBytes
	}
	if sizes["Biology"] != 1000 || sizes["Week 2"] != 350 || sizes["Budi"] != 50 {
		t.Errorf("estimates = %v", sizes)
	}
	if list.ReclaimableBytes != 1350 {
		t.Errorf("reclaimable = %d, want 1350 (the essay counted once)", list.ReclaimableBytes)
	}
}

func TestRestore(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.put(TypeSection, "Week 3", time.Hour)
	if err := f.service.Restore(t.Context(), f.admin, TypeSection, id); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if err := f.service.Restore(t.Context(), f.admin, TypeSection, id); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("second restore: %v, want not found", err)
	}
	if err := f.service.Restore(t.Context(), f.admin, "lesson", id); !errors.Is(err, apperr.ErrValidation) {
		t.Errorf("unknown type: %v, want a validation error", err)
	}

	f.bins[TypeCourse].restoreErr = apperr.Conflict(CodeParentDeleted, "the category is deleted")
	err := f.service.Restore(t.Context(), f.admin, TypeCourse, uuid.New())
	var conflict *apperr.ConflictError
	if !errors.As(err, &conflict) || conflict.Code != CodeParentDeleted {
		t.Errorf("blocked restore: %v, want %s", err, CodeParentDeleted)
	}
}

func TestPurgeDeletesFilesOnlyAfterCommit(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	activityID := f.put(TypeActivity, "Slides", time.Hour)
	f.activities.all = []ScopedActivity{{ID: activityID, CourseID: uuid.New(), SectionID: uuid.New()}}
	f.source.files = []StoredFile{
		{Key: "a/1.pdf", Size: 700, ActivityID: activityID},
		{Key: "a/2.pdf", Size: 300, ActivityID: activityID},
		{Key: "a/3.pdf", Size: 50, ActivityID: activityID},
	}
	f.files.failing["a/3.pdf"] = true

	// A commit that fails keeps every file.
	f.store.commitErr = apperr.Conflict(CodeEntityInUse, "in use")
	if _, err := f.service.Purge(t.Context(), f.admin, TypeActivity, activityID); !errors.Is(err, apperr.ErrConflict) {
		t.Fatalf("failed commit: %v, want a conflict", err)
	}
	if len(f.files.deleted) != 0 {
		t.Fatalf("files deleted before the commit: %v", f.files.deleted)
	}
	f.store.commitErr = nil
	f.bins[TypeActivity].entries = append(f.bins[TypeActivity].entries, Entry{ID: activityID, Title: "Slides"})

	result, err := f.service.Purge(t.Context(), f.admin, TypeActivity, activityID)
	if err != nil {
		t.Fatalf("Purge: %v", err)
	}
	// The file that could not be deleted is left to the orphan cleanup.
	if result.FreedBytes != 1000 || result.DeletedFiles != 2 || result.ID != activityID || result.Type != TypeActivity {
		t.Errorf("result = %+v", result)
	}
	if !slices.Equal(f.files.deleted, []string{"a/1.pdf", "a/2.pdf"}) {
		t.Errorf("deleted = %v", f.files.deleted)
	}
	if _, err = f.service.Purge(t.Context(), f.admin, TypeActivity, activityID); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("purging it again: %v, want not found", err)
	}
}

func TestPurgeInUseKeepsFiles(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	userID := f.put(TypeUser, "Teacher", time.Hour)
	f.source.files = []StoredFile{{Key: "avatar/t.png", UserID: userID}}
	f.bins[TypeUser].blocked[userID] = apperr.Conflict(CodeEntityInUse, "authors courses")

	_, err := f.service.Purge(t.Context(), f.admin, TypeUser, userID)
	var conflict *apperr.ConflictError
	if !errors.As(err, &conflict) || conflict.Code != CodeEntityInUse {
		t.Fatalf("Purge: %v, want %s", err, CodeEntityInUse)
	}
	if len(f.files.deleted) != 0 {
		t.Errorf("files of a blocked purge were deleted: %v", f.files.deleted)
	}
}

func TestEmptyPurgesChildrenFirstAndSkipsBlocked(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.put(TypeUser, "Student", time.Hour)
	author := f.put(TypeUser, "Author", 2*time.Hour)
	f.put(TypeCategory, "Arts", time.Hour)
	f.put(TypeCourse, "Painting", 2*time.Hour)
	f.put(TypeSection, "Week 1", 3*time.Hour)
	broken := f.put(TypeActivity, "Broken", 5*time.Hour)
	f.put(TypeActivity, "Quiz", 4*time.Hour)
	f.bins[TypeUser].blocked[author] = apperr.Conflict(CodeEntityInUse, "authors courses")
	f.bins[TypeActivity].blocked[broken] = errors.New("connection reset")

	result, err := f.service.Empty(t.Context(), f.admin, EmptyRequest{})
	if err != nil {
		t.Fatalf("Empty: %v", err)
	}
	want := []string{"purge activity Quiz", "purge section Week 1", "purge course Painting", "purge category Arts", "purge user Student"}
	if got := f.log.with("purge"); !slices.Equal(got, want) {
		t.Errorf("purges = %v, want %v", got, want)
	}
	if result.Purged != 5 || result.Skipped != 2 || len(result.Failures) != 2 {
		t.Fatalf("result = %+v", result)
	}
	codes := map[string]string{}
	for _, failure := range result.Failures {
		codes[failure.Title] = failure.Code
	}
	if codes["Broken"] != CodePurgeFailed || codes["Author"] != CodeEntityInUse {
		t.Errorf("failures = %+v", result.Failures)
	}
	for _, failure := range result.Failures {
		if failure.Code == CodePurgeFailed && strings.Contains(failure.Message, "connection") {
			t.Errorf("an internal error leaks into the report: %q", failure.Message)
		}
	}
}

func TestEmptyOneTypeAndOlderThan(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.put(TypeCourse, "Recent", 2*24*time.Hour)
	f.put(TypeCourse, "Old", 40*24*time.Hour)
	f.put(TypeUser, "Old user", 90*24*time.Hour)

	result, err := f.service.Empty(t.Context(), f.admin, EmptyRequest{Type: TypeCourse, OlderThanDays: 30})
	if err != nil {
		t.Fatalf("Empty: %v", err)
	}
	if result.Purged != 1 || !slices.Equal(f.log.with("purge"), []string{"purge course Old"}) {
		t.Errorf("result %+v, purges %v", result, f.log.with("purge"))
	}
	if calls := f.log.with("before user"); len(calls) != 0 {
		t.Errorf("emptying courses looked at accounts: %v", calls)
	}

	for name, req := range map[string]EmptyRequest{
		"unknown type":  {Type: "lesson"},
		"negative days": {OlderThanDays: -1},
		"too many days": {OlderThanDays: MaxRetentionDays + 1},
	} {
		if _, err = f.service.Empty(t.Context(), f.admin, req); !errors.Is(err, apperr.ErrValidation) {
			t.Errorf("%s: %v, want a validation error", name, err)
		}
	}
}

func TestEmptyReportsAtMostMaxFailures(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	for i := range MaxReportedFailures + 5 {
		id := f.put(TypeCategory, fmt.Sprintf("Category %d", i), time.Duration(i+1)*time.Minute)
		f.bins[TypeCategory].blocked[id] = apperr.Conflict(CodeEntityInUse, "has courses")
	}
	result, err := f.service.Empty(t.Context(), f.admin, EmptyRequest{})
	if err != nil {
		t.Fatalf("Empty: %v", err)
	}
	if result.Skipped != MaxReportedFailures+5 || len(result.Failures) != MaxReportedFailures || result.Purged != 0 {
		t.Errorf("skipped %d, reported %d, purged %d", result.Skipped, len(result.Failures), result.Purged)
	}
}

func TestAutoPurgeFollowsTheRetention(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.put(TypeActivity, "Last week", 7*24*time.Hour)
	f.put(TypeActivity, "Last quarter", 100*24*time.Hour)

	// 0 is off: nothing is even looked at.
	result, err := f.service.AutoPurge(t.Context())
	if err != nil || result.Purged != 0 || len(f.log.calls) != 0 {
		t.Fatalf("retention off: %+v, %v, calls %v", result, err, f.log.calls)
	}

	f.store.settings.RetentionDays = 30
	result, err = f.service.AutoPurge(t.Context())
	if err != nil {
		t.Fatalf("AutoPurge: %v", err)
	}
	if result.Purged != 1 || !slices.Equal(f.log.with("purge"), []string{"purge activity Last quarter"}) {
		t.Errorf("result %+v, purges %v", result, f.log.with("purge"))
	}
}

func TestUpdateSettings(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	for _, days := range []int{-1, MaxRetentionDays + 1} {
		if _, err := f.service.UpdateSettings(t.Context(), f.admin, days); !errors.Is(err, apperr.ErrValidation) {
			t.Errorf("%d days: %v, want a validation error", days, err)
		}
	}
	saved, err := f.service.UpdateSettings(t.Context(), f.admin, 90)
	if err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}
	if saved.RetentionDays != 90 || saved.UpdatedBy == nil || *saved.UpdatedBy != f.admin {
		t.Errorf("saved = %+v", saved)
	}
	read, err := f.service.Settings(t.Context(), f.admin)
	if err != nil || read.RetentionDays != 90 {
		t.Errorf("Settings = %+v, %v", read, err)
	}
}

func TestParseType(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"course", "section", "activity", "category", "user"} {
		if parsed, ok := ParseType(name); !ok || string(parsed) != name {
			t.Errorf("ParseType(%q) = %q, %v", name, parsed, ok)
		}
	}
	for _, name := range []string{"", "all", "Course", "lesson"} {
		if _, ok := ParseType(name); ok {
			t.Errorf("ParseType(%q) accepted", name)
		}
	}
}
