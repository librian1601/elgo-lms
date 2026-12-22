package course

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

// categoryTree is root -> child -> leaf, and a separate other.
type categoryTree struct{ root, child, leaf, other uuid.UUID }

func addTree(f fixture) categoryTree {
	var tree categoryTree
	tree.root = f.store.addCategory(nil)
	tree.child = f.store.addCategory(&tree.root)
	tree.leaf = f.store.addCategory(&tree.child)
	tree.other = f.store.addCategory(nil)
	return tree
}

func TestCategoryMoves(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		move, parent func(categoryTree) uuid.UUID // a nil parent is the top level
		want         error
	}{
		{"under itself", func(c categoryTree) uuid.UUID { return c.root }, func(c categoryTree) uuid.UUID { return c.root }, apperr.ErrValidation},
		{"under its child", func(c categoryTree) uuid.UUID { return c.root }, func(c categoryTree) uuid.UUID { return c.child }, apperr.ErrValidation},
		{"under its grandchild", func(c categoryTree) uuid.UUID { return c.root }, func(c categoryTree) uuid.UUID { return c.leaf }, apperr.ErrValidation},
		{"under an unknown category", func(c categoryTree) uuid.UUID { return c.leaf }, func(categoryTree) uuid.UUID { return uuid.New() }, apperr.ErrValidation},
		{"to another branch", func(c categoryTree) uuid.UUID { return c.child }, func(c categoryTree) uuid.UUID { return c.other }, nil},
		{"up to its grandparent", func(c categoryTree) uuid.UUID { return c.leaf }, func(c categoryTree) uuid.UUID { return c.root }, nil},
		{"to the top level", func(c categoryTree) uuid.UUID { return c.child }, nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			tree := addTree(f)
			id := tt.move(tree)
			changes := CategoryChanges{Move: true}
			if tt.parent != nil {
				parent := tt.parent(tree)
				changes.ParentID = &parent
			}
			before := f.store.categories[id].ParentID

			_, err := f.service.UpdateCategory(t.Context(), uuid.New(), id, changes)
			if !errors.Is(err, tt.want) {
				t.Fatalf("error = %v, want %v", err, tt.want)
			}
			want := changes.ParentID
			if tt.want != nil {
				want = before
			}
			if got := f.store.categories[id].ParentID; !sameID(got, want) {
				t.Errorf("parent = %v, want %v", got, want)
			}
		})
	}
}

func TestCategoryDepthLimit(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	chain := []uuid.UUID{f.store.addCategory(nil)}
	for len(chain) < maxCategoryDepth {
		chain = append(chain, f.store.addCategory(&chain[len(chain)-1]))
	}
	deepest, second := chain[len(chain)-1], chain[len(chain)-2]
	input := NewCategory{ParentID: &deepest, Name: "Too deep", Slug: "too-deep"}
	if _, err := f.service.CreateCategory(t.Context(), uuid.New(), input); !errors.Is(err, apperr.ErrValidation) {
		t.Errorf("create below the deepest level: %v", err)
	}
	input.ParentID = &second
	if _, err := f.service.CreateCategory(t.Context(), uuid.New(), input); err != nil {
		t.Errorf("create at the deepest level: %v", err)
	}

	// A category brings its subtree along.
	parent := f.store.addCategory(nil)
	f.store.addCategory(&parent)
	_, err := f.service.UpdateCategory(t.Context(), uuid.New(), parent, CategoryChanges{Move: true, ParentID: &second})
	if !errors.Is(err, apperr.ErrValidation) {
		t.Errorf("moving two levels to the bottom: %v", err)
	}
}

func TestCategoryMoveNeedsPermissionAtDestination(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tree := addTree(f)
	f.authorizer.denied[tree.other] = true
	f.authorizer.denied[uuid.Nil] = true

	for name, destination := range map[string]*uuid.UUID{"a foreign category": &tree.other, "the top level": nil} {
		_, err := f.service.UpdateCategory(t.Context(), uuid.New(), tree.leaf, CategoryChanges{Move: true, ParentID: destination})
		if !errors.Is(err, apperr.ErrForbidden) {
			t.Errorf("move to %s: %v", name, err)
		}
	}
	// Naming the current parent is not a move, so it needs nothing there.
	f.authorizer.denied[tree.child] = true
	name := "Renamed"
	_, err := f.service.UpdateCategory(t.Context(), uuid.New(), tree.leaf, CategoryChanges{Move: true, ParentID: &tree.child, Name: &name})
	if err != nil {
		t.Errorf("update with an unchanged parent: %v", err)
	}
}

