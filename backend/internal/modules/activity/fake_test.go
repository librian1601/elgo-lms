package activity

import (
	"bytes"
	"cmp"
	"context"
	"io"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// fakeStore keeps the module's tables in memory. InTx runs one transaction at a
// time and undoes it on error.
type fakeStore struct {
	tx sync.Mutex

	activities  map[uuid.UUID]Activity
	deleted     map[uuid.UUID]Activity // soft-deleted activities
	resources   map[uuid.UUID]Resource
	pages       map[uuid.UUID]Page
	textMedia   map[uuid.UUID]TextMedia
	folderFiles map[uuid.UUID]FolderFile
	chapters    map[uuid.UUID]BookChapter
	courseMedia map[string]CourseMedia
	stars       map[uuid.UUID]map[string]bool

	// locks records what LockPlacement and LockSection were called with.
	locks []uuid.UUID

	createErr error // returned by CreateResource
	commitErr error // returned by InTx after fn succeeded
	// commitApplies keeps the rows despite commitErr, like a lost acknowledgement.
	commitApplies bool
	getErr        error // returned by GetActivity
	// liveSectionErr is returned by LockLiveSection, as when the section was
	// deleted after the service checked it.
	liveSectionErr error
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		activities:  map[uuid.UUID]Activity{},
		deleted:     map[uuid.UUID]Activity{},
		resources:   map[uuid.UUID]Resource{},
		pages:       map[uuid.UUID]Page{},
		textMedia:   map[uuid.UUID]TextMedia{},
		folderFiles: map[uuid.UUID]FolderFile{},
		chapters:    map[uuid.UUID]BookChapter{},
		courseMedia: map[string]CourseMedia{},
		stars:       map[uuid.UUID]map[string]bool{},
	}
}

func (f *fakeStore) InTx(_ context.Context, fn func(Querier) error) error {
	f.tx.Lock()
	defer f.tx.Unlock()
	activities := maps.Clone(f.activities)
	deleted := maps.Clone(f.deleted)
	resources := maps.Clone(f.resources)
	pages := maps.Clone(f.pages)
	textMedia := maps.Clone(f.textMedia)
	folderFiles := maps.Clone(f.folderFiles)
	chapters := maps.Clone(f.chapters)
	rollback := func() {
		f.activities, f.deleted, f.resources, f.pages = activities, deleted, resources, pages
		f.textMedia, f.folderFiles, f.chapters = textMedia, folderFiles, chapters
	}
	if err := fn(f); err != nil {
		rollback()
		return err
	}
	if f.commitErr != nil && !f.commitApplies {
		rollback()
	}
	return f.commitErr
}

func get[T any](rows map[uuid.UUID]T, id uuid.UUID) (T, error) {
	row, ok := rows[id]
	if !ok {
		return row, apperr.ErrNotFound
	}
	return row, nil
}

func (f *fakeStore) GetActivity(_ context.Context, id uuid.UUID) (Activity, error) {
	if f.getErr != nil {
		return Activity{}, f.getErr
	}
	return get(f.activities, id)
}

func (f *fakeStore) LockActivity(ctx context.Context, id uuid.UUID) (Activity, error) {
	return f.GetActivity(ctx, id)
}

func (f *fakeStore) GetActivityCourseID(_ context.Context, id uuid.UUID) (uuid.UUID, error) {
	activity, err := get(f.activities, id)
	return activity.CourseID, err
}

func (f *fakeStore) filtered(keep func(Activity) bool) []Activity {
	var found []Activity
	for _, activity := range f.activities {
		if keep(activity) {
			found = append(found, activity)
		}
	}
	slices.SortFunc(found, func(a, b Activity) int { return cmp.Compare(a.Position, b.Position) })
	return found
}

func (f *fakeStore) ListCourseActivities(_ context.Context, courseID uuid.UUID) ([]Activity, error) {
	return f.filtered(func(a Activity) bool { return a.CourseID == courseID }), nil
}

func (f *fakeStore) ListSectionActivities(_ context.Context, sectionID uuid.UUID) ([]Activity, error) {
	return f.filtered(func(a Activity) bool { return a.SectionID == sectionID }), nil
}

func (f *fakeStore) ListCourseResources(_ context.Context, courseID uuid.UUID) ([]Resource, error) {
	var found []Resource
	for id, resource := range f.resources {
		if f.activities[id].CourseID == courseID {
			found = append(found, resource)
		}
	}
	return found, nil
}

