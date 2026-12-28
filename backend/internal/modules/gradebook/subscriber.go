package gradebook

// The gradebook is fed by the events of other modules. Their typed events are
// the only thing it takes from those packages: everything else goes through the
// interfaces of service.go.

import (
	"context"
	"fmt"

	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/modules/assignment"
	"github.com/librian1601/elgo-lms/backend/internal/modules/lesson"
	"github.com/librian1601/elgo-lms/backend/internal/modules/quiz"
	"github.com/librian1601/elgo-lms/backend/internal/modules/scorm"
	"github.com/librian1601/elgo-lms/backend/internal/modules/workshop"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
)

// Bus is the part of *eventbus.Bus the subscriber needs.
type Bus interface {
	Subscribe(name string, handler eventbus.Handler) (unsubscribe func())
}

// Subscribe registers the gradebook on the bus:
//
//   - assignment.created, lesson.created, workshop.created and scorm.created give
//     the activity its item before anyone is graded;
//   - lesson.updated, workshop.updated and scorm.updated rename the item and move
//     its maximum (see FollowSource);
//   - assignment.graded, quiz.graded, lesson.graded, scorm.graded and the grades
//     of workshops are recorded (see RecordGrade);
//   - activity.deleted removes the item of a deleted activity.
//
// Events are published after their transaction committed, and asynchronously:
// handlers may run concurrently and in any order, which RecordGrade allows for.
// The returned function removes the subscriptions.
func (s *Service) Subscribe(bus Bus) (unsubscribe func()) {
	unsubscribers := []func(){
		bus.Subscribe(assignment.EventAssignmentCreated, s.onAssignmentCreated),
		bus.Subscribe(assignment.EventAssignmentGraded, s.onAssignmentGraded),
		bus.Subscribe(quiz.EventQuizGraded, s.onQuizGraded),
		bus.Subscribe(quiz.EventQuizGradeCleared, s.onQuizGradeCleared),
		bus.Subscribe(lesson.EventLessonCreated, s.onLessonCreated),
		bus.Subscribe(lesson.EventLessonUpdated, s.onLessonUpdated),
		bus.Subscribe(lesson.EventLessonGraded, s.onLessonGraded),
		bus.Subscribe(workshop.EventWorkshopCreated, s.onWorkshopCreated),
		bus.Subscribe(workshop.EventWorkshopUpdated, s.onWorkshopUpdated),
		bus.Subscribe(workshop.EventSubmissionGraded, s.onWorkshopSubmissionGraded),
		bus.Subscribe(workshop.EventAssessmentGraded, s.onWorkshopAssessmentGraded),
		bus.Subscribe(scorm.EventScormCreated, s.onScormCreated),
		bus.Subscribe(scorm.EventScormUpdated, s.onScormUpdated),
		bus.Subscribe(scorm.EventScormGraded, s.onScormGraded),
		bus.Subscribe(activity.EventActivityDeleted, s.onActivityDeleted),
	}
	return func() {
		for _, remove := range unsubscribers {
			remove()
		}
	}
}

func unexpected(event eventbus.Event) error {
	return fmt.Errorf("gradebook: unexpected payload %T for %s", event, event.EventName())
}

func (s *Service) onAssignmentCreated(ctx context.Context, event eventbus.Event) error {
	created, ok := event.(assignment.AssignmentCreated)
	if !ok {
		return unexpected(event)
	}
	return s.EnsureItem(ctx, SourceAssignment, created.CourseID, created.ActivityID, created.Title, created.MaxScore)
}

func (s *Service) onAssignmentGraded(ctx context.Context, event eventbus.Event) error {
	graded, ok := event.(assignment.AssignmentGraded)
	if !ok {
		return unexpected(event)
	}
	return s.RecordGrade(ctx, Grade{
		SourceType: SourceAssignment, CourseID: graded.CourseID, ActivityID: graded.ActivityID,
		RecordID: graded.SubmissionID, UserID: graded.UserID, Title: graded.Title,
		Score: graded.Score, MaxScore: graded.MaxScore, GradedAt: graded.GradedAt,
	})
}

func (s *Service) onQuizGraded(ctx context.Context, event eventbus.Event) error {
	graded, ok := event.(quiz.QuizGraded)
	if !ok {
		return unexpected(event)
	}
	return s.RecordGrade(ctx, Grade{
		SourceType: SourceQuiz, CourseID: graded.CourseID, ActivityID: graded.ActivityID,
		RecordID: graded.AttemptID, UserID: graded.UserID, Title: graded.Title,
		Score: graded.Score, MaxScore: graded.MaxScore, GradedAt: graded.GradedAt,
		ReplaceSources: graded.Aggregated,
		ForceReplace:   graded.ForceReplace,
	})
}

func (s *Service) onQuizGradeCleared(ctx context.Context, event eventbus.Event) error {
	cleared, ok := event.(quiz.QuizGradeCleared)
	if !ok {
		return unexpected(event)
	}
	return s.ClearUserSourceGrade(ctx, SourceQuiz, cleared.ActivityID, cleared.UserID)
}

func (s *Service) onLessonCreated(ctx context.Context, event eventbus.Event) error {
	created, ok := event.(lesson.LessonCreated)
	if !ok {
		return unexpected(event)
	}
	return s.EnsureItem(ctx, SourceLesson, created.CourseID, created.ActivityID, created.Title, created.MaxScore)
}

func (s *Service) onLessonUpdated(ctx context.Context, event eventbus.Event) error {
	updated, ok := event.(lesson.LessonUpdated)
	if !ok {
		return unexpected(event)
	}
	return s.FollowSource(ctx, SourceLesson, updated.CourseID, updated.ActivityID, updated.Title,
		updated.PreviousMaxScore, updated.MaxScore)
}

