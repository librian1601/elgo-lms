package course

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// TransferSnapshot holds the portable course state owned by the course module
// (course metadata, tags, and active sections) without any learner data.
type TransferSnapshot struct {
	Course   Course
	Tags     []string
	Sections []Section
}

// ExportForTransferInTx loads a live course, its tags, and its active sections
// ordered by position inside tx.
func (r *Repository) ExportForTransferInTx(ctx context.Context, tx pgx.Tx, courseID uuid.UUID) (TransferSnapshot, error) {
	q := queries{q: sqlcdb.New(tx), tx: tx, roles: r.roles, activities: r.activities}
	c, err := q.GetCourse(ctx, courseID)
	if err != nil {
		return TransferSnapshot{}, fmt.Errorf("course.ExportForTransferInTx: %w", err)
	}
	tags, err := q.ListCourseTags(ctx, courseID)
	if err != nil {
		return TransferSnapshot{}, fmt.Errorf("course.ExportForTransferInTx: %w", err)
	}
	if tags == nil {
		tags = []string{}
	}
	c.Tags = tags
	sections, err := q.ListSections(ctx, courseID)
	if err != nil {
		return TransferSnapshot{}, fmt.Errorf("course.ExportForTransferInTx: %w", err)
	}
	return TransferSnapshot{Course: c, Tags: tags, Sections: sections}, nil
}

// CourseCodeExistsInTx reports whether an active course already uses code
// (case-insensitive).
func (r *Repository) CourseCodeExistsInTx(ctx context.Context, tx pgx.Tx, code string) (bool, error) {
	exists, err := sqlcdb.New(tx).CourseCodeExists(ctx, code)
	if err != nil {
		return false, translate("CourseCodeExistsInTx", err)
	}
	return exists, nil
}

// CategoryExistsInTx reports whether categoryID refers to a live category.
func (r *Repository) CategoryExistsInTx(ctx context.Context, tx pgx.Tx, categoryID uuid.UUID) (bool, error) {
	_, err := sqlcdb.New(tx).GetCategory(ctx, categoryID)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, translate("CategoryExistsInTx", err)
	}
	return true, nil
}

