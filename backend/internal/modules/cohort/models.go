// Package cohort owns system and category user cohorts, cohort memberships,
// and course cohort sync links. It never touches users or enrollments tables
// directly; user lookups go through Directory (iam) and enrolment mutations go
// through Courses (course) driven by post-commit events.
package cohort

import (
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

// Capabilities checked by this module.
const (
	CapCohortView         = "cohort:view"
	CapCohortManage       = "cohort:manage"
	CapCourseEnrollManage = "course:enroll_manage"
)

// Cohort scopes.
const (
	ScopeSystem   = "system"
	ScopeCategory = "category"
)

// Course roles a cohort sync can assign.
const (
	RoleStudent = "student"
	RoleTeacher = "teacher"
)

// Conflict codes returned to clients.
const (
	CodeIDNumberTaken     = "id_number_taken"
	CodeCohortSyncExists  = "cohort_sync_exists"
	CodeCohortInUseBySync = "cohort_in_use_by_sync"
)

// Cohort is a reusable group of users defined at System or Category scope.
type Cohort struct {
	ID          uuid.UUID
	Name        string
	IDNumber    *string
	Description string
	Scope       string
	CategoryID  *uuid.UUID
	Visible     bool
	MemberCount int64
	CreatedBy   *uuid.UUID
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Context returns the RBAC context in which cohort permissions are evaluated.
func (c Cohort) Context() (rbac.ContextType, *uuid.UUID) {
	if c.Scope == ScopeCategory && c.CategoryID != nil {
		id := *c.CategoryID
		return rbac.ContextCategory, &id
	}
	return rbac.ContextSystem, nil
}

// ResolvedCohort is the lightweight cohort projection returned when resolving
// CSV bulk import cohort id_numbers.
type ResolvedCohort struct {
	ID         uuid.UUID
	Name       string
	IDNumber   string
	Scope      string
	CategoryID *uuid.UUID
	Visible    bool
}

// MemberRecord is one persisted row of cohort_members.
type MemberRecord struct {
	CohortID uuid.UUID
	UserID   uuid.UUID
	AddedBy  *uuid.UUID
	AddedAt  time.Time
}

// UserInfo is the user projection returned by Directory (modules/iam).
type UserInfo struct {
	ID        uuid.UUID
	Username  string
	FullName  string
	Email     string
	AvatarURL string
	IsActive  bool
}

// Member combines cohort membership metadata with the user's directory info.
type Member struct {
	UserID    uuid.UUID
	Username  string
	FullName  string
	Email     string
	AvatarURL string
	IsActive  bool
	AddedAt   time.Time
}

// Candidate is an active user eligible to be added to a cohort.
type Candidate struct {
	ID        uuid.UUID
	Username  string
	FullName  string
	Email     string
	AvatarURL string
}

// SyncLink is the core course-cohort link stored in course_cohort_syncs.
type SyncLink struct {
	ID        uuid.UUID
	CourseID  uuid.UUID
	CohortID  uuid.UUID
	RoleSlug  string
	CreatedBy *uuid.UUID
	CreatedAt time.Time
}

// CourseCohortSync enriches a SyncLink with summary fields of its cohort.
type CourseCohortSync struct {
	SyncLink
	CohortName       string
	CohortIDNumber   *string
	CohortScope      string
	CohortCategoryID *uuid.UUID
	CohortVisible    bool
	MemberCount      int64
}

// AlternativeSync identifies another active cohort sync on the same course
// covering a user when an overlapping cohort or sync is removed.
type AlternativeSync struct {
	UserID   uuid.UUID
	SyncID   uuid.UUID
	RoleSlug string
}

// Reassignment instructs the course module to transfer a cohort_sync enrolment
// to another active sync on the same course instead of unenrolling the user.
type Reassignment struct {
	NewSyncID uuid.UUID
	RoleSlug  string
}

// Page is a validated limit/offset slice.
type Page struct {
	Limit  int32
	Offset int32
}

// ListQuery is the repository-level query for ListCohorts.
type ListQuery struct {
	SeeAllVisible      bool
	SeeAllHidden       bool
	SeeSystemVisible   bool
	SeeSystemHidden    bool
	VisibleCategoryIDs []uuid.UUID
	HiddenCategoryIDs  []uuid.UUID
	Scope              string
	CategoryID         *uuid.UUID
	SearchPattern      string
	Page               Page
}

// ListFilter is the service-level filter for ListCohorts.
type ListFilter struct {
	Scope         string
	CategoryID    *uuid.UUID
	CourseID      *uuid.UUID
	IncludeHidden bool
	Search        string
	Limit         int
	Offset        int
}

// NewCohort is the input for CreateCohort.
type NewCohort struct {
	Name        string
	IDNumber    *string
	Description string
	Scope       string
	CategoryID  *uuid.UUID
	Visible     bool
}

// CohortChanges is the input for UpdateCohort; nil fields are unchanged.
type CohortChanges struct {
	Name          *string
	SetIDNumber   bool
	IDNumber      *string
	Description   *string
	Scope         *string
	SetCategoryID bool
	CategoryID    *uuid.UUID
	Visible       *bool
}

// AddMembersResult summarizes a bulk member addition.
type AddMembersResult struct {
	AddedCount         int
	AlreadyMemberCount int
	AddedUserIDs       []uuid.UUID
}

// RemoveMembersResult summarizes a bulk member removal.
type RemoveMembersResult struct {
	RemovedCount   int
	RemovedUserIDs []uuid.UUID
}
