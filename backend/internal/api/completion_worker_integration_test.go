package api

// Integration tests for M6C-03: Activity Completion, Prerequisites (anti-cycle +
// 403 prerequisite_not_met enforcement), Course Progress Report, Async CSV User
// Import via Redis Worker (with no plaintext password in DB), and Async Cohort Sync.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/oapi-codegen/nullable"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/completion"
	"github.com/librian1601/elgo-lms/backend/internal/modules/iam"
	"github.com/librian1601/elgo-lms/backend/internal/modules/scorm"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/worker"
)

func completionRulePath(activityID uuid.UUID) string {
	return "/api/v1/activities/" + activityID.String() + "/completion-rule"
}

func completionPrereqsPath(activityID uuid.UUID) string {
	return "/api/v1/activities/" + activityID.String() + "/prerequisites"
}

func manualCompletionPath(activityID uuid.UUID) string {
	return "/api/v1/activities/" + activityID.String() + "/completion"
}

func activityViewPath(activityID uuid.UUID) string {
	return "/api/v1/activities/" + activityID.String() + "/view"
}

func courseCompletionPath(courseID uuid.UUID) string {
	return "/api/v1/courses/" + courseID.String() + "/completion"
}

func courseCompletionReportPath(courseID uuid.UUID) string {
	return "/api/v1/courses/" + courseID.String() + "/completion/report"
}

