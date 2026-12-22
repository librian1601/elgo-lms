package api

// Integration tests of the recycle bin (modules/trash), on the harness of
// iam_integration_test.go. Listing and restoring look only at rows of the
// test, found by unique names. Emptying the bin and the retention act on
// the whole database, so those tests move the deletion times of their own
// rows further back than any other test's (backdateDeletion) and purge only what is
// older than that.

import (
	"bytes"
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/trash"
	"github.com/librian1601/elgo-lms/backend/internal/platform/worker"
)

// backdatedDays is beyond any retention, so emptying with olderThanDays
// purges only the rows a test backdated.
const (
	backdatedDays = trash.MaxRetentionDays + 50
	olderThanDays = trash.MaxRetentionDays
)

func trashPath(rest ...string) string {
	return strings.Join(append([]string{"/api/v1/admin/trash"}, rest...), "/")
}

func trashItemPath(entity generated.TrashEntityType, id uuid.UUID, rest ...string) string {
	return trashPath(append([]string{string(entity), id.String()}, rest...)...)
}

func (it *integration) trashList(t *testing.T, token string, query url.Values) generated.TrashList {
	t.Helper()
	return decode[generated.TrashList](t, it.expect(t, http.StatusOK,
		call{method: http.MethodGet, path: trashPath() + "?" + query.Encode(), token: token}))
}

func (it *integration) restore(t *testing.T, status int, token string, entity generated.TrashEntityType, id uuid.UUID) reply {
	t.Helper()
	return it.expect(t, status, call{method: http.MethodPost, path: trashItemPath(entity, id, "restore"), token: token})
}

func (it *integration) purge(t *testing.T, status int, token string, entity generated.TrashEntityType, id uuid.UUID) reply {
	t.Helper()
	return it.expect(t, status, call{method: http.MethodDelete, path: trashItemPath(entity, id), token: token})
}

// backdateDeletion moves the deletion of a row of table backdatedDays into the past.
func (it *integration) backdateDeletion(t *testing.T, table string, ids ...uuid.UUID) {
	t.Helper()
	tables := []string{"courses", "course_sections", "activities", "categories", "users"}
	if !slices.Contains(tables, table) {
		t.Fatalf("backdateDeletion: unknown table %s", table)
	}
	tag, err := it.pool.Exec(t.Context(),
		"UPDATE "+table+" SET deleted_at = NOW() - make_interval(days => $2) WHERE id = ANY($1) AND deleted_at IS NOT NULL",
		ids, backdatedDays)
	if err != nil || tag.RowsAffected() != int64(len(ids)) {
		t.Fatalf("backdateDeletion %s %v: %d rows, %v", table, ids, tag.RowsAffected(), err)
	}
}

func itemsByID(list generated.TrashList) map[uuid.UUID]generated.TrashItem {
	found := make(map[uuid.UUID]generated.TrashItem, len(list.Items))
	for _, item := range list.Items {
		found[item.Id] = item
	}
	return found
}

func (it *integration) deleteCall(path, token string) call {
	return call{method: http.MethodDelete, path: path, token: token}
}

// fileActivity uploads a file resource into a section.
func (it *integration) fileActivity(t *testing.T, token string, courseID, sectionID uuid.UUID, content []byte) generated.ActivityDetail {
	t.Helper()
	result := it.upload(t, token, sectionActivities(courseID, sectionID, "file"), "notes.pdf", content,
		map[string]string{"title": "Notes " + uniqueName()})
	if result.status != http.StatusCreated {
		t.Fatalf("upload = %d %s", result.status, result.body)
	}
	return decode[generated.ActivityDetail](t, result)
}

func pdfBytes(size int) []byte {
	return append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte{7}, size)...)
}

func (it *integration) rowExists(t *testing.T, table string, id uuid.UUID) bool {
	t.Helper()
	return it.countRows(t, "SELECT COUNT(*) FROM "+table+" WHERE id = $1", id) == 1
}

// ---- tests ----

