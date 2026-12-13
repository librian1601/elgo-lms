package course

import (
	"bytes"
	"cmp"
	"context"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// fakeStore keeps the module's tables in memory. Methods a test does not need
// stay unimplemented: calling one panics through the nil embedded interface.
// InTx runs one transaction at a time, which stands in for the row locks.
type fakeStore struct {
	Store

	tx sync.Mutex

	categories  map[uuid.UUID]Category
	courses     map[uuid.UUID]Course
	courseTags  map[uuid.UUID][]string
	sections    map[uuid.UUID]Section
	enrollments map[uuid.UUID]Enrollment
	roles       map[string]bool    // userID + courseID + role
	occupied    map[uuid.UUID]bool // sections that hold activities
	records     map[uuid.UUID]bool // sections whose activities have student work

	commitErr error
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		categories: map[uuid.UUID]Category{}, courses: map[uuid.UUID]Course{},
		courseTags: map[uuid.UUID][]string{},
		sections:   map[uuid.UUID]Section{}, enrollments: map[uuid.UUID]Enrollment{},
		roles: map[string]bool{}, occupied: map[uuid.UUID]bool{}, records: map[uuid.UUID]bool{},
	}
}

func (f *fakeStore) InTx(_ context.Context, fn func(Querier) error) error {
	f.tx.Lock()
	defer f.tx.Unlock()
	if err := fn(f); err != nil {
		return err
	}
	return f.commitErr
}

func (f *fakeStore) addCategory(parent *uuid.UUID) uuid.UUID {
	id := uuid.New()
	f.categories[id] = Category{ID: id, ParentID: parent, Name: "c", Slug: "c", IsVisible: true}
	return id
}

func (f *fakeStore) addCourse(course Course) uuid.UUID {
	course.ID = uuid.New()
	f.courses[course.ID] = course
	return course.ID
}

func get[T any](rows map[uuid.UUID]T, id uuid.UUID) (T, error) {
	row, ok := rows[id]
	if !ok {
		return row, apperr.ErrNotFound
	}
	return row, nil
}

func (f *fakeStore) GetCategory(_ context.Context, id uuid.UUID) (Category, error) {
	return get(f.categories, id)
}

func (f *fakeStore) LockCategoryTree(context.Context) error { return nil }

func (f *fakeStore) LockCategoryForShare(_ context.Context, id uuid.UUID) (Category, error) {
	return get(f.categories, id)
}

func (f *fakeStore) LockCategoryForUpdate(_ context.Context, id uuid.UUID) (Category, error) {
	return get(f.categories, id)
}

func (f *fakeStore) CreateCategory(_ context.Context, category Category) (Category, error) {
	f.categories[category.ID] = category
	return category, nil
}

func (f *fakeStore) UpdateCategory(_ context.Context, category Category) (Category, error) {
	f.categories[category.ID] = category
	return category, nil
}

// ListCategoryAncestors has no depth bound of its own beyond what keeps a cyclic
// fixture finite, like the SQL.
func (f *fakeStore) ListCategoryAncestors(_ context.Context, id uuid.UUID) ([]uuid.UUID, error) {
	var ancestors []uuid.UUID
	current := f.categories[id]
	for current.ParentID != nil && len(ancestors) < maxCategoryDepth {
		ancestors = append(ancestors, *current.ParentID)
		current = f.categories[*current.ParentID]
	}
	return ancestors, nil
}

func (f *fakeStore) CategorySubtreeHeight(ctx context.Context, id uuid.UUID) (int, error) {
	height := 0
	for candidate := range f.categories {
		ancestors, err := f.ListCategoryAncestors(ctx, candidate)
		if err != nil {
			return 0, err
		}
		if distance := slices.Index(ancestors, id) + 1; distance > height {
			height = distance
		}
	}
	return height, nil
}

func (f *fakeStore) GetCourse(_ context.Context, id uuid.UUID) (Course, error) {
	return get(f.courses, id)
}

func (f *fakeStore) GetCourseByImageKey(_ context.Context, key string) (Course, error) {
	for _, c := range f.courses {
		if c.ImageStorageKey != nil && *c.ImageStorageKey == key {
			return c, nil
		}
	}
	return Course{}, apperr.ErrNotFound
}

