package choice

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
)

// TransferData holds a choice activity's settings and options without learner responses.
type TransferData struct {
	Settings Settings
	Options  []Option
}

// ExportInTx loads a choice activity's settings and options inside tx.
func (r *Repository) ExportInTx(ctx context.Context, tx pgx.Tx, activityID uuid.UUID) (TransferData, error) {
	q := &txQuerier{queries: r.queries.WithTx(tx)}
	settings, err := q.GetSettings(ctx, activityID)
	if err != nil {
		return TransferData{}, err
	}
	options, err := q.ListOptions(ctx, activityID)
	if err != nil {
		return TransferData{}, err
	}
	return TransferData{Settings: settings, Options: options}, nil
}

// ImportInTx validates and creates choice settings and options inside tx.
func (r *Repository) ImportInTx(ctx context.Context, tx pgx.Tx, targetActivityID uuid.UUID, data TransferData) error {
	settings := data.Settings
	if settings.ShowResults == "" {
		settings.ShowResults = ShowResultsAfterAnswer
	}
	if err := validShowResults(settings.ShowResults); err != nil {
		return err
	}
	settings.OpenAt = normalizeTime(settings.OpenAt)
	settings.CloseAt = normalizeTime(settings.CloseAt)
	if err := validateWindow(settings.OpenAt, settings.CloseAt); err != nil {
		return err
	}

	optInputs := make([]OptionInput, len(data.Options))
	for i, opt := range data.Options {
		optInputs[i] = OptionInput{Label: opt.Label, MaxAnswers: opt.MaxAnswers}
	}
	normalizedOpts, err := validateNewOptions(optInputs)
	if err != nil {
		return err
	}

	q := r.queries.WithTx(tx)
	if _, err = q.CreateActivityChoice(ctx, sqlcdb.CreateActivityChoiceParams{
		ActivityID:    targetActivityID,
		AllowUpdate:   settings.AllowUpdate,
		AllowMultiple: settings.AllowMultiple,
		ShowResults:   settings.ShowResults,
		ShowNames:     settings.ShowNames,
		OpenAt:        settings.OpenAt,
		CloseAt:       settings.CloseAt,
	}); err != nil {
		return fmt.Errorf("choice.ImportInTx: %w", err)
	}
	for i, opt := range normalizedOpts {
		optID, idErr := uuid.NewV7()
		if idErr != nil {
			return fmt.Errorf("choice.ImportInTx: %w", idErr)
		}
		if _, optErr := q.CreateChoiceOption(ctx, sqlcdb.CreateChoiceOptionParams{
			ID:         optID,
			ActivityID: targetActivityID,
			Label:      opt.Label,
			MaxAnswers: opt.MaxAnswers,
			Position:   int32(i), // #nosec G115 -- bounded by maxOptions
		}); optErr != nil {
			return fmt.Errorf("choice.ImportInTx: %w", optErr)
		}
	}
	return nil
}
