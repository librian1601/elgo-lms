package site

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/db"
)

var _ PortalStore = (*Repository)(nil)

func portalError(operation string, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("site.%s: %w", operation, apperr.ErrNotFound)
	}
	return fmt.Errorf("site.%s: %w", operation, err)
}

func utcPointer(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	utc := t.UTC()
	return &utc
}

// The announcement queries return identical row shapes.
func toAnnouncement(row sqlcdb.LockPortalAnnouncementRow) Announcement {
	return Announcement{
		ID: row.ID, Title: row.Title, BodyHTML: row.BodyHtml, Published: row.Published, Pinned: row.Pinned,
		PublishedAt: utcPointer(row.PublishedAt), CreatedBy: row.CreatedBy,
		CreatedAt: row.CreatedAt.UTC(), UpdatedAt: row.UpdatedAt.UTC(),
	}
}

// So do the agenda queries.
func toAgendaItem(row sqlcdb.LockPortalAgendaItemRow) AgendaItem {
	return AgendaItem{
		ID: row.ID, Title: row.Title, Description: row.Description, StartsAt: row.StartsAt.UTC(),
		EndsAt: utcPointer(row.EndsAt), Location: row.Location, Published: row.Published,
		CreatedBy: row.CreatedBy, CreatedAt: row.CreatedAt.UTC(), UpdatedAt: row.UpdatedAt.UTC(),
	}
}

// ListAnnouncements implements PortalStore.
func (r *Repository) ListAnnouncements(ctx context.Context, includeUnpublished bool, limit, offset int) ([]Announcement, int64, error) {
	total, err := r.queries.CountPortalAnnouncements(ctx, includeUnpublished)
	if err != nil {
		return nil, 0, portalError("ListAnnouncements", err)
	}
	rows, err := r.queries.ListPortalAnnouncements(ctx, sqlcdb.ListPortalAnnouncementsParams{
		IncludeUnpublished: includeUnpublished,
		PageLimit:          int32(limit), PageOffset: int32(offset), //nolint:gosec // bounded by the service
	})
	if err != nil {
		return nil, 0, portalError("ListAnnouncements", err)
	}
	items := make([]Announcement, len(rows))
	for i, row := range rows {
		items[i] = toAnnouncement(sqlcdb.LockPortalAnnouncementRow(row))
	}
	return items, total, nil
}

// CreateAnnouncement implements PortalStore.
func (r *Repository) CreateAnnouncement(ctx context.Context, item Announcement) (Announcement, error) {
	row, err := r.queries.CreatePortalAnnouncement(ctx, sqlcdb.CreatePortalAnnouncementParams{
		ID: item.ID, Title: item.Title, BodyHtml: item.BodyHTML, Published: item.Published,
		Pinned: item.Pinned, PublishedAt: item.PublishedAt, CreatedBy: item.CreatedBy,
	})
	if err != nil {
		return Announcement{}, portalError("CreateAnnouncement", err)
	}
	return toAnnouncement(sqlcdb.LockPortalAnnouncementRow(row)), nil
}

// UpdateAnnouncement implements PortalStore.
func (r *Repository) UpdateAnnouncement(ctx context.Context, id uuid.UUID, mutate func(*Announcement) error) (Announcement, error) {
	var saved Announcement
	err := db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := sqlcdb.New(tx)
		locked, err := q.LockPortalAnnouncement(ctx, id)
		if err != nil {
			return portalError("UpdateAnnouncement", err)
		}
		item := toAnnouncement(locked)
		if err = mutate(&item); err != nil {
			return err
		}
		row, err := q.UpdatePortalAnnouncement(ctx, sqlcdb.UpdatePortalAnnouncementParams{
			ID: id, Title: item.Title, BodyHtml: item.BodyHTML, Published: item.Published,
			Pinned: item.Pinned, PublishedAt: item.PublishedAt,
		})
		if err != nil {
			return portalError("UpdateAnnouncement", err)
		}
		saved = toAnnouncement(sqlcdb.LockPortalAnnouncementRow(row))
		return nil
	})
	return saved, err
}

// DeleteAnnouncement implements PortalStore.
func (r *Repository) DeleteAnnouncement(ctx context.Context, id uuid.UUID) error {
	affected, err := r.queries.SoftDeletePortalAnnouncement(ctx, id)
	if err != nil {
		return portalError("DeleteAnnouncement", err)
	}
	if affected == 0 {
		return portalError("DeleteAnnouncement", pgx.ErrNoRows)
	}
	return nil
}

