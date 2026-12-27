// Package imscp owns the IMS Content Package activity: an uploaded ZIP file of
// web pages, its table of contents and how far each participant has read.
package imscp

import (
	"io"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/imsmanifest"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip"
)

const (
	// KindImscp is the activities.kind of this module.
	KindImscp = "imscp"
	// MaxPackageBytes is the largest ZIP file accepted, whatever the course allows.
	MaxPackageBytes int64 = 25 << 20

	maxTitleLen = 200
)

// Activity mirrors the parent row owned by modules/activity.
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

// ActivityChanges are the fields of the parent row that can be edited here.
type ActivityChanges struct {
	Title     *string
	Summary   *string
	IsVisible *bool
}

// Package is the current revision of the uploaded package.
type Package struct {
	ActivityID    uuid.UUID
	RevisionID    uuid.UUID
	Filename      string
	Size          int64
	FileCount     int32
	TotalBytes    int64
	ManifestTitle string
	TOC           []imsmanifest.Item
	Entry         string
	StoragePrefix string
	UploadedBy    *uuid.UUID
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// Progress is how far one participant has read.
type Progress struct {
	RevisionID uuid.UUID
	LastItemID *string
	Visited    []string
	// Completed means that every page of the package was opened.
	Completed bool
}

// Upload is a ZIP file received from a client.
type Upload struct {
	Filename string
	Size     int64
	Content  io.ReaderAt
}

// NewImscp is the input of Service.Create.
type NewImscp struct {
	Title     string
	Summary   string
	IsVisible bool
	Package   Upload
}

// Changes is the input of Service.Update. Nil fields stay as they are.
type Changes struct {
	Activity ActivityChanges
	Package  *Upload
}

// Detail is what a reader sees of the activity.
type Detail struct {
	Activity       Activity
	Package        Package
	Progress       Progress
	CanManage      bool
	MaxUploadBytes int64
}

// Launch is a signed address of the package.
type Launch struct {
	Token      string
	BasePath   string
	RevisionID uuid.UUID
	ExpiresAt  time.Time
}

// ScopeFile is a stored file of an activity, for the recycle bin.
type ScopeFile struct {
	ActivityID uuid.UUID
	File       pkgzip.StoredFile
}
