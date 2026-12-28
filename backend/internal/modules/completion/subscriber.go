package completion

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/modules/assignment"
	"github.com/librian1601/elgo-lms/backend/internal/modules/choice"
	"github.com/librian1601/elgo-lms/backend/internal/modules/database"
	"github.com/librian1601/elgo-lms/backend/internal/modules/feedback"
	"github.com/librian1601/elgo-lms/backend/internal/modules/forum"
	"github.com/librian1601/elgo-lms/backend/internal/modules/glossary"
	"github.com/librian1601/elgo-lms/backend/internal/modules/h5p"
	"github.com/librian1601/elgo-lms/backend/internal/modules/imscp"
	"github.com/librian1601/elgo-lms/backend/internal/modules/lesson"
	"github.com/librian1601/elgo-lms/backend/internal/modules/quiz"
	"github.com/librian1601/elgo-lms/backend/internal/modules/scorm"
	"github.com/librian1601/elgo-lms/backend/internal/modules/stickynotes"
	"github.com/librian1601/elgo-lms/backend/internal/modules/wiki"
	"github.com/librian1601/elgo-lms/backend/internal/modules/workshop"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
)

// Bus is the subscription surface of *eventbus.Bus.
type Bus interface {
	Subscribe(name string, handler eventbus.Handler) (unsubscribe func())
}

// Subscribe wires post-commit domain events from assignment, quiz, choice, forum,
// feedback, glossary, stickynotes, wiki, lesson, workshop, database, imscp,
// scorm, and h5p into automatic completion evaluation.
func (s *Service) Subscribe(bus Bus) (unsubscribe func()) {
	removers := []func(){
		bus.Subscribe(assignment.EventAssignmentSubmitted, s.onAssignmentSubmitted),
		bus.Subscribe(assignment.EventAssignmentGraded, s.onAssignmentGraded),
		bus.Subscribe(quiz.EventQuizSubmitted, s.onQuizSubmitted),
		bus.Subscribe(quiz.EventQuizGraded, s.onQuizGraded),
		bus.Subscribe(quiz.EventQuizGradeCleared, s.onQuizGradeCleared),
		bus.Subscribe(choice.EventResponseSubmitted, s.onChoiceResponded),
		bus.Subscribe(forum.EventThreadCreated, s.onForumThreadCreated),
		bus.Subscribe(forum.EventPostCreated, s.onForumPostCreated),
		bus.Subscribe(feedback.EventResponseSubmitted, s.onFeedbackResponded),
		bus.Subscribe(glossary.EventEntrySubmitted, s.onGlossaryEntrySubmitted),
		bus.Subscribe(glossary.EventEntryApproved, s.onGlossaryEntryApproved),
		bus.Subscribe(stickynotes.EventNoteCreated, s.onStickyNoteCreated),
		bus.Subscribe(wiki.EventPageSaved, s.onWikiPageSaved),
		bus.Subscribe(lesson.EventLessonGraded, s.onLessonGraded),
		bus.Subscribe(workshop.EventSubmissionSubmitted, s.onWorkshopSubmissionSubmitted),
		bus.Subscribe(workshop.EventAssessmentSubmitted, s.onWorkshopAssessmentSubmitted),
		bus.Subscribe(workshop.EventSubmissionGraded, s.onWorkshopSubmissionGraded),
		bus.Subscribe(database.EventEntrySubmitted, s.onDatabaseEntrySubmitted),
		bus.Subscribe(database.EventEntryApproved, s.onDatabaseEntryApproved),
		bus.Subscribe(imscp.EventProgressRecorded, s.onImscpProgressRecorded),
		bus.Subscribe(scorm.EventScormCompleted, s.onScormCompleted),
		bus.Subscribe(scorm.EventScormGraded, s.onScormGraded),
		bus.Subscribe(h5p.EventH5pLaunched, s.onH5pLaunched),
		bus.Subscribe(h5p.EventH5pCompleted, s.onH5pCompleted),
	}
	return func() {
		for _, remove := range removers {
			remove()
		}
	}
}

func unexpectedEvent(event eventbus.Event) error {
	return fmt.Errorf("completion: unexpected payload %T for %s", event, event.EventName())
}

func (s *Service) onAssignmentSubmitted(ctx context.Context, event eventbus.Event) error {
	ev, ok := event.(assignment.AssignmentSubmitted)
	if !ok {
		return unexpectedEvent(event)
	}
	return s.RecordSignal(ctx, ev.CourseID, ev.ActivityID, ev.UserID, func(sig *Signals) {
		sig.Submitted = true
	})
}

func (s *Service) onAssignmentGraded(ctx context.Context, event eventbus.Event) error {
	ev, ok := event.(assignment.AssignmentGraded)
	if !ok {
		return unexpectedEvent(event)
	}
	return s.RecordSignal(ctx, ev.CourseID, ev.ActivityID, ev.UserID, func(sig *Signals) {
		applyGradeSignal(sig, ev.Score, ev.MaxScore)
	})
}

