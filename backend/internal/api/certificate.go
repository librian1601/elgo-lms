package api

// Adapters that give the certificate module what it needs from the course, iam,
// completion, gradebook, theme and site modules. None of them reads another
// module's tables: each answer comes from the module that owns the data.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/modules/certificate"
	"github.com/librian1601/elgo-lms/backend/internal/modules/completion"
	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
	"github.com/librian1601/elgo-lms/backend/internal/modules/gradebook"
	"github.com/librian1601/elgo-lms/backend/internal/modules/iam"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// CertificateCourseReader is the part of the course module certificates need.
type CertificateCourseReader interface {
	CourseGetter
	EnrollmentReader
}

// ProfileReader is the part of the iam module that knows a user's time zone.
type ProfileReader interface {
	GetUserProfile(ctx context.Context, userID uuid.UUID) (iam.UserProfile, error)
}

// CertificateModules are the modules certificate.Service is assembled from.
type CertificateModules struct {
	Store          certificate.Store
	Authorizer     certificate.Authorizer
	Courses        CertificateCourseReader
	Users          UserSummaries
	Profiles       ProfileReader
	Completion     *completion.Service
	Gradebook      *gradebook.Service
	Theme          ThemeConfig
	Site           SiteSettings
	Files          certificate.Files
	Publisher      certificate.Publisher
	FrontendOrigin string
	SettleDelay    time.Duration
	Logger         *slog.Logger
}

// NewCertificateDeps adapts m to certificate.Dependencies.
func NewCertificateDeps(m CertificateModules) certificate.Dependencies {
	return certificate.Dependencies{
		Store:          m.Store,
		Authorizer:     m.Authorizer,
		Courses:        certificateCourses{courses: m.Courses},
		Directory:      certificateDirectory{users: m.Users, profiles: m.Profiles},
		Completions:    m.Completion,
		Grades:         certificateGrades{gradebook: m.Gradebook},
		Institution:    certificateInstitution{theme: m.Theme, site: m.Site},
		Files:          m.Files,
		Publisher:      m.Publisher,
		FrontendOrigin: m.FrontendOrigin,
		SettleDelay:    m.SettleDelay,
		Logger:         m.Logger,
	}
}

type certificateCourses struct{ courses CertificateCourseReader }

// Course implements certificate.Courses.
func (c certificateCourses) Course(ctx context.Context, courseID uuid.UUID) (certificate.Course, error) {
	found, err := c.courses.GetCourse(ctx, courseID)
	if err != nil {
		return certificate.Course{}, fmt.Errorf("api.certificateCourses.Course: %w", err)
	}
	return certificate.Course{ID: found.ID, Title: found.Title, ForceLanguage: found.ForceLanguage}, nil
}

// Students implements certificate.Courses. A completed enrolment counts, unlike
// for taking part in activities: those students are who certificates are for.
func (c certificateCourses) Students(ctx context.Context, courseID uuid.UUID, userIDs []uuid.UUID) ([]uuid.UUID, error) {
	students := make([]uuid.UUID, 0, len(userIDs))
	for _, userID := range userIDs {
		found, err := c.courses.GetEnrollmentByUser(ctx, courseID, userID)
		if errors.Is(err, apperr.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("api.certificateCourses.Students: %w", err)
		}
		if found.RoleSlug == course.RoleStudent &&
			(found.Status == course.EnrollmentActive || found.Status == course.EnrollmentCompleted) {
			students = append(students, userID)
		}
	}
	return students, nil
}

type certificateDirectory struct {
	users    UserSummaries
	profiles ProfileReader
}

// Recipients implements certificate.Directory. Only the name and the time zone
// leave the iam module.
func (d certificateDirectory) Recipients(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]certificate.Recipient, error) {
	users, err := d.users.ListUserSummaries(ctx, userIDs)
	if err != nil {
		return nil, fmt.Errorf("api.certificateDirectory.Recipients: %w", err)
	}
	recipients := make(map[uuid.UUID]certificate.Recipient, len(users))
	for _, user := range users {
		profile, err := d.profiles.GetUserProfile(ctx, user.ID)
		if err != nil {
			return nil, fmt.Errorf("api.certificateDirectory.Recipients: %w", err)
		}
		name := user.FullName
		if strings.TrimSpace(name) == "" {
			name = user.Username
		}
		recipients[user.ID] = certificate.Recipient{Name: name, TimeZone: profile.Timezone}
	}
	return recipients, nil
}

type certificateGrades struct{ gradebook *gradebook.Service }

// Reports implements certificate.Grades. The gradebook decides which items
// belong to the final grade; feedback and overrides stay there.
func (g certificateGrades) Reports(ctx context.Context, courseID uuid.UUID, userIDs []uuid.UUID) (map[uuid.UUID]certificate.GradeReport, error) {
	found, err := g.gradebook.Reports(ctx, courseID, userIDs)
	if err != nil {
		return nil, fmt.Errorf("api.certificateGrades.Reports: %w", err)
	}
	reports := make(map[uuid.UUID]certificate.GradeReport, len(found))
	for userID, report := range found {
		items := make([]certificate.GradeItem, len(report.Items))
		for i, line := range report.Items {
			items[i] = certificate.GradeItem{
				Category: line.Category, Title: line.Item.Title, Source: line.Item.SourceType,
				Score: line.Score, MaxScore: line.Item.MaxScore, Percent: line.Result.Percent,
			}
			if line.Result.Counted {
				items[i].Weight = &line.Result.EffectiveWeight
			}
		}
		reports[userID] = certificate.GradeReport{FinalPercent: report.FinalPercentage, Items: items}
	}
	return reports, nil
}

type certificateInstitution struct {
	theme ThemeConfig
	site  SiteSettings
}

// Name implements certificate.Institution.
func (i certificateInstitution) Name(ctx context.Context) (string, error) {
	config, err := i.theme.Get(ctx)
	if err != nil {
		return "", fmt.Errorf("api.certificateInstitution.Name: %w", err)
	}
	return config.InstitutionName, nil
}

// DefaultLocale implements certificate.Institution.
func (i certificateInstitution) DefaultLocale(ctx context.Context) (string, error) {
	settings, err := i.site.Get(ctx)
	if err != nil {
		return "", fmt.Errorf("api.certificateInstitution.DefaultLocale: %w", err)
	}
	return string(settings.DefaultLocale), nil
}
