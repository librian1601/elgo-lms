package glossary

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ExportInTx loads one glossary's settings inside tx without learner entries.
func (r *Repository) ExportInTx(ctx context.Context, tx pgx.Tx, activityID uuid.UUID) (Settings, error) {
	return reader{queries: r.queries.WithTx(tx)}.GetSettings(ctx, activityID)
}

// ImportInTx creates glossary settings for targetActivityID inside tx.
func (r *Repository) ImportInTx(ctx context.Context, tx pgx.Tx, targetActivityID uuid.UUID, settings Settings) error {
	settings.ActivityID = targetActivityID
	t := &transaction{reader: reader{queries: r.queries.WithTx(tx)}, tx: tx, activities: r.activities}
	if _, err := t.CreateSettings(ctx, settings); err != nil {
		return fmt.Errorf("glossary.ImportInTx: %w", err)
	}
	return nil
}