func TestIntegrationTrashListing(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	marker := uniqueName()

	week := it.section(t, c.admin.token, c.course.Id, marker+" week")
	page := it.newActivity(t, c.teacher.token, c, c.week.Id, pageRequest(marker+" page"))
	it.expect(t, http.StatusNoContent, it.deleteCall(activityPath(page.Id), c.teacher.token))
	it.expect(t, http.StatusNoContent, it.deleteCall(coursePath(c.course.Id, "sections", week.Id.String()), c.teacher.token))

	list := it.trashList(t, c.admin.token, url.Values{"q": {marker}})
	if len(list.Items) != 2 || list.Total != 2 || list.Counts.All != 2 || list.Counts.Section != 1 || list.Counts.Activity != 1 {
		t.Fatalf("search = %+v", list)
	}
	// The newest deletion first.
	section, activity := list.Items[0], list.Items[1]
	if section.Id != week.Id || section.EntityType != generated.TrashEntitySection || !section.CanRestore || !section.CanPurge ||
		section.ParentLabel == nil || *section.ParentLabel != c.course.Title || section.Subtitle != c.course.Code {
		t.Errorf("section item = %+v", section)
	}
	if activity.Id != page.Id || activity.EntityType != generated.TrashEntityActivity || !activity.CanRestore ||
		activity.ParentLabel == nil || !strings.Contains(*activity.ParentLabel, c.course.Title) ||
		!strings.Contains(*activity.ParentLabel, c.week.Title) || activity.Subtitle != "page" {
		t.Errorf("activity item = %+v (parent %v)", activity, activity.ParentLabel)
	}
	if !activity.DeletedAt.Before(section.DeletedAt) && !activity.DeletedAt.Equal(section.DeletedAt) {
		t.Errorf("deleted at: activity %v, section %v", activity.DeletedAt, section.DeletedAt)
	}

	// The type filter pages one type and keeps the counts of all.
	activities := it.trashList(t, c.admin.token, url.Values{"q": {marker}, "type": {"activity"}})
	if len(activities.Items) != 1 || activities.Items[0].Id != page.Id || activities.Total != 1 ||
		activities.Counts.Section != 1 || activities.Counts.All != 2 {
		t.Errorf("activities = %+v", activities)
	}
	paged := it.trashList(t, c.admin.token, url.Values{"q": {marker}, "limit": {"1"}, "offset": {"1"}})
	if len(paged.Items) != 1 || paged.Items[0].Id != page.Id || paged.Total != 2 {
		t.Errorf("second page = %+v", paged)
	}
	// LIKE wildcards in the search are literal.
	if wild := it.trashList(t, c.admin.token, url.Values{"q": {marker[:6] + "%" + marker[8:]}}); len(wild.Items) != 0 {
		t.Errorf("a %% in the search matched %d items", len(wild.Items))
	}
	for _, bad := range []url.Values{{"type": {"lesson"}}, {"limit": {"101"}}, {"q": {strings.Repeat("x", 201)}}} {
		it.expect(t, http.StatusBadRequest, call{method: http.MethodGet, path: trashPath() + "?" + bad.Encode(), token: c.admin.token})
	}
}

