package api

// Integration tests of certificates (modules/certificate): the template and its
// background, automatic and manual issuing, download, and public verification,
// on the harness of iam_integration_test.go. Certificates go with their course.

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/oapi-codegen/nullable"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/certificate"
	"github.com/librian1601/elgo-lms/backend/internal/modules/completion"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
)

func certificateTemplatePath(courseID uuid.UUID, rest ...string) string {
	return coursePath(courseID, append([]string{"certificate", "template"}, rest...)...)
}

func certificatePath(id uuid.UUID, action string) string {
	return "/api/v1/certificates/" + id.String() + "/" + action
}

func verifyCertificatePath(code string) string {
	return "/api/v1/certificates/verify/" + url.PathEscape(code)
}

func (it *integration) certificateTemplate(t *testing.T, token string, courseID uuid.UUID) generated.CertificateTemplate {
	t.Helper()
	return decode[generated.CertificateTemplate](t, it.expect(t, http.StatusOK,
		call{method: http.MethodGet, path: certificateTemplatePath(courseID), token: token}))
}

func templateInput(template generated.CertificateTemplate) generated.CertificateTemplateInput {
	return generated.CertificateTemplateInput{
		Title: template.Title, IsEnabled: true, AutoIssueOnCompletion: template.AutoIssueOnCompletion,
		Orientation: template.Orientation, CodePrefix: template.CodePrefix, Elements: template.Elements,
		TranscriptConfig: template.TranscriptConfig,
	}
}

// enableCertificates stores the default template, switched on.
func (it *integration) enableCertificates(t *testing.T, token string, courseID uuid.UUID, autoIssue bool) {
	t.Helper()
	input := templateInput(it.certificateTemplate(t, token, courseID))
	input.AutoIssueOnCompletion = autoIssue
	it.expect(t, http.StatusOK, call{method: http.MethodPut, path: certificateTemplatePath(courseID), token: token, body: input})
}

func (it *integration) issueCertificates(t *testing.T, status int, token string, courseID uuid.UUID, userIDs ...uuid.UUID) reply {
	t.Helper()
	return it.expect(t, status, call{method: http.MethodPost, path: coursePath(courseID, "certificates", "issue"), token: token,
		body: generated.IssueCertificatesRequest{UserIds: &userIDs}})
}

func (it *integration) myCertificates(t *testing.T, token string) []generated.Certificate {
	t.Helper()
	return decode[generated.CertificateList](t, it.expect(t, http.StatusOK,
		call{method: http.MethodGet, path: "/api/v1/certificates/me", token: token})).Items
}

func (it *integration) student(t *testing.T, c classroom) member {
	t.Helper()
	student := it.member(t, "")
	role := generated.CourseRoleStudent
	it.expect(t, http.StatusCreated, call{method: http.MethodPost, path: coursePath(c.course.Id, "enrollments"), token: c.admin.token,
		body: generated.CreateEnrollmentRequest{UserId: student.ID, RoleSlug: &role}})
	return student
}

func (it *integration) certificatePage(t *testing.T, c classroom, title string, rule generated.SetActivityCompletionRuleRequest) uuid.UUID {
	t.Helper()
	page := decode[generated.ActivityDetail](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: sectionActivities(c.course.Id, c.week.Id), token: c.teacher.token,
		body: generated.CreateActivityRequest{Kind: generated.CreateActivityKindPage, Title: title, Body: refOf("<p>Materi</p>")},
	}))
	it.completionRule(t, c, page.Id, rule)
	return page.Id
}

func (it *integration) completionRule(t *testing.T, c classroom, activityID uuid.UUID, rule generated.SetActivityCompletionRuleRequest) {
	t.Helper()
	it.expect(t, http.StatusOK, call{method: http.MethodPut, path: completionRulePath(activityID), token: c.teacher.token, body: rule})
}

func (it *integration) trackCompletion(t *testing.T, c classroom) {
	t.Helper()
	it.expect(t, http.StatusOK, call{method: http.MethodPatch, path: coursePath(c.course.Id), token: c.teacher.token,
		body: generated.UpdateCourseRequest{CompletionEnabled: refOf(true)}})
}

