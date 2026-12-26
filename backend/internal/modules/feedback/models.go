// Package feedback owns survey activities: feedback_settings,
// feedback_questions, feedback_submissions, feedback_respondents and
// feedback_answers. Activity rows belong to the activity module, enrolments to
// course, and user identities to iam.
//
// An anonymous survey keeps its promise in two places. The store never holds who
// sent an anonymous submission: that a participant has responded is a separate
// row without a time or a link to the submission. And every reading of the
// responses goes through present, which drops the identity whatever is stored.
package feedback

import (
	"time"

	"github.com/google/uuid"
)

// KindFeedback matches activity.KindFeedback.
const KindFeedback = "feedback"

// Question kinds persisted in feedback_questions.kind.
const (
	QuestionSingleChoice = "single_choice"
	QuestionMultiChoice  = "multi_choice"
	QuestionRating       = "rating"
	QuestionShortText    = "short_text"
	QuestionLongText     = "long_text"
	// QuestionLabel shows text between the questions and asks nothing.
	QuestionLabel = "label"
)

const (
	maxQuestions     = 100
	maxPrompt        = 2000
	minOptions       = 2
	maxOptions       = 50
	maxOptionLabel   = 200
	minRatingMax     = 2
	maxRatingMax     = 10
	defaultRatingMax = 5
	maxShortText     = 500
	maxLongText      = 10000
	// maxSummaryTexts is how many answers of a text question the summary lists.
	// The responses and the CSV have them all.
	maxSummaryTexts = 200
)

// Page sizes of the list of responses.
const (
	DefaultPageSize = 20
	MaxPageSize     = 100
)

// Conflict and denial codes shown to clients.
const (
	CodeNotOpen           = "feedback_not_open"
	CodeClosed            = "feedback_closed"
	CodeNoQuestions       = "feedback_no_questions"
	CodeAlreadySubmitted  = "feedback_already_submitted"
	CodeAnonymityLocked   = "feedback_anonymity_locked"
	CodeAnonymityChanged  = "feedback_anonymity_changed"
	CodeQuestionAnswered  = "feedback_question_has_answers"
	CodeTooManyQuestions  = "feedback_too_many_questions"
	CodeSummaryNotVisible = "feedback_summary_hidden"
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

// Settings holds the feedback_settings row.
type Settings struct {
	ActivityID uuid.UUID
	Anonymous  bool
	// AllowMultiple lets a participant respond more than once.
	AllowMultiple bool
	// ShowSummary lets participants see the summary once they have responded or
	// the survey is closed.
	ShowSummary bool
	OpenAt      *time.Time
	CloseAt     *time.Time
}

// Option is one answer a choice question offers.
type Option struct {
	ID    uuid.UUID `json:"id"`
	Label string    `json:"label"`
}

// Question holds one feedback_questions row.
type Question struct {
	ID         uuid.UUID
	ActivityID uuid.UUID
	Position   int32
	Kind       string
	Prompt     string
	Required   bool
	// Options is set for the choice kinds, RatingMax for QuestionRating.
	Options   []Option
	RatingMax int
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Answer is what a submission says to one question. Exactly one of OptionIDs,
// Rating and Text is set, by the kind of the question.
type Answer struct {
	QuestionID uuid.UUID
	OptionIDs  []uuid.UUID
	Rating     *int
	Text       *string
}

// Submission holds one feedback_submissions row and its answers. UserID is nil
// for an anonymous submission.
type Submission struct {
	ID          uuid.UUID
	ActivityID  uuid.UUID
	UserID      *uuid.UUID
	SubmittedAt time.Time
	Answers     []Answer
}

// Person is a resolved user summary from iam (with email_visibility applied).
type Person struct {
	ID        uuid.UUID
	FullName  string
	Email     string
	AvatarURL string
}

// Feedback is the full read model of a survey for one reader.
type Feedback struct {
	Activity       Activity
	Settings       Settings
	Questions      []Question
	IsOpen         bool
	HasResponded   bool
	CanRespond     bool
	CanViewSummary bool
	CanManage      bool
	// ResponseCount is only set for managers.
	ResponseCount *int
}

// SubmissionView is a response as managers see it. Respondent and SubmittedAt
// are nil in an anonymous survey.
type SubmissionView struct {
	ID          uuid.UUID
	Respondent  *Person
	SubmittedAt *time.Time
	Answers     []Answer
}

// Page selects a part of a listing.
type Page struct {
	Limit  int
	Offset int
}

// SubmissionPage is one page of the responses.
type SubmissionPage struct {
	Items     []SubmissionView
	Total     int
	Page      Page
	Anonymous bool
}

// OptionCount is how many responses picked an option.
type OptionCount struct {
	Option
	Count int
}

// QuestionSummary aggregates the answers to one question. Options, Ratings and
// Texts are set by its kind.
type QuestionSummary struct {
	Question    Question
	AnswerCount int
	Options     []OptionCount
	// Ratings counts the scores 1, 2, 3 and so on.
	Ratings       []int
	AverageRating *float64
	Texts         []string
}

// Summary aggregates the responses to a survey, without any identity.
type Summary struct {
	Anonymous     bool
	ResponseCount int
	Questions     []QuestionSummary
}

// Tally is what the store counts for a Summary.
type Tally struct {
	Responses int
	// Answers counts the answers by question.
	Answers map[uuid.UUID]int
	// Options counts the picks by option; option ids are unique across questions.
	Options map[uuid.UUID]int
	// Ratings counts the scores by question.
	Ratings map[uuid.UUID]map[int]int
	// Texts lists the latest text answers by question.
	Texts map[uuid.UUID][]string
}

// NewFeedback is the input to CreateFeedback.
type NewFeedback struct {
	Title         string
	Summary       string
	IsVisible     bool
	Anonymous     bool
	AllowMultiple bool
	ShowSummary   bool
	OpenAt        *time.Time
	CloseAt       *time.Time
}

// OptionalTime distinguishes omitted vs null vs value in PATCH bodies.
type OptionalTime struct {
	Set   bool
	Value *time.Time
}

// Changes is the input to UpdateFeedback.
type Changes struct {
	ActivityChanges
	Anonymous     *bool
	AllowMultiple *bool
	ShowSummary   *bool
	OpenAt        OptionalTime
	CloseAt       OptionalTime
}

// OptionInput is an option the question has already when ID is set, or a new one.
type OptionInput struct {
	ID    *uuid.UUID
	Label string
}

// QuestionInput is the whole content of a question.
type QuestionInput struct {
	Kind     string
	Prompt   string
	Required bool
	Options  []OptionInput
	// RatingMax is nil when the caller leaves the scale to the default.
	RatingMax *int
}

// Response is the input to Submit.
type Response struct {
	// Anonymous is what the form told the participant about the survey.
	Anonymous bool
	Answers   []Answer
}

// CSVExport is a rendered UTF-8 BOM CSV file ready to stream.
type CSVExport struct {
	Filename string
	Content  []byte
}
