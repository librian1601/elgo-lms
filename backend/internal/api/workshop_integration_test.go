package api

// Integration tests for M7-02 Wave 3B: Workshop multi-phase lifecycle
// (setup -> submission -> assessment -> grading -> closed), rubric locking,
// HTML sanitization, course max_upload_bytes enforcement on attachments,
// balanced & manual peer allocation, strict peer-review anonymity, dual
// gradebook item synchronization (submission & assessment), completion events,
// formula-safe CSV export, section deletion guardrail, and recycle-bin restore.

import (
	"bytes"
	"encoding/csv"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/oapi-codegen/nullable"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
	"github.com/librian1601/elgo-lms/backend/internal/modules/workshop"
)

func workshopPath(activityID uuid.UUID, parts ...string) string {
	base := "/api/v1/workshops/" + activityID.String()
	if len(parts) == 0 {
		return base
	}
	return base + "/" + strings.Join(parts, "/")
}

func (it *integration) putWorkshopSubmission(
	t *testing.T,
	token string,
	activityID uuid.UUID,
	title, contentHTML string,
	fileName string,
	fileContent []byte,
) reply {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if err := mw.WriteField("title", title); err != nil {
		t.Fatalf("write title: %v", err)
	}
	if err := mw.WriteField("content_html", contentHTML); err != nil {
		t.Fatalf("write content_html: %v", err)
	}
	if fileName != "" {
		part, err := mw.CreateFormFile("file", fileName)
		if err != nil {
			t.Fatalf("create file part: %v", err)
		}
		if _, err = part.Write(fileContent); err != nil {
			t.Fatalf("write file part: %v", err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPut, it.server.URL+workshopPath(activityID, "submission"), &buf)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)

	res, err := it.server.Client().Do(req)
	if err != nil {
		t.Fatalf("PUT workshop submission: %v", err)
	}
	defer func() {
		if closeErr := res.Body.Close(); closeErr != nil {
			t.Errorf("close body: %v", closeErr)
		}
	}()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return reply{status: res.StatusCode, body: body, header: res.Header}
}

func waitDualWorkshopGradebook(
	t *testing.T,
	it *integration,
	token string,
	courseID, activityID uuid.UUID,
	studentID uuid.UUID,
	wantSubScore, wantAssScore float64,
) generated.GradebookMatrix {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		matrix := decode[generated.GradebookMatrix](t, it.expect(t, http.StatusOK, call{
			method: http.MethodGet,
			path:   coursePath(courseID, "gradebook"),
			token:  token,
		}))
		var subItemID, assItemID uuid.UUID
		for _, item := range matrix.Items {
			if item.SourceId != nil && *item.SourceId == activityID {
				switch item.SourceType {
				case generated.GradeSourceWorkshopSubmission:
					subItemID = item.Id
				case generated.GradeSourceWorkshopAssessment:
					assItemID = item.Id
				}
			}
		}
		if subItemID != uuid.Nil && assItemID != uuid.Nil {
			for _, row := range matrix.Students {
				if row.User.Id != studentID {
					continue
				}
				var gotSub, gotAss *float64
				for _, entry := range row.Cells {
					if entry.ItemId == subItemID {
						gotSub = entry.Score
					}
					if entry.ItemId == assItemID {
						gotAss = entry.Score
					}
				}
				if gotSub != nil && gotAss != nil && *gotSub == wantSubScore && *gotAss == wantAssScore {
					return matrix
				}
			}
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for dual workshop gradebook items (sub=%.2f, ass=%.2f)", wantSubScore, wantAssScore)
	return generated.GradebookMatrix{}
}

func TestIntegrationWorkshopFullLifecycleDualGradebookAndAnonymity(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)

	// Enroll 2 extra students so 3 students can peer-review each other with peers_per_submission=2.
	studentA := c.student
	studentB := it.enrolStudent(t, c)
	studentC := it.enrolStudent(t, c)

	// Enable completion tracking & tighten course max_upload_bytes to 1024 bytes to test enforcement.
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch,
		path:   coursePath(c.course.Id),
		token:  c.teacher.token,
		body: generated.UpdateCourseRequest{
			CompletionEnabled: refOf(true),
			MaxUploadBytes:    refOf(int64(1024)),
		},
	})

	// Student cannot create a workshop.
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodPost,
		path:   coursePath(c.course.Id, "sections", c.week.Id.String(), "workshops"),
		token:  studentA.token,
		body:   generated.CreateWorkshopRequest{Title: "Unauthorized"},
	})

	// Teacher creates Workshop with HTML instructions containing <script> (must be sanitized).
	ws := decode[generated.WorkshopDetail](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   coursePath(c.course.Id, "sections", c.week.Id.String(), "workshops"),
		token:  c.teacher.token,
		body: generated.CreateWorkshopRequest{
			Title:                      "Lokakarya Desain",
			SubmissionMaxScore:         refOf(80.0),
			AssessmentMaxScore:         refOf(20.0),
			PeersPerSubmission:         refOf(2),
			AnonymousPeerReview:        refOf(true),
			InstructionsHtml:           refOf("<p>Kumpulkan esai Anda.</p><script>alert(1)</script>"),
			AssessmentInstructionsHtml: refOf("<p>Nilai secara objektif.</p><img src=x onerror=alert(2)>"),
		},
	}))
	wsID := ws.Activity.Id
	if ws.Settings.Phase != generated.WorkshopPhaseSetup {
		t.Fatalf("initial phase = %q, want setup", ws.Settings.Phase)
	}
	if strings.Contains(ws.Settings.InstructionsHtml, "<script>") || strings.Contains(ws.Settings.AssessmentInstructionsHtml, "onerror") {
		t.Fatalf("instructions were not sanitized: %q / %q", ws.Settings.InstructionsHtml, ws.Settings.AssessmentInstructionsHtml)
	}

	// Configure completion rule (require_submit + require_grade min 70%).
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut,
		path:   completionRulePath(wsID),
		token:  c.teacher.token,
		body: generated.SetActivityCompletionRuleRequest{
			Mode:            generated.CompletionRuleModeAuto,
			RequireSubmit:   refOf(true),
			RequireGrade:    refOf(true),
			MinGradePercent: nullable.NewNullableWithValue(70.0),
		},
	})

	// Cannot enter assessment phase before adding at least 1 rubric criterion.
	wantCode(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodPut,
		path:   workshopPath(wsID, "phase"),
		token:  c.teacher.token,
		body:   generated.SetWorkshopPhaseRequest{Phase: generated.WorkshopPhaseAssessment},
	}), workshop.CodeCriteriaRequired)

	// Add 2 rubric criteria & reorder them.
	crit1 := decode[generated.WorkshopCriterion](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   workshopPath(wsID, "criteria"),
		token:  c.teacher.token,
		body: generated.WorkshopCriterionInput{
			Title:       "Kejelasan Argumen",
			Description: refOf("Struktur logis dan bukti kuat"),
			MaxPoints:   10,
			Weight:      refOf(3.0),
		},
	}))
	crit2 := decode[generated.WorkshopCriterion](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   workshopPath(wsID, "criteria"),
		token:  c.teacher.token,
		body: generated.WorkshopCriterionInput{
			Title:     "Tata Bahasa",
			MaxPoints: 20,
			Weight:    refOf(1.0),
		},
	}))
	reordered := decode[generated.WorkshopCriterionList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPut,
		path:   workshopPath(wsID, "criteria", "order"),
		token:  c.teacher.token,
		body:   generated.ReorderWorkshopCriteriaRequest{CriterionIds: []uuid.UUID{crit2.Id, crit1.Id}},
	}))
	if len(reordered.Items) != 2 || reordered.Items[0].Id != crit2.Id {
		t.Fatalf("unexpected reordered criteria: %+v", reordered.Items)
	}

	// Submissions are rejected while still in setup phase.
	wantCode(t, it.putWorkshopSubmission(t, studentA.token, wsID, "Draft", "<p>Early</p>", "", nil), workshop.CodePhaseClosed)

	// Transition to submission phase.
	ws = decode[generated.WorkshopDetail](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPut,
		path:   workshopPath(wsID, "phase"),
		token:  c.teacher.token,
		body:   generated.SetWorkshopPhaseRequest{Phase: generated.WorkshopPhaseSubmission},
	}))
	if ws.Settings.Phase != generated.WorkshopPhaseSubmission {
		t.Fatalf("phase = %q, want submission", ws.Settings.Phase)
	}

	// Oversized file (> 1024 bytes course limit) is rejected with 400.
	oversized := bytes.Repeat([]byte("A"), 2048)
	resBig := it.putWorkshopSubmission(t, studentA.token, wsID, "Esai A", "<p>Body</p>", "big.txt", oversized)
	if resBig.status != http.StatusBadRequest {
		t.Fatalf("oversized attachment status = %d %s, want 400", resBig.status, resBig.body)
	}

	// All 3 students submit valid works (Student A includes an attachment + XSS payload to verify sanitization).
	resSubA := it.putWorkshopSubmission(t, studentA.token, wsID, "=Esai A", "<p>Karya A</p><script>evil()</script>", "lampiran-a.txt", []byte("Isi lampiran A"))
	if resSubA.status != http.StatusOK {
		t.Fatalf("student A submit = %d %s", resSubA.status, resSubA.body)
	}
	subA := decode[generated.WorkshopSubmission](t, resSubA)
	if strings.Contains(subA.ContentHtml, "<script>") {
		t.Fatalf("submission HTML not sanitized: %q", subA.ContentHtml)
	}
	if subA.Attachment == nil || subA.Attachment.FileName != "lampiran-a.txt" || subA.Attachment.DownloadUrl == "" {
		t.Fatalf("expected signed attachment on subA, got %+v", subA.Attachment)
	}
	// Privacy check: signed download URL must not leak author UUID.
	if strings.Contains(subA.Attachment.DownloadUrl, studentA.ID.String()) {
		t.Fatalf("signed download URL leaked author UUID: %s", subA.Attachment.DownloadUrl)
	}
	// Signed download URL actually serves the uploaded file.
	dlRes := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: subA.Attachment.DownloadUrl})
	if string(dlRes.body) != "Isi lampiran A" {
		t.Fatalf("downloaded body = %q, want Isi lampiran A", string(dlRes.body))
	}

	resSubB := it.putWorkshopSubmission(t, studentB.token, wsID, "Esai B", "<p>Karya B</p>", "", nil)
	if resSubB.status != http.StatusOK {
		t.Fatalf("student B submit = %d %s", resSubB.status, resSubB.body)
	}
	subB := decode[generated.WorkshopSubmission](t, resSubB)

	resSubC := it.putWorkshopSubmission(t, studentC.token, wsID, "Esai C", "<p>Karya C</p>", "", nil)
	if resSubC.status != http.StatusOK {
		t.Fatalf("student C submit = %d %s", resSubC.status, resSubC.body)
	}
	subC := decode[generated.WorkshopSubmission](t, resSubC)

	// Student cannot view another student's submission or list all submissions.
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: workshopPath(wsID, "submissions"), token: studentA.token})
	it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: workshopPath(wsID, "submissions", subB.Id.String()), token: studentA.token})

	// Manual allocation rejects self-review (409 workshop_self_review).
	wantCode(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodPost,
		path:   workshopPath(wsID, "allocations"),
		token:  c.teacher.token,
		body:   generated.CreateWorkshopAllocationRequest{SubmissionId: subA.Id, ReviewerId: studentA.ID},
	}), workshop.CodeSelfReview)

	// Auto-allocate 2 peers per submission across 3 submissions -> exactly 6 balanced allocations.
	autoRes := decode[generated.WorkshopAutoAllocateResult](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPost,
		path:   workshopPath(wsID, "allocations", "auto"),
		token:  c.teacher.token,
	}))
	if autoRes.CreatedCount != 6 || autoRes.TotalAllocations != 6 {
		t.Fatalf("auto allocate = created=%d total=%d, want 6/6", autoRes.CreatedCount, autoRes.TotalAllocations)
	}
	// Duplicate manual allocation fails with 409 workshop_allocation_exists.
	wantCode(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodPost,
		path:   workshopPath(wsID, "allocations"),
		token:  c.teacher.token,
		body:   generated.CreateWorkshopAllocationRequest{SubmissionId: subA.Id, ReviewerId: studentB.ID},
	}), workshop.CodeAllocationExists)
	// Idempotent auto-allocate creates 0 new rows.
	autoAgain := decode[generated.WorkshopAutoAllocateResult](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPost,
		path:   workshopPath(wsID, "allocations", "auto"),
		token:  c.teacher.token,
	}))
	if autoAgain.CreatedCount != 0 || autoAgain.TotalAllocations != 6 {
		t.Fatalf("idempotent auto allocate = %+v", autoAgain)
	}

	// Teacher deletes one pending allocation and re-adds it manually.
	var allocBtoA uuid.UUID
	for _, a := range autoRes.Allocations {
		if a.SubmissionId == subA.Id && a.Reviewer.Id == studentB.ID {
			allocBtoA = a.Id
			break
		}
	}
	it.expect(t, http.StatusNoContent, call{
		method: http.MethodDelete,
		path:   workshopPath(wsID, "allocations", allocBtoA.String()),
		token:  c.teacher.token,
	})
	recreated := decode[generated.WorkshopAllocation](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   workshopPath(wsID, "allocations"),
		token:  c.teacher.token,
		body:   generated.CreateWorkshopAllocationRequest{SubmissionId: subA.Id, ReviewerId: studentB.ID},
	}))
	allocBtoA = recreated.Id

	// Transition to peer assessment phase.
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut,
		path:   workshopPath(wsID, "phase"),
		token:  c.teacher.token,
		body:   generated.SetWorkshopPhaseRequest{Phase: generated.WorkshopPhaseAssessment},
	})

	// ANONYMITY CHECK (reviewer side): Student B loads workshop & assessment for Student A's submission.
	wsAsBReply := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: workshopPath(wsID), token: studentB.token})
	wsAsB := decode[generated.WorkshopDetail](t, wsAsBReply)
	if len(wsAsB.MyAssessments) != 2 {
		t.Fatalf("student B my_assessments = %d, want 2", len(wsAsB.MyAssessments))
	}
	for _, item := range wsAsB.MyAssessments {
		if item.Author != nil {
			t.Fatalf("ANONYMITY VIOLATION: reviewer saw author on my_assessments: %+v", item.Author)
		}
	}
	assDetailReply := it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   workshopPath(wsID, "assessments", allocBtoA.String()),
		token:  studentB.token,
	})
	assDetail := decode[generated.WorkshopAssessmentDetail](t, assDetailReply)
	if assDetail.Submission.Author != nil {
		t.Fatalf("ANONYMITY VIOLATION: reviewer saw author on assessment detail: %+v", assDetail.Submission.Author)
	}
	if bytes.Contains(assDetailReply.body, []byte(studentA.ID.String())) {
		t.Fatalf("ANONYMITY VIOLATION: raw JSON assessment response contained author UUID!")
	}
	// Teacher viewing the SAME assessment sees full author AND reviewer identities!
	teacherAss := decode[generated.WorkshopAssessmentDetail](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet,
		path:   workshopPath(wsID, "assessments", allocBtoA.String()),
		token:  c.teacher.token,
	}))
	if teacherAss.Submission.Author == nil || teacherAss.Submission.Author.Id != studentA.ID || teacherAss.Reviewer == nil || teacherAss.Reviewer.Id != studentB.ID {
		t.Fatalf("teacher should see full identities, got author=%+v reviewer=%+v", teacherAss.Submission.Author, teacherAss.Reviewer)
	}

	// Student A cannot submit Student B's allocated assessment (403).
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodPut,
		path:   workshopPath(wsID, "assessments", allocBtoA.String()),
		token:  studentA.token,
		body: generated.SubmitWorkshopAssessmentRequest{
			Scores: []generated.WorkshopAssessmentScore{
				{CriterionId: crit1.Id, Points: 10, Comment: "Hijack"},
				{CriterionId: crit2.Id, Points: 20, Comment: "Hijack"},
			},
		},
	})

	// Helper to find allocation IDs for each reviewer.
	allocs := decode[generated.WorkshopAllocationList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: workshopPath(wsID, "allocations"), token: c.teacher.token,
	})).Allocations
	findAlloc := func(subID, revID uuid.UUID) uuid.UUID {
		for _, a := range allocs {
			if a.SubmissionId == subID && a.Reviewer.Id == revID {
				return a.Id
			}
		}
		t.Fatalf("allocation not found for sub=%s rev=%s", subID, revID)
		return uuid.Nil
	}

	// Submit all 6 peer assessments:
	// - subA gets 10/10 & 20/20 (80/80) from B and 10/10 & 20/20 (80/80) from C -> subA computed = 80, B & C consistency = 20!
	// - subB gets 10/10 & 12/20 (72/80) from A and 10/10 & 12/20 (72/80) from C -> subB computed = 72, A & C consistency = 20!
	// - subC gets 8/10 & 16/20 (64/80) from A and 8/10 & 16/20 (64/80) from B -> subC computed = 64, A & B consistency = 20!
	submitPeer := func(token string, subID, revID uuid.UUID, p1, p2 float64, fb string) {
		t.Helper()
		it.expect(t, http.StatusOK, call{
			method: http.MethodPut,
			path:   workshopPath(wsID, "assessments", findAlloc(subID, revID).String()),
			token:  token,
			body: generated.SubmitWorkshopAssessmentRequest{
				OverallFeedback: refOf(fb),
				Scores: []generated.WorkshopAssessmentScore{
					{CriterionId: crit1.Id, Points: p1, Comment: "Bagus"},
					{CriterionId: crit2.Id, Points: p2, Comment: "Rapi"},
				},
			},
		})
	}
	submitPeer(studentB.token, subA.Id, studentB.ID, 10, 20, "Sangat baik!")
	submitPeer(studentC.token, subA.Id, studentC.ID, 10, 20, "Mantap sekali!")
	submitPeer(studentA.token, subB.Id, studentA.ID, 10, 12, "Struktur kuat.")
	submitPeer(studentC.token, subB.Id, studentC.ID, 10, 12, "Sudah baik.")
	submitPeer(studentA.token, subC.Id, studentA.ID, 8, 16, "Cukup jelas.")
	submitPeer(studentB.token, subC.Id, studentB.ID, 8, 16, "Perlu sedikit perbaikan.")

	// Once scores exist, deleting criterion or altering max_points/weight returns 409 workshop_criterion_locked!
	wantCode(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodDelete,
		path:   workshopPath(wsID, "criteria", crit1.Id.String()),
		token:  c.teacher.token,
	}), workshop.CodeCriterionLocked)
	wantCode(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodPatch,
		path:   workshopPath(wsID, "criteria", crit1.Id.String()),
		token:  c.teacher.token,
		body:   generated.WorkshopCriterionInput{Title: "Kejelasan Argumen", MaxPoints: 50, Weight: refOf(3.0)},
	}), workshop.CodeCriterionLocked)
	// Cannot delete an already-submitted allocation (409 workshop_assessment_submitted).
	wantCode(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodDelete,
		path:   workshopPath(wsID, "allocations", allocBtoA.String()),
		token:  c.teacher.token,
	}), workshop.CodeAssessmentSubmitted)

	// Transition to grading phase & calculate grades!
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut,
		path:   workshopPath(wsID, "phase"),
		token:  c.teacher.token,
		body:   generated.SetWorkshopPhaseRequest{Phase: generated.WorkshopPhaseGrading},
	})
	report := decode[generated.WorkshopGradeReport](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPost,
		path:   workshopPath(wsID, "grades", "calculate"),
		token:  c.teacher.token,
	}))
	if len(report.Rows) != 3 {
		t.Fatalf("grade report rows = %d, want 3", len(report.Rows))
	}

	// Verify DUAL Gradebook items synchronized post-commit for Student A (80/80 & 20/20)!
	matrix := waitDualWorkshopGradebook(t, it, c.teacher.token, c.course.Id, wsID, studentA.ID, 80, 20)
	var foundSubTitle, foundAssTitle string
	for _, item := range matrix.Items {
		if item.SourceId != nil && *item.SourceId == wsID {
			if item.SourceType == generated.GradeSourceWorkshopSubmission {
				foundSubTitle = item.Title
			}
			if item.SourceType == generated.GradeSourceWorkshopAssessment {
				foundAssTitle = item.Title
			}
		}
	}
	if foundSubTitle != "Lokakarya Desain (Karya)" || foundAssTitle != "Lokakarya Desain (Penilaian)" {
		t.Fatalf("dual gradebook titles = (%q, %q)", foundSubTitle, foundAssTitle)
	}

	// Verify completion auto-completed for Student A (submitted + grade 100% >= 70%).
	waitActivityCompleted(t, it, studentA.token, c.course.Id, wsID)

	// Teacher overrides Student A's submission grade to 75 (+ formula feedback "@note") and assessment grade to 19.
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch,
		path:   workshopPath(wsID, "submissions", subA.Id.String(), "grade"),
		token:  c.teacher.token,
		body: generated.OverrideWorkshopSubmissionGradeRequest{
			OverrideGrade:   nullable.NewNullableWithValue(75.0),
			TeacherFeedback: nullable.NewNullableWithValue("@Catatan bagus"),
		},
	})
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch,
		path:   workshopPath(wsID, "reviewers", studentA.ID.String(), "grade"),
		token:  c.teacher.token,
		body: generated.OverrideWorkshopAssessmentGradeRequest{
			OverrideGrade: nullable.NewNullableWithValue(19.0),
		},
	})
	waitDualWorkshopGradebook(t, it, c.teacher.token, c.course.Id, wsID, studentA.ID, 75, 19)

	// Transition to closed phase & verify ANONYMITY CHECK (author receiving feedback).
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut,
		path:   workshopPath(wsID, "phase"),
		token:  c.teacher.token,
		body:   generated.SetWorkshopPhaseRequest{Phase: generated.WorkshopPhaseClosed},
	})
	wsAsAReply := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: workshopPath(wsID), token: studentA.token})
	wsAsA := decode[generated.WorkshopDetail](t, wsAsAReply)
	if len(wsAsA.ReceivedAssessments) != 2 {
		t.Fatalf("student A received_assessments = %d, want 2", len(wsAsA.ReceivedAssessments))
	}
	for _, rec := range wsAsA.ReceivedAssessments {
		if rec.Reviewer != nil {
			t.Fatalf("ANONYMITY VIOLATION: author saw reviewer identity on received_assessments: %+v", rec.Reviewer)
		}
	}
	if bytes.Contains(wsAsAReply.body, []byte(studentB.ID.String())) || bytes.Contains(wsAsAReply.body, []byte(studentC.ID.String())) {
		t.Fatalf("ANONYMITY VIOLATION: raw JSON leaked peer reviewer UUID to author!")
	}
	if wsAsA.MySubmission == nil || wsAsA.MySubmission.EffectiveGrade == nil || *wsAsA.MySubmission.EffectiveGrade != 75 {
		t.Fatalf("student A my_submission effective grade = %+v, want 75", wsAsA.MySubmission)
	}
	if wsAsA.MyAssessmentGrade == nil || *wsAsA.MyAssessmentGrade != 19 {
		t.Fatalf("student A my_assessment_grade = %v, want 19", wsAsA.MyAssessmentGrade)
	}

	// Formula-safe CSV export check (student forbidden, teacher gets UTF-8 BOM & escaped cells).
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodGet, path: workshopPath(wsID, "grades", "export"), token: studentA.token,
	})
	csvRes := it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: workshopPath(wsID, "grades", "export"), token: c.teacher.token,
	})
	if csvRes.header.Get("X-Content-Type-Options") != "nosniff" || csvRes.header.Get("Cache-Control") != "private, no-store" {
		t.Fatalf("unexpected CSV security headers: %v", csvRes.header)
	}
	csvText := string(csvRes.body)
	if !strings.HasPrefix(csvText, "\xef\xbb\xbf") {
		t.Fatal("exported workshop CSV missing UTF-8 BOM")
	}
	parsedRows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(csvText, "\xef\xbb\xbf"))).ReadAll()
	if err != nil {
		t.Fatalf("parse exported CSV: %v", err)
	}
	if len(parsedRows) != 4 {
		t.Fatalf("CSV rows = %d, want 4 (header + 3 participants)", len(parsedRows))
	}
	foundEscaped := false
	for _, row := range parsedRows[1:] {
		if row[2] == "'=Esai A" && row[15] == "'@Catatan bagus" {
			foundEscaped = true
		}
	}
	if !foundEscaped {
		t.Fatalf("expected formula-escaped submission title and teacher feedback in CSV: %v", parsedRows)
	}

	// Section deletion guardrail protects section holding a workshop.
	wantCode(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodDelete,
		path:   coursePath(c.course.Id, "sections", c.week.Id.String()),
		token:  c.teacher.token,
	}), course.CodeSectionNotEmpty)

	// Soft-deleting workshop removes BOTH gradebook items; restoring from recycle bin brings BOTH back!
	it.expect(t, http.StatusNoContent, call{
		method: http.MethodDelete, path: "/api/v1/activities/" + wsID.String(), token: c.teacher.token,
	})
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		m := decode[generated.GradebookMatrix](t, it.expect(t, http.StatusOK, call{
			method: http.MethodGet, path: coursePath(c.course.Id, "gradebook"), token: c.teacher.token,
		}))
		remaining := 0
		for _, item := range m.Items {
			if item.SourceId != nil && *item.SourceId == wsID {
				remaining++
			}
		}
		if remaining == 0 {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	it.expect(t, http.StatusNoContent, call{
		method: http.MethodPost,
		path:   "/api/v1/admin/trash/activity/" + wsID.String() + "/restore",
		token:  c.admin.token,
	})
	waitDualWorkshopGradebook(t, it, c.teacher.token, c.course.Id, wsID, studentA.ID, 75, 19)
}