// LockCourse is only called inside InTx, so reading is safe.
func (f *fakeStore) LockCourse(_ context.Context, id uuid.UUID) (Course, error) {
	return get(f.courses, id)
}

func (f *fakeStore) CreateCourse(_ context.Context, course Course) (Course, error) {
	for _, existing := range f.courses {
		if strings.EqualFold(existing.Code, course.Code) {
			return Course{}, apperr.Conflict(CodeCourseCodeTaken, "duplicate code")
		}
		if course.IDNumber != nil && existing.IDNumber != nil && strings.EqualFold(*existing.IDNumber, *course.IDNumber) {
			return Course{}, apperr.Conflict(CodeIDNumberTaken, "duplicate id_number")
		}
	}
	f.courses[course.ID] = course
	return course, nil
}

func (f *fakeStore) UpdateCourse(_ context.Context, course Course) (Course, error) {
	if _, ok := f.courses[course.ID]; !ok {
		return Course{}, apperr.ErrNotFound
	}
	for id, existing := range f.courses {
		if id == course.ID {
			continue
		}
		if strings.EqualFold(existing.Code, course.Code) {
			return Course{}, apperr.Conflict(CodeCourseCodeTaken, "duplicate code")
		}
		if course.IDNumber != nil && existing.IDNumber != nil && strings.EqualFold(*existing.IDNumber, *course.IDNumber) {
			return Course{}, apperr.Conflict(CodeIDNumberTaken, "duplicate id_number")
		}
	}
	f.courses[course.ID] = course
	return course, nil
}

func (f *fakeStore) SoftDeleteCourse(_ context.Context, id uuid.UUID) error {
	if _, ok := f.courses[id]; !ok {
		return apperr.ErrNotFound
	}
	delete(f.courses, id)
	delete(f.courseTags, id)
	return nil
}

func (f *fakeStore) ListCourseTags(_ context.Context, courseID uuid.UUID) ([]string, error) {
	return slices.Clone(f.courseTags[courseID]), nil
}

func (f *fakeStore) ListCourseTagsByCourseIDs(_ context.Context, courseIDs []uuid.UUID) (map[uuid.UUID][]string, error) {
	out := make(map[uuid.UUID][]string, len(courseIDs))
	for _, id := range courseIDs {
		out[id] = slices.Clone(f.courseTags[id])
	}
	return out, nil
}

func (f *fakeStore) ReplaceCourseTags(_ context.Context, courseID uuid.UUID, tags []string) error {
	f.courseTags[courseID] = slices.Clone(tags)
	return nil
}

