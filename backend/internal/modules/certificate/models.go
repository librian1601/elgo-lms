// Package certificate issues course completion certificates. A course has one
// template (page orientation, background image, placed elements); issuing takes a
// snapshot of the recipient's name, the course title, the institution, the
// completion date and the grades, so that later changes never alter an official
// document. The PDF is rendered on every download from that snapshot, with an
// optional grade transcript after the first page, and anyone can verify a
// certificate by its code.
//
// The package reads and writes certificate_templates and certificates only.
// Everything it needs from other modules comes through the ports below.
package certificate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// Capabilities checked by this module, all on the course.
const (
	CapCourseEdit    = "course:edit"
	CapGradebookEdit = "gradebook:edit"
	CapCourseRead    = "course:read"
)

// Error codes shown to clients.
const (
	CodeDisabled       = "certificates_disabled"
	CodeRevoked        = "certificate_revoked"
	CodeAlreadyRevoked = "certificate_already_revoked"
	CodeNotRevoked     = "certificate_not_revoked"
)

// Orientation is the orientation of the A4 page.
type Orientation string

const (
	Landscape Orientation = "landscape"
	Portrait  Orientation = "portrait"
)

// Background describes the background image of a template.
type Background struct {
	Key    string
	Mime   string
	Width  int
	Height int
}

// version names this image without telling its storage key.
func (b Background) version() string {
	sum := sha256.Sum256([]byte(b.Key))
	return hex.EncodeToString(sum[:8])
}

// TemplateSettings is what editors configure, the background excepted.
type TemplateSettings struct {
	// Title is the title of the PDF document. Empty uses the course title.
	Title       string
	Enabled     bool
	AutoIssue   bool
	Orientation Orientation
	CodePrefix  string
	Elements    []Element
	Transcript  TranscriptConfig
}

// Template is the certificate template of a course.
type Template struct {
	TemplateSettings
	// ID is uuid.Nil for the default template of a course that stored none.
	ID         uuid.UUID
	CourseID   uuid.UUID
	Background *Background
	UpdatedAt  time.Time
}

// Configured reports whether the template is stored.
func (t Template) Configured() bool { return t.ID != uuid.Nil }

// TemplateView is a template and the defaults its editor can return to.
type TemplateView struct {
	Template
	Defaults     Layouts
	DefaultScale GradeScale
}

// Certificate is an issued certificate.
type Certificate struct {
	ID              uuid.UUID
	CourseID        uuid.UUID
	TemplateID      *uuid.UUID
	UserID          uuid.UUID
	Code            string
	RecipientName   string
	CourseTitle     string
	InstitutionName string
	CompletionDate  time.Time
	FinalGrade      string
	// Grades is empty in lists and for the public verification, which do not
	// read it from the database.
	Grades GradeSnapshot
	// IssuedBy is nil when completing the course issued the certificate, and
	// also after the issuer's account was purged; Print.Automatic tells them apart.
	IssuedBy     *uuid.UUID
	IssuedAt     time.Time
	RevokedAt    *time.Time
	RevokedBy    *uuid.UUID
	RevokeReason string
	Print        PrintSettings
}

// Revoked reports whether the certificate is no longer valid.
func (c Certificate) Revoked() bool { return c.RevokedAt != nil }

// CompletionDay is the calendar date of completion where the recipient lives,
// which is the date that the certificate and the verification page show.
func (c Certificate) CompletionDay() time.Time {
	return calendarDay(c.CompletionDate, c.Print.location())
}

// PrintSettings is the part of the snapshot kept in certificates.metadata.
type PrintSettings struct {
	// Locale is the language of dates on the document, LocaleID or LocaleEN.
	Locale string `json:"locale,omitempty"`
	// TimeZone is the IANA zone that turns the completion time into a date.
	TimeZone string `json:"time_zone,omitempty"`
	// Automatic is true when completing the course issued the certificate.
	Automatic bool `json:"automatic,omitempty"`
}

func (p PrintSettings) location() *time.Location {
	loc, err := time.LoadLocation(p.TimeZone)
	if err != nil {
		return time.UTC
	}
	return loc
}

