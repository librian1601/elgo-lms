package theme

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/db"
)

// Record is the persisted institution_settings row owned by the theme module.
type Record struct {
	Key       string
	Payload   []byte
	Metadata  []byte
	UpdatedBy *uuid.UUID
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Querier is the persistence contract used by Service.
type Querier interface {
	GetSetting(ctx context.Context, key string) (Record, error)
	UpsertSetting(ctx context.Context, key string, payload, metadata []byte, updatedBy *uuid.UUID) (Record, error)
	DeleteSetting(ctx context.Context, key string) (Record, bool, error)
}

// Store is a Querier that also supports PostgreSQL transactions.
type Store interface {
	Querier
	InTx(ctx context.Context, fn func(Querier) error) error
}

// Repository backs Store with sqlc queries on PostgreSQL.
type Repository struct {
	pool    *pgxpool.Pool
	queries *sqlcdb.Queries
}

var _ Store = (*Repository)(nil)

// NewRepository creates a Repository on pool.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool, queries: sqlcdb.New(pool)}
}

// InTx executes fn inside a single database transaction.
func (r *Repository) InTx(ctx context.Context, fn func(Querier) error) error {
	return db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		return fn(&Repository{pool: r.pool, queries: r.queries.WithTx(tx)})
	})
}

// GetSetting reads one row from institution_settings.
func (r *Repository) GetSetting(ctx context.Context, key string) (Record, error) {
	row, err := r.queries.GetInstitutionSetting(ctx, key)
	if errors.Is(err, pgx.ErrNoRows) {
		return Record{}, fmt.Errorf("theme.GetSetting: %w", apperr.ErrNotFound)
	}
	if err != nil {
		return Record{}, fmt.Errorf("theme.GetSetting: %w", err)
	}
	return mapRecord(row), nil
}

// UpsertSetting inserts or replaces one row in institution_settings.
func (r *Repository) UpsertSetting(ctx context.Context, key string, payload, metadata []byte, updatedBy *uuid.UUID) (Record, error) {
	if len(metadata) == 0 {
		metadata = []byte(`{}`)
	}
	row, err := r.queries.UpsertInstitutionSetting(ctx, sqlcdb.UpsertInstitutionSettingParams{
		Key:       key,
		Payload:   payload,
		Metadata:  metadata,
		UpdatedBy: updatedBy,
	})
	if err != nil {
		return Record{}, fmt.Errorf("theme.UpsertSetting: %w", err)
	}
	return mapRecord(row), nil
}

// DeleteSetting removes one row from institution_settings. deleted is false if
// no row existed.
func (r *Repository) DeleteSetting(ctx context.Context, key string) (Record, bool, error) {
	row, err := r.queries.DeleteInstitutionSetting(ctx, key)
	if errors.Is(err, pgx.ErrNoRows) {
		return Record{}, false, nil
	}
	if err != nil {
		return Record{}, false, fmt.Errorf("theme.DeleteSetting: %w", err)
	}
	return mapRecord(row), true, nil
}

func mapRecord(row sqlcdb.InstitutionSetting) Record {
	return Record{
		Key:       row.Key,
		Payload:   row.Payload,
		Metadata:  row.Metadata,
		UpdatedBy: row.UpdatedBy,
		CreatedAt: row.CreatedAt.UTC(),
		UpdatedAt: row.UpdatedAt.UTC(),
	}
}
