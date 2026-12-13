// Package choice owns poll/choice activities (activity_choices, choice_options,
// and choice_responses). Activity rows belong to the activity module,
// enrolments to course, and user identities to iam.
package choice

import (
	"time"

	"github.com/google/uuid"
)

// KindChoice matches activity.KindChoice.
const KindChoice = "choice"

// Result visibility policies persisted in activity_choices.show_results.
const (
	ShowResultsNever       = "never"
	ShowResultsAfterAnswer = "after_answer"
	ShowResultsAfterClose  = "after_close"
	ShowResultsAlways      = "always"
)

const (
	minOptions = 2
	maxOptions = 50
	maxLabel   = 200
	maxQuota   = 100000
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

// Settings holds the activity_choices row.
type Settings struct {
	ActivityID    uuid.UUID
	AllowUpdate   bool
	AllowMultiple bool
	ShowResults   string
	ShowNames     bool
	OpenAt        *time.Time
	CloseAt       *time.Time
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// Option holds one choice_options row.
type Option struct {
	ID         uuid.UUID
	ActivityID uuid.UUID
	Label      string
	MaxAnswers *int32
	Position   int32
	CreatedAt  time.Time
}

// Response holds one choice_responses row.
type Response struct {
	ID         uuid.UUID
	ActivityID uuid.UUID
	OptionID   uuid.UUID
	UserID     uuid.UUID
	CreatedAt  time.Time
}

// Person is a resolved user summary from iam (with email_visibility applied).
type Person struct {
	ID        uuid.UUID
	FullName  string
	Email     string
	AvatarURL string
}

// RespondentView is a visible voter under an option.
type RespondentView struct {
	UserID      uuid.UUID
	FullName    string
	Email       string
	AvatarURL   string
	RespondedAt time.Time
}

// OptionView enriches Option with quota state and optionally counts/voters.
type OptionView struct {
	Option
	IsFull         bool
	RemainingSlots *int
	ResponseCount  *int
	Respondents    []RespondentView
}

// Choice is the full read model returned by the API.
type Choice struct {
	Activity       Activity
	Settings       Settings
	Options        []OptionView
	MyOptionIDs    []uuid.UUID
	TotalResponses *int
	ResultsVisible bool
	IsOpen         bool
	CanRespond     bool
	CanManage      bool
}

// OptionInput creates one option when creating a choice.
type OptionInput struct {
	Label      string
	MaxAnswers *int32
}

// OptionUpsert updates an existing option (when ID != nil) or creates a new one.
type OptionUpsert struct {
	ID         *uuid.UUID
	Label      string
	MaxAnswers *int32
}

// NewChoice is the input to CreateChoice.
type NewChoice struct {
	Title         string
	Summary       string
	IsVisible     bool
	AllowUpdate   bool
	AllowMultiple bool
	ShowResults   string
	ShowNames     bool
	OpenAt        *time.Time
	CloseAt       *time.Time
	Options       []OptionInput
}

// OptionalTime distinguishes omitted vs null vs value in PATCH bodies.
type OptionalTime struct {
	Set   bool
	Value *time.Time
}

// ChoiceChanges is the input to UpdateChoice.
type ChoiceChanges struct {
	ActivityChanges
	AllowUpdate   *bool
	AllowMultiple *bool
	ShowResults   *string
	ShowNames     *bool
	OpenAt        OptionalTime
	CloseAt       OptionalTime
	Options       []OptionUpsert
}

// CSVExport is a rendered UTF-8 BOM CSV file ready to stream.
type CSVExport struct {
	Filename string
	Content  []byte
}