func assertPDFReply(t *testing.T, result reply, filename string) {
	t.Helper()
	if !bytes.HasPrefix(result.body, []byte("%PDF-")) {
		t.Errorf("body starts with %q, want a PDF", result.body[:min(len(result.body), 16)])
	}
	for name, want := range map[string]string{
		"Content-Type": "application/pdf", "X-Content-Type-Options": "nosniff", "Cache-Control": "private, no-store",
	} {
		if got := result.header.Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	disposition := result.header.Get("Content-Disposition")
	if !strings.HasPrefix(disposition, "attachment") || !strings.Contains(disposition, filename) {
		t.Errorf("Content-Disposition = %q, want an attachment named %s", disposition, filename)
	}
}

func TestIntegrationCertificateTemplate(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	path := certificateTemplatePath(c.course.Id)

	initial := it.certificateTemplate(t, c.teacher.token, c.course.Id)
	if initial.IsConfigured || initial.IsEnabled || !initial.AutoIssueOnCompletion || initial.HasBackground ||
		initial.CodePrefix != "ELGO" || initial.Orientation != generated.CertificateLandscape {
		t.Errorf("default template = %+v", initial)
	}
	if len(initial.Elements) == 0 || len(initial.DefaultLayouts.Landscape) == 0 || len(initial.DefaultLayouts.Portrait) == 0 {
		t.Error("the default template has no elements")
	}

	input := templateInput(initial)
	input.Orientation, input.Elements, input.CodePrefix = generated.CertificatePortrait, initial.DefaultLayouts.Portrait, "perpus"
	input.Elements[0].Color = "#aa3311"
	saved := decode[generated.CertificateTemplate](t, it.expect(t, http.StatusOK,
		call{method: http.MethodPut, path: path, token: c.teacher.token, body: input}))
	if !saved.IsConfigured || !saved.IsEnabled || saved.UpdatedAt == nil || saved.CodePrefix != "PERPUS" ||
		saved.Orientation != generated.CertificatePortrait || saved.Elements[0].Color != "#AA3311" {
		t.Errorf("saved template = %+v", saved)
	}
	if again := it.certificateTemplate(t, c.teacher.token, c.course.Id); again.CodePrefix != "PERPUS" || len(again.Elements) != len(input.Elements) {
		t.Errorf("template read again = %+v", again)
	}

	invalid := templateInput(saved)
	invalid.Elements = append([]generated.CertificateElement{}, saved.Elements...)
	invalid.Elements[0].Key = "{{email}}"
	problem := decode[generated.ProblemDetail](t, it.expect(t, http.StatusBadRequest,
		call{method: http.MethodPut, path: path, token: c.teacher.token, body: invalid}))
	if problem.Details == nil || (*problem.Details)["elements[0].key"] == "" {
		t.Errorf("problem = %+v, want elements[0].key", problem)
	}

	preview := it.expect(t, http.StatusOK,
		call{method: http.MethodPost, path: path + "/preview-pdf", token: c.teacher.token, body: templateInput(saved)})
	assertPDFReply(t, preview, "sample-preview.pdf")

	for _, denied := range []member{c.student, c.outsider} {
		it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: path, token: denied.token})
		it.expect(t, http.StatusForbidden, call{method: http.MethodPut, path: path, token: denied.token, body: input})
		it.expect(t, http.StatusForbidden, call{method: http.MethodPost, path: path + "/preview-pdf", token: denied.token, body: input})
		it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: path + "/background", token: denied.token})
		it.expect(t, http.StatusForbidden, it.deleteCall(path+"/background", denied.token))
	}
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: certificateTemplatePath(uuid.New()), token: c.admin.token})
}

