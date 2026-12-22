package assignment

// What the recycle bin (modules/trash) needs of assignments: the submitted
// files that a purge removes, and the grades announced again when an
// assignment comes back.

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
)

// SubmissionFile is a stored submission and whose it is.
type SubmissionFile struct {
	AssignmentID uuid.UUID
	UserID       uuid.UUID
	Key          string
	Size         int64
}

// GradedSubmission is a grade, as AssignmentGraded announces it.
type GradedSubmission struct {
	ID       uuid.UUID
	UserID   uuid.UUID
	Score    float64
	GradedBy *uuid.UUID
	GradedAt time.Time
}

// ScopeFiles returns the stored submissions of assignmentIDs, and of the
// students userIDs in any assignment: purging either removes them by
// ON DELETE CASCADE.
func (r *Repository) ScopeFiles(ctx context.Context, tx pgx.Tx, assignmentIDs, userIDs []uuid.UUID) ([]SubmissionFile, error) {
	if len(assignmentIDs) == 0 && len(userIDs) == 0 {
		return nil, nil
	}
	if assignmentIDs == nil {
		assignmentIDs = []uuid.UUID{}
	}
	if userIDs == nil {
		userIDs = []uuid.UUID{}
	}
	rows, err := sqlcdb.New(tx).ListScopeSubmissionFiles(ctx, sqlcdb.ListScopeSubmissionFilesParams{
		AssignmentIds: assignmentIDs, UserIds: userIDs,
	})
	if err != nil {
		return nil, translate("ScopeFiles", err)
	}
	files := make([]SubmissionFile, len(rows))
	for i, row := range rows {
		files[i] = SubmissionFile{AssignmentID: row.AssignmentID, UserID: row.UserID, Key: row.StorageKey, Size: row.SizeBytes}
	}
	return files, nil
}

func (s queries) ListGradedSubmissions(ctx context.Context, assignmentID uuid.UUID) ([]GradedSubmission, error) {
	rows, err := s.q.ListGradedSubmissions(ctx, assignmentID)
	if err != nil {
		return nil, translate("ListGradedSubmissions", err)
	}
	graded := make([]GradedSubmission, len(rows))
	for i, row := range rows {
		graded[i] = GradedSubmission(row)
	}
	return graded, nil
}

// Bus is the part of *eventbus.Bus that Subscribe needs.
type Bus interface {
	Subscribe(name string, handler eventbus.Handler) (unsubscribe func())
}

// Subscribe registers the module on the bus: when an assignment comes back from
// the recycle bin, it is announced again with its grades, since the gradebook
// dropped its column when it was deleted. The returned function removes the
// subscription.
func (s *Service) Subscribe(bus Bus) (unsubscribe func()) {
	return bus.Subscribe(activity.EventActivityRestored, s.onActivityRestored)
}

func (s *Service) onActivityRestored(ctx context.Context, event eventbus.Event) error {
	restored, ok := event.(activity.ActivityRestored)
	if !ok {
		return fmt.Errorf("assignment: unexpected payload %T for %s", event, event.EventName())
	}
	if restored.Kind != kindAssignment {
		return nil
	}
	found, err := s.activities.Find(ctx, restored.ActivityID)
	if err != nil {
		return fmt.Errorf("assignment.onActivityRestored: %w", err)
	}
	settings, err := s.store.GetAssignment(ctx, found.ID)
	if err != nil {
		return fmt.Errorf("assignment.onActivityRestored: %w", err)
	}
	graded, err := s.store.ListGradedSubmissions(ctx, found.ID)
	if err != nil {
		return fmt.Errorf("assignment.onActivityRestored: %w", err)
	}
	s.publish(ctx, AssignmentCreated{
		CourseID: found.CourseID, ActivityID: found.ID, Title: found.Title,
		MaxScore: settings.MaxScore, DueAt: settings.DueAt,
		ActorID: restored.ActorID, OccurredAt: s.now().UTC(),
	})
	for _, grade := range graded {
		var graderID uuid.UUID
		if grade.GradedBy != nil {
			graderID = *grade.GradedBy
		}
		s.publish(ctx, AssignmentGraded{
			CourseID: found.CourseID, ActivityID: found.ID, SubmissionID: grade.ID,
			UserID: grade.UserID, Title: found.Title, Score: grade.Score, MaxScore: settings.MaxScore,
			GradedBy: graderID, GradedAt: grade.GradedAt,
		})
	}
	return nil
}