func TestIntegrationTrashRestoreNeedsParents(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)

	// An activity cannot come back into a deleted section. A section is
	// deleted only once its activities are.
	week := it.section(t, c.admin.token, c.course.Id, "Week 2")
	lesson := it.newActivity(t, c.teacher.token, c, week.Id, pageRequest("Lesson"))
	other := it.newActivity(t, c.teacher.token, c, week.Id, pageRequest("Other"))
	it.expect(t, http.StatusNoContent, it.deleteCall(activityPath(lesson.Id), c.teacher.token))
	it.expect(t, http.StatusNoContent, it.deleteCall(activityPath(other.Id), c.teacher.token))
	it.expect(t, http.StatusNoContent, it.deleteCall(coursePath(c.course.Id, "sections", week.Id.String()), c.teacher.token))

	item := itemsByID(it.trashList(t, c.admin.token, url.Values{"type": {"activity"}, "q": {"Lesson"}}))[lesson.Id]
	if item.CanRestore || item.RestoreBlocker == nil || *item.RestoreBlocker != generated.TrashRestoreParentDeleted {
		t.Errorf("activity in a deleted section = %+v", item)
	}
	wantCode(t, it.restore(t, http.StatusConflict, c.admin.token, generated.TrashEntityActivity, lesson.Id), trash.CodeParentDeleted)

	it.restore(t, http.StatusNoContent, c.admin.token, generated.TrashEntitySection, week.Id)
	if got := it.courseSectionIDs(t, c.teacher.token, c.course.Id); !slices.Equal(got, []uuid.UUID{c.week.Id, week.Id}) {
		t.Errorf("sections after restore = %v, want the restored one last", got)
	}
	// Its activities stay in the recycle bin until they are restored too.
	if got := it.listActivities(t, c.teacher.token, c.course.Id); slices.Contains(got, other.Id) || slices.Contains(got, lesson.Id) {
		t.Errorf("activities after restoring the section = %v", got)
	}
	it.restore(t, http.StatusNoContent, c.admin.token, generated.TrashEntityActivity, other.Id)
	it.restore(t, http.StatusNoContent, c.admin.token, generated.TrashEntityActivity, lesson.Id)
	restored := decode[generated.ActivityDetail](t, it.expect(t, http.StatusOK,
		call{method: http.MethodGet, path: activityPath(lesson.Id), token: c.student.token}))
	if restored.SectionId != week.Id || restored.Position != 1 {
		t.Errorf("restored activity: section %s position %d, want the end of %s", restored.SectionId, restored.Position, week.Id)
	}
	if got := it.listActivities(t, c.student.token, c.course.Id); !slices.Contains(got, lesson.Id) {
		t.Errorf("the restored activity is missing from the syllabus: %v", got)
	}
	it.restore(t, http.StatusNotFound, c.admin.token, generated.TrashEntityActivity, lesson.Id)
	it.restore(t, http.StatusNotFound, c.admin.token, generated.TrashEntityActivity, uuid.New())

	// A course cannot come back into a deleted category, nor take a code in use.
	shelf := it.category(t, c.admin.token, nil, 0)
	moved := it.course(t, c.admin.token, newCourseRequest(shelf.Id))
	it.expect(t, http.StatusNoContent, it.deleteCall(coursePath(moved.Id), c.admin.token))
	it.expect(t, http.StatusNoContent, it.deleteCall(categoryPath(shelf.Id), c.admin.token))
	wantCode(t, it.restore(t, http.StatusConflict, c.admin.token, generated.TrashEntityCourse, moved.Id), trash.CodeParentDeleted)
	it.restore(t, http.StatusNoContent, c.admin.token, generated.TrashEntityCategory, shelf.Id)
	it.restore(t, http.StatusNoContent, c.admin.token, generated.TrashEntityCourse, moved.Id)

	it.expect(t, http.StatusNoContent, it.deleteCall(coursePath(moved.Id), c.admin.token))
	clash := newCourseRequest(shelf.Id)
	clash.Code = strings.ToLower(moved.Code)
	it.course(t, c.admin.token, clash)
	wantCode(t, it.restore(t, http.StatusConflict, c.admin.token, generated.TrashEntityCourse, moved.Id), trash.CodeCodeConflict)
}

func TestIntegrationTrashRestoreUserConflicts(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	admin := it.member(t, "system_admin")
	gone := it.createAccount(t, "student")
	before := it.login(t, gone.Username)
	it.expect(t, http.StatusNoContent, it.deleteCall(userPath(gone.ID), admin.token))

	// Someone took the username of the deleted account.
	taken := decode[generated.UserDetail](t, it.createViaAPI(t, http.StatusCreated, admin.token, generated.CreateUserRequest{
		Email: uniqueName() + "@example.test", Username: gone.Username, FirstName: "Same", LastName: "Name",
		Password: ptr(integrationPassword),
	}))
	wantCode(t, it.restore(t, http.StatusConflict, admin.token, generated.TrashEntityUser, gone.ID), trash.CodeUsernameConflict)
	item := itemsByID(it.trashList(t, admin.token, url.Values{"type": {"user"}, "q": {gone.Username}}))[gone.ID]
	if item.CanRestore || item.RestoreBlocker == nil || *item.RestoreBlocker != generated.TrashRestoreUsernameConflict {
		t.Errorf("user item = %+v", item)
	}
	it.expect(t, http.StatusNoContent, it.deleteCall(userPath(taken.Id), admin.token))

	// And then its email address.
	email := strings.ToLower(gone.Email)
	other := uniqueName()
	takenEmail := decode[generated.UserDetail](t, it.createViaAPI(t, http.StatusCreated, admin.token, generated.CreateUserRequest{
		Email: email, Username: other, FirstName: "Same", LastName: "Mail", Password: ptr(integrationPassword),
	}))
	wantCode(t, it.restore(t, http.StatusConflict, admin.token, generated.TrashEntityUser, gone.ID), trash.CodeEmailConflict)
	it.expect(t, http.StatusNoContent, it.deleteCall(userPath(takenEmail.Id), admin.token))

	it.restore(t, http.StatusNoContent, admin.token, generated.TrashEntityUser, gone.ID)
	// The account signs in again, but its old sessions stay revoked.
	it.login(t, gone.Username)
	it.expect(t, http.StatusUnauthorized, refreshCall(before.refresh))
}