func TestIntegrationCertificateBackground(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	path := certificateTemplatePath(c.course.Id, "background")
	upload := func(t *testing.T, status int, token, filename string, raw []byte) reply {
		t.Helper()
		result := it.upload(t, token, path, filename, raw, nil)
		if result.status != status {
			t.Fatalf("upload of %s = %d %s, want %d", filename, result.status, result.body, status)
		}
		return result
	}

	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: path, token: c.teacher.token})
	first := decode[generated.CertificateTemplate](t, upload(t, http.StatusCreated, c.teacher.token, "a.png", testPNGBytes(t, 10, 20, 30)))
	if !first.HasBackground || first.IsEnabled || first.BackgroundVersion == nil || first.BackgroundWidth == nil || *first.BackgroundWidth != 16 {
		t.Errorf("template = %+v", first)
	}
	shown := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: path, token: c.teacher.token})
	for name, want := range map[string]string{
		"Content-Type": "image/png", "X-Content-Type-Options": "nosniff", "Cache-Control": "private, max-age=300",
	} {
		if got := shown.header.Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}

	// Refused files change nothing and leave nothing behind, whatever their name says.
	damaged := testPNGBytes(t, 1, 2, 3)
	refused := map[string][]byte{
		"drawing.svg":   []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`),
		"disguised.png": []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg"/>`),
		"damaged.png":   damaged[:len(damaged)/2],
		"picture.webp":  []byte("RIFF\x24\x00\x00\x00WEBPVP8 \x18\x00\x00\x000\x01\x00\x9d\x01\x2a\x01\x00\x01\x00"),
		"empty.png":     {},
		"huge.png":      append(testPNGBytes(t, 1, 2, 3), make([]byte, certificate.MaxBackgroundSize)...),
	}
	for name, raw := range refused {
		upload(t, http.StatusBadRequest, c.teacher.token, name, raw)
	}
	upload(t, http.StatusForbidden, c.student.token, "a.png", testPNGBytes(t, 10, 20, 30))
	if files := it.storedFiles(t); files != 1 {
		t.Fatalf("stored files = %d after refused uploads, want 1", files)
	}

	second := decode[generated.CertificateTemplate](t, upload(t, http.StatusCreated, c.teacher.token, "b.png", testPNGBytes(t, 90, 90, 90)))
	if second.BackgroundVersion == nil || *second.BackgroundVersion == *first.BackgroundVersion {
		t.Error("the background version did not change")
	}
	if files := it.storedFiles(t); files != 1 {
		t.Errorf("stored files = %d after replacing the background, want 1", files)
	}
	// The orphan cleaner must know the file, or it would delete it.
	keys, err := it.certificateKeys(t)
	if err != nil || len(keys) != 1 {
		t.Errorf("referenced keys = %v, %v", keys, err)
	}
	assertPDFReply(t, it.expect(t, http.StatusOK, call{method: http.MethodPost, path: certificateTemplatePath(c.course.Id, "preview-pdf"),
		token: c.teacher.token, body: templateInput(second)}), "sample-preview.pdf")

	for range 2 { // removing it twice is fine
		it.expect(t, http.StatusNoContent, it.deleteCall(path, c.teacher.token))
	}
	if files := it.storedFiles(t); files != 0 {
		t.Errorf("stored files = %d after removing the background, want 0", files)
	}

	// Purging the course takes the file along.
	upload(t, http.StatusCreated, c.teacher.token, "c.png", testPNGBytes(t, 5, 5, 5))
	it.expect(t, http.StatusNoContent, it.deleteCall(coursePath(c.course.Id), c.admin.token))
	if files := it.storedFiles(t); files != 1 {
		t.Fatalf("stored files = %d while the course is in the recycle bin, want 1", files)
	}
	it.purge(t, http.StatusOK, c.admin.token, generated.TrashEntityCourse, c.course.Id)
	if files := it.storedFiles(t); files != 0 {
		t.Errorf("stored files = %d after the purge, want 0", files)
	}
}

// certificateKeys returns the storage keys of this test's database rows that
// point into its own storage directory.
func (it *integration) certificateKeys(t *testing.T) ([]string, error) {
	t.Helper()
	all, err := certificate.NewRepository(it.pool).ReferencedStorageKeys(t.Context())
	if err != nil {
		return nil, err
	}
	var mine []string
	for _, key := range all {
		body, _, openErr := it.files.Open(t.Context(), key)
		if openErr != nil {
			continue // a file of a test running beside this one
		}
		if closeErr := body.Close(); closeErr != nil {
			return nil, closeErr
		}
		mine = append(mine, key)
	}
	return mine, nil
}

