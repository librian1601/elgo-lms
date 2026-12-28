package coursetransfer

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/modules/assignment"
	"github.com/librian1601/elgo-lms/backend/internal/modules/choice"
	"github.com/librian1601/elgo-lms/backend/internal/modules/completion"
	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
	"github.com/librian1601/elgo-lms/backend/internal/modules/database"
	"github.com/librian1601/elgo-lms/backend/internal/modules/feedback"
	"github.com/librian1601/elgo-lms/backend/internal/modules/forum"
	"github.com/librian1601/elgo-lms/backend/internal/modules/glossary"
	"github.com/librian1601/elgo-lms/backend/internal/modules/h5p"
	"github.com/librian1601/elgo-lms/backend/internal/modules/imscp"
	"github.com/librian1601/elgo-lms/backend/internal/modules/lesson"
	"github.com/librian1601/elgo-lms/backend/internal/modules/quiz"
	"github.com/librian1601/elgo-lms/backend/internal/modules/scorm"
	"github.com/librian1601/elgo-lms/backend/internal/modules/stickynotes"
	"github.com/librian1601/elgo-lms/backend/internal/modules/wiki"
	"github.com/librian1601/elgo-lms/backend/internal/modules/workshop"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// TxRunner opens a single PostgreSQL transaction spanning multiple module ports.
type TxRunner interface {
	WithTx(ctx context.Context, fn func(tx pgx.Tx) error) error
}

// Authorizer checks RBAC capabilities without querying IAM tables directly.
type Authorizer interface {
	Can(ctx context.Context, userID uuid.UUID, capability string, contextType rbac.ContextType, contextID *uuid.UUID) (bool, error)
	Scopes(ctx context.Context, userID uuid.UUID, capability string) ([]rbac.ContextRef, error)
}

// CoursePort delegates course-owned table reads/writes and lifecycle announcements.
type CoursePort interface {
	ExportForTransferInTx(ctx context.Context, tx pgx.Tx, courseID uuid.UUID) (course.TransferSnapshot, error)
	CourseCodeExistsInTx(ctx context.Context, tx pgx.Tx, code string) (bool, error)
	CategoryExistsInTx(ctx context.Context, tx pgx.Tx, categoryID uuid.UUID) (bool, error)
	CreateTransferredCourseInTx(ctx context.Context, tx pgx.Tx, actorID uuid.UUID, input course.Course, tags []string, sections []course.Section) (course.Course, course.Enrollment, []course.Section, error)
	ResolveForceLanguageForTransfer(ctx context.Context, code string) (string, error)
	AnnounceTransferredCourse(ctx context.Context, actorID uuid.UUID, created course.Course, teacher course.Enrollment)
}

// ActivityPort delegates activity-owned table reads/writes (base rows, media,
// resource, page, text_media, folder, book).
type ActivityPort interface {
	ListCourseMediaInTx(ctx context.Context, tx pgx.Tx, courseID uuid.UUID) ([]activity.CourseMedia, error)
	CreateCourseMediaInTx(ctx context.Context, tx pgx.Tx, media activity.CourseMedia) (activity.CourseMedia, error)
	ListCourseActivitiesInTx(ctx context.Context, tx pgx.Tx, courseID uuid.UUID) ([]activity.Activity, error)
	ExportOwnedDetailInTx(ctx context.Context, tx pgx.Tx, act activity.Activity) (activity.OwnedDetail, error)
	CreateBaseActivityInTx(ctx context.Context, tx pgx.Tx, act activity.Activity) (activity.Activity, error)
	CreateOwnedDetailInTx(ctx context.Context, tx pgx.Tx, act activity.Activity, detail activity.OwnedDetail) error
	AnnounceCreated(ctx context.Context, act activity.Activity, actorID uuid.UUID)
}

// QuizPort delegates question bank and quiz transfer operations.
type QuizPort interface {
	ExportBankInTx(ctx context.Context, tx pgx.Tx, courseID uuid.UUID) (quiz.BankTransfer, error)
	ImportBankInTx(ctx context.Context, tx pgx.Tx, targetCourseID, actorID uuid.UUID, bank quiz.BankTransfer) (map[uuid.UUID]uuid.UUID, map[uuid.UUID]uuid.UUID, error)
	ExportQuizInTx(ctx context.Context, tx pgx.Tx, activityID uuid.UUID) (quiz.QuizTransfer, error)
	ImportQuizInTx(ctx context.Context, tx pgx.Tx, targetCourseID, targetActivityID uuid.UUID, data quiz.QuizTransfer, catMap, qMap map[uuid.UUID]uuid.UUID) error
}

// CompletionPort delegates completion rules and prerequisite edges.
type CompletionPort interface {
	ExportCourseTransferInTx(ctx context.Context, tx pgx.Tx, activityIDs []uuid.UUID) (completion.CourseTransfer, error)
	ImportCourseTransferInTx(ctx context.Context, tx pgx.Tx, data completion.CourseTransfer, activityKinds map[uuid.UUID]string) error
}

// AssignmentPort delegates assignment settings transfer and gradebook event announcements.
type AssignmentPort interface {
	ExportInTx(ctx context.Context, tx pgx.Tx, activityID uuid.UUID) (assignment.Settings, error)
	ImportInTx(ctx context.Context, tx pgx.Tx, targetActivityID uuid.UUID, settings assignment.Settings, courseMaxUpload int64) (assignment.Settings, error)
	AnnounceTransferred(ctx context.Context, courseID, activityID uuid.UUID, title string, settings assignment.Settings, actorID uuid.UUID)
}

type ForumPort interface {
	ExportInTx(ctx context.Context, tx pgx.Tx, activityID uuid.UUID) (forum.Settings, error)
	ImportInTx(ctx context.Context, tx pgx.Tx, targetActivityID uuid.UUID, settings forum.Settings) (forum.Settings, error)
}

