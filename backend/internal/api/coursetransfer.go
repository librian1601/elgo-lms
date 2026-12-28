package api

// Adapters for modules/coursetransfer: binds each domain module's repository
// and service into coursetransfer's narrow Go ports so coursetransfer executes
// zero SQL directly and no module ever queries another module's tables.

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/modules/assignment"
	"github.com/librian1601/elgo-lms/backend/internal/modules/choice"
	"github.com/librian1601/elgo-lms/backend/internal/modules/completion"
	"github.com/librian1601/elgo-lms/backend/internal/modules/course"
	"github.com/librian1601/elgo-lms/backend/internal/modules/coursetransfer"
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
	"github.com/librian1601/elgo-lms/backend/internal/platform/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// CourseTransferModules bundles the concrete repositories and services used to
// assemble coursetransfer.Dependencies.
type CourseTransferModules struct {
	Pool           *pgxpool.Pool
	Authorizer     coursetransfer.Authorizer
	Files          storage.Store
	CourseRepo     *course.Repository
	CourseSvc      *course.Service
	ActivityRepo   *activity.Repository
	ActivitySvc    *activity.Service
	QuizRepo       *quiz.Repository
	CompletionRepo *completion.Repository
	AssignmentRepo *assignment.Repository
	AssignmentSvc  *assignment.Service
	ForumRepo      *forum.Repository
	ChoiceRepo     *choice.Repository
	FeedbackRepo   *feedback.Repository
	GlossaryRepo   *glossary.Repository
	StickyRepo     *stickynotes.Repository
	WikiRepo       *wiki.Repository
	LessonRepo     *lesson.Repository
	LessonSvc      *lesson.Service
	WorkshopRepo   *workshop.Repository
	WorkshopSvc    *workshop.Service
	DatabaseRepo   *database.Repository
	ImscpRepo      *imscp.Repository
	ImscpSvc       *imscp.Service
	ScormRepo      *scorm.Repository
	ScormSvc       *scorm.Service
	H5pRepo        *h5p.Repository
	H5pSvc         *h5p.Service
	AppVersion     string
}

// NewCourseTransferDeps adapts all domain modules into coursetransfer.Dependencies.
func NewCourseTransferDeps(m CourseTransferModules) coursetransfer.Dependencies {
	return coursetransfer.Dependencies{
		Tx:          poolTxRunner{pool: m.Pool},
		Authorizer:  m.Authorizer,
		Files:       m.Files,
		Courses:     ctCoursePort{repo: m.CourseRepo, svc: m.CourseSvc},
		Activities:  ctActivityPort{repo: m.ActivityRepo, svc: m.ActivitySvc},
		Quizzes:     m.QuizRepo,
		Completions: m.CompletionRepo,
		Assignments: ctAssignmentPort{repo: m.AssignmentRepo, svc: m.AssignmentSvc},
		Forums:      m.ForumRepo,
		Choices:     m.ChoiceRepo,
		Feedbacks:   m.FeedbackRepo,
		Glossaries:  m.GlossaryRepo,
		StickyNotes: m.StickyRepo,
		Wikis:       m.WikiRepo,
		Lessons:     ctLessonPort{repo: m.LessonRepo, svc: m.LessonSvc},
		Workshops:   ctWorkshopPort{repo: m.WorkshopRepo, svc: m.WorkshopSvc},
		Databases:   m.DatabaseRepo,
		Imscps:      ctImscpPort{repo: m.ImscpRepo, svc: m.ImscpSvc},
		Scorms:      ctScormPort{repo: m.ScormRepo, svc: m.ScormSvc},
		H5ps:        ctH5pPort{repo: m.H5pRepo, svc: m.H5pSvc},
		AppVersion:  m.AppVersion,
	}
}

type poolTxRunner struct {
	pool *pgxpool.Pool
}

func (r poolTxRunner) WithTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	return db.WithTx(ctx, r.pool, fn)
}

type ctCoursePort struct {
	repo *course.Repository
	svc  *course.Service
}

func (p ctCoursePort) ExportForTransferInTx(ctx context.Context, tx pgx.Tx, courseID uuid.UUID) (course.TransferSnapshot, error) {
	return p.repo.ExportForTransferInTx(ctx, tx, courseID)
}

func (p ctCoursePort) CourseCodeExistsInTx(ctx context.Context, tx pgx.Tx, code string) (bool, error) {
	return p.repo.CourseCodeExistsInTx(ctx, tx, code)
}

func (p ctCoursePort) CategoryExistsInTx(ctx context.Context, tx pgx.Tx, categoryID uuid.UUID) (bool, error) {
	return p.repo.CategoryExistsInTx(ctx, tx, categoryID)
}

