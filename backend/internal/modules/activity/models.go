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

// Activity kinds. Assignment and quiz are reserved for later modules.
const (
	KindResource   = "resource"
	KindPage       = "page"
	KindAssignment = "assignment"
	KindQuiz       = "quiz"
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
	// MaxFileSize is the largest file a resource can hold.
	MaxFileSize = 25 << 20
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

// Item is an activity as it appears in a listing.
type Item struct {
	Activity
	Resource *Resource
}

// Detail is an activity with its content.
type Detail struct {
	Activity
	Resource *Resource
	Page     *Page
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
