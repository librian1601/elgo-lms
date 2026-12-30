package gradebook

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/modules/assignment"
	"github.com/librian1601/elgo-lms/backend/internal/modules/lesson"
	"github.com/librian1601/elgo-lms/backend/internal/modules/quiz"
	"github.com/librian1601/elgo-lms/backend/internal/modules/scorm"
	"github.com/librian1601/elgo-lms/backend/internal/modules/workshop"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
)

var base = time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)

func at(minutes int) time.Time { return base.Add(time.Duration(minutes) * time.Minute) }

func (f fixture) grade(sourceType string, activityID, recordID, userID uuid.UUID, score, maxScore float64, gradedAt time.Time) Grade {
	return Grade{
		SourceType: sourceType, CourseID: f.course, ActivityID: activityID, RecordID: recordID,
		UserID: userID, Title: "Tugas 1", Score: score, MaxScore: maxScore, GradedAt: gradedAt,
	}
}

func (f fixture) record(t *testing.T, g Grade) {
	t.Helper()
	if err := f.service.RecordGrade(t.Context(), g); err != nil {
		t.Fatalf("RecordGrade: %v", err)
	}
}

func (f fixture) itemOf(t *testing.T, sourceType string, activityID uuid.UUID) Item {
	t.Helper()
	item, err := f.store.FindSourceItem(t.Context(), sourceType, activityID)
	if err != nil {
		t.Fatalf("item of %s: %v", activityID, err)
	}
	return item
}

func (f fixture) rawScore(t *testing.T, itemID, userID uuid.UUID) *float64 {
	t.Helper()
	entry, ok := f.store.entry(itemID, userID)
	if !ok {
		t.Fatalf("no entry for item %s and user %s", itemID, userID)
	}
	return entry.RawScore
}

func wantScore(t *testing.T, label string, got *float64, want float64) {
	t.Helper()
	if got == nil || *got != want {
		t.Errorf("%s = %v, want %v", label, show(got), want)
	}
}

func TestRecordGradeIgnoresOutdatedGrades(t *testing.T) {
	t.Parallel()
	f := newFixture()
	activityID, submission := f.newActivity(), uuid.New()

	// Delivered out of order: the newer grade first.
	f.record(t, f.grade(SourceAssignment, activityID, submission, f.student, 80, 100, at(20)))
	f.record(t, f.grade(SourceAssignment, activityID, submission, f.student, 50, 100, at(10)))
	item := f.itemOf(t, SourceAssignment, activityID)
	wantScore(t, "raw after an outdated grade", f.rawScore(t, item.ID, f.student), 80)

	// Delivered again: idempotent.
	f.record(t, f.grade(SourceAssignment, activityID, submission, f.student, 80, 100, at(20)))
	wantScore(t, "raw after a repeated grade", f.rawScore(t, item.ID, f.student), 80)

	// A regrade replaces the grade, also downwards.
	f.record(t, f.grade(SourceAssignment, activityID, submission, f.student, 65.5, 100, at(30)))
	wantScore(t, "raw after a regrade", f.rawScore(t, item.ID, f.student), 65.5)
	entry, _ := f.store.entry(item.ID, f.student)
	if entry.SourceGradedAt == nil || !entry.SourceGradedAt.Equal(at(30)) {
		t.Errorf("source_graded_at = %v, want %v", entry.SourceGradedAt, at(30))
	}
}

