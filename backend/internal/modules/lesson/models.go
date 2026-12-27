// Package lesson owns branching lessons: lesson_settings, lesson_pages,
// lesson_branches, lesson_attempts and lesson_attempt_steps. Activity rows
// belong to the activity module, enrolments to course, and user identities to
// iam. The gradebook and activity completion hear of grades through LessonGraded.
//
// Participants never receive a Page or a Branch, which hold the correct answers,
// but the PlayPage that playPage makes of them.
package lesson

import (
	"time"

	"github.com/google/uuid"
)

// KindLesson matches activity.KindLesson.
const KindLesson = "lesson"

// Page kinds persisted in lesson_pages.kind.
const (
	PageContent  = "content"
	PageQuestion = "question"
)

// Question types persisted in lesson_pages.question_type.
const (
	QuestionMCQ       = "mcq"
	QuestionTrueFalse = "true_false"
	QuestionShortText = "short_text"
)

// Jump types persisted in lesson_branches.jump_type.
const (
	JumpNextPage     = "next_page"
	JumpPreviousPage = "previous_page"
	JumpThisPage     = "this_page"
	JumpEndOfLesson  = "end_of_lesson"
	JumpSpecificPage = "specific_page"
)

// Grading methods persisted in lesson_settings.grading_method.
const (
	GradingHighest = "highest"
	GradingLatest  = "latest"
	GradingAverage = "average"
)

// Attempt states persisted in lesson_attempts.status.
const (
	StatusInProgress = "in_progress"
	StatusCompleted  = "completed"
)

const (
	defaultMaxScore = 100
	// maxMaxScore is the largest score NUMERIC(6,2) and the gradebook hold.
	maxMaxScore       = 9999.99
	maxMaxAttempts    = 1000
	maxPages          = 200
	maxPageTitle      = 200
	maxBodyHTML       = 200000
	maxResponseHTML   = 20000
	maxBranches       = 20
	minChoices        = 2
	maxChoices        = 10
	maxLabel          = 500
	maxAnswer         = 500
	maxBranchScore    = 1000
	defaultScoreRight = 1

	// An attempt ends after minStepLimit steps, or stepsPerPage for each page of
	// the lesson if that is more: jumps can lead back forever.
	minStepLimit = 50
	stepsPerPage = 10
)

// Page sizes of the list of attempts.
const (
	DefaultPageSize = 20
	MaxPageSize     = 100
)

// Conflict and denial codes shown to clients.
const (
	CodeNotOpen           = "lesson_not_open"
	CodeClosed            = "lesson_closed"
	CodeNoPages           = "lesson_no_pages"
	CodeAttemptsExhausted = "lesson_attempts_exhausted"
	CodeAttemptCompleted  = "lesson_attempt_completed"
	CodeAttemptInProgress = "lesson_attempt_in_progress"
	CodePageChanged       = "lesson_page_changed"
	CodePageHasAnswers    = "lesson_page_has_answers"
	CodePageReferenced    = "lesson_page_referenced"
	CodeTooManyPages      = "lesson_too_many_pages"
	CodeReviewDisabled    = "lesson_review_disabled"
)

// Activity mirrors activity.Activity so this module does not import activity.
type Activity struct {
	ID        uuid.UUID
	CourseID  uuid.UUID
	SectionID uuid.UUID
	Kind      string
	Title     string
	Summary   string
	Position  int32
	IsVisible bool
	CreatedBy uuid.UUID
	CreatedAt time.Time
	UpdatedAt time.Time
}

// ActivityChanges updates the activity row owned by the activity module.
type ActivityChanges struct {
	Title     *string
	Summary   *string
	IsVisible *bool
}

// Settings holds the lesson_settings row.
type Settings struct {
	ActivityID uuid.UUID
	MaxScore   float64
	// MaxAttempts is nil when attempts are not limited.
	MaxAttempts *int32
	// AllowReview lets participants look back at their completed attempts.
	AllowReview   bool
	GradingMethod string
	OpenAt        *time.Time
	CloseAt       *time.Time
}

// Branch is a button of a content page or an answer of a question page, and
// where it leads.
type Branch struct {
	ID       uuid.UUID
	PageID   uuid.UUID
	Position int32
	Label    string
	// AnswerText is the accepted answer of a short_text question; nil matches
	// any answer no other branch does.
	AnswerText   *string
	ResponseHTML string
	IsCorrect    bool
	Score        float64
	JumpType     string
	// JumpTarget is only set for JumpSpecificPage, and nil there once the page
	// is gone.
	JumpTarget *uuid.UUID
}

