// Package activity owns the learning activities of course sections: the
// polymorphic activities table and the resource and page details.
package activity

import (
	"io"
	"time"

	"github.com/google/uuid"
)

// Capabilities checked by this module, seeded by migration 00002.
const (
	CapActivityRead   = "activity:read"
	CapActivityManage = "activity:manage"
	// CapQuizManage is declared on the quiz module definition in the registry.
	CapQuizManage = "quiz:manage"
	// CapCourseEdit marks course staff, who may read the content.
	CapCourseEdit = "course:edit"
)

// Activity kinds.
const (
	KindResource   = "resource"
	KindPage       = "page"
	KindAssignment = "assignment"
	KindQuiz       = "quiz"
	KindTextMedia  = "text_media"
	KindFolder     = "folder"
	KindBook       = "book"
	// KindForum is created and configured through the forum module.
	KindForum = "forum"
	// KindChoice is created and configured through the choice module.
	KindChoice = "choice"
	// KindAttendance is created and configured through the attendance module.
	KindAttendance = "attendance"
	// KindFeedback is created and configured through the feedback module.
	KindFeedback = "feedback"
	// KindGlossary is created and configured through the glossary module.
	KindGlossary = "glossary"
	// KindStickyNotes is created and configured through the stickynotes module.
	KindStickyNotes = "sticky_notes"
	// KindWiki is created and configured through the wiki module.
	KindWiki = "wiki"
	// KindLesson is created and configured through the lesson module.
	KindLesson = "lesson"
	// KindWorkshop is created and configured through the workshop module.
	KindWorkshop = "workshop"
	// KindDatabase is created and configured through the database module.
	KindDatabase = "database"
	// KindImscp (IMS Content Package) is created and configured through the
	// imscp module.
	KindImscp = "imscp"
	// KindScorm is created and configured through the scorm module.
	KindScorm = "scorm"
	// KindH5p is created and configured through the h5p module.
	KindH5p = "h5p"
)

// Resource types.
const (
	ResourceFile = "file"
	ResourceURL  = "url"
)

// Page content formats.
const (
	FormatMarkdown = "markdown"
	FormatHTML     = "html"
)

const (
	// MaxFileSize is the largest single file a resource or folder entry can hold.
	MaxFileSize = 25 << 20
	// MaxFolderFiles bounds how many files a single folder activity can store.
	MaxFolderFiles = 50
	// MaxFolderUploadBatch caps files uploaded in a single multipart request.
	MaxFolderUploadBatch = 20
	// MaxFolderTotalBytes bounds the combined byte size of all files in one folder
	// (and therefore also caps streamed ZIP download payloads).
	MaxFolderTotalBytes = 100 << 20
	// MaxInlineMediaSize caps safe inline raster images uploaded via RichTextEditor.
	MaxInlineMediaSize = 2 << 20
	// maxInlineMediaDimension caps inline raster width and height in pixels.
	maxInlineMediaDimension = 4096
	// CourseMediaURLPrefix is the permanent relative path prefix for safe inline
	// course media images allowed by platform/sanitize.
	CourseMediaURLPrefix = "/api/v1/course-media/"
	// DownloadTTL is how long a signed download URL works. Anyone holding the
	// URL can use it, so it is kept short.
	DownloadTTL = 5 * time.Minute
)

// Activity is one item of a course section.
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

// Resource is the detail of a resource activity: a link or a file.
type Resource struct {
	ActivityID  uuid.UUID
	Type        string
	ExternalURL *string
	// StorageKey locates the file and is never returned to clients.
	StorageKey *string
	FileName   *string
	MimeType   *string
	FileSize   *int64
	UpdatedAt  time.Time
}

// Page is the detail of a page activity.
type Page struct {
	ActivityID uuid.UUID
	Format     string
	// Body is author content. HTML is sanitized before it is stored
	// (platform/sanitize); Markdown is stored as written. Whoever renders
	// either sanitizes it again.
	Body      string
	UpdatedAt time.Time
}

// TextMedia is the inline HTML detail of a text_media activity.
type TextMedia struct {
	ActivityID  uuid.UUID
	ContentHTML string
	UpdatedAt   time.Time
}

// FolderFile is one stored file inside a folder activity.
type FolderFile struct {
	ID               uuid.UUID
	ActivityID       uuid.UUID
	StorageKey       string
	OriginalFilename string
	ContentType      string
	SizeBytes        int64
	Position         int32
	CreatedAt        time.Time
}

// FolderFileItem is a FolderFile enriched with a short-lived signed download URL.
type FolderFileItem struct {
	FolderFile
	DownloadURL       string
	DownloadExpiresAt time.Time
}

// NewFolderFile is one uploaded file inside a multipart folder upload batch.
type NewFolderFile struct {
	FileName    string
	ContentType string
	Size        int64
	Content     io.Reader
}

// FolderZipStream carries a streamed ZIP archive of a folder activity.
type FolderZipStream struct {
	Body     io.ReadCloser
	FileName string
}

// BookChapter is one structured chapter or sub-chapter of a book activity.
type BookChapter struct {
	ID           uuid.UUID
	ActivityID   uuid.UUID
	Title        string
	ContentHTML  string
	IsSubchapter bool
	Position     int32
	Hidden       bool
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// NewBookChapter is the input of CreateBookChapter.
type NewBookChapter struct {
	Title        string
	ContentHTML  string
	IsSubchapter bool
	Hidden       bool
}

// BookChapterChanges is the partial update input of UpdateBookChapter.
type BookChapterChanges struct {
	Title        *string
	ContentHTML  *string
	IsSubchapter *bool
	Hidden       *bool
}

// CourseMedia is a safe raster inline image uploaded inside a course.
type CourseMedia struct {
	ID          uuid.UUID
	CourseID    uuid.UUID
	Filename    string
	StorageKey  string
	ContentType string
	SizeBytes   int64
	Width       int32
	Height      int32
	UploadedBy  uuid.UUID
	CreatedAt   time.Time
}

// CourseMediaUpload is returned when an inline image is uploaded.
type CourseMediaUpload struct {
	ID          uuid.UUID
	URL         string
	ContentType string
	Size        int64
	Width       int
	Height      int
}

// CourseMediaStream is a verified inline image stream ready to serve.
type CourseMediaStream struct {
	Body        io.ReadCloser
	ContentType string
	Size        int64
	Open        bool
}

// Item is an activity as it appears in a listing.
type Item struct {
	Activity
	Resource  *Resource
	TextMedia *TextMedia
}

// Detail is an activity with its content.
type Detail struct {
	Activity
	Resource     *Resource
	Page         *Page
	TextMedia    *TextMedia
	FolderFiles  []FolderFileItem
	BookChapters []BookChapter
	// DownloadURL and DownloadExpiresAt are set for file resources.
	DownloadURL       string
	DownloadExpiresAt time.Time
}

// Section is what this module needs to know about a course section.
type Section struct {
	ID        uuid.UUID
	Position  int32
	IsVisible bool
}

// NewActivity is the input of CreateActivity.
type NewActivity struct {
	Kind        string
	Title       string
	Summary     string
	IsVisible   bool
	ExternalURL *string
	Format      *string
	Body        *string
}

// NewFile is the input of CreateFileActivity.
type NewFile struct {
	Title       string
	Summary     string
	IsVisible   bool
	FileName    string
	ContentType string
	Size        int64
	Content     io.Reader
}

// Changes is the input of UpdateActivity; nil fields are left unchanged.
type Changes struct {
	Title       *string
	Summary     *string
	IsVisible   *bool
	ExternalURL *string
	Format      *string
	Body        *string
}
