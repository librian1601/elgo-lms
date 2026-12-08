package assignment

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// fakeStore keeps one assignment. Methods the tests do not reach are left to the
// nil embedded interface.
type fakeStore struct {
	Store

	settings    Settings
	submissions map[uuid.UUID]Submission // by user
	createErr   error
	commitErr   error
	// beforeTx simulates what another request commits first.
	beforeTx func()
}

func (f *fakeStore) InTx(_ context.Context, fn func(Querier) error) error {
	if f.beforeTx != nil {
		f.beforeTx()
	}
	snapshot, settings := maps.Clone(f.submissions), f.settings
	err := fn(f)
	if err == nil {
		err = f.commitErr
	}
	if err != nil {
		f.submissions, f.settings = snapshot, settings
	}
	return err
}

func (f *fakeStore) GetAssignment(context.Context, uuid.UUID) (Settings, error) {
	return f.settings, nil
}

func (f *fakeStore) LockAssignmentForShare(context.Context, uuid.UUID) (Settings, error) {
	return f.settings, nil
}

func (f *fakeStore) LockAssignmentForUpdate(context.Context, uuid.UUID) (Settings, error) {
	return f.settings, nil
}

func (f *fakeStore) UpdateAssignment(_ context.Context, settings Settings) (Settings, error) {
	f.settings = settings
	return settings, nil
}

func (f *fakeStore) LockSubmissionSlot(context.Context, uuid.UUID, uuid.UUID) error { return nil }

func (f *fakeStore) GetSubmissionByUser(_ context.Context, _, userID uuid.UUID) (Submission, error) {
	if submission, ok := f.submissions[userID]; ok {
		return submission, nil
	}
	return Submission{}, apperr.ErrNotFound
}

func (f *fakeStore) LockSubmissionByUser(ctx context.Context, assignmentID, userID uuid.UUID) (Submission, error) {
	return f.GetSubmissionByUser(ctx, assignmentID, userID)
}

func (f *fakeStore) LockSubmission(_ context.Context, _, submissionID uuid.UUID) (Submission, error) {
	for _, submission := range f.submissions {
		if submission.ID == submissionID {
			return submission, nil
		}
	}
	return Submission{}, apperr.ErrNotFound
}

func (f *fakeStore) CreateSubmission(_ context.Context, submission Submission) (Submission, error) {
	if f.createErr != nil {
		return Submission{}, f.createErr
	}
	submission.Status = StatusSubmitted
	f.submissions[submission.UserID] = submission
	return submission, nil
}

func (f *fakeStore) ReplaceSubmission(ctx context.Context, submission Submission) (Submission, error) {
	return f.CreateSubmission(ctx, submission)
}

func (f *fakeStore) GradeSubmission(_ context.Context, submission Submission) (Submission, error) {
	submission.Status = StatusGraded
	f.submissions[submission.UserID] = submission
	return submission, nil
}

func (f *fakeStore) HighestScore(context.Context, uuid.UUID) (float64, error) {
	highest := 0.0
	for _, submission := range f.submissions {
		if submission.Score != nil {
			highest = max(highest, *submission.Score)
		}
	}
	return highest, nil
}

type fakeActivities struct {
	Activities

	activity Activity
	readers  map[uuid.UUID]bool
}

func (f fakeActivities) Find(_ context.Context, id uuid.UUID) (Activity, error) {
	if id != f.activity.ID {
		return Activity{}, apperr.ErrNotFound
	}
	return f.activity, nil
}

func (f fakeActivities) View(ctx context.Context, userID, id uuid.UUID) (Activity, error) {
	if !f.readers[userID] {
		return Activity{}, apperr.ErrForbidden
	}
	return f.Find(ctx, id)
}

type fakeEnrolments map[uuid.UUID]bool

func (f fakeEnrolments) ActivelyEnrolled(_ context.Context, _, userID uuid.UUID) (bool, error) {
	return f[userID], nil
}

type fakeDirectory struct{}

func (fakeDirectory) Participants(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]Participant, error) {
	users := map[uuid.UUID]Participant{}
	for _, id := range ids {
		users[id] = Participant{ID: id, Username: "u"}
	}
	return users, nil
}

// fakeAuthorizer holds capability -> users.
type fakeAuthorizer map[string]map[uuid.UUID]bool

func (f fakeAuthorizer) Can(_ context.Context, userID uuid.UUID, capability string, _ rbac.ContextType, _ *uuid.UUID) (bool, error) {
	return f[capability][userID], nil
}

