package api

// Integration tests for Choice & Attendance modules (M6B-04 Slice 2) on the
// harness of iam_integration_test.go.

import (
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/oapi-codegen/nullable"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
)

func choicePath(id uuid.UUID, rest ...string) string {
	return strings.Join(append([]string{"/api/v1/choices", id.String()}, rest...), "/")
}

func attendancePath(id uuid.UUID, rest ...string) string {
	return strings.Join(append([]string{"/api/v1/attendance", id.String()}, rest...), "/")
}

func attendanceSessionPath(id uuid.UUID, rest ...string) string {
	return strings.Join(append([]string{"/api/v1/attendance/sessions", id.String()}, rest...), "/")
}

func (it *integration) enrolStudent(t *testing.T, c classroom) member {
	t.Helper()
	m := it.member(t, "")
	role := generated.CourseRoleStudent
	it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: coursePath(c.course.Id, "enrollments"), token: c.admin.token,
		body: generated.CreateEnrollmentRequest{UserId: m.ID, RoleSlug: &role},
	})
	return m
}

func TestIntegrationChoiceLifecycleVisibilityAndExport(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	classmate := it.enrolStudent(t, c)

	allowUpdate := false
	showNames := false
	showResults := generated.ChoiceShowResultsAfterAnswer
	created := decode[generated.Choice](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   coursePath(c.course.Id, "sections", c.week.Id.String(), "choices"),
		token:  c.teacher.token,
		body: generated.CreateChoiceRequest{
			Title:       "Pilih Jadwal Praktikum",
			AllowUpdate: &allowUpdate,
			ShowResults: &showResults,
			ShowNames:   &showNames,
			Options: []generated.ChoiceOptionInput{
				{Label: "=Kelompok A"},
				{Label: "Kelompok B"},
			},
		},
	}))
	if len(created.Options) != 2 || !created.CanManage || !created.ResultsVisible {
		t.Fatalf("unexpected created choice: %+v", created)
	}
	optA := created.Options[0].Id
	optB := created.Options[1].Id

	// Before answering, student does not see results (after_answer).
	beforeVote := decode[generated.Choice](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: choicePath(created.Activity.Id), token: c.student.token,
	}))
	if beforeVote.ResultsVisible || !beforeVote.TotalResponses.IsNull() || !beforeVote.Options[0].ResponseCount.IsNull() {
		t.Fatalf("results leaked before voting: %+v", beforeVote)
	}
	if !beforeVote.CanRespond || beforeVote.CanManage {
		t.Fatalf("student flags wrong before vote: can_respond=%v can_manage=%v", beforeVote.CanRespond, beforeVote.CanManage)
	}

	// Multiple options rejected when allow_multiple=false.
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPut, path: choicePath(created.Activity.Id, "response"), token: c.student.token,
		body: generated.SubmitChoiceResponseRequest{OptionIds: []uuid.UUID{optA, optB}},
	})

	// Student submits choice A; results become visible, names remain hidden (show_names=false).
	afterVote := decode[generated.Choice](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: choicePath(created.Activity.Id, "response"), token: c.student.token,
		body: generated.SubmitChoiceResponseRequest{OptionIds: []uuid.UUID{optA}},
	}))
	if !afterVote.ResultsVisible || afterVote.CanRespond {
		t.Fatalf("after vote flags: results_visible=%v can_respond=%v", afterVote.ResultsVisible, afterVote.CanRespond)
	}
	if count, err := afterVote.Options[0].ResponseCount.Get(); err != nil || count != 1 {
		t.Fatalf("option A count = %d (%v), want 1", count, err)
	}
	if afterVote.Options[0].Respondents != nil && len(*afterVote.Options[0].Respondents) > 0 {
		t.Fatalf("respondent names leaked when show_names=false: %+v", afterVote.Options[0].Respondents)
	}

	// Updating choice is blocked when allow_update=false.
	wantCode(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodPut, path: choicePath(created.Activity.Id, "response"), token: c.student.token,
		body: generated.SubmitChoiceResponseRequest{OptionIds: []uuid.UUID{optB}},
	}), "choice_update_not_allowed")

	// Teacher always sees counts + respondent list even when show_names=false.
	teacherView := decode[generated.Choice](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: choicePath(created.Activity.Id), token: c.teacher.token,
	}))
	if teacherView.Options[0].Respondents == nil || len(*teacherView.Options[0].Respondents) != 1 {
		t.Fatalf("teacher did not see respondent list: %+v", teacherView.Options[0].Respondents)
	}

	// Section deletion is blocked while the choice is live.
	wantCode(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodDelete, path: coursePath(c.course.Id, "sections", c.week.Id.String()), token: c.teacher.token,
	}), course.CodeSectionNotEmpty)

	// Teacher enables show_names, allow_update, allow_multiple, and show_results=never.
	allowUpdateTrue := true
	allowMultipleTrue := true
	showNamesTrue := true
	never := generated.ChoiceShowResultsNever
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: choicePath(created.Activity.Id), token: c.teacher.token,
		body: generated.UpdateChoiceRequest{
			AllowUpdate:   &allowUpdateTrue,
			AllowMultiple: &allowMultipleTrue,
			ShowNames:     &showNamesTrue,
			ShowResults:   &never,
		},
	})
	// With show_results=never, student cannot see results even after answering.
	hiddenStudent := decode[generated.Choice](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: choicePath(created.Activity.Id), token: c.student.token,
	}))
	if hiddenStudent.ResultsVisible || !hiddenStudent.TotalResponses.IsNull() {
		t.Fatalf("show_results=never still showed results to student: %+v", hiddenStudent)
	}

	// Switch to show_results=always: classmate sees results + student's name before voting.
	always := generated.ChoiceShowResultsAlways
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: choicePath(created.Activity.Id), token: c.teacher.token,
		body: generated.UpdateChoiceRequest{ShowResults: &always},
	})
	classmateView := decode[generated.Choice](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: choicePath(created.Activity.Id), token: classmate.token,
	}))
	if !classmateView.ResultsVisible || classmateView.Options[0].Respondents == nil || len(*classmateView.Options[0].Respondents) != 1 {
		t.Fatalf("show_results=always + show_names=true did not reveal respondents: %+v", classmateView)
	}

	// Student can now select multiple options.
	multiVote := decode[generated.Choice](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: choicePath(created.Activity.Id, "response"), token: c.student.token,
		body: generated.SubmitChoiceResponseRequest{OptionIds: []uuid.UUID{optA, optB}},
	}))
	if len(multiVote.MyOptionIds) != 2 {
		t.Fatalf("my_option_ids = %v, want 2 selections", multiVote.MyOptionIds)
	}

	// CSV export: student forbidden, teacher gets UTF-8 BOM CSV with escaped formula.
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodGet, path: choicePath(created.Activity.Id, "export"), token: c.student.token,
	})
	csvReply := it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: choicePath(created.Activity.Id, "export"), token: c.teacher.token,
	})
	body := string(csvReply.body)
	if !strings.HasPrefix(body, "\xef\xbb\xbf") {
		t.Error("choice CSV export missing UTF-8 BOM")
	}
	if !strings.Contains(body, "'=Kelompok A") {
		t.Errorf("choice CSV export did not neutralize formula option:\n%s", body)
	}

	// Closed window rejects responses with choice_closed.
	pastOpen := time.Now().UTC().Add(-2 * time.Hour)
	pastClose := time.Now().UTC().Add(-1 * time.Hour)
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: choicePath(created.Activity.Id), token: c.teacher.token,
		body: generated.UpdateChoiceRequest{
			OpenAt:  nullable.NewNullableWithValue(pastOpen),
			CloseAt: nullable.NewNullableWithValue(pastClose),
		},
	})
	wantCode(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodPut, path: choicePath(created.Activity.Id, "response"), token: classmate.token,
		body: generated.SubmitChoiceResponseRequest{OptionIds: []uuid.UUID{optA}},
	}), "choice_closed")

	// Once the choice activity is deleted its section can go, and the student
	// responses stay.
	it.expect(t, http.StatusNoContent, call{
		method: http.MethodDelete, path: activityPath(created.Activity.Id), token: c.teacher.token,
	})
	it.expect(t, http.StatusNoContent, call{
		method: http.MethodDelete, path: coursePath(c.course.Id, "sections", c.week.Id.String()), token: c.teacher.token,
	})
	if n := it.countRows(t, "SELECT COUNT(*) FROM choice_responses WHERE activity_id = $1", created.Activity.Id); n == 0 {
		t.Error("deleting the section removed the choice responses")
	}
}