func (f *fakeStore) GetResource(_ context.Context, id uuid.UUID) (Resource, error) {
	return get(f.resources, id)
}

func (f *fakeStore) GetPage(_ context.Context, id uuid.UUID) (Page, error) { return get(f.pages, id) }

func (f *fakeStore) LockPlacement(_ context.Context, id uuid.UUID) error {
	f.locks = append(f.locks, id)
	return nil
}

func (f *fakeStore) LockSection(_ context.Context, id uuid.UUID) error {
	f.locks = append(f.locks, id)
	return nil
}

func (f *fakeStore) LockLiveSection(context.Context, uuid.UUID, uuid.UUID) error {
	return f.liveSectionErr
}

func (f *fakeStore) CreateActivity(ctx context.Context, activity Activity) (Activity, error) {
	existing, err := f.ListSectionActivities(ctx, activity.SectionID)
	if err != nil {
		return Activity{}, err
	}
	activity.Position = int32(len(existing)) // #nosec G115 -- tiny fixtures
	f.activities[activity.ID] = activity
	return activity, nil
}

func (f *fakeStore) CreateResource(_ context.Context, resource Resource) (Resource, error) {
	if f.createErr != nil {
		return Resource{}, f.createErr
	}
	f.resources[resource.ActivityID] = resource
	return resource, nil
}

func (f *fakeStore) CreatePage(_ context.Context, page Page) (Page, error) {
	f.pages[page.ActivityID] = page
	return page, nil
}

func (f *fakeStore) UpdateActivity(_ context.Context, activity Activity) (Activity, error) {
	f.activities[activity.ID] = activity
	return activity, nil
}

func (f *fakeStore) UpdateResourceURL(_ context.Context, id uuid.UUID, url string) (Resource, error) {
	resource, err := get(f.resources, id)
	resource.ExternalURL = &url
	f.resources[id] = resource
	return resource, err
}

func (f *fakeStore) UpdatePage(_ context.Context, page Page) (Page, error) {
	f.pages[page.ActivityID] = page
	return page, nil
}

func (f *fakeStore) SoftDeleteActivity(_ context.Context, id uuid.UUID) error {
	if activity, ok := f.activities[id]; ok {
		f.deleted[id] = activity
	}
	delete(f.activities, id)
	return nil
}

func (f *fakeStore) GetDeletedActivity(_ context.Context, id uuid.UUID) (Activity, error) {
	return get(f.deleted, id)
}

func (f *fakeStore) LockDeletedActivity(ctx context.Context, id uuid.UUID) (Activity, error) {
	return f.GetDeletedActivity(ctx, id)
}

func (f *fakeStore) RestoreActivity(_ context.Context, id, sectionID uuid.UUID) (Activity, error) {
	activity, err := get(f.deleted, id)
	if err != nil || activity.SectionID != sectionID {
		return Activity{}, apperr.ErrNotFound
	}
	activity.Position = int32(len(f.filtered(func(a Activity) bool { return a.SectionID == sectionID }))) // #nosec G115 -- test sizes
	delete(f.deleted, id)
	f.activities[id] = activity
	return activity, nil
}

func (f *fakeStore) CloseActivityGap(_ context.Context, sectionID uuid.UUID, removed int32) error {
	for id, activity := range f.activities {
		if activity.SectionID == sectionID && activity.Position > removed {
			activity.Position--
			f.activities[id] = activity
		}
	}
	return nil
}

func (f *fakeStore) ReorderActivities(_ context.Context, _ uuid.UUID, ids []uuid.UUID) error {
	for position, id := range ids {
		activity := f.activities[id]
		activity.Position = int32(position) // #nosec G115 -- tiny fixtures
		f.activities[id] = activity
	}
	return nil
}

func (f *fakeStore) PlaceActivity(_ context.Context, id, sectionID uuid.UUID, position int32) error {
	activity, err := get(f.activities, id)
	if err != nil {
		return err
	}
	activity.SectionID, activity.Position = sectionID, position
	f.activities[id] = activity
	return nil
}

func (f *fakeStore) ListStarredActivityModules(_ context.Context, userID uuid.UUID) ([]string, error) {
	f.tx.Lock()
	defer f.tx.Unlock()
	set := f.stars[userID]
	out := make([]string, 0, len(set))
	for moduleType := range set {
		out = append(out, moduleType)
	}
	slices.Sort(out)
	return out, nil
}

