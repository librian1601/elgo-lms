package api

// Integration tests of the course module, on the harness of
// iam_integration_test.go. Every category, course and user they create is removed
// again.

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
)

// ---- fixtures ----

type member struct {
	account
	token string
}

// cleanupExec removes test data after the test.
func (it *integration) cleanupExec(t *testing.T, id uuid.UUID, statements ...string) {
	t.Helper()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()
		for _, statement := range statements {
			if _, err := it.pool.Exec(ctx, statement, id); err != nil {
				t.Errorf("cleanup %s of %s: %v", statement, id, err)
			}
		}
	})
}

// member creates a signed-in user, optionally with a system role.
func (it *integration) member(t *testing.T, systemRole string) member {
	t.Helper()
	created := it.createAccount(t, systemRole)
	// Cleanups run last in, first out: courses go before their creator.
	it.cleanupExec(t, created.ID, "DELETE FROM courses WHERE created_by = $1")
	return member{account: created, token: it.login(t, created.Username).access}
}

func (it *integration) removeCategoryAfterTest(t *testing.T, id uuid.UUID) {
	t.Helper()
	it.cleanupExec(t, id,
		"DELETE FROM courses WHERE category_id = $1",
		"UPDATE categories SET parent_id = NULL WHERE parent_id = $1",
		"DELETE FROM categories WHERE id = $1",
	)
}

func newCategoryRequest(parent *uuid.UUID, sortOrder int) generated.CreateCategoryRequest {
	name := uniqueName()
	return generated.CreateCategoryRequest{Name: name, Slug: name, ParentId: parent, SortOrder: &sortOrder}
}

func (it *integration) category(t *testing.T, token string, parent *uuid.UUID, sortOrder int) generated.Category {
	t.Helper()
	created := decode[generated.Category](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: "/api/v1/categories", token: token, body: newCategoryRequest(parent, sortOrder),
	}))
	it.removeCategoryAfterTest(t, created.Id)
	return created
}

func newCourseRequest(categoryID uuid.UUID) generated.CreateCourseRequest {
	name := uniqueName()
	return generated.CreateCourseRequest{CategoryId: categoryID, Code: name, Title: "Course " + name}
}

func (it *integration) course(t *testing.T, token string, request generated.CreateCourseRequest) generated.CourseDetail {
	t.Helper()
	return decode[generated.CourseDetail](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: "/api/v1/courses", token: token, body: request,
	}))
}

// assign grants a role in a context through the API, as an administrator would.
func (it *integration) assign(t *testing.T, admin string, userID uuid.UUID, role string, contextType generated.ContextType, id uuid.UUID) generated.RoleAssignment {
	t.Helper()
	return decode[generated.RoleAssignment](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: userPath(userID) + "/roles", token: admin,
		body: generated.AssignRoleRequest{RoleSlug: role, ContextType: &contextType, ContextId: &id},
	}))
}

func categoryPath(id uuid.UUID) string { return "/api/v1/categories/" + id.String() }

func coursePath(id uuid.UUID, rest ...string) string {
	return strings.Join(append([]string{"/api/v1/courses", id.String()}, rest...), "/")
}

// categoriesAmong returns the listed categories that are in ids, in list order.
func (it *integration) categoriesAmong(t *testing.T, token, query string, ids ...uuid.UUID) []uuid.UUID {
	t.Helper()
	list := decode[generated.CategoryList](t, it.expect(t, http.StatusOK,
		call{method: http.MethodGet, path: "/api/v1/categories" + query, token: token}))
	var found []uuid.UUID
	for _, category := range list.Items {
		if slices.Contains(ids, category.Id) {
			found = append(found, category.Id)
		}
	}
	return found
}

func (it *integration) listCourses(t *testing.T, token, path string, query url.Values) []uuid.UUID {
	t.Helper()
	list := decode[generated.CourseList](t, it.expect(t, http.StatusOK,
		call{method: http.MethodGet, path: path + "?" + query.Encode(), token: token}))
	ids := make([]uuid.UUID, len(list.Items))
	for i, item := range list.Items {
		ids[i] = item.Id
	}
	if int(list.Total) < len(ids) {
		t.Errorf("total = %d with %d items", list.Total, len(ids))
	}
	return ids
}

// roleCount counts the course-context assignments a user holds in a course.
func (it *integration) roleCount(t *testing.T, userID, courseID uuid.UUID) int {
	t.Helper()
	var count int
	err := it.pool.QueryRow(t.Context(),
		"SELECT COUNT(*) FROM role_assignments WHERE user_id = $1 AND context_type = 'course' AND context_id = $2",
		userID, courseID).Scan(&count)
	if err != nil {
		t.Fatalf("count roles: %v", err)
	}
	return count
}

// events records what the bus delivers.
func (it *integration) events(names ...string) <-chan eventbus.Event {
	received := make(chan eventbus.Event, 64)
	for _, name := range names {
		it.bus.Subscribe(name, func(_ context.Context, event eventbus.Event) error {
			received <- event
			return nil
		})
	}
	return received
}

