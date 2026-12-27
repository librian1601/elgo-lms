package api

import (
	"errors"
	"net/http"
	"slices"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

func activityModuleStarPath(moduleType string) string {
	return "/api/v1/activity-modules/" + moduleType + "/star"
}

func TestIntegrationActivityModulesAndStars(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	teacher := it.member(t, "teacher")
	student := it.member(t, "student")

	// Anonymous requests are rejected with 401 on all 3 routes.
	it.expect(t, http.StatusUnauthorized, call{method: http.MethodGet, path: "/api/v1/activity-modules"})
	it.expect(t, http.StatusUnauthorized, call{method: http.MethodPut, path: activityModuleStarPath("quiz")})
	it.expect(t, http.StatusUnauthorized, call{method: http.MethodDelete, path: activityModuleStarPath("quiz")})

	// Initial list contains exactly the 21 active modules in deterministic order.
	list := decode[generated.ActivityModuleList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: "/api/v1/activity-modules", token: teacher.token,
	}))
	wantOrder := []string{"assignment", "quiz", "file", "page", "url", "text_media", "folder", "book", "forum", "choice", "attendance", "feedback", "glossary", "sticky_notes", "wiki", "lesson", "workshop", "database", "imscp", "scorm", "h5p"}
	gotOrder := make([]string, len(list.Items))
	for i, m := range list.Items {
		gotOrder[i] = m.Type
		if m.Starred {
			t.Errorf("initial module %q starred = true, want false", m.Type)
		}
		if m.NameKey == "" || m.DescriptionKey == "" || m.TipsKey == "" || m.RequiredCapability == "" {
			t.Errorf("module %q missing metadata: %+v", m.Type, m)
		}
	}
	if !slices.Equal(gotOrder, wantOrder) {
		t.Fatalf("activity modules order = %v, want %v", gotOrder, wantOrder)
	}
	if list.Items[0].Category != generated.ActivityModuleCategoryActivity ||
		list.Items[1].Category != generated.ActivityModuleCategoryActivity ||
		list.Items[2].Category != generated.ActivityModuleCategoryResource ||
		list.Items[3].Category != generated.ActivityModuleCategoryResource ||
		list.Items[4].Category != generated.ActivityModuleCategoryResource ||
		list.Items[5].Category != generated.ActivityModuleCategoryResource ||
		list.Items[6].Category != generated.ActivityModuleCategoryResource ||
		list.Items[7].Category != generated.ActivityModuleCategoryResource ||
		list.Items[8].Category != generated.ActivityModuleCategoryActivity ||
		list.Items[9].Category != generated.ActivityModuleCategoryActivity ||
		list.Items[10].Category != generated.ActivityModuleCategoryActivity ||
		list.Items[11].Category != generated.ActivityModuleCategoryActivity ||
		list.Items[12].Category != generated.ActivityModuleCategoryActivity ||
		list.Items[13].Category != generated.ActivityModuleCategoryActivity ||
		list.Items[14].Category != generated.ActivityModuleCategoryActivity ||
		list.Items[15].Category != generated.ActivityModuleCategoryActivity ||
		list.Items[16].Category != generated.ActivityModuleCategoryActivity ||
		list.Items[17].Category != generated.ActivityModuleCategoryActivity ||
		list.Items[18].Category != generated.ActivityModuleCategoryResource ||
		list.Items[19].Category != generated.ActivityModuleCategoryActivity ||
		list.Items[20].Category != generated.ActivityModuleCategoryActivity {
		t.Fatalf("unexpected module categories: %+v", list.Items)
	}

	// Unknown module types are rejected with 404 on PUT and DELETE.
	for _, bad := range []string{"synthetic_unavailable", "does_not_exist"} {
		it.expect(t, http.StatusNotFound, call{
			method: http.MethodPut, path: activityModuleStarPath(bad), token: teacher.token,
		})
		it.expect(t, http.StatusNotFound, call{
			method: http.MethodDelete, path: activityModuleStarPath(bad), token: teacher.token,
		})
	}

	// PUT star is idempotent, including under concurrent requests.
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			it.expect(t, http.StatusNoContent, call{
				method: http.MethodPut, path: activityModuleStarPath("quiz"), token: teacher.token,
			})
		}()
	}
	wg.Wait()
	it.expect(t, http.StatusNoContent, call{
		method: http.MethodPut, path: activityModuleStarPath("file"), token: teacher.token,
	})

	teacherList := decode[generated.ActivityModuleList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: "/api/v1/activity-modules", token: teacher.token,
	}))
	for _, m := range teacherList.Items {
		want := m.Type == "quiz" || m.Type == "file"
		if m.Starred != want {
			t.Errorf("teacher module %q starred = %v, want %v", m.Type, m.Starred, want)
		}
	}

	// Stars are isolated per user.
	studentList := decode[generated.ActivityModuleList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: "/api/v1/activity-modules", token: student.token,
	}))
	for _, m := range studentList.Items {
		if m.Starred {
			t.Errorf("student saw teacher star on %q", m.Type)
		}
	}
	it.expect(t, http.StatusNoContent, call{
		method: http.MethodPut, path: activityModuleStarPath("assignment"), token: student.token,
	})
	studentList = decode[generated.ActivityModuleList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: "/api/v1/activity-modules", token: student.token,
	}))
	for _, m := range studentList.Items {
		want := m.Type == "assignment"
		if m.Starred != want {
			t.Errorf("student module %q starred = %v, want %v", m.Type, m.Starred, want)
		}
	}

	// DELETE star is idempotent (repeat delete + never-starred module).
	it.expect(t, http.StatusNoContent, call{
		method: http.MethodDelete, path: activityModuleStarPath("quiz"), token: teacher.token,
	})
	it.expect(t, http.StatusNoContent, call{
		method: http.MethodDelete, path: activityModuleStarPath("quiz"), token: teacher.token,
	})
	it.expect(t, http.StatusNoContent, call{
		method: http.MethodDelete, path: activityModuleStarPath("page"), token: teacher.token,
	})

	teacherList = decode[generated.ActivityModuleList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: "/api/v1/activity-modules", token: teacher.token,
	}))
	for _, m := range teacherList.Items {
		want := m.Type == "file"
		if m.Starred != want {
			t.Errorf("teacher after unstar module %q starred = %v, want %v", m.Type, m.Starred, want)
		}
	}

	// Deleting the student's user row cascades cleanly to user_starred_activity_modules.
	if _, err := it.pool.Exec(t.Context(), "DELETE FROM users WHERE id = $1", student.ID); err != nil {
		t.Fatalf("cascade delete user with starred modules: %v", err)
	}
	var remaining int
	if err := it.pool.QueryRow(t.Context(),
		"SELECT COUNT(*) FROM user_starred_activity_modules WHERE user_id = $1", student.ID,
	).Scan(&remaining); err != nil {
		t.Fatalf("count remaining stars: %v", err)
	}
	if remaining != 0 {
		t.Errorf("remaining stars after user delete = %d, want 0", remaining)
	}
}

func TestIntegrationActivityRepositoryCreateInTxRejectsUnregisteredKind(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	repo := activity.NewRepository(it.pool)

	tx, err := it.pool.Begin(t.Context())
	if err != nil {
		t.Fatalf("begin tx: %v", err)
	}
	defer func() {
		if rbErr := tx.Rollback(t.Context()); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
			t.Errorf("rollback tx: %v", rbErr)
		}
	}()

	_, err = repo.CreateInTx(t.Context(), tx, activity.Activity{
		ID:        uuid.Must(uuid.NewV7()),
		CourseID:  uuid.New(),
		SectionID: uuid.New(),
		Kind:      "synthetic_unavailable",
		Title:     "Unregistered kind",
		CreatedBy: uuid.New(),
	})
	if !errors.Is(err, apperr.ErrValidation) {
		t.Fatalf("CreateInTx(unregistered kind) = %v, want ErrValidation", err)
	}
}