func TestIntegrationCertificateAutoIssue(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	it.trackCompletion(t, c)
	it.enableCertificates(t, c.teacher.token, c.course.Id, true)

	read := it.certificatePage(t, c, "Materi", generated.SetActivityCompletionRuleRequest{
		Mode: generated.CompletionRuleModeAuto, RequireView: refOf(true),
	})
	practice := it.certificatePage(t, c, "Latihan", generated.SetActivityCompletionRuleRequest{Mode: generated.CompletionRuleModeManual})
	task := it.newAssignment(t, c, generated.CreateAssignmentRequest{Title: "Tugas", MaxScore: refOf(40.0)})
	it.completionRule(t, c, task.Id, generated.SetActivityCompletionRuleRequest{
		Mode: generated.CompletionRuleModeAuto, RequireGrade: refOf(true), MinGradePercent: nullable.NewNullableWithValue(50.0),
	})
	issued := it.certificateEvents(c.course.Id, certificate.EventCertificateIssued)

	it.expect(t, http.StatusOK, call{method: http.MethodPost, path: activityViewPath(read), token: c.student.token})
	complete := generated.SetManualCompletionRequest{Status: generated.CompletionStatusCompleted}
	it.expect(t, http.StatusOK, call{method: http.MethodPut, path: manualCompletionPath(practice), token: c.student.token, body: complete})
	work := decode[generated.Submission](t, it.handIn(t, http.StatusOK, c.student.token, task.Id, handIn{text: "Jawaban"}))
	status := decode[generated.MyCourseCertificate](t, it.expect(t, http.StatusOK,
		call{method: http.MethodGet, path: coursePath(c.course.Id, "certificate", "me"), token: c.student.token}))
	if !status.Enabled || status.Certificate != nil {
		t.Fatalf("before the last activity: %+v", status)
	}

	// The grade completes the last activity.
	it.expect(t, http.StatusOK, call{method: http.MethodPut,
		path: assignmentPath(task.Id, "submissions", work.Id.String(), "grade"), token: c.teacher.token, body: gradeBody(37, nil, nil)})
	event, ok := nextEvent(t, issued).(certificate.CertificateIssued)
	if !ok || event.UserID != c.student.ID || event.ActorID != nil {
		t.Fatalf("event = %+v", event)
	}

	mine := it.myCertificates(t, c.student.token)
	if len(mine) != 1 {
		t.Fatalf("certificates = %d, want 1", len(mine))
	}
	got := mine[0]
	if got.Code != event.Code || got.Status != generated.CertificateStatusValid || !got.AutoIssued || got.FinalGrade != "92.50%" ||
		got.CourseTitle != c.course.Title || got.RecipientName == "" || got.VerificationUrl != frontendOrigin+"/certificates/verify/"+got.Code {
		t.Errorf("certificate = %+v", got)
	}

	// The same event again, several times at once, and completing an activity
	// anew must not issue another one.
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if err := it.bus.Publish(context.WithoutCancel(t.Context()), completion.CourseCompleted{
				CourseID: c.course.Id, UserID: c.student.ID, CompletedAt: time.Now().UTC(), OccurredAt: time.Now().UTC(),
			}); err != nil {
				t.Errorf("publish: %v", err)
			}
		})
	}
	wg.Wait()
	reopened := generated.SetManualCompletionRequest{Status: generated.CompletionStatusIncomplete}
	it.expect(t, http.StatusOK, call{method: http.MethodPut, path: manualCompletionPath(practice), token: c.student.token, body: reopened})
	completed := it.certificateEvents(c.course.Id, completion.EventCourseCompleted)
	it.expect(t, http.StatusOK, call{method: http.MethodPut, path: manualCompletionPath(practice), token: c.student.token, body: complete})
	nextEvent(t, completed)
	time.Sleep(3 * integrationSettleDelay)
	if again := it.myCertificates(t, c.student.token); len(again) != 1 || again[0].Id != got.Id || again[0].Code != got.Code {
		t.Errorf("certificates after repeated events = %+v", again)
	}
	select {
	case extra := <-issued:
		t.Errorf("issued again: %+v", extra)
	default:
	}

	assertPDFReply(t, it.expect(t, http.StatusOK, call{method: http.MethodGet, path: certificatePath(got.Id, "download"), token: c.student.token}),
		strings.ToLower(got.Code)+".pdf")

	// The student is told.
	deadline := time.Now().Add(5 * time.Second)
	for {
		list := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: "/api/v1/notifications", token: c.student.token})
		if bytes.Contains(list.body, []byte(got.Code)) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the student was not notified")
		}
		time.Sleep(25 * time.Millisecond)
	}

	// A teacher's revocation outlasts the event, and later renames do not change
	// the document.
	it.expect(t, http.StatusOK, call{method: http.MethodPost, path: certificatePath(got.Id, "revoke"), token: c.teacher.token,
		body: generated.RevokeCertificateRequest{Reason: "Diperiksa"}})
	it.expect(t, http.StatusOK, call{method: http.MethodPatch, path: coursePath(c.course.Id), token: c.teacher.token,
		body: generated.UpdateCourseRequest{Title: refOf("Judul Baru")}})
	if err := it.bus.Publish(t.Context(), completion.CourseCompleted{CourseID: c.course.Id, UserID: c.student.ID}); err != nil {
		t.Fatalf("publish: %v", err)
	}
	if after := it.myCertificates(t, c.student.token); len(after) != 1 || after[0].Status != generated.CertificateStatusRevoked ||
		after[0].CourseTitle != c.course.Title {
		t.Errorf("after revoking and renaming = %+v", after)
	}
}

func TestIntegrationCertificateAutoIssueRespectsTheTemplate(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	it.trackCompletion(t, c)
	page := it.certificatePage(t, c, "Materi", generated.SetActivityCompletionRuleRequest{Mode: generated.CompletionRuleModeManual})
	complete := generated.SetManualCompletionRequest{Status: generated.CompletionStatusCompleted}
	completed := it.certificateEvents(c.course.Id, completion.EventCourseCompleted)
	finish := func(m member) {
		t.Helper()
		it.expect(t, http.StatusOK, call{method: http.MethodPut, path: manualCompletionPath(page), token: m.token, body: complete})
		nextEvent(t, completed)
		time.Sleep(3 * integrationSettleDelay)
	}

	finish(c.student) // no template yet
	if got := it.myCertificates(t, c.student.token); len(got) != 0 {
		t.Errorf("issued without a template: %+v", got)
	}
	it.enableCertificates(t, c.teacher.token, c.course.Id, false)
	second := it.student(t, c)
	finish(second) // automatic issuing is off
	if got := it.myCertificates(t, second.token); len(got) != 0 {
		t.Errorf("issued although automatic issuing is off: %+v", got)
	}
	it.enableCertificates(t, c.teacher.token, c.course.Id, true)
	finish(c.teacher) // not a student
	if got := it.myCertificates(t, c.teacher.token); len(got) != 0 {
		t.Errorf("issued to a teacher: %+v", got)
	}

	// Those who finished earlier get theirs by hand, dated when they finished.
	result := decode[generated.IssueCertificatesResponse](t, it.issueCertificates(t, http.StatusOK, c.teacher.token, c.course.Id, c.student.ID, second.ID))
	if result.IssuedCount != 2 || result.ExistingCount != 0 || result.ReinstatedCount != 0 || len(result.Items) != 2 || result.Items[0].AutoIssued {
		t.Errorf("result = %+v", result)
	}
}