func nextEvent(t *testing.T, events <-chan eventbus.Event) eventbus.Event {
	t.Helper()
	select {
	case event := <-events:
		return event
	case <-time.After(5 * time.Second):
		t.Fatal("no event was published")
		return nil
	}
}

func assertNoEvent(t *testing.T, events <-chan eventbus.Event) {
	t.Helper()
	select {
	case event := <-events:
		t.Errorf("unexpected event %s", event.EventName())
	case <-time.After(200 * time.Millisecond):
	}
}

// ---- categories ----

func TestIntegrationCategoryTree(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	admin := it.member(t, "system_admin")
	student := it.member(t, "student")

	root := it.category(t, admin.token, nil, 0)
	second := it.category(t, admin.token, &root.Id, 2)
	first := it.category(t, admin.token, &root.Id, 1)
	leaf := it.category(t, admin.token, &first.Id, 3)
	all := []uuid.UUID{root.Id, second.Id, first.Id, leaf.Id}
	if root.Id.Version() != 7 || root.ParentId != nil || first.ParentId == nil || *first.ParentId != root.Id || !first.IsVisible {
		t.Errorf("root = %+v, first = %+v", root, first)
	}
	if got, want := it.categoriesAmong(t, "", "", all...), []uuid.UUID{root.Id, first.Id, second.Id, leaf.Id}; !slices.Equal(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}

	t.Run("permissions and validation", func(t *testing.T) {
		create := call{method: http.MethodPost, path: "/api/v1/categories", body: newCategoryRequest(&root.Id, 0)}
		it.expect(t, http.StatusUnauthorized, create)
		create.token = student.token
		it.expect(t, http.StatusForbidden, create)

		duplicate := newCategoryRequest(nil, 0)
		duplicate.Slug = strings.ToUpper(root.Slug)
		it.expect(t, http.StatusConflict, call{method: http.MethodPost, path: "/api/v1/categories", token: admin.token, body: duplicate})
		invalid := newCategoryRequest(nil, 0)
		invalid.Slug = "Not a slug"
		it.expect(t, http.StatusBadRequest, call{method: http.MethodPost, path: "/api/v1/categories", token: admin.token, body: invalid})
		unknown := uuid.New()
		it.expect(t, http.StatusBadRequest, call{
			method: http.MethodPost, path: "/api/v1/categories", token: admin.token, body: newCategoryRequest(&unknown, 0),
		})
	})

	t.Run("cycles", func(t *testing.T) {
		for name, parent := range map[string]uuid.UUID{"itself": root.Id, "child": first.Id, "grandchild": leaf.Id} {
			result, err := it.send(t.Context(), call{
				method: http.MethodPatch, path: categoryPath(root.Id), token: admin.token,
				body: map[string]any{"parent_id": parent},
			})
			if err != nil || result.status != http.StatusBadRequest {
				t.Errorf("move under %s = %d, %v", name, result.status, err)
			}
		}
	})

	t.Run("concurrent moves cannot form a cycle", func(t *testing.T) {
		for range 5 {
			a, b := it.category(t, admin.token, nil, 0), it.category(t, admin.token, nil, 0)
			var wg sync.WaitGroup
			var statuses [2]int
			for i, pair := range [][2]uuid.UUID{{a.Id, b.Id}, {b.Id, a.Id}} {
				wg.Go(func() {
					result, err := it.send(t.Context(), call{
						method: http.MethodPatch, path: categoryPath(pair[0]), token: admin.token,
						body: map[string]any{"parent_id": pair[1]},
					})
					if err != nil {
						t.Error(err)
					}
					statuses[i] = result.status
				})
			}
			wg.Wait()
			slices.Sort(statuses[:])
			if statuses != [2]int{http.StatusOK, http.StatusBadRequest} {
				t.Fatalf("statuses = %v, want one 200 and one 400", statuses)
			}
		}
	})

	t.Run("move and hide", func(t *testing.T) {
		hidden := decode[generated.Category](t, it.expect(t, http.StatusOK, call{
			method: http.MethodPatch, path: categoryPath(first.Id), token: admin.token,
			body: map[string]any{"is_visible": false, "name": "Hidden"},
		}))
		// Fields that were not sent keep their value, the parent included.
		if hidden.IsVisible || hidden.Name != "Hidden" || hidden.Slug != first.Slug || hidden.ParentId == nil {
			t.Errorf("hidden = %+v", hidden)
		}
		if got := it.categoriesAmong(t, "", "", all...); !slices.Equal(got, []uuid.UUID{root.Id, second.Id}) {
			t.Errorf("anonymous list = %v", got)
		}
		if got := it.categoriesAmong(t, admin.token, "?include_hidden=true", all...); len(got) != 4 {
			t.Errorf("administrator list = %v", got)
		}
		it.expect(t, http.StatusUnauthorized, call{method: http.MethodGet, path: "/api/v1/categories?include_hidden=true"})
		it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: "/api/v1/categories?include_hidden=true", token: student.token})

		moved := decode[generated.Category](t, it.expect(t, http.StatusOK, call{
			method: http.MethodPatch, path: categoryPath(first.Id), token: admin.token,
			body: map[string]any{"parent_id": nil, "is_visible": true},
		}))
		if moved.ParentId != nil {
			t.Errorf("moved = %+v", moved)
		}
		it.expect(t, http.StatusOK, call{
			method: http.MethodPatch, path: categoryPath(first.Id), token: admin.token,
			body: map[string]any{"parent_id": root.Id},
		})
	})

	t.Run("delete only when empty", func(t *testing.T) {
		remove := func(status int, id uuid.UUID, token string) {
			t.Helper()
			it.expect(t, status, call{method: http.MethodDelete, path: categoryPath(id), token: token})
		}
		remove(http.StatusForbidden, leaf.Id, student.token)
		remove(http.StatusConflict, first.Id, admin.token) // has a subcategory

		created := it.course(t, admin.token, newCourseRequest(leaf.Id))
		remove(http.StatusConflict, leaf.Id, admin.token) // has a course
		it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: coursePath(created.Id), token: admin.token})
		remove(http.StatusNoContent, leaf.Id, admin.token) // the course is deleted
		remove(http.StatusNotFound, leaf.Id, admin.token)
		remove(http.StatusNoContent, first.Id, admin.token)

		if got := it.categoriesAmong(t, admin.token, "?include_hidden=true", all...); !slices.Equal(got, []uuid.UUID{root.Id, second.Id}) {
			t.Errorf("after delete = %v", got)
		}
		it.expect(t, http.StatusBadRequest, call{
			method: http.MethodPost, path: "/api/v1/courses", token: admin.token, body: newCourseRequest(leaf.Id),
		})
		// A deleted slug can be used again.
		reuse := newCategoryRequest(nil, 0)
		reuse.Slug = leaf.Slug
		created2 := decode[generated.Category](t, it.expect(t, http.StatusCreated, call{
			method: http.MethodPost, path: "/api/v1/categories", token: admin.token, body: reuse,
		}))
		it.removeCategoryAfterTest(t, created2.Id)
	})
}