func ptr[T any](v T) *T { return &v }

func TestIntegrationTrashPurgeRemovesRowsAndFiles(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)

	// An activity and its file.
	content := pdfBytes(4096)
	file := it.fileActivity(t, c.teacher.token, c.course.Id, c.week.Id, content)
	if it.storedFiles(t) != 1 {
		t.Fatalf("stored files = %d", it.storedFiles(t))
	}
	it.purge(t, http.StatusNotFound, c.admin.token, generated.TrashEntityActivity, file.Id) // not deleted yet
	it.expect(t, http.StatusNoContent, it.deleteCall(activityPath(file.Id), c.teacher.token))
	if it.storedFiles(t) != 1 {
		t.Fatal("deleting an activity removed its file before the purge")
	}
	listed := itemsByID(it.trashList(t, c.admin.token, url.Values{"type": {"activity"}}))[file.Id]
	if listed.EstimatedBytes != int64(len(content)) {
		t.Errorf("estimated bytes = %d, want %d", listed.EstimatedBytes, len(content))
	}
	purged := decode[generated.TrashPurgeResult](t, it.purge(t, http.StatusOK, c.admin.token, generated.TrashEntityActivity, file.Id))
	if purged.FreedBytes != int64(len(content)) || purged.DeletedFiles != 1 || purged.Id != file.Id {
		t.Errorf("purge = %+v", purged)
	}
	if it.storedFiles(t) != 0 || it.rowExists(t, "activities", file.Id) {
		t.Errorf("after the purge: %d files, row kept = %v", it.storedFiles(t), it.rowExists(t, "activities", file.Id))
	}
	it.purge(t, http.StatusNotFound, c.admin.token, generated.TrashEntityActivity, file.Id)

	// A section takes along the deleted activities in it, and their files.
	week := it.section(t, c.admin.token, c.course.Id, "Week 2")
	inWeek := it.fileActivity(t, c.teacher.token, c.course.Id, week.Id, pdfBytes(100))
	it.expect(t, http.StatusNoContent, it.deleteCall(activityPath(inWeek.Id), c.teacher.token))
	it.expect(t, http.StatusNoContent, it.deleteCall(coursePath(c.course.Id, "sections", week.Id.String()), c.teacher.token))
	purged = decode[generated.TrashPurgeResult](t, it.purge(t, http.StatusOK, c.admin.token, generated.TrashEntitySection, week.Id))
	if purged.DeletedFiles != 1 || it.storedFiles(t) != 0 ||
		it.rowExists(t, "course_sections", week.Id) || it.rowExists(t, "activities", inWeek.Id) {
		t.Errorf("section purge = %+v, files %d", purged, it.storedFiles(t))
	}

	// A course with a cover, a file, and a quiz whose fixed and random slots
	// and responses point into the question bank the course takes along.
	cover := it.upload(t, c.admin.token, coursePath(c.course.Id, "image"), "cover.png", testPNGBytes(t, 10, 20, 30), nil)
	if cover.status/100 != 2 {
		t.Fatalf("cover upload = %d %s", cover.status, cover.body)
	}
	it.fileActivity(t, c.teacher.token, c.course.Id, c.week.Id, pdfBytes(10))
	pool := it.newQuestionCategory(t, c.teacher.token, c.course.Id, "Pool", nil)
	fixed := it.newQuestion(t, c.teacher.token, c.course.Id, trueFalse("Fixed?", true))
	drawn := trueFalse("Drawn?", false)
	drawn.CategoryId = &pool.Id
	random := it.newQuestion(t, c.teacher.token, c.course.Id, drawn)
	exam := it.newQuiz(t, c, generated.CreateQuizRequest{Title: "Exam"})
	it.setSlots(t, c.teacher.token, exam.Id, http.StatusOK, fixedSlot(fixed.Id, 1), randomSlot(pool.Id, false, 1))
	attempt := decode[generated.Attempt](t, it.startAttempt(t, c.student.token, exam.Id, http.StatusCreated))
	it.submitAttempt(t, c.student.token, attempt.Id)
	if it.storedFiles(t) != 2 {
		t.Fatalf("stored files = %d, want the cover and the file", it.storedFiles(t))
	}

	it.expect(t, http.StatusNoContent, it.deleteCall(coursePath(c.course.Id), c.admin.token))
	purged = decode[generated.TrashPurgeResult](t, it.purge(t, http.StatusOK, c.admin.token, generated.TrashEntityCourse, c.course.Id))
	if purged.DeletedFiles != 2 || it.storedFiles(t) != 0 {
		t.Errorf("course purge = %+v, files %d", purged, it.storedFiles(t))
	}
	for table, id := range map[string]uuid.UUID{
		"courses": c.course.Id, "activities": exam.Id, "questions": random.Id, "question_categories": pool.Id,
		"quiz_attempts": attempt.Id,
	} {
		if it.rowExists(t, table, id) {
			t.Errorf("%s %s survived the purge of its course", table, id)
		}
	}
	if n := it.countRows(t, "SELECT COUNT(*) FROM questions WHERE id = $1", fixed.Id); n != 0 {
		t.Errorf("the fixed question survived: %d", n)
	}
}