func (f *fakeStore) StarActivityModule(_ context.Context, userID uuid.UUID, moduleType string) error {
	f.tx.Lock()
	defer f.tx.Unlock()
	if f.stars[userID] == nil {
		f.stars[userID] = map[string]bool{}
	}
	f.stars[userID][moduleType] = true
	return nil
}

func (f *fakeStore) UnstarActivityModule(_ context.Context, userID uuid.UUID, moduleType string) error {
	f.tx.Lock()
	defer f.tx.Unlock()
	delete(f.stars[userID], moduleType)
	return nil
}

func (f *fakeStore) CreateTextMedia(_ context.Context, tm TextMedia) (TextMedia, error) {
	f.textMedia[tm.ActivityID] = tm
	return tm, nil
}

func (f *fakeStore) GetTextMedia(_ context.Context, activityID uuid.UUID) (TextMedia, error) {
	return get(f.textMedia, activityID)
}

func (f *fakeStore) ListCourseTextMedia(_ context.Context, courseID uuid.UUID) ([]TextMedia, error) {
	var out []TextMedia
	for id, tm := range f.textMedia {
		if f.activities[id].CourseID == courseID {
			out = append(out, tm)
		}
	}
	return out, nil
}

func (f *fakeStore) UpdateTextMedia(_ context.Context, tm TextMedia) (TextMedia, error) {
	f.textMedia[tm.ActivityID] = tm
	return tm, nil
}

func (f *fakeStore) LockFolder(context.Context, uuid.UUID) error { return nil }

func (f *fakeStore) CreateFolderFile(ctx context.Context, file FolderFile) (FolderFile, error) {
	existing, err := f.ListFolderFiles(ctx, file.ActivityID)
	if err != nil {
		return FolderFile{}, err
	}
	file.Position = int32(len(existing)) // #nosec G115 -- tiny fixtures
	file.CreatedAt = time.Now().UTC()
	f.folderFiles[file.ID] = file
	return file, nil
}

func (f *fakeStore) ListFolderFiles(_ context.Context, activityID uuid.UUID) ([]FolderFile, error) {
	var out []FolderFile
	for _, item := range f.folderFiles {
		if item.ActivityID == activityID {
			out = append(out, item)
		}
	}
	slices.SortFunc(out, func(a, b FolderFile) int { return cmp.Compare(a.Position, b.Position) })
	return out, nil
}

func (f *fakeStore) DeleteFolderFile(_ context.Context, activityID, fileID uuid.UUID) (FolderFile, error) {
	item, ok := f.folderFiles[fileID]
	if !ok || item.ActivityID != activityID {
		return FolderFile{}, apperr.ErrNotFound
	}
	delete(f.folderFiles, fileID)
	return item, nil
}

func (f *fakeStore) CloseFolderFileGap(_ context.Context, activityID uuid.UUID, removed int32) error {
	for id, item := range f.folderFiles {
		if item.ActivityID == activityID && item.Position > removed {
			item.Position--
			f.folderFiles[id] = item
		}
	}
	return nil
}

func (f *fakeStore) ReorderFolderFiles(_ context.Context, _ uuid.UUID, fileIDs []uuid.UUID) error {
	for pos, id := range fileIDs {
		item := f.folderFiles[id]
		item.Position = int32(pos) // #nosec G115 -- tiny fixtures
		f.folderFiles[id] = item
	}
	return nil
}

func (f *fakeStore) LockBook(context.Context, uuid.UUID) error { return nil }

func (f *fakeStore) CreateBookChapter(ctx context.Context, ch BookChapter) (BookChapter, error) {
	existing, err := f.ListBookChapters(ctx, ch.ActivityID)
	if err != nil {
		return BookChapter{}, err
	}
	ch.Position = int32(len(existing)) // #nosec G115 -- tiny fixtures
	now := time.Now().UTC()
	ch.CreatedAt, ch.UpdatedAt = now, now
	f.chapters[ch.ID] = ch
	return ch, nil
}

func (f *fakeStore) ListBookChapters(_ context.Context, activityID uuid.UUID) ([]BookChapter, error) {
	var out []BookChapter
	for _, ch := range f.chapters {
		if ch.ActivityID == activityID {
			out = append(out, ch)
		}
	}
	slices.SortFunc(out, func(a, b BookChapter) int { return cmp.Compare(a.Position, b.Position) })
	return out, nil
}