// ---- courses ----

func TestIntegrationCourseLifecycle(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	events := it.events(course.EventCourseCreated, course.EventCoursePublished, course.EventCourseArchived)
	admin := it.member(t, "system_admin")
	creator := it.member(t, "course_creator")
	stranger := it.member(t, "student")
	category := it.category(t, admin.token, nil, 0)

	request := newCourseRequest(category.Id)
	key, limit := "the-secret-key", 30
	request.EnrollmentKey, request.MaxStudents = &key, &limit
	response := it.expect(t, http.StatusCreated, call{method: http.MethodPost, path: "/api/v1/courses", token: creator.token, body: request})
	if strings.Contains(string(response.body), key) {
		t.Error("the response reveals the enrolment key")
	}
	created := decode[generated.CourseDetail](t, response)
	if created.Id.Version() != 7 || created.Status != generated.CourseStatusDraft || created.CreatedBy != creator.ID ||
		created.Visibility != generated.CourseVisibilityPublic || !created.HasEnrollmentKey ||
		created.MaxStudents == nil || *created.MaxStudents != limit {
		t.Errorf("created = %+v", created)
	}
	if event, ok := nextEvent(t, events).(course.CourseCreated); !ok || event.CourseID != created.Id || event.ActorID != creator.ID {
		t.Errorf("event = %+v", event)
	}

	// The creator is enrolled as teacher, with the matching course role.
	participants := decode[generated.EnrollmentList](t, it.expect(t, http.StatusOK,
		call{method: http.MethodGet, path: coursePath(created.Id, "enrollments"), token: creator.token}))
	if participants.Total != 1 || participants.Items[0].UserId != creator.ID ||
		participants.Items[0].RoleSlug != generated.CourseRoleTeacher || it.roleCount(t, creator.ID, created.Id) != 1 {
		t.Errorf("participants = %+v", participants)
	}

	duplicate := newCourseRequest(category.Id)
	duplicate.Code = strings.ToUpper(request.Code)
	it.expect(t, http.StatusConflict, call{method: http.MethodPost, path: "/api/v1/courses", token: creator.token, body: duplicate})
	it.expect(t, http.StatusForbidden, call{method: http.MethodPost, path: "/api/v1/courses", token: stranger.token, body: newCourseRequest(category.Id)})

	search := url.Values{"search": {request.Code}}
	get := func(status int, token string) generated.CourseDetail {
		t.Helper()
		result := it.expect(t, status, call{method: http.MethodGet, path: coursePath(created.Id), token: token})
		if status != http.StatusOK {
			return generated.CourseDetail{}
		}
		return decode[generated.CourseDetail](t, result)
	}
	listed := func(token string) bool {
		t.Helper()
		return slices.Contains(it.listCourses(t, token, "/api/v1/courses", search), created.Id)
	}

	t.Run("a draft is private to its people", func(t *testing.T) {
		get(http.StatusNotFound, "")
		// The seeded student role has course:read; at system level it must not
		// open drafts.
		get(http.StatusForbidden, stranger.token)
		get(http.StatusOK, creator.token)
		get(http.StatusOK, admin.token)
		if listed("") || listed(stranger.token) || !listed(creator.token) || !listed(admin.token) {
			t.Error("the catalog does not match the access rules")
		}
		if got := it.listCourses(t, "", "/api/v1/courses", url.Values{"search": {request.Code}, "status": {"draft"}}); len(got) != 0 {
			t.Errorf("anonymous draft filter = %v", got)
		}
		if !slices.Contains(it.listCourses(t, creator.token, "/api/v1/courses/mine", nil), created.Id) {
			t.Error("the course is missing from /mine")
		}
		if slices.Contains(it.listCourses(t, stranger.token, "/api/v1/courses/mine", nil), created.Id) {
			t.Error("/mine shows a course of someone else")
		}
		it.expect(t, http.StatusUnauthorized, call{method: http.MethodGet, path: "/api/v1/courses/mine"})
		it.expect(t, http.StatusUnauthorized, call{method: http.MethodGet, path: coursePath(created.Id), token: "garbage"})
	})

	t.Run("sections", func(t *testing.T) {
		hiddenFlag := false
		var ids []uuid.UUID
		for i, body := range []generated.CreateSectionRequest{
			{Title: "One"}, {Title: "Two", IsVisible: &hiddenFlag}, {Title: "Three"},
		} {
			section := decode[generated.Section](t, it.expect(t, http.StatusCreated,
				call{method: http.MethodPost, path: coursePath(created.Id, "sections"), token: creator.token, body: body}))
			if section.Position != i {
				t.Errorf("section %d position = %d", i, section.Position)
			}
			ids = append(ids, section.Id)
		}

		reorder := func(status int, token string, order ...uuid.UUID) reply {
			t.Helper()
			return it.expect(t, status, call{
				method: http.MethodPut, path: coursePath(created.Id, "sections", "reorder"), token: token,
				body: generated.ReorderSectionsRequest{SectionIds: order},
			})
		}
		reorder(http.StatusForbidden, stranger.token, ids[2], ids[1], ids[0])
		reorder(http.StatusBadRequest, creator.token, ids[2], ids[1])
		reorder(http.StatusBadRequest, creator.token, ids[2], ids[2], ids[0])
		reorder(http.StatusBadRequest, creator.token, ids[2], ids[1], uuid.New())
		reordered := decode[generated.SectionList](t, reorder(http.StatusOK, creator.token, ids[2], ids[1], ids[0]))
		if len(reordered.Items) != 3 || reordered.Items[0].Id != ids[2] || reordered.Items[2].Id != ids[0] || reordered.Items[2].Position != 2 {
			t.Errorf("reordered = %+v", reordered)
		}

		title := "Renamed"
		section := coursePath(created.Id, "sections", ids[0].String())
		updated := decode[generated.Section](t, it.expect(t, http.StatusOK, call{
			method: http.MethodPatch, path: section, token: creator.token, body: generated.UpdateSectionRequest{Title: &title},
		}))
		if updated.Title != title || updated.Position != 2 || !updated.IsVisible {
			t.Errorf("updated = %+v", updated)
		}

		// A section is only reachable through its own course.
		other := it.course(t, creator.token, newCourseRequest(category.Id))
		it.expect(t, http.StatusNotFound, call{
			method: http.MethodDelete, path: coursePath(other.Id, "sections", ids[0].String()), token: creator.token,
		})

		it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: coursePath(created.Id, "sections", ids[2].String()), token: creator.token})
		after := get(http.StatusOK, creator.token).Sections
		if len(after) != 2 || after[0].Id != ids[1] || after[0].Position != 0 || after[1].Id != ids[0] || after[1].Position != 1 {
			t.Errorf("after delete = %+v", after)
		}
	})

	t.Run("publish and archive", func(t *testing.T) {
		// Drain the creation event of the course made for the section test.
		nextEvent(t, events)

		change := func(status int, action, token string) {
			t.Helper()
			it.expect(t, status, call{method: http.MethodPost, path: coursePath(created.Id, action), token: token})
		}
		change(http.StatusForbidden, "publish", stranger.token)
		assertNoEvent(t, events)

		change(http.StatusOK, "publish", creator.token)
		if event, ok := nextEvent(t, events).(course.CoursePublished); !ok || event.CourseID != created.Id {
			t.Errorf("event = %+v", event)
		}
		change(http.StatusOK, "publish", creator.token)
		assertNoEvent(t, events)

		public := get(http.StatusOK, "")
		if public.Status != generated.CourseStatusPublished || len(public.Sections) != 1 {
			t.Errorf("anonymous view = %+v; hidden sections must be left out", public)
		}
		if !listed("") {
			t.Error("a published public course is not in the catalog")
		}

		private := generated.CourseVisibilityPrivate
		it.expect(t, http.StatusOK, call{method: http.MethodPatch, path: coursePath(created.Id), token: creator.token,
			body: generated.UpdateCourseRequest{Visibility: &private}})
		get(http.StatusNotFound, "")
		get(http.StatusForbidden, stranger.token)
		if listed("") || listed(stranger.token) {
			t.Error("a private course is listed")
		}

		change(http.StatusOK, "archive", creator.token)
		if event, ok := nextEvent(t, events).(course.CourseArchived); !ok || event.CourseID != created.Id {
			t.Errorf("event = %+v", event)
		}
		change(http.StatusOK, "archive", creator.token)
		assertNoEvent(t, events)
	})

	t.Run("update and delete", func(t *testing.T) {
		patch := func(status int, body map[string]any) generated.Course {
			t.Helper()
			result := it.expect(t, status, call{method: http.MethodPatch, path: coursePath(created.Id), token: creator.token, body: body})
			if status != http.StatusOK {
				return generated.Course{}
			}
			return decode[generated.Course](t, result)
		}
		renamed := patch(http.StatusOK, map[string]any{"title": "New title"})
		if renamed.Title != "New title" || renamed.MaxStudents == nil || !renamed.HasEnrollmentKey {
			t.Errorf("omitted fields changed: %+v", renamed)
		}
		cleared := patch(http.StatusOK, map[string]any{"max_students": nil, "enrollment_key": nil})
		if cleared.MaxStudents != nil || cleared.HasEnrollmentKey {
			t.Errorf("null did not clear: %+v", cleared)
		}
		patch(http.StatusBadRequest, map[string]any{"max_students": 0})
		patch(http.StatusBadRequest, map[string]any{"title": "  "})
		patch(http.StatusBadRequest, map[string]any{"category_id": uuid.New()})

		remove := call{method: http.MethodDelete, path: coursePath(created.Id), token: creator.token}
		remove.token = stranger.token
		it.expect(t, http.StatusForbidden, remove)
		// The creator holds course:delete through the system role.
		remove.token = creator.token
		it.expect(t, http.StatusNoContent, remove)
		it.expect(t, http.StatusNotFound, remove)
		get(http.StatusNotFound, admin.token)
		if listed(admin.token) || slices.Contains(it.listCourses(t, creator.token, "/api/v1/courses/mine", nil), created.Id) {
			t.Error("a deleted course is still listed")
		}
	})
}