func TestSetEntryAnnouncesChangedOverrides(t *testing.T) {
	t.Parallel()
	f := newFixture()
	activityID := f.newActivity()
	f.record(t, f.grade(SourceAssignment, activityID, uuid.New(), f.student, 60, 100, at(1)))
	item := f.itemOf(t, SourceAssignment, activityID)

	for _, override := range []Override{
		{Score: ptr(95.0)},
		{Score: ptr(95.0), Feedback: "Bagus"}, // only the feedback changes
		{Score: ptr(80.0)},
		{},
		{Feedback: "Tanpa nilai pengganti"},
	} {
		if _, _, err := f.service.SetEntry(t.Context(), f.teacher, item.ID, f.student, override); err != nil {
			t.Fatalf("SetEntry(%+v): %v", override, err)
		}
	}

	want := []struct{ previous, override *float64 }{{nil, ptr(95.0)}, {ptr(95.0), ptr(80.0)}, {ptr(80.0), nil}}
	if len(f.publisher.events) != len(want) {
		t.Fatalf("events = %+v, want %d", f.publisher.events, len(want))
	}
	for i, published := range f.publisher.events {
		event, ok := published.(GradeOverridden)
		if !ok || event.EventName() != EventGradeOverridden || event.CourseID != f.course || event.ItemID != item.ID ||
			event.UserID != f.student || event.ActorID != f.teacher || event.MaxScore != 100 || event.OccurredAt.IsZero() ||
			!sameScore(event.RawScore, ptr(60.0)) ||
			!sameScore(event.PreviousOverride, want[i].previous) || !sameScore(event.OverrideScore, want[i].override) {
			t.Errorf("event %d = %+v, want %+v", i, published, want[i])
		}
	}
}

func TestRecordGradeKeepsOverride(t *testing.T) {
	t.Parallel()
	f := newFixture()
	activityID, submission := f.newActivity(), uuid.New()
	f.record(t, f.grade(SourceAssignment, activityID, submission, f.student, 60, 100, at(1)))
	item := f.itemOf(t, SourceAssignment, activityID)

	if _, _, err := f.service.SetEntry(t.Context(), f.teacher, item.ID, f.student,
		Override{Score: ptr(95.0), Feedback: "Bagus"}); err != nil {
		t.Fatalf("SetEntry: %v", err)
	}
	f.record(t, f.grade(SourceAssignment, activityID, submission, f.student, 70, 100, at(2)))

	entry, _ := f.store.entry(item.ID, f.student)
	wantScore(t, "raw", entry.RawScore, 70)
	wantScore(t, "override", entry.OverrideScore, 95)
	wantScore(t, "effective", entry.Score(), 95)
	if entry.Feedback != "Bagus" || entry.OverriddenBy == nil || *entry.OverriddenBy != f.teacher {
		t.Errorf("entry = %+v, want the teacher's feedback and override kept", entry)
	}

	// Removing the override returns to the score of the assignment.
	cleared, _, err := f.service.SetEntry(t.Context(), f.teacher, item.ID, f.student, Override{})
	if err != nil {
		t.Fatalf("SetEntry: %v", err)
	}
	wantScore(t, "effective without override", cleared.Score(), 70)
	if cleared.OverriddenAt != nil || cleared.OverriddenBy != nil || cleared.Feedback != "" {
		t.Errorf("cleared = %+v", cleared)
	}
}

func TestRecordGradeQuizTakesTheBestAttempt(t *testing.T) {
	t.Parallel()
	f := newFixture()
	quizID, first, second := f.newActivity(), uuid.New(), uuid.New()

	f.record(t, f.grade(SourceQuiz, quizID, first, f.student, 7, 10, at(10)))
	f.record(t, f.grade(SourceQuiz, quizID, second, f.student, 9, 10, at(20)))
	item := f.itemOf(t, SourceQuiz, quizID)
	wantScore(t, "best of 70% and 90%", f.rawScore(t, item.ID, f.student), 9)

	// A late, outdated grade of the first attempt changes nothing.
	f.record(t, f.grade(SourceQuiz, quizID, first, f.student, 10, 10, at(5)))
	wantScore(t, "after an outdated grade", f.rawScore(t, item.ID, f.student), 9)

	// The best attempt regraded downwards: the other attempt is now the best.
	f.record(t, f.grade(SourceQuiz, quizID, second, f.student, 4, 10, at(30)))
	wantScore(t, "after a regrade of the best attempt", f.rawScore(t, item.ID, f.student), 7)

	// Attempts of another student stay apart.
	f.record(t, f.grade(SourceQuiz, quizID, uuid.New(), f.other, 2, 10, at(40)))
	wantScore(t, "the other student", f.rawScore(t, item.ID, f.other), 2)
	wantScore(t, "the student", f.rawScore(t, item.ID, f.student), 7)
}