func waitBackgroundJob(t *testing.T, it *integration, token string, jobID uuid.UUID, want generated.BackgroundJobStatus) generated.BackgroundJob {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		job := decode[generated.BackgroundJob](t, it.expect(t, http.StatusOK, call{
			method: http.MethodGet,
			path:   "/api/v1/jobs/" + jobID.String(),
			token:  token,
		}))
		if job.Status == want {
			return job
		}
		if job.Status == generated.BackgroundJobStatusFailed && want != generated.BackgroundJobStatusFailed {
			t.Fatalf("job %s failed unexpectedly: %v", jobID, job.ErrorMessage)
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for background job %s to reach %s", jobID, want)
	return generated.BackgroundJob{}
}

func waitActivityCompleted(t *testing.T, it *integration, token string, courseID, activityID uuid.UUID) generated.CourseCompletionSummary {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		summary := decode[generated.CourseCompletionSummary](t, it.expect(t, http.StatusOK, call{
			method: http.MethodGet,
			path:   courseCompletionPath(courseID),
			token:  token,
		}))
		for _, item := range summary.Activities {
			if item.ActivityId == activityID && item.Status == generated.CompletionStatusCompleted {
				return summary
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for activity %s to be marked completed", activityID)
	return generated.CourseCompletionSummary{}
}

// One action can cause two events, such as a SCORM package that is completed and
// graded. When both arrive before the learner has a completion row, neither may
// overwrite what the other one recorded.
func TestIntegrationCompletionFirstSignalsDoNotOverwrite(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	id := it.newScorm(t, c, scormZip(t, scorm.Version2004, oneSCO), map[string]string{"title": "Paket"}).Activity.Id
	it.requireSubmit(t, c, id)

	recorded, release := make(chan struct{}), make(chan struct{})
	graded, submitted := make(chan error, 1), make(chan error, 1)
	go func() {
		graded <- it.completions.RecordSignal(context.Background(), c.course.Id, id, c.student.ID, func(sig *completion.Signals) {
			close(recorded)
			<-release
			sig.Graded = true
		})
	}()
	<-recorded
	go func() {
		submitted <- it.completions.RecordSignal(context.Background(), c.course.Id, id, c.student.ID, func(sig *completion.Signals) {
			sig.Submitted = true
		})
	}()
	// The second signal has to wait for the first. Give it time to go wrong.
	select {
	case err := <-submitted:
		t.Errorf("the second signal did not wait for the first (err = %v)", err)
		submitted <- err
	case <-time.After(500 * time.Millisecond):
	}
	close(release)
	if err := errors.Join(<-graded, <-submitted); err != nil {
		t.Fatalf("RecordSignal: %v", err)
	}
	waitActivityCompleted(t, it, c.student.token, c.course.Id, id)
}

func TestIntegrationCompletionPrerequisitesAndReport(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)

	// Enable completion tracking and condition display on the course.
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch,
		path:   coursePath(c.course.Id),
		token:  c.teacher.token,
		body: generated.UpdateCourseRequest{
			CompletionEnabled:        refOf(true),
			ShowCompletionConditions: refOf(true),
		},
	})

	// Hide student's email to verify report honors email_visibility.
	hiddenVis := generated.EmailVisibility(iam.EmailHidden)
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch,
		path:   "/api/v1/account/profile",
		token:  c.student.token,
		body:   generated.UpdateAccountProfileRequest{EmailVisibility: &hiddenVis},
	})

	// 1. Page A (auto require_view)
	pageA := decode[generated.ActivityDetail](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   coursePath(c.course.Id, "sections", c.week.Id.String(), "activities"),
		token:  c.teacher.token,
		body: generated.CreateActivityRequest{
			Kind:  generated.CreateActivityKindPage,
			Title: "Pengantar Materi",
			Body:  refOf("<p>Baca materi pengantar ini terlebih dahulu.</p>"),
		},
	}))
	// 2. Page B (manual)
	pageB := decode[generated.ActivityDetail](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   coursePath(c.course.Id, "sections", c.week.Id.String(), "activities"),
		token:  c.teacher.token,
		body: generated.CreateActivityRequest{
			Kind:  generated.CreateActivityKindPage,
			Title: "Checklist Latihan Mandiri",
			Body:  refOf("<p>Tandai selesai setelah latihan.</p>"),
		},
	}))
	// 3. File Resource E (gated behind Page B)
	fileE := decode[generated.ActivityDetail](t, it.upload(t, c.teacher.token,
		coursePath(c.course.Id, "sections", c.week.Id.String(), "activities", "file"),
		"modul.txt", []byte("Isi modul pelajaran"), map[string]string{"title": "Modul PDF"}))
	// 4. Assignment C (auto require_submit, gated behind Page B)
	assignC := it.newAssignment(t, c, generated.CreateAssignmentRequest{
		Title:    "Tugas Bab 1",
		MaxScore: refOf(100.0),
	})
	// 5. Quiz D (auto require_grade min 70%, gated behind Assignment C)
	q1 := it.newQuestion(t, c.teacher.token, c.course.Id, trueFalse("2+2=4?", true))
	q2 := it.newQuestion(t, c.teacher.token, c.course.Id, trueFalse("3+3=6?", true))
	quizD := it.newQuiz(t, c, generated.CreateQuizRequest{
		Title:       "Kuis Evaluasi Bab 1",
		MaxAttempts: refOf(3),
	})
	it.setQuestions(t, c.teacher.token, quizD.Id, http.StatusOK, entry{id: q1.Id}, entry{id: q2.Id})

	// Student cannot configure rules or prerequisites.
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodPut, path: completionRulePath(pageA.Id), token: c.student.token,
		body: generated.SetActivityCompletionRuleRequest{Mode: generated.CompletionRuleModeManual},
	})

	// Configure completion rules.
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: completionRulePath(pageA.Id), token: c.teacher.token,
		body: generated.SetActivityCompletionRuleRequest{
			Mode:        generated.CompletionRuleModeAuto,
			RequireView: refOf(true),
		},
	})
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: completionRulePath(pageB.Id), token: c.teacher.token,
		body: generated.SetActivityCompletionRuleRequest{Mode: generated.CompletionRuleModeManual},
	})
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: completionRulePath(assignC.Id), token: c.teacher.token,
		body: generated.SetActivityCompletionRuleRequest{
			Mode:          generated.CompletionRuleModeAuto,
			RequireSubmit: refOf(true),
		},
	})
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: completionRulePath(quizD.Id), token: c.teacher.token,
		body: generated.SetActivityCompletionRuleRequest{
			Mode:            generated.CompletionRuleModeAuto,
			RequireGrade:    refOf(true),
			MinGradePercent: nullable.NewNullableWithValue(70.0),
		},
	})

	// Anti-cycle check: self dependency and 3-node transitive cycle must fail 409 prerequisite_cycle.
	wantCode(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodPut, path: completionPrereqsPath(pageA.Id), token: c.teacher.token,
		body: generated.SetActivityPrerequisitesRequest{PrerequisiteActivityIds: []uuid.UUID{pageA.Id}},
	}), completion.CodePrerequisiteCycle)

	it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: completionPrereqsPath(pageB.Id), token: c.teacher.token,
		body: generated.SetActivityPrerequisitesRequest{PrerequisiteActivityIds: []uuid.UUID{pageA.Id}},
	})
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: completionPrereqsPath(fileE.Id), token: c.teacher.token,
		body: generated.SetActivityPrerequisitesRequest{PrerequisiteActivityIds: []uuid.UUID{pageB.Id}},
	})
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: completionPrereqsPath(assignC.Id), token: c.teacher.token,
		body: generated.SetActivityPrerequisitesRequest{PrerequisiteActivityIds: []uuid.UUID{pageB.Id}},
	})
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: completionPrereqsPath(quizD.Id), token: c.teacher.token,
		body: generated.SetActivityPrerequisitesRequest{PrerequisiteActivityIds: []uuid.UUID{assignC.Id}},
	})
	// Closing the cycle: Page A -> Quiz D -> Assignment C -> Page B -> Page A.
	wantCode(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodPut, path: completionPrereqsPath(pageA.Id), token: c.teacher.token,
		body: generated.SetActivityPrerequisitesRequest{PrerequisiteActivityIds: []uuid.UUID{quizD.Id}},
	}), completion.CodePrerequisiteCycle)

	// Backend enforcement: Student is blocked (403 prerequisite_not_met) from B, E, C, D.
	lockedRes := it.expect(t, http.StatusForbidden, call{
		method: http.MethodGet, path: "/api/v1/activities/" + pageB.Id.String(), token: c.student.token,
	})
	wantCode(t, lockedRes, completion.CodePrerequisiteNotMet)
	problem := decode[generated.ProblemDetail](t, lockedRes)
	if problem.Details == nil || !strings.Contains((*problem.Details)["unmet_prerequisites"], pageA.Id.String()) {
		t.Fatalf("expected unmet_prerequisites detail containing %s, got %+v", pageA.Id, problem.Details)
	}
	wantCode(t, it.expect(t, http.StatusForbidden, call{
		method: http.MethodGet, path: "/api/v1/activities/" + fileE.Id.String(), token: c.student.token,
	}), completion.CodePrerequisiteNotMet)
	wantCode(t, it.handIn(t, http.StatusForbidden, c.student.token, assignC.Id, handIn{text: "Jawaban dini"}), completion.CodePrerequisiteNotMet)
	wantCode(t, it.expect(t, http.StatusForbidden, call{
		method: http.MethodPost, path: "/api/v1/quizzes/" + quizD.Id.String() + "/attempts", token: c.student.token,
	}), completion.CodePrerequisiteNotMet)

	// Instructor always bypasses prerequisites!
	it.expect(t, http.StatusOK, call{method: http.MethodGet, path: "/api/v1/activities/" + pageB.Id.String(), token: c.teacher.token})
	it.expect(t, http.StatusOK, call{method: http.MethodGet, path: "/api/v1/activities/" + fileE.Id.String(), token: c.teacher.token})

	// Step 1: Student views Page A -> auto-completes Page A -> unlocks Page B.
	viewState := decode[generated.ActivityCompletionState](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: activityViewPath(pageA.Id), token: c.student.token,
	}))
	if viewState.Status != generated.CompletionStatusCompleted || viewState.Source != generated.CompletionSourceAuto {
		t.Fatalf("Page A view state = %+v, want completed/auto", viewState)
	}
	// Page B is now unlocked for student!
	it.expect(t, http.StatusOK, call{method: http.MethodGet, path: "/api/v1/activities/" + pageB.Id.String(), token: c.student.token})

	// Manual completion on auto-only Page A must be rejected with 409.
	wantCode(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodPut, path: manualCompletionPath(pageA.Id), token: c.student.token,
		body: generated.SetManualCompletionRequest{Status: generated.CompletionStatusIncomplete},
	}), completion.CodeNotManualRule)

	// Step 2: Student marks Page B manually complete -> unlocks File E & Assignment C.
	manualState := decode[generated.ActivityCompletionState](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: manualCompletionPath(pageB.Id), token: c.student.token,
		body: generated.SetManualCompletionRequest{Status: generated.CompletionStatusCompleted},
	}))
	if manualState.Status != generated.CompletionStatusCompleted || manualState.Source != generated.CompletionSourceManual {
		t.Fatalf("Page B manual state = %+v, want completed/manual", manualState)
	}
	unlockedFile := decode[generated.ActivityDetail](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: "/api/v1/activities/" + fileE.Id.String(), token: c.student.token,
	}))
	if unlockedFile.DownloadUrl == nil || *unlockedFile.DownloadUrl == "" {
		t.Fatal("expected signed download URL on unlocked file resource")
	}

	// Step 3: Student submits Assignment C -> post-commit event marks C completed -> unlocks Quiz D.
	it.handIn(t, http.StatusOK, c.student.token, assignC.Id, handIn{text: "Jawaban tugas bab 1"})
	waitActivityCompleted(t, it, c.student.token, c.course.Id, assignC.Id)

	// Step 4: Student attempts Quiz D and gets 50% (< 70%) -> must remain incomplete.
	attempt1 := decode[generated.Attempt](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: "/api/v1/quizzes/" + quizD.Id.String() + "/attempts", token: c.student.token,
	}))
	it.save(t, c.student.token, attempt1.Id, http.StatusOK,
		answerTo(q1.Id, 1, generated.AnswerPayload{Value: refOf(true)}),
		answerTo(q2.Id, 1, generated.AnswerPayload{Value: refOf(false)}),
	)
	it.expect(t, http.StatusOK, call{method: http.MethodPost, path: attemptPath(attempt1.Id, "submit"), token: c.student.token})
	// Wait briefly for eventbus dispatch and verify Quiz D is still incomplete.
	time.Sleep(100 * time.Millisecond)
	midSummary := decode[generated.CourseCompletionSummary](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: courseCompletionPath(c.course.Id), token: c.student.token,
	}))
	for _, item := range midSummary.Activities {
		if item.ActivityId == quizD.Id && item.Status == generated.CompletionStatusCompleted {
			t.Fatal("Quiz D completed with 50% score despite 70% min_grade_percent")
		}
	}

	// Step 5: Student retries Quiz D and gets 100% (>= 70%) -> completes Quiz D (100% course progress!).
	attempt2 := decode[generated.Attempt](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: "/api/v1/quizzes/" + quizD.Id.String() + "/attempts", token: c.student.token,
	}))
	it.save(t, c.student.token, attempt2.Id, http.StatusOK,
		answerTo(q1.Id, 1, generated.AnswerPayload{Value: refOf(true)}),
		answerTo(q2.Id, 1, generated.AnswerPayload{Value: refOf(true)}),
	)
	it.expect(t, http.StatusOK, call{method: http.MethodPost, path: attemptPath(attempt2.Id, "submit"), token: c.student.token})
	finalSummary := waitActivityCompleted(t, it, c.student.token, c.course.Id, quizD.Id)
	if finalSummary.TrackedCount != 4 || finalSummary.CompletedCount != 4 || finalSummary.ProgressPercent != 100 {
		t.Fatalf("final summary = tracked=%d completed=%d pct=%.2f, want 4/4/100",
			finalSummary.TrackedCount, finalSummary.CompletedCount, finalSummary.ProgressPercent)
	}

	// Report RBAC & email_visibility: student gets 403, teacher sees 100% with hidden student email.
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodGet, path: courseCompletionReportPath(c.course.Id), token: c.student.token,
	})
	report := decode[generated.CourseCompletionReport](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: courseCompletionReportPath(c.course.Id), token: c.teacher.token,
	}))
	if len(report.Activities) != 4 || len(report.Students) != 1 {
		t.Fatalf("unexpected report shape: activities=%d students=%d", len(report.Activities), len(report.Students))
	}
	if report.Students[0].ProgressPercent != 100 || report.Students[0].CompletedCount != 4 {
		t.Fatalf("student report row = %+v", report.Students[0])
	}
	if report.Students[0].User.Email != nil && *report.Students[0].User.Email != "" {
		t.Fatalf("report leaked hidden email: %q", *report.Students[0].User.Email)
	}
}

