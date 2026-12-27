// Package database owns the Database course activity: instructor-defined dynamic
// field schemas, structured entries with per-type validation, optional approval
// workflow, file/image uploads, search/filter/sort, and formula-safe CSV export.
package database

import (
	"time"

	"github.com/google/uuid"
)

// KindDatabase is activities.kind for database activities.
const KindDatabase = "database"

// Field types persisted in database_fields.field_type.
const (
	FieldText        = "text"
	FieldTextarea    = "textarea"
	FieldNumber      = "number"
	FieldDate        = "date"
	FieldURL         = "url"
	FieldSelect      = "select"
	FieldMultiselect = "multiselect"
	FieldCheckbox    = "checkbox"
	FieldFile        = "file"
	FieldImage       = "image"
)

// Entry approval statuses persisted in database_entries.status.
const (
	StatusApproved = "approved"
	StatusPending  = "pending"
)

// Entry status filters accepted by ListEntries.
const (
	StatusFilterAll      = "all"
	StatusFilterApproved = "approved"
	StatusFilterPending  = "pending"
)

// Sort modes accepted by ListEntries.
const (
	SortNewest = "newest"
	SortOldest = "oldest"
	SortField  = "field"

	SortDirAsc  = "asc"
	SortDirDesc = "desc"
)

// Window states describing whether entries can currently be added/edited.
const (
	WindowOpen    = "open"
	WindowNotOpen = "not_open"
	WindowClosed  = "closed"
)

// Domain conflict codes surfaced to clients.
const (
	CodeFieldNameTaken         = "database_field_name_taken"
	CodeFieldTypeLocked        = "database_field_type_locked"
	CodeStudentEntriesDisabled = "database_student_entries_disabled"
	CodeNotOpen                = "database_not_open"
	CodeClosed                 = "database_closed"
	CodeMaxEntriesReached      = "database_max_entries_reached"
	CodeNoFields               = "database_no_fields"
)

// Domain limits.
const (
	MaxTitleLen            = 200
	MaxSummaryLen          = 10000
	MaxFieldNameLen        = 120
	MaxFieldDescLen        = 500
	MaxFieldsPerDatabase   = 60
	MaxOptionsPerField     = 100
	MaxOptionLen           = 200
	MaxTextLen             = 2000
	MaxTextareaLen         = 100000
	MaxURLLen              = 2048
	MaxEntriesPerUserLimit = 1000
	MaxNumberAbs           = 99999999999999.9999
	MaxFileSize            = 25 << 20
	MaxImageSize           = 5 << 20
	MaxImageDimension      = 4096
	MaxFilesPerEntry       = 20
	MaxEntryUploadTotal    = 50 << 20
	MaxFileNameLen         = 255
	DownloadTTL            = 5 * time.Minute
	DefaultPageLimit       = 20
	MaxPageLimit           = 100
)

// Activity mirrors activity.Activity without importing modules/activity.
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

// ActivityChanges is the subset of Activity editable via PATCH /databases/{id}.
type ActivityChanges struct {
	Title     *string
	Summary   *string
	IsVisible *bool
}

// Person is a user summary projected from iam respecting email_visibility.
type Person struct {
	ID        uuid.UUID
	FullName  string
	Email     string
	AvatarURL string
}

// OptionalTime represents a nullable/optional timestamp in PATCH requests.
type OptionalTime struct {
	Set   bool
	Value *time.Time
}

// OptionalInt32 represents a nullable/optional int32 in PATCH requests.
type OptionalInt32 struct {
	Set   bool
	Value *int32
}