func TestRecordGradeReplaceSources(t *testing.T) {
	t.Parallel()
	f := newFixture()
	quizID, first, second := f.newActivity(), uuid.New(), uuid.New()

	g1 := f.grade(SourceQuiz, quizID, first, f.student, 100, 100, at(10))
	g1.ReplaceSources = true
	f.record(t, g1)
	item := f.itemOf(t, SourceQuiz, quizID)
	wantScore(t, "initial aggregate", f.rawScore(t, item.ID, f.student), 100)

	// Switching grading_method (e.g. highest -> average/last) replaces prior source rows even when score lowers.
	g2 := f.grade(SourceQuiz, quizID, second, f.student, 62.5, 100, at(20))
	g2.ReplaceSources = true
	f.record(t, g2)
	wantScore(t, "replaced lower aggregate", f.rawScore(t, item.ID, f.student), 62.5)

	// A stale out-of-order aggregate event (earlier graded_at) must be ignored.
	stale := f.grade(SourceQuiz, quizID, first, f.student, 95, 100, at(15))
	stale.ReplaceSources = true
	f.record(t, stale)
	wantScore(t, "stale aggregate ignored", f.rawScore(t, item.ID, f.student), 62.5)
}

func TestRecordGradeScalesToTheItem(t *testing.T) {
	t.Parallel()
	f := newFixture()
	quizID := f.newActivity()
	// The first grade creates the item with its maximum.
	f.record(t, f.grade(SourceQuiz, quizID, uuid.New(), f.other, 100, 100, at(1)))
	// An attempt started before the quiz's maximum changed to 50.
	f.record(t, f.grade(SourceQuiz, quizID, uuid.New(), f.student, 40, 50, at(2)))
	item := f.itemOf(t, SourceQuiz, quizID)
	if item.MaxScore != 100 {
		t.Fatalf("max score = %v, want 100", item.MaxScore)
	}
	wantScore(t, "40 of 50 on a scale of 100", f.rawScore(t, item.ID, f.student), 80)
}

