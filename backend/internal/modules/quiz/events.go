package quiz

import (
	"time"

	"github.com/google/uuid"
)

// Event names published by this module.
const (
	EventQuizSubmitted           = "quiz.submitted"
	EventQuizGraded              = "quiz.graded"
	EventQuizGradeCleared        = "quiz.grade_cleared"
	EventQuestionCategoryCreated = "quiz.question_category_created"
	EventQuestionCategoryUpdated = "quiz.question_category_updated"
	EventQuestionCategoryDeleted = "quiz.question_category_deleted"
	EventQuestionsMoved          = "quiz.questions_moved"
	EventQuestionsDeleted        = "quiz.questions_deleted"
	EventQuestionsImported       = "quiz.questions_imported"
	EventAttemptsDeleted         = "quiz.attempts_deleted"
	EventProctorAction           = "quiz.proctor_action"
)

// QuizSubmitted is published after a student's attempt is closed (whether it
// graded immediately or awaits essay grading).
type QuizSubmitted struct {
	CourseID    uuid.UUID
	ActivityID  uuid.UUID
	AttemptID   uuid.UUID
	UserID      uuid.UUID
	SubmittedAt time.Time
}

// EventName implements eventbus.Event.
func (QuizSubmitted) EventName() string { return EventQuizSubmitted }

// QuizGraded is published after an attempt was graded completely: at
// submission when every answer grades itself, when a grader has graded the
// last essay, on every later change of a grade, or when a quiz's
// grading_method changes and re-aggregates participant grades.
// When Aggregated is true, Score (on the scale of MaxScore) is the
// authoritative final quiz score for UserID across all non-preview graded
// attempts, and GradedAt orders asynchronous delivery.
type QuizGraded struct {
	CourseID   uuid.UUID
	ActivityID uuid.UUID
	AttemptID  uuid.UUID
	// UserID is the student who was graded.
	UserID uuid.UUID
	Title  string
	// Score is on the scale of MaxScore.
	Score    float64
	MaxScore float64
	// GradedBy is nil when the attempt graded itself.
	GradedBy *uuid.UUID
	GradedAt time.Time
	// Aggregated signals that Score already reflects the quiz's grading_method
	// across all non-preview graded attempts of UserID, so downstream consumers
	// should replace rather than MAX over prior per-attempt records.
	Aggregated bool
	// ForceReplace marks an authoritative recalculation (such as after attempt
	// deletion) that must replace stored gradebook/completion records even if a
	// previously recorded attempt had a newer timestamp or higher score.
	ForceReplace bool
}

// EventName implements eventbus.Event.
func (QuizGraded) EventName() string { return EventQuizGraded }

// QuizGradeCleared is published after deleting quiz attempts leaves a
// participant with zero graded attempts on the quiz, instructing downstream
// consumers (gradebook, completion) to clear/re-evaluate the stored score.
type QuizGradeCleared struct {
	CourseID             uuid.UUID
	ActivityID           uuid.UUID
	UserID               uuid.UUID
	HasSubmittedAttempts bool
	ClearedBy            uuid.UUID
	OccurredAt           time.Time
}

// EventName implements eventbus.Event.
func (QuizGradeCleared) EventName() string { return EventQuizGradeCleared }

// QuestionCategoryCreated is published after a question bank category is created.
type QuestionCategoryCreated struct {
	CourseID   uuid.UUID
	CategoryID uuid.UUID
	ParentID   *uuid.UUID
	ActorID    uuid.UUID
}

// EventName implements eventbus.Event.
func (QuestionCategoryCreated) EventName() string { return EventQuestionCategoryCreated }

// QuestionCategoryUpdated is published after a question bank category is updated.
type QuestionCategoryUpdated struct {
	CourseID   uuid.UUID
	CategoryID uuid.UUID
	ParentID   *uuid.UUID
	ActorID    uuid.UUID
}

// EventName implements eventbus.Event.
func (QuestionCategoryUpdated) EventName() string { return EventQuestionCategoryUpdated }

// QuestionCategoryDeleted is published after a question bank category is deleted.
type QuestionCategoryDeleted struct {
	CourseID         uuid.UUID
	CategoryID       uuid.UUID
	MoveToCategoryID *uuid.UUID
	ActorID          uuid.UUID
}

// EventName implements eventbus.Event.
func (QuestionCategoryDeleted) EventName() string { return EventQuestionCategoryDeleted }

// QuestionsMoved is published after questions are bulk-moved to another category.
type QuestionsMoved struct {
	CourseID         uuid.UUID
	TargetCategoryID uuid.UUID
	MovedCount       int64
	ActorID          uuid.UUID
}

// EventName implements eventbus.Event.
func (QuestionsMoved) EventName() string { return EventQuestionsMoved }

// QuestionsDeleted is published after questions are deleted from the bank, one
// or many at a time.
type QuestionsDeleted struct {
	CourseID    uuid.UUID
	QuestionIDs []uuid.UUID
	ActorID     uuid.UUID
}

// EventName implements eventbus.Event.
func (QuestionsDeleted) EventName() string { return EventQuestionsDeleted }

// QuestionsImported is published after a multi-format question bank import commits.
type QuestionsImported struct {
	CourseID          uuid.UUID
	Format            string
	CreatedCount      int
	CreatedCategories int
	ActorID           uuid.UUID
}

// EventName implements eventbus.Event.
func (QuestionsImported) EventName() string { return EventQuestionsImported }

// ProctorActionRecorded is published after a proctor force-submit or time
// extension commits to PostgreSQL.
type ProctorActionRecorded struct {
	ActionID     uuid.UUID
	CourseID     uuid.UUID
	QuizID       uuid.UUID
	QuizTitle    string
	AttemptID    uuid.UUID
	UserID       uuid.UUID // whose attempt it is
	ActorID      uuid.UUID
	Action       string
	Reason       string
	DeltaSeconds int32
	OccurredAt   time.Time
}

// EventName implements eventbus.Event.
func (ProctorActionRecorded) EventName() string { return EventProctorAction }

// AttemptsDeleted is published after staff deleted attempts of a quiz.
type AttemptsDeleted struct {
	CourseID   uuid.UUID
	QuizID     uuid.UUID
	QuizTitle  string
	AttemptIDs []uuid.UUID
	UserIDs    []uuid.UUID // whose attempts they were
	// ActiveCount is how many of them were still in progress.
	ActiveCount int
	ActorID     uuid.UUID
	OccurredAt  time.Time
}

// EventName implements eventbus.Event.
func (AttemptsDeleted) EventName() string { return EventAttemptsDeleted }