func (f *fakeStore) SearchCourseTags(_ context.Context, pattern string, limit int32) ([]string, error) {
	prefix := strings.TrimSuffix(strings.ToLower(pattern), "%")
	seen := map[string]string{}
	for cid, tags := range f.courseTags {
		if _, alive := f.courses[cid]; !alive {
			continue
		}
		for _, tag := range tags {
			key := strings.ToLower(tag)
			if strings.HasPrefix(key, prefix) {
				if _, ok := seen[key]; !ok {
					seen[key] = tag
				}
			}
		}
	}
	keys := make([]string, 0, len(seen))
	for k := range seen {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	out := make([]string, 0, min(len(keys), int(limit)))
	for _, k := range keys {
		if len(out) >= int(limit) {
			break
		}
		out = append(out, seen[k])
	}
	return out, nil
}

func (f *fakeStore) GetCourseCategoryID(_ context.Context, id uuid.UUID) (uuid.UUID, error) {
	course, err := get(f.courses, id)
	return course.CategoryID, err
}

func (f *fakeStore) ListSections(_ context.Context, courseID uuid.UUID) ([]Section, error) {
	var sections []Section
	for _, section := range f.sections {
		if section.CourseID == courseID {
			sections = append(sections, section)
		}
	}
	slices.SortFunc(sections, func(a, b Section) int { return cmp.Compare(a.Position, b.Position) })
	return sections, nil
}

func (f *fakeStore) GetSection(_ context.Context, courseID, sectionID uuid.UUID) (Section, error) {
	section, err := get(f.sections, sectionID)
	if err == nil && section.CourseID != courseID {
		return Section{}, apperr.ErrNotFound
	}
	return section, err
}

func (f *fakeStore) CreateSection(ctx context.Context, section Section) (Section, error) {
	existing, err := f.ListSections(ctx, section.CourseID)
	if err != nil {
		return Section{}, err
	}
	section.Position = int32(len(existing)) // #nosec G115 -- tiny fixtures
	f.sections[section.ID] = section
	return section, nil
}

func (f *fakeStore) DeleteSection(_ context.Context, _, sectionID uuid.UUID) error {
	delete(f.sections, sectionID)
	return nil
}

func (f *fakeStore) HasActiveActivities(_ context.Context, sectionID uuid.UUID) (bool, error) {
	return f.occupied[sectionID], nil
}

func (f *fakeStore) HasStudentRecords(_ context.Context, sectionID uuid.UUID) (bool, error) {
	return f.records[sectionID], nil
}

func (f *fakeStore) CloseSectionGap(_ context.Context, courseID uuid.UUID, removed int32) error {
	for id, section := range f.sections {
		if section.CourseID == courseID && section.Position > removed {
			section.Position--
			f.sections[id] = section
		}
	}
	return nil
}

func (f *fakeStore) ReorderSections(_ context.Context, _ uuid.UUID, ids []uuid.UUID) error {
	for position, id := range ids {
		section := f.sections[id]
		section.Position = int32(position) // #nosec G115 -- tiny fixtures
		f.sections[id] = section
	}
	return nil
}

func (f *fakeStore) GetEnrollment(_ context.Context, _, id uuid.UUID) (Enrollment, error) {
	return get(f.enrollments, id)
}

func (f *fakeStore) GetEnrollmentByUser(_ context.Context, courseID, userID uuid.UUID) (Enrollment, error) {
	for _, enrollment := range f.enrollments {
		if enrollment.CourseID == courseID && enrollment.UserID == userID {
			return enrollment, nil
		}
	}
	return Enrollment{}, apperr.ErrNotFound
}

func (f *fakeStore) ListEnrolledUserIDs(_ context.Context, courseID uuid.UUID) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	for _, enrollment := range f.enrollments {
		if enrollment.CourseID == courseID {
			ids = append(ids, enrollment.UserID)
		}
	}
	return ids, nil
}

func (f *fakeStore) ListEnrollmentsByCohortSync(_ context.Context, courseID, cohortSyncID uuid.UUID) ([]Enrollment, error) {
	var out []Enrollment
	for _, e := range f.enrollments {
		if e.CourseID == courseID && e.EnrolMethod == MethodCohortSync && e.CohortSyncID != nil && *e.CohortSyncID == cohortSyncID {
			out = append(out, e)
		}
	}
	return out, nil
}

func (f *fakeStore) ListEnrollmentsByCohortSyncAndUsers(_ context.Context, courseID, cohortSyncID uuid.UUID, userIDs []uuid.UUID) ([]Enrollment, error) {
	var out []Enrollment
	for _, e := range f.enrollments {
		if e.CourseID == courseID && e.EnrolMethod == MethodCohortSync && e.CohortSyncID != nil && *e.CohortSyncID == cohortSyncID &&
			slices.Contains(userIDs, e.UserID) {
			out = append(out, e)
		}
	}
	return out, nil
}

func (f *fakeStore) ReassignCohortSyncEnrollment(_ context.Context, courseID, enrollmentID, newCohortSyncID uuid.UUID, roleSlug string) (Enrollment, error) {
	e, ok := f.enrollments[enrollmentID]
	if !ok || e.CourseID != courseID || e.EnrolMethod != MethodCohortSync {
		return Enrollment{}, apperr.ErrNotFound
	}
	sid := newCohortSyncID
	e.CohortSyncID = &sid
	e.RoleSlug = roleSlug
	f.enrollments[enrollmentID] = e
	return e, nil
}

func (f *fakeStore) CountOccupiedSeats(_ context.Context, courseID uuid.UUID) (int64, error) {
	var taken int64
	for _, e := range f.enrollments {
		if e.CourseID == courseID && e.RoleSlug == RoleStudent && e.Status != EnrollmentSuspended {
			taken++
		}
	}
	return taken, nil
}

func (f *fakeStore) CreateEnrollment(_ context.Context, enrollment Enrollment) (Enrollment, error) {
	f.enrollments[enrollment.ID] = enrollment
	return enrollment, nil
}