func TestIntegrationAsyncUserImportAndBackgroundJobs(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	admin := it.member(t, "system_admin")
	outsider := it.member(t, "")

	prefix := "asyncimp_" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()
		if _, err := it.pool.Exec(ctx, `DELETE FROM users WHERE username LIKE $1`, prefix+"_%"); err != nil {
			t.Errorf("cleanup imported users: %v", err)
		}
	})
	secretPassword := "UltraSecretPass!9981"
	csvData := strings.Join([]string{
		"role,email,username,firstname,lastname,password,cohort,id_number",
		fmt.Sprintf("student,%s_1@example.test,%s_1,Siti,Aminah,%s,,", prefix, prefix, secretPassword),
		fmt.Sprintf("student,%s_2@example.test,%s_2,Budi,Santoso,,,", prefix, prefix),
	}, "\n")

	// Non-admin cannot enqueue async user import.
	it.uploadCSV(t, http.StatusForbidden, "/api/v1/users/import/async", outsider.token, "users.csv", []byte(csvData))

	accepted := decode[generated.AsyncJobAcceptedResponse](t,
		it.uploadCSV(t, http.StatusAccepted, "/api/v1/users/import/async", admin.token, "users.csv", []byte(csvData)))
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()
		if _, err := it.pool.Exec(ctx, `DELETE FROM background_jobs WHERE id = $1`, accepted.JobId); err != nil {
			t.Errorf("cleanup background job: %v", err)
		}
	})
	if accepted.JobType != worker.JobTypeIAMUserImport {
		t.Fatalf("job_type = %q, want %q", accepted.JobType, worker.JobTypeIAMUserImport)
	}

	// Non-owner, non-admin cannot inspect the job or list admin jobs.
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodGet, path: "/api/v1/jobs/" + accepted.JobId.String(), token: outsider.token,
	})
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodGet, path: "/api/v1/admin/jobs", token: outsider.token,
	})

	done := waitBackgroundJob(t, it, admin.token, accepted.JobId, generated.BackgroundJobStatusCompleted)
	if done.Result == nil {
		t.Fatal("completed async import job missing result")
	}
	if created, ok := (*done.Result)["created_rows"].(float64); !ok || int(created) != 2 {
		t.Fatalf("created_rows = %v, want 2", (*done.Result)["created_rows"])
	}

	// Security assertion: plaintext password must NEVER appear in background_jobs.payload or result!
	var payloadText, resultText string
	if err := it.pool.QueryRow(t.Context(),
		`SELECT payload::text, COALESCE(result::text, '') FROM background_jobs WHERE id = $1`,
		accepted.JobId,
	).Scan(&payloadText, &resultText); err != nil {
		t.Fatalf("inspect background_jobs row: %v", err)
	}
	if strings.Contains(payloadText, secretPassword) || strings.Contains(resultText, secretPassword) {
		t.Fatalf("SECURITY VIOLATION: plaintext password found in background_jobs row!")
	}
	if strings.Contains(resultText, "generated_password") {
		t.Fatalf("SECURITY VIOLATION: generated_password persisted in background_jobs.result!")
	}

	// Verify imported user can actually log in with the password from CSV.
	it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: "/api/v1/auth/login",
		body: generated.LoginRequest{Login: prefix + "_1", Password: secretPassword},
	})

	// Admin can list background jobs with counts.
	listed := decode[generated.BackgroundJobList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: "/api/v1/admin/jobs?limit=10", token: admin.token,
	}))
	if listed.Counts.Completed < 1 || listed.Total < 1 {
		t.Fatalf("unexpected admin job list: total=%d counts=%+v", listed.Total, listed.Counts)
	}
}

