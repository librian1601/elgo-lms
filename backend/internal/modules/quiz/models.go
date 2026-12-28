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
	// KindWeightedMCQ is a single choice whose every option scores: the chosen
	// one earns points × its weight / the highest weight (TKP style).
	KindWeightedMCQ = "weighted_mcq"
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

// How a participant's final grade is aggregated across multiple graded
// attempts of a quiz. Preview attempts are always excluded.
const (
	GradingMethodHighest = "highest"
	GradingMethodAverage = "average"
	GradingMethodFirst   = "first"
	GradingMethodLast    = "last"
)

// Exam page types. A standard exam keeps the way back to the quiz and the
// course; a strict exam hides it and asks the browser to stay in fullscreen
// while an attempt runs. Previews are never locked in.
const (
	ExamModeStandard = "standard"
	ExamModeStrict   = "strict"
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

// Slot types of quiz_questions: a fixed slot names one bank question, a
// random slot draws one from a category for every attempt.
const (
	SlotFixed  = "fixed"
	SlotRandom = "random"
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
	CodeRandomPoolShortage        = "random_pool_shortage"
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
	CodeQuestionCategoryInUse     = "question_category_in_use"
	CodeRandomShortage            = "random_questions_insufficient"
	CodePreviewInProgress         = "preview_in_progress"
	CodeAttemptInProgress         = "attempt_in_progress"
	CodeActiveAttemptsPresent     = "active_attempts_present"
)

// MaxBulkDeleteAttempts bounds the number of attempts deleted in one batch.
const MaxBulkDeleteAttempts = 500

const (
	// Grace is how long after its deadline an attempt still accepts answers that
	// were already on their way. The sweeper closes attempts after it.
	Grace = 3 * time.Second

	DefaultPoints      = 1
	DefaultMaxScore    = 100
	DefaultMaxAttempts = 1
	// UnlimitedAttempts as max_attempts lets a student try again and again.
	UnlimitedAttempts = 0
	// MaxQuestionsPerPage bounds a repagination; 0 puts every slot on page 1.
	MaxQuestionsPerPage = 50
	// MaxSections bounds the sub-tests of a quiz.
	MaxSections = 50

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
	// Weight is set on every option of a weighted_mcq and on no other kind. It
	// gives the answer away, so it leaves only in an answer key.
	Weight *float64 `json:"weight,omitempty"`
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
	// LockOptionOrder keeps the authored option order of a weighted_mcq even
	// when the quiz shuffles options.
	LockOptionOrder *bool `json:"lock_option_order,omitempty"`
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

// DeleteQuestionsResult reports which questions of a batch were deleted and
// which a live quiz still needs, both in the order they were given.
type DeleteQuestionsResult struct {
	DeletedIDs []uuid.UUID
	Skipped    []SkippedQuestion
}

// SkippedQuestion is a question left in the bank. Reason is CodeQuestionInUse
// or CodeRandomPoolShortage.
type SkippedQuestion struct {
	QuestionID uuid.UUID
	Reason     string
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
	// Instructions is sanitized HTML (or legacy Markdown) shown to participants.
	Instructions     string
	TimeLimitSeconds *int32
	OpenAt           *time.Time
	CloseAt          *time.Time
	// MaxAttempts is UnlimitedAttempts (0) or a limit of 1 to 100.
	MaxAttempts   int32
	GradingMethod string
	// ExamMode is ExamModeStandard or ExamModeStrict.
	ExamMode         string
	ShuffleQuestions bool
	ShuffleOptions   bool
	// MixSections shows the sub-tests as one list during attempts, and lets
	// ShuffleQuestions move questions across them. Scoring ignores it.
	MixSections     bool
	ShowResultsMode string
	MaxScore        float64
	UpdatedAt       time.Time
}

// Quiz is an activity with its settings.
type Quiz struct {
	Activity Activity
	Settings Settings
}

// QuizQuestion is a slot of a quiz: a fixed question, or a random draw from
// a category, with its place, page and worth.
type QuizQuestion struct {
	SlotType string
	// QuestionID is uuid.Nil for a random slot.
	QuestionID uuid.UUID
	// CategoryID and IncludeSubcategories describe a random slot's pool.
	CategoryID           *uuid.UUID
	IncludeSubcategories bool
	Position             int32
	PageNumber           int32
	Points               float64
	// SectionID is the sub-test of the slot, nil outside of any.
	SectionID *uuid.UUID
}

// Section is a sub-test of a quiz: a named group of slots that is scored on
// its own.
type Section struct {
	ID       uuid.UUID
	QuizID   uuid.UUID
	Title    string
	Position int32
	// MaxScore rescales the points earned to it; nil keeps the points.
	MaxScore *float64
	// PassingScore is the least score that passes, nil for no threshold.
	PassingScore     *float64
	ShuffleQuestions bool
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// SectionDetail is a Section with what its slots add up to.
type SectionDetail struct {
	Section
	QuestionCount int
	TotalPoints   float64
}

// EffectiveMaxScore is the most the sub-test can score: its MaxScore, or the
// points of its slots.
func (d SectionDetail) EffectiveMaxScore() float64 {
	return valueOr(d.MaxScore, d.TotalPoints)
}

// NewSection is the input of CreateSection.
type NewSection struct {
	Title            string
	MaxScore         *float64
	PassingScore     *float64
	ShuffleQuestions bool
}

// SectionChanges is the input of UpdateSection; unset fields are left
// unchanged.
type SectionChanges struct {
	Title            *string
	MaxScore         Optional[float64]
	PassingScore     Optional[float64]
	ShuffleQuestions *bool
}

// pool is the key of the question pool a random slot draws from.
func (q QuizQuestion) pool() poolKey {
	key := poolKey{Subtree: q.IncludeSubcategories}
	if q.CategoryID != nil {
		key.CategoryID = *q.CategoryID
	}
	return key
}

// QuizQuestionDetail is a QuizQuestion as authors see it: the question of a
// fixed slot, the category of a random one and how many questions it can
// still draw from.
type QuizQuestionDetail struct {
	QuizQuestion
	Question *Question
	// Category is nil for a fixed slot, or once the category is gone.
	Category *QuestionCategory
	// AvailableCount is the size of a random slot's pool, the quiz's fixed
	// questions left out.
	AvailableCount int
}

// QuestionChoice is one entry of SetQuizQuestions.
type QuestionChoice struct {
	// SlotType defaults to SlotFixed.
	SlotType   string
	QuestionID uuid.UUID
	// CategoryID and IncludeSubcategories are for random slots only.
	CategoryID           *uuid.UUID
	IncludeSubcategories bool
	// Points defaults to the question's DefaultPoints, or DefaultPoints for a
	// random slot.
	Points *float64
	// PageNumber defaults to the page of the entry before, or 1.
	PageNumber *int32
	// SectionID puts the slot in a sub-test of the quiz.
	SectionID *uuid.UUID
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
	GradingMethod    *string
	ExamMode         *string
	ShuffleQuestions bool
	ShuffleOptions   bool
	MixSections      bool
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
	GradingMethod    *string
	ExamMode         *string
	ShuffleQuestions *bool
	ShuffleOptions   *bool
	MixSections      *bool
	ShowResultsMode  *string
	MaxScore         *float64
}

// QuizDetail is a quiz as one user sees it.
type QuizDetail struct {
	Quiz
	QuestionCount int
	TotalPoints   float64
	// Sections are the sub-tests in order, empty for a quiz without any.
	Sections []SectionDetail
	// MyAttempts are the caller's own, oldest first, previews left out.
	MyAttempts []Attempt
	// Questions is set for holders of quiz:manage only.
	Questions []QuizQuestionDetail
	// PreviewAttempt is the caller's latest preview, for holders of
	// quiz:manage.
	PreviewAttempt *Attempt
	// QuestionsLocked is set for holders of quiz:manage: whether a real
	// attempt fixed the question list.
	QuestionsLocked *bool
}

// Slot is one question of an attempt as it was fixed when the attempt started:
// its points and the order its options are shown in.
type Slot struct {
	QuestionID uuid.UUID `json:"question_id"`
	Points     float64   `json:"points"`
	Options    []string  `json:"options,omitempty"`
	// PageNumber is absent from attempts made before pages: they show page 1.
	PageNumber int32 `json:"page_number,omitempty"`
	// SectionID is one of the Sections of the attempt, nil outside of any.
	SectionID *uuid.UUID `json:"section_id,omitempty"`
}

// page is the page the slot is shown on.
func (s Slot) page() int32 {
	return max(s.PageNumber, 1)
}

// AttemptSection is a sub-test as it was fixed when an attempt started.
type AttemptSection struct {
	ID       uuid.UUID `json:"id"`
	Title    string    `json:"title"`
	Position int32     `json:"position"`
	// MaxScore is nil when the sub-test keeps the points of its questions.
	MaxScore     *float64 `json:"max_score"`
	PassingScore *float64 `json:"passing_score"`
}

// SectionScore is what a sub-test of a graded attempt earned. The questions
// outside every sub-test have one of their own, without SectionID and Title.
type SectionScore struct {
	SectionID    *uuid.UUID `json:"section_id"`
	Title        string     `json:"title"`
	RawPoints    float64    `json:"raw_points"`
	RawMaxPoints float64    `json:"raw_max_points"`
	// Score is on the scale of MaxScore.
	Score        float64  `json:"score"`
	MaxScore     float64  `json:"max_score"`
	PassingScore *float64 `json:"passing_score"`
	// Passed is nil without a PassingScore.
	Passed *bool `json:"passed"`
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
	// Sections are the sub-tests that Slots belong to, in order.
	Sections []AttemptSection
	// MixSections is the setting of the quiz when the attempt started.
	MixSections bool
	// SectionScores are set with Score when there are Sections, and add up to
	// it.
	SectionScores []SectionScore
	// Score is on the scale of MaxScore, once the attempt is graded.
	Score        *float64
	MaxScore     float64
	GradedAt     *time.Time
	SubmitReason string
	// IsPreview marks a teacher's preview: it never reaches the gradebook,
	// completion tracking, the attempt list or live proctoring.
	IsPreview bool
}

// GradedAttempt is the minimal projection of a non-preview graded attempt used
// to compute a participant's aggregate quiz grade under grading_method.
type GradedAttempt struct {
	ID       uuid.UUID
	UserID   uuid.UUID
	Number   int32
	Score    float64
	MaxScore float64
	GradedAt time.Time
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
	// PageNumber is the page the question is shown on, from 1.
	PageNumber int32
	// SectionID and SectionTitle name the question's sub-test, if any.
	SectionID    *uuid.UUID
	SectionTitle string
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
	// ExamMode is the quiz's exam page type as it is now, so that the exam
	// page knows it without loading the quiz.
	ExamMode  string
	Questions []AttemptQuestion
	// Responses carry no grades unless ResultsVisible.
	Responses []Response
}

// hidesSections reports whether the reader may not know yet which sub-test a
// question is of: the attempt mixes them, and its results are not visible.
func (v AttemptView) hidesSections() bool {
	return v.Attempt.MixSections && !v.ResultsVisible
}

// AttemptSummary is an attempt in a listing.
type AttemptSummary struct {
	Attempt Attempt
	User    *Participant
}

// AttemptStats sums up the real attempts of a quiz. The scores are on the
// scale of the quiz's max_score and are 0 while GradedAttempts is 0.
type AttemptStats struct {
	FinishedParticipants int
	FinishedAttempts     int
	InProgressAttempts   int
	GradingAttempts      int
	GradedAttempts       int
	AverageScore         float64
	HighestScore         float64
	LowestScore          float64
	MaxScore             float64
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

// AttemptDeleteTarget is a locked real attempt slated for deletion.
type AttemptDeleteTarget struct {
	ID        uuid.UUID
	QuizID    uuid.UUID
	UserID    uuid.UUID
	Number    int32
	Status    string
	IsPreview bool
}

// DeleteAttemptsResult reports the outcome of single or bulk attempt deletion.
type DeleteAttemptsResult struct {
	DeletedCount          int
	DeletedIDs            []uuid.UUID
	AffectedUserIDs       []uuid.UUID
	TerminatedActiveCount int
}
