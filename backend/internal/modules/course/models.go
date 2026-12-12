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
	ID               uuid.UUID
	CategoryID       uuid.UUID
	Code             string
	Title            string
	ShortName        string
	Summary          string
	Status           string
	Visibility       string
	SelfEnrolEnabled bool
	// EnrollmentKey is a secret: it is never returned to clients.
	EnrollmentKey *string
	MaxStudents   *int32
	CreatedBy     uuid.UUID
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// Open reports whether anyone, signed in or not, may read the course.
func (c Course) Open() bool {
	return c.Status == StatusPublished && c.Visibility == VisibilityPublic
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
	// SeeAll, VisibleCategoryIDs and VisibleCourseIDs widen what is listed.
	SeeAll             bool
	VisibleCategoryIDs []uuid.UUID
	VisibleCourseIDs   []uuid.UUID

	CategoryID    *uuid.UUID
	Status        string
	SearchPattern string
	Page          Page
}