// ---- enrolments ----

// publishedCourse creates a published course owned by the administrator.
func (it *integration) publishedCourse(t *testing.T, admin member, edit func(*generated.CreateCourseRequest)) generated.CourseDetail {
	t.Helper()
	category := it.category(t, admin.token, nil, 0)
	request := newCourseRequest(category.Id)
	if edit != nil {
		edit(&request)
	}
	created := it.course(t, admin.token, request)
	it.expect(t, http.StatusOK, call{method: http.MethodPost, path: coursePath(created.Id, "publish"), token: admin.token})
	return created
}

func TestIntegrationManualEnrolment(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	events := it.events(course.EventUserEnrolled, course.EventUserUnenrolled)
	admin := it.member(t, "system_admin")
	private := generated.CourseVisibilityPrivate
	created := it.publishedCourse(t, admin, func(r *generated.CreateCourseRequest) { r.Visibility = &private })
	nextEvent(t, events) // the creator

	teacher, student, outsider := it.member(t, ""), it.member(t, ""), it.member(t, "")
	path := coursePath(created.Id, "enrollments")
	enrol := func(status int, token string, userID uuid.UUID, role *generated.CourseRole) generated.Enrollment {
		t.Helper()
		result := it.expect(t, status, call{method: http.MethodPost, path: path, token: token,
			body: generated.CreateEnrollmentRequest{UserId: userID, RoleSlug: role}})
		if status != http.StatusCreated {
			return generated.Enrollment{}
		}
		return decode[generated.Enrollment](t, result)
	}
	teacherRole := generated.CourseRoleTeacher
	enrol(http.StatusCreated, admin.token, teacher.ID, &teacherRole)
	nextEvent(t, events)

	// The new teacher may manage participants at once.
	enrolled := enrol(http.StatusCreated, teacher.token, student.ID, nil)
	if enrolled.RoleSlug != generated.CourseRoleStudent || enrolled.EnrolMethod != generated.EnrolMethodManual ||
		enrolled.Status != generated.EnrollmentStatusActive || enrolled.EnrolledBy == nil || *enrolled.EnrolledBy != teacher.ID ||
		enrolled.User == nil || enrolled.User.Username != student.Username {
		t.Errorf("enrolled = %+v", enrolled)
	}
	if event, ok := nextEvent(t, events).(course.UserEnrolled); !ok || event.UserID != student.ID || event.ActorID != teacher.ID {
		t.Errorf("event = %+v", event)
	}

	enrol(http.StatusConflict, teacher.token, student.ID, nil)
	enrol(http.StatusBadRequest, teacher.token, uuid.New(), nil)
	adminRole := generated.CourseRole("system_admin")
	enrol(http.StatusBadRequest, teacher.token, outsider.ID, &adminRole)
	enrol(http.StatusForbidden, student.token, outsider.ID, nil)
	enrol(http.StatusForbidden, outsider.token, outsider.ID, nil)
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: path, token: student.token})
	if it.roleCount(t, outsider.ID, created.Id) != 0 {
		t.Error("a rejected request granted a role")
	}

	list := decode[generated.EnrollmentList](t, it.expect(t, http.StatusOK,
		call{method: http.MethodGet, path: path + "?limit=2&offset=1", token: teacher.token}))
	if list.Total != 3 || len(list.Items) != 2 || list.Items[1].User == nil ||
		list.Items[1].User.Email == nil || *list.Items[1].User.Email != student.Email {
		t.Errorf("list = %+v", list)
	}

	view := call{method: http.MethodGet, path: coursePath(created.Id), token: student.token}
	mine := func() bool {
		t.Helper()
		return slices.Contains(it.listCourses(t, student.token, "/api/v1/courses/mine", nil), created.Id)
	}
	it.expect(t, http.StatusOK, view)
	if !mine() {
		t.Error("the course is missing from the student's courses")
	}

	enrollmentPath := path + "/" + enrolled.Id.String()
	setStatus := func(status generated.EnrollmentStatus) {
		t.Helper()
		it.expect(t, http.StatusOK, call{method: http.MethodPatch, path: enrollmentPath, token: teacher.token,
			body: generated.UpdateEnrollmentRequest{Status: &status}})
	}
	setStatus(generated.EnrollmentStatusSuspended)
	it.expect(t, http.StatusForbidden, view)
	if mine() || it.roleCount(t, student.ID, created.Id) != 0 {
		t.Error("a suspended student keeps access")
	}
	setStatus(generated.EnrollmentStatusActive)
	it.expect(t, http.StatusOK, view)
	if it.roleCount(t, student.ID, created.Id) != 1 {
		t.Error("reactivation did not restore the role")
	}

	// Promotion and demotion take effect at once.
	patch := coursePath(created.Id)
	title := map[string]any{"title": "Edited by a participant"}
	it.expect(t, http.StatusForbidden, call{method: http.MethodPatch, path: patch, token: student.token, body: title})
	it.expect(t, http.StatusOK, call{method: http.MethodPatch, path: enrollmentPath, token: teacher.token,
		body: generated.UpdateEnrollmentRequest{RoleSlug: &teacherRole}})
	it.expect(t, http.StatusOK, call{method: http.MethodPatch, path: patch, token: student.token, body: title})

	it.expect(t, http.StatusForbidden, call{method: http.MethodDelete, path: enrollmentPath, token: outsider.token})
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: enrollmentPath, token: teacher.token})
	if event, ok := nextEvent(t, events).(course.UserUnenrolled); !ok || event.UserID != student.ID {
		t.Errorf("event = %+v", event)
	}
	it.expect(t, http.StatusNotFound, call{method: http.MethodDelete, path: enrollmentPath, token: teacher.token})
	it.expect(t, http.StatusForbidden, view)
	it.expect(t, http.StatusForbidden, call{method: http.MethodPatch, path: patch, token: student.token, body: title})
	if mine() || it.roleCount(t, student.ID, created.Id) != 0 {
		t.Error("an unenrolled user keeps access")
	}
}