func TestIntegrationAsyncCohortSyncViaWorker(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	// Force threshold to 1 so even a single-student sync routes through the Redis worker.
	it.cohorts.SetAsyncSync(it.worker, 1)
	c := newClassroom(t, it)
	newStudent := it.member(t, "")

	createdCohort := decode[generated.Cohort](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: "/api/v1/cohorts", token: c.admin.token,
		body: generated.CreateCohortRequest{
			Name:    "Cohort Worker " + uuid.NewString()[:8],
			Scope:   generated.CohortScopeSystem,
			Visible: refOf(true),
		},
	}))
	it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: coursePath(c.course.Id, "cohort-syncs"), token: c.admin.token,
		body: generated.CreateCourseCohortSyncRequest{
			CohortId: createdCohort.Id,
			RoleSlug: refOf(generated.CourseRoleStudent),
		},
	})
	it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: "/api/v1/cohorts/" + createdCohort.Id.String() + "/members", token: c.admin.token,
		body: generated.BulkCohortMembersRequest{UserIds: []uuid.UUID{newStudent.ID}},
	})

	// Wait for the async cohort.sync worker job to enroll newStudent in c.course.
	deadline := time.Now().Add(8 * time.Second)
	enrolled := false
	for time.Now().Before(deadline) {
		res, err := it.send(t.Context(), call{method: http.MethodGet, path: coursePath(c.course.Id, "activities"), token: newStudent.token})
		if err == nil && res.status == http.StatusOK {
			enrolled = true
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if !enrolled {
		t.Fatal("async cohort.sync worker job did not enroll student into course")
	}

	listed := decode[generated.BackgroundJobList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: "/api/v1/admin/jobs?job_type=cohort.sync&status=completed", token: c.admin.token,
	}))
	if listed.Total < 1 {
		t.Fatalf("expected at least 1 completed cohort.sync job, got %d", listed.Total)
	}
}

