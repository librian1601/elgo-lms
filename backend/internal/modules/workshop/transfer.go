package workshop

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// TransferData holds workshop settings and rubric criteria without submissions
// or peer assessments.
type TransferData struct {
	Settings Settings
	Criteria []Criterion
}

// ExportInTx loads one workshop's settings and criteria inside tx.
func (r *Repository) ExportInTx(ctx context.Context, tx pgx.Tx, activityID uuid.UUID) (TransferData, error) {
	q := queries{q: sqlcdb.New(tx)}
	settings, err := q.GetSettings(ctx, activityID)
	if err != nil {
		return TransferData{}, err
	}
	criteria, err := q.ListCriteria(ctx, activityID)
	if err != nil {
		return TransferData{}, err
	}
	return TransferData{Settings: settings, Criteria: criteria}, nil
}

// ImportInTx validates, sanitizes, and creates workshop settings (reset to
// setup phase) and rubric criteria inside tx.
func (r *Repository) ImportInTx(ctx context.Context, tx pgx.Tx, targetActivityID uuid.UUID, data TransferData) (Settings, error) {
	if len(data.Criteria) > MaxCriteriaCount {
		return Settings{}, apperr.Invalid("criteria", fmt.Sprintf("must have at most %d criteria", MaxCriteriaCount))
	}
	instr, err := sanitizeWorkshopHTML("instructions_html", data.Settings.InstructionsHTML, MaxInstructionsLen)
	if err != nil {
		return Settings{}, err
	}
	assessInstr, err := sanitizeWorkshopHTML("assessment_instructions_html", data.Settings.AssessmentInstructionsHTML, MaxInstructionsLen)
	if err != nil {
		return Settings{}, err
	}
	settings := data.Settings
	settings.ActivityID = targetActivityID
	// Always start cloned/restored workshops fresh in setup phase.
	settings.Phase = PhaseSetup
	if settings.SubmissionMaxScore <= 0 {
		settings.SubmissionMaxScore = DefaultSubmissionMaxScore
	}
	if settings.AssessmentMaxScore <= 0 {
		settings.AssessmentMaxScore = DefaultAssessmentMaxScore
	}
	if settings.PeersPerSubmission <= 0 {
		settings.PeersPerSubmission = DefaultPeersPerSubmission
	}
	settings.SubmissionStartAt = normalizeTime(settings.SubmissionStartAt)
	settings.SubmissionEndAt = normalizeTime(settings.SubmissionEndAt)
	settings.AssessmentStartAt = normalizeTime(settings.AssessmentStartAt)
	settings.AssessmentEndAt = normalizeTime(settings.AssessmentEndAt)
	settings.InstructionsHTML = instr
	settings.AssessmentInstructionsHTML = assessInstr
	if err = validateSettings(settings); err != nil {
		return Settings{}, err
	}

	tq := txQueries{queries: queries{q: sqlcdb.New(tx)}, tx: tx, activities: r.activities}
	saved, err := tq.CreateSettings(ctx, settings)
	if err != nil {
		return Settings{}, fmt.Errorf("workshop.ImportInTx: %w", err)
	}
	for _, c := range data.Criteria {
		w := c.Weight
		norm, critErr := validateCriterionInput(CriterionInput{
			Title:       c.Title,
			Description: c.Description,
			MaxPoints:   c.MaxPoints,
			Weight:      &w,
		})
		if critErr != nil {
			return Settings{}, critErr
		}
		cid, idErr := uuid.NewV7()
		if idErr != nil {
			return Settings{}, fmt.Errorf("workshop.ImportInTx: %w", idErr)
		}
		norm.ID = cid
		norm.ActivityID = targetActivityID
		if _, createErr := tq.CreateCriterion(ctx, norm); createErr != nil {
			return Settings{}, fmt.Errorf("workshop.ImportInTx: %w", createErr)
		}
	}
	return saved, nil
}

// AnnounceTransferred publishes WorkshopCreated after commit so the gradebook
// provisions both submission and assessment grade items.
func (s *Service) AnnounceTransferred(ctx context.Context, courseID, activityID uuid.UUID, title string, settings Settings) {
	s.publish(ctx, WorkshopCreated{
		CourseID:           courseID,
		ActivityID:         activityID,
		Title:              title,
		SubmissionMaxScore: settings.SubmissionMaxScore,
		AssessmentMaxScore: settings.AssessmentMaxScore,
		OccurredAt:         s.now().UTC(),
	})
}