// Settings holds per-activity database configuration.
type Settings struct {
	ActivityID          uuid.UUID
	RequireApproval     bool
	AllowStudentEntries bool
	MaxEntriesPerUser   *int32
	OpenAt              *time.Time
	CloseAt             *time.Time
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

// Field is one instructor-defined column in a database schema.
type Field struct {
	ID          uuid.UUID
	ActivityID  uuid.UUID
	Position    int32
	Name        string
	FieldType   string
	Description string
	Required    bool
	ShowInList  bool
	Options     []string
	Locked      bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// FieldInput is the payload for creating or updating a field.
type FieldInput struct {
	Name        string
	FieldType   string
	Description string
	Required    bool
	ShowInList  bool
	Options     []string
}

// Counts holds visible entry totals for the caller.
type Counts struct {
	ApprovedCount  int
	PendingCount   int
	MyEntriesCount int
}

// Detail is the full response of GET/POST/PATCH database endpoints.
type Detail struct {
	Activity       Activity
	Settings       Settings
	Fields         []Field
	Counts         Counts
	CanManage      bool
	CanAddEntry    bool
	WindowStatus   string
	MaxUploadBytes int64
	MaxImageBytes  int64
}

// NewDatabase is the input of CreateDatabase.
type NewDatabase struct {
	Title               string
	Summary             string
	IsVisible           bool
	RequireApproval     *bool
	AllowStudentEntries *bool
	MaxEntriesPerUser   *int32
	OpenAt              *time.Time
	CloseAt             *time.Time
}

// DatabaseChanges is the partial update input of UpdateDatabase.
type DatabaseChanges struct {
	Activity            ActivityChanges
	RequireApproval     *bool
	AllowStudentEntries *bool
	MaxEntriesPerUser   OptionalInt32
	OpenAt              OptionalTime
	CloseAt             OptionalTime
}

// FileValue describes a stored file or safe raster image on an entry value.
type FileValue struct {
	Key               string
	FileName          string
	FileSize          int64
	MimeType          string
	DownloadURL       string
	DownloadExpiresAt time.Time
}

// EntryValue holds one typed value for a (entry, field) pair.
type EntryValue struct {
	ID           uuid.UUID
	EntryID      uuid.UUID
	FieldID      uuid.UUID
	FieldType    string
	ValueText    *string
	ValueNumber  *float64
	ValueBool    *bool
	ValueDate    *string
	ValueOptions []string
	File         *FileValue
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// Entry is one structured record in a database activity.
type Entry struct {
	ID         uuid.UUID
	ActivityID uuid.UUID
	AuthorID   uuid.UUID
	Author     Person
	Status     string
	ApprovedBy *uuid.UUID
	Approver   *Person
	ApprovedAt *time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time
	CanEdit    bool
	CanDelete  bool
	CanApprove bool
	Values     []EntryValue
}

// EntryDetail is the single-entry response with schema fields and prev/next navigation.
type EntryDetail struct {
	Entry           Entry
	Fields          []Field
	PreviousEntryID *uuid.UUID
	NextEntryID     *uuid.UUID
}

// EntryPage is a paginated list of database entries.
type EntryPage struct {
	Items  []Entry
	Total  int
	Limit  int
	Offset int
}

// EntryValueInput is one field value submitted in JSON payload of Create/Update entry.
type EntryValueInput struct {
	FieldID      uuid.UUID
	ValueText    *string
	ValueNumber  *float64
	ValueBool    *bool
	ValueDate    *string
	ValueOptions []string
	RemoveFile   bool
}

// UploadedFile holds one uploaded file or image part keyed to a field ID.
type UploadedFile struct {
	FieldID     uuid.UUID
	FileName    string
	ContentType string
	Data        []byte
}

// EntryInput combines JSON field values and multipart uploaded files.
type EntryInput struct {
	Values []EntryValueInput
	Files  map[uuid.UUID]UploadedFile
}

// ListQuery holds search, filter, sort, and pagination parameters from HTTP.
type ListQuery struct {
	Q             string
	Status        string
	FilterFieldID *uuid.UUID
	FilterValue   string
	Sort          string
	SortFieldID   *uuid.UUID
	SortDir       string
	Limit         int
	Offset        int
}

// ListFilter is the normalized SQL query filter passed to the repository.
type ListFilter struct {
	ActivityID        uuid.UUID
	IncludeAllPending bool
	ViewerID          uuid.UUID
	StatusFilter      string
	SearchPattern     string
	FilterFieldID     uuid.UUID
	FilterValue       string
	SortFieldID       uuid.UUID
	SortMode          string
	Limit             int32
	Offset            int32
}

// StoredFile is a storage key and byte size reported to the recycle bin.
type StoredFile struct {
	ActivityID uuid.UUID
	AuthorID   uuid.UUID
	Key        string
	Size       int64
}
