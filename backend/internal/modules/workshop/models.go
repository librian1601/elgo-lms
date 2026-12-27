// Package workshop implements the multi-phase peer-assessment Workshop activity
// (Setup -> Submission -> Peer Assessment -> Grading -> Closed) with rubric
// criteria, balanced/manual peer allocation, optional anonymity, file
// attachments bounded by course max_upload_bytes, formula-safe CSV grade
// export, and dual post-commit gradebook events (submission & assessment).
package workshop

import (
	"io"
	"time"

	"github.com/google/uuid"
)

// KindWorkshop is the activities.kind value owned by this module.
const KindWorkshop = "workshop"

// Workshop lifecycle phases in progression order.
const (
	PhaseSetup      = "setup"
	PhaseSubmission = "submission"
	PhaseAssessment = "assessment"
	PhaseGrading    = "grading"
	PhaseClosed     = "closed"
)

// Assessment statuses.
const (
	StatusAssessmentPending   = "pending"
	StatusAssessmentSubmitted = "submitted"
)

// Domain conflict codes returned with HTTP 409.
const (
	CodeCriteriaRequired        = "workshop_criteria_required"
	CodeCriterionLocked         = "workshop_criterion_locked"
	CodePhaseClosed             = "workshop_phase_closed"
	CodeSubmissionNotOpen       = "workshop_submission_not_open"
	CodeSubmissionClosed        = "workshop_submission_closed"
	CodeAssessmentNotOpen       = "workshop_assessment_not_open"
	CodeAssessmentClosed        = "workshop_assessment_closed"
	CodeSelfReview              = "workshop_self_review"
	CodeAllocationExists        = "workshop_allocation_exists"
	CodeAssessmentSubmitted     = "workshop_assessment_submitted"
	CodeInsufficientSubmissions = "workshop_insufficient_submissions"
)

// Bounds & defaults.
const (
	DefaultSubmissionMaxScore = 80.0
	DefaultAssessmentMaxScore = 20.0
	DefaultPeersPerSubmission = 2
	MinPeersPerSubmission     = 1
	MaxPeersPerSubmission     = 20
	MaxScoreLimit             = 9999.99
	MaxWeightLimit            = 999.99
	MaxCriteriaCount          = 50
	MaxTitleLen               = 200
	MaxDescriptionLen         = 4000
	MaxInstructionsLen        = 50000
	MaxSubmissionHTMLLen      = 200000
	MaxFeedbackLen            = 20000
	MaxCommentLen             = 4000
	MaxFileSizeLimit          = 25 << 20
	DownloadTTL               = 5 * time.Minute
	cleanupTimeout            = 10 * time.Second
)

// Activity is the base activity row mirrored from modules/activity.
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

// ActivityChanges is a partial update to base activity fields.
type ActivityChanges struct {
	Title     *string
	Summary   *string
	IsVisible *bool
}

// Person is a resolved user summary from modules/iam.
type Person struct {
	ID        uuid.UUID
	FullName  string
	Email     string
	AvatarURL string
}

// Settings holds the configuration and current phase of a workshop.
type Settings struct {
	ActivityID                 uuid.UUID
	Phase                      string
	SubmissionMaxScore         float64
	AssessmentMaxScore         float64
	PeersPerSubmission         int32
	AllowLateSubmissions       bool
	AnonymousPeerReview        bool
	SubmissionStartAt          *time.Time
	SubmissionEndAt            *time.Time
	AssessmentStartAt          *time.Time
	AssessmentEndAt            *time.Time
	InstructionsHTML           string
	AssessmentInstructionsHTML string
	CreatedAt                  time.Time
	UpdatedAt                  time.Time
}

