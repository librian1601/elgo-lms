package workshop

import (
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
)

// Names of domain events published by this module after transaction commit.
const (
	EventWorkshopCreated     = "workshop.created"
	EventWorkshopUpdated     = "workshop.updated"
	EventSubmissionSubmitted = "workshop.submission_submitted"
	EventAssessmentSubmitted = "workshop.assessment_submitted"
	EventSubmissionGraded    = "workshop.submission_graded"
	EventAssessmentGraded    = "workshop.assessment_graded"
)

const (
	submissionGradeSuffix = " (Karya)"
	assessmentGradeSuffix = " (Penilaian)"
	maxGradeItemTitleLen  = 200
)

// SubmissionGradeTitle returns the canonical gradebook column title for a
// workshop's submission score (`<Title> (Karya)`), bounded to 200 runes.
func SubmissionGradeTitle(workshopTitle string) string {
	return suffixedGradeTitle(workshopTitle, submissionGradeSuffix)
}

// AssessmentGradeTitle returns the canonical gradebook column title for a
// workshop's peer-assessment score (`<Title> (Penilaian)`), bounded to 200 runes.
func AssessmentGradeTitle(workshopTitle string) string {
	return suffixedGradeTitle(workshopTitle, assessmentGradeSuffix)
}

func suffixedGradeTitle(base, suffix string) string {
	suffixRunes := utf8.RuneCountInString(suffix)
	limit := maxGradeItemTitleLen - suffixRunes
	if utf8.RuneCountInString(base) <= limit {
		return base + suffix
	}
	runes := []rune(base)
	return string(runes[:limit]) + suffix
}

// WorkshopCreated is published after a workshop is created or restored from
// the recycle bin so the gradebook provisions both submission and assessment
// grade items.
type WorkshopCreated struct {
	CourseID           uuid.UUID
	ActivityID         uuid.UUID
	Title              string
	SubmissionMaxScore float64
	AssessmentMaxScore float64
	OccurredAt         time.Time
}

// EventName implements eventbus.Event.
func (WorkshopCreated) EventName() string { return EventWorkshopCreated }

// WorkshopUpdated is published after a workshop's title or max scores change
// so both gradebook items stay synchronized.
type WorkshopUpdated struct {
	CourseID                   uuid.UUID
	ActivityID                 uuid.UUID
	Title                      string
	PreviousSubmissionMaxScore float64
	SubmissionMaxScore         float64
	PreviousAssessmentMaxScore float64
	AssessmentMaxScore         float64
	OccurredAt                 time.Time
}

// EventName implements eventbus.Event.
func (WorkshopUpdated) EventName() string { return EventWorkshopUpdated }

// SubmissionSubmitted is published after a participant submits or updates their
// workshop work.
type SubmissionSubmitted struct {
	CourseID     uuid.UUID
	ActivityID   uuid.UUID
	SubmissionID uuid.UUID
	AuthorID     uuid.UUID
	SubmittedAt  time.Time
}

// EventName implements eventbus.Event.
func (SubmissionSubmitted) EventName() string { return EventSubmissionSubmitted }

// AssessmentSubmitted is published after a reviewer submits a peer assessment.
type AssessmentSubmitted struct {
	CourseID     uuid.UUID
	ActivityID   uuid.UUID
	AssessmentID uuid.UUID
	ReviewerID   uuid.UUID
	AllCompleted bool
	SubmittedAt  time.Time
}

// EventName implements eventbus.Event.
func (AssessmentSubmitted) EventName() string { return EventAssessmentSubmitted }

// SubmissionGraded publishes one participant's effective submission grade into
// the `workshop_submission` gradebook item and completion tracker.
type SubmissionGraded struct {
	CourseID     uuid.UUID
	ActivityID   uuid.UUID
	SubmissionID uuid.UUID
	UserID       uuid.UUID
	Title        string
	Score        float64
	MaxScore     float64
	GradedAt     time.Time
}

// EventName implements eventbus.Event.
func (SubmissionGraded) EventName() string { return EventSubmissionGraded }

// AssessmentGraded publishes one participant's effective peer-assessment grade
// into the `workshop_assessment` gradebook item.
type AssessmentGraded struct {
	CourseID   uuid.UUID
	ActivityID uuid.UUID
	RecordID   uuid.UUID
	UserID     uuid.UUID
	Title      string
	Score      float64
	MaxScore   float64
	GradedAt   time.Time
}

// EventName implements eventbus.Event.
func (AssessmentGraded) EventName() string { return EventAssessmentGraded }
