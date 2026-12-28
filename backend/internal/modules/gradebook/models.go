// Package gradebook owns the gradebook of a course: weighted grade categories,
// grade items, and the grades of students. The items of assignments,
// quizzes and lessons are filled in from the events of those modules; teachers add manual items,
// override any grade and give feedback.
package gradebook

import (
	"time"

	"github.com/google/uuid"
)

// Capabilities checked by this module, seeded by migration 00002.
const (
	CapViewOwn = "gradebook:view_own"
	CapViewAll = "gradebook:view_all"
	CapEdit    = "gradebook:edit"
)

// Source types: where the scores of an item come from.
const (
	SourceAssignment         = "assignment"
	SourceQuiz               = "quiz"
	SourceLesson             = "lesson"
	SourceWorkshopSubmission = "workshop_submission"
	SourceWorkshopAssessment = "workshop_assessment"
	SourceScorm              = "scorm"
	SourceManual             = "manual"
)

// CodeItemSourced is reported when a change only manual items allow is asked
// of an assignment, quiz or lesson item.
const CodeItemSourced = "grade_item_sourced"

const (
	// MaxScoreLimit is the largest score NUMERIC(6,2) holds.
	MaxScoreLimit = 9999.99
	// MaxItemWeight is the largest item weight NUMERIC(5,2) holds.
	MaxItemWeight = 999.99
	// MaxCategoryWeight is the largest category weight.
	MaxCategoryWeight = 100
	// DefaultMaxScore applies when a manual item is given no maximum.
	DefaultMaxScore = 100
	// DefaultItemWeight applies when a manual item is given no weight.
	DefaultItemWeight = 1

	maxNameLen     = 200
	maxFeedbackLen = 20000
)

// Category is a weighted group of items in a course.
type Category struct {
	ID        uuid.UUID
	CourseID  uuid.UUID
	Name      string
	Weight    float64
	SortOrder int32
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Item is something graded in a course.
type Item struct {
	ID         uuid.UUID
	CourseID   uuid.UUID
	CategoryID *uuid.UUID
	SourceType string
	// SourceID is the assignment, quiz or lesson activity, nil for manual items.
	SourceID  *uuid.UUID
	Title     string
	MaxScore  float64
	Weight    float64
	IsHidden  bool
	Position  int32
	CreatedAt time.Time
	UpdatedAt time.Time
}

// IsManual reports whether teachers grade the item in the gradebook only.
func (i Item) IsManual() bool { return i.SourceType == SourceManual }

// Entry is the grade of one user for one item.
type Entry struct {
	ID          uuid.UUID
	GradeItemID uuid.UUID
	UserID      uuid.UUID
	// RawScore is the grade of the source on the item's scale.
	RawScore *float64
	// OverrideScore, set by a teacher, takes precedence over RawScore.
	OverrideScore  *float64
	Feedback       string
	SourceGradedAt *time.Time
	OverriddenBy   *uuid.UUID
	OverriddenAt   *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

// Score is the effective score: the override if set, otherwise the raw score.
// It is nil while there is no grade.
func (e Entry) Score() *float64 {
	if e.OverrideScore != nil {
		return e.OverrideScore
	}
	return e.RawScore
}

// SourceRecord is one graded submission or attempt behind an entry.
type SourceRecord struct {
	ID       uuid.UUID
	ItemID   uuid.UUID
	UserID   uuid.UUID
	RecordID uuid.UUID
	Score    float64
	MaxScore float64
	GradedAt time.Time
}

// Grade is a grade that an assignment, quiz or lesson reported.
type Grade struct {
	SourceType string
	CourseID   uuid.UUID
	ActivityID uuid.UUID
	// RecordID is the submission or attempt.
	RecordID uuid.UUID
	UserID   uuid.UUID
	Title    string
	// Score is on the scale of MaxScore, the source's when it was graded.
	Score    float64
	MaxScore float64
	GradedAt time.Time
	// ReplaceSources marks an authoritative aggregated score (such as a quiz's
	// grading_method aggregate) that replaces any prior per-attempt source rows
	// for (grade_item_id, user_id) when its GradedAt is not older than the
	// newest stored source record.
	ReplaceSources bool
	// ForceReplace overrides the latest-timestamp staleness guard when an
	// authoritative recalculation occurs after deleting attempts.
	ForceReplace bool
}

// Course is what this module needs to know about a course.
type Course struct {
	ID    uuid.UUID
	Code  string
	Title string
}

// Participant is what this module needs to know about a user.
type Participant struct {
	ID       uuid.UUID
	Username string
	FullName string
	Email    string
}

// NewCategory is the input of CreateCategory; nil fields get their default.
type NewCategory struct {
	Name      string
	Weight    *float64
	SortOrder *int32
}

// CategoryChanges is the input of UpdateCategory; nil fields are left unchanged.
type CategoryChanges struct {
	Name      *string
	Weight    *float64
	SortOrder *int32
}

// NewItem is the input of CreateItem; nil fields get their default.
type NewItem struct {
	Title      string
	CategoryID *uuid.UUID
	MaxScore   *float64
	Weight     *float64
	IsHidden   *bool
	// Position nil appends the item.
	Position *int32
}

// OptionalID is a change to a reference that can also be removed.
type OptionalID struct {
	// Set says that the reference changes, to Value, which may be nil.
	Set   bool
	Value *uuid.UUID
}

// ItemChanges is the input of UpdateItem; unset fields are left unchanged.
type ItemChanges struct {
	// Title can be changed for manual items only.
	Title      *string
	CategoryID OptionalID
	MaxScore   *float64
	Weight     *float64
	IsHidden   *bool
	Position   *int32
}

// Override is the input of SetEntry.
type Override struct {
	// Score nil removes the override.
	Score    *float64
	Feedback string
}

// StudentView is the gradebook of a course as one student sees it.
type StudentView struct {
	CourseID   uuid.UUID
	Categories []Category
	// Items are the visible items.
	Items   []Item
	Entries map[uuid.UUID]Entry
	Result  Result
}

// Matrix is the gradebook of a course as teachers see it.
type Matrix struct {
	Course     Course
	Categories []Category
	Items      []Item
	// Nominal is the result were every item graded in full: it tells which
	// items count and their share of the final grade.
	Nominal  Result
	Students []StudentRow
}

// StudentRow is one student of the matrix.
type StudentRow struct {
	User    Participant
	Entries map[uuid.UUID]Entry
	Result  Result
}

// Export is a file of the gradebook.
type Export struct {
	Filename string
	Content  []byte
}