func selfEnrolCall(courseID uuid.UUID, token string, key *string) call {
	c := call{method: http.MethodPost, path: coursePath(courseID, "enrol"), token: token}
	if key != nil {
		c.body = generated.SelfEnrolRequest{EnrollmentKey: key}
	}
	return c
}

func TestIntegrationSelfEnrolment(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	admin := it.member(t, "system_admin")
	student := it.member(t, "")
	category := it.category(t, admin.token, nil, 0)

	key, wrong, enabled := "open-sesame", "open-sesam", true
	request := newCourseRequest(category.Id)
	request.EnrollmentKey = &key
	created := it.course(t, admin.token, request)
	patch := func(body map[string]any) {
		t.Helper()
		it.expect(t, http.StatusOK, call{method: http.MethodPatch, path: coursePath(created.Id), token: admin.token, body: body})
	}

	it.expect(t, http.StatusUnauthorized, selfEnrolCall(created.Id, "", &key))
	it.expect(t, http.StatusNotFound, selfEnrolCall(uuid.New(), student.token, &key))
	patch(map[string]any{"self_enrol_enabled": enabled})
	it.expect(t, http.StatusForbidden, selfEnrolCall(created.Id, student.token, &key)) // draft
	it.expect(t, http.StatusOK, call{method: http.MethodPost, path: coursePath(created.Id, "publish"), token: admin.token})
	patch(map[string]any{"self_enrol_enabled": false})
	it.expect(t, http.StatusForbidden, selfEnrolCall(created.Id, student.token, &key))
	patch(map[string]any{"self_enrol_enabled": true})

	it.expect(t, http.StatusBadRequest, selfEnrolCall(created.Id, student.token, &wrong))
	it.expect(t, http.StatusBadRequest, selfEnrolCall(created.Id, student.token, nil))
	if it.roleCount(t, student.ID, created.Id) != 0 {
		t.Error("a rejected enrolment granted a role")
	}

	enrolled := decode[generated.Enrollment](t, it.expect(t, http.StatusCreated, selfEnrolCall(created.Id, student.token, &key)))
	if enrolled.UserId != student.ID || enrolled.RoleSlug != generated.CourseRoleStudent ||
		enrolled.EnrolMethod != generated.EnrolMethodSelfEnrolKey || it.roleCount(t, student.ID, created.Id) != 1 {
		t.Errorf("enrolled = %+v", enrolled)
	}
	wantCode(t, it.expect(t, http.StatusConflict, selfEnrolCall(created.Id, student.token, &key)), course.CodeAlreadyEnrolled)

	// Without a key on the course, no body is needed.
	patch(map[string]any{"enrollment_key": ""})
	it.expect(t, http.StatusCreated, selfEnrolCall(created.Id, it.member(t, "").token, nil))
}