func (p ctCoursePort) CreateTransferredCourseInTx(ctx context.Context, tx pgx.Tx, actorID uuid.UUID, input course.Course, tags []string, sections []course.Section) (course.Course, course.Enrollment, []course.Section, error) {
	return p.repo.CreateTransferredCourseInTx(ctx, tx, actorID, input, tags, sections)
}

func (p ctCoursePort) ResolveForceLanguageForTransfer(ctx context.Context, code string) (string, error) {
	return p.svc.ResolveForceLanguageForTransfer(ctx, code)
}

func (p ctCoursePort) AnnounceTransferredCourse(ctx context.Context, actorID uuid.UUID, created course.Course, teacher course.Enrollment) {
	p.svc.AnnounceTransferredCourse(ctx, actorID, created, teacher)
}

type ctActivityPort struct {
	repo *activity.Repository
	svc  *activity.Service
}

func (p ctActivityPort) ListCourseMediaInTx(ctx context.Context, tx pgx.Tx, courseID uuid.UUID) ([]activity.CourseMedia, error) {
	return p.repo.ListCourseMediaInTx(ctx, tx, courseID)
}

func (p ctActivityPort) CreateCourseMediaInTx(ctx context.Context, tx pgx.Tx, media activity.CourseMedia) (activity.CourseMedia, error) {
	return p.repo.CreateCourseMediaInTx(ctx, tx, media)
}

func (p ctActivityPort) ListCourseActivitiesInTx(ctx context.Context, tx pgx.Tx, courseID uuid.UUID) ([]activity.Activity, error) {
	return p.repo.ListCourseActivitiesInTx(ctx, tx, courseID)
}

func (p ctActivityPort) ExportOwnedDetailInTx(ctx context.Context, tx pgx.Tx, act activity.Activity) (activity.OwnedDetail, error) {
	return p.repo.ExportOwnedDetailInTx(ctx, tx, act)
}

func (p ctActivityPort) CreateBaseActivityInTx(ctx context.Context, tx pgx.Tx, act activity.Activity) (activity.Activity, error) {
	return p.repo.CreateInTx(ctx, tx, act)
}

func (p ctActivityPort) CreateOwnedDetailInTx(ctx context.Context, tx pgx.Tx, act activity.Activity, detail activity.OwnedDetail) error {
	return p.repo.CreateOwnedDetailInTx(ctx, tx, act, detail)
}

func (p ctActivityPort) AnnounceCreated(ctx context.Context, act activity.Activity, actorID uuid.UUID) {
	p.svc.AnnounceCreated(ctx, act, actorID)
}

type ctAssignmentPort struct {
	repo *assignment.Repository
	svc  *assignment.Service
}

func (p ctAssignmentPort) ExportInTx(ctx context.Context, tx pgx.Tx, activityID uuid.UUID) (assignment.Settings, error) {
	return p.repo.ExportInTx(ctx, tx, activityID)
}

func (p ctAssignmentPort) ImportInTx(ctx context.Context, tx pgx.Tx, targetActivityID uuid.UUID, settings assignment.Settings, courseMaxUpload int64) (assignment.Settings, error) {
	return p.repo.ImportInTx(ctx, tx, targetActivityID, settings, courseMaxUpload)
}

func (p ctAssignmentPort) AnnounceTransferred(ctx context.Context, courseID, activityID uuid.UUID, title string, settings assignment.Settings, actorID uuid.UUID) {
	p.svc.AnnounceTransferred(ctx, courseID, activityID, title, settings, actorID)
}

type ctLessonPort struct {
	repo *lesson.Repository
	svc  *lesson.Service
}

func (p ctLessonPort) ExportInTx(ctx context.Context, tx pgx.Tx, activityID uuid.UUID) (lesson.TransferData, error) {
	return p.repo.ExportInTx(ctx, tx, activityID)
}

func (p ctLessonPort) ImportInTx(ctx context.Context, tx pgx.Tx, targetActivityID uuid.UUID, data lesson.TransferData) (lesson.Settings, error) {
	return p.repo.ImportInTx(ctx, tx, targetActivityID, data)
}

func (p ctLessonPort) AnnounceTransferred(ctx context.Context, courseID, activityID uuid.UUID, title string, settings lesson.Settings) {
	p.svc.AnnounceTransferred(ctx, courseID, activityID, title, settings)
}

type ctWorkshopPort struct {
	repo *workshop.Repository
	svc  *workshop.Service
}

func (p ctWorkshopPort) ExportInTx(ctx context.Context, tx pgx.Tx, activityID uuid.UUID) (workshop.TransferData, error) {
	return p.repo.ExportInTx(ctx, tx, activityID)
}

