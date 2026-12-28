package stickynotes

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// TransferData holds sticky notes board settings and columns without student notes or votes.
type TransferData struct {
	Settings Settings
	Columns  []Column
}

// ExportInTx loads one sticky notes board's settings and columns inside tx.
func (r *Repository) ExportInTx(ctx context.Context, tx pgx.Tx, activityID uuid.UUID) (TransferData, error) {
	rd := reader{queries: r.queries.WithTx(tx)}
	settings, err := rd.GetSettings(ctx, activityID)
	if err != nil {
		return TransferData{}, err
	}
	columns, err := rd.ListColumns(ctx, activityID)
	if err != nil {
		return TransferData{}, err
	}
	return TransferData{Settings: settings, Columns: columns}, nil
}

// ImportInTx validates and creates sticky notes settings and columns inside tx.
func (r *Repository) ImportInTx(ctx context.Context, tx pgx.Tx, targetActivityID uuid.UUID, data TransferData) error {
	if err := checkMaxNotesPerUser(data.Settings.MaxNotesPerUser); err != nil {
		return err
	}
	if len(data.Columns) > maxColumns {
		return errTooManyColumns()
	}
	settings := data.Settings
	settings.ActivityID = targetActivityID
	t := &transaction{reader: reader{queries: r.queries.WithTx(tx)}, tx: tx, activities: r.activities}
	if _, err := t.CreateSettings(ctx, settings); err != nil {
		return fmt.Errorf("stickynotes.ImportInTx: %w", err)
	}
	for _, col := range data.Columns {
		title, titleErr := checkColumnTitle(col.Title)
		if titleErr != nil {
			return titleErr
		}
		tone, toneErr := checkColumnTone(col.Tone)
		if toneErr != nil {
			return toneErr
		}
		colID, idErr := uuid.NewV7()
		if idErr != nil {
			return fmt.Errorf("stickynotes.ImportInTx: %w", idErr)
		}
		if _, createErr := t.CreateColumn(ctx, Column{
			ID:         colID,
			ActivityID: targetActivityID,
			Title:      title,
			Tone:       tone,
		}); createErr != nil {
			return fmt.Errorf("stickynotes.ImportInTx: %w", createErr)
		}
	}
	return nil
}