// nameStudent gives the student a name of their own and returns it. The accounts
// of the harness carry their username in their full name, which would hide a
// leak of the username.
func (it *integration) nameStudent(t *testing.T, student member) string {
	t.Helper()
	if _, err := it.pool.Exec(t.Context(), "UPDATE users SET first_name = 'Siti Aminah', last_name = 'Putri' WHERE id = $1", student.ID); err != nil {
		t.Fatalf("name the student: %v", err)
	}
	return "Siti Aminah Putri"
}

func pdfPages(result reply) int { return bytes.Count(result.body, []byte("/Type /Page\n")) }

func TestIntegrationCertificateTranscript(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	teacher, courseID := c.teacher.token, c.course.Id
	path := certificateTemplatePath(courseID)
	it.nameStudent(t, c.student)

	// ---- the gradebook: weighted categories, one item hidden, one ungraded ----
	exams := it.createGradeCategory(t, teacher, courseID, "Ujian", 60)
	tasks := it.createGradeCategory(t, teacher, courseID, "Tugas", 40)
	item := func(title string, category *uuid.UUID, maxScore float64, hidden bool, score *float64) uuid.UUID {
		created := it.createGradeItem(t, teacher, courseID, generated.CreateGradeItemRequest{
			Title: title, CategoryId: category, MaxScore: &maxScore, IsHidden: &hidden,
		})
		if score != nil {
			it.setEntry(t, http.StatusOK, teacher, created.Id, c.student.ID, score, "Catatan pribadi")
		}
		return created.Id
	}
	essay := item("Esai Ringkas", &tasks.Id, 50, false, refOf(35.0))
	item("Ujian Akhir", &exams.Id, 100, false, refOf(90.0))
	item("Proyek Mandiri", &tasks.Id, 20, false, nil)
	item("Remedial Rahasia", &exams.Id, 100, true, refOf(10.0))
	item("Poin Lepas", nil, 10, false, refOf(1.0))

	// ---- the settings of the second page ----
	initial := it.certificateTemplate(t, teacher, courseID)
	if config := initial.TranscriptConfig; config.Enabled || config.Mode != generated.CertificateTranscriptDetailed || !config.ShowLetterGrade ||
		!config.ShowPredicate || !config.ShowItemWeights || len(config.GradeScale) != 5 || len(initial.DefaultGradeScale) != 5 {
		t.Errorf("default transcript = %+v", config)
	}
	input := templateInput(initial)
	put := func(status int) reply {
		t.Helper()
		return it.expect(t, status, call{method: http.MethodPut, path: path, token: teacher, body: input})
	}
	preview := func() reply {
		t.Helper()
		return it.expect(t, http.StatusOK, call{method: http.MethodPost, path: path + "/preview-pdf", token: teacher, body: input})
	}
	if pages := pdfPages(preview()); pages != 1 {
		t.Errorf("preview without a transcript has %d pages, want 1", pages)
	}
	input.TranscriptConfig.Enabled = true
	for _, mode := range []generated.CertificateTranscriptMode{generated.CertificateTranscriptSummary, generated.CertificateTranscriptDetailed} {
		input.TranscriptConfig.Mode = mode
		result := preview()
		assertPDFReply(t, result, "sample-preview.pdf")
		if pages := pdfPages(result); pages != 2 {
			t.Errorf("%s preview has %d pages, want 2", mode, pages)
		}
	}
	band := func(minimum float64, letter, predicate string) generated.CertificateGradeBand {
		return generated.CertificateGradeBand{MinScore: minimum, Letter: letter, Predicate: predicate}
	}
	input.TranscriptConfig.GradeScale = []generated.CertificateGradeBand{band(80, "A", "Baik"), band(80, "B", "Cukup")}
	problem := decode[generated.ProblemDetail](t, put(http.StatusBadRequest))
	if problem.Details == nil || (*problem.Details)["transcript_config.grade_scale[1].min_score"] == "" {
		t.Errorf("problem = %+v, want the repeated minimum", problem)
	}
	input.TranscriptConfig.GradeScale = nil
	if saved := decode[generated.CertificateTemplate](t, put(http.StatusOK)); len(saved.TranscriptConfig.GradeScale) != 5 {
		t.Errorf("an empty scale was stored as %+v", saved.TranscriptConfig.GradeScale)
	}
	input.TranscriptConfig.GradeScale = []generated.CertificateGradeBand{band(0, "K", "Kurang"), band(82, "M", "Memuaskan"), band(70, "C", "Cukup")}
	saved := decode[generated.CertificateTemplate](t, put(http.StatusOK))
	if scale := saved.TranscriptConfig.GradeScale; len(scale) != 3 || scale[0].Letter != "M" || scale[2].Letter != "K" || !saved.TranscriptConfig.Enabled {
		t.Errorf("saved transcript = %+v", saved.TranscriptConfig)
	}

	// ---- issuing freezes the grades ----
	issued := decode[generated.IssueCertificatesResponse](t, it.issueCertificates(t, http.StatusOK, teacher, courseID, c.student.ID)).Items[0]
	// Ujian 90 × 60 + Tugas 70 × 40; the ungraded project does not count yet.
	if issued.FinalGrade != "82.00%" {
		t.Errorf("final grade = %q, want 82.00%%", issued.FinalGrade)
	}
	snapshot := func() string {
		t.Helper()
		var raw string
		if err := it.pool.QueryRow(t.Context(), "SELECT grade_snapshot::text FROM certificates WHERE id = $1", issued.Id).Scan(&raw); err != nil {
			t.Fatalf("read the snapshot: %v", err)
		}
		return raw
	}
	frozen := snapshot()
	var grades certificate.GradeSnapshot
	if err := json.Unmarshal([]byte(frozen), &grades); err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if grades.FinalPercent == nil || *grades.FinalPercent != 82 || grades.Letter != "M" || grades.Predicate != "Memuaskan" || len(grades.Scale) != 3 {
		t.Errorf("snapshot = %s", frozen)
	}
	want := []certificate.SnapshotItem{
		{GradeItem: certificate.GradeItem{Category: "Ujian", Title: "Ujian Akhir", Source: "manual", Weight: refOf(60.0), Score: refOf(90.0),
			MaxScore: 100, Percent: refOf(90.0)}, Letter: "M", Predicate: "Memuaskan"},
		{GradeItem: certificate.GradeItem{Category: "Tugas", Title: "Esai Ringkas", Source: "manual", Weight: refOf(40.0), Score: refOf(35.0),
			MaxScore: 50, Percent: refOf(70.0)}, Letter: "C", Predicate: "Cukup"},
		{GradeItem: certificate.GradeItem{Category: "Tugas", Title: "Proyek Mandiri", Source: "manual", MaxScore: 20}},
	}
	if !reflect.DeepEqual(grades.Items, want) {
		t.Errorf("components = %s", frozen)
	}
	for _, secret := range []string{"Remedial", "Lepas", "Catatan"} {
		if strings.Contains(frozen, secret) {
			t.Errorf("the snapshot has %q: %s", secret, frozen)
		}
	}

	download := call{method: http.MethodGet, path: certificatePath(issued.Id, "download"), token: c.student.token}
	official := it.expect(t, http.StatusOK, download)
	if pages := pdfPages(official); pages != 2 {
		t.Errorf("the certificate has %d pages, want 2", pages)
	}
	// Neither a new grade nor another scale changes the document.
	it.setEntry(t, http.StatusOK, teacher, essay, c.student.ID, refOf(50.0), "")
	input.TranscriptConfig.GradeScale = []generated.CertificateGradeBand{band(0, "Z", "Diubah")}
	put(http.StatusOK)
	if after := it.expect(t, http.StatusOK, download); !bytes.Equal(after.body, official.body) || snapshot() != frozen {
		t.Error("later grades or another scale changed an issued certificate")
	}

	// ---- grades stay off the public page and out of the lists ----
	it.verifyCertificate(t, c.student, issued.Code)
	public := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: verifyCertificatePath(issued.Code)})
	list := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: coursePath(courseID, "certificates"), token: teacher})
	for _, secret := range []string{"Esai", "Ujian", "Proyek", "Memuaskan", "82.00", "score", "percent", "letter", "predicate", "snapshot"} {
		if bytes.Contains(public.body, []byte(secret)) {
			t.Errorf("the public response has %q: %s", secret, public.body)
		}
	}
	if bytes.Contains(list.body, []byte("Esai")) || !bytes.Contains(list.body, []byte("82.00%")) {
		t.Errorf("list = %s", list.body)
	}

	// ---- a revoked copy is marked on every page; the page can be turned off ----
	it.expect(t, http.StatusOK, call{method: http.MethodPost, path: certificatePath(issued.Id, "revoke"), token: teacher,
		body: generated.RevokeCertificateRequest{Reason: "Diperiksa"}})
	download.token = teacher
	if marked := it.expect(t, http.StatusOK, download); pdfPages(marked) != 2 || bytes.Equal(marked.body, official.body) {
		t.Errorf("the revoked copy has %d pages, or no mark", pdfPages(marked))
	}
	it.expect(t, http.StatusOK, call{method: http.MethodPost, path: certificatePath(issued.Id, "reinstate"), token: teacher})
	input.TranscriptConfig.Enabled = false
	put(http.StatusOK)
	if single := it.expect(t, http.StatusOK, download); pdfPages(single) != 1 {
		t.Errorf("pages after turning the transcript off = %d, want 1", pdfPages(single))
	}
}

