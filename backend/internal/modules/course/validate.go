package course

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	htmlpolicy "github.com/librian1601/elgo-lms/backend/internal/platform/sanitize"
)

const (
	maxNameLen        = 200
	maxSlugLen        = 100
	maxDescriptionLen = 5000
	maxCodeLen        = 50
	maxIDNumberLen    = 100
	maxShortNameLen   = 100
	maxSummaryBytes   = 32 << 10
	maxSectionSummary = 10000
	maxKeyLen         = 128
	maxSearchLen      = 100
	maxPageSize       = 100
	maxCourseTags     = 30
	maxCourseTagLen   = 50
)

var (
	slugPattern       = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	localeCodePattern = regexp.MustCompile(`^[a-z]{2,3}(-[a-z0-9]{2,4})?$`)
	// emptyHTML matches what a rich-text editor emits when cleared.
	emptyHTML = regexp.MustCompile(`^(?:\s|<p>(?:\s|<br\s*/?>)*</p>)*$`)
)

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

// normalizeSummary sanitizes untrusted HTML via platform/sanitize and treats
// empty rich-text editor markup as an empty string while preserving plain text
// and legacy Markdown safely.
func normalizeSummary(raw string) (string, error) {
	if !validText(raw) {
		return "", apperr.Invalid("summary", "contains invalid characters")
	}
	if len(raw) > maxSummaryBytes*2 {
		return "", apperr.Invalid("summary", "is too long")
	}
	clean := strings.TrimSpace(htmlpolicy.HTML(raw))
	if emptyHTML.MatchString(clean) {
		return "", nil
	}
	if len(clean) > maxSummaryBytes {
		return "", apperr.Invalid("summary", "is too long")
	}
	return clean, nil
}

func storedTime(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	utc := t.UTC().Truncate(time.Microsecond)
	return &utc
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
	if course.IDNumber != nil {
		idNum, idErr := line("id_number", *course.IDNumber, 0, maxIDNumberLen)
		if idErr != nil {
			return Course{}, idErr
		}
		course.IDNumber = nil
		if idNum != "" {
			course.IDNumber = &idNum
		}
	}
	if course.Title, err = line("title", course.Title, 1, maxNameLen); err != nil {
		return Course{}, err
	}
	if course.ShortName, err = line("short_name", course.ShortName, 0, maxShortNameLen); err != nil {
		return Course{}, err
	}
	if course.Summary, err = normalizeSummary(course.Summary); err != nil {
		return Course{}, err
	}
	if course.Visibility != VisibilityPublic && course.Visibility != VisibilityPrivate {
		return Course{}, apperr.Invalid("visibility", "must be public or private")
	}
	course.StartDate = storedTime(course.StartDate)
	course.EndDate = storedTime(course.EndDate)
	if course.StartDate != nil && course.EndDate != nil && !course.EndDate.After(*course.StartDate) {
		return Course{}, apperr.Invalid("end_date", "must be after start_date")
	}
	switch course.CourseFormat {
	case FormatTopics, FormatWeekly, FormatSingleActivity:
	default:
		return Course{}, apperr.Invalid("course_format", "must be topics, weekly or single_activity")
	}
	switch course.HiddenSections {
	case HiddenSectionsCollapsed, HiddenSectionsInvisible:
	default:
		return Course{}, apperr.Invalid("hidden_sections", "must be collapsed or invisible")
	}
	switch course.CourseLayout {
	case LayoutAllSections, LayoutOneSectionPerPage:
	default:
		return Course{}, apperr.Invalid("course_layout", "must be all_sections or one_section_per_page")
	}
	course.ForceLanguage = strings.TrimSpace(course.ForceLanguage)
	if course.ForceLanguage != ForceLanguageNone && !localeCodePattern.MatchString(course.ForceLanguage) {
		return Course{}, apperr.Invalid("force_language", "must be empty or a valid locale code")
	}
	if course.AnnouncementsCount < 0 || course.AnnouncementsCount > MaxAnnouncementsCount {
		return Course{}, apperr.Invalid("announcements_count", "must be between 0 and 10")
	}
	if course.MaxUploadBytes <= 0 || course.MaxUploadBytes > SiteMaxUploadBytes {
		return Course{}, apperr.Invalid("max_upload_bytes", "must be between 1 byte and 25 MiB")
	}
	switch course.GroupMode {
	case GroupModeNone, GroupModeSeparate, GroupModeVisible:
	default:
		return Course{}, apperr.Invalid("group_mode", "must be none, separate or visible")
	}
	if course.EnrollmentKey != nil {
		key, keyErr := line("enrollment_key", *course.EnrollmentKey, 0, maxKeyLen)
		if keyErr != nil {
			return Course{}, keyErr
		}
		// An empty key means no key.
		course.EnrollmentKey = nil
		if key != "" {
			course.EnrollmentKey = &key
		}
	}
	return course, nil
}

// normalizeCourseTags trims tags, collapses internal spaces, drops blanks and
// case-insensitive duplicates, and preserves first-entered spelling and order.
func normalizeCourseTags(tags []string) ([]string, error) {
	out := make([]string, 0, len(tags))
	seen := make(map[string]bool, len(tags))
	for _, raw := range tags {
		tag := strings.Join(strings.Fields(raw), " ")
		if tag == "" {
			continue
		}
		if !validText(tag) || strings.ContainsFunc(tag, unicode.IsControl) ||
			utf8.RuneCountInString(tag) > maxCourseTagLen {
			return nil, apperr.Invalid("tags", fmt.Sprintf("each tag must be one line of at most %d characters", maxCourseTagLen))
		}
		key := strings.ToLower(tag)
		if !seen[key] {
			seen[key] = true
			out = append(out, tag)
		}
	}
	if len(out) > maxCourseTags {
		return nil, apperr.Invalid("tags", fmt.Sprintf("must list at most %d tags", maxCourseTags))
	}
	return out, nil
}

func normalizeSection(section Section) (Section, error) {
	var err error
	if section.Title, err = line("title", section.Title, 1, maxNameLen); err != nil {
		return Section{}, err
	}
	if err := prose("summary", section.Summary, maxSectionSummary); err != nil {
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