type fakeFiles struct{ objects map[string]string }

func (f fakeFiles) Put(_ context.Context, key string, r io.Reader, _ int64, _ string) (storage.ObjectInfo, error) {
	content, err := io.ReadAll(r)
	f.objects[key] = string(content)
	return storage.ObjectInfo{Key: key}, err
}

func (f fakeFiles) Delete(_ context.Context, key string) error {
	delete(f.objects, key)
	return nil
}

func (f fakeFiles) SignDownloadURL(key, _ string, _ time.Duration) (string, error) {
	return "/signed/" + key, nil
}

type recorder struct{ events []eventbus.Event }

func (r *recorder) PublishAsync(_ context.Context, event eventbus.Event) error {
	r.events = append(r.events, event)
	return nil
}

type fixture struct {
	store      *fakeStore
	files      fakeFiles
	published  *recorder
	activities fakeActivities
	service    *Service

	id                        uuid.UUID
	student, teacher          uuid.UUID
	unenrolled, withoutSubmit uuid.UUID
	now                       time.Time
}

func newFixture() *fixture {
	f := &fixture{
		id: uuid.New(), student: uuid.New(), teacher: uuid.New(), unenrolled: uuid.New(), withoutSubmit: uuid.New(),
		files: fakeFiles{objects: map[string]string{}}, published: &recorder{},
		now: time.Date(2026, 12, 8, 9, 0, 0, 0, time.UTC),
	}
	f.store = &fakeStore{
		submissions: map[uuid.UUID]Submission{},
		settings: Settings{
			ActivityID: f.id, SubmissionType: TypeBoth, MaxScore: 100, AllowLate: true, MaxFileSizeBytes: 1024,
		},
	}
	f.activities = fakeActivities{
		activity: Activity{ID: f.id, CourseID: uuid.New(), Kind: kindAssignment, Title: "Essay", IsVisible: true},
		readers:  map[uuid.UUID]bool{f.student: true, f.teacher: true, f.unenrolled: true, f.withoutSubmit: true},
	}
	f.service = NewService(Dependencies{
		Store: f.store, Activities: f.activities, Directory: fakeDirectory{},
		Enrolments: fakeEnrolments{f.student: true, f.withoutSubmit: true},
		Authorizer: fakeAuthorizer{
			CapSubmit: {f.student: true, f.unenrolled: true},
			CapGrade:  {f.teacher: true}, CapActivityManage: {f.teacher: true},
		},
		Files: f.files, Publisher: f.published, Logger: slog.New(slog.DiscardHandler),
	})
	f.service.now = func() time.Time { return f.now }
	return f
}

func fileWork(content string) Work {
	return Work{File: &Upload{FileName: "essay.pdf", Size: int64(len(content)), Content: strings.NewReader(content)}}
}

func (f *fixture) submit(t *testing.T, work Work) SubmissionDetail {
	t.Helper()
	detail, err := f.service.Submit(t.Context(), f.student, f.id, work)
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	return detail
}

func (f *fixture) stored() []string { return slices.Sorted(maps.Values(f.files.objects)) }

func TestSubmitAndResubmit(t *testing.T) {
	t.Parallel()
	f := newFixture()

	first := f.submit(t, fileWork("one"))
	if first.IsLate || !first.SubmittedAt.Equal(f.now) || first.DownloadURL == "" || *first.MimeType != "application/pdf" ||
		!slices.Equal(f.stored(), []string{"one"}) {
		t.Fatalf("first = %+v, files = %v", first, f.stored())
	}

	due := f.now.Add(time.Hour)
	f.store.settings.DueAt = &due
	f.now = due.Add(time.Minute)
	second := f.submit(t, fileWork("two"))
	if second.ID != first.ID || !second.IsLate || !slices.Equal(f.stored(), []string{"two"}) {
		t.Errorf("second = %+v, files = %v: want the same row, late, and only the new file", second, f.stored())
	}

	// Submitting replaces all of it: text without a file drops the file.
	third := f.submit(t, Work{Text: "words"})
	if third.StorageKey != nil || third.DownloadURL != "" || len(f.stored()) != 0 {
		t.Errorf("third = %+v, files = %v", third, f.stored())
	}
	if len(f.published.events) != 3 || f.published.events[2].EventName() != EventAssignmentSubmitted {
		t.Errorf("events = %+v", f.published.events)
	}
}