func TestIntegrationCertificateManualIssueRevokeAndVerify(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	other := it.student(t, c)
	list := call{method: http.MethodGet, path: coursePath(c.course.Id, "certificates"), token: c.teacher.token}

	recipient := it.nameStudent(t, c.student)

	wantCode(t, it.issueCertificates(t, http.StatusConflict, c.teacher.token, c.course.Id, c.student.ID), certificate.CodeDisabled)
	it.enableCertificates(t, c.teacher.token, c.course.Id, true)
	it.issueCertificates(t, http.StatusBadRequest, c.teacher.token, c.course.Id)
	it.issueCertificates(t, http.StatusBadRequest, c.teacher.token, c.course.Id, c.outsider.ID)
	it.issueCertificates(t, http.StatusBadRequest, c.teacher.token, c.course.Id, c.student.ID, c.teacher.ID)
	it.issueCertificates(t, http.StatusForbidden, c.student.token, c.course.Id, c.student.ID)
	if items := decode[generated.CertificateList](t, it.expect(t, http.StatusOK, list)).Items; len(items) != 0 {
		t.Fatalf("refused requests issued %+v", items)
	}

	result := decode[generated.IssueCertificatesResponse](t, it.issueCertificates(t, http.StatusOK, c.teacher.token, c.course.Id, c.student.ID, c.student.ID))
	if result.IssuedCount != 1 || len(result.Items) != 1 {
		t.Fatalf("result = %+v", result)
	}
	issued := result.Items[0]
	if issued.FinalGrade != "" || issued.AutoIssued || issued.UserId != c.student.ID ||
		issued.RecipientName != recipient || !strings.HasPrefix(issued.Code, "ELGO-") {
		t.Errorf("certificate = %+v", issued)
	}
	again := decode[generated.IssueCertificatesResponse](t, it.issueCertificates(t, http.StatusOK, c.teacher.token, c.course.Id, c.student.ID))
	if again.ExistingCount != 1 || again.IssuedCount != 0 || again.Items[0].Id != issued.Id || again.Items[0].Code != issued.Code {
		t.Errorf("issued twice = %+v", again)
	}

	download := certificatePath(issued.Id, "download")
	revoke := certificatePath(issued.Id, "revoke")
	reinstate := certificatePath(issued.Id, "reinstate")
	reason := generated.RevokeCertificateRequest{Reason: "Data peserta keliru"}

	// Students manage nothing and see only their own.
	for _, denied := range []member{c.student, other} {
		it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: list.path, token: denied.token})
		it.expect(t, http.StatusForbidden, call{method: http.MethodPost, path: revoke, token: denied.token, body: reason})
		it.expect(t, http.StatusForbidden, call{method: http.MethodPost, path: reinstate, token: denied.token})
	}
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: download, token: other.token})
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: download, token: c.outsider.token})
	it.expect(t, http.StatusUnauthorized, call{method: http.MethodGet, path: download})
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: certificatePath(uuid.New(), "download"), token: c.student.token})
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: coursePath(c.course.Id, "certificate", "me"), token: it.member(t, "").token})
	if mine := it.myCertificates(t, other.token); len(mine) != 0 {
		t.Errorf("another student sees %+v", mine)
	}
	filename := strings.ToLower(issued.Code) + ".pdf"
	valid := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: download, token: c.student.token})
	assertPDFReply(t, valid, filename)

	// Anyone may verify, without signing in and however they type the code.
	verified := it.verifyCertificate(t, c.student, strings.ToLower(issued.Code))
	if verified.Status != generated.CertificateStatusValid || verified.Code != issued.Code || verified.RecipientName != issued.RecipientName ||
		verified.RevokedAt != nil || verified.RevokeReason != nil {
		t.Errorf("verification = %+v", verified)
	}

	it.expect(t, http.StatusBadRequest, call{method: http.MethodPost, path: revoke, token: c.teacher.token,
		body: generated.RevokeCertificateRequest{Reason: "  "}})
	revoked := decode[generated.Certificate](t, it.expect(t, http.StatusOK, call{method: http.MethodPost, path: revoke, token: c.teacher.token, body: reason}))
	if revoked.Status != generated.CertificateStatusRevoked || revoked.RevokedAt == nil {
		t.Errorf("revoked = %+v", revoked)
	}
	wantCode(t, it.expect(t, http.StatusConflict, call{method: http.MethodPost, path: revoke, token: c.teacher.token, body: reason}), certificate.CodeAlreadyRevoked)
	verified = it.verifyCertificate(t, c.student, issued.Code)
	if verified.Status != generated.CertificateStatusRevoked || verified.RevokedAt == nil || verified.RevokeReason == nil || *verified.RevokeReason != reason.Reason {
		t.Errorf("verification after revoking = %+v", verified)
	}
	wantCode(t, it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: download, token: c.student.token}), certificate.CodeRevoked)
	marked := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: download, token: c.teacher.token})
	assertPDFReply(t, marked, filename)
	if bytes.Equal(marked.body, valid.body) {
		t.Error("the staff copy of a revoked certificate has no mark")
	}

	restored := decode[generated.Certificate](t, it.expect(t, http.StatusOK, call{method: http.MethodPost, path: reinstate, token: c.teacher.token}))
	if restored.Status != generated.CertificateStatusValid || restored.Code != issued.Code || restored.RevokeReason != nil {
		t.Errorf("reinstated = %+v", restored)
	}
	wantCode(t, it.expect(t, http.StatusConflict, call{method: http.MethodPost, path: reinstate, token: c.teacher.token}), certificate.CodeNotRevoked)
	it.expect(t, http.StatusOK, call{method: http.MethodGet, path: download, token: c.student.token})

	// Issuing by hand reinstates too, with the same code.
	it.expect(t, http.StatusOK, call{method: http.MethodPost, path: revoke, token: c.teacher.token, body: reason})
	reissued := decode[generated.IssueCertificatesResponse](t, it.issueCertificates(t, http.StatusOK, c.teacher.token, c.course.Id, c.student.ID, other.ID))
	if reissued.ReinstatedCount != 1 || reissued.IssuedCount != 1 || reissued.Items[0].Code != issued.Code {
		t.Errorf("reissued = %+v", reissued)
	}
	if items := decode[generated.CertificateList](t, it.expect(t, http.StatusOK, list)).Items; len(items) != 2 {
		t.Errorf("certificates of the course = %d, want 2", len(items))
	}

	for _, unknown := range []string{"ELGO-2026-ZZZZZZZZ", "SAMPLE-PREVIEW", "nonsense"} {
		missing := it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: verifyCertificatePath(unknown)})
		if bytes.Contains(missing.body, []byte("certificate.")) {
			t.Errorf("the 404 for %s tells internals: %s", unknown, missing.body)
		}
	}
}