func TestIntegrationSelfEnrolCapacity(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	admin := it.member(t, "system_admin")
	const seats, applicants = 3, 12
	limit, enabled := seats, true
	created := it.publishedCourse(t, admin, func(r *generated.CreateCourseRequest) {
		r.MaxStudents, r.SelfEnrolEnabled = &limit, &enabled
	})
	students := make([]member, applicants)
	for i := range students {
		students[i] = it.member(t, "")
	}

	// Open the connections up front, so that the transactions really overlap.
	var connections []*pgxpool.Conn
	for range min(applicants, int(it.pool.Config().MaxConns)) {
		connection, err := it.pool.Acquire(t.Context())
		if err != nil {
			t.Fatalf("acquire: %v", err)
		}
		connections = append(connections, connection)
	}
	for _, connection := range connections {
		connection.Release()
	}

	var wg sync.WaitGroup
	start := make(chan struct{})
	results := make([]reply, applicants)
	for i, student := range students {
		wg.Go(func() {
			<-start
			result, err := it.send(t.Context(), selfEnrolCall(created.Id, student.token, nil))
			if err != nil {
				t.Error(err)
			}
			results[i] = result
		})
	}
	close(start)
	wg.Wait()

	count := map[int]int{}
	for _, result := range results {
		count[result.status]++
		if result.status == http.StatusConflict {
			wantCode(t, result, course.CodeCourseFull)
		}
	}
	if count[http.StatusCreated] != seats || count[http.StatusConflict] != applicants-seats {
		t.Fatalf("statuses = %v, want %d created and %d conflicts", count, seats, applicants-seats)
	}
	var enrolled, roles int
	err := it.pool.QueryRow(t.Context(), `
		SELECT (SELECT COUNT(*) FROM enrollments WHERE course_id = $1 AND role_slug = 'student'),
		       (SELECT COUNT(*) FROM role_assignments ra JOIN roles r ON r.id = ra.role_id
		        WHERE ra.context_type = 'course' AND ra.context_id = $1 AND r.slug = 'student')`,
		created.Id).Scan(&enrolled, &roles)
	if err != nil || enrolled != seats || roles != seats {
		t.Errorf("enrolled = %d, student roles = %d, %v; want %d", enrolled, roles, err, seats)
	}
}