// onLessonGraded records the grade the lesson made of all attempts of the
// participant with its grading method.
func (s *Service) onLessonGraded(ctx context.Context, event eventbus.Event) error {
	graded, ok := event.(lesson.LessonGraded)
	if !ok {
		return unexpected(event)
	}
	return s.RecordGrade(ctx, Grade{
		SourceType: SourceLesson, CourseID: graded.CourseID, ActivityID: graded.ActivityID,
		RecordID: graded.AttemptID, UserID: graded.UserID, Title: graded.Title,
		Score: graded.Score, MaxScore: graded.MaxScore, GradedAt: graded.GradedAt,
		ReplaceSources: true,
	})
}

func (s *Service) onWorkshopCreated(ctx context.Context, event eventbus.Event) error {
	created, ok := event.(workshop.WorkshopCreated)
	if !ok {
		return unexpected(event)
	}
	if err := s.EnsureItem(ctx, SourceWorkshopSubmission, created.CourseID, created.ActivityID,
		workshop.SubmissionGradeTitle(created.Title), created.SubmissionMaxScore); err != nil {
		return err
	}
	return s.EnsureItem(ctx, SourceWorkshopAssessment, created.CourseID, created.ActivityID,
		workshop.AssessmentGradeTitle(created.Title), created.AssessmentMaxScore)
}

func (s *Service) onWorkshopUpdated(ctx context.Context, event eventbus.Event) error {
	updated, ok := event.(workshop.WorkshopUpdated)
	if !ok {
		return unexpected(event)
	}
	if err := s.FollowSource(ctx, SourceWorkshopSubmission, updated.CourseID, updated.ActivityID,
		workshop.SubmissionGradeTitle(updated.Title), updated.PreviousSubmissionMaxScore, updated.SubmissionMaxScore); err != nil {
		return err
	}
	return s.FollowSource(ctx, SourceWorkshopAssessment, updated.CourseID, updated.ActivityID,
		workshop.AssessmentGradeTitle(updated.Title), updated.PreviousAssessmentMaxScore, updated.AssessmentMaxScore)
}

func (s *Service) onWorkshopSubmissionGraded(ctx context.Context, event eventbus.Event) error {
	graded, ok := event.(workshop.SubmissionGraded)
	if !ok {
		return unexpected(event)
	}
	return s.RecordGrade(ctx, Grade{
		SourceType: SourceWorkshopSubmission, CourseID: graded.CourseID, ActivityID: graded.ActivityID,
		RecordID: graded.SubmissionID, UserID: graded.UserID, Title: workshop.SubmissionGradeTitle(graded.Title),
		Score: graded.Score, MaxScore: graded.MaxScore, GradedAt: graded.GradedAt,
		ReplaceSources: true,
	})
}

func (s *Service) onWorkshopAssessmentGraded(ctx context.Context, event eventbus.Event) error {
	graded, ok := event.(workshop.AssessmentGraded)
	if !ok {
		return unexpected(event)
	}
	return s.RecordGrade(ctx, Grade{
		SourceType: SourceWorkshopAssessment, CourseID: graded.CourseID, ActivityID: graded.ActivityID,
		RecordID: graded.RecordID, UserID: graded.UserID, Title: workshop.AssessmentGradeTitle(graded.Title),
		Score: graded.Score, MaxScore: graded.MaxScore, GradedAt: graded.GradedAt,
		ReplaceSources: true,
	})
}

func (s *Service) onScormCreated(ctx context.Context, event eventbus.Event) error {
	created, ok := event.(scorm.ScormCreated)
	if !ok {
		return unexpected(event)
	}
	return s.EnsureItem(ctx, SourceScorm, created.CourseID, created.ActivityID, created.Title, created.MaxScore)
}

func (s *Service) onScormUpdated(ctx context.Context, event eventbus.Event) error {
	updated, ok := event.(scorm.ScormUpdated)
	if !ok {
		return unexpected(event)
	}
	return s.FollowSource(ctx, SourceScorm, updated.CourseID, updated.ActivityID, updated.Title,
		updated.PreviousMaxScore, updated.MaxScore)
}

// onScormGraded records the grade the package made of all attempts of the
// participant with its grading method.
func (s *Service) onScormGraded(ctx context.Context, event eventbus.Event) error {
	graded, ok := event.(scorm.ScormGraded)
	if !ok {
		return unexpected(event)
	}
	return s.RecordGrade(ctx, Grade{
		SourceType: SourceScorm, CourseID: graded.CourseID, ActivityID: graded.ActivityID,
		RecordID: graded.AttemptID, UserID: graded.UserID, Title: graded.Title,
		Score: graded.Score, MaxScore: graded.MaxScore, GradedAt: graded.GradedAt,
		ReplaceSources: true,
	})
}

func (s *Service) onActivityDeleted(ctx context.Context, event eventbus.Event) error {
	deleted, ok := event.(activity.ActivityDeleted)
	if !ok {
		return unexpected(event)
	}
	switch deleted.Kind {
	case SourceAssignment, SourceQuiz, SourceLesson, SourceScorm:
		return s.RemoveSource(ctx, deleted.Kind, deleted.ActivityID)
	case workshop.KindWorkshop:
		if err := s.RemoveSource(ctx, SourceWorkshopSubmission, deleted.ActivityID); err != nil {
			return err
		}
		return s.RemoveSource(ctx, SourceWorkshopAssessment, deleted.ActivityID)
	default:
		return nil
	}
}