func TestHiddenCategoriesIncludeDescendants(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tree := addTree(f)
	child := f.store.categories[tree.child]
	child.IsVisible = false
	f.store.categories[tree.child] = child

	var all []Category
	for _, category := range f.store.categories {
		all = append(all, category)
	}
	hidden := hiddenCategories(all)
	if len(hidden) != 2 || !hidden[tree.child] || !hidden[tree.leaf] {
		t.Errorf("hidden = %v", hidden)
	}
}

func addSections(t *testing.T, f fixture, courseID uuid.UUID, titles ...string) []uuid.UUID {
	t.Helper()
	ids := make([]uuid.UUID, len(titles))
	for i, title := range titles {
		section, err := f.service.CreateSection(t.Context(), uuid.New(), courseID, NewSection{Title: title})
		if err != nil {
			t.Fatalf("CreateSection: %v", err)
		}
		ids[i] = section.ID
	}
	return ids
}

func sectionOrder(t *testing.T, f fixture, courseID uuid.UUID) []uuid.UUID {
	t.Helper()
	sections, err := f.store.ListSections(t.Context(), courseID)
	if err != nil {
		t.Fatalf("ListSections: %v", err)
	}
	ids := make([]uuid.UUID, len(sections))
	for i, section := range sections {
		if section.Position != int32(i) {
			t.Errorf("section %d has position %d", i, section.Position)
		}
		ids[i] = section.ID
	}
	return ids
}

func TestReorderSections(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		order func(ids []uuid.UUID, foreign uuid.UUID) []uuid.UUID
		valid bool
	}{
		{"reversed", func(ids []uuid.UUID, _ uuid.UUID) []uuid.UUID { return []uuid.UUID{ids[2], ids[1], ids[0]} }, true},
		{"unchanged", func(ids []uuid.UUID, _ uuid.UUID) []uuid.UUID { return ids }, true},
		{"missing one", func(ids []uuid.UUID, _ uuid.UUID) []uuid.UUID { return ids[:2] }, false},
		{"duplicate", func(ids []uuid.UUID, _ uuid.UUID) []uuid.UUID { return []uuid.UUID{ids[0], ids[0], ids[1]} }, false},
		{"extra", func(ids []uuid.UUID, f uuid.UUID) []uuid.UUID { return append(slices.Clone(ids), f) }, false},
		{"another course's section", func(ids []uuid.UUID, f uuid.UUID) []uuid.UUID { return []uuid.UUID{ids[0], ids[1], f} }, false},
		{"empty", func([]uuid.UUID, uuid.UUID) []uuid.UUID { return nil }, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			courseID, otherID := f.store.addCourse(Course{}), f.store.addCourse(Course{})
			ids := addSections(t, f, courseID, "one", "two", "three")
			foreign := addSections(t, f, otherID, "foreign")[0]
			order := tt.order(ids, foreign)

			_, err := f.service.ReorderSections(t.Context(), uuid.New(), courseID, order)
			want := ids
			if tt.valid {
				want = order
				if err != nil {
					t.Fatalf("ReorderSections: %v", err)
				}
			} else if !errors.Is(err, apperr.ErrValidation) {
				t.Fatalf("error = %v, want validation", err)
			}
			if got := sectionOrder(t, f, courseID); !slices.Equal(got, want) {
				t.Errorf("order = %v, want %v", got, want)
			}
		})
	}
}

func TestDeleteSectionClosesGap(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	courseID := f.store.addCourse(Course{})
	ids := addSections(t, f, courseID, "one", "two", "three")

	if err := f.service.DeleteSection(t.Context(), uuid.New(), courseID, ids[1]); err != nil {
		t.Fatalf("DeleteSection: %v", err)
	}
	if got := sectionOrder(t, f, courseID); !slices.Equal(got, []uuid.UUID{ids[0], ids[2]}) {
		t.Errorf("order = %v", got)
	}
}