// ---- hierarchical RBAC with the real resolver ----

func TestIntegrationCourseHierarchicalRBAC(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	admin := it.member(t, "system_admin")

	// faculty -> department, and an unrelated elsewhere.
	faculty := it.category(t, admin.token, nil, 0)
	department := it.category(t, admin.token, &faculty.Id, 0)
	elsewhere := it.category(t, admin.token, nil, 0)

	for _, role := range []string{"course_creator", "teacher"} {
		t.Run(role+" of a category", func(t *testing.T) {
			// The courses are two levels below the grant.
			inside := it.course(t, admin.token, newCourseRequest(department.Id))
			outside := it.course(t, admin.token, newCourseRequest(elsewhere.Id))
			staff, learner := it.member(t, ""), it.member(t, "")
			title := map[string]any{"title": "Edited"}
			edit := func(status int, id uuid.UUID) {
				t.Helper()
				it.expect(t, status, call{method: http.MethodPatch, path: coursePath(id), token: staff.token, body: title})
			}
			edit(http.StatusForbidden, inside.Id)

			assignment := it.assign(t, admin.token, staff.ID, role, generated.ContextTypeCategory, faculty.Id)

			// course:edit
			edit(http.StatusOK, inside.Id)
			edit(http.StatusForbidden, outside.Id)
			it.expect(t, http.StatusCreated, call{method: http.MethodPost, path: coursePath(inside.Id, "sections"),
				token: staff.token, body: generated.CreateSectionRequest{Title: "One"}})
			it.expect(t, http.StatusForbidden, call{method: http.MethodPost, path: coursePath(outside.Id, "sections"),
				token: staff.token, body: generated.CreateSectionRequest{Title: "One"}})

			// course:enroll_manage
			body := generated.CreateEnrollmentRequest{UserId: learner.ID}
			it.expect(t, http.StatusCreated, call{method: http.MethodPost, path: coursePath(inside.Id, "enrollments"), token: staff.token, body: body})
			it.expect(t, http.StatusForbidden, call{method: http.MethodPost, path: coursePath(outside.Id, "enrollments"), token: staff.token, body: body})
			it.expect(t, http.StatusOK, call{method: http.MethodGet, path: coursePath(inside.Id, "enrollments"), token: staff.token})
			it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: coursePath(outside.Id, "enrollments"), token: staff.token})

			// Drafts are visible under the category only.
			it.expect(t, http.StatusOK, call{method: http.MethodGet, path: coursePath(inside.Id), token: staff.token})
			it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: coursePath(outside.Id), token: staff.token})
			listed := it.listCourses(t, staff.token, "/api/v1/courses", url.Values{"limit": {"100"}, "category_id": {department.Id.String()}})
			if !slices.Contains(listed, inside.Id) {
				t.Errorf("catalog = %v, want %s", listed, inside.Id)
			}
			if got := it.listCourses(t, staff.token, "/api/v1/courses", url.Values{"category_id": {elsewhere.Id.String()}}); len(got) != 0 {
				t.Errorf("drafts elsewhere are listed: %v", got)
			}

			// Only course_creator holds course:create and course:delete.
			creates := role == "course_creator"
			want := http.StatusForbidden
			if creates {
				want = http.StatusCreated
			}
			it.expect(t, want, call{method: http.MethodPost, path: "/api/v1/courses", token: staff.token, body: newCourseRequest(department.Id)})
			it.expect(t, http.StatusForbidden, call{method: http.MethodPost, path: "/api/v1/courses", token: staff.token, body: newCourseRequest(elsewhere.Id)})
			// Moving a course out of reach is not allowed.
			it.expect(t, http.StatusForbidden, call{method: http.MethodPatch, path: coursePath(inside.Id), token: staff.token,
				body: map[string]any{"category_id": elsewhere.Id}})

			// The hierarchy is read live: moving the course moves the permission.
			move := func(to uuid.UUID) {
				t.Helper()
				it.expect(t, http.StatusOK, call{method: http.MethodPatch, path: coursePath(inside.Id), token: admin.token,
					body: map[string]any{"category_id": to}})
			}
			move(elsewhere.Id)
			edit(http.StatusForbidden, inside.Id)
			move(department.Id)
			edit(http.StatusOK, inside.Id)

			it.expect(t, http.StatusNoContent, call{method: http.MethodDelete,
				path: userPath(staff.ID) + "/roles/" + assignment.Id.String(), token: admin.token})
			edit(http.StatusForbidden, inside.Id)
		})
	}

	t.Run("course:read of a category opens its drafts", func(t *testing.T) {
		draft := it.course(t, admin.token, newCourseRequest(department.Id))
		reader := it.member(t, "student")
		view := call{method: http.MethodGet, path: coursePath(draft.Id), token: reader.token}
		it.expect(t, http.StatusForbidden, view)
		it.assign(t, admin.token, reader.ID, "student", generated.ContextTypeCategory, faculty.Id)
		it.expect(t, http.StatusOK, view)
		if got := it.listCourses(t, reader.token, "/api/v1/courses", url.Values{"category_id": {department.Id.String()}}); !slices.Contains(got, draft.Id) {
			t.Errorf("catalog = %v", got)
		}
	})

	t.Run("category:manage of a category", func(t *testing.T) {
		manager := it.member(t, "")
		it.assign(t, admin.token, manager.ID, "system_admin", generated.ContextTypeCategory, faculty.Id)

		child := it.category(t, manager.token, &department.Id, 0)
		it.expect(t, http.StatusForbidden, call{method: http.MethodPost, path: "/api/v1/categories", token: manager.token,
			body: newCategoryRequest(&elsewhere.Id, 0)})
		it.expect(t, http.StatusForbidden, call{method: http.MethodPost, path: "/api/v1/categories", token: manager.token,
			body: newCategoryRequest(nil, 0)})
		for name, parent := range map[string]any{"another tree": elsewhere.Id, "the top level": nil} {
			result, err := it.send(t.Context(), call{method: http.MethodPatch, path: categoryPath(child.Id), token: manager.token,
				body: map[string]any{"parent_id": parent}})
			if err != nil || result.status != http.StatusForbidden {
				t.Errorf("move to %s = %d, %v", name, result.status, err)
			}
		}

		for _, id := range []uuid.UUID{child.Id, elsewhere.Id} {
			it.expect(t, http.StatusOK, call{method: http.MethodPatch, path: categoryPath(id), token: admin.token,
				body: map[string]any{"is_visible": false}})
		}
		got := it.categoriesAmong(t, manager.token, "?include_hidden=true", child.Id, elsewhere.Id)
		if !slices.Equal(got, []uuid.UUID{child.Id}) {
			t.Errorf("hidden categories of the manager = %v, want %s", got, child.Id)
		}
	})
}