func TestIntegrationTrashPurgeUsers(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	it.newActivity(t, c.teacher.token, c, c.week.Id, pageRequest("Authored"))

	// A student with a picture goes for good, with the picture.
	learner := it.createAccount(t, "student")
	it.uploadAvatar(t, http.StatusCreated, userPath(learner.ID)+"/avatar", c.admin.token, "me.png", testPNGBytes(t, 1, 2, 3))
	it.expect(t, http.StatusNoContent, it.deleteCall(userPath(learner.ID), c.admin.token))
	if it.storedFiles(t) != 1 {
		t.Fatal("deleting the account removed its picture before the purge")
	}
	purged := decode[generated.TrashPurgeResult](t, it.purge(t, http.StatusOK, c.admin.token, generated.TrashEntityUser, learner.ID))
	if purged.DeletedFiles != 1 || it.storedFiles(t) != 0 || it.rowExists(t, "users", learner.ID) {
		t.Errorf("purge = %+v, files %d", purged, it.storedFiles(t))
	}

	// The author of an activity stays until that is gone.
	it.expect(t, http.StatusNoContent, it.deleteCall(userPath(c.teacher.ID), c.admin.token))
	item := itemsByID(it.trashList(t, c.admin.token, url.Values{"type": {"user"}, "q": {c.teacher.Username}}))[c.teacher.ID]
	if item.CanPurge || item.PurgeBlocker == nil || *item.PurgeBlocker != generated.TrashPurgeEntityInUse {
		t.Errorf("author item = %+v", item)
	}
	wantCode(t, it.purge(t, http.StatusConflict, c.admin.token, generated.TrashEntityUser, c.teacher.ID), trash.CodeEntityInUse)
	if !it.rowExists(t, "users", c.teacher.ID) {
		t.Error("the blocked purge removed the account")
	}

	// A category that still holds a (deleted) course stays too.
	shelf := it.category(t, c.admin.token, nil, 0)
	inside := it.course(t, c.admin.token, newCourseRequest(shelf.Id))
	it.expect(t, http.StatusNoContent, it.deleteCall(coursePath(inside.Id), c.admin.token))
	it.expect(t, http.StatusNoContent, it.deleteCall(categoryPath(shelf.Id), c.admin.token))
	wantCode(t, it.purge(t, http.StatusConflict, c.admin.token, generated.TrashEntityCategory, shelf.Id), trash.CodeEntityInUse)
	it.purge(t, http.StatusOK, c.admin.token, generated.TrashEntityCourse, inside.Id)
	it.purge(t, http.StatusOK, c.admin.token, generated.TrashEntityCategory, shelf.Id)
}

