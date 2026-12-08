package api

// Integration tests of the activity module and the signed downloads, on the
// harness of iam_integration_test.go. Rows are removed again by cleanups, and
// files live in a temporary directory of the test.

import (
	"bytes"
	"context"
	"errors"
	"io"
	"io/fs"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

type classroom struct {
	admin, teacher, student, outsider member

	category generated.Category
	course   generated.CourseDetail
	week     generated.Section
}

// newClassroom creates a course with one section, a teacher and a student who
// hold their roles through enrolments only, and an outsider who holds the
// student role system wide but is not enrolled.
func newClassroom(t *testing.T, it *integration) classroom {
	t.Helper()
	c := classroom{
		admin: it.member(t, "system_admin"), teacher: it.member(t, ""),
		student: it.member(t, ""), outsider: it.member(t, "student"),
	}
	// Activities keep their creator from being deleted, so they go first.
	for _, m := range []member{c.admin, c.teacher, c.student, c.outsider} {
		it.cleanupExec(t, m.ID, "DELETE FROM activities WHERE created_by = $1")
	}
	c.category = it.category(t, c.admin.token, nil, 0)
	c.course = it.course(t, c.admin.token, newCourseRequest(c.category.Id))
	for _, participant := range []struct {
		id   uuid.UUID
		role generated.CourseRole
	}{{c.teacher.ID, generated.CourseRoleTeacher}, {c.student.ID, generated.CourseRoleStudent}} {
		it.expect(t, http.StatusCreated, call{
			method: http.MethodPost, path: coursePath(c.course.Id, "enrollments"), token: c.admin.token,
			body: generated.CreateEnrollmentRequest{UserId: participant.id, RoleSlug: &participant.role},
		})
	}
	c.week = it.section(t, c.admin.token, c.course.Id, "Week 1")
	return c
}

func (it *integration) section(t *testing.T, token string, courseID uuid.UUID, title string) generated.Section {
	t.Helper()
	return decode[generated.Section](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: coursePath(courseID, "sections"), token: token,
		body: generated.CreateSectionRequest{Title: title},
	}))
}

func activityPath(id uuid.UUID) string { return "/api/v1/activities/" + id.String() }

func sectionActivities(courseID, sectionID uuid.UUID, rest ...string) string {
	return coursePath(courseID, append([]string{"sections", sectionID.String(), "activities"}, rest...)...)
}

// upload posts a multipart form; it.send only speaks JSON.
func (it *integration) upload(t *testing.T, token, path, filename string, content []byte, fields map[string]string) reply {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	var errs []error
	for name, value := range fields {
		errs = append(errs, writer.WriteField(name, value))
	}
	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("form: %v", err)
	}
	_, err = part.Write(content)
	if err = errors.Join(append(errs, err, writer.Close())...); err != nil {
		t.Fatalf("form: %v", err)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, it.server.URL+path, &body)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := it.server.Client().Do(req)
	if err != nil {
		t.Fatalf("upload: %v", err)
	}
	raw, err := io.ReadAll(res.Body)
	if err = errors.Join(err, res.Body.Close()); err != nil {
		t.Fatalf("upload: %v", err)
	}
	return reply{status: res.StatusCode, header: res.Header, body: raw}
}

// storedFiles counts the objects in the upload directory, without dot files.
func (it *integration) storedFiles(t *testing.T) int {
	t.Helper()
	count := 0
	err := filepath.WalkDir(it.uploads, func(_ string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && !strings.HasPrefix(entry.Name(), ".") {
			count++
		}
		return err
	})
	if err != nil {
		t.Fatalf("walk uploads: %v", err)
	}
	return count
}

func (it *integration) listActivities(t *testing.T, token string, courseID uuid.UUID) []uuid.UUID {
	t.Helper()
	list := decode[generated.ActivityList](t, it.expect(t, http.StatusOK,
		call{method: http.MethodGet, path: coursePath(courseID, "activities"), token: token}))
	found := make([]uuid.UUID, len(list.Items))
	for i, item := range list.Items {
		found[i] = item.Id
	}
	return found
}

