// Package quiz owns the question banks of courses, quizzes and their attempts:
// the timed exam, its autosaved answers and their grades. The activity a quiz
// belongs to is owned by the activity module.
package quiz

import (
	"time"

	"github.com/google/uuid"
)

// Capabilities checked by this module, seeded by migrations 00002 & 00020.
const (
	CapManage         = "quiz:manage"
	CapAttempt        = "quiz:attempt"
	CapGrade          = "quiz:grade"
	CapProctor        = "quiz:proctor"
	CapActivityManage = "activity:manage"
)

// kindQuiz is the activities.kind of every quiz.
const kindQuiz = "quiz"

// Question kinds.
const (
	KindMCQ         = "mcq"
	KindMultiSelect = "multi_select"
	KindTrueFalse   = "true_false"
	KindShortAnswer = "short_answer"
	KindEssay       = "essay"
)

// Scoring rules of multi_select questions.
const (
	ScoringAllOrNothing = "all_or_nothing"
	ScoringPartial      = "partial"
)

// When students see their results.
const (
	ResultsImmediately = "immediately"
	ResultsAfterClose  = "after_close"
	ResultsNever       = "never"
)

// Attempt states. An attempt goes from in_progress straight to grading, when
// answered essays wait for a grader, or to graded. submitted and auto_submitted
// are valid in the schema but not used: SubmitReason tells how it ended.
const (
	StatusInProgress    = "in_progress"
	StatusSubmitted     = "submitted"
	StatusAutoSubmitted = "auto_submitted"
	StatusGrading       = "grading"
	StatusGraded        = "graded"
)

// Who ended an attempt.
const (
	ReasonStudent     = "student"
	ReasonTimeExpired = "time_expired"
	ReasonInstructor  = "instructor"
)

// Codes of the conflicts this module reports to clients.
const (
	CodeQuestionInUse             = "question_in_use"
	CodeQuestionRemoved           = "question_removed"
	CodeQuizHasAttempts           = "quiz_has_attempts"
	CodeQuizNotOpen               = "quiz_not_open"
	CodeQuizClosed                = "quiz_closed"
	CodeNoAttemptsLeft            = "no_attempts_left"
	CodeQuizEmpty                 = "quiz_empty"
	CodeAttemptClosed             = "attempt_closed"
	CodeAttemptNotSubmitted       = "attempt_not_submitted"
	CodeAttemptNoDeadline         = "attempt_no_deadline"
	CodeQuestionCategoryNameTaken = "question_category_name_taken"
	CodeQuestionCategoryDefault   = "question_category_default"
	CodeQuestionCategoryNotEmpty  = "question_category_not_empty"
)

const (
	// Grace is how long after its deadline an attempt still accepts answers that
	// were already on their way. The sweeper closes attempts after it.
	Grace = 3 * time.Second

	DefaultPoints      = 1
	DefaultMaxScore    = 100
	DefaultMaxAttempts = 1

	// SocketRoute is where the live exam WebSocket is served.
	SocketRoute = "/api/v1/ws/quiz-attempts/{attemptId}"
	// ProctorSocketRoute is where the dedicated proctoring WebSocket is served.
	ProctorSocketRoute = "/api/v1/ws/quizzes/{quizId}/proctor"

	// Proctor action kinds and validation bounds.
	ProctorActionForceSubmit = "force_submit"
	ProctorActionExtendTime  = "extend_time"
	MinExtendMinutes         = 1
	MaxExtendMinutes         = 120
	MaxProctorReasonLen      = 500
	defaultProctorActionsCap = 50
)

// SocketPath is the WebSocket path of one attempt.
func SocketPath(attemptID uuid.UUID) string {
	return "/api/v1/ws/quiz-attempts/" + attemptID.String()
}

// ProctorSocketPath is the dedicated WebSocket path for proctoring one quiz.
func ProctorSocketPath(quizID uuid.UUID) string {
	return "/api/v1/ws/quizzes/" + quizID.String() + "/proctor"
}