func (s *Service) onQuizSubmitted(ctx context.Context, event eventbus.Event) error {
	ev, ok := event.(quiz.QuizSubmitted)
	if !ok {
		return unexpectedEvent(event)
	}
	return s.RecordSignal(ctx, ev.CourseID, ev.ActivityID, ev.UserID, func(sig *Signals) {
		sig.Submitted = true
	})
}

func (s *Service) onQuizGraded(ctx context.Context, event eventbus.Event) error {
	ev, ok := event.(quiz.QuizGraded)
	if !ok {
		return unexpectedEvent(event)
	}
	if ev.ForceReplace {
		return s.ReevaluateSignal(ctx, ev.CourseID, ev.ActivityID, ev.UserID, func(sig *Signals) {
			sig.Graded = true
			pct := gradePercent(ev.Score, ev.MaxScore)
			sig.GradePercent = &pct
		})
	}
	return s.RecordSignal(ctx, ev.CourseID, ev.ActivityID, ev.UserID, func(sig *Signals) {
		applyGradeSignal(sig, ev.Score, ev.MaxScore)
	})
}

func (s *Service) onQuizGradeCleared(ctx context.Context, event eventbus.Event) error {
	ev, ok := event.(quiz.QuizGradeCleared)
	if !ok {
		return unexpectedEvent(event)
	}
	return s.ReevaluateSignal(ctx, ev.CourseID, ev.ActivityID, ev.UserID, func(sig *Signals) {
		sig.Graded = false
		sig.GradePercent = nil
		sig.Submitted = ev.HasSubmittedAttempts
	})
}

func (s *Service) onChoiceResponded(ctx context.Context, event eventbus.Event) error {
	ev, ok := event.(choice.ResponseSubmitted)
	if !ok {
		return unexpectedEvent(event)
	}
	return s.RecordSignal(ctx, ev.CourseID, ev.ActivityID, ev.UserID, func(sig *Signals) {
		sig.Submitted = true
	})
}

func (s *Service) onFeedbackResponded(ctx context.Context, event eventbus.Event) error {
	ev, ok := event.(feedback.ResponseSubmitted)
	if !ok {
		return unexpectedEvent(event)
	}
	return s.RecordSignal(ctx, ev.CourseID, ev.ActivityID, ev.UserID, func(sig *Signals) {
		sig.Submitted = true
	})
}

// onGlossaryEntrySubmitted counts an entry that everyone can read at once. One
// that waits for approval counts when it is approved.
func (s *Service) onGlossaryEntrySubmitted(ctx context.Context, event eventbus.Event) error {
	ev, ok := event.(glossary.EntrySubmitted)
	if !ok {
		return unexpectedEvent(event)
	}
	if ev.Status != glossary.StatusApproved {
		return nil
	}
	return s.RecordSignal(ctx, ev.CourseID, ev.ActivityID, ev.AuthorID, func(sig *Signals) {
		sig.Submitted = true
	})
}

func (s *Service) onGlossaryEntryApproved(ctx context.Context, event eventbus.Event) error {
	ev, ok := event.(glossary.EntryApproved)
	if !ok {
		return unexpectedEvent(event)
	}
	return s.RecordSignal(ctx, ev.CourseID, ev.ActivityID, ev.AuthorID, func(sig *Signals) {
		sig.Submitted = true
	})
}

func (s *Service) onStickyNoteCreated(ctx context.Context, event eventbus.Event) error {
	ev, ok := event.(stickynotes.NoteCreated)
	if !ok {
		return unexpectedEvent(event)
	}
	return s.RecordSignal(ctx, ev.CourseID, ev.ActivityID, ev.AuthorID, func(sig *Signals) {
		sig.Submitted = true
	})
}

func (s *Service) onWikiPageSaved(ctx context.Context, event eventbus.Event) error {
	ev, ok := event.(wiki.PageSaved)
	if !ok {
		return unexpectedEvent(event)
	}
	return s.RecordSignal(ctx, ev.CourseID, ev.ActivityID, ev.AuthorID, func(sig *Signals) {
		sig.Submitted = true
	})
}

// onLessonGraded handles the only event of a completed attempt: it is graded in
// the moment it is completed.
func (s *Service) onLessonGraded(ctx context.Context, event eventbus.Event) error {
	ev, ok := event.(lesson.LessonGraded)
	if !ok {
		return unexpectedEvent(event)
	}
	return s.RecordSignal(ctx, ev.CourseID, ev.ActivityID, ev.UserID, func(sig *Signals) {
		sig.Submitted = true
		applyGradeSignal(sig, ev.Score, ev.MaxScore)
	})
}

func (s *Service) onWorkshopSubmissionSubmitted(ctx context.Context, event eventbus.Event) error {
	ev, ok := event.(workshop.SubmissionSubmitted)
	if !ok {
		return unexpectedEvent(event)
	}
	return s.RecordSignal(ctx, ev.CourseID, ev.ActivityID, ev.AuthorID, func(sig *Signals) {
		sig.Submitted = true
	})
}