// Page holds one lesson_pages row and its branches.
type Page struct {
	ID         uuid.UUID
	ActivityID uuid.UUID
	Position   int32
	Kind       string
	// QuestionType is only set for PageQuestion.
	QuestionType string
	Title        string
	BodyHTML     string
	Branches     []Branch
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// PageView is a page as managers see it.
type PageView struct {
	Page
	// Steps counts the times participants have been through the page.
	Steps int
}

// Attempt holds one lesson_attempts row.
type Attempt struct {
	ID         uuid.UUID
	ActivityID uuid.UUID
	UserID     uuid.UUID
	Number     int32
	Status     string
	// CurrentPageID is nil once the attempt is completed, or when no page was
	// left to go on with; see currentPage.
	CurrentPageID *uuid.UUID
	StepCount     int32
	EarnedPoints  float64
	MaxPoints     float64
	// Score is on the scale of Settings.MaxScore, and 0 until the attempt is
	// completed.
	Score       float64
	StartedAt   time.Time
	CompletedAt *time.Time
}

// Step holds one lesson_attempt_steps row: what a participant did on a page.
type Step struct {
	ID        uuid.UUID
	AttemptID uuid.UUID
	PageID    uuid.UUID
	BranchID  *uuid.UUID
	// AnswerText is the label chosen or the answer typed.
	AnswerText *string
	// IsCorrect is nil on content pages.
	IsCorrect      *bool
	PointsAwarded  float64
	PointsPossible float64
	Order          int32
	AnsweredAt     time.Time
}

// Person is a resolved user summary from iam (with email_visibility applied).
type Person struct {
	ID        uuid.UUID
	FullName  string
	Email     string
	AvatarURL string
}

// Lesson is the read model of a lesson for one reader.
type Lesson struct {
	Activity  Activity
	Settings  Settings
	PageCount int
	IsOpen    bool
	CanManage bool
	// CanStart is whether the reader can start or resume an attempt now.
	CanStart bool
	// AttemptsLeft is nil when attempts are not limited.
	AttemptsLeft *int
	// Attempts are the reader's own.
	Attempts []Attempt
	// FinalScore is the reader's grade, nil before the first completed attempt.
	FinalScore *float64
	// AttemptCount counts everybody's attempts. It is only set for managers.
	AttemptCount *int
}

// openAttempt returns the attempt under way, or nil.
func openAttempt(attempts []Attempt) *Attempt {
	for i := range attempts {
		if attempts[i].Status == StatusInProgress {
			return &attempts[i]
		}
	}
	return nil
}

// PlayChoice is a branch as participants see it before they choose.
type PlayChoice struct {
	ID    uuid.UUID
	Label string
}

// PlayPage is a page as participants see it. It must not tell which choice is
// correct, where one leads, or the accepted answers.
type PlayPage struct {
	ID           uuid.UUID
	Kind         string
	QuestionType string
	Title        string
	BodyHTML     string
	Choices      []PlayChoice
}

// PlayState is where the participant of an attempt stands.
type PlayState struct {
	Attempt   Attempt
	PageCount int
	// PagesDone counts the different pages the participant has been through.
	PagesDone int
	// Page is nil once the attempt is completed.
	Page *PlayPage
}

// Answer is the input to SubmitStep.
type Answer struct {
	PageID uuid.UUID
	// Step is the number the step will have.
	Step       int
	BranchID   *uuid.UUID
	AnswerText *string
}

// StepResult is what a participant learns about their step.
type StepResult struct {
	IsCorrect      *bool
	PointsAwarded  float64
	PointsPossible float64
	ResponseHTML   string
	// StepLimitReached tells that the attempt ended because it was too long.
	StepLimitReached bool
	State            PlayState
}

// StepView is a step with the feedback of its branch.
type StepView struct {
	Step
	ResponseHTML string
}

// AttemptDetail is an attempt with everything done in it.
type AttemptDetail struct {
	Attempt Attempt
	// Participant is only set for managers.
	Participant *Person
	// Pages are the pages of the steps, in the order of the lesson.
	Pages []Page
	Steps []StepView
}

// AttemptRow is one attempt in the report.
type AttemptRow struct {
	Attempt     Attempt
	Participant Person
	// FinalScore is the grade of the participant, over all of their attempts.
	FinalScore *float64
}

// AttemptStats sums up all attempts of a lesson. The scores are nil without a
// completed attempt.
type AttemptStats struct {
	Participants int
	Attempts     int
	Completed    int
	AverageScore *float64
	HighestScore *float64
}

// Paging selects a part of a listing.
type Paging struct {
	Limit  int
	Offset int
}

// AttemptPage is one page of the report.
type AttemptPage struct {
	Items  []AttemptRow
	Stats  AttemptStats
	Paging Paging
}

// NewLesson is the input to CreateLesson; nil fields get their default.
type NewLesson struct {
	Title         string
	Summary       string
	IsVisible     bool
	MaxScore      *float64
	MaxAttempts   *int32
	AllowReview   bool
	GradingMethod *string
	OpenAt        *time.Time
	CloseAt       *time.Time
}

// Optional distinguishes omitted, null and a value in PATCH bodies.
type Optional[T any] struct {
	Set   bool
	Value *T
}

// Changes is the input to UpdateLesson.
type Changes struct {
	ActivityChanges
	MaxScore      *float64
	MaxAttempts   Optional[int32]
	AllowReview   *bool
	GradingMethod *string
	OpenAt        Optional[time.Time]
	CloseAt       Optional[time.Time]
}

// BranchInput is a branch the page has already when ID is set, or a new one.
type BranchInput struct {
	ID           *uuid.UUID
	Label        string
	AnswerText   *string
	ResponseHTML string
	IsCorrect    bool
	// Score is nil when the caller leaves the points to the default.
	Score      *float64
	JumpType   string
	JumpTarget *uuid.UUID
}

// PageInput is the whole content of a page.
type PageInput struct {
	Kind         string
	QuestionType string
	Title        string
	BodyHTML     string
	Branches     []BranchInput
}

// CSVExport is a rendered UTF-8 BOM CSV file ready to stream.
type CSVExport struct {
	Filename string
	Content  []byte
}
