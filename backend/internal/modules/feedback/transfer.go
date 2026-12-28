package feedback

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// TransferData holds feedback settings and questions without learner submissions.
type TransferData struct {
	Settings  Settings
	Questions []Question
}

// ExportInTx loads one feedback activity's settings and questions inside tx.
func (r *Repository) ExportInTx(ctx context.Context, tx pgx.Tx, activityID uuid.UUID) (TransferData, error) {
	rd := reader{queries: r.queries.WithTx(tx)}
	settings, err := rd.GetSettings(ctx, activityID)
	if err != nil {
		return TransferData{}, err
	}
	questions, err := rd.ListQuestions(ctx, activityID)
	if err != nil {
		return TransferData{}, err
	}
	return TransferData{Settings: settings, Questions: questions}, nil
}

// ImportInTx validates and creates feedback settings and questions inside tx.
func (r *Repository) ImportInTx(ctx context.Context, tx pgx.Tx, targetActivityID uuid.UUID, data TransferData) error {
	settings := data.Settings
	settings.ActivityID = targetActivityID
	settings.OpenAt = normalizeTime(settings.OpenAt)
	settings.CloseAt = normalizeTime(settings.CloseAt)
	if err := validateWindow(settings.OpenAt, settings.CloseAt); err != nil {
		return err
	}

	t := &transaction{reader: reader{queries: r.queries.WithTx(tx)}, tx: tx, activities: r.activities}
	if _, err := t.CreateSettings(ctx, settings); err != nil {
		return fmt.Errorf("feedback.ImportInTx: %w", err)
	}
	for _, q := range data.Questions {
		optInputs := make([]OptionInput, len(q.Options))
		for i, o := range q.Options {
			optInputs[i] = OptionInput{Label: o.Label}
		}
		var ratingMax *int
		if q.Kind == QuestionRating && q.RatingMax > 0 {
			v := q.RatingMax
			ratingMax = &v
		}
		built, buildErr := buildQuestion(QuestionInput{
			Kind:      q.Kind,
			Prompt:    q.Prompt,
			Required:  q.Required,
			Options:   optInputs,
			RatingMax: ratingMax,
		}, nil)
		if buildErr != nil {
			return buildErr
		}
		qID, idErr := uuid.NewV7()
		if idErr != nil {
			return fmt.Errorf("feedback.ImportInTx: %w", idErr)
		}
		built.ID = qID
		built.ActivityID = targetActivityID
		if _, createErr := t.CreateQuestion(ctx, built); createErr != nil {
			return fmt.Errorf("feedback.ImportInTx: %w", createErr)
		}
	}
	return nil
}