func (s *Service) onWorkshopAssessmentSubmitted(ctx context.Context, event eventbus.Event) error {
	ev, ok := event.(workshop.AssessmentSubmitted)
	if !ok {
		return unexpectedEvent(event)
	}
	if !ev.AllCompleted {
		return nil
	}
	return s.RecordSignal(ctx, ev.CourseID, ev.ActivityID, ev.ReviewerID, func(sig *Signals) {
		sig.Submitted = true
	})
}

func (s *Service) onWorkshopSubmissionGraded(ctx context.Context, event eventbus.Event) error {
	ev, ok := event.(workshop.SubmissionGraded)
	if !ok {
		return unexpectedEvent(event)
	}
	return s.RecordSignal(ctx, ev.CourseID, ev.ActivityID, ev.UserID, func(sig *Signals) {
		applyGradeSignal(sig, ev.Score, ev.MaxScore)
	})
}

func (s *Service) onDatabaseEntrySubmitted(ctx context.Context, event eventbus.Event) error {
	ev, ok := event.(database.EntrySubmitted)
	if !ok {
		return unexpectedEvent(event)
	}
	if ev.Status != database.StatusApproved {
		return nil
	}
	return s.RecordSignal(ctx, ev.CourseID, ev.ActivityID, ev.AuthorID, func(sig *Signals) {
		sig.Submitted = true
	})
}

func (s *Service) onDatabaseEntryApproved(ctx context.Context, event eventbus.Event) error {
	ev, ok := event.(database.EntryApproved)
	if !ok {
		return unexpectedEvent(event)
	}
	return s.RecordSignal(ctx, ev.CourseID, ev.ActivityID, ev.AuthorID, func(sig *Signals) {
		sig.Submitted = true
	})
}

// onImscpProgressRecorded counts opening a page as a view, and having opened
// every page as the submission of a content package.
func (s *Service) onImscpProgressRecorded(ctx context.Context, event eventbus.Event) error {
	ev, ok := event.(imscp.ProgressRecorded)
	if !ok {
		return unexpectedEvent(event)
	}
	return s.RecordSignal(ctx, ev.CourseID, ev.ActivityID, ev.UserID, func(sig *Signals) {
		sig.Viewed = true
		sig.Submitted = sig.Submitted || ev.Completed
	})
}

// onScormCompleted counts content that was completed or passed, with the passing
// score of the activity if it has one, as the submission of a SCORM package.
func (s *Service) onScormCompleted(ctx context.Context, event eventbus.Event) error {
	ev, ok := event.(scorm.ScormCompleted)
	if !ok {
		return unexpectedEvent(event)
	}
	return s.RecordSignal(ctx, ev.CourseID, ev.ActivityID, ev.UserID, func(sig *Signals) {
		sig.Viewed = true
		sig.Submitted = true
	})
}

func (s *Service) onScormGraded(ctx context.Context, event eventbus.Event) error {
	ev, ok := event.(scorm.ScormGraded)
	if !ok {
		return unexpectedEvent(event)
	}
	return s.RecordSignal(ctx, ev.CourseID, ev.ActivityID, ev.UserID, func(sig *Signals) {
		applyGradeSignal(sig, ev.Score, ev.MaxScore)
	})
}

func (s *Service) onH5pLaunched(ctx context.Context, event eventbus.Event) error {
	ev, ok := event.(h5p.H5pLaunched)
	if !ok {
		return unexpectedEvent(event)
	}
	return s.RecordSignal(ctx, ev.CourseID, ev.ActivityID, ev.UserID, func(sig *Signals) {
		sig.Viewed = true
	})
}

// onH5pCompleted counts content that was completed or passed as the submission
// of an H5P activity.
func (s *Service) onH5pCompleted(ctx context.Context, event eventbus.Event) error {
	ev, ok := event.(h5p.H5pCompleted)
	if !ok {
		return unexpectedEvent(event)
	}
	return s.RecordSignal(ctx, ev.CourseID, ev.ActivityID, ev.UserID, func(sig *Signals) {
		sig.Viewed = true
		sig.Submitted = true
	})
}

func (s *Service) onForumThreadCreated(ctx context.Context, event eventbus.Event) error {
	ev, ok := event.(forum.ThreadCreated)
	if !ok {
		return unexpectedEvent(event)
	}
	return s.recordForumActivity(ctx, ev.ForumID, ev.ActorID)
}

func (s *Service) onForumPostCreated(ctx context.Context, event eventbus.Event) error {
	ev, ok := event.(forum.PostCreated)
	if !ok {
		return unexpectedEvent(event)
	}
	return s.recordForumActivity(ctx, ev.ForumID, ev.ActorID)
}

func (s *Service) recordForumActivity(ctx context.Context, forumID, actorID uuid.UUID) error {
	act, err := s.activities.Find(ctx, forumID)
	if errors.Is(err, apperr.ErrNotFound) {
		s.logger.DebugContext(ctx, "forum activity gone before completion signal", slog.String("forum_id", forumID.String()))
		return nil
	}
	if err != nil {
		return fmt.Errorf("completion.recordForumActivity: %w", err)
	}
	return s.RecordSignal(ctx, act.CourseID, act.ID, actorID, func(sig *Signals) {
		sig.Submitted = true
	})
}
