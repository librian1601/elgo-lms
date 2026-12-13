package site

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
)

// Record is the persisted site_settings row of institution_settings.
type Record struct {
	Payload   []byte
	UpdatedAt time.Time
}

// Store is the persistence contract used by Service.
type Store interface {
	// Get returns apperr.ErrNotFound while no settings have been saved.
	Get(ctx context.Context) (Record, error)
	// Upsert saves payload in a single statement, so the change is committed
	// when it returns without error.
	Upsert(ctx context.Context, payload []byte, updatedBy uuid.UUID) (Record, error)
}

// Repository backs Store with sqlc queries on PostgreSQL.
type Repository struct {
	queries *sqlcdb.Queries
	pool    *pgxpool.Pool
}

var _ Store = (*Repository)(nil)

// NewRepository creates a Repository on pool.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{queries: sqlcdb.New(pool), pool: pool}
}

// Get implements Store.
func (r *Repository) Get(ctx context.Context) (Record, error) {
	row, err := r.queries.GetSiteSettings(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return Record{}, fmt.Errorf("site.Get: %w", apperr.ErrNotFound)
	}
	if err != nil {
		return Record{}, fmt.Errorf("site.Get: %w", err)
	}
	return mapRecord(row), nil
}

// Upsert implements Store.
func (r *Repository) Upsert(ctx context.Context, payload []byte, updatedBy uuid.UUID) (Record, error) {
	row, err := r.queries.UpsertSiteSettings(ctx, sqlcdb.UpsertSiteSettingsParams{
		Payload:   payload,
		Metadata:  []byte(`{}`),
		UpdatedBy: &updatedBy,
	})
	if err != nil {
		return Record{}, fmt.Errorf("site.Upsert: %w", err)
	}
	return mapRecord(row), nil
}

func mapRecord(row sqlcdb.InstitutionSetting) Record {
	return Record{
		Payload:   row.Payload,
		UpdatedAt: row.UpdatedAt.UTC(),
	}
}
