package course

import (
	"math"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

const (
	maxNameLen        = 200
	maxSlugLen        = 100
	maxDescriptionLen = 5000
	maxCodeLen        = 50
	maxShortNameLen   = 100
	maxSummaryLen     = 10000
	maxKeyLen         = 128
	maxSearchLen      = 100
	maxPageSize       = 100
)

var slugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

// validText rejects strings PostgreSQL cannot store.
func validText(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}

// line trims a single-line value and checks its length in characters.
func line(field, value string, minLen, maxLen int) (string, error) {
	value = strings.TrimSpace(value)
	if !validText(value) || strings.ContainsFunc(value, unicode.IsControl) {
		return "", apperr.Invalid(field, "contains invalid characters")
	}
	length := utf8.RuneCountInString(value)
	if length < minLen {
		return "", apperr.Invalid(field, "is required")
	}
	if length > maxLen {
		return "", apperr.Invalid(field, "is too long")
	}
	return value, nil
}

// prose checks a free text value, which may span lines.
func prose(field, value string, maxLen int) error {
	if !validText(value) {
		return apperr.Invalid(field, "contains invalid characters")
	}
	if utf8.RuneCountInString(value) > maxLen {
		return apperr.Invalid(field, "is too long")
	}
	return nil
}

func normalizeCategory(category Category) (Category, error) {
	var err error
	if category.Name, err = line("name", category.Name, 1, maxNameLen); err != nil {
		return Category{}, err
	}
	category.Slug = strings.ToLower(strings.TrimSpace(category.Slug))
	if len(category.Slug) > maxSlugLen || !slugPattern.MatchString(category.Slug) {
		return Category{}, apperr.Invalid("slug", "must be letters and digits separated by single hyphens")
	}
	if err := prose("description", category.Description, maxDescriptionLen); err != nil {
		return Category{}, err
	}
	return category, nil
}

func normalizeCourse(course Course) (Course, error) {
	var err error
	if course.Code, err = line("code", course.Code, 1, maxCodeLen); err != nil {
		return Course{}, err
	}
	if course.Title, err = line("title", course.Title, 1, maxNameLen); err != nil {
		return Course{}, err
	}
	if course.ShortName, err = line("short_name", course.ShortName, 0, maxShortNameLen); err != nil {
		return Course{}, err
	}
	if err := prose("summary", course.Summary, maxSummaryLen); err != nil {
		return Course{}, err
	}
	if course.Visibility != VisibilityPublic && course.Visibility != VisibilityPrivate {
		return Course{}, apperr.Invalid("visibility", "must be public or private")
	}
	if course.EnrollmentKey != nil {
		key, err := line("enrollment_key", *course.EnrollmentKey, 0, maxKeyLen)
		if err != nil {
			return Course{}, err
		}
		// An empty key means no key.
		course.EnrollmentKey = nil
		if key != "" {
			course.EnrollmentKey = &key
		}
	}
	return course, nil
}

func normalizeSection(section Section) (Section, error) {
	var err error
	if section.Title, err = line("title", section.Title, 1, maxNameLen); err != nil {
		return Section{}, err
	}
	if err := prose("summary", section.Summary, maxSummaryLen); err != nil {
		return Section{}, err
	}
	return section, nil
}

// int32Value converts a client number to the width of its column.
func int32Value(field string, value, minimum int) (int32, error) {
	if value < minimum || value > math.MaxInt32 {
		return 0, apperr.Invalid(field, "is out of range")
	}
	return int32(value), nil // #nosec G115 -- range checked above
}

func newPage(limit, offset int) (Page, error) {
	if limit < 1 || limit > maxPageSize {
		return Page{}, apperr.Invalid("limit", "must be between 1 and 100")
	}
	pageOffset, err := int32Value("offset", offset, 0)
	if err != nil {
		return Page{}, err
	}
	return Page{Limit: int32(limit), Offset: pageOffset}, nil // #nosec G115 -- range checked above
}

func validRole(role string) error {
	if role != RoleStudent && role != RoleTeacher {
		return apperr.Invalid("role_slug", "must be student or teacher")
	}
	return nil
}

func validEnrollmentStatus(status string) error {
	switch status {
	case EnrollmentActive, EnrollmentSuspended, EnrollmentCompleted:
		return nil
	default:
		return apperr.Invalid("status", "must be active, suspended or completed")
	}
}