// CreateTransferredCourseInTx validates and creates a cloned or restored course
// along with its tags, creator teacher enrolment, and ordered sections inside tx.
// Zero learner enrolments or course groups are created.
func (r *Repository) CreateTransferredCourseInTx(
	ctx context.Context,
	tx pgx.Tx,
	actorID uuid.UUID,
	input Course,
	tags []string,
	sections []Section,
) (Course, Enrollment, []Section, error) {
	q := queries{q: sqlcdb.New(tx), tx: tx, roles: r.roles, activities: r.activities}
	if input.CategoryID == uuid.Nil {
		return Course{}, Enrollment{}, nil, apperr.Invalid("category_id", "unknown category")
	}
	if err := lockTargetCategory(ctx, q, input.CategoryID); err != nil {
		return Course{}, Enrollment{}, nil, fmt.Errorf("course.CreateTransferredCourseInTx: %w", err)
	}

	switch input.Status {
	case "":
		input.Status = StatusDraft
	case StatusDraft, StatusPublished, StatusArchived:
	default:
		return Course{}, Enrollment{}, nil, apperr.Invalid("status", "must be draft, published or archived")
	}
	if input.Visibility == "" {
		input.Visibility = VisibilityPublic
	}
	if input.CourseFormat == "" {
		input.CourseFormat = FormatTopics
	}
	if input.HiddenSections == "" {
		input.HiddenSections = HiddenSectionsCollapsed
	}
	if input.CourseLayout == "" {
		input.CourseLayout = LayoutAllSections
	}
	if input.GroupMode == "" {
		input.GroupMode = GroupModeNone
	}
	if input.MaxUploadBytes <= 0 || input.MaxUploadBytes > SiteMaxUploadBytes {
		input.MaxUploadBytes = SiteMaxUploadBytes
	}
	if input.AnnouncementsCount < 0 || input.AnnouncementsCount > MaxAnnouncementsCount {
		input.AnnouncementsCount = DefaultAnnouncementsCount
	}
	// Never carry over secrets or unique external ID numbers from another course.
	input.IDNumber = nil
	input.EnrollmentKey = nil
	input.CreatedBy = actorID

	normalizedTags, err := normalizeCourseTags(tags)
	if err != nil {
		return Course{}, Enrollment{}, nil, err
	}
	normalized, err := normalizeCourse(input)
	if err != nil {
		return Course{}, Enrollment{}, nil, err
	}
	if normalized.ID == uuid.Nil {
		if normalized.ID, err = uuid.NewV7(); err != nil {
			return Course{}, Enrollment{}, nil, fmt.Errorf("course.CreateTransferredCourseInTx: %w", err)
		}
	}

	created, err := q.CreateCourse(ctx, normalized)
	if err != nil {
		return Course{}, Enrollment{}, nil, fmt.Errorf("course.CreateTransferredCourseInTx: %w", err)
	}
	if len(normalizedTags) > 0 {
		if err = q.ReplaceCourseTags(ctx, created.ID, normalizedTags); err != nil {
			return Course{}, Enrollment{}, nil, fmt.Errorf("course.CreateTransferredCourseInTx: %w", err)
		}
	}
	created.Tags = normalizedTags

	teacher, err := newEnrollment(created.ID, actorID, actorID, RoleTeacher, MethodManual)
	if err != nil {
		return Course{}, Enrollment{}, nil, fmt.Errorf("course.CreateTransferredCourseInTx: %w", err)
	}
	teacher, err = enrol(ctx, q, teacher)
	if err != nil {
		return Course{}, Enrollment{}, nil, fmt.Errorf("course.CreateTransferredCourseInTx: %w", err)
	}

	createdSections := make([]Section, 0, len(sections))
	for _, sec := range sections {
		secID, idErr := uuid.NewV7()
		if idErr != nil {
			return Course{}, Enrollment{}, nil, fmt.Errorf("course.CreateTransferredCourseInTx: %w", idErr)
		}
		normSec, secErr := normalizeSection(Section{
			ID:        secID,
			CourseID:  created.ID,
			Title:     sec.Title,
			Summary:   sec.Summary,
			IsVisible: sec.IsVisible,
		})
		if secErr != nil {
			return Course{}, Enrollment{}, nil, secErr
		}
		savedSec, createErr := q.CreateSection(ctx, normSec)
		if createErr != nil {
			return Course{}, Enrollment{}, nil, fmt.Errorf("course.CreateTransferredCourseInTx: %w", createErr)
		}
		createdSections = append(createdSections, savedSec)
	}

	return created, teacher, createdSections, nil
}

// ResolveForceLanguageForTransfer checks whether code is currently active on
// this server. When importing a portable archive from another server whose
// forced language is not enabled here, it degrades gracefully to empty string.
func (s *Service) ResolveForceLanguageForTransfer(ctx context.Context, code string) (string, error) {
	if code == ForceLanguageNone {
		return ForceLanguageNone, nil
	}
	if err := s.validateForceLanguage(ctx, code); err != nil {
		var valErr *apperr.ValidationError
		if errors.As(err, &valErr) {
			return ForceLanguageNone, nil
		}
		return "", err
	}
	return code, nil
}

// AnnounceTransferredCourse invalidates cached permissions for actorID and
// publishes post-commit lifecycle events for a cloned or restored course.
func (s *Service) AnnounceTransferredCourse(ctx context.Context, actorID uuid.UUID, created Course, teacher Enrollment) {
	s.invalidate(ctx, actorID)
	s.publish(ctx, CourseCreated{
		CourseID: created.ID, CategoryID: created.CategoryID, Code: created.Code, Title: created.Title,
		ActorID: actorID, OccurredAt: s.now().UTC(),
	})
	s.publish(ctx, UserEnrolled{s.enrolmentChange(teacher, actorID)})
	if created.Status == StatusPublished {
		s.publish(ctx, CoursePublished{s.statusChange(created, actorID)})
	}
}

// CourseDetailResponse converts a Course and its Sections into the generated
// OpenAPI CourseDetail payload.
func CourseDetailResponse(c Course, sections []Section) generated.CourseDetail {
	return courseDetail(c, sections)
}