// ListAgenda implements PortalStore.
func (r *Repository) ListAgenda(ctx context.Context, includeUnpublished bool, upcomingAfter *time.Time, limit, offset int) ([]AgendaItem, int64, error) {
	total, err := r.queries.CountPortalAgendaItems(ctx, sqlcdb.CountPortalAgendaItemsParams{
		IncludeUnpublished: includeUnpublished, UpcomingAfter: upcomingAfter,
	})
	if err != nil {
		return nil, 0, portalError("ListAgenda", err)
	}
	rows, err := r.queries.ListPortalAgendaItems(ctx, sqlcdb.ListPortalAgendaItemsParams{
		IncludeUnpublished: includeUnpublished, UpcomingAfter: upcomingAfter,
		PageLimit: int32(limit), PageOffset: int32(offset), //nolint:gosec // bounded by the service
	})
	if err != nil {
		return nil, 0, portalError("ListAgenda", err)
	}
	items := make([]AgendaItem, len(rows))
	for i, row := range rows {
		items[i] = toAgendaItem(sqlcdb.LockPortalAgendaItemRow(row))
	}
	return items, total, nil
}

// CreateAgendaItem implements PortalStore.
func (r *Repository) CreateAgendaItem(ctx context.Context, item AgendaItem) (AgendaItem, error) {
	row, err := r.queries.CreatePortalAgendaItem(ctx, sqlcdb.CreatePortalAgendaItemParams{
		ID: item.ID, Title: item.Title, Description: item.Description, StartsAt: item.StartsAt,
		EndsAt: item.EndsAt, Location: item.Location, Published: item.Published, CreatedBy: item.CreatedBy,
	})
	if err != nil {
		return AgendaItem{}, portalError("CreateAgendaItem", err)
	}
	return toAgendaItem(sqlcdb.LockPortalAgendaItemRow(row)), nil
}

// UpdateAgendaItem implements PortalStore.
func (r *Repository) UpdateAgendaItem(ctx context.Context, id uuid.UUID, mutate func(*AgendaItem) error) (AgendaItem, error) {
	var saved AgendaItem
	err := db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := sqlcdb.New(tx)
		locked, err := q.LockPortalAgendaItem(ctx, id)
		if err != nil {
			return portalError("UpdateAgendaItem", err)
		}
		item := toAgendaItem(locked)
		if err = mutate(&item); err != nil {
			return err
		}
		row, err := q.UpdatePortalAgendaItem(ctx, sqlcdb.UpdatePortalAgendaItemParams{
			ID: id, Title: item.Title, Description: item.Description, StartsAt: item.StartsAt,
			EndsAt: item.EndsAt, Location: item.Location, Published: item.Published,
		})
		if err != nil {
			return portalError("UpdateAgendaItem", err)
		}
		saved = toAgendaItem(sqlcdb.LockPortalAgendaItemRow(row))
		return nil
	})
	return saved, err
}

// DeleteAgendaItem implements PortalStore.
func (r *Repository) DeleteAgendaItem(ctx context.Context, id uuid.UUID) error {
	affected, err := r.queries.SoftDeletePortalAgendaItem(ctx, id)
	if err != nil {
		return portalError("DeleteAgendaItem", err)
	}
	if affected == 0 {
		return portalError("DeleteAgendaItem", pgx.ErrNoRows)
	}
	return nil
}

// ListPublishedAgendaInRange returns published portal agenda items overlapping
// [fromAt, toAt], used by modules/calendar via an adapter (zero cross-module SQL).
func (r *Repository) ListPublishedAgendaInRange(ctx context.Context, fromAt, toAt time.Time) ([]AgendaItem, error) {
	rows, err := r.queries.ListPortalAgendaItemsInRange(ctx, sqlcdb.ListPortalAgendaItemsInRangeParams{
		FromAt: fromAt.UTC(),
		ToAt:   toAt.UTC(),
	})
	if err != nil {
		return nil, portalError("ListPublishedAgendaInRange", err)
	}
	items := make([]AgendaItem, len(rows))
	for i, row := range rows {
		items[i] = toAgendaItem(sqlcdb.LockPortalAgendaItemRow(row))
	}
	return items, nil
}

// GetAnnouncementByID fetches one live portal announcement by ID for event
// subscribers (such as modules/notification).
func (r *Repository) GetAnnouncementByID(ctx context.Context, id uuid.UUID) (Announcement, error) {
	row, err := r.queries.GetPortalAnnouncementByID(ctx, id)
	if err != nil {
		return Announcement{}, portalError("GetAnnouncementByID", err)
	}
	return toAnnouncement(sqlcdb.LockPortalAnnouncementRow(row)), nil
}

// GetAgendaItemByID fetches one live portal agenda item by ID for event
// subscribers (such as modules/notification).
func (r *Repository) GetAgendaItemByID(ctx context.Context, id uuid.UUID) (AgendaItem, error) {
	row, err := r.queries.GetPortalAgendaItemByID(ctx, id)
	if err != nil {
		return AgendaItem{}, portalError("GetAgendaItemByID", err)
	}
	return toAgendaItem(sqlcdb.LockPortalAgendaItemRow(row)), nil
}