func TestSubmitRefused(t *testing.T) {
	t.Parallel()
	score := 50.0
	tests := map[string]struct {
		arrange func(*fixture)
		user    func(*fixture) uuid.UUID
		want    error
		code    string
	}{
		"not a reader":      {user: func(*fixture) uuid.UUID { return uuid.New() }, want: apperr.ErrForbidden},
		"no capability":     {user: func(f *fixture) uuid.UUID { return f.withoutSubmit }, want: apperr.ErrForbidden},
		"not enrolled":      {user: func(f *fixture) uuid.UUID { return f.unenrolled }, want: apperr.ErrForbidden},
		"not an assignment": {arrange: func(f *fixture) { f.activities.activity.Kind = "page" }, want: apperr.ErrNotFound},
		"graded": {
			arrange: func(f *fixture) {
				f.store.submissions[f.student] = Submission{ID: uuid.New(), Status: StatusGraded, Score: &score}
			},
			want: apperr.ErrConflict, code: CodeSubmissionGraded,
		},
		"past due": {
			arrange: func(f *fixture) {
				due := f.now.Add(-time.Hour)
				f.store.settings.DueAt, f.store.settings.AllowLate = &due, false
			},
			want: apperr.ErrConflict, code: CodeSubmissionsClosed,
		},
		"past the cutoff": {
			arrange: func(f *fixture) {
				cutoff := f.now.Add(-time.Second)
				f.store.settings.LateCutoffAt = &cutoff
			},
			want: apperr.ErrConflict, code: CodeSubmissionsClosed,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture()
			user := f.student
			if tt.user != nil {
				user = tt.user(f)
			}
			if tt.arrange != nil {
				tt.arrange(f)
				// The fixture copies the activity into the service.
				f.service.activities = f.activities
			}
			before := maps.Clone(f.store.submissions)

			_, err := f.service.Submit(t.Context(), user, f.id, fileWork("x"))
			if !errors.Is(err, tt.want) || conflictCode(err) != tt.code {
				t.Errorf("Submit = %v, want %v %q", err, tt.want, tt.code)
			}
			if err := f.service.CheckSubmission(t.Context(), user, f.id); !errors.Is(err, tt.want) {
				t.Errorf("CheckSubmission = %v", err)
			}
			if len(f.files.objects) != 0 || !maps.Equal(before, f.store.submissions) || len(f.published.events) != 0 {
				t.Errorf("a refused submission left files %v, rows or events", f.stored())
			}
		})
	}
}

// A grade or a deadline that arrives while the file is uploading still counts,
// and the upload does not stay behind.
func TestSubmitRacesAreCaught(t *testing.T) {
	t.Parallel()
	score := 10.0
	for name, tt := range map[string]struct {
		meanwhile func(*fixture)
		code      string
	}{
		"graded": {func(f *fixture) {
			graded := f.store.submissions[f.student]
			graded.Status, graded.Score = StatusGraded, &score
			f.store.submissions[f.student] = graded
		}, CodeSubmissionGraded},
		"deadline passed": {func(f *fixture) { f.now = f.now.Add(2 * time.Hour) }, CodeSubmissionsClosed},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture()
			due := f.now.Add(time.Hour)
			f.store.settings.DueAt, f.store.settings.AllowLate = &due, false
			f.submit(t, fileWork("original"))

			f.store.beforeTx = func() { tt.meanwhile(f) }
			_, err := f.service.Submit(t.Context(), f.student, f.id, fileWork("replacement"))
			if conflictCode(err) != tt.code {
				t.Errorf("Submit = %v, want %s", err, tt.code)
			}
			if !slices.Equal(f.stored(), []string{"original"}) {
				t.Errorf("files = %v, want the original only", f.stored())
			}
		})
	}
}

func TestSubmitCleansUpWhenSavingFails(t *testing.T) {
	t.Parallel()
	for name, arrange := range map[string]func(*fakeStore){
		"insert fails": func(s *fakeStore) { s.createErr = errors.New("boom") },
		"commit fails": func(s *fakeStore) { s.commitErr = errors.New("boom") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture()
			arrange(f.store)
			if _, err := f.service.Submit(t.Context(), f.student, f.id, fileWork("x")); err == nil {
				t.Fatal("Submit succeeded")
			}
			if len(f.files.objects) != 0 || len(f.published.events) != 0 {
				t.Errorf("files = %v, events = %v", f.stored(), f.published.events)
			}
		})
	}
}