// verifyCertificate looks a code up without signing in, and checks that the raw
// response tells nothing about the holder's account.
func (it *integration) verifyCertificate(t *testing.T, holder member, code string) generated.CertificateVerification {
	t.Helper()
	result := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: verifyCertificatePath(code)})
	raw := strings.ToLower(string(result.body))
	for name, secret := range map[string]string{
		"username": holder.Username, "email": "@", "user id": holder.ID.String(), "user_id key": "user_id", "grade key": "grade",
	} {
		if strings.Contains(raw, strings.ToLower(secret)) {
			t.Errorf("the public response has the %s: %s", name, raw)
		}
	}
	allowed := map[string]bool{
		"code": true, "status": true, "recipient_name": true, "course_title": true, "institution_name": true,
		"completion_date": true, "issued_at": true, "revoked_at": true, "revoke_reason": true,
	}
	for key := range decode[map[string]any](t, result) {
		if !allowed[key] {
			t.Errorf("the public response has the key %q", key)
		}
	}
	if cache := result.header.Get("Cache-Control"); cache != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", cache)
	}
	return decode[generated.CertificateVerification](t, result)
}

// certificateEvents receives the events of one course: tests beside this one
// have buses of their own, but one test may have several courses.
func (it *integration) certificateEvents(courseID uuid.UUID, name string) <-chan eventbus.Event {
	received := make(chan eventbus.Event, 64)
	it.bus.Subscribe(name, func(_ context.Context, event eventbus.Event) error {
		switch e := event.(type) {
		case certificate.CertificateIssued:
			if e.CourseID == courseID {
				received <- event
			}
		case completion.CourseCompleted:
			if e.CourseID == courseID {
				received <- event
			}
		}
		return nil
	})
	return received
}