func TestIntegrationChoiceConcurrentMaxAnswers(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)

	students := make([]member, 0, 6)
	students = append(students, c.student)
	for range 5 {
		students = append(students, it.enrolStudent(t, c))
	}

	created := decode[generated.Choice](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   coursePath(c.course.Id, "sections", c.week.Id.String(), "choices"),
		token:  c.teacher.token,
		body: generated.CreateChoiceRequest{
			Title: "Slot Presentasi Terbatas",
			Options: []generated.ChoiceOptionInput{
				{Label: "Slot 1", MaxAnswers: nullable.NewNullableWithValue(2)},
				{Label: "Slot 2"},
			},
		},
	}))
	slot1 := created.Options[0].Id

	start := make(chan struct{})
	var succeeded atomic.Int32
	var fullConflicts atomic.Int32
	var wg sync.WaitGroup
	for _, st := range students {
		wg.Add(1)
		go func(tok string) {
			defer wg.Done()
			<-start
			res, sendErr := it.send(t.Context(), call{
				method: http.MethodPut,
				path:   choicePath(created.Activity.Id, "response"),
				token:  tok,
				body:   generated.SubmitChoiceResponseRequest{OptionIds: []uuid.UUID{slot1}},
			})
			if sendErr != nil {
				t.Errorf("send concurrent response: %v", sendErr)
				return
			}
			switch res.status {
			case http.StatusOK:
				succeeded.Add(1)
			case http.StatusConflict:
				wantCode(t, res, "choice_option_full")
				fullConflicts.Add(1)
			default:
				t.Errorf("unexpected concurrent status %d: %s", res.status, res.body)
			}
		}(st.token)
	}
	close(start)
	wg.Wait()

	if succeeded.Load() != 2 || fullConflicts.Load() != 4 {
		t.Fatalf("concurrent quota results: succeeded=%d conflicts=%d, want 2 and 4",
			succeeded.Load(), fullConflicts.Load())
	}

	finalView := decode[generated.Choice](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: choicePath(created.Activity.Id), token: c.teacher.token,
	}))
	count, err := finalView.Options[0].ResponseCount.Get()
	if err != nil || count != 2 || !finalView.Options[0].IsFull {
		t.Fatalf("final slot1 state: count=%d (%v) is_full=%v", count, err, finalView.Options[0].IsFull)
	}
}

