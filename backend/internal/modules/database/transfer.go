package database

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// TransferData holds database settings and field definitions without student entries.
type TransferData struct {
	Settings Settings
	Fields   []Field
}

// ExportInTx loads one database activity's settings and fields inside tx.
func (r *Repository) ExportInTx(ctx context.Context, tx pgx.Tx, activityID uuid.UUID) (TransferData, error) {
	q := r.queries.WithTx(tx)
	settings, err := getSettingsWith(ctx, q, activityID)
	if err != nil {
		return TransferData{}, err
	}
	fields, err := listFieldsWith(ctx, q, activityID)
	if err != nil {
		return TransferData{}, err
	}
	return TransferData{Settings: settings, Fields: fields}, nil
}

// ImportInTx validates and creates database settings and field definitions inside tx.
func (r *Repository) ImportInTx(ctx context.Context, tx pgx.Tx, targetActivityID uuid.UUID, data TransferData) error {
	if len(data.Fields) > MaxFieldsPerDatabase {
		return apperr.Invalid("fields", fmt.Sprintf("must have at most %d fields", MaxFieldsPerDatabase))
	}
	settings := data.Settings
	settings.ActivityID = targetActivityID
	settings.OpenAt = normalizeTime(settings.OpenAt)
	settings.CloseAt = normalizeTime(settings.CloseAt)
	if err := validateSettings(settings); err != nil {
		return err
	}

	tr := &txRepo{tx: tx, queries: r.queries.WithTx(tx), activities: r.activities}
	if _, err := tr.CreateSettings(ctx, settings); err != nil {
		return fmt.Errorf("database.ImportInTx: %w", err)
	}
	seenNames := make(map[string]bool, len(data.Fields))
	for i, f := range data.Fields {
		valid, valErr := validateFieldInput(FieldInput{
			Name:        f.Name,
			FieldType:   f.FieldType,
			Description: f.Description,
			Required:    f.Required,
			ShowInList:  f.ShowInList,
			Options:     f.Options,
		})
		if valErr != nil {
			return valErr
		}
		key := strings.ToLower(valid.Name)
		if seenNames[key] {
			return apperr.Invalid("fields", "contains duplicate field name: "+valid.Name)
		}
		seenNames[key] = true
		fid, idErr := uuid.NewV7()
		if idErr != nil {
			return fmt.Errorf("database.ImportInTx: %w", idErr)
		}
		if _, createErr := tr.CreateField(ctx, Field{
			ID:          fid,
			ActivityID:  targetActivityID,
			Position:    int32(i), // #nosec G115 -- bounded by MaxFieldsPerDatabase
			Name:        valid.Name,
			FieldType:   valid.FieldType,
			Description: valid.Description,
			Required:    valid.Required,
			ShowInList:  valid.ShowInList,
			Options:     valid.Options,
		}); createErr != nil {
			return fmt.Errorf("database.ImportInTx: %w", createErr)
		}
	}
	return nil
}
