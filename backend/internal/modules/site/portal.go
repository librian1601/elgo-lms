package site

// Portal content: the announcements and agenda of the public home page.
// Everybody reads what is published; system:manage writes, and may read drafts.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/sanitize"
)

const (
	// maxLineLen bounds titles and locations.
	maxLineLen        = 200
	maxDescriptionLen = 10000
	maxBodyLen        = 100000
	// DefaultPageSize and MaxPageSize bound the portal listings.
	DefaultPageSize = 20
	MaxPageSize     = 100
)

// Announcement is a news item of the portal.
type Announcement struct {
	ID        uuid.UUID
	Title     string
	BodyHTML  string
	Published bool
	Pinned    bool
	// PublishedAt is when the item was first published; nil for one that never
	// was.
	PublishedAt *time.Time
	CreatedBy   uuid.UUID
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// AnnouncementInput is the input of CreateAnnouncement.
type AnnouncementInput struct {
	Title     string
	BodyHTML  string
	Published bool
	Pinned    bool
}

// AnnouncementChanges is the partial update input of UpdateAnnouncement.
type AnnouncementChanges struct {
	Title     *string
	BodyHTML  *string
	Published *bool
	Pinned    *bool
}

// AgendaItem is a dated event of the portal.
type AgendaItem struct {
	ID          uuid.UUID
	Title       string
	Description string
	StartsAt    time.Time
	EndsAt      *time.Time
	Location    string
	Published   bool
	CreatedBy   uuid.UUID
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// AgendaInput is the input of CreateAgendaItem.
type AgendaInput struct {
	Title       string
	Description string
	StartsAt    time.Time
	EndsAt      *time.Time
	Location    string
	Published   bool
}

// AgendaChanges is the partial update input of UpdateAgendaItem. SetEndsAt
// tells an end that is removed (EndsAt nil) from one that is left as it is.
type AgendaChanges struct {
	Title       *string
	Description *string
	StartsAt    *time.Time
	SetEndsAt   bool
	EndsAt      *time.Time
	Location    *string
	Published   *bool
}

// PortalQuery selects part of a portal listing.
type PortalQuery struct {
	Limit  int
	Offset int
	// IncludeUnpublished is honoured for system:manage only.
	IncludeUnpublished bool
}

// AgendaQuery selects part of the agenda.
type AgendaQuery struct {
	PortalQuery
	// Upcoming leaves out the items that are over.
	Upcoming bool
}

// PortalList is one page of a listing and the total number of items.
type PortalList[T any] struct {
	Items  []T
	Total  int64
	Limit  int
	Offset int
}

// PortalStore is the persistence of the portal content. Its update methods lock
// the row, apply mutate and save in one transaction.
type PortalStore interface {
	ListAnnouncements(ctx context.Context, includeUnpublished bool, limit, offset int) ([]Announcement, int64, error)
	CreateAnnouncement(ctx context.Context, item Announcement) (Announcement, error)
	UpdateAnnouncement(ctx context.Context, id uuid.UUID, mutate func(*Announcement) error) (Announcement, error)
	DeleteAnnouncement(ctx context.Context, id uuid.UUID) error

	// ListAgenda returns the items by start time; upcomingAfter, when set,
	// leaves out those that ended before it.
	ListAgenda(ctx context.Context, includeUnpublished bool, upcomingAfter *time.Time, limit, offset int) ([]AgendaItem, int64, error)
	CreateAgendaItem(ctx context.Context, item AgendaItem) (AgendaItem, error)
	UpdateAgendaItem(ctx context.Context, id uuid.UUID, mutate func(*AgendaItem) error) (AgendaItem, error)
	DeleteAgendaItem(ctx context.Context, id uuid.UUID) error
}

// ---- reading ----

// visibility normalizes q and decides whether viewer, nil for an anonymous
// visitor, gets the drafts they asked for. Everybody else gets what is
// published.
func (s *Service) visibility(ctx context.Context, viewer *uuid.UUID, q PortalQuery) (PortalQuery, error) {
	if q.Limit == 0 {
		q.Limit = DefaultPageSize
	}
	if q.Limit < 1 || q.Limit > MaxPageSize {
		return PortalQuery{}, apperr.Invalid("limit", "must be between 1 and 100")
	}
	if q.Offset < 0 || q.Offset > 1<<30 {
		return PortalQuery{}, apperr.Invalid("offset", "is out of range")
	}
	if !q.IncludeUnpublished {
		return q, nil
	}
	q.IncludeUnpublished = false
	if viewer == nil {
		return q, nil
	}
	err := s.authorizeManage(ctx, *viewer)
	switch {
	case err == nil:
		q.IncludeUnpublished = true
	case !errors.Is(err, apperr.ErrForbidden):
		return PortalQuery{}, err
	}
	return q, nil
}

// ListAnnouncements returns pinned announcements first, then the newest.
func (s *Service) ListAnnouncements(ctx context.Context, viewer *uuid.UUID, query PortalQuery) (PortalList[Announcement], error) {
	query, err := s.visibility(ctx, viewer, query)
	if err != nil {
		return PortalList[Announcement]{}, fmt.Errorf("site.ListAnnouncements: %w", err)
	}
	items, total, err := s.portal.ListAnnouncements(ctx, query.IncludeUnpublished, query.Limit, query.Offset)
	if err != nil {
		return PortalList[Announcement]{}, fmt.Errorf("site.ListAnnouncements: %w", err)
	}
	return PortalList[Announcement]{Items: items, Total: total, Limit: query.Limit, Offset: query.Offset}, nil
}

// ListAgenda returns the agenda in the order it happens.
func (s *Service) ListAgenda(ctx context.Context, viewer *uuid.UUID, query AgendaQuery) (PortalList[AgendaItem], error) {
	base, err := s.visibility(ctx, viewer, query.PortalQuery)
	if err != nil {
		return PortalList[AgendaItem]{}, fmt.Errorf("site.ListAgenda: %w", err)
	}
	var after *time.Time
	if query.Upcoming {
		now := s.now().UTC()
		after = &now
	}
	items, total, err := s.portal.ListAgenda(ctx, base.IncludeUnpublished, after, base.Limit, base.Offset)
	if err != nil {
		return PortalList[AgendaItem]{}, fmt.Errorf("site.ListAgenda: %w", err)
	}
	return PortalList[AgendaItem]{Items: items, Total: total, Limit: base.Limit, Offset: base.Offset}, nil
}

// ---- announcements ----

// CreateAnnouncement requires system:manage.
func (s *Service) CreateAnnouncement(ctx context.Context, actorID uuid.UUID, in AnnouncementInput) (Announcement, error) {
	if err := s.authorizeManage(ctx, actorID); err != nil {
		return Announcement{}, err
	}
	title, err := lineField("title", in.Title, true)
	if err != nil {
		return Announcement{}, err
	}
	body, err := announcementBody(in.BodyHTML)
	if err != nil {
		return Announcement{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Announcement{}, fmt.Errorf("site.CreateAnnouncement: %w", err)
	}
	item := Announcement{
		ID: id, Title: title, BodyHTML: body, Published: in.Published, Pinned: in.Pinned, CreatedBy: actorID,
	}
	s.stampPublished(&item)
	saved, err := s.portal.CreateAnnouncement(ctx, item)
	if err != nil {
		return Announcement{}, fmt.Errorf("site.CreateAnnouncement: %w", err)
	}
	s.publish(ctx, AnnouncementChanged{s.portalChange(saved.ID, ActionCreated, actorID)})
	return saved, nil
}

// UpdateAnnouncement requires system:manage.
func (s *Service) UpdateAnnouncement(ctx context.Context, actorID, id uuid.UUID, changes AnnouncementChanges) (Announcement, error) {
	if err := s.authorizeManage(ctx, actorID); err != nil {
		return Announcement{}, err
	}
	saved, err := s.portal.UpdateAnnouncement(ctx, id, func(item *Announcement) error {
		var fieldErr error
		if changes.Title != nil {
			if item.Title, fieldErr = lineField("title", *changes.Title, true); fieldErr != nil {
				return fieldErr
			}
		}
		if changes.BodyHTML != nil {
			if item.BodyHTML, fieldErr = announcementBody(*changes.BodyHTML); fieldErr != nil {
				return fieldErr
			}
		}
		if changes.Published != nil {
			item.Published = *changes.Published
		}
		if changes.Pinned != nil {
			item.Pinned = *changes.Pinned
		}
		s.stampPublished(item)
		return nil
	})
	if err != nil {
		return Announcement{}, fmt.Errorf("site.UpdateAnnouncement: %w", err)
	}
	s.publish(ctx, AnnouncementChanged{s.portalChange(id, ActionUpdated, actorID)})
	return saved, nil
}

// DeleteAnnouncement soft deletes. It requires system:manage.
func (s *Service) DeleteAnnouncement(ctx context.Context, actorID, id uuid.UUID) error {
	if err := s.authorizeManage(ctx, actorID); err != nil {
		return err
	}
	if err := s.portal.DeleteAnnouncement(ctx, id); err != nil {
		return fmt.Errorf("site.DeleteAnnouncement: %w", err)
	}
	s.publish(ctx, AnnouncementChanged{s.portalChange(id, ActionDeleted, actorID)})
	return nil
}

func (s *Service) stampPublished(item *Announcement) {
	if item.Published && item.PublishedAt == nil {
		now := s.now().UTC()
		item.PublishedAt = &now
	}
}

// announcementBody returns the sanitized rich text, the only form stored.
func announcementBody(raw string) (string, error) {
	if !utf8.ValidString(raw) || strings.ContainsRune(raw, 0) {
		return "", apperr.Invalid("body_html", "contains invalid characters")
	}
	if utf8.RuneCountInString(raw) > maxBodyLen {
		return "", apperr.Invalid("body_html", "is too long")
	}
	clean := sanitize.HTML(raw)
	if sanitize.IsBlank(clean) {
		return "", apperr.Invalid("body_html", "is required")
	}
	return clean, nil
}

// ---- agenda ----

// CreateAgendaItem requires system:manage.
func (s *Service) CreateAgendaItem(ctx context.Context, actorID uuid.UUID, in AgendaInput) (AgendaItem, error) {
	if err := s.authorizeManage(ctx, actorID); err != nil {
		return AgendaItem{}, err
	}
	item := AgendaItem{
		Title: in.Title, Description: in.Description, StartsAt: in.StartsAt, EndsAt: in.EndsAt,
		Location: in.Location, Published: in.Published, CreatedBy: actorID,
	}
	if err := checkAgendaItem(&item); err != nil {
		return AgendaItem{}, err
	}
	var err error
	if item.ID, err = uuid.NewV7(); err != nil {
		return AgendaItem{}, fmt.Errorf("site.CreateAgendaItem: %w", err)
	}
	saved, err := s.portal.CreateAgendaItem(ctx, item)
	if err != nil {
		return AgendaItem{}, fmt.Errorf("site.CreateAgendaItem: %w", err)
	}
	s.publish(ctx, AgendaChanged{s.portalChange(saved.ID, ActionCreated, actorID)})
	return saved, nil
}

// UpdateAgendaItem requires system:manage.
func (s *Service) UpdateAgendaItem(ctx context.Context, actorID, id uuid.UUID, changes AgendaChanges) (AgendaItem, error) {
	if err := s.authorizeManage(ctx, actorID); err != nil {
		return AgendaItem{}, err
	}
	saved, err := s.portal.UpdateAgendaItem(ctx, id, func(item *AgendaItem) error {
		if changes.Title != nil {
			item.Title = *changes.Title
		}
		if changes.Description != nil {
			item.Description = *changes.Description
		}
		if changes.StartsAt != nil {
			item.StartsAt = *changes.StartsAt
		}
		if changes.SetEndsAt {
			item.EndsAt = changes.EndsAt
		}
		if changes.Location != nil {
			item.Location = *changes.Location
		}
		if changes.Published != nil {
			item.Published = *changes.Published
		}
		return checkAgendaItem(item)
	})
	if err != nil {
		return AgendaItem{}, fmt.Errorf("site.UpdateAgendaItem: %w", err)
	}
	s.publish(ctx, AgendaChanged{s.portalChange(id, ActionUpdated, actorID)})
	return saved, nil
}

// DeleteAgendaItem soft deletes. It requires system:manage.
func (s *Service) DeleteAgendaItem(ctx context.Context, actorID, id uuid.UUID) error {
	if err := s.authorizeManage(ctx, actorID); err != nil {
		return err
	}
	if err := s.portal.DeleteAgendaItem(ctx, id); err != nil {
		return fmt.Errorf("site.DeleteAgendaItem: %w", err)
	}
	s.publish(ctx, AgendaChanged{s.portalChange(id, ActionDeleted, actorID)})
	return nil
}

// checkAgendaItem trims and validates the whole item, so that a partial update
// cannot leave an end before its start.
func checkAgendaItem(item *AgendaItem) error {
	var err error
	if item.Title, err = lineField("title", item.Title, true); err != nil {
		return err
	}
	if item.Location, err = lineField("location", item.Location, false); err != nil {
		return err
	}
	if !utf8.ValidString(item.Description) || strings.ContainsRune(item.Description, 0) {
		return apperr.Invalid("description", "contains invalid characters")
	}
	if utf8.RuneCountInString(item.Description) > maxDescriptionLen {
		return apperr.Invalid("description", "is too long")
	}
	if item.StartsAt.IsZero() {
		return apperr.Invalid("starts_at", "is required")
	}
	item.StartsAt = item.StartsAt.UTC()
	if item.EndsAt != nil {
		end := item.EndsAt.UTC()
		if end.Before(item.StartsAt) {
			return apperr.Invalid("ends_at", "must not be before starts_at")
		}
		item.EndsAt = &end
	}
	return nil
}

// lineField trims and checks a single line of text.
func lineField(field, raw string, required bool) (string, error) {
	value := strings.TrimSpace(raw)
	switch {
	case !utf8.ValidString(value) || strings.ContainsFunc(value, unicode.IsControl):
		return "", apperr.Invalid(field, "contains invalid characters")
	case required && value == "":
		return "", apperr.Invalid(field, "is required")
	case utf8.RuneCountInString(value) > maxLineLen:
		return "", apperr.Invalid(field, "is too long")
	}
	return value, nil
}

func (s *Service) portalChange(id uuid.UUID, action string, actorID uuid.UUID) PortalChange {
	return PortalChange{ID: id, Action: action, ActorID: actorID, OccurredAt: s.now().UTC()}
}

func (s *Service) publish(ctx context.Context, event eventbus.Event) {
	if s.publisher == nil {
		return
	}
	if err := s.publisher.PublishAsync(ctx, event); err != nil {
		s.logger.WarnContext(ctx, "publish portal event failed",
			slog.String("event", event.EventName()), slog.Any("error", err))
	}
}