func TestGradeSubmission(t *testing.T) {
	t.Parallel()
	f := newFixture()
	f.store.settings.MaxScore = 40
	submitted := f.submit(t, Work{Text: "words"})
	f.published.events = nil

	grade := func(user uuid.UUID, g Grade) (SubmissionDetail, error) {
		return f.service.GradeSubmission(t.Context(), user, f.id, submitted.ID, g)
	}
	if _, err := grade(f.student, Grade{Score: 40}); !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("student grading = %v", err)
	}
	for _, score := range []float64{-1, 40.01} {
		if _, err := grade(f.teacher, Grade{Score: score}); invalidField(err) != "score" {
			t.Errorf("score %v = %v", score, err)
		}
	}
	stale := submitted.SubmittedAt.Add(-time.Minute)
	if _, err := grade(f.teacher, Grade{Score: 1, SubmittedAt: &stale}); conflictCode(err) != CodeSubmissionChanged {
		t.Errorf("stale grade = %v", err)
	}
	if _, err := f.service.GradeSubmission(t.Context(), f.teacher, f.id, uuid.New(), Grade{Score: 1}); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("unknown submission = %v", err)
	}
	if len(f.published.events) != 0 {
		t.Fatalf("events = %v", f.published.events)
	}

	graded, err := grade(f.teacher, Grade{Score: 40, Feedback: "good", SubmittedAt: &submitted.SubmittedAt})
	if err != nil || graded.Status != StatusGraded || *graded.Score != 40 || graded.User == nil {
		t.Fatalf("grade = %+v, %v", graded, err)
	}
	want := AssignmentGraded{
		CourseID: f.activities.activity.CourseID, ActivityID: f.id, SubmissionID: submitted.ID,
		UserID: f.student, Title: "Essay", Score: 40, MaxScore: 40, GradedBy: f.teacher, GradedAt: f.now,
	}
	if len(f.published.events) != 1 || f.published.events[0] != want {
		t.Errorf("events = %+v, want %+v", f.published.events, want)
	}

	// Graded work cannot be overwritten, but the grade can be corrected.
	if _, err = f.service.Submit(t.Context(), f.student, f.id, Work{Text: "again"}); conflictCode(err) != CodeSubmissionGraded {
		t.Errorf("resubmit = %v", err)
	}
	if again, regradeErr := grade(f.teacher, Grade{Score: 12.5}); regradeErr != nil || *again.Score != 12.5 || again.Feedback != "" {
		t.Errorf("regrade = %+v, %v", again, regradeErr)
	}

	// The maximum cannot drop below a score already given.
	tooLow, enough := 12.0, 12.5
	if _, err = f.service.Update(t.Context(), f.teacher, f.id, Changes{MaxScore: &tooLow}); invalidField(err) != "max_score" {
		t.Errorf("lower maximum = %v", err)
	}
	if _, err = f.service.Update(t.Context(), f.teacher, f.id, Changes{MaxScore: &enough}); err != nil {
		t.Errorf("maximum equal to the highest score = %v", err)
	}
}

func TestUpdateDeadlines(t *testing.T) {
	t.Parallel()
	f := newFixture()
	due := f.now.Add(time.Hour)
	cutoff := due.Add(time.Hour)
	update := func(changes Changes) (Detail, error) {
		return f.service.Update(t.Context(), f.teacher, f.id, changes)
	}

	detail, err := update(Changes{
		DueAt: OptionalTime{Set: true, Value: &due}, LateCutoffAt: OptionalTime{Set: true, Value: &cutoff},
	})
	if err != nil || !detail.Settings.DueAt.Equal(due) || !detail.Settings.LateCutoffAt.Equal(cutoff) {
		t.Fatalf("set = %+v, %v", detail.Settings, err)
	}
	// Moving only the due date past the stored cutoff is refused.
	later := cutoff.Add(time.Second)
	if _, err = update(Changes{DueAt: OptionalTime{Set: true, Value: &later}}); invalidField(err) != "late_cutoff_at" {
		t.Errorf("due after cutoff = %v", err)
	}
	// Null removes a deadline; an omitted one stays.
	detail, err = update(Changes{LateCutoffAt: OptionalTime{Set: true}})
	if err != nil || detail.Settings.LateCutoffAt != nil || detail.Settings.DueAt == nil {
		t.Errorf("remove cutoff = %+v, %v", detail.Settings, err)
	}
	if _, err = f.service.Update(t.Context(), f.student, f.id, Changes{}); !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("student update = %v", err)
	}
}
