package notification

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

// Repository backs Store with sqlc queries on notifications and notification_preferences.
type Repository struct {
	queries *sqlcdb.Queries
	pool    *pgxpool.Pool
}

var _ Store = (*Repository)(nil)

// NewRepository creates a Repository on pool.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{queries: sqlcdb.New(pool), pool: pool}
}

// CreateBatch implements Store using one unnest-based batch INSERT per call.
func (r *Repository) CreateBatch(ctx context.Context, items []Notification) ([]Notification, error) {
	if len(items) == 0 {
		return nil, nil
	}
	first := items[0]
	metaRaw, err := marshalMetadata(first.Metadata)
	if err != nil {
		return nil, fmt.Errorf("notification.CreateBatch: %w", err)
	}
	ids := make([]uuid.UUID, len(items))
	userIDs := make([]uuid.UUID, len(items))
	for i, item := range items {
		ids[i] = item.ID
		userIDs[i] = item.UserID
	}
	rows, err := r.queries.CreateNotificationsBatch(ctx, sqlcdb.CreateNotificationsBatchParams{
		Ids:       ids,
		UserIds:   userIDs,
		Category:  string(first.Category),
		EventType: first.EventType,
		Title:     first.Title,
		Body:      first.Body,
		LinkUrl:   first.LinkURL,
		Metadata:  metaRaw,
		CreatedAt: first.CreatedAt.UTC(),
	})
	if err != nil {
		return nil, fmt.Errorf("notification.CreateBatch: %w", err)
	}
	out := make([]Notification, len(rows))
	for i, row := range rows {
		out[i] = mapNotification(row)
	}
	return out, nil
}

// List implements Store.
func (r *Repository) List(ctx context.Context, userID uuid.UUID, unreadOnly bool, category Category, cursor *listCursor, limit int) ([]Notification, error) {
	params := sqlcdb.ListNotificationsParams{
		UserID:     userID,
		UnreadOnly: unreadOnly,
		Category:   string(category),
		PageLimit:  int32(limit), // #nosec G115 -- bounded by service (<= 101)
	}
	if cursor != nil {
		params.HasCursor = true
		params.CursorCreatedAt = cursor.CreatedAt.UTC()
		params.CursorID = cursor.ID
	}
	rows, err := r.queries.ListNotifications(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("notification.List: %w", err)
	}
	out := make([]Notification, len(rows))
	for i, row := range rows {
		out[i] = mapNotification(row)
	}
	return out, nil
}

// CountUnread implements Store.
func (r *Repository) CountUnread(ctx context.Context, userID uuid.UUID) (int64, error) {
	count, err := r.queries.CountUnreadNotifications(ctx, userID)
	if err != nil {
		return 0, fmt.Errorf("notification.CountUnread: %w", err)
	}
	return count, nil
}

// CountUnreadByUsers implements Store.
func (r *Repository) CountUnreadByUsers(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]int64, error) {
	if len(userIDs) == 0 {
		return map[uuid.UUID]int64{}, nil
	}
	rows, err := r.queries.CountUnreadNotificationsByUsers(ctx, userIDs)
	if err != nil {
		return nil, fmt.Errorf("notification.CountUnreadByUsers: %w", err)
	}
	out := make(map[uuid.UUID]int64, len(rows))
	for _, row := range rows {
		out[row.UserID] = row.UnreadCount
	}
	return out, nil
}