func (f *fakeStore) UpdateEnrollment(_ context.Context, enrollment Enrollment) (Enrollment, error) {
	f.enrollments[enrollment.ID] = enrollment
	return enrollment, nil
}

func (f *fakeStore) DeleteEnrollment(_ context.Context, _, id uuid.UUID) error {
	delete(f.enrollments, id)
	return nil
}

func roleKey(userID, courseID uuid.UUID, role string) string {
	return userID.String() + courseID.String() + role
}

func (f *fakeStore) GrantCourseRole(_ context.Context, userID, courseID uuid.UUID, role string) error {
	f.roles[roleKey(userID, courseID, role)] = true
	return nil
}

func (f *fakeStore) RevokeCourseRole(_ context.Context, userID, courseID uuid.UUID, role string) error {
	delete(f.roles, roleKey(userID, courseID, role))
	return nil
}

// fakeAuthorizer allows everything except the denied contexts.
type fakeAuthorizer struct {
	denied map[uuid.UUID]bool // by context ID; uuid.Nil is the system context
}

func (f *fakeAuthorizer) Can(_ context.Context, _ uuid.UUID, _ string, _ rbac.ContextType, contextID *uuid.UUID) (bool, error) {
	id := uuid.Nil
	if contextID != nil {
		id = *contextID
	}
	return !f.denied[id], nil
}

func (f *fakeAuthorizer) Scopes(context.Context, uuid.UUID, string) ([]rbac.ContextRef, error) {
	return nil, nil
}

func (f *fakeAuthorizer) InvalidateUser(context.Context, uuid.UUID) error { return nil }

type fakeDirectory struct {
	users map[uuid.UUID]Participant
}

func (d fakeDirectory) Participants(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]Participant, error) {
	users := make(map[uuid.UUID]Participant, len(ids))
	for _, id := range ids {
		if d.users != nil {
			if p, ok := d.users[id]; ok {
				users[id] = p
			}
			continue
		}
		users[id] = Participant{ID: id, IsActive: true}
	}
	return users, nil
}

func (d fakeDirectory) SearchCandidates(_ context.Context, _ string, excludeIDs []uuid.UUID, limit, offset int) ([]Participant, int64, error) {
	var out []Participant
	for id, p := range d.users {
		if p.IsActive && !slices.Contains(excludeIDs, id) {
			out = append(out, p)
		}
	}
	total := int64(len(out))
	start := min(offset, len(out))
	end := min(start+limit, len(out))
	return out[start:end], total, nil
}

type recorder struct {
	mu     sync.Mutex
	events []string
}

func (r *recorder) PublishAsync(_ context.Context, event eventbus.Event) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, event.EventName())
	return nil
}

type fakeFiles struct {
	mu      sync.Mutex
	objects map[string][]byte
	types   map[string]string
}

func newFakeFiles() *fakeFiles {
	return &fakeFiles{objects: map[string][]byte{}, types: map[string]string{}}
}

func (f *fakeFiles) Put(_ context.Context, key string, r io.Reader, _ int64, contentType string) (storage.ObjectInfo, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return storage.ObjectInfo{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.objects[key] = raw
	f.types[key] = contentType
	return storage.ObjectInfo{Key: key, Size: int64(len(raw)), ContentType: contentType}, nil
}

func (f *fakeFiles) Open(_ context.Context, key string) (io.ReadCloser, storage.ObjectInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	raw, ok := f.objects[key]
	if !ok {
		return nil, storage.ObjectInfo{}, apperr.ErrNotFound
	}
	return io.NopCloser(bytes.NewReader(raw)), storage.ObjectInfo{
		Key: key, Size: int64(len(raw)), ContentType: f.types[key],
	}, nil
}

func (f *fakeFiles) Delete(_ context.Context, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.objects, key)
	delete(f.types, key)
	return nil
}

type fixture struct {
	store      *fakeStore
	authorizer *fakeAuthorizer
	files      *fakeFiles
	published  *recorder
	service    *Service
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	f := fixture{
		store: newFakeStore(), authorizer: &fakeAuthorizer{denied: map[uuid.UUID]bool{}},
		files: newFakeFiles(), published: &recorder{},
	}
	f.service = NewService(f.store, f.authorizer, fakeDirectory{}, f.files, f.published, slog.New(slog.DiscardHandler))
	return f
}
