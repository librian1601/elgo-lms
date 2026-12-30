package api

// Adapters that give the audit module the names of accounts and courses and the
// default language of the portal. Each answer comes from the module that owns
// the data.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/modules/audit"
	"github.com/librian1601/elgo-lms/backend/internal/modules/iam"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// AccountRecords reads accounts whatever their owners show of themselves to
// other users: *iam.Repository.
type AccountRecords interface {
	ListUserSummaryRecords(ctx context.Context, ids []uuid.UUID) ([]iam.SummaryRecord, error)
}

// AuditModules are the modules audit.Service is assembled from.
type AuditModules struct {
	Store      audit.Store
	Authorizer audit.Authorizer
	Accounts   AccountRecords
	Courses    CourseGetter
	Site       SiteSettings
	Logger     *slog.Logger
}

// NewAuditDeps adapts m to audit.Dependencies.
func NewAuditDeps(m AuditModules) audit.Dependencies {
	return audit.Dependencies{
		Store:      m.Store,
		Authorizer: m.Authorizer,
		Directory:  auditDirectory{accounts: m.Accounts},
		Courses:    auditCourses{courses: m.Courses},
		Portal:     auditPortal{site: m.Site},
		Logger:     m.Logger,
	}
}

type auditDirectory struct{ accounts AccountRecords }

// People implements audit.Directory. Administrators read the log, so an email
// that its owner hides from other users is included.
func (d auditDirectory) People(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]audit.Person, error) {
	records, err := d.accounts.ListUserSummaryRecords(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("api.auditDirectory.People: %w", err)
	}
	people := make(map[uuid.UUID]audit.Person, len(records))
	for _, record := range records {
		name := record.FullName
		if name == "" {
			name = record.Username
		}
		people[record.ID] = audit.Person{Name: name, Email: record.Email}
	}
	return people, nil
}

type auditCourses struct{ courses CourseGetter }

// CourseTitle implements audit.Courses. A deleted course has no title.
func (c auditCourses) CourseTitle(ctx context.Context, courseID uuid.UUID) (string, error) {
	found, err := c.courses.GetCourse(ctx, courseID)
	if errors.Is(err, apperr.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("api.auditCourses.CourseTitle: %w", err)
	}
	return found.Title, nil
}

type auditPortal struct{ site SiteSettings }

// DefaultLocale implements audit.Portal.
func (p auditPortal) DefaultLocale(ctx context.Context) (string, error) {
	settings, err := p.site.Get(ctx)
	if err != nil {
		return "", fmt.Errorf("api.auditPortal.DefaultLocale: %w", err)
	}
	return string(settings.DefaultLocale), nil
}