func TestIntegrationAttendanceSessionsRollCallSummaryAndExport(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	classmate := it.enrolStudent(t, c)

	created := decode[generated.AttendanceActivity](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   coursePath(c.course.Id, "sections", c.week.Id.String(), "attendance"),
		token:  c.teacher.token,
		body:   generated.CreateAttendanceRequest{Title: "Presensi Kuliah"},
	}))
	if !created.CanManage || created.Activity.Kind != generated.ActivityKindAttendance {
		t.Fatalf("unexpected attendance activity: %+v", created)
	}

	// Create 3 sessions (1 with PIN, 1 with formula prefix for CSV escaping, 1 to delete).
	now := time.Now().UTC().Truncate(time.Second)
	t1Title := "Pertemuan 1"
	t2Title := "=Pertemuan 2"
	t3Title := "Sesi Batal"
	allowSelf := true
	s1 := decode[generated.AttendanceSession](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   attendancePath(created.Activity.Id, "sessions"),
		token:  c.teacher.token,
		body: generated.CreateAttendanceSessionRequest{
			Title:         &t1Title,
			StartsAt:      now.Add(-2 * time.Hour),
			EndsAt:        now.Add(-1 * time.Hour),
			AllowSelfMark: &allowSelf,
			SelfMarkCode:  nullable.NewNullableWithValue("SECRET99"),
		},
	}))
	s2 := decode[generated.AttendanceSession](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   attendancePath(created.Activity.Id, "sessions"),
		token:  c.teacher.token,
		body: generated.CreateAttendanceSessionRequest{
			Title:    &t2Title,
			StartsAt: now.Add(-30 * time.Minute),
			EndsAt:   now.Add(30 * time.Minute),
		},
	}))
	s3 := decode[generated.AttendanceSession](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   attendancePath(created.Activity.Id, "sessions"),
		token:  c.teacher.token,
		body: generated.CreateAttendanceSessionRequest{
			Title:    &t3Title,
			StartsAt: now.Add(2 * time.Hour),
			EndsAt:   now.Add(3 * time.Hour),
		},
	}))

	// Update s1 title and soft-delete s3.
	updatedTitle := "Pertemuan 1 - Pembukaan"
	s1 = decode[generated.AttendanceSession](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPatch,
		path:   attendanceSessionPath(s1.Id),
		token:  c.teacher.token,
		body:   generated.UpdateAttendanceSessionRequest{Title: &updatedTitle},
	}))
	if s1.Title != updatedTitle {
		t.Fatalf("updated title = %q, want %q", s1.Title, updatedTitle)
	}
	it.expect(t, http.StatusNoContent, call{
		method: http.MethodDelete, path: attendanceSessionPath(s3.Id), token: c.teacher.token,
	})

	// Student sees 2 active sessions, requires_code=true on s1, and NEVER sees self_mark_code.
	studentSessions := decode[generated.AttendanceSessionList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: attendancePath(created.Activity.Id, "sessions"), token: c.student.token,
	}))
	if len(studentSessions.Items) != 2 || studentSessions.CanManage {
		t.Fatalf("student session list = %+v", studentSessions)
	}
	if !studentSessions.Items[0].RequiresCode || !studentSessions.Items[0].SelfMarkCode.IsNull() {
		t.Fatalf("student saw self_mark_code or wrong requires_code: %+v", studentSessions.Items[0])
	}

	// Teacher takes bulk roll-call on s1 and s2.
	remarkPresent := "Hadir tepat waktu"
	remarkAbsent := "Tanpa keterangan"
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut,
		path:   attendanceSessionPath(s1.Id, "records"),
		token:  c.teacher.token,
		body: generated.PutAttendanceRecordsRequest{
			Records: []generated.PutAttendanceRecordItem{
				{UserId: c.student.ID, Status: generated.AttendanceStatusPresent, Remarks: &remarkPresent},
				{UserId: classmate.ID, Status: generated.AttendanceStatusAbsent, Remarks: &remarkAbsent},
			},
		},
	})
	roll2 := decode[generated.AttendanceSessionRecords](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPut,
		path:   attendanceSessionPath(s2.Id, "records"),
		token:  c.teacher.token,
		body: generated.PutAttendanceRecordsRequest{
			Records: []generated.PutAttendanceRecordItem{
				{UserId: c.student.ID, Status: generated.AttendanceStatusLate},
				{UserId: classmate.ID, Status: generated.AttendanceStatusExcused},
			},
		},
	}))
	if len(roll2.Items) != 2 {
		t.Fatalf("roll2 roster len = %d, want 2", len(roll2.Items))
	}

	// Section deletion is blocked while the attendance activity is live.
	wantCode(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodDelete, path: coursePath(c.course.Id, "sections", c.week.Id.String()), token: c.teacher.token,
	}), course.CodeSectionNotEmpty)

	// Summary: teacher sees both students with exact percentages; student sees only self.
	teacherSum := decode[generated.AttendanceSummary](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: attendancePath(created.Activity.Id, "summary"), token: c.teacher.token,
	}))
	if teacherSum.TotalSessions != 2 || len(teacherSum.Students) != 2 {
		t.Fatalf("teacher summary = %+v", teacherSum)
	}
	byID := map[uuid.UUID]generated.AttendanceStudentSummary{}
	for _, st := range teacherSum.Students {
		byID[st.UserId] = st
	}
	if byID[c.student.ID].AttendanceRate != 100 || byID[c.student.ID].PresentCount != 1 || byID[c.student.ID].LateCount != 1 {
		t.Fatalf("student summary = %+v", byID[c.student.ID])
	}
	if byID[classmate.ID].AttendanceRate != 50 || byID[classmate.ID].ExcusedCount != 1 || byID[classmate.ID].AbsentCount != 1 {
		t.Fatalf("classmate summary = %+v", byID[classmate.ID])
	}

	studentSum := decode[generated.AttendanceSummary](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: attendancePath(created.Activity.Id, "summary"), token: c.student.token,
	}))
	if len(studentSum.Students) != 1 || studentSum.Students[0].UserId != c.student.ID {
		t.Fatalf("student saw other students in summary: %+v", studentSum.Students)
	}

	// CSV export: student forbidden, teacher gets UTF-8 BOM CSV with formula escaping.
	it.expect(t, http.StatusForbidden, call{
		method: http.MethodGet, path: attendancePath(created.Activity.Id, "export"), token: c.student.token,
	})
	csvReply := it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: attendancePath(created.Activity.Id, "export"), token: c.teacher.token,
	})
	csvOut := string(csvReply.body)
	if !strings.HasPrefix(csvOut, "\xef\xbb\xbf") {
		t.Error("attendance CSV missing UTF-8 BOM")
	}
	if !strings.Contains(csvOut, "'=Pertemuan 2") {
		t.Errorf("attendance CSV did not neutralize formula session title:\n%s", csvOut)
	}

	// Once the attendance activity is deleted its section can go, and the
	// attendance records stay.
	it.expect(t, http.StatusNoContent, call{
		method: http.MethodDelete, path: activityPath(created.Activity.Id), token: c.teacher.token,
	})
	it.expect(t, http.StatusNoContent, call{
		method: http.MethodDelete, path: coursePath(c.course.Id, "sections", c.week.Id.String()), token: c.teacher.token,
	})
	if n := it.countRows(t, `SELECT COUNT(*) FROM attendance_records AS r
		JOIN attendance_sessions AS s ON s.id = r.session_id
		WHERE s.activity_id = $1`, created.Activity.Id); n == 0 {
		t.Error("deleting the section removed the attendance records")
	}
}

