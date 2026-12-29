package calendar

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// Repository backs TokenStore with sqlc queries on calendar_feed_tokens.
type Repository struct {
	queries *sqlcdb.Queries
}

var _ TokenStore = (*Repository)(nil)

// NewRepository constructs a Repository on pool.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{queries: sqlcdb.New(pool)}
}

// GetFeedTokenByUser implements TokenStore.
func (r *Repository) GetFeedTokenByUser(ctx context.Context, userID uuid.UUID) (FeedTokenRecord, error) {
	row, err := r.queries.GetCalendarFeedTokenByUser(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return FeedTokenRecord{}, fmt.Errorf("calendar.GetFeedTokenByUser: %w", apperr.ErrNotFound)
	}
	if err != nil {
		return FeedTokenRecord{}, fmt.Errorf("calendar.GetFeedTokenByUser: %w", err)
	}
	return FeedTokenRecord{
		UserID:    row.UserID,
		TokenHash: row.TokenHash,
		CreatedAt: row.CreatedAt.UTC(),
		UpdatedAt: row.UpdatedAt.UTC(),
	}, nil
}

// UpsertFeedToken implements TokenStore.
func (r *Repository) UpsertFeedToken(ctx context.Context, userID uuid.UUID, tokenHash string) (FeedTokenRecord, error) {
	row, err := r.queries.UpsertCalendarFeedToken(ctx, sqlcdb.UpsertCalendarFeedTokenParams{
		UserID:    userID,
		TokenHash: tokenHash,
	})
	if err != nil {
		return FeedTokenRecord{}, fmt.Errorf("calendar.UpsertFeedToken: %w", err)
	}
	return FeedTokenRecord{
		UserID:    row.UserID,
		TokenHash: row.TokenHash,
		CreatedAt: row.CreatedAt.UTC(),
		UpdatedAt: row.UpdatedAt.UTC(),
	}, nil
}

// DeleteFeedToken implements TokenStore.
func (r *Repository) DeleteFeedToken(ctx context.Context, userID uuid.UUID) error {
	if _, err := r.queries.DeleteCalendarFeedToken(ctx, userID); err != nil {
		return fmt.Errorf("calendar.DeleteFeedToken: %w", err)
	}
	return nil
}

// GetFeedUserByTokenHash implements TokenStore.
func (r *Repository) GetFeedUserByTokenHash(ctx context.Context, tokenHash string) (uuid.UUID, error) {
	row, err := r.queries.GetCalendarFeedUserByTokenHash(ctx, tokenHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, fmt.Errorf("calendar.GetFeedUserByTokenHash: %w", apperr.ErrNotFound)
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("calendar.GetFeedUserByTokenHash: %w", err)
	}
	return row.UserID, nil
}
