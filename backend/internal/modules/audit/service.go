package audit

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/httpserver"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

// Recorder puts actions in the log; *Service satisfies it.
type Recorder interface {
	Record(ctx context.Context, record Record) error
}

// Dependencies are what a Service works with. All are required.
type Dependencies struct {
	Store      Store
	Authorizer Authorizer
	Directory  Directory
	Courses    Courses
	Portal     Portal
	Logger     *slog.Logger
}

// Service writes and reads the audit log.
type Service struct {
	store      Store
	authorizer Authorizer
	directory  Directory
	courses    Courses
	portal     Portal
	logger     *slog.Logger
	now        func() time.Time
}

var _ Recorder = (*Service)(nil)

// NewService creates a Service.
func NewService(deps Dependencies) *Service {
	return &Service{
		store: deps.Store, authorizer: deps.Authorizer, directory: deps.Directory, courses: deps.Courses,
		portal: deps.Portal, logger: deps.Logger, now: time.Now,
	}
}

// Record stores an action together with the name of its actor and the request
// that caused it, as httpserver.RequestMetaFrom tells it.
func (s *Service) Record(ctx context.Context, record Record) error {
	id, err := uuid.NewV7()
	if err != nil {
		return fmt.Errorf("audit.Record: %w", err)
	}
	entry := Entry{
		ID: id, Action: record.Action, ResourceType: record.ResourceType,
		ResourceID:  cleanText(record.ResourceID, maxIDRunes),
		ContextType: string(record.ContextType), ContextID: record.ContextID,
		Summary: cleanText(record.Summary, maxSummaryRunes), Details: cleanDetails(record.Details),
		// The precision of the database, so that cursors match what is stored.
		CreatedAt: record.OccurredAt.UTC().Truncate(time.Microsecond),
	}
	if entry.ContextType == "" {
		entry.ContextType = string(rbac.ContextSystem)
	}
	if record.OccurredAt.IsZero() {
		entry.CreatedAt = s.now().UTC().Truncate(time.Microsecond)
	}
	if record.ActorID != uuid.Nil {
		actor := s.person(ctx, record.ActorID)
		entry.ActorID = &record.ActorID
		entry.ActorName, entry.ActorEmail = cleanText(actor.Name, maxNameRunes), cleanText(actor.Email, maxNameRunes)
	}
	request := httpserver.RequestMetaFrom(ctx)
	entry.IPAddress = cleanText(request.ClientIP, maxIDRunes)
	entry.UserAgent = cleanText(request.UserAgent, maxUserAgentRunes)
	entry.RequestID = cleanText(request.RequestID, maxIDRunes)

	if err = s.store.Create(ctx, entry); err != nil {
		return fmt.Errorf("audit.Record: %w", err)
	}
	return nil
}

// person names an account. An entry without the name is better than none, so a
// failed lookup is only logged.
func (s *Service) person(ctx context.Context, id uuid.UUID) Person {
	people, err := s.directory.People(ctx, []uuid.UUID{id})
	if err != nil {
		s.logger.WarnContext(ctx, "audit: look up account", slog.String("user_id", id.String()), slog.Any("error", err))
	}
	return people[id]
}

// courseTitle names a course, or returns an empty title.
func (s *Service) courseTitle(ctx context.Context, id uuid.UUID) string {
	title, err := s.courses.CourseTitle(ctx, id)
	if err != nil {
		s.logger.WarnContext(ctx, "audit: look up course", slog.String("course_id", id.String()), slog.Any("error", err))
		return ""
	}
	return title
}

// indonesian reports whether the portal speaks Indonesian by default. Any other
// language falls back to English.
func (s *Service) indonesian(ctx context.Context) bool {
	locale, err := s.portal.DefaultLocale(ctx)
	if err != nil {
		s.logger.WarnContext(ctx, "audit: read the default language", slog.Any("error", err))
		return true
	}
	language, _, _ := strings.Cut(strings.ToLower(locale), "-")
	return language == "" || language == "id"
}

// List returns a page of the entries that match filter, newest first. limit 0
// is DefaultLimit; rawCursor is empty or the NextCursor of the previous page.
func (s *Service) List(ctx context.Context, actorID uuid.UUID, filter Filter, limit int, rawCursor string) (Page, error) {
	if err := s.authorize(ctx, actorID); err != nil {
		return Page{}, fmt.Errorf("audit.List: %w", err)
	}
	filter, err := filter.normalize()
	if err != nil {
		return Page{}, err
	}
	if limit == 0 {
		limit = DefaultLimit
	}
	if limit < 1 || limit > MaxLimit {
		return Page{}, apperr.Invalid("limit", fmt.Sprintf("must be between 1 and %d", MaxLimit))
	}
	var after *cursor
	if rawCursor != "" {
		position, cursorErr := decodeCursor(rawCursor)
		if cursorErr != nil {
			return Page{}, cursorErr
		}
		after = &position
	}
	entries, err := s.store.List(ctx, filter, after, limit+1)
	if err != nil {
		return Page{}, fmt.Errorf("audit.List: %w", err)
	}
	if len(entries) <= limit {
		return Page{Items: entries}, nil
	}
	entries = entries[:limit]
	next := cursorOf(entries[limit-1]).encode()
	return Page{Items: entries, NextCursor: &next}, nil
}

// Export prepares every entry that matches filter for download. It reads the
// first entries right away, so that a failure still becomes an error response.
func (s *Service) Export(ctx context.Context, actorID uuid.UUID, filter Filter) (*Export, error) {
	if err := s.authorize(ctx, actorID); err != nil {
		return nil, fmt.Errorf("audit.Export: %w", err)
	}
	filter, err := filter.normalize()
	if err != nil {
		return nil, err
	}
	next := func(after *cursor) ([]Entry, error) {
		return s.store.List(ctx, filter, after, exportBatch)
	}
	first, err := next(nil)
	if err != nil {
		return nil, fmt.Errorf("audit.Export: %w", err)
	}
	return &Export{indonesian: s.indonesian(ctx), first: first, next: next}, nil
}

func (s *Service) authorize(ctx context.Context, actorID uuid.UUID) error {
	allowed, err := s.authorizer.Can(ctx, actorID, CapSystemManage, rbac.ContextSystem, nil)
	if err != nil {
		return err
	}
	if !allowed {
		return apperr.ErrForbidden
	}
	return nil
}