func TestDeleteSectionWithActivities(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	courseID := f.store.addCourse(Course{})
	ids := addSections(t, f, courseID, "one", "two")
	f.store.occupied[ids[0]] = true

	err := f.service.DeleteSection(t.Context(), uuid.New(), courseID, ids[0])
	var conflict *apperr.ConflictError
	if !errors.As(err, &conflict) || conflict.Code != "section_not_empty" || !errors.Is(err, apperr.ErrConflict) {
		t.Fatalf("DeleteSection = %v, want section_not_empty", err)
	}
	if got := sectionOrder(t, f, courseID); !slices.Equal(got, ids) {
		t.Errorf("order = %v, want both sections", got)
	}

	delete(f.store.occupied, ids[0])
	if err = f.service.DeleteSection(t.Context(), uuid.New(), courseID, ids[0]); err != nil {
		t.Fatalf("DeleteSection of an empty section: %v", err)
	}
}

// The row of a deleted section stays, for the deleted activities that still
// point at it, but no reader or writer finds it again.
func TestDeleteSectionIsSoft(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	courseID := f.store.addCourse(Course{})
	ids := addSections(t, f, courseID, "one", "two", "three")

	if err := f.service.DeleteSection(t.Context(), uuid.New(), courseID, ids[0]); err != nil {
		t.Fatalf("DeleteSection: %v", err)
	}
	if _, kept := f.store.sections[ids[0]]; !kept || !f.store.deleted[ids[0]] {
		t.Fatal("the section row was not kept as deleted")
	}
	if _, err := f.store.GetSection(t.Context(), courseID, ids[0]); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("GetSection of a deleted section = %v, want not found", err)
	}
	if err := f.service.DeleteSection(t.Context(), uuid.New(), courseID, ids[0]); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("second DeleteSection = %v, want not found", err)
	}

	// The live sections stay gapless, a new one goes after them, and a
	// reorder names the live sections only.
	added := addSections(t, f, courseID, "four")
	want := []uuid.UUID{ids[1], ids[2], added[0]}
	if got := sectionOrder(t, f, courseID); !slices.Equal(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
	reversed := []uuid.UUID{added[0], ids[2], ids[1]}
	if _, err := f.service.ReorderSections(t.Context(), uuid.New(), courseID, reversed); err != nil {
		t.Fatalf("ReorderSections without the deleted section: %v", err)
	}
	withDeleted := append([]uuid.UUID{ids[0]}, reversed...)
	if _, err := f.service.ReorderSections(t.Context(), uuid.New(), courseID, withDeleted); !errors.Is(err, apperr.ErrValidation) {
		t.Errorf("ReorderSections naming the deleted section = %v, want validation", err)
	}
}

func openForSelfEnrol(key string, maxStudents int32) Course {
	course := Course{Status: StatusPublished, Visibility: VisibilityPublic, Visible: true, SelfEnrolEnabled: true}
	if key != "" {
		course.EnrollmentKey = &key
	}
	if maxStudents > 0 {
		course.MaxStudents = &maxStudents
	}
	return course
}