func calendarDay(at time.Time, loc *time.Location) time.Time {
	year, month, day := at.In(loc).Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

// IssueResult is the outcome of issuing by hand.
type IssueResult struct {
	Certificates []Certificate
	Issued       int
	Reinstated   int
	Existing     int
}

// CourseStatus is a user's own certificate in a course, if there is one.
type CourseStatus struct {
	CourseID    uuid.UUID
	Enabled     bool
	Certificate *Certificate
}

// Document is a rendered PDF.
type Document struct {
	Filename string
	Content  []byte
}

// BackgroundFile is a background image ready to be served.
type BackgroundFile struct {
	Body        io.ReadCloser
	ContentType string
	Size        int64
}

// StoredBackground locates the background image of a course.
type StoredBackground struct {
	CourseID uuid.UUID
	Key      string
}

// ---- ports ----

// Course is what the module needs to know of a course.
type Course struct {
	ID    uuid.UUID
	Title string
	// ForceLanguage is the language the course is shown in, or empty.
	ForceLanguage string
}

// Recipient is the person a certificate names.
type Recipient struct {
	Name string
	// TimeZone is an IANA zone name.
	TimeZone string
}

// Authorizer answers permission checks.
type Authorizer interface {
	Can(ctx context.Context, userID uuid.UUID, capability string, ctxType rbac.ContextType, contextID *uuid.UUID) (bool, error)
}

// Courses reads courses. A missing course is apperr.ErrNotFound.
type Courses interface {
	Course(ctx context.Context, courseID uuid.UUID) (Course, error)
	// Students returns those of userIDs who are enrolled in courseID as students
	// and not suspended.
	Students(ctx context.Context, courseID uuid.UUID, userIDs []uuid.UUID) ([]uuid.UUID, error)
}

// Directory reads the names of people. Unknown users are left out.
type Directory interface {
	Recipients(ctx context.Context, userIDs []uuid.UUID) (map[uuid.UUID]Recipient, error)
}

// Completions reads course completion.
type Completions interface {
	// CourseCompletedAt returns nil while the course is not complete for userID.
	CourseCompletedAt(ctx context.Context, courseID, userID uuid.UUID) (*time.Time, error)
}

// Grades reads final grades and the components they are made of.
type Grades interface {
	Reports(ctx context.Context, courseID uuid.UUID, userIDs []uuid.UUID) (map[uuid.UUID]GradeReport, error)
}

// Institution reads site-wide settings.
type Institution interface {
	Name(ctx context.Context) (string, error)
	DefaultLocale(ctx context.Context) (string, error)
}

// Files stores background images. platform/storage.Store implements it.
type Files interface {
	Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) (storage.ObjectInfo, error)
	Open(ctx context.Context, key string) (io.ReadCloser, storage.ObjectInfo, error)
	Delete(ctx context.Context, key string) error
}

// Publisher publishes domain events. *eventbus.Bus implements it.
type Publisher interface {
	PublishAsync(ctx context.Context, event eventbus.Event) error
}

// Querier is the persistence surface of the module. Missing rows are
// apperr.ErrNotFound.
type Querier interface {
	GetTemplate(ctx context.Context, courseID uuid.UUID) (Template, error)
	LockTemplate(ctx context.Context, courseID uuid.UUID) (Template, error)
	// CreateTemplate does nothing when the course already has a template.
	CreateTemplate(ctx context.Context, t Template, actorID uuid.UUID) error
	UpdateTemplate(ctx context.Context, courseID uuid.UUID, settings TemplateSettings, actorID uuid.UUID) (Template, error)
	// SetBackground replaces the background; nil removes it.
	SetBackground(ctx context.Context, courseID uuid.UUID, background *Background, actorID uuid.UUID) (Template, error)

	// CreateCertificate reports false, and stores nothing, when the user already
	// has a certificate in the course. A code that is taken is errCodeTaken.
	CreateCertificate(ctx context.Context, c Certificate) (Certificate, bool, error)
	GetCertificate(ctx context.Context, id uuid.UUID) (Certificate, error)
	GetCertificateByCode(ctx context.Context, code string) (Certificate, error)
	GetUserCertificate(ctx context.Context, courseID, userID uuid.UUID) (Certificate, error)
	ListCourseCertificates(ctx context.Context, courseID uuid.UUID) ([]Certificate, error)
	ListUserCertificates(ctx context.Context, userID uuid.UUID) ([]Certificate, error)
	// RevokeCertificate reports false when the certificate is revoked already.
	RevokeCertificate(ctx context.Context, id, actorID uuid.UUID, at time.Time, reason string) (Certificate, bool, error)
	// ReinstateCertificate reports false when the certificate is valid already.
	ReinstateCertificate(ctx context.Context, id uuid.UUID) (Certificate, bool, error)
}

// Store is a Querier that can run a transaction.
type Store interface {
	Querier
	InTx(ctx context.Context, fn func(q Querier) error) error
}