// Activity is the part of a quiz that the activity module owns.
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

// ActivityChanges are the changes to that part; nil fields are left unchanged.
type ActivityChanges struct {
	Title     *string
	Summary   *string
	IsVisible *bool
}

func (c ActivityChanges) empty() bool {
	return c.Title == nil && c.Summary == nil && c.IsVisible == nil
}

// Option is one choice of an mcq or multi_select question.
type Option struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// Payload is questions.payload. Which fields a question has depends on its kind;
// normalizePayload enforces that. The answer key fields must never reach a
// student during an attempt.
type Payload struct {
	Options []Option `json:"options,omitempty"`
	// Answer keys.
	CorrectOptionID  *string  `json:"correct_option_id,omitempty"`
	CorrectOptionIDs []string `json:"correct_option_ids,omitempty"`
	Scoring          *string  `json:"scoring,omitempty"`
	CorrectAnswer    *bool    `json:"correct_answer,omitempty"`
	AcceptedAnswers  []string `json:"accepted_answers,omitempty"`
	CaseSensitive    *bool    `json:"case_sensitive,omitempty"`
	// Guidance is shown to students, Rubric to graders only. Explanation is
	// shown after results are revealed. All three are sanitized HTML.
	Guidance    *string `json:"guidance,omitempty"`
	Rubric      *string `json:"rubric,omitempty"`
	Explanation *string `json:"explanation,omitempty"`
}