func TestRecordGradeConcurrently(t *testing.T) {
	t.Parallel()
	f := newFixture()
	quizID := f.newActivity()
	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for i := range 20 {
		wg.Go(func() {
			g := f.grade(SourceQuiz, quizID, uuid.New(), f.student, float64(i), 20, at(i))
			if err := f.service.RecordGrade(context.Background(), g); err != nil {
				errs <- err
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("RecordGrade: %v", err)
	}
	items, err := f.store.ListItems(t.Context(), f.course)
	if err != nil || len(items) != 1 {
		t.Fatalf("items = %v (%v), want one item for the quiz", items, err)
	}
	wantScore(t, "best of 20 attempts", f.rawScore(t, items[0].ID, f.student), 19)
}

func TestRecordGradeOfADeletedActivity(t *testing.T) {
	t.Parallel()
	f := newFixture()
	gone := uuid.New() // never live
	f.record(t, f.grade(SourceAssignment, gone, uuid.New(), f.student, 80, 100, at(1)))
	if _, err := f.store.FindSourceItem(t.Context(), SourceAssignment, gone); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("item of a deleted activity: err = %v, want not found", err)
	}

	activityID := f.newActivity()
	f.record(t, f.grade(SourceAssignment, activityID, uuid.New(), f.student, 80, 100, at(1)))
	if err := f.service.RemoveSource(t.Context(), SourceAssignment, activityID); err != nil {
		t.Fatalf("RemoveSource: %v", err)
	}
	if items, err := f.store.ListItems(t.Context(), f.course); err != nil || len(items) != 0 {
		t.Errorf("items after removal = %v (%v)", items, err)
	}
}

func TestRecordGradeRejectsBrokenGrades(t *testing.T) {
	t.Parallel()
	f := newFixture()
	activityID := f.newActivity()
	for name, g := range map[string]Grade{
		"unknown source": f.grade("forum", activityID, uuid.New(), f.student, 1, 10, at(1)),
		"zero maximum":   f.grade(SourceQuiz, activityID, uuid.New(), f.student, 1, 0, at(1)),
		"negative score": f.grade(SourceQuiz, activityID, uuid.New(), f.student, -1, 10, at(1)),
		"no graded_at":   f.grade(SourceQuiz, activityID, uuid.New(), f.student, 1, 10, time.Time{}),
	} {
		if err := f.service.RecordGrade(t.Context(), g); err == nil {
			t.Errorf("%s: RecordGrade succeeded", name)
		}
	}
}

func TestSubscriberFollowsTheEvents(t *testing.T) {
	t.Parallel()
	f := newFixture()
	bus := eventbus.New(slog.New(slog.NewTextHandler(io.Discard, nil)))
	unsubscribe := f.service.Subscribe(bus)
	t.Cleanup(unsubscribe)
	ctx := t.Context()

	assignmentID, quizID := f.newActivity(), f.newActivity()
	events := []eventbus.Event{
		assignment.AssignmentCreated{CourseID: f.course, ActivityID: assignmentID, Title: "Esai", MaxScore: 50},
		assignment.AssignmentGraded{
			CourseID: f.course, ActivityID: assignmentID, SubmissionID: uuid.New(), UserID: f.student,
			Title: "Esai (revisi)", Score: 45, MaxScore: 50, GradedAt: at(1),
		},
		quiz.QuizGraded{
			CourseID: f.course, ActivityID: quizID, AttemptID: uuid.New(), UserID: f.student,
			Title: "Kuis 1", Score: 8, MaxScore: 10, GradedAt: at(2),
		},
	}
	for _, event := range events {
		if err := bus.Publish(ctx, event); err != nil {
			t.Fatalf("publish %s: %v", event.EventName(), err)
		}
	}

	essay := f.itemOf(t, SourceAssignment, assignmentID)
	if essay.Title != "Esai (revisi)" || essay.MaxScore != 50 {
		t.Errorf("assignment item = %+v, want the new title and a maximum of 50", essay)
	}
	wantScore(t, "assignment raw", f.rawScore(t, essay.ID, f.student), 45)
	wantScore(t, "quiz raw", f.rawScore(t, f.itemOf(t, SourceQuiz, quizID).ID, f.student), 8)

	// Deleting other kinds of activities leaves the gradebook alone.
	err := bus.Publish(ctx, activity.ActivityDeleted{Change: activity.Change{ActivityID: quizID, Kind: "page"}})
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	f.itemOf(t, SourceQuiz, quizID)
	err = bus.Publish(ctx, activity.ActivityDeleted{Change: activity.Change{ActivityID: quizID, Kind: "quiz"}})
	if err != nil {
		t.Fatalf("publish: %v", err)
	}
	if _, err = f.store.FindSourceItem(ctx, SourceQuiz, quizID); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("quiz item after activity.deleted: err = %v", err)
	}
}

func TestStudentViewHidesHiddenItems(t *testing.T) {
	t.Parallel()
	f := newFixture()
	visible, err := f.service.CreateItem(t.Context(), f.teacher, f.course, NewItem{Title: "Partisipasi"})
	if err != nil {
		t.Fatalf("CreateItem: %v", err)
	}
	secret, err := f.service.CreateItem(t.Context(), f.teacher, f.course,
		NewItem{Title: "UAS", IsHidden: ptr(true)})
	if err != nil {
		t.Fatalf("CreateItem: %v", err)
	}
	for item, score := range map[uuid.UUID]float64{visible.ID: 80, secret.ID: 20} {
		if _, _, err = f.service.SetEntry(t.Context(), f.teacher, item, f.student, Override{Score: ptr(score)}); err != nil {
			t.Fatalf("SetEntry: %v", err)
		}
	}

	view, err := f.service.MyGradebook(t.Context(), f.student, f.course)
	if err != nil {
		t.Fatalf("MyGradebook: %v", err)
	}
	if len(view.Items) != 1 || view.Items[0].ID != visible.ID {
		t.Errorf("items = %+v, want only the visible one", view.Items)
	}
	if _, leaked := view.Entries[secret.ID]; leaked {
		t.Error("the entry of a hidden item is shown")
	}
	wantScore(t, "student final", view.Result.FinalPercentage, 80)

	matrix, err := f.service.Matrix(t.Context(), f.teacher, f.course, nil)
	if err != nil {
		t.Fatalf("Matrix: %v", err)
	}
	if len(matrix.Items) != 2 || len(matrix.Students) != 2 {
		t.Fatalf("matrix has %d items and %d students, want 2 and 2", len(matrix.Items), len(matrix.Students))
	}
	// Sorted by name: Budi, then Sari. Hidden items do not count for teachers
	// either, so both see the same final grade.
	if matrix.Students[0].User.ID != f.other || matrix.Students[1].User.ID != f.student {
		t.Errorf("students out of order: %+v", matrix.Students)
	}
	wantScore(t, "teacher final", matrix.Students[1].Result.FinalPercentage, 80)
	if matrix.Students[0].Result.FinalPercentage != nil {
		t.Errorf("final of an ungraded student = %v, want none", show(matrix.Students[0].Result.FinalPercentage))
	}
}

func TestPermissions(t *testing.T) {
	t.Parallel()
	f := newFixture()
	ctx := t.Context()
	item, err := f.service.CreateItem(ctx, f.teacher, f.course, NewItem{Title: "Kuis lisan", MaxScore: ptr(10.0)})
	if err != nil {
		t.Fatalf("CreateItem: %v", err)
	}
	sourced := f.newActivity()
	f.record(t, f.grade(SourceAssignment, sourced, uuid.New(), f.student, 5, 10, at(1)))
	sourcedItem := f.itemOf(t, SourceAssignment, sourced)

	tests := []struct {
		name string
		call func() error
		want error
	}{
		{"student reads the matrix", func() error {
			_, err := f.service.Matrix(ctx, f.student, f.course, nil)
			return err
		}, apperr.ErrForbidden},
		{"outsider reads own grades without enrolment", func() error {
			_, err := f.service.MyGradebook(ctx, f.outsider, f.course)
			return err
		}, apperr.ErrForbidden},
		{"teacher without view_own reads own grades", func() error {
			_, err := f.service.MyGradebook(ctx, f.teacher, f.course)
			return err
		}, apperr.ErrForbidden},
		{"unknown course", func() error {
			_, err := f.service.Matrix(ctx, f.teacher, uuid.New(), nil)
			return err
		}, apperr.ErrNotFound},
		{"student creates an item", func() error {
			_, err := f.service.CreateItem(ctx, f.student, f.course, NewItem{Title: "x"})
			return err
		}, apperr.ErrForbidden},
		{"student overrides own grade", func() error {
			_, _, err := f.service.SetEntry(ctx, f.student, item.ID, f.student, Override{Score: ptr(10.0)})
			return err
		}, apperr.ErrForbidden},
		{"override above the maximum", func() error {
			_, _, err := f.service.SetEntry(ctx, f.teacher, item.ID, f.student, Override{Score: ptr(10.5)})
			return err
		}, apperr.ErrValidation},
		{"override with three decimals", func() error {
			_, _, err := f.service.SetEntry(ctx, f.teacher, item.ID, f.student, Override{Score: ptr(1.005)})
			return err
		}, apperr.ErrValidation},
		{"grade for a teacher", func() error {
			_, _, err := f.service.SetEntry(ctx, f.teacher, item.ID, f.teacher, Override{Score: ptr(1.0)})
			return err
		}, apperr.ErrNotFound},
		{"delete the item of an assignment", func() error {
			return f.service.DeleteItem(ctx, f.teacher, sourcedItem.ID)
		}, apperr.ErrConflict},
		{"rename the item of an assignment", func() error {
			_, err := f.service.UpdateItem(ctx, f.teacher, sourcedItem.ID, ItemChanges{Title: ptr("x")})
			return err
		}, apperr.ErrValidation},
		{"category of another course", func() error {
			other, err := f.store.CreateCategory(ctx, Category{ID: uuid.New(), CourseID: uuid.New(), Name: "x"})
			if err != nil {
				return err
			}
			_, err = f.service.UpdateItem(ctx, f.teacher, item.ID, ItemChanges{CategoryID: OptionalID{Set: true, Value: &other.ID}})
			return err
		}, apperr.ErrValidation},
		{"category weight above 100", func() error {
			_, err := f.service.CreateCategory(ctx, f.teacher, f.course, NewCategory{Name: "x", Weight: ptr(100.01)})
			return err
		}, apperr.ErrValidation},
		{"blank category name", func() error {
			_, err := f.service.CreateCategory(ctx, f.teacher, f.course, NewCategory{Name: "   "})
			return err
		}, apperr.ErrValidation},
	}
	for _, tt := range tests {
		if err := tt.call(); !errors.Is(err, tt.want) {
			t.Errorf("%s: err = %v, want %v", tt.name, err, tt.want)
		}
	}
}

func TestUpdateItemRescalesScores(t *testing.T) {
	t.Parallel()
	f := newFixture()
	ctx := t.Context()
	activityID := f.newActivity()
	f.record(t, f.grade(SourceAssignment, activityID, uuid.New(), f.student, 40, 50, at(1)))
	item := f.itemOf(t, SourceAssignment, activityID)
	if _, _, err := f.service.SetEntry(ctx, f.teacher, item.ID, f.other, Override{Score: ptr(25.0)}); err != nil {
		t.Fatalf("SetEntry: %v", err)
	}

	updated, err := f.service.UpdateItem(ctx, f.teacher, item.ID, ItemChanges{MaxScore: ptr(100.0), Weight: ptr(2.0)})
	if err != nil {
		t.Fatalf("UpdateItem: %v", err)
	}
	if updated.MaxScore != 100 || updated.Weight != 2 {
		t.Errorf("item = %+v", updated)
	}
	wantScore(t, "raw rescaled", f.rawScore(t, item.ID, f.student), 80)
	entry, _ := f.store.entry(item.ID, f.other)
	wantScore(t, "override rescaled", entry.OverrideScore, 50)

	// Later grades land on the new scale.
	f.record(t, f.grade(SourceAssignment, activityID, uuid.New(), f.other, 10, 50, at(2)))
	wantScore(t, "raw of a later grade", f.rawScore(t, item.ID, f.other), 20)
}

// A lesson sends one grade over all attempts, and changes of its maximum.
func TestSubscriberFollowsLessons(t *testing.T) {
	t.Parallel()
	f := newFixture()
	bus := eventbus.New(slog.New(slog.NewTextHandler(io.Discard, nil)))
	t.Cleanup(f.service.Subscribe(bus))
	lessonID := f.newActivity()
	publish := func(event eventbus.Event) {
		t.Helper()
		if err := bus.Publish(t.Context(), event); err != nil {
			t.Fatalf("publish %s: %v", event.EventName(), err)
		}
	}
	graded := func(score, maxScore float64, gradedAt time.Time) lesson.LessonGraded {
		return lesson.LessonGraded{
			CourseID: f.course, ActivityID: lessonID, AttemptID: uuid.New(), UserID: f.student,
			Title: "Pelajaran", Score: score, MaxScore: maxScore, GradedAt: gradedAt,
		}
	}
	updated := func(title string, previous, maxScore float64) lesson.LessonUpdated {
		return lesson.LessonUpdated{
			CourseID: f.course, ActivityID: lessonID, Title: title, PreviousMaxScore: previous, MaxScore: maxScore,
		}
	}

	publish(lesson.LessonCreated{CourseID: f.course, ActivityID: lessonID, Title: "Pelajaran", MaxScore: 100})
	if item := f.itemOf(t, SourceLesson, lessonID); item.MaxScore != 100 || item.Title != "Pelajaran" {
		t.Fatalf("item of a new lesson = %+v", item)
	}

	// The aggregate replaces the one before, also when it is lower.
	publish(graded(90, 100, at(1)))
	publish(graded(66.67, 100, at(2)))
	item := f.itemOf(t, SourceLesson, lessonID)
	wantScore(t, "latest aggregate", f.rawScore(t, item.ID, f.student), 66.67)

	// A new maximum reaches the item, whether the grades come before or after.
	publish(graded(666.67, 1000, at(3)))
	publish(updated("Pelajaran 1", 100, 1000))
	if item = f.itemOf(t, SourceLesson, lessonID); item.MaxScore != 1000 || item.Title != "Pelajaran 1" {
		t.Errorf("item after the change = %+v", item)
	}
	wantScore(t, "score on the new scale", f.rawScore(t, item.ID, f.student), 666.67)

	// A teacher who chose another maximum keeps it.
	if _, err := f.service.UpdateItem(t.Context(), f.teacher, item.ID, ItemChanges{MaxScore: ptr(20.0)}); err != nil {
		t.Fatalf("UpdateItem: %v", err)
	}
	publish(updated("Pelajaran 2", 1000, 50))
	if item = f.itemOf(t, SourceLesson, lessonID); item.MaxScore != 20 || item.Title != "Pelajaran 2" {
		t.Errorf("customized item = %+v", item)
	}
	wantScore(t, "score on the teacher's scale", f.rawScore(t, item.ID, f.student), 13.33)

	publish(activity.ActivityDeleted{Change: activity.Change{ActivityID: lessonID, Kind: "lesson"}})
	if _, err := f.store.FindSourceItem(t.Context(), SourceLesson, lessonID); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("item of a deleted lesson: err = %v", err)
	}
}