func (p ctWorkshopPort) ImportInTx(ctx context.Context, tx pgx.Tx, targetActivityID uuid.UUID, data workshop.TransferData) (workshop.Settings, error) {
	return p.repo.ImportInTx(ctx, tx, targetActivityID, data)
}

func (p ctWorkshopPort) AnnounceTransferred(ctx context.Context, courseID, activityID uuid.UUID, title string, settings workshop.Settings) {
	p.svc.AnnounceTransferred(ctx, courseID, activityID, title, settings)
}

type ctImscpPort struct {
	repo *imscp.Repository
	svc  *imscp.Service
}

func (p ctImscpPort) ExportInTx(ctx context.Context, tx pgx.Tx, activityID uuid.UUID) (imscp.TransferData, error) {
	return p.repo.ExportInTx(ctx, tx, activityID)
}

func (p ctImscpPort) CreatePackageInTx(ctx context.Context, tx pgx.Tx, pkg imscp.Package, files pkgzip.StoredFiles) error {
	return p.repo.CreatePackageInTx(ctx, tx, pkg, files)
}

func (p ctImscpPort) StoreCopiedPackage(ctx context.Context, actorID, targetCourseID, targetActivityID uuid.UUID, src imscp.TransferData) (imscp.Package, pkgzip.StoredFiles, []string, error) {
	return p.svc.StoreCopiedPackage(ctx, actorID, targetCourseID, targetActivityID, src)
}

func (p ctImscpPort) StoreValidatedZipForTransfer(ctx context.Context, actorID, targetCourseID, targetActivityID uuid.UUID, upload imscp.Upload) (imscp.Package, pkgzip.StoredFiles, []string, error) {
	return p.svc.StoreValidatedZipForTransfer(ctx, actorID, targetCourseID, targetActivityID, upload)
}

type ctScormPort struct {
	repo *scorm.Repository
	svc  *scorm.Service
}

func (p ctScormPort) ExportInTx(ctx context.Context, tx pgx.Tx, activityID uuid.UUID) (scorm.TransferData, error) {
	return p.repo.ExportInTx(ctx, tx, activityID)
}

func (p ctScormPort) CreatePackageInTx(ctx context.Context, tx pgx.Tx, pkg scorm.Package, files pkgzip.StoredFiles) error {
	return p.repo.CreatePackageInTx(ctx, tx, pkg, files)
}

func (p ctScormPort) StoreCopiedPackage(ctx context.Context, actorID, targetCourseID, targetActivityID uuid.UUID, src scorm.TransferData) (scorm.Package, pkgzip.StoredFiles, []string, error) {
	return p.svc.StoreCopiedPackage(ctx, actorID, targetCourseID, targetActivityID, src)
}

func (p ctScormPort) StoreValidatedZipForTransfer(ctx context.Context, actorID, targetCourseID, targetActivityID uuid.UUID, rawSettings scorm.Settings, upload scorm.Upload) (scorm.Package, pkgzip.StoredFiles, []string, error) {
	return p.svc.StoreValidatedZipForTransfer(ctx, actorID, targetCourseID, targetActivityID, rawSettings, upload)
}

func (p ctScormPort) AnnounceTransferred(ctx context.Context, courseID, activityID uuid.UUID, title string, settings scorm.Settings) {
	p.svc.AnnounceTransferred(ctx, courseID, activityID, title, settings)
}

type ctH5pPort struct {
	repo *h5p.Repository
	svc  *h5p.Service
}

func (p ctH5pPort) ExportInTx(ctx context.Context, tx pgx.Tx, activityID uuid.UUID) (h5p.TransferData, error) {
	return p.repo.ExportInTx(ctx, tx, activityID)
}

func (p ctH5pPort) CreatePackageInTx(ctx context.Context, tx pgx.Tx, pkg h5p.Package, files pkgzip.StoredFiles) error {
	return p.repo.CreatePackageInTx(ctx, tx, pkg, files)
}

func (p ctH5pPort) StoreCopiedPackage(ctx context.Context, actorID, targetCourseID, targetActivityID uuid.UUID, src h5p.TransferData) (h5p.Package, pkgzip.StoredFiles, []string, error) {
	return p.svc.StoreCopiedPackage(ctx, actorID, targetCourseID, targetActivityID, src)
}

func (p ctH5pPort) StoreValidatedZipForTransfer(ctx context.Context, actorID, targetCourseID, targetActivityID uuid.UUID, rawWindow h5p.Window, upload h5p.Upload) (h5p.Package, pkgzip.StoredFiles, []string, error) {
	return p.svc.StoreValidatedZipForTransfer(ctx, actorID, targetCourseID, targetActivityID, rawWindow, upload)
}