type ChoicePort interface {
	ExportInTx(ctx context.Context, tx pgx.Tx, activityID uuid.UUID) (choice.TransferData, error)
	ImportInTx(ctx context.Context, tx pgx.Tx, targetActivityID uuid.UUID, data choice.TransferData) error
}

type FeedbackPort interface {
	ExportInTx(ctx context.Context, tx pgx.Tx, activityID uuid.UUID) (feedback.TransferData, error)
	ImportInTx(ctx context.Context, tx pgx.Tx, targetActivityID uuid.UUID, data feedback.TransferData) error
}

type GlossaryPort interface {
	ExportInTx(ctx context.Context, tx pgx.Tx, activityID uuid.UUID) (glossary.Settings, error)
	ImportInTx(ctx context.Context, tx pgx.Tx, targetActivityID uuid.UUID, settings glossary.Settings) error
}

type StickyNotesPort interface {
	ExportInTx(ctx context.Context, tx pgx.Tx, activityID uuid.UUID) (stickynotes.TransferData, error)
	ImportInTx(ctx context.Context, tx pgx.Tx, targetActivityID uuid.UUID, data stickynotes.TransferData) error
}

type WikiPort interface {
	ExportInTx(ctx context.Context, tx pgx.Tx, activityID uuid.UUID) (wiki.Settings, error)
	ImportInTx(ctx context.Context, tx pgx.Tx, targetActivityID, actorID uuid.UUID, settings wiki.Settings) error
}

type LessonPort interface {
	ExportInTx(ctx context.Context, tx pgx.Tx, activityID uuid.UUID) (lesson.TransferData, error)
	ImportInTx(ctx context.Context, tx pgx.Tx, targetActivityID uuid.UUID, data lesson.TransferData) (lesson.Settings, error)
	AnnounceTransferred(ctx context.Context, courseID, activityID uuid.UUID, title string, settings lesson.Settings)
}

type WorkshopPort interface {
	ExportInTx(ctx context.Context, tx pgx.Tx, activityID uuid.UUID) (workshop.TransferData, error)
	ImportInTx(ctx context.Context, tx pgx.Tx, targetActivityID uuid.UUID, data workshop.TransferData) (workshop.Settings, error)
	AnnounceTransferred(ctx context.Context, courseID, activityID uuid.UUID, title string, settings workshop.Settings)
}

type DatabasePort interface {
	ExportInTx(ctx context.Context, tx pgx.Tx, activityID uuid.UUID) (database.TransferData, error)
	ImportInTx(ctx context.Context, tx pgx.Tx, targetActivityID uuid.UUID, data database.TransferData) error
}

type ImscpPort interface {
	ExportInTx(ctx context.Context, tx pgx.Tx, activityID uuid.UUID) (imscp.TransferData, error)
	CreatePackageInTx(ctx context.Context, tx pgx.Tx, p imscp.Package, files pkgzip.StoredFiles) error
	StoreCopiedPackage(ctx context.Context, actorID, targetCourseID, targetActivityID uuid.UUID, src imscp.TransferData) (imscp.Package, pkgzip.StoredFiles, []string, error)
	StoreValidatedZipForTransfer(ctx context.Context, actorID, targetCourseID, targetActivityID uuid.UUID, upload imscp.Upload) (imscp.Package, pkgzip.StoredFiles, []string, error)
}

type ScormPort interface {
	ExportInTx(ctx context.Context, tx pgx.Tx, activityID uuid.UUID) (scorm.TransferData, error)
	CreatePackageInTx(ctx context.Context, tx pgx.Tx, p scorm.Package, files pkgzip.StoredFiles) error
	StoreCopiedPackage(ctx context.Context, actorID, targetCourseID, targetActivityID uuid.UUID, src scorm.TransferData) (scorm.Package, pkgzip.StoredFiles, []string, error)
	StoreValidatedZipForTransfer(ctx context.Context, actorID, targetCourseID, targetActivityID uuid.UUID, rawSettings scorm.Settings, upload scorm.Upload) (scorm.Package, pkgzip.StoredFiles, []string, error)
	AnnounceTransferred(ctx context.Context, courseID, activityID uuid.UUID, title string, settings scorm.Settings)
}

type H5pPort interface {
	ExportInTx(ctx context.Context, tx pgx.Tx, activityID uuid.UUID) (h5p.TransferData, error)
	CreatePackageInTx(ctx context.Context, tx pgx.Tx, p h5p.Package, files pkgzip.StoredFiles) error
	StoreCopiedPackage(ctx context.Context, actorID, targetCourseID, targetActivityID uuid.UUID, src h5p.TransferData) (h5p.Package, pkgzip.StoredFiles, []string, error)
	StoreValidatedZipForTransfer(ctx context.Context, actorID, targetCourseID, targetActivityID uuid.UUID, rawWindow h5p.Window, upload h5p.Upload) (h5p.Package, pkgzip.StoredFiles, []string, error)
}

// Dependencies collects every port required by Service.
type Dependencies struct {
	Tx          TxRunner
	Authorizer  Authorizer
	Files       storage.Store
	Courses     CoursePort
	Activities  ActivityPort
	Quizzes     QuizPort
	Completions CompletionPort
	Assignments AssignmentPort
	Forums      ForumPort
	Choices     ChoicePort
	Feedbacks   FeedbackPort
	Glossaries  GlossaryPort
	StickyNotes StickyNotesPort
	Wikis       WikiPort
	Lessons     LessonPort
	Workshops   WorkshopPort
	Databases   DatabasePort
	Imscps      ImscpPort
	Scorms      ScormPort
	H5ps        H5pPort
	AppVersion  string
}