func TestSubscriberFollowsScormPackages(t *testing.T) {
	t.Parallel()
	f := newFixture()
	bus := eventbus.New(slog.New(slog.NewTextHandler(io.Discard, nil)))
	t.Cleanup(f.service.Subscribe(bus))
	packageID := f.newActivity()
	publish := func(event eventbus.Event) {
		t.Helper()
		if err := bus.Publish(t.Context(), event); err != nil {
			t.Fatalf("publish %s: %v", event.EventName(), err)
		}
	}
	graded := func(score, maxScore float64, gradedAt time.Time) scorm.ScormGraded {
		return scorm.ScormGraded{
			CourseID: f.course, ActivityID: packageID, AttemptID: uuid.New(), UserID: f.student,
			Title: "Paket", Score: score, MaxScore: maxScore, GradedAt: gradedAt,
		}
	}

	publish(scorm.ScormCreated{CourseID: f.course, ActivityID: packageID, Title: "Paket", MaxScore: 100})
	publish(graded(90, 100, at(1)))
	publish(graded(55, 100, at(3)))
	publish(graded(70, 100, at(2))) // overtaken by the one before
	item := f.itemOf(t, SourceScorm, packageID)
	if item.MaxScore != 100 || item.Title != "Paket" {
		t.Errorf("item of a new package = %+v", item)
	}
	wantScore(t, "latest aggregate", f.rawScore(t, item.ID, f.student), 55)

	publish(graded(5.5, 10, at(4)))
	publish(scorm.ScormUpdated{CourseID: f.course, ActivityID: packageID, Title: "Paket B", PreviousMaxScore: 100, MaxScore: 10})
	if item = f.itemOf(t, SourceScorm, packageID); item.MaxScore != 10 || item.Title != "Paket B" {
		t.Errorf("item after the change = %+v", item)
	}
	wantScore(t, "score on the new scale", f.rawScore(t, item.ID, f.student), 5.5)

	publish(activity.ActivityDeleted{Change: activity.Change{ActivityID: packageID, Kind: "scorm"}})
	if _, err := f.store.FindSourceItem(t.Context(), SourceScorm, packageID); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("item of a deleted package: err = %v", err)
	}
}