func (it *integration) newActivity(t *testing.T, token string, c classroom, sectionID uuid.UUID, request generated.CreateActivityRequest) generated.ActivityDetail {
	t.Helper()
	return decode[generated.ActivityDetail](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: sectionActivities(c.course.Id, sectionID), token: token, body: request,
	}))
}

func pageRequest(title string) generated.CreateActivityRequest {
	body := "# " + title
	return generated.CreateActivityRequest{Kind: generated.CreateActivityKindPage, Title: title, Body: &body}
}

func TestIntegrationActivities(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	events := it.events(activity.EventActivityCreated, activity.EventActivityUpdated, activity.EventActivityDeleted)

	// Upload a file and download it through the signed URL.
	content := append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte{0, 1, 2, 255}, 600_000)...) // above the JSON body limit
	const filename = "Silabus – Bab 1.pdf"
	uploadPath := sectionActivities(c.course.Id, c.week.Id, "file")
	result := it.upload(t, c.teacher.token, uploadPath, filename, content, map[string]string{"title": "Syllabus"})
	if result.status != http.StatusCreated {
		t.Fatalf("upload = %d %s", result.status, result.body)
	}
	file := decode[generated.ActivityDetail](t, result)
	if file.Id.Version() != 7 || file.Kind != generated.ActivityKindResource || file.Position != 0 || !file.IsVisible ||
		file.Resource == nil || file.Resource.ResourceType != generated.ResourceTypeFile ||
		*file.Resource.FileName != filename || *file.Resource.MimeType != "application/pdf" ||
		*file.Resource.FileSize != int64(len(content)) {
		t.Fatalf("file = %+v, resource = %+v", file, file.Resource)
	}
	if bytes.Contains(result.body, []byte("storage_key")) {
		t.Error("the response exposes the storage key")
	}
	if event := nextEvent(t, events); event.EventName() != activity.EventActivityCreated {
		t.Errorf("event = %s", event.EventName())
	}
	if it.storedFiles(t) != 1 {
		t.Errorf("stored files = %d", it.storedFiles(t))
	}

	detail := decode[generated.ActivityDetail](t, it.expect(t, http.StatusOK,
		call{method: http.MethodGet, path: activityPath(file.Id), token: c.student.token}))
	if detail.DownloadUrl == nil || detail.DownloadExpiresAt == nil || !strings.HasPrefix(*detail.DownloadUrl, storage.DownloadPath+"?") {
		t.Fatalf("download url = %v", detail.DownloadUrl)
	}

	download := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: *detail.DownloadUrl})
	if !bytes.Equal(download.body, content) {
		t.Errorf("downloaded %d bytes, want %d", len(download.body), len(content))
	}
	kind, params, err := mime.ParseMediaType(download.header.Get("Content-Disposition"))
	if err != nil || kind != "attachment" || params["filename"] != filename {
		t.Errorf("Content-Disposition = %q (%v)", download.header.Get("Content-Disposition"), err)
	}
	for header, want := range map[string]string{
		"Content-Type": "application/pdf", "X-Content-Type-Options": "nosniff",
		"Cache-Control": "private, no-store", "Content-Security-Policy": "default-src 'none'; sandbox",
	} {
		if got := download.header.Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}

	t.Run("tampered download", func(t *testing.T) {
		signed, err := url.Parse(*detail.DownloadUrl)
		if err != nil {
			t.Fatal(err)
		}
		for name, change := range map[string]func(url.Values){
			"filename": func(q url.Values) { q.Set("filename", "other.pdf") },
			"key":      func(q url.Values) { q.Set("key", "../../etc/passwd") },
			"expires":  func(q url.Values) { q.Set("expires", "4000000000") },
			"expired":  func(q url.Values) { q.Set("expires", "1") },
		} {
			query := signed.Query()
			change(query)
			got, err := it.send(t.Context(), call{method: http.MethodGet, path: signed.Path + "?" + query.Encode()})
			if err != nil || got.status != http.StatusForbidden {
				t.Errorf("%s = %d, %v", name, got.status, err)
			}
		}
		it.expect(t, http.StatusBadRequest, call{method: http.MethodGet, path: storage.DownloadPath + "?key=a"})
	})

	t.Run("refused uploads store nothing", func(t *testing.T) {
		title := map[string]string{"title": "T"}
		for name, tt := range map[string]struct {
			token, path string
			content     []byte
			fields      map[string]string
			want        int
		}{
			"anonymous": {"", uploadPath, []byte("x"), title, http.StatusUnauthorized},
			"student":   {c.student.token, uploadPath, []byte("x"), title, http.StatusForbidden},
			"no title":  {c.teacher.token, uploadPath, []byte("x"), nil, http.StatusBadRequest},
			"empty":     {c.teacher.token, uploadPath, nil, title, http.StatusBadRequest},
			"too large": {c.teacher.token, uploadPath, make([]byte, activity.MaxFileSize+1), title, http.StatusBadRequest},
			"over the body limit": {
				c.teacher.token, uploadPath, make([]byte, maxUploadBytes+1), title, http.StatusBadRequest,
			},
			"unknown section": {c.teacher.token, sectionActivities(c.course.Id, uuid.New(), "file"), []byte("x"), title, http.StatusNotFound},
		} {
			if got := it.upload(t, tt.token, tt.path, "a.txt", tt.content, tt.fields); got.status != tt.want {
				t.Errorf("%s = %d %s, want %d", name, got.status, got.body, tt.want)
			}
		}
		if it.storedFiles(t) != 1 {
			t.Errorf("stored files = %d, want only the first upload", it.storedFiles(t))
		}
		assertNoEvent(t, events)
	})

	// Pages and links.
	page := it.newActivity(t, c.teacher.token, c, c.week.Id, pageRequest("Welcome"))
	linkURL := "https://example.com/reading"
	link := it.newActivity(t, c.teacher.token, c, c.week.Id, generated.CreateActivityRequest{
		Kind: generated.CreateActivityKindResource, Title: "Reading", ExternalUrl: &linkURL,
	})
	if page.Page == nil || page.Page.ContentFormat != generated.ContentFormatMarkdown || page.Position != 1 ||
		link.Resource == nil || *link.Resource.ExternalUrl != linkURL || link.Position != 2 || link.DownloadUrl != nil {
		t.Errorf("page = %+v, link = %+v", page, link)
	}
	nextEvent(t, events)
	nextEvent(t, events)

	// Reordering.
	order := []uuid.UUID{page.Id, link.Id, file.Id}
	reorder := call{
		method: http.MethodPut, path: sectionActivities(c.course.Id, c.week.Id, "reorder"), token: c.teacher.token,
		body: generated.ReorderActivitiesRequest{ActivityIds: order},
	}
	reordered := decode[generated.ActivityList](t, it.expect(t, http.StatusOK, reorder))
	if len(reordered.Items) != 3 || reordered.Items[0].Id != page.Id || reordered.Items[2].Position != 2 ||
		reordered.Items[2].Resource == nil {
		t.Errorf("reordered = %+v", reordered.Items)
	}
	for range 3 {
		if event := nextEvent(t, events); event.EventName() != activity.EventActivityUpdated {
			t.Errorf("event = %s", event.EventName())
		}
	}
	reorder.token = c.student.token
	it.expect(t, http.StatusForbidden, reorder)
	reorder.token, reorder.body = c.teacher.token, generated.ReorderActivitiesRequest{ActivityIds: order[:2]}
	it.expect(t, http.StatusBadRequest, reorder)
	if got := it.listActivities(t, c.student.token, c.course.Id); !slices.Equal(got, order) {
		t.Errorf("student list = %v, want %v", got, order)
	}

	// Visibility.
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: activityPath(link.Id), token: c.teacher.token,
		body: map[string]any{"is_visible": false},
	})
	nextEvent(t, events)
	secret := it.section(t, c.admin.token, c.course.Id, "Later")
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: coursePath(c.course.Id, "sections", secret.Id.String()), token: c.admin.token,
		body: map[string]any{"is_visible": false},
	})
	early := it.newActivity(t, c.teacher.token, c, secret.Id, pageRequest("Not yet"))
	nextEvent(t, events)

	if got, want := it.listActivities(t, c.teacher.token, c.course.Id), append(slices.Clone(order), early.Id); !slices.Equal(got, want) {
		t.Errorf("teacher list = %v, want %v", got, want)
	}
	if got, want := it.listActivities(t, c.student.token, c.course.Id), []uuid.UUID{page.Id, file.Id}; !slices.Equal(got, want) {
		t.Errorf("student list = %v, want %v", got, want)
	}
	for _, hidden := range []uuid.UUID{link.Id, early.Id} {
		it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: activityPath(hidden), token: c.student.token})
		it.expect(t, http.StatusOK, call{method: http.MethodGet, path: activityPath(hidden), token: c.teacher.token})
	}
	for name, tt := range map[string]struct {
		token string
		want  int
	}{"anonymous": {"", http.StatusUnauthorized}, "not enrolled": {c.outsider.token, http.StatusForbidden}} {
		for _, path := range []string{coursePath(c.course.Id, "activities"), activityPath(file.Id)} {
			got := it.expect(t, tt.want, call{method: http.MethodGet, path: path, token: tt.token})
			if bytes.Contains(got.body, []byte("download_url")) {
				t.Errorf("%s got a download URL", name)
			}
		}
	}

	// Updates and deletion.
	newURL, script := "https://example.com/new", "javascript:alert(1)"
	updated := decode[generated.ActivityDetail](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: activityPath(link.Id), token: c.teacher.token,
		body: generated.UpdateActivityRequest{ExternalUrl: &newURL},
	}))
	if *updated.Resource.ExternalUrl != newURL || updated.IsVisible {
		t.Errorf("updated = %+v", updated)
	}
	nextEvent(t, events)
	for _, tt := range []struct {
		id   uuid.UUID
		body generated.UpdateActivityRequest
	}{{link.Id, generated.UpdateActivityRequest{ExternalUrl: &script}}, {file.Id, generated.UpdateActivityRequest{Body: &newURL}}} {
		it.expect(t, http.StatusBadRequest, call{method: http.MethodPatch, path: activityPath(tt.id), token: c.teacher.token, body: tt.body})
	}

	remove := call{method: http.MethodDelete, path: activityPath(page.Id), token: c.student.token}
	it.expect(t, http.StatusForbidden, remove)
	remove.token = c.teacher.token
	it.expect(t, http.StatusNoContent, remove)
	if event := nextEvent(t, events); event.EventName() != activity.EventActivityDeleted {
		t.Errorf("event = %s", event.EventName())
	}
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: activityPath(page.Id), token: c.teacher.token})
	it.expect(t, http.StatusNotFound, remove)
	left := decode[generated.ActivityList](t, it.expect(t, http.StatusOK,
		call{method: http.MethodGet, path: coursePath(c.course.Id, "activities"), token: c.teacher.token}))
	if len(left.Items) != 3 || left.Items[0].Id != link.Id || left.Items[0].Position != 0 || left.Items[1].Position != 1 {
		t.Errorf("after delete = %+v", left.Items)
	}

	// A deleted course takes its activities out of reach, for everyone.
	it.expect(t, http.StatusNoContent, call{method: http.MethodDelete, path: coursePath(c.course.Id), token: c.admin.token})
	for _, path := range []string{coursePath(c.course.Id, "activities"), activityPath(file.Id)} {
		it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: path, token: c.admin.token})
	}
}