func TestIntegrationTrashFilesSurviveOrphanCleanup(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	cleaner := worker.NewOrphanCleaner(it.files, it.files, it.reporters, 0, nil)
	sweep := func() worker.OrphanCleanupResult {
		t.Helper()
		result, err := cleaner.Run(t.Context())
		if err != nil {
			t.Fatalf("orphan cleanup: %v", err)
		}
		return result
	}

	content := pdfBytes(2048)
	file := it.fileActivity(t, c.teacher.token, c.course.Id, c.week.Id, content)
	learner := it.createAccount(t, "student")
	it.uploadAvatar(t, http.StatusCreated, userPath(learner.ID)+"/avatar", c.admin.token, "me.png", testPNGBytes(t, 4, 5, 6))
	it.expect(t, http.StatusNoContent, it.deleteCall(activityPath(file.Id), c.teacher.token))
	it.expect(t, http.StatusNoContent, it.deleteCall(userPath(learner.ID), c.admin.token))

	// What is in the recycle bin is still referenced.
	if result := sweep(); result.DeletedCount != 0 || it.storedFiles(t) != 2 {
		t.Fatalf("cleanup deleted %d files of the recycle bin (%d left)", result.DeletedCount, it.storedFiles(t))
	}
	it.restore(t, http.StatusNoContent, c.admin.token, generated.TrashEntityActivity, file.Id)
	detail := decode[generated.ActivityDetail](t, it.expect(t, http.StatusOK,
		call{method: http.MethodGet, path: activityPath(file.Id), token: c.student.token}))
	if detail.DownloadUrl == nil {
		t.Fatal("the restored file has no download")
	}
	if download := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: *detail.DownloadUrl}); !bytes.Equal(download.body, content) {
		t.Error("the restored file changed")
	}

	// After a purge nothing is left for the cleanup either.
	it.purge(t, http.StatusOK, c.admin.token, generated.TrashEntityUser, learner.ID)
	if result := sweep(); result.DeletedCount != 0 || it.storedFiles(t) != 1 {
		t.Errorf("after the purge: cleanup deleted %d, %d files left", result.DeletedCount, it.storedFiles(t))
	}

	// The cleanup an administrator starts runs in the background.
	job := decode[generated.BackgroundJob](t, it.expect(t, http.StatusAccepted,
		call{method: http.MethodPost, path: "/api/v1/admin/storage/cleanup", token: c.admin.token}))
	if job.JobType != worker.JobTypeStorageOrphanCleanup {
		t.Errorf("job = %+v", job)
	}
	waitBackgroundJob(t, it, c.admin.token, job.Id, generated.BackgroundJobStatusCompleted)
	if it.storedFiles(t) != 1 {
		t.Errorf("the manual cleanup deleted a referenced file: %d left", it.storedFiles(t))
	}
}