// A workshop provisions and maintains TWO independent grade items (submission
// and peer assessment) for the same activity_id, and removes both on deletion.
func TestSubscriberFollowsWorkshopsDualItems(t *testing.T) {
	t.Parallel()
	f := newFixture()
	bus := eventbus.New(slog.New(slog.NewTextHandler(io.Discard, nil)))
	t.Cleanup(f.service.Subscribe(bus))
	workshopID := f.newActivity()
	publish := func(event eventbus.Event) {
		t.Helper()
		if err := bus.Publish(t.Context(), event); err != nil {
			t.Fatalf("publish %s: %v", event.EventName(), err)
		}
	}

	publish(workshop.WorkshopCreated{
		CourseID: f.course, ActivityID: workshopID, Title: "Lokakarya Esai",
		SubmissionMaxScore: 80, AssessmentMaxScore: 20, OccurredAt: at(1),
	})
	subItem := f.itemOf(t, SourceWorkshopSubmission, workshopID)
	assItem := f.itemOf(t, SourceWorkshopAssessment, workshopID)
	if subItem.ID == assItem.ID {
		t.Fatal("workshop submission and assessment items must be distinct rows")
	}
	if subItem.Title != "Lokakarya Esai (Karya)" || subItem.MaxScore != 80 {
		t.Fatalf("submission item = %+v", subItem)
	}
	if assItem.Title != "Lokakarya Esai (Penilaian)" || assItem.MaxScore != 20 {
		t.Fatalf("assessment item = %+v", assItem)
	}

	publish(workshop.SubmissionGraded{
		CourseID: f.course, ActivityID: workshopID, SubmissionID: uuid.New(), UserID: f.student,
		Title: "Lokakarya Esai", Score: 72, MaxScore: 80, GradedAt: at(2),
	})
	publish(workshop.AssessmentGraded{
		CourseID: f.course, ActivityID: workshopID, RecordID: uuid.New(), UserID: f.student,
		Title: "Lokakarya Esai", Score: 18, MaxScore: 20, GradedAt: at(2),
	})
	wantScore(t, "workshop submission score", f.rawScore(t, subItem.ID, f.student), 72)
	wantScore(t, "workshop assessment score", f.rawScore(t, assItem.ID, f.student), 18)

	// Renaming and rescaling updates both items cleanly.
	publish(workshop.WorkshopUpdated{
		CourseID: f.course, ActivityID: workshopID, Title: "Lokakarya Final",
		PreviousSubmissionMaxScore: 80, SubmissionMaxScore: 100,
		PreviousAssessmentMaxScore: 20, AssessmentMaxScore: 50,
		OccurredAt: at(3),
	})
	subItem = f.itemOf(t, SourceWorkshopSubmission, workshopID)
	assItem = f.itemOf(t, SourceWorkshopAssessment, workshopID)
	if subItem.Title != "Lokakarya Final (Karya)" || subItem.MaxScore != 100 {
		t.Fatalf("updated submission item = %+v", subItem)
	}
	if assItem.Title != "Lokakarya Final (Penilaian)" || assItem.MaxScore != 50 {
		t.Fatalf("updated assessment item = %+v", assItem)
	}

	// Deleting the workshop activity removes BOTH grade items.
	publish(activity.ActivityDeleted{Change: activity.Change{ActivityID: workshopID, Kind: workshop.KindWorkshop}})
	if _, err := f.store.FindSourceItem(t.Context(), SourceWorkshopSubmission, workshopID); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("submission item after delete: err = %v", err)
	}
	if _, err := f.store.FindSourceItem(t.Context(), SourceWorkshopAssessment, workshopID); !errors.Is(err, apperr.ErrNotFound) {
		t.Errorf("assessment item after delete: err = %v", err)
	}
}