func TestIntegrationActivityContextRBAC(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	first := it.newActivity(t, c.teacher.token, c, c.week.Id, pageRequest("First"))
	second := it.newActivity(t, c.teacher.token, c, c.week.Id, pageRequest("Second"))

	can := func(userID uuid.UUID, capability string, id uuid.UUID) bool {
		t.Helper()
		allowed, err := it.checker.Can(t.Context(), userID, capability, rbac.ContextActivity, &id)
		if err != nil {
			t.Fatalf("Can: %v", err)
		}
		return allowed
	}
	get := func(want int, token string, id uuid.UUID) {
		t.Helper()
		it.expect(t, want, call{method: http.MethodGet, path: activityPath(id), token: token})
	}
	rename := func(want int, token string, id uuid.UUID) {
		t.Helper()
		it.expect(t, want, call{method: http.MethodPatch, path: activityPath(id), token: token, body: map[string]any{"title": "Renamed"}})
	}

	// Course and system roles reach the activities below them.
	if !can(c.teacher.ID, activity.CapActivityManage, first.Id) || !can(c.admin.ID, activity.CapActivityManage, first.Id) ||
		!can(c.student.ID, activity.CapActivityRead, first.Id) || can(c.student.ID, activity.CapActivityManage, first.Id) {
		t.Error("course and system roles are not inherited by the activity")
	}
	if can(c.teacher.ID, activity.CapActivityManage, uuid.New()) {
		t.Error("a course role reaches an unknown activity")
	}

	// A category role reaches them too.
	categoryTeacher := it.member(t, "")
	get(http.StatusForbidden, categoryTeacher.token, first.Id)
	it.assign(t, c.admin.token, categoryTeacher.ID, "teacher", generated.ContextTypeCategory, c.category.Id)
	rename(http.StatusOK, categoryTeacher.token, first.Id)

	// A role on one activity applies to that activity alone.
	guest := it.member(t, "")
	get(http.StatusForbidden, guest.token, first.Id)
	assignment := it.assign(t, c.admin.token, guest.ID, "student", generated.ContextTypeActivity, first.Id)
	get(http.StatusOK, guest.token, first.Id)
	get(http.StatusForbidden, guest.token, second.Id)
	rename(http.StatusForbidden, guest.token, first.Id)
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: coursePath(c.course.Id, "activities"), token: guest.token})

	it.assign(t, c.admin.token, guest.ID, "teacher", generated.ContextTypeActivity, second.Id)
	rename(http.StatusOK, guest.token, second.Id)
	rename(http.StatusForbidden, guest.token, first.Id)
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodPost, path: sectionActivities(c.course.Id, c.week.Id), token: guest.token, body: pageRequest("No"),
	})

	it.expect(t, http.StatusNoContent, call{
		method: http.MethodDelete, path: userPath(guest.ID) + "/roles/" + assignment.Id.String(), token: c.admin.token,
	})
	get(http.StatusForbidden, guest.token, first.Id)
}

// Concurrent additions to a section must not share a position.
func TestIntegrationActivityPositions(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)

	const n = 8
	var wg sync.WaitGroup
	for range n {
		wg.Go(func() {
			result, err := it.send(context.WithoutCancel(t.Context()), call{
				method: http.MethodPost, path: sectionActivities(c.course.Id, c.week.Id), token: c.teacher.token,
				body: pageRequest("Concurrent"),
			})
			if err != nil || result.status != http.StatusCreated {
				t.Errorf("create = %d, %v", result.status, err)
			}
		})
	}
	wg.Wait()

	list := decode[generated.ActivityList](t, it.expect(t, http.StatusOK,
		call{method: http.MethodGet, path: coursePath(c.course.Id, "activities"), token: c.teacher.token}))
	positions := make([]int, len(list.Items))
	for i, item := range list.Items {
		positions[i] = item.Position
	}
	if want := []int{0, 1, 2, 3, 4, 5, 6, 7}; !slices.Equal(positions, want) {
		t.Errorf("positions = %v, want %v", positions, want)
	}
}