func TestIntegrationAttendanceSelfMarkAndRateLimit(t *testing.T) {
	t.Parallel()
	it := newIntegration(t, nil)
	c := newClassroom(t, it)
	classmate := it.enrolStudent(t, c)

	created := decode[generated.AttendanceActivity](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   coursePath(c.course.Id, "sections", c.week.Id.String(), "attendance"),
		token:  c.teacher.token,
		body:   generated.CreateAttendanceRequest{Title: "Presensi Mandiri"},
	}))

	now := time.Now().UTC().Truncate(time.Second)
	allowTrue := true
	allowFalse := false

	activeSession := decode[generated.AttendanceSession](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   attendancePath(created.Activity.Id, "sessions"),
		token:  c.teacher.token,
		body: generated.CreateAttendanceSessionRequest{
			StartsAt:      now.Add(-15 * time.Minute),
			EndsAt:        now.Add(45 * time.Minute),
			AllowSelfMark: &allowTrue,
			SelfMarkCode:  nullable.NewNullableWithValue("849201"),
		},
	}))
	futureSession := decode[generated.AttendanceSession](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   attendancePath(created.Activity.Id, "sessions"),
		token:  c.teacher.token,
		body: generated.CreateAttendanceSessionRequest{
			StartsAt:      now.Add(1 * time.Hour),
			EndsAt:        now.Add(2 * time.Hour),
			AllowSelfMark: &allowTrue,
		},
	}))
	disabledSession := decode[generated.AttendanceSession](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost,
		path:   attendancePath(created.Activity.Id, "sessions"),
		token:  c.teacher.token,
		body: generated.CreateAttendanceSessionRequest{
			StartsAt:      now.Add(-15 * time.Minute),
			EndsAt:        now.Add(45 * time.Minute),
			AllowSelfMark: &allowFalse,
		},
	}))

	// Outside window & disabled self-mark rejected.
	wantCode(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodPost, path: attendanceSessionPath(futureSession.Id, "self-mark"), token: c.student.token,
		body: generated.SelfMarkAttendanceRequest{},
	}), "attendance_self_mark_closed")
	wantCode(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodPost, path: attendanceSessionPath(disabledSession.Id, "self-mark"), token: c.student.token,
		body: generated.SelfMarkAttendanceRequest{},
	}), "attendance_self_mark_disabled")

	// Wrong PIN rejected with 403 invalid_attendance_code.
	wrongCode := "000000"
	wantCode(t, it.expect(t, http.StatusForbidden, call{
		method: http.MethodPost, path: attendanceSessionPath(activeSession.Id, "self-mark"), token: c.student.token,
		body: generated.SelfMarkAttendanceRequest{Code: &wrongCode},
	}), "invalid_attendance_code")

	// Correct PIN records present & self_marked=true.
	rightCode := "849201"
	rec := decode[generated.AttendanceRecord](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPost, path: attendanceSessionPath(activeSession.Id, "self-mark"), token: c.student.token,
		body: generated.SelfMarkAttendanceRequest{Code: &rightCode},
	}))
	if rec.Status != generated.AttendanceStatusPresent || !rec.SelfMarked || rec.UserId != c.student.ID {
		t.Fatalf("unexpected self-mark record: %+v", rec)
	}

	// Duplicate self-mark rejected with 409 attendance_already_marked.
	wantCode(t, it.expect(t, http.StatusConflict, call{
		method: http.MethodPost, path: attendanceSessionPath(activeSession.Id, "self-mark"), token: c.student.token,
		body: generated.SelfMarkAttendanceRequest{Code: &rightCode},
	}), "attendance_already_marked")

	// Rate limit protects PIN brute-force on self-mark.
	for range it.limits.AttendanceSelfMark.Limit {
		it.expect(t, http.StatusForbidden, call{
			method: http.MethodPost, path: attendanceSessionPath(activeSession.Id, "self-mark"), token: classmate.token,
			body: generated.SelfMarkAttendanceRequest{Code: &wrongCode},
		})
	}
	wantRateLimited(t, it.expect(t, http.StatusTooManyRequests, call{
		method: http.MethodPost, path: attendanceSessionPath(activeSession.Id, "self-mark"), token: classmate.token,
		body: generated.SelfMarkAttendanceRequest{Code: &rightCode},
	}))
}
