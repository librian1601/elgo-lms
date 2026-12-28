// Package coursetransfer orchestrates course cloning and portable .elgo backup
// export/restore across domain modules through Go ports, with zero cross-module
// SQL and zero learner data copied or exported.
package coursetransfer

import (
	"encoding/json"
	"io"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
	"github.com/librian1601/elgo-lms/backend/internal/modules/quiz"
)

// Archive format identity and hard §4.0 security bounds.
const (
	BackupFormat        = "elgo-course-backup"
	BackupSchemaVersion = 1
	BackupFileExt       = ".elgo"

	// MaxBackupBytes is the largest compressed .elgo archive accepted (100 MiB).
	MaxBackupBytes int64 = 100 << 20
	// MaxBackupEntries bounds total ZIP entries inside one .elgo archive.
	MaxBackupEntries = 2000
	// MaxBackupEntryBytes bounds the uncompressed size of any single entry (50 MiB).
	MaxBackupEntryBytes int64 = 50 << 20
	// MaxBackupTotalBytes bounds total uncompressed bytes across the entire archive (250 MiB).
	MaxBackupTotalBytes int64 = 250 << 20
	// MaxBackupJSONBytes bounds each JSON descriptor file (10 MiB).
	MaxBackupJSONBytes int64 = 10 << 20
	// MaxBackupCompressionRatio bounds uncompressed/compressed expansion above ratioFloor.
	MaxBackupCompressionRatio int64 = 100
	// ratioFloor exempts tiny JSON/HTML files under 1 MiB from ratio rejection.
	ratioFloor int64 = 1 << 20

	// MediaPlaceholderPrefix replaces /api/v1/course-media/<uuid>.<ext> inside
	// portable .elgo JSON so no source-server UUID leaks into exported archives.
	MediaPlaceholderPrefix = "elgo-media://"

	cleanupTimeout = 30 * time.Second
)

// Validation and security error codes returned on .elgo restore failures.
const (
	CodeBackupInvalidArchive    = "backup_invalid_archive"
	CodeBackupTooLarge          = "backup_too_large"
	CodeBackupTooManyFiles      = "backup_too_many_files"
	CodeBackupUnsafePath        = "backup_unsafe_path"
	CodeBackupUnsafeEntry       = "backup_unsafe_entry"
	CodeBackupExpandsTooMuch    = "backup_expands_too_much"
	CodeBackupInvalidManifest   = "backup_invalid_manifest"
	CodeBackupUnsupportedSchema = "backup_unsupported_schema"
	CodeBackupInvalidSchema     = "backup_invalid_schema"
	CodeBackupMissingAsset      = "backup_missing_asset"
	CodeBackupInvalidMedia      = "backup_invalid_media"
)

// CloneInput describes a POST /api/v1/courses/{id}/clone request.
type CloneInput struct {
	Title      string
	ShortName  string
	Code       *string
	CategoryID *uuid.UUID
	Status     *string
	Visibility *string
	Visible    *bool
}

// RestoreInput describes a POST /api/v1/courses/restore request.
type RestoreInput struct {
	Archive    io.ReaderAt
	Size       int64
	Filename   string
	CategoryID *uuid.UUID
	Title      *string
	ShortName  *string
	Code       *string
	Status     *string
	Visibility *string
	Visible    *bool
}

// TransferResult is returned by Clone and RestoreBackup.
type TransferResult struct {
	Course   course.Course
	Sections []course.Section
}

// BackupStream streams a generated .elgo archive to HTTP callers. Calling Close
// deletes the temporary archive file on disk.
type BackupStream struct {
	Body     io.ReadCloser
	Size     int64
	Filename string
}

// ---- Portable .elgo JSON Schema (schema_version: 1) ----

// Manifest is stored at manifest.json inside a .elgo archive.
type Manifest struct {
	Format          string         `json:"format"`
	SchemaVersion   int            `json:"schema_version"`
	ExportedAt      time.Time      `json:"exported_at"`
	AppVersion      string         `json:"app_version"`
	CourseShortName string         `json:"course_short_name"`
	Counts          ManifestCounts `json:"counts"`
}