// Criterion is one rubric dimension scored during peer assessment.
type Criterion struct {
	ID          uuid.UUID
	ActivityID  uuid.UUID
	Position    int32
	Title       string
	Description string
	MaxPoints   float64
	Weight      float64
	Locked      bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Attachment is the signed download metadata of a submission file.
type Attachment struct {
	FileName          string
	FileSize          int64
	MimeType          string
	DownloadURL       string
	DownloadExpiresAt time.Time
}

// Submission is one participant's workshop work.
type Submission struct {
	ID              uuid.UUID
	ActivityID      uuid.UUID
	AuthorID        uuid.UUID
	Title           string
	ContentHTML     string
	AttachmentKey   *string
	AttachmentName  *string
	AttachmentSize  *int64
	AttachmentMime  *string
	SubmittedAt     time.Time
	UpdatedAt       time.Time
	OverrideGrade   *float64
	TeacherFeedback *string
	ComputedGrade   *float64
	GradedAt        *time.Time
}

// EffectiveGrade returns OverrideGrade when set, otherwise ComputedGrade.
func (s Submission) EffectiveGrade() *float64 {
	if s.OverrideGrade != nil {
		v := *s.OverrideGrade
		return &v
	}
	if s.ComputedGrade != nil {
		v := *s.ComputedGrade
		return &v
	}
	return nil
}

// SubmissionView enriches a Submission with optional author, signed attachment,
// and review counts. Author is nil when hidden by anonymous peer review.
type SubmissionView struct {
	Submission
	Author               *Person
	Attachment           *Attachment
	ReviewsReceivedCount int
	ReviewsAssignedCount int
}

// Assessment is one peer-review assignment from a reviewer to a submission.
type Assessment struct {
	ID                   uuid.UUID
	ActivityID           uuid.UUID
	SubmissionID         uuid.UUID
	ReviewerID           uuid.UUID
	Status               string
	OverallFeedback      string
	TotalScore           *float64
	GradingGrade         *float64
	OverrideGradingGrade *float64
	SubmittedAt          *time.Time
	GradedAt             *time.Time
	CreatedAt            time.Time
	UpdatedAt            time.Time
}

// AssessmentScore is one criterion score within an assessment.
type AssessmentScore struct {
	ID           uuid.UUID
	AssessmentID uuid.UUID
	CriterionID  uuid.UUID
	Points       float64
	Comment      string
}

// AssessmentSummary summarizes one assessment for lists and feedback panels.
// Author and Reviewer are omitted when hidden by anonymous peer review.
type AssessmentSummary struct {
	Assessment
	SubmissionTitle string
	Author          *Person
	Reviewer        *Person
	Scores          []AssessmentScore
}

// PeerSubmission is the target work shown to a reviewer. Author is nil when
// anonymous peer review is active and the viewer is not an instructor.
type PeerSubmission struct {
	ID          uuid.UUID
	Title       string
	ContentHTML string
	Attachment  *Attachment
	Author      *Person
	SubmittedAt time.Time
}

// AssessmentDetail is the full form view of one peer assessment.
type AssessmentDetail struct {
	Assessment
	Phase               string
	AnonymousPeerReview bool
	CanEdit             bool
	SubmissionMaxScore  float64
	Reviewer            *Person
	Submission          PeerSubmission
	Criteria            []Criterion
	Scores              []AssessmentScore
}

// SubmissionDetail combines a submission with its rubric and assessments.
type SubmissionDetail struct {
	Submission  SubmissionView
	Criteria    []Criterion
	Assessments []AssessmentSummary
}

// Stats summarizes counts for one workshop.
type Stats struct {
	CriteriaCount             int
	SubmissionsCount          int
	AllocationsCount          int
	AssessmentsSubmittedCount int
	GradedSubmissionsCount    int
}

// Detail is the full workshop response for GET/POST/PATCH/PUT phase.
type Detail struct {
	Activity            Activity
	Settings            Settings
	Criteria            []Criterion
	Stats               Stats
	MySubmission        *SubmissionView
	MyAssessments       []AssessmentSummary
	ReceivedAssessments []AssessmentSummary
	MyAssessmentGrade   *float64
	CanManage           bool
	CanSubmit           bool
	CanAssess           bool
	MaxUploadBytes      int64
}

// AllocationView is one teacher-visible (submission, reviewer) pair.
type AllocationView struct {
	ID              uuid.UUID
	SubmissionID    uuid.UUID
	SubmissionTitle string
	Author          Person
	Reviewer        Person
	Status          string
	TotalScore      *float64
	SubmittedAt     *time.Time
	CreatedAt       time.Time
}

// AllocationOverview is returned by ListAllocations.
type AllocationOverview struct {
	Allocations []AllocationView
	Submissions []SubmissionView
	Reviewers   []Person
}

// AutoAllocateResult is returned by AutoAllocate.
type AutoAllocateResult struct {
	CreatedCount     int
	TotalAllocations int
	Allocations      []AllocationView
}

// GradeRow is one participant row in the grading table and CSV export.
type GradeRow struct {
	User                     Person
	SubmissionID             *uuid.UUID
	SubmissionTitle          string
	SubmittedAt              *time.Time
	ReviewsReceivedCount     int
	ComputedSubmissionGrade  *float64
	OverrideSubmissionGrade  *float64
	EffectiveSubmissionGrade *float64
	TeacherFeedback          string
	AllocationsTotal         int
	AllocationsCompleted     int
	ComputedAssessmentGrade  *float64
	OverrideAssessmentGrade  *float64
	EffectiveAssessmentGrade *float64
}

// GradeReport is the workshop grading summary for teachers.
type GradeReport struct {
	SubmissionMaxScore float64
	AssessmentMaxScore float64
	CalculatedAt       *time.Time
	Rows               []GradeRow
}

// OptionalTime represents an omitted, null, or set timestamp in PATCH requests.
type OptionalTime struct {
	Set   bool
	Value *time.Time
}

// OptionalFloat represents an omitted, null, or set float64 in PATCH requests.
type OptionalFloat struct {
	Set   bool
	Value *float64
}

// OptionalString represents an omitted, null, or set string in PATCH requests.
type OptionalString struct {
	Set   bool
	Value *string
}

// NewWorkshop is the input for CreateWorkshop.
type NewWorkshop struct {
	Title                      string
	Summary                    string
	IsVisible                  bool
	SubmissionMaxScore         *float64
	AssessmentMaxScore         *float64
	PeersPerSubmission         *int32
	AllowLateSubmissions       *bool
	AnonymousPeerReview        *bool
	SubmissionStartAt          *time.Time
	SubmissionEndAt            *time.Time
	AssessmentStartAt          *time.Time
	AssessmentEndAt            *time.Time
	InstructionsHTML           string
	AssessmentInstructionsHTML string
}

// WorkshopChanges is the partial update input for UpdateWorkshop.
type WorkshopChanges struct {
	Activity                   ActivityChanges
	SubmissionMaxScore         *float64
	AssessmentMaxScore         *float64
	PeersPerSubmission         *int32
	AllowLateSubmissions       *bool
	AnonymousPeerReview        *bool
	SubmissionStartAt          OptionalTime
	SubmissionEndAt            OptionalTime
	AssessmentStartAt          OptionalTime
	AssessmentEndAt            OptionalTime
	InstructionsHTML           *string
	AssessmentInstructionsHTML *string
}

// CriterionInput is the create/update input for a rubric criterion.
type CriterionInput struct {
	Title       string
	Description string
	MaxPoints   float64
	Weight      *float64
}

// Upload is an optional uploaded submission attachment.
type Upload struct {
	FileName    string
	ContentType string
	Size        int64
	Content     io.Reader
}

// SubmissionInput is the input for UpsertSubmission.
type SubmissionInput struct {
	Title            string
	ContentHTML      string
	RemoveAttachment bool
	File             *Upload
}

// ScoreInput is one rubric criterion score supplied by a reviewer.
type ScoreInput struct {
	CriterionID uuid.UUID
	Points      float64
	Comment     string
}

// SubmitAssessmentInput is the input for SubmitAssessment.
type SubmitAssessmentInput struct {
	OverallFeedback string
	Scores          []ScoreInput
}

// SubmissionGradeOverride is the teacher override input for a submission.
type SubmissionGradeOverride struct {
	OverrideGrade   OptionalFloat
	TeacherFeedback OptionalString
}

// StoredFile is a workshop submission attachment reported to modules/trash.
type StoredFile struct {
	ActivityID uuid.UUID
	AuthorID   uuid.UUID
	Key        string
	Size       int64
}

// Export is a rendered CSV grade export.
type Export struct {
	Filename string
	Content  []byte
}
