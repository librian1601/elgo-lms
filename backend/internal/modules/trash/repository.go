package trash

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/db"
)

// Codes of a delete that rows elsewhere still need: an ON DELETE RESTRICT key
// raises restrict_violation, a NO ACTION key (also when deferred to COMMIT)
// foreign_key_violation.
const (
	foreignKeyViolation = "23503"
	restrictViolation   = "23001"
)

// Repository keeps the trash_settings row and opens the transactions in which
// the modules purge their rows.
type Repository struct {
	q    *sqlcdb.Queries
	pool *pgxpool.Pool
}

var _ Store = (*Repository)(nil)

// NewRepository creates a Repository on pool.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{q: sqlcdb.New(pool), pool: pool}
}

// GetSettings returns the retention. A database without the row (it is
// created with the table) purges nothing on its own.
func (r *Repository) GetSettings(ctx context.Context) (Settings, error) {
	row, err := r.q.GetTrashSettings(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return Settings{}, nil
	}
	if err != nil {
		return Settings{}, fmt.Errorf("trash.GetSettings: %w", err)
	}
	return settingsFrom(row.TrashRetentionDays, row.UpdatedBy, row.UpdatedAt), nil
}

// SaveSettings stores the retention.
func (r *Repository) SaveSettings(ctx context.Context, retentionDays int, updatedBy uuid.UUID) (Settings, error) {
	row, err := r.q.UpdateTrashSettings(ctx, sqlcdb.UpdateTrashSettingsParams{
		TrashRetentionDays: int32(retentionDays), // #nosec G115 -- the service keeps it within 0..MaxRetentionDays
		UpdatedBy:          &updatedBy,
	})
	if err != nil {
		return Settings{}, fmt.Errorf("trash.SaveSettings: %w", err)
	}
	return settingsFrom(row.TrashRetentionDays, row.UpdatedBy, row.UpdatedAt), nil
}

func settingsFrom(days int32, updatedBy *uuid.UUID, updatedAt time.Time) Settings {
	return Settings{RetentionDays: int(days), UpdatedBy: updatedBy, UpdatedAt: &updatedAt}
}

// InTx runs fn in one transaction. A delete that rows elsewhere still need is
// reported as CodeEntityInUse: whether a RESTRICT key refused it at once,
// somewhere down a cascade, or a deferred key (the question_id of quiz slots
// and responses) failed the COMMIT. The modules map the keys they expect
// themselves, with a more precise message.
func (r *Repository) InTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	err := db.WithTx(ctx, r.pool, fn)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && (pgErr.Code == foreignKeyViolation || pgErr.Code == restrictViolation) {
		return fmt.Errorf("trash.InTx: %s: %w", pgErr.ConstraintName, apperr.Conflict(CodeEntityInUse,
			"other records still use this item; purge them first"))
	}
	return err
}
