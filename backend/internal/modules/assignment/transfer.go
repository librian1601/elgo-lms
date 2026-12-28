package assignment

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/sanitize"
)

// ExportInTx loads one assignment's settings inside tx without any submissions.
func (r *Repository) ExportInTx(ctx context.Context, tx pgx.Tx, activityID uuid.UUID) (Settings, error) {
	return queries{q: sqlcdb.New(tx), tx: tx, activities: r.activities}.GetAssignment(ctx, activityID)
}

// ImportInTx validates, sanitizes, and inserts assignment settings for
// targetActivityID inside tx.
func (r *Repository) ImportInTx(ctx context.Context, tx pgx.Tx, targetActivityID uuid.UUID, settings Settings, courseMaxUpload int64) (Settings, error) {
	settings.ActivityID = targetActivityID
	if settings.SubmissionType == "" {
		settings.SubmissionType = TypeBoth
	}
	if settings.MaxScore <= 0 {
		settings.MaxScore = DefaultMaxScore
	}
	limit := int64(MaxFileSizeLimit)
	if courseMaxUpload > 0 && courseMaxUpload < limit {
		limit = courseMaxUpload
	}
	if settings.MaxFileSizeBytes <= 0 || settings.MaxFileSizeBytes > limit {
		settings.MaxFileSizeBytes = min(int64(DefaultMaxFileSize), limit)
	}
	if settings.Instructions != "" {
		settings.Instructions = sanitize.HTML(settings.Instructions)
	}
	normalized, err := normalizeSettings(settings)
	if err != nil {
		return Settings{}, err
	}
	saved, err := queries{q: sqlcdb.New(tx), tx: tx, activities: r.activities}.CreateAssignment(ctx, normalized)
	if err != nil {
		return Settings{}, fmt.Errorf("assignment.ImportInTx: %w", err)
	}
	return saved, nil
}

// AnnounceTransferred publishes AssignmentCreated after a cloned or restored
// course transaction commits so the gradebook provisions its grade item.
func (s *Service) AnnounceTransferred(ctx context.Context, courseID, activityID uuid.UUID, title string, settings Settings, actorID uuid.UUID) {
	s.publish(ctx, AssignmentCreated{
		CourseID:   courseID,
		ActivityID: activityID,
		Title:      title,
		MaxScore:   settings.MaxScore,
		DueAt:      settings.DueAt,
		ActorID:    actorID,
		OccurredAt: s.now().UTC(),
	})
}