// ManifestCounts summarizes exported non-personal objects.
type ManifestCounts struct {
	Sections           int `json:"sections"`
	Activities         int `json:"activities"`
	QuestionCategories int `json:"question_categories"`
	Questions          int `json:"questions"`
	MediaFiles         int `json:"media_files"`
}

// CourseArchiveFile is stored at course.json inside a .elgo archive.
type CourseArchiveFile struct {
	OriginalCategoryID *uuid.UUID           `json:"original_category_id,omitempty"`
	Code               string               `json:"code"`
	Title              string               `json:"title"`
	ShortName          string               `json:"short_name"`
	Summary            string               `json:"summary"`
	Visibility         string               `json:"visibility"`
	Visible            bool                 `json:"visible"`
	StartDate          *time.Time           `json:"start_date,omitempty"`
	EndDate            *time.Time           `json:"end_date,omitempty"`
	CoverImageAsset    string               `json:"cover_image_asset,omitempty"`
	CourseFormat       string               `json:"course_format"`
	HiddenSections     string               `json:"hidden_sections"`
	CourseLayout       string               `json:"course_layout"`
	ForceLanguage      string               `json:"force_language"`
	AnnouncementsCount int32                `json:"announcements_count"`
	ShowGrades         bool                 `json:"show_grades"`
	ShowActivityDates  bool                 `json:"show_activity_dates"`
	MaxUploadBytes     int64                `json:"max_upload_bytes"`
	CompletionEnabled  bool                 `json:"completion_enabled"`
	ShowCompConditions bool                 `json:"show_completion_conditions"`
	GroupMode          string               `json:"group_mode"`
	ForceGroupMode     bool                 `json:"force_group_mode"`
	SelfEnrolEnabled   bool                 `json:"self_enrol_enabled"`
	MaxStudents        *int32               `json:"max_students,omitempty"`
	Tags               []string             `json:"tags"`
	Sections           []SectionRecord      `json:"sections"`
	Media              []MediaRecord        `json:"media"`
	CompletionRules    []CompletionRuleRec  `json:"completion_rules"`
	Prerequisites      []PrerequisiteRecord `json:"prerequisites"`
}

// SectionRecord is a portable section entry in course.json.
type SectionRecord struct {
	Key       string `json:"key"`
	Title     string `json:"title"`
	Summary   string `json:"summary"`
	Position  int32  `json:"position"`
	IsVisible bool   `json:"is_visible"`
}

// MediaRecord maps a portable media key (med_0001) to an archive asset path.
type MediaRecord struct {
	Key         string `json:"key"`
	AssetPath   string `json:"asset_path"`
	ContentType string `json:"content_type"`
}

// CompletionRuleRec stores an activity's completion rule using its portable key.
type CompletionRuleRec struct {
	ActivityKey     string   `json:"activity_key"`
	Mode            string   `json:"mode"`
	RequireView     bool     `json:"require_view"`
	RequireSubmit   bool     `json:"require_submit"`
	RequireGrade    bool     `json:"require_grade"`
	MinGradePercent *float64 `json:"min_grade_percent,omitempty"`
}

// PrerequisiteRecord stores a directed activity prerequisite using portable keys.
type PrerequisiteRecord struct {
	ActivityKey     string `json:"activity_key"`
	PrerequisiteKey string `json:"prerequisite_key"`
}

// QuestionBankFile is stored at question_bank.json inside a .elgo archive.
type QuestionBankFile struct {
	Categories []QuestionCategoryRecord `json:"categories"`
	Questions  []QuestionRecord         `json:"questions"`
}

