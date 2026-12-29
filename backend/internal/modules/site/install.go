package site

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
)

// SeedSettings saves the default locale of a new installation inside tx, which
// the caller commits. The installer clears the cache once the transaction has
// committed, and no event is published: the event bus does not run yet.
func SeedSettings(ctx context.Context, tx pgx.Tx, locale Locale, actorID uuid.UUID) error {
	in := Input{DefaultLocale: locale}
	if err := Validate(in); err != nil {
		return err
	}
	payload, err := json.Marshal(storedPayload{DefaultLocale: in.DefaultLocale})
	if err != nil {
		return fmt.Errorf("site.SeedSettings: marshal payload: %w", err)
	}
	_, err = sqlcdb.New(tx).UpsertSiteSettings(ctx, sqlcdb.UpsertSiteSettingsParams{
		Payload:   payload,
		Metadata:  []byte(`{}`),
		UpdatedBy: &actorID,
	})
	if err != nil {
		return fmt.Errorf("site.SeedSettings: %w", err)
	}
	return nil
}
