// Package course owns categories, courses, course sections and enrolments.
package course

import (
	"time"

	"github.com/google/uuid"
)

// Capabilities checked by this module, seeded by migration 00002.
const (
	CapCategoryManage     = "category:manage"
	CapCourseRead         = "course:read"
	CapCourseCreate       = "course:create"
	CapCourseEdit         = "course:edit"
	CapCourseDelete       = "course:delete"
	CapCourseEnrollManage = "course:enroll_manage"
)

// Conflict codes this module reports to clients, which tell users why.
const (
	CodeSectionNotEmpty          = "section_not_empty"
	CodeSectionHasStudentRecords = "section_has_student_records"
	CodeAlreadyEnrolled          = "already_enrolled"
	CodeCourseFull               = "course_full"
	CodeCourseCodeTaken          = "course_code_taken"
	CodeIDNumberTaken            = "id_number_taken"
)

// Course states.
const (
	StatusDraft     = "draft"
	StatusPublished = "published"
	StatusArchived  = "archived"
)

// Course visibilities.
const (
	VisibilityPublic  = "public"
	VisibilityPrivate = "private"
)

// Course format options.
const (
	FormatTopics         = "topics"
	FormatWeekly         = "weekly"
	FormatSingleActivity = "single_activity"
)

// Hidden section display modes.
const (
	HiddenSectionsCollapsed = "collapsed"
	HiddenSectionsInvisible = "invisible"
)

// Course layout modes.
const (
	LayoutAllSections       = "all_sections"
	LayoutOneSectionPerPage = "one_section_per_page"
)

// Forced course language options. Empty inherits the viewer/site locale.
const (
	ForceLanguageNone = ""
	ForceLanguageID   = "id"
	ForceLanguageEN   = "en"
)

// Group mode options (stored in Phase 2; group management ships later).
const (
	GroupModeNone     = "none"
	GroupModeSeparate = "separate"
	GroupModeVisible  = "visible"
)

// Course setting defaults and limits.
const (
	DefaultAnnouncementsCount int32 = 5
	MaxAnnouncementsCount     int32 = 10
	// SiteMaxUploadBytes is the global upper bound on course max_upload_bytes (25 MiB).
	SiteMaxUploadBytes int64 = 25 << 20
)

// Roles an enrolment can carry. They are the only roles this module ever grants,
// so that managing participants cannot hand out administrative roles.
const (
	RoleStudent = "student"
	RoleTeacher = "teacher"
)

// Enrolment states.
const (
	EnrollmentActive    = "active"
	EnrollmentSuspended = "suspended"
	EnrollmentCompleted = "completed"
)

// Enrolment methods.
const (
	MethodManual       = "manual"
	MethodSelfEnrolKey = "self_enrol_key"
	MethodCohortSync   = "cohort_sync"
)

// maxCategoryDepth is the number of levels a category tree may have. It also
// bounds every walk of the tree.
const maxCategoryDepth = 16

// Category groups courses; categories form a tree.
type Category struct {
	ID          uuid.UUID
	ParentID    *uuid.UUID
	Name        string
	Slug        string
	Description string
	SortOrder   int32
	IsVisible   bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Course is a learning workspace.
type Course struct {
	ID         uuid.UUID
	CategoryID uuid.UUID
	Code       string
	IDNumber   *string
	Title      string
	ShortName  string
	// Summary is sanitized HTML (platform/sanitize).
	Summary    string
	Status     string
	Visibility string
	Visible    bool
	StartDate  *time.Time
	EndDate    *time.Time
	// ImageStorageKey locates the cover image in object storage and is never
	// returned raw to clients; ImageURL converts it to a served path.
	ImageStorageKey          *string
	CourseFormat             string
	HiddenSections           string
	CourseLayout             string
	ForceLanguage            string
	AnnouncementsCount       int32
	ShowGrades               bool
	ShowActivityDates        bool
	MaxUploadBytes           int64
	CompletionEnabled        bool
	ShowCompletionConditions bool
	GroupMode                string
	ForceGroupMode           bool
	Tags                     []string
	SelfEnrolEnabled         bool
	// EnrollmentKey is a secret: it is never returned to clients.
	EnrollmentKey *string
	MaxStudents   *int32
	CreatedBy     uuid.UUID
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// Open reports whether anyone, signed in or not, may read the course.
func (c Course) Open() bool {
	return c.Status == StatusPublished && c.Visibility == VisibilityPublic && c.Visible
}

// Section groups content inside a course.
type Section struct {
	ID        uuid.UUID
	CourseID  uuid.UUID
	Title     string
	Summary   string
	Position  int32
	IsVisible bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Enrollment links a user to a course.
type Enrollment struct {
	ID           uuid.UUID
	CourseID     uuid.UUID
	UserID       uuid.UUID
	RoleSlug     string
	Status       string
	EnrolMethod  string
	CohortSyncID *uuid.UUID
	EnrolledBy   *uuid.UUID
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// CohortSyncReassignment redirects a cohort_sync enrolment to another active
// sync on the same course when overlapping cohorts remain.
type CohortSyncReassignment struct {
	NewSyncID uuid.UUID
	RoleSlug  string
}

// grantedRole is the course role the enrolment entitles its user to, or empty.
func (e Enrollment) grantedRole() string {
	if e.Status == EnrollmentSuspended {
		return ""
	}
	return e.RoleSlug
}

// Participant is what this module needs to know about a user.
type Participant struct {
	ID        uuid.UUID
	Username  string
	FullName  string
	Email     string
	AvatarURL string
	IsActive  bool
}

// EnrollmentDetail is an enrolment with its user, if the account still exists.
type EnrollmentDetail struct {
	Enrollment
	User *Participant
}

// Page is a validated slice of a listing.
type Page struct {
	Limit  int32
	Offset int32
}

// CatalogQuery selects courses. The zero visibility fields describe an anonymous
// caller, who sees open courses only.
type CatalogQuery struct {
	ViewerID uuid.UUID
	// SeeAll, EditCategoryIDs and EditCourseIDs cover courses the viewer can
	// edit (including drafts, private and hidden courses).
	SeeAll          bool
	EditCategoryIDs []uuid.UUID
	EditCourseIDs   []uuid.UUID
	// ReadCategoryIDs and ReadCourseIDs cover courses the viewer can read
	// (including drafts and private courses, but only when visible is true).
	ReadCategoryIDs []uuid.UUID
	ReadCourseIDs   []uuid.UUID

	CategoryID    *uuid.UUID
	Status        string
	SearchPattern string
	Page          Page
}