// MarkRead implements Store.
func (r *Repository) MarkRead(ctx context.Context, userID, notificationID uuid.UUID) (Notification, error) {
	row, err := r.queries.MarkNotificationRead(ctx, sqlcdb.MarkNotificationReadParams{
		ID:     notificationID,
		UserID: userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Notification{}, fmt.Errorf("notification.MarkRead: %w", apperr.ErrNotFound)
	}
	if err != nil {
		return Notification{}, fmt.Errorf("notification.MarkRead: %w", err)
	}
	return mapNotification(row), nil
}

// MarkAllRead implements Store.
func (r *Repository) MarkAllRead(ctx context.Context, userID uuid.UUID) (int64, error) {
	updated, err := r.queries.MarkAllNotificationsRead(ctx, userID)
	if err != nil {
		return 0, fmt.Errorf("notification.MarkAllRead: %w", err)
	}
	return updated, nil
}

// ListPreferences implements Store.
func (r *Repository) ListPreferences(ctx context.Context, userID uuid.UUID) ([]Preference, error) {
	rows, err := r.queries.ListNotificationPreferences(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("notification.ListPreferences: %w", err)
	}
	out := make([]Preference, len(rows))
	for i, row := range rows {
		updatedAt := row.UpdatedAt.UTC()
		out[i] = Preference{
			Category:     Category(row.Category),
			InAppEnabled: row.InAppEnabled,
			EmailEnabled: row.EmailEnabled,
			UpdatedAt:    &updatedAt,
		}
	}
	return out, nil
}

// ListPreferencesForUsers implements Store.
func (r *Repository) ListPreferencesForUsers(ctx context.Context, userIDs []uuid.UUID, category Category) (map[uuid.UUID]Preference, error) {
	if len(userIDs) == 0 {
		return map[uuid.UUID]Preference{}, nil
	}
	rows, err := r.queries.ListNotificationPreferencesForUsers(ctx, sqlcdb.ListNotificationPreferencesForUsersParams{
		UserIds:  userIDs,
		Category: string(category),
	})
	if err != nil {
		return nil, fmt.Errorf("notification.ListPreferencesForUsers: %w", err)
	}
	out := make(map[uuid.UUID]Preference, len(rows))
	for _, row := range rows {
		updatedAt := row.UpdatedAt.UTC()
		out[row.UserID] = Preference{
			Category:     Category(row.Category),
			InAppEnabled: row.InAppEnabled,
			EmailEnabled: row.EmailEnabled,
			UpdatedAt:    &updatedAt,
		}
	}
	return out, nil
}

// UpsertPreferences implements Store inside one transaction.
func (r *Repository) UpsertPreferences(ctx context.Context, userID uuid.UUID, items []PreferenceInput) ([]Preference, error) {
	var out []Preference
	err := db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := sqlcdb.New(tx)
		for _, item := range items {
			if _, txErr := q.UpsertNotificationPreference(ctx, sqlcdb.UpsertNotificationPreferenceParams{
				UserID:       userID,
				Category:     string(item.Category),
				InAppEnabled: item.InAppEnabled,
				EmailEnabled: item.EmailEnabled,
			}); txErr != nil {
				return fmt.Errorf("upsert preference %q: %w", item.Category, txErr)
			}
		}
		rows, txErr := q.ListNotificationPreferences(ctx, userID)
		if txErr != nil {
			return fmt.Errorf("list preferences after upsert: %w", txErr)
		}
		out = make([]Preference, len(rows))
		for i, row := range rows {
			updatedAt := row.UpdatedAt.UTC()
			out[i] = Preference{
				Category:     Category(row.Category),
				InAppEnabled: row.InAppEnabled,
				EmailEnabled: row.EmailEnabled,
				UpdatedAt:    &updatedAt,
			}
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("notification.UpsertPreferences: %w", err)
	}
	return out, nil
}

func mapNotification(row sqlcdb.Notification) Notification {
	var readAt *time.Time
	if row.ReadAt != nil {
		t := row.ReadAt.UTC()
		readAt = &t
	}
	return Notification{
		ID:        row.ID,
		UserID:    row.UserID,
		Category:  Category(row.Category),
		EventType: row.EventType,
		Title:     row.Title,
		Body:      row.Body,
		LinkURL:   row.LinkUrl,
		Metadata:  unmarshalMetadata(row.Metadata),
		ReadAt:    readAt,
		CreatedAt: row.CreatedAt.UTC(),
	}
}
