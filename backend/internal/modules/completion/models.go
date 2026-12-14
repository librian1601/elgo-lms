// Package completion owns per-activity completion rules, directed activity
// prerequisites (with cycle detection and access gating), and learner progress.
package completion

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

// Completion rule modes, statuses, and sources.
const (
	ModeNone   = "none"
	ModeManual = "manual"
	ModeAuto   = "auto"

	StatusIncomplete = "incomplete"
	StatusCompleted  = "completed"

	SourceManual = "manual"
	SourceAuto   = "auto"

	CapActivityManage = "activity:manage"
)

// Stable machine-readable error codes returned by the completion module.
const (
	CodePrerequisiteCycle  = "prerequisite_cycle"
	CodePrerequisiteNotMet = "prerequisite_not_met"
	CodeCompletionDisabled = "completion_disabled"
	CodeNotManualRule      = "completion_not_manual"
)

// Rule defines how an activity is marked complete.
type Rule struct {
	ActivityID      uuid.UUID
	Mode            string
	RequireView     bool
	RequireSubmit   bool
	RequireGrade    bool
	MinGradePercent *float64
	Metadata        []byte
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// RuleInput carries fields sent by PUT /activities/{activityId}/completion-rule.
type RuleInput struct {
	Mode            string
	RequireView     bool
	RequireSubmit   bool
	RequireGrade    bool
	MinGradePercent *float64
}

// State is a learner's completion status for one activity.
type State struct {
	ActivityID  uuid.UUID
	UserID      uuid.UUID
	Status      string
	Source      string
	CompletedAt *time.Time
	Metadata    []byte
	UpdatedAt   time.Time
}

// Signals stores observed automatic completion signals inside
// activity_completions.metadata so out-of-order and multi-condition events
// evaluate idempotently.
type Signals struct {
	Viewed       bool     `json:"viewed,omitempty"`
	Submitted    bool     `json:"submitted,omitempty"`
	Graded       bool     `json:"graded,omitempty"`
	GradePercent *float64 `json:"grade_percent,omitempty"`
}

// PrerequisiteEdge represents a directed prerequisite relationship where
// ActivityID requires PrerequisiteActivityID to be completed first.
type PrerequisiteEdge struct {
	ActivityID             uuid.UUID
	PrerequisiteActivityID uuid.UUID
	CreatedAt              time.Time
}

// ActivityInfo is the view of an activity the completion module needs without
// touching the activities table directly.
type ActivityInfo struct {
	ID        uuid.UUID
	CourseID  uuid.UUID
	SectionID uuid.UUID
	Kind      string
	Title     string
	IsVisible bool
}

// CourseSettings is the subset of course configuration the completion module
// needs without querying the courses table directly.
type CourseSettings struct {
	CourseID                 uuid.UUID
	CompletionEnabled        bool
	ShowCompletionConditions bool
}

// Participant describes one learner in the instructor completion report.
type Participant struct {
	ID       uuid.UUID
	Username string
	FullName string
	Email    *string
}

// PrerequisiteSummary names an unmet prerequisite so the UI can link directly
// to it from a locked activity screen or course workspace row.
type PrerequisiteSummary struct {
	ID    uuid.UUID
	Kind  string
	Title string
}

// ActivityProgress combines one activity's completion rule, prerequisites, lock
// state, and current user's completion status.
type ActivityProgress struct {
	ActivityID         uuid.UUID
	Rule               Rule
	Status             string
	Source             string
	CompletedAt        *time.Time
	PrerequisiteIDs    []uuid.UUID
	Locked             bool
	UnmetPrerequisites []PrerequisiteSummary
}

// CourseCompletion summarizes completion progress for a user in a course.
type CourseCompletion struct {
	CourseID                 uuid.UUID
	CompletionEnabled        bool
	ShowCompletionConditions bool
	TrackedCount             int
	CompletedCount           int
	ProgressPercent          float64
	Activities               []ActivityProgress
}

// ReportActivity describes a tracked column in the instructor progress report.
type ReportActivity struct {
	ID    uuid.UUID
	Kind  string
	Title string
	Mode  string
}

// ReportStudentRow describes one student's row in the instructor progress report.
type ReportStudentRow struct {
	User            Participant
	TrackedCount    int
	CompletedCount  int
	ProgressPercent float64
	Completions     []State
}

// CourseReport is the instructor completion matrix for a course.
type CourseReport struct {
	CourseID          uuid.UUID
	CompletionEnabled bool
	Activities        []ReportActivity
	Students          []ReportStudentRow
}

// Querier is the persistence surface owned by modules/completion.
type Querier interface {
	LockCourseGraph(ctx context.Context, courseID uuid.UUID) error
	GetRule(ctx context.Context, activityID uuid.UUID) (Rule, error)
	ListRules(ctx context.Context, activityIDs []uuid.UUID) ([]Rule, error)
	UpsertRule(ctx context.Context, rule Rule) (Rule, error)
	ListActivityPrerequisites(ctx context.Context, activityID uuid.UUID) ([]uuid.UUID, error)
	ListPrerequisitesByActivities(ctx context.Context, activityIDs []uuid.UUID) ([]PrerequisiteEdge, error)
	ReplacePrerequisites(ctx context.Context, activityID uuid.UUID, prereqIDs []uuid.UUID) error
	GetCompletion(ctx context.Context, activityID, userID uuid.UUID) (State, error)
	LockCompletion(ctx context.Context, activityID, userID uuid.UUID) (State, error)
	UpsertCompletion(ctx context.Context, state State) (State, error)
	ListUserCompletions(ctx context.Context, userID uuid.UUID, activityIDs []uuid.UUID) ([]State, error)
	ListCompletionsByUsers(ctx context.Context, activityIDs, userIDs []uuid.UUID) ([]State, error)
}

// Store is a Querier that supports transactions.
type Store interface {
	Querier
	InTx(ctx context.Context, fn func(Querier) error) error
}

// Authorizer is satisfied by *rbac.Checker.
type Authorizer interface {
	Can(ctx context.Context, userID uuid.UUID, capability string, contextType rbac.ContextType, contextID *uuid.UUID) (bool, error)
}

// Courses resolves course completion settings through modules/course.
type Courses interface {
	Settings(ctx context.Context, courseID uuid.UUID) (CourseSettings, error)
}

// Activities resolves course activities and access checks through modules/activity.
type Activities interface {
	Find(ctx context.Context, activityID uuid.UUID) (ActivityInfo, error)
	View(ctx context.Context, userID, activityID uuid.UUID) (ActivityInfo, bool, error)
	ListVisible(ctx context.Context, userID, courseID uuid.UUID) ([]ActivityInfo, error)
	CourseActivities(ctx context.Context, courseID uuid.UUID) ([]ActivityInfo, error)
}

// Roster lists active enrolled students through modules/course.
type Roster interface {
	ActiveStudents(ctx context.Context, courseID uuid.UUID) ([]uuid.UUID, error)
}

// Directory looks up participant display details (respecting email_visibility)
// through modules/iam.
type Directory interface {
	Participants(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Participant, error)
}
