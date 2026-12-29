package api

import (
	"bytes"
	"encoding/csv"
	"math"
	"net/http"
	"strings"
	"testing"

	"github.com/oapi-codegen/nullable"
	"github.com/xuri/excelize/v2"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/quiz"
)

func TestIntegrationQuizItemAnalysisAndReports(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newQuizClassroom(t, it)

	// Enroll 3 additional students so we have 4 enrolled students total.
	s2 := it.member(t, "")
	s3 := it.member(t, "")
	s4 := it.member(t, "")
	for _, st := range []member{s2, s3, s4} {
		it.expect(t, http.StatusCreated, call{
			method: http.MethodPost,
			path:   coursePath(c.course.Id, "enrollments"),
			token:  c.teacher.token,
			body:   generated.CreateEnrollmentRequest{UserId: st.ID, RoleSlug: refOf(generated.CourseRoleStudent)},
		})
	}

	// Unrelated teacher enrolled only in another course (must receive 403).
	otherTeacher := it.member(t, "")
	otherCourse := it.course(t, c.admin.token, newCourseRequest(c.category.Id))
	it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   coursePath(otherCourse.Id, "enrollments"),
		token:  c.admin.token,
		body:   generated.CreateEnrollmentRequest{UserId: otherTeacher.ID, RoleSlug: refOf(generated.CourseRoleTeacher)},
	})

	// Create 2 question bank categories.
	catA := decode[generated.QuestionCategory](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   "/api/v1/courses/" + c.course.Id.String() + "/question-categories",
		token:  c.teacher.token,
		body:   generated.CreateQuestionCategoryRequest{Name: "Analytical Concepts"},
	}))
	catB := decode[generated.QuestionCategory](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   "/api/v1/courses/" + c.course.Id.String() + "/question-categories",
		token:  c.teacher.token,
		body:   generated.CreateQuestionCategoryRequest{Name: "Applied Reasoning"},
	}))

	// Create 4 questions spanning MCQ, Weighted MCQ, True/False, and Essay.
	qMCQ := it.newQuestion(t, c.teacher.token, c.course.Id, generated.CreateQuestionRequest{
		CategoryId:    &catA.Id,
		Kind:          generated.QuestionKindMcq,
		Prompt:        "<p>Select the correct complexity of binary search.</p>",
		DefaultPoints: refOf(10.0),
		Payload: generated.QuestionPayload{
			Options: &[]generated.QuestionOption{
				{Id: "a", Text: "O(log n)"},
				{Id: "b", Text: "O(n^2)"},
				{Id: "c", Text: "O(n!)"},
			},
			CorrectOptionId: refOf("a"),
		},
	})
	qWeighted := it.newQuestion(t, c.teacher.token, c.course.Id, generated.CreateQuestionRequest{
		CategoryId:    &catA.Id,
		Kind:          generated.QuestionKindWeightedMcq,
		Prompt:        "<p>Choose the most constructive peer feedback strategy.</p>",
		DefaultPoints: refOf(10.0),
		Payload: generated.QuestionPayload{
			Options: &[]generated.QuestionOption{
				{Id: "w1", Text: "Specific & actionable", Weight: refOf(5.0)},
				{Id: "w2", Text: "Brief summary", Weight: refOf(3.0)},
				{Id: "w3", Text: "Dismissive", Weight: refOf(1.0)},
			},
		},
	})
	qTF := it.newQuestion(t, c.teacher.token, c.course.Id, generated.CreateQuestionRequest{
		CategoryId:    &catB.Id,
		Kind:          generated.QuestionKindTrueFalse,
		Prompt:        "<p>HTTP 403 indicates Forbidden.</p>",
		DefaultPoints: refOf(10.0),
		Payload:       generated.QuestionPayload{CorrectAnswer: refOf(true)},
	})
	qEssay := it.newQuestion(t, c.teacher.token, c.course.Id, generated.CreateQuestionRequest{
		CategoryId:    &catB.Id,
		Kind:          generated.QuestionKindEssay,
		Prompt:        "<p>Briefly describe database normalization.</p>",
		DefaultPoints: refOf(10.0),
		Payload:       generated.QuestionPayload{},
	})

	// Create quiz with unlimited attempts and highest grading method.
	qz := it.newQuiz(t, c, generated.CreateQuizRequest{
		Title:           "Comprehensive Psychometric Exam",
		MaxAttempts:     refOf(0),
		GradingMethod:   refOf(generated.GradingMethodHighest),
		ShowResultsMode: refOf(generated.ShowResultsImmediately),
		MaxScore:        refOf(40.0),
	})

	// Create 2 sub-tests (quiz_sections) with passing thresholds.
	sec1 := decode[generated.QuizSection](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   "/api/v1/quizzes/" + qz.Id.String() + "/sections",
		token:  c.teacher.token,
		body: generated.CreateQuizSectionRequest{
			Title:        "Section I: Core Theory",
			MaxScore:     nullable.NewNullableWithValue(20.0),
			PassingScore: nullable.NewNullableWithValue(12.0),
		},
	}))
	sec2 := decode[generated.QuizSection](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   "/api/v1/quizzes/" + qz.Id.String() + "/sections",
		token:  c.teacher.token,
		body: generated.CreateQuizSectionRequest{
			Title:        "Section II: Applied Skills",
			MaxScore:     nullable.NewNullableWithValue(20.0),
			PassingScore: nullable.NewNullableWithValue(10.0),
		},
	}))

	// Assign the 4 questions into the 2 sub-tests.
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut,
		path:   "/api/v1/quizzes/" + qz.Id.String() + "/questions",
		token:  c.teacher.token,
		body: generated.SetQuizQuestionsRequest{
			Questions: []generated.QuizSlotInput{
				{QuestionId: &qMCQ.Id, Points: refOf(10.0), SectionId: nullable.NewNullableWithValue(sec1.Id)},
				{QuestionId: &qWeighted.Id, Points: refOf(10.0), SectionId: nullable.NewNullableWithValue(sec1.Id)},
				{QuestionId: &qTF.Id, Points: refOf(10.0), SectionId: nullable.NewNullableWithValue(sec2.Id)},
				{QuestionId: &qEssay.Id, Points: refOf(10.0), SectionId: nullable.NewNullableWithValue(sec2.Id)},
			},
		},
	})

	runGradedAttempt := func(token, mcqOpt, weightedOpt string, tfVal bool, essayPts float64) generated.Attempt {
		att := decode[generated.Attempt](t, it.startAttempt(t, token, qz.Id, http.StatusCreated))
		it.save(t, token, att.Id, http.StatusOK,
			answerTo(qMCQ.Id, 1, generated.AnswerPayload{OptionId: refOf(mcqOpt)}),
			answerTo(qWeighted.Id, 1, generated.AnswerPayload{OptionId: refOf(weightedOpt)}),
			answerTo(qTF.Id, 1, generated.AnswerPayload{Value: refOf(tfVal)}),
			answerTo(qEssay.Id, 1, generated.AnswerPayload{Text: refOf("Answer text")}),
		)
		sub := it.submitAttempt(t, token, att.Id)
		graded := decode[generated.Attempt](t, it.expect(t, http.StatusOK, call{
			method: http.MethodPut,
			path:   "/api/v1/quiz-attempts/" + sub.Id.String() + "/responses/" + qEssay.Id.String() + "/grade",
			token:  c.teacher.token,
			body:   generated.GradeResponseRequest{PointsAwarded: refOf(essayPts)},
		}))
		return graded
	}

	// Student 1: Attempt 1 (low: 0+2+0+2 = 4), Attempt 2 (perfect: 10+10+10+10 = 40, passes both sections).
	_ = runGradedAttempt(c.student.token, "b", "w3", false, 2.0)
	_ = runGradedAttempt(c.student.token, "a", "w1", true, 10.0)

	// Student 2: 10 + 6 + 10 + 6 = 32 (Sec1=16 pass, Sec2=16 pass).
	s2Att := runGradedAttempt(s2.token, "a", "w2", true, 6.0)

	// Student 3: 0 + 2 + 0 + 2 = 4 (Sec1=2 fail, Sec2=2 fail).
	_ = runGradedAttempt(s3.token, "b", "w3", false, 2.0)

	// Student 4: starts an in_progress attempt (MUST be excluded!).
	_ = it.startAttempt(t, s4.token, qz.Id, http.StatusCreated)

	// Teacher runs and submits a preview attempt (MUST be excluded!).
	preview := decode[generated.Attempt](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   "/api/v1/quizzes/" + qz.Id.String() + "/preview",
		token:  c.teacher.token,
	}))
	it.save(t, c.teacher.token, preview.Id, http.StatusOK,
		answerTo(qMCQ.Id, 1, generated.AnswerPayload{OptionId: refOf("a")}),
	)
	_ = it.submitAttempt(t, c.teacher.token, preview.Id)

	// ---- 1. RBAC checks (student -> 403, unrelated teacher -> 403) ----
	analysisBase := "/api/v1/quizzes/" + qz.Id.String() + "/reports/analysis"
	exportBase := "/api/v1/quizzes/" + qz.Id.String() + "/reports/export"
	for _, forbiddenToken := range []string{c.student.token, otherTeacher.token} {
		it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: analysisBase, token: forbiddenToken})
		it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: exportBase + "?format=csv", token: forbiddenToken})
		it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: exportBase + "?format=xlsx", token: forbiddenToken})
		it.expect(t, http.StatusForbidden, call{method: http.MethodGet, path: exportBase + "?format=pdf", token: forbiddenToken})
	}

	// ---- 2. Analysis report across attempt_scope values ----
	eff := decode[generated.QuizAnalysisReport](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: analysisBase + "?attempt_scope=effective", token: c.teacher.token,
	}))
	// Effective (highest): S1=40, S2=32, S3=4 => 3 participants, 3 analyzed attempts (in_progress & preview excluded).
	if eff.Summary.UniqueParticipants != 3 || eff.Summary.AnalyzedAttempts != 3 || eff.Summary.GradedAttempts != 3 {
		t.Fatalf("effective counts = %+v, want 3/3/3", eff.Summary)
	}
	// Mean = (40 + 32 + 4) / 3 = 25.33, Median = 32.
	if mean, err := eff.Summary.Mean.Get(); err != nil || math.Abs(mean-25.33) > 0.02 {
		t.Errorf("effective mean = %v (err=%v), want ~25.33", mean, err)
	}
	if median, err := eff.Summary.Median.Get(); err != nil || math.Abs(median-32.0) > 0.01 {
		t.Errorf("effective median = %v (err=%v), want 32", median, err)
	}
	if passCount, err := eff.Summary.AllSectionsPassedCount.Get(); err != nil || passCount != 2 {
		t.Errorf("effective all_sections_passed_count = %d (err=%v), want 2", passCount, err)
	}
	if len(eff.Sections) != 2 {
		t.Fatalf("sections len = %d, want 2", len(eff.Sections))
	}
	if len(eff.Categories) != 2 {
		t.Fatalf("categories len = %d, want 2", len(eff.Categories))
	}
	if len(eff.Items) != 4 {
		t.Fatalf("items len = %d, want 4", len(eff.Items))
	}
	if len(eff.Histogram) != 10 {
		t.Fatalf("histogram len = %d, want 10", len(eff.Histogram))
	}
	if eff.CourseTitle == "" || eff.InstitutionName == "" {
		t.Errorf("expected populated CourseTitle & InstitutionName via port, got course=%q inst=%q", eff.CourseTitle, eff.InstitutionName)
	}

	// Scope=all includes S1 attempt 1 & attempt 2 + S2 + S3 => 4 analyzed attempts, 3 unique participants.
	allRep := decode[generated.QuizAnalysisReport](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: analysisBase + "?attempt_scope=all", token: c.teacher.token,
	}))
	if allRep.Summary.UniqueParticipants != 3 || allRep.Summary.AnalyzedAttempts != 4 {
		t.Fatalf("all scope counts = %+v, want unique=3 analyzed=4", allRep.Summary)
	}

	// Scope=first picks S1 attempt 1 (4), S2 (32), S3 (4) => mean = 40/3 = 13.33, 1 passed.
	firstRep := decode[generated.QuizAnalysisReport](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: analysisBase + "?attempt_scope=first", token: c.teacher.token,
	}))
	if mean, err := firstRep.Summary.Mean.Get(); err != nil || math.Abs(mean-13.33) > 0.02 {
		t.Errorf("first scope mean = %v (err=%v), want ~13.33", mean, err)
	}
	if passCount, err := firstRep.Summary.AllSectionsPassedCount.Get(); err != nil || passCount != 1 {
		t.Errorf("first scope passed = %d (err=%v), want 1", passCount, err)
	}

	// Scope=last picks S1 attempt 2 (40), S2 (32), S3 (4) => same mean ~25.33.
	lastRep := decode[generated.QuizAnalysisReport](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: analysisBase + "?attempt_scope=last", token: c.teacher.token,
	}))
	if mean, err := lastRep.Summary.Mean.Get(); err != nil || math.Abs(mean-25.33) > 0.02 {
		t.Errorf("last scope mean = %v (err=%v), want ~25.33", mean, err)
	}

	// ---- 3. Exports: CSV, XLSX, PDF with security headers ----
	readExport := func(path, ext string) []byte {
		t.Helper()
		resp := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: path, token: c.teacher.token})
		disp := resp.header.Get("Content-Disposition")
		if !strings.Contains(disp, "attachment") || !strings.Contains(disp, ext) {
			t.Errorf("unexpected Content-Disposition: %q (want attachment + %s)", disp, ext)
		}
		if got := resp.header.Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("X-Content-Type-Options = %q, want nosniff", got)
		}
		if got := resp.header.Get("Cache-Control"); got != "private, no-store" {
			t.Errorf("Cache-Control = %q, want private, no-store", got)
		}
		return resp.body
	}

	// CSV
	csvBody := readExport(exportBase+"?format=csv&attempt_scope=effective", ".csv")
	rows, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(string(csvBody), "\xef\xbb\xbf"))).ReadAll()
	if err != nil {
		t.Fatalf("parse exported CSV: %v", err)
	}
	if len(rows) != 4 { // header + 3 effective participants
		t.Errorf("CSV rows = %d, want 4", len(rows))
	}

	// XLSX
	xlsxBody := readExport(exportBase+"?format=xlsx&attempt_scope=effective", ".xlsx")
	wb, err := excelize.OpenReader(bytes.NewReader(xlsxBody))
	if err != nil {
		t.Fatalf("open exported XLSX: %v", err)
	}
	sheets := wb.GetSheetList()
	if err = wb.Close(); err != nil {
		t.Errorf("close exported XLSX: %v", err)
	}
	wantSheets := []string{quiz.XLSXSheetSummary, quiz.XLSXSheetParticipants, quiz.XLSXSheetItemAnalysis}
	if len(sheets) != 3 || sheets[0] != wantSheets[0] || sheets[1] != wantSheets[1] || sheets[2] != wantSheets[2] {
		t.Errorf("XLSX sheets = %v, want %v", sheets, wantSheets)
	}

	// PDF
	pdfBody := readExport(exportBase+"?format=pdf&attempt_scope=effective", ".pdf")
	if !bytes.HasPrefix(pdfBody, []byte("%PDF-")) || !bytes.Contains(pdfBody, []byte("%%EOF")) {
		t.Fatalf("PDF export invalid header/trailer (%d bytes)", len(pdfBody))
	}

	// ---- 4. Deleting 1 attempt (M7-05) immediately reflects in subsequent analysis ----
	it.expect(t, http.StatusOK, call{
		method: http.MethodDelete,
		path:   "/api/v1/quizzes/" + qz.Id.String() + "/attempts/" + s2Att.Id.String(),
		token:  c.teacher.token,
	})
	afterDel := decode[generated.QuizAnalysisReport](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: analysisBase + "?attempt_scope=effective", token: c.teacher.token,
	}))
	if afterDel.Summary.UniqueParticipants != 2 || afterDel.Summary.AnalyzedAttempts != 2 {
		t.Fatalf("after delete counts = %+v, want 2/2", afterDel.Summary)
	}
	// Remaining effective scores: S1=40, S3=4 => mean = 22.
	if mean, err := afterDel.Summary.Mean.Get(); err != nil || math.Abs(mean-22.0) > 0.01 {
		t.Errorf("after delete mean = %v (err=%v), want 22", mean, err)
	}
}