// QuestionCategory is a node in a course's hierarchical question bank tree.
type QuestionCategory struct {
	ID            uuid.UUID
	CourseID      uuid.UUID
	ParentID      *uuid.UUID
	Name          string
	Description   string
	Position      int32
	IsDefault     bool
	QuestionCount int64
	CreatedBy     *uuid.UUID
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// NewQuestionCategory is the input of CreateQuestionCategory.
type NewQuestionCategory struct {
	ParentID    *uuid.UUID
	Name        string
	Description string
	Position    int32
}

// QuestionCategoryChanges is the input of UpdateQuestionCategory; nil fields
// are left unchanged.
type QuestionCategoryChanges struct {
	ParentID    Optional[uuid.UUID]
	Name        *string
	Description *string
	Position    *int32
}

// MoveQuestionsResult reports how many questions were moved to TargetCategoryID.
type MoveQuestionsResult struct {
	MovedCount       int64
	TargetCategoryID uuid.UUID
}

// Question is an entry of a course's question bank.
type Question struct {
	ID         uuid.UUID
	CourseID   uuid.UUID
	CategoryID *uuid.UUID
	Kind       string
	// Prompt is sanitized HTML (or legacy plain text / markdown).
	Prompt        string
	Payload       Payload
	DefaultPoints float64
	Tags          []string
	CreatedBy     uuid.UUID
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// NewQuestion is the input of CreateQuestion.
type NewQuestion struct {
	CategoryID    *uuid.UUID
	Kind          string
	Prompt        string
	Payload       Payload
	DefaultPoints *float64
	Tags          []string
}

// QuestionChanges is the input of UpdateQuestion; nil fields are left unchanged.
// A new payload replaces the old one whole.
type QuestionChanges struct {
	CategoryID    *uuid.UUID
	Prompt        *string
	Payload       *Payload
	DefaultPoints *float64
	Tags          *[]string
}

// QuestionFilter narrows a listing of the bank; empty fields match everything.
type QuestionFilter struct {
	Kind                 string
	Tag                  string
	Search               string
	CategoryID           *uuid.UUID
	IncludeSubcategories bool
	// CategoryIDs is resolved by the service (single category or recursive
	// subtree) and passed to the store.
	CategoryIDs []uuid.UUID
}

// Page is a validated slice of a listing.
type Page struct {
	Limit  int32
	Offset int32
}

// QuestionPage is one page of a question bank.
type QuestionPage struct {
	Items []Question
	Total int64
	Page  Page
}

// Settings is the quizzes row: everything but the activity.
type Settings struct {
	ActivityID uuid.UUID
	// Instructions is untrusted markdown, stored as written.
	Instructions     string
	TimeLimitSeconds *int32
	OpenAt           *time.Time
	CloseAt          *time.Time
	MaxAttempts      int32
	ShuffleQuestions bool
	ShuffleOptions   bool
	ShowResultsMode  string
	MaxScore         float64
	UpdatedAt        time.Time
}

// Quiz is an activity with its settings.
type Quiz struct {
	Activity Activity
	Settings Settings
}

// QuizQuestion is a question as a quiz lists it.
type QuizQuestion struct {
	QuestionID uuid.UUID
	Position   int32
	Points     float64
}

// QuizQuestionDetail is a QuizQuestion with the question, for authors.
type QuizQuestionDetail struct {
	QuizQuestion
	Question Question
}

// QuestionChoice is one entry of SetQuizQuestions.
type QuestionChoice struct {
	QuestionID uuid.UUID
	// Points defaults to the question's DefaultPoints.
	Points *float64
}

// NewQuiz is the input of CreateQuiz; nil fields get their default.
type NewQuiz struct {
	Title            string
	Summary          string
	IsVisible        bool
	Instructions     string
	TimeLimitSeconds *int32
	OpenAt           *time.Time
	CloseAt          *time.Time
	MaxAttempts      *int32
	ShuffleQuestions bool
	ShuffleOptions   bool
	ShowResultsMode  *string
	MaxScore         *float64
}

// Optional is a change to a value that can also be removed.
type Optional[T any] struct {
	// Set says that the value changes, to Value, which may be nil.
	Set   bool
	Value *T
}

// QuizChanges is the input of UpdateQuiz; unset fields are left unchanged.
type QuizChanges struct {
	Activity         ActivityChanges
	Instructions     *string
	TimeLimitSeconds Optional[int32]
	OpenAt           Optional[time.Time]
	CloseAt          Optional[time.Time]
	MaxAttempts      *int32
	ShuffleQuestions *bool
	ShuffleOptions   *bool
	ShowResultsMode  *string
	MaxScore         *float64
}

// QuizDetail is a quiz as one user sees it.
type QuizDetail struct {
	Quiz
	QuestionCount int
	TotalPoints   float64
	// MyAttempts are the caller's own, oldest first.
	MyAttempts []Attempt
	// Questions is set for holders of quiz:manage only.
	Questions []QuizQuestionDetail
}

// Slot is one question of an attempt as it was fixed when the attempt started:
// its points and the order its options are shown in.
type Slot struct {
	QuestionID uuid.UUID `json:"question_id"`
	Points     float64   `json:"points"`
	Options    []string  `json:"options,omitempty"`
}

// Attempt is one try of one student at a quiz.
type Attempt struct {
	ID          uuid.UUID
	QuizID      uuid.UUID
	UserID      uuid.UUID
	Number      int32
	Status      string
	StartedAt   time.Time
	DeadlineAt  *time.Time
	SubmittedAt *time.Time
	Slots       []Slot
	// Score is on the scale of MaxScore, once the attempt is graded.
	Score        *float64
	MaxScore     float64
	GradedAt     *time.Time
	SubmitReason string
}

// Answer is quiz_responses.answer_payload. Which field is set depends on the
// kind of the question; none set means no answer.
type Answer struct {
	OptionID  *string  `json:"option_id,omitempty"`
	OptionIDs []string `json:"option_ids,omitempty"`
	Value     *bool    `json:"value,omitempty"`
	// Text is untrusted input.
	Text *string `json:"text,omitempty"`
}

// Response is the stored answer to one question of an attempt, and its grade.
type Response struct {
	QuestionID    uuid.UUID
	Seq           int64
	Answer        Answer
	IsCorrect     *bool
	PointsAwarded *float64
	Feedback      string
	GradedBy      *uuid.UUID
	GradedAt      *time.Time
	AnsweredAt    time.Time
}

// AnswerInput is one answer to save. Seq orders the saves of one question: a
// save is applied only if its Seq is higher than the stored one.
type AnswerInput struct {
	QuestionID uuid.UUID
	Seq        int64
	Answer     Answer
}

// Saved is what is stored for a question after a save.
type Saved struct {
	QuestionID uuid.UUID
	Seq        int64
	SavedAt    time.Time
	// Applied is false when a newer answer was already stored.
	Applied bool
}

// AttemptQuestion is a question as an attempt shows it.
type AttemptQuestion struct {
	QuestionID uuid.UUID
	Kind       string
	Prompt     string
	Points     float64
	// Options are in the order of the attempt.
	Options  []Option
	Guidance *string
	// AnswerKey is set only when the results may be shown.
	AnswerKey *Payload
}

// Participant is what this module needs to know about a user.
type Participant struct {
	ID       uuid.UUID
	Username string
	FullName string
	Email    string
}

// AttemptView is an attempt as one user may see it.
type AttemptView struct {
	Attempt Attempt
	// User is set for graders, while the account still exists.
	User       *Participant
	ServerTime time.Time
	// RemainingMS is set for open attempts with a deadline.
	RemainingMS    *int64
	ResultsVisible bool
	Questions      []AttemptQuestion
	// Responses carry no grades unless ResultsVisible.
	Responses []Response
}

// AttemptSummary is an attempt in a listing.
type AttemptSummary struct {
	Attempt Attempt
	User    *Participant
}

// AttemptPage is one page of the attempts of a quiz.
type AttemptPage struct {
	Items []AttemptSummary
	Total int64
	Page  Page
}

// Ticket opens the live exam WebSocket once.
type Ticket struct {
	Ticket       string
	ExpiresAt    time.Time
	Path         string
	Subprotocols []string
}

// AttemptResponseStat holds non-sensitive progress metrics for one attempt.
type AttemptResponseStat struct {
	AttemptID     uuid.UUID
	AnsweredCount int
	LastSavedAt   *time.Time
}

// ProctorAction is an audit entry from quiz_proctor_actions.
type ProctorAction struct {
	ID           uuid.UUID
	QuizID       uuid.UUID
	AttemptID    uuid.UUID
	ActorID      uuid.UUID
	Actor        *Participant
	Action       string
	Reason       string
	DeltaSeconds int32
	Metadata     []byte
	CreatedAt    time.Time
}

// ProctorAttempt is one participant's live exam state in the proctor dashboard.
// It strictly omits answer payloads and answer keys.
type ProctorAttempt struct {
	AttemptID       uuid.UUID
	UserID          uuid.UUID
	User            *Participant
	AttemptNumber   int32
	Status          string
	SubmitReason    string
	Presence        string
	TabState        string
	DisconnectCount int
	TabHiddenCount  int
	AnsweredCount   int
	TotalQuestions  int
	StartedAt       time.Time
	DeadlineAt      *time.Time
	SubmittedAt     *time.Time
	LastSavedAt     *time.Time
	LastSeenAt      *time.Time
}

// ProctorSummary holds aggregate counts for the proctoring header strip.
type ProctorSummary struct {
	InProgressCount int
	OnlineCount     int
	OfflineCount    int
	SubmittedCount  int
}

// ProctorSnapshot is the complete REST snapshot of a quiz's live exam room.
type ProctorSnapshot struct {
	QuizID           uuid.UUID
	CourseID         uuid.UUID
	QuizTitle        string
	TimeLimitSeconds *int32
	ServerTime       time.Time
	Summary          ProctorSummary
	Attempts         []ProctorAttempt
	RecentActions    []ProctorAction
}

// ProctorActionOutcome is returned by force-submit and extend-time endpoints.
type ProctorActionOutcome struct {
	Action      ProctorAction
	AttemptID   uuid.UUID
	Status      string
	DeadlineAt  *time.Time
	SubmittedAt *time.Time
}