// Emptying and the retention share one test: both purge what was deleted
// longer ago than olderThanDays.
func TestIntegrationTrashEmptyAndRetention(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	t.Cleanup(func() {
		// t.Context is already cancelled during cleanup.
		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()
		if _, err := it.pool.Exec(ctx, "UPDATE trash_settings SET trash_retention_days = 0"); err != nil {
			t.Errorf("reset retention: %v", err)
		}
	})

	// An activity in a section: the activity goes first, or it would go with
	// the section and not be counted. A course in a category: the course goes
	// first, or the category could not go.
	week := it.section(t, c.admin.token, c.course.Id, "Week 2")
	lesson := it.newActivity(t, c.teacher.token, c, week.Id, pageRequest("Lesson"))
	it.expect(t, http.StatusNoContent, it.deleteCall(activityPath(lesson.Id), c.teacher.token))
	it.expect(t, http.StatusNoContent, it.deleteCall(coursePath(c.course.Id, "sections", week.Id.String()), c.teacher.token))
	shelf := it.category(t, c.admin.token, nil, 0)
	inside := it.course(t, c.admin.token, newCourseRequest(shelf.Id))
	it.expect(t, http.StatusNoContent, it.deleteCall(coursePath(inside.Id), c.admin.token))
	it.expect(t, http.StatusNoContent, it.deleteCall(categoryPath(shelf.Id), c.admin.token))
	learner := it.createAccount(t, "student")
	it.expect(t, http.StatusNoContent, it.deleteCall(userPath(learner.ID), c.admin.token))
	// The teacher authors activities of the live course.
	it.newActivity(t, c.teacher.token, c, c.week.Id, pageRequest("Authored"))
	it.expect(t, http.StatusNoContent, it.deleteCall(userPath(c.teacher.ID), c.admin.token))
	// Deleted just now, so not old enough.
	recent := it.newActivity(t, c.admin.token, c, c.week.Id, pageRequest("Recent"))
	it.expect(t, http.StatusNoContent, it.deleteCall(activityPath(recent.Id), c.admin.token))

	it.backdateDeletion(t, "activities", lesson.Id)
	it.backdateDeletion(t, "course_sections", week.Id)
	it.backdateDeletion(t, "courses", inside.Id)
	it.backdateDeletion(t, "categories", shelf.Id)
	it.backdateDeletion(t, "users", learner.ID, c.teacher.ID)

	older := olderThanDays
	result := decode[generated.EmptyTrashResult](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: trashPath("empty"), token: c.admin.token,
		body: generated.EmptyTrashRequest{OlderThanDays: &older},
	}))
	if result.PurgedCount != 5 || result.SkippedCount != 1 || len(result.Errors) != 1 {
		t.Fatalf("empty = %+v", result)
	}
	if failure := result.Errors[0]; failure.Id != c.teacher.ID || failure.Code != trash.CodeEntityInUse ||
		failure.EntityType != generated.TrashEntityUser {
		t.Errorf("failure = %+v", failure)
	}
	for table, id := range map[string]uuid.UUID{
		"activities": lesson.Id, "course_sections": week.Id, "courses": inside.Id, "categories": shelf.Id, "users": learner.ID,
	} {
		if it.rowExists(t, table, id) {
			t.Errorf("%s %s was not purged", table, id)
		}
	}
	if !it.rowExists(t, "activities", recent.Id) || !it.rowExists(t, "users", c.teacher.ID) {
		t.Error("emptying purged a recent or blocked item")
	}

	// Retention: off (the default, set here in case a run before left it on),
	// then everything older than it.
	it.expect(t, http.StatusOK, call{method: http.MethodPut, path: trashPath("settings"), token: c.admin.token,
		body: generated.UpdateTrashSettingsRequest{RetentionDays: 0}})
	settings := decode[generated.TrashSettings](t, it.expect(t, http.StatusOK,
		call{method: http.MethodGet, path: trashPath("settings"), token: c.admin.token}))
	if settings.RetentionDays != 0 {
		t.Fatalf("retention = %d, want 0 (off)", settings.RetentionDays)
	}
	stale := it.newActivity(t, c.admin.token, c, c.week.Id, pageRequest("Stale"))
	it.expect(t, http.StatusNoContent, it.deleteCall(activityPath(stale.Id), c.admin.token))
	it.backdateDeletion(t, "activities", stale.Id)
	if off, err := it.trash.AutoPurge(t.Context()); err != nil || off.Purged != 0 || !it.rowExists(t, "activities", stale.Id) {
		t.Fatalf("retention off purged %+v (%v)", off, err)
	}

	it.expect(t, http.StatusBadRequest, call{method: http.MethodPut, path: trashPath("settings"), token: c.admin.token,
		body: generated.UpdateTrashSettingsRequest{RetentionDays: trash.MaxRetentionDays + 1}})
	settings = decode[generated.TrashSettings](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: trashPath("settings"), token: c.admin.token,
		body: generated.UpdateTrashSettingsRequest{RetentionDays: olderThanDays},
	}))
	if settings.RetentionDays != olderThanDays || settings.UpdatedAt == nil {
		t.Errorf("saved settings = %+v", settings)
	}
	applied, err := it.trash.AutoPurge(t.Context())
	if err != nil {
		t.Fatalf("AutoPurge: %v", err)
	}
	if applied.Purged != 1 || it.rowExists(t, "activities", stale.Id) || !it.rowExists(t, "activities", recent.Id) {
		t.Errorf("retention of %d days: %+v", olderThanDays, applied)
	}
}