// QuestionCategoryRecord is a portable question bank category node.
type QuestionCategoryRecord struct {
	Key         string `json:"key"`
	ParentKey   string `json:"parent_key,omitempty"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Position    int32  `json:"position"`
	IsDefault   bool   `json:"is_default"`
}

// QuestionRecord is a portable question bank item.
type QuestionRecord struct {
	Key           string       `json:"key"`
	CategoryKey   string       `json:"category_key,omitempty"`
	Kind          string       `json:"kind"`
	Prompt        string       `json:"prompt"`
	Payload       quiz.Payload `json:"payload"`
	DefaultPoints float64      `json:"default_points"`
	Tags          []string     `json:"tags"`
}

// ActivitiesFile is stored at activities.json inside a .elgo archive.
type ActivitiesFile struct {
	Activities []ActivityRecord `json:"activities"`
}

// ActivityRecord holds one activity's portable base metadata plus its
// kind-specific configuration payload.
type ActivityRecord struct {
	Key         string             `json:"key"`
	SectionKey  string             `json:"section_key"`
	Kind        string             `json:"kind"`
	Title       string             `json:"title"`
	Summary     string             `json:"summary"`
	Position    int32              `json:"position"`
	IsVisible   bool               `json:"is_visible"`
	Resource    *ResourceRecord    `json:"resource,omitempty"`
	Page        *PageRecord        `json:"page,omitempty"`
	TextMedia   *TextMediaRecord   `json:"text_media,omitempty"`
	Folder      *FolderRecord      `json:"folder,omitempty"`
	Book        *BookRecord        `json:"book,omitempty"`
	Assignment  *AssignmentRecord  `json:"assignment,omitempty"`
	Quiz        *QuizRecord        `json:"quiz,omitempty"`
	Forum       *ForumRecord       `json:"forum,omitempty"`
	Choice      *ChoiceRecord      `json:"choice,omitempty"`
	Feedback    *FeedbackRecord    `json:"feedback,omitempty"`
	Glossary    *GlossaryRecord    `json:"glossary,omitempty"`
	StickyNotes *StickyNotesRecord `json:"sticky_notes,omitempty"`
	Wiki        *WikiRecord        `json:"wiki,omitempty"`
	Lesson      *LessonRecord      `json:"lesson,omitempty"`
	Workshop    *WorkshopRecord    `json:"workshop,omitempty"`
	Database    *DatabaseRecord    `json:"database,omitempty"`
	Imscp       *ImscpRecord       `json:"imscp,omitempty"`
	Scorm       *ScormRecord       `json:"scorm,omitempty"`
	H5p         *H5pRecord         `json:"h5p,omitempty"`
}

type ResourceRecord struct {
	Type        string  `json:"type"`
	ExternalURL *string `json:"external_url,omitempty"`
	AssetPath   string  `json:"asset_path,omitempty"`
	FileName    string  `json:"file_name,omitempty"`
	MimeType    string  `json:"mime_type,omitempty"`
	FileSize    int64   `json:"file_size,omitempty"`
}

type PageRecord struct {
	Format string `json:"format"`
	Body   string `json:"body"`
}

type TextMediaRecord struct {
	ContentHTML string `json:"content_html"`
}

type FolderRecord struct {
	Files []FolderFileRecord `json:"files"`
}

type FolderFileRecord struct {
	AssetPath        string `json:"asset_path"`
	OriginalFilename string `json:"original_filename"`
	ContentType      string `json:"content_type"`
	SizeBytes        int64  `json:"size_bytes"`
}

type BookRecord struct {
	Chapters []BookChapterRecord `json:"chapters"`
}

type BookChapterRecord struct {
	Title        string `json:"title"`
	ContentHTML  string `json:"content_html"`
	IsSubchapter bool   `json:"is_subchapter"`
	Hidden       bool   `json:"hidden"`
}

type AssignmentRecord struct {
	Instructions     string     `json:"instructions"`
	SubmissionType   string     `json:"submission_type"`
	MaxScore         float64    `json:"max_score"`
	DueAt            *time.Time `json:"due_at,omitempty"`
	AllowLate        bool       `json:"allow_late"`
	LateCutoffAt     *time.Time `json:"late_cutoff_at,omitempty"`
	MaxFileSizeBytes int64      `json:"max_file_size_bytes"`
}

type QuizRecord struct {
	Instructions     string              `json:"instructions"`
	TimeLimitSeconds *int32              `json:"time_limit_seconds,omitempty"`
	OpenAt           *time.Time          `json:"open_at,omitempty"`
	CloseAt          *time.Time          `json:"close_at,omitempty"`
	MaxAttempts      int32               `json:"max_attempts"`
	GradingMethod    string              `json:"grading_method"`
	ExamMode         string              `json:"exam_mode"`
	ShuffleQuestions bool                `json:"shuffle_questions"`
	ShuffleOptions   bool                `json:"shuffle_options"`
	MixSections      bool                `json:"mix_sections"`
	ShowResultsMode  string              `json:"show_results_mode"`
	MaxScore         float64             `json:"max_score"`
	Sections         []QuizSectionRecord `json:"sections"`
	Slots            []QuizSlotRecord    `json:"slots"`
}

type QuizSectionRecord struct {
	Key              string   `json:"key"`
	Title            string   `json:"title"`
	Position         int32    `json:"position"`
	MaxScore         *float64 `json:"max_score,omitempty"`
	PassingScore     *float64 `json:"passing_score,omitempty"`
	ShuffleQuestions bool     `json:"shuffle_questions"`
}

type QuizSlotRecord struct {
	SlotType             string  `json:"slot_type"`
	QuestionKey          string  `json:"question_key,omitempty"`
	CategoryKey          string  `json:"category_key,omitempty"`
	IncludeSubcategories bool    `json:"include_subcategories"`
	SectionKey           string  `json:"section_key,omitempty"`
	Position             int32   `json:"position"`
	PageNumber           int32   `json:"page_number"`
	Points               float64 `json:"points"`
}

type ForumRecord struct {
	Type                string `json:"type"`
	AllowStudentThreads bool   `json:"allow_student_threads"`
}

type ChoiceRecord struct {
	AllowUpdate   bool                 `json:"allow_update"`
	AllowMultiple bool                 `json:"allow_multiple"`
	ShowResults   string               `json:"show_results"`
	ShowNames     bool                 `json:"show_names"`
	OpenAt        *time.Time           `json:"open_at,omitempty"`
	CloseAt       *time.Time           `json:"close_at,omitempty"`
	Options       []ChoiceOptionRecord `json:"options"`
}

type ChoiceOptionRecord struct {
	Label      string `json:"label"`
	MaxAnswers *int32 `json:"max_answers,omitempty"`
}

type FeedbackRecord struct {
	Anonymous     bool                     `json:"anonymous"`
	AllowMultiple bool                     `json:"allow_multiple"`
	ShowSummary   bool                     `json:"show_summary"`
	OpenAt        *time.Time               `json:"open_at,omitempty"`
	CloseAt       *time.Time               `json:"close_at,omitempty"`
	Questions     []FeedbackQuestionRecord `json:"questions"`
}

type FeedbackQuestionRecord struct {
	Kind      string   `json:"kind"`
	Prompt    string   `json:"prompt"`
	Required  bool     `json:"required"`
	Options   []string `json:"options,omitempty"`
	RatingMax int      `json:"rating_max,omitempty"`
}

type GlossaryRecord struct {
	RequireApproval        bool `json:"require_approval"`
	AllowStudentEntries    bool `json:"allow_student_entries"`
	AllowDuplicateConcepts bool `json:"allow_duplicate_concepts"`
}

type StickyNotesRecord struct {
	AllowVotes       bool                      `json:"allow_votes"`
	AnonymousAuthors bool                      `json:"anonymous_authors"`
	MaxNotesPerUser  *int                      `json:"max_notes_per_user,omitempty"`
	Locked           bool                      `json:"locked"`
	Columns          []StickyNotesColumnRecord `json:"columns"`
}

type StickyNotesColumnRecord struct {
	Title string `json:"title"`
	Tone  string `json:"tone"`
}

type WikiRecord struct {
	FirstPageTitle string `json:"first_page_title"`
	Locked         bool   `json:"locked"`
}

type LessonRecord struct {
	MaxScore      float64            `json:"max_score"`
	MaxAttempts   *int32             `json:"max_attempts,omitempty"`
	AllowReview   bool               `json:"allow_review"`
	GradingMethod string             `json:"grading_method"`
	OpenAt        *time.Time         `json:"open_at,omitempty"`
	CloseAt       *time.Time         `json:"close_at,omitempty"`
	Pages         []LessonPageRecord `json:"pages"`
}

type LessonPageRecord struct {
	Key          string               `json:"key"`
	Kind         string               `json:"kind"`
	QuestionType string               `json:"question_type,omitempty"`
	Title        string               `json:"title"`
	BodyHTML     string               `json:"body_html"`
	Branches     []LessonBranchRecord `json:"branches"`
}

type LessonBranchRecord struct {
	Label         string  `json:"label"`
	AnswerText    *string `json:"answer_text,omitempty"`
	ResponseHTML  string  `json:"response_html"`
	IsCorrect     bool    `json:"is_correct"`
	Score         float64 `json:"score"`
	JumpType      string  `json:"jump_type"`
	JumpTargetKey string  `json:"jump_target_key,omitempty"`
}

type WorkshopRecord struct {
	SubmissionMaxScore         float64                   `json:"submission_max_score"`
	AssessmentMaxScore         float64                   `json:"assessment_max_score"`
	PeersPerSubmission         int32                     `json:"peers_per_submission"`
	AllowLateSubmissions       bool                      `json:"allow_late_submissions"`
	AnonymousPeerReview        bool                      `json:"anonymous_peer_review"`
	SubmissionStartAt          *time.Time                `json:"submission_start_at,omitempty"`
	SubmissionEndAt            *time.Time                `json:"submission_end_at,omitempty"`
	AssessmentStartAt          *time.Time                `json:"assessment_start_at,omitempty"`
	AssessmentEndAt            *time.Time                `json:"assessment_end_at,omitempty"`
	InstructionsHTML           string                    `json:"instructions_html"`
	AssessmentInstructionsHTML string                    `json:"assessment_instructions_html"`
	Criteria                   []WorkshopCriterionRecord `json:"criteria"`
}

type WorkshopCriterionRecord struct {
	Title       string  `json:"title"`
	Description string  `json:"description"`
	MaxPoints   float64 `json:"max_points"`
	Weight      float64 `json:"weight"`
}

type DatabaseRecord struct {
	RequireApproval     bool                  `json:"require_approval"`
	AllowStudentEntries bool                  `json:"allow_student_entries"`
	MaxEntriesPerUser   *int32                `json:"max_entries_per_user,omitempty"`
	OpenAt              *time.Time            `json:"open_at,omitempty"`
	CloseAt             *time.Time            `json:"close_at,omitempty"`
	Fields              []DatabaseFieldRecord `json:"fields"`
}

type DatabaseFieldRecord struct {
	Name        string   `json:"name"`
	FieldType   string   `json:"field_type"`
	Description string   `json:"description"`
	Required    bool     `json:"required"`
	ShowInList  bool     `json:"show_in_list"`
	Options     []string `json:"options,omitempty"`
}

type ImscpRecord struct {
	Filename  string `json:"filename"`
	AssetPath string `json:"asset_path"`
}

type ScormRecord struct {
	Filename      string     `json:"filename"`
	AssetPath     string     `json:"asset_path"`
	MaxScore      float64    `json:"max_score"`
	MaxAttempts   *int32     `json:"max_attempts,omitempty"`
	GradingMethod string     `json:"grading_method"`
	PassingScore  *float64   `json:"passing_score,omitempty"`
	OpenAt        *time.Time `json:"open_at,omitempty"`
	CloseAt       *time.Time `json:"close_at,omitempty"`
}

type H5pRecord struct {
	Filename  string          `json:"filename"`
	AssetPath string          `json:"asset_path"`
	OpenAt    *time.Time      `json:"open_at,omitempty"`
	CloseAt   *time.Time      `json:"close_at,omitempty"`
	Meta      json.RawMessage `json:"meta,omitempty"`
}