func TestIntegrationWorkerRepositoryAttemptFencing(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	repo := worker.NewRepository(it.pool)

	jobID, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("uuid: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()
		if _, delErr := it.pool.Exec(ctx, `DELETE FROM background_jobs WHERE id = $1`, jobID); delErr != nil {
			t.Errorf("cleanup fenced job: %v", delErr)
		}
	})

	created, err := repo.CreateJob(t.Context(), worker.Job{
		ID:          jobID,
		JobType:     "test.fencing",
		Status:      worker.StatusQueued,
		MaxAttempts: 3,
	})
	if err != nil {
		t.Fatalf("CreateJob: %v", err)
	}

	// Attempt 1 starts running.
	attempt1, err := repo.MarkRunning(t.Context(), created.ID)
	if err != nil || attempt1.Attempts != 1 {
		t.Fatalf("MarkRunning attempt 1 = (%+v, %v)", attempt1, err)
	}
	// Replacement worker reclaims and starts Attempt 2.
	attempt2, err := repo.MarkRunning(t.Context(), created.ID)
	if err != nil || attempt2.Attempts != 2 {
		t.Fatalf("MarkRunning attempt 2 = (%+v, %v)", attempt2, err)
	}

	// Stale Attempt 1 must be fenced out of Completed, Retry, and Failed.
	if _, err = repo.MarkCompleted(t.Context(), created.ID, attempt1.Attempts, json.RawMessage(`{"stale":true}`)); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("stale MarkCompleted err = %v, want apperr.ErrNotFound", err)
	}
	if _, err = repo.MarkRetry(t.Context(), created.ID, attempt1.Attempts, "stale retry"); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("stale MarkRetry err = %v, want apperr.ErrNotFound", err)
	}
	if _, err = repo.MarkFailed(t.Context(), created.ID, attempt1.Attempts, "stale fail"); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("stale MarkFailed err = %v, want apperr.ErrNotFound", err)
	}

	// Current Attempt 2 completes cleanly.
	done, err := repo.MarkCompleted(t.Context(), created.ID, attempt2.Attempts, json.RawMessage(`{"owner":2}`))
	if err != nil || done.Status != worker.StatusCompleted {
		t.Fatalf("MarkCompleted attempt 2 = (%+v, %v)", done, err)
	}
	// Once completed, neither attempt can overwrite the final state.
	if _, err = repo.MarkFailed(t.Context(), created.ID, attempt2.Attempts, "late fail"); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("post-complete MarkFailed err = %v, want apperr.ErrNotFound", err)
	}

	// Enqueue push-failure path: attempt 0 can fail a queued job, while attempt 1 cannot.
	queuedID, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("uuid queued: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()
		if _, delErr := it.pool.Exec(ctx, `DELETE FROM background_jobs WHERE id = $1`, queuedID); delErr != nil {
			t.Errorf("cleanup queued job: %v", delErr)
		}
	})
	if _, err = repo.CreateJob(t.Context(), worker.Job{
		ID:          queuedID,
		JobType:     "test.enqueue_fail",
		Status:      worker.StatusQueued,
		MaxAttempts: 1,
	}); err != nil {
		t.Fatalf("CreateJob queued: %v", err)
	}
	if _, err = repo.MarkFailed(t.Context(), queuedID, 1, "wrong attempt"); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("MarkFailed(queued, attempt=1) err = %v, want apperr.ErrNotFound", err)
	}
	failedQueued, err := repo.MarkFailed(t.Context(), queuedID, 0, "redis down")
	if err != nil || failedQueued.Status != worker.StatusFailed {
		t.Fatalf("MarkFailed(queued, attempt=0) = (%+v, %v)", failedQueued, err)
	}
}