func (f *fakeStore) LockBookChapter(_ context.Context, activityID, chapterID uuid.UUID) (BookChapter, error) {
	ch, ok := f.chapters[chapterID]
	if !ok || ch.ActivityID != activityID {
		return BookChapter{}, apperr.ErrNotFound
	}
	return ch, nil
}

func (f *fakeStore) UpdateBookChapter(_ context.Context, ch BookChapter) (BookChapter, error) {
	ch.UpdatedAt = time.Now().UTC()
	f.chapters[ch.ID] = ch
	return ch, nil
}

func (f *fakeStore) DeleteBookChapter(_ context.Context, activityID, chapterID uuid.UUID) (BookChapter, error) {
	ch, ok := f.chapters[chapterID]
	if !ok || ch.ActivityID != activityID {
		return BookChapter{}, apperr.ErrNotFound
	}
	delete(f.chapters, chapterID)
	return ch, nil
}

func (f *fakeStore) CloseBookChapterGap(_ context.Context, activityID uuid.UUID, removed int32) error {
	for id, ch := range f.chapters {
		if ch.ActivityID == activityID && ch.Position > removed {
			ch.Position--
			f.chapters[id] = ch
		}
	}
	return nil
}

func (f *fakeStore) ReorderBookChapters(_ context.Context, _ uuid.UUID, chapterIDs []uuid.UUID) error {
	for pos, id := range chapterIDs {
		ch := f.chapters[id]
		ch.Position = int32(pos) // #nosec G115 -- tiny fixtures
		f.chapters[id] = ch
	}
	return nil
}

func (f *fakeStore) CreateCourseMedia(_ context.Context, media CourseMedia) (CourseMedia, error) {
	f.tx.Lock()
	defer f.tx.Unlock()
	media.CreatedAt = time.Now().UTC()
	f.courseMedia[media.Filename] = media
	return media, nil
}

func (f *fakeStore) GetCourseMediaByFilename(_ context.Context, filename string) (CourseMedia, error) {
	f.tx.Lock()
	defer f.tx.Unlock()
	media, ok := f.courseMedia[filename]
	if !ok {
		return CourseMedia{}, apperr.ErrNotFound
	}
	return media, nil
}

func (f *fakeStore) DeleteCourseMedia(_ context.Context, id uuid.UUID) (string, error) {
	f.tx.Lock()
	defer f.tx.Unlock()
	for filename, media := range f.courseMedia {
		if media.ID == id {
			delete(f.courseMedia, filename)
			return media.StorageKey, nil
		}
	}
	return "", apperr.ErrNotFound
}

// fakeCourses holds the sections of each course.
type fakeCourses struct {
	sections       map[uuid.UUID][]Section
	maxUploadBytes map[uuid.UUID]int64
	open           map[uuid.UUID]bool
}

func (f fakeCourses) CourseSections(_ context.Context, courseID uuid.UUID) ([]Section, error) {
	sections, ok := f.sections[courseID]
	if !ok {
		return nil, apperr.ErrNotFound
	}
	return sections, nil
}

func (f fakeCourses) CourseMaxUploadBytes(_ context.Context, courseID uuid.UUID) (int64, error) {
	if _, ok := f.sections[courseID]; !ok {
		return 0, apperr.ErrNotFound
	}
	if limit, ok := f.maxUploadBytes[courseID]; ok {
		return limit, nil
	}
	return MaxFileSize, nil
}

func (f fakeCourses) IsCourseOpen(_ context.Context, courseID uuid.UUID) (bool, error) {
	if _, ok := f.sections[courseID]; !ok {
		return false, apperr.ErrNotFound
	}
	return f.open[courseID], nil
}

// courseResolver puts every course in one category, as the course module would.
type courseResolver struct{ category uuid.UUID }

func (r courseResolver) ResolveAncestors(_ context.Context, contextType rbac.ContextType, _ uuid.UUID) ([]rbac.ContextRef, error) {
	if contextType != rbac.ContextCourse {
		return nil, nil
	}
	return []rbac.ContextRef{{Type: rbac.ContextCategory, ID: r.category}}, nil
}

// grants implements rbac.Store for the real checker.
type grants map[uuid.UUID]map[string][]rbac.ContextRef

func (g grants) ListCapabilityScopes(_ context.Context, userID uuid.UUID, capability string) ([]rbac.ContextRef, error) {
	return g[userID][capability], nil
}