func TestSelfEnrolRules(t *testing.T) {
	t.Parallel()

	draft := openForSelfEnrol("", 0)
	draft.Status = StatusDraft
	archived := openForSelfEnrol("", 0)
	archived.Status = StatusArchived
	hidden := openForSelfEnrol("", 0)
	hidden.Visible = false
	disabled := openForSelfEnrol("", 0)
	disabled.SelfEnrolEnabled = false

	tests := []struct {
		name   string
		course Course
		key    string
		want   error
	}{
		{"no key required", openForSelfEnrol("", 0), "", nil},
		{"unneeded key is ignored", openForSelfEnrol("", 0), "whatever", nil},
		{"right key", openForSelfEnrol("s3cret", 0), "s3cret", nil},
		{"right key with stray spaces", openForSelfEnrol("s3cret", 0), " s3cret\n", nil},
		{"wrong key", openForSelfEnrol("s3cret", 0), "s3creT", apperr.ErrValidation},
		{"key prefix", openForSelfEnrol("s3cret", 0), "s3cre", apperr.ErrValidation},
		{"missing key", openForSelfEnrol("s3cret", 0), "", apperr.ErrValidation},
		{"draft", draft, "", apperr.ErrForbidden},
		{"archived", archived, "", apperr.ErrForbidden},
		{"hidden", hidden, "", apperr.ErrForbidden},
		{"disabled", disabled, "", apperr.ErrForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			courseID, userID := f.store.addCourse(tt.course), uuid.New()

			enrollment, err := f.service.SelfEnrol(t.Context(), userID, courseID, tt.key)
			if !errors.Is(err, tt.want) {
				t.Fatalf("error = %v, want %v", err, tt.want)
			}
			granted := f.store.roles[roleKey(userID, courseID, RoleStudent)]
			if tt.want != nil {
				if granted || len(f.store.enrollments) != 0 || len(f.published.events) != 0 {
					t.Errorf("a rejected enrolment left traces: %v %v", f.store.enrollments, f.published.events)
				}
				return
			}
			if !granted || enrollment.RoleSlug != RoleStudent || enrollment.EnrolMethod != MethodSelfEnrolKey ||
				enrollment.ID.Version() != 7 || !slices.Equal(f.published.events, []string{EventUserEnrolled}) {
				t.Errorf("enrollment = %+v, granted = %v, events = %v", enrollment, granted, f.published.events)
			}
		})
	}
}

func TestSelfEnrolCapacity(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	courseID := f.store.addCourse(openForSelfEnrol("", 2))

	// Neither teachers nor suspended students take a seat.
	for _, e := range []Enrollment{
		{ID: uuid.New(), CourseID: courseID, UserID: uuid.New(), RoleSlug: RoleTeacher, Status: EnrollmentActive},
		{ID: uuid.New(), CourseID: courseID, UserID: uuid.New(), RoleSlug: RoleStudent, Status: EnrollmentSuspended},
	} {
		f.store.enrollments[e.ID] = e
	}

	const attempts = 10
	var wg sync.WaitGroup
	results := make([]error, attempts)
	for i := range attempts {
		wg.Go(func() {
			_, results[i] = f.service.SelfEnrol(context.Background(), uuid.New(), courseID, "")
		})
	}
	wg.Wait()

	accepted := 0
	for _, err := range results {
		var conflict *apperr.ConflictError
		switch {
		case err == nil:
			accepted++
		case !errors.As(err, &conflict) || conflict.Code != CodeCourseFull:
			t.Errorf("error = %v, want %s", err, CodeCourseFull)
		}
	}
	if accepted != 2 {
		t.Errorf("accepted = %d, want 2", accepted)
	}
}

func TestSuspendedUserCannotReEnrol(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	courseID, userID := f.store.addCourse(openForSelfEnrol("", 0)), uuid.New()
	id := uuid.New()
	f.store.enrollments[id] = Enrollment{ID: id, CourseID: courseID, UserID: userID, RoleSlug: RoleStudent, Status: EnrollmentSuspended}

	_, err := f.service.SelfEnrol(t.Context(), userID, courseID, "")
	var conflict *apperr.ConflictError
	if !errors.As(err, &conflict) || conflict.Code != CodeAlreadyEnrolled {
		t.Errorf("error = %v, want %s", err, CodeAlreadyEnrolled)
	}
	if f.store.roles[roleKey(userID, courseID, RoleStudent)] {
		t.Error("the suspended user got the role back")
	}
}