func TestIntegrationTrashNeedsSystemManage(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	page := it.newActivity(t, c.teacher.token, c, c.week.Id, pageRequest("Mine"))
	it.expect(t, http.StatusNoContent, it.deleteCall(activityPath(page.Id), c.teacher.token))

	calls := []call{
		{method: http.MethodGet, path: trashPath()},
		{method: http.MethodGet, path: trashPath("settings")},
		{method: http.MethodPut, path: trashPath("settings"), body: generated.UpdateTrashSettingsRequest{RetentionDays: 30}},
		{method: http.MethodPost, path: trashPath("empty"), body: generated.EmptyTrashRequest{}},
		{method: http.MethodPost, path: trashItemPath(generated.TrashEntityActivity, page.Id, "restore")},
		{method: http.MethodDelete, path: trashItemPath(generated.TrashEntityActivity, page.Id)},
		{method: http.MethodPost, path: "/api/v1/admin/storage/cleanup"},
	}
	for _, who := range []member{c.teacher, c.student} {
		for _, request := range calls {
			request.token = who.token
			it.expect(t, http.StatusForbidden, request)
		}
	}
	if !it.rowExists(t, "activities", page.Id) {
		t.Error("a refused request purged the activity")
	}
	if n := it.countRows(t, "SELECT COUNT(*) FROM activities WHERE id = $1 AND deleted_at IS NOT NULL", page.Id); n != 1 {
		t.Error("a refused request restored the activity")
	}
}

// The gradebook drops the column of a deleted assignment or quiz; restoring
// the activity announces its grades again.
func TestIntegrationTrashRestoreBringsGradesBack(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)
	gradeEntries := func(sourceID uuid.UUID) int {
		return it.countRows(t, `SELECT COUNT(*) FROM grade_entries AS e
			JOIN grade_items AS i ON i.id = e.grade_item_id
			WHERE i.source_id = $1 AND e.user_id = $2`, sourceID, c.student.ID)
	}

	essay := it.newAssignment(t, c, generated.CreateAssignmentRequest{Title: "Essay"})
	submitted := decode[generated.Submission](t, it.handIn(t, http.StatusOK, c.student.token, essay.Id,
		handIn{text: "My essay", filename: "essay.txt", content: []byte("Bab 1")}))
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: assignmentPath(essay.Id, "submissions", submitted.Id.String(), "grade"),
		token: c.teacher.token, body: gradeBody(80, nil, &submitted.SubmittedAt),
	})
	exam := it.newQuiz(t, c, generated.CreateQuizRequest{Title: "Exam"})
	question := it.newQuestion(t, c.teacher.token, c.course.Id, trueFalse("True?", true))
	it.setQuestions(t, c.teacher.token, exam.Id, http.StatusOK, entry{id: question.Id})
	attempt := decode[generated.Attempt](t, it.startAttempt(t, c.student.token, exam.Id, http.StatusCreated))
	it.submitAttempt(t, c.student.token, attempt.Id)
	eventually(t, "both grades", func() bool { return gradeEntries(essay.Id) == 1 && gradeEntries(exam.Id) == 1 })

	for _, id := range []uuid.UUID{essay.Id, exam.Id} {
		it.expect(t, http.StatusNoContent, it.deleteCall(activityPath(id), c.teacher.token))
	}
	eventually(t, "the gradebook to drop both columns", func() bool {
		return gradeEntries(essay.Id) == 0 && gradeEntries(exam.Id) == 0
	})
	for _, id := range []uuid.UUID{essay.Id, exam.Id} {
		it.restore(t, http.StatusNoContent, c.admin.token, generated.TrashEntityActivity, id)
	}
	eventually(t, "the grades to come back", func() bool {
		return gradeEntries(essay.Id) == 1 && gradeEntries(exam.Id) == 1
	})
}