// give grants capabilities to a new user in one context.
func (g grants) give(scope rbac.ContextRef, capabilities ...string) uuid.UUID {
	userID := uuid.New()
	g[userID] = map[string][]rbac.ContextRef{}
	for _, capability := range capabilities {
		g[userID][capability] = []rbac.ContextRef{scope}
	}
	return userID
}

type noCache struct{}

func (noCache) Get(context.Context, string) (string, bool, error)        { return "", false, nil }
func (noCache) Set(context.Context, string, string, time.Duration) error { return nil }
func (noCache) Incr(context.Context, string) error                       { return nil }

type fakeFiles struct {
	objects map[string][]byte
	puts    int
}

func (f *fakeFiles) Put(_ context.Context, key string, r io.Reader, _ int64, contentType string) (storage.ObjectInfo, error) {
	if err := storage.ValidateKey(key); err != nil {
		return storage.ObjectInfo{}, err
	}
	var content bytes.Buffer
	if _, err := io.Copy(&content, r); err != nil {
		return storage.ObjectInfo{}, err
	}
	f.puts++
	f.objects[key] = content.Bytes()
	return storage.ObjectInfo{Key: key, Size: int64(content.Len()), ContentType: contentType}, nil
}

func (f *fakeFiles) Open(_ context.Context, key string) (io.ReadCloser, storage.ObjectInfo, error) {
	raw, ok := f.objects[key]
	if !ok {
		return nil, storage.ObjectInfo{}, apperr.ErrNotFound
	}
	return io.NopCloser(bytes.NewReader(raw)), storage.ObjectInfo{Key: key, Size: int64(len(raw))}, nil
}

func (f *fakeFiles) Delete(_ context.Context, key string) error {
	delete(f.objects, key)
	return nil
}

func (f *fakeFiles) SignDownloadURL(key, filename string, _ time.Duration) (string, error) {
	return "/signed/" + key + "?as=" + filename, nil
}

type recorder struct{ events []string }

func (r *recorder) PublishAsync(_ context.Context, event eventbus.Event) error {
	r.events = append(r.events, event.EventName())
	return nil
}

// fixture is one course with a visible and a hidden section, and users holding
// the capabilities the seeded roles would give them.
type fixture struct {
	store     *fakeStore
	files     *fakeFiles
	published *recorder
	courses   fakeCourses
	grants    grants
	resolver  *ContextResolver
	checker   *rbac.Checker
	service   *Service

	category, course, visible, hidden uuid.UUID

	teacher, student uuid.UUID
}

var (
	teacherCaps = []string{CapActivityRead, CapActivityManage, CapCourseEdit}
	studentCaps = []string{CapActivityRead}
)

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{
		store: newFakeStore(), files: &fakeFiles{objects: map[string][]byte{}}, published: &recorder{},
		grants:   grants{},
		category: uuid.New(), course: uuid.New(), visible: uuid.New(), hidden: uuid.New(),
	}
	f.courses = fakeCourses{
		sections: map[uuid.UUID][]Section{
			f.course: {
				{ID: f.visible, Position: 0, IsVisible: true},
				{ID: f.hidden, Position: 1, IsVisible: false},
			},
		},
		maxUploadBytes: map[uuid.UUID]int64{},
		open:           map[uuid.UUID]bool{},
	}
	f.resolver = NewContextResolver(f.store, courseResolver{category: f.category})
	logger := slog.New(slog.DiscardHandler)
	f.checker = rbac.NewChecker(f.grants, noCache{}, f.resolver, logger)
	f.service = NewService(f.store, f.checker, f.resolver, f.courses, f.files, f.published, logger)

	inCourse := rbac.ContextRef{Type: rbac.ContextCourse, ID: f.course}
	f.teacher = f.grants.give(inCourse, teacherCaps...)
	f.student = f.grants.give(inCourse, studentCaps...)
	return f
}

// page adds a page activity directly to the store.
func (f *fixture) page(t *testing.T, section uuid.UUID, visible bool) uuid.UUID {
	t.Helper()
	activity, err := f.store.CreateActivity(t.Context(), Activity{
		ID: uuid.New(), CourseID: f.course, SectionID: section, Kind: KindPage, Title: "Page", IsVisible: visible,
	})
	if err != nil {
		t.Fatal(err)
	}
	f.store.pages[activity.ID] = Page{ActivityID: activity.ID, Format: FormatMarkdown, Body: "text"}
	return activity.ID
}