func TestEnrolmentKeepsCourseRoleInStep(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	courseID, userID, actorID := f.store.addCourse(Course{}), uuid.New(), uuid.New()

	created, err := f.service.CreateEnrollment(t.Context(), actorID, courseID, userID, "")
	if err != nil {
		t.Fatalf("CreateEnrollment: %v", err)
	}
	has := func(role string) bool { return f.store.roles[roleKey(userID, courseID, role)] }
	assertRoles := func(step string, student, teacher bool) {
		t.Helper()
		if has(RoleStudent) != student || has(RoleTeacher) != teacher {
			t.Errorf("%s: student = %v, teacher = %v", step, has(RoleStudent), has(RoleTeacher))
		}
	}
	update := func(changes EnrollmentChanges) {
		t.Helper()
		if _, err := f.service.UpdateEnrollment(t.Context(), actorID, courseID, created.ID, changes); err != nil {
			t.Fatalf("UpdateEnrollment: %v", err)
		}
	}
	ptr := func(s string) *string { return &s }

	assertRoles("enrolled", true, false)
	update(EnrollmentChanges{RoleSlug: ptr(RoleTeacher)})
	assertRoles("promoted", false, true)
	update(EnrollmentChanges{Status: ptr(EnrollmentSuspended)})
	assertRoles("suspended", false, false)
	update(EnrollmentChanges{RoleSlug: ptr(RoleStudent)})
	assertRoles("role changed while suspended", false, false)
	update(EnrollmentChanges{Status: ptr(EnrollmentCompleted)})
	assertRoles("completed", true, false)

	if err := f.service.DeleteEnrollment(t.Context(), actorID, courseID, created.ID); err != nil {
		t.Fatalf("DeleteEnrollment: %v", err)
	}
	assertRoles("unenrolled", false, false)
	if !slices.Equal(f.published.events, []string{EventUserEnrolled, EventUserUnenrolled}) {
		t.Errorf("events = %v", f.published.events)
	}
}

func TestManualEnrolmentRoleIsRestricted(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	courseID := f.store.addCourse(Course{})

	for _, role := range []string{"system_admin", "course_creator", "Teacher"} {
		_, err := f.service.CreateEnrollment(t.Context(), uuid.New(), courseID, uuid.New(), role)
		if !errors.Is(err, apperr.ErrValidation) {
			t.Errorf("role %q: %v", role, err)
		}
	}
	if len(f.store.roles) != 0 {
		t.Errorf("roles = %v", f.store.roles)
	}
}

func TestNoEventWithoutCommit(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	courseID := f.store.addCourse(Course{Status: StatusDraft, Title: "t", Code: "c", Visibility: VisibilityPublic})
	f.store.commitErr = errors.New("commit failed")

	if _, err := f.service.CreateEnrollment(t.Context(), uuid.New(), courseID, uuid.New(), ""); err == nil {
		t.Fatal("expected the commit error")
	}
	if len(f.published.events) != 0 {
		t.Errorf("events = %v", f.published.events)
	}
}

func TestContextResolver(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	tree := addTree(f)
	courseID := f.store.addCourse(Course{CategoryID: tree.leaf})

	// Corrupt data: two categories that are each other's parent.
	first, second := f.store.addCategory(nil), f.store.addCategory(nil)
	for id, parent := range map[uuid.UUID]uuid.UUID{first: second, second: first} {
		category := f.store.categories[id]
		category.ParentID = &parent
		f.store.categories[id] = category
	}
	cycleCourse := f.store.addCourse(Course{CategoryID: first})

	tests := []struct {
		name        string
		contextType rbac.ContextType
		id          uuid.UUID
		want        []uuid.UUID
	}{
		{"course", rbac.ContextCourse, courseID, []uuid.UUID{tree.leaf, tree.child, tree.root}},
		{"leaf category", rbac.ContextCategory, tree.leaf, []uuid.UUID{tree.child, tree.root}},
		{"root category", rbac.ContextCategory, tree.root, nil},
		{"unknown course", rbac.ContextCourse, uuid.New(), nil},
		{"unknown category", rbac.ContextCategory, uuid.New(), nil},
		{"activity", rbac.ContextActivity, uuid.New(), nil},
		{"cycle from a course", rbac.ContextCourse, cycleCourse, []uuid.UUID{first, second}},
		{"cycle from a category", rbac.ContextCategory, first, []uuid.UUID{second}},
	}
	resolver := NewContextResolver(f.store)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			refs, err := resolver.ResolveAncestors(t.Context(), tt.contextType, tt.id)
			if err != nil {
				t.Fatalf("ResolveAncestors: %v", err)
			}
			var got []uuid.UUID
			for _, ref := range refs {
				if ref.Type != rbac.ContextCategory {
					t.Errorf("ancestor of type %s", ref.Type)
				}
				got = append(got, ref.ID)
			}
			if !slices.Equal(got, tt.want) {
				t.Errorf("ancestors = %v, want %v", got, tt.want)
			}
		})
	}
}
