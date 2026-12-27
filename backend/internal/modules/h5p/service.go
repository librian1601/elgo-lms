package h5p

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgserve"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// cleanupTimeout bounds deleting the files of one package revision.
const cleanupTimeout = 30 * time.Second

// Querier reads packages and results.
type Querier interface {
	GetPackage(ctx context.Context, activityID uuid.UUID) (Package, error)
	// GetFile returns apperr.ErrNotFound unless revisionID is the current one.
	GetFile(ctx context.Context, activityID, revisionID uuid.UUID, name string) (pkgzip.StoredFile, error)
	GetResult(ctx context.Context, activityID, userID uuid.UUID) (Result, error)
	ListResults(ctx context.Context, activityID uuid.UUID, paging Paging) ([]Result, error)
	AllResults(ctx context.Context, activityID uuid.UUID) ([]Result, error)
	ResultStats(ctx context.Context, activityID uuid.UUID) (ResultStats, error)
}

// Tx is the part of Store that runs inside a transaction. The package is locked
// before any result.
type Tx interface {
	CreateActivity(ctx context.Context, a Activity) (Activity, error)
	UpdateActivity(ctx context.Context, id uuid.UUID, changes ActivityChanges) (Activity, error)
	CreatePackage(ctx context.Context, p Package, files pkgzip.StoredFiles) error
	// LockPackage holds off everybody else, ShareWindow only LockPackage.
	LockPackage(ctx context.Context, activityID uuid.UUID) (Package, error)
	ShareWindow(ctx context.Context, activityID uuid.UUID) (Window, error)
	PackageFiles(ctx context.Context, activityID uuid.UUID) (pkgzip.StoredFiles, error)
	ReplacePackage(ctx context.Context, p Package, files pkgzip.StoredFiles) error
	SaveWindow(ctx context.Context, activityID uuid.UUID, w Window) error
	// StartResult locks the result of the participant, which is fresh if there
	// is none yet.
	StartResult(ctx context.Context, fresh Result) (Result, error)
	SaveResult(ctx context.Context, result Result) error
}

// Store is a Querier with transactions.
type Store interface {
	Querier
	InTx(ctx context.Context, fn func(Tx) error) error
}

// Activities integrates with modules/activity without cross-module SQL.
type Activities interface {
	// View returns an activity the user may read, prerequisites included, and
	// whether they manage it.
	View(ctx context.Context, userID, activityID uuid.UUID) (Activity, bool, error)
	// Find returns an activity that is not deleted, without a permission check.
	Find(ctx context.Context, activityID uuid.UUID) (Activity, error)
	AuthorizeSection(ctx context.Context, actorID, courseID, sectionID uuid.UUID) error
	AnnounceCreated(ctx context.Context, a Activity, actorID uuid.UUID)
	AnnounceUpdated(ctx context.Context, a Activity, actorID uuid.UUID)
}

// CourseLimits reads the upload limit of a course from modules/course.
type CourseLimits interface {
	CourseMaxUploadBytes(ctx context.Context, courseID uuid.UUID) (int64, error)
}

// Enrolments asks modules/course who takes part.
type Enrolments interface {
	ActivelyEnrolled(ctx context.Context, courseID, userID uuid.UUID) (bool, error)
}

// Directory resolves user summaries from iam.
type Directory interface {
	People(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Person, error)
}

// Publisher dispatches domain events after a commit.
type Publisher interface {
	PublishAsync(ctx context.Context, event eventbus.Event) error
}

// Dependencies configures Service.
type Dependencies struct {
	Store        Store
	Activities   Activities
	CourseLimits CourseLimits
	Enrolments   Enrolments
	Directory    Directory
	Files        storage.Store
	Signer       *pkgserve.Signer
	Publisher    Publisher
	Logger       *slog.Logger
}

// Service implements the rules of H5P activities.
type Service struct {
	store        Store
	activities   Activities
	courseLimits CourseLimits
	enrolments   Enrolments
	directory    Directory
	files        storage.Store
	signer       *pkgserve.Signer
	publisher    Publisher
	logger       *slog.Logger
	now          func() time.Time
}

// NewService creates a Service.
func NewService(deps Dependencies) *Service {
	return &Service{
		store: deps.Store, activities: deps.Activities, courseLimits: deps.CourseLimits, enrolments: deps.Enrolments,
		directory: deps.Directory, files: deps.Files, signer: deps.Signer, publisher: deps.Publisher, logger: deps.Logger,
		now: func() time.Time { return time.Now().UTC().Truncate(time.Microsecond) },
	}
}

func (s *Service) view(ctx context.Context, userID, activityID uuid.UUID) (Activity, bool, error) {
	activity, manage, err := s.activities.View(ctx, userID, activityID)
	if err != nil {
		return Activity{}, false, err
	}
	if activity.Kind != KindH5p {
		return Activity{}, false, fmt.Errorf("not an H5P activity: %w", apperr.ErrNotFound)
	}
	return activity, manage, nil
}

func (s *Service) manage(ctx context.Context, actorID, activityID uuid.UUID) (Activity, error) {
	activity, manage, err := s.view(ctx, actorID, activityID)
	if err != nil {
		return Activity{}, err
	}
	if !manage {
		return Activity{}, apperr.ErrForbidden
	}
	return activity, nil
}

// AuthorizeCreate checks that the actor may add activities to the section. Call
// it before reading an upload.
func (s *Service) AuthorizeCreate(ctx context.Context, actorID, courseID, sectionID uuid.UUID) error {
	if err := s.activities.AuthorizeSection(ctx, actorID, courseID, sectionID); err != nil {
		return fmt.Errorf("h5p.AuthorizeCreate: %w", err)
	}
	return nil
}

// AuthorizeUpdate checks that the actor may change the activity. Call it before
// reading an upload.
func (s *Service) AuthorizeUpdate(ctx context.Context, actorID, activityID uuid.UUID) error {
	if _, err := s.manage(ctx, actorID, activityID); err != nil {
		return fmt.Errorf("h5p.AuthorizeUpdate: %w", err)
	}
	return nil
}

func (s *Service) maxUploadBytes(ctx context.Context, courseID uuid.UUID) (int64, error) {
	limit, err := s.courseLimits.CourseMaxUploadBytes(ctx, courseID)
	if err != nil {
		return 0, err
	}
	if limit <= 0 {
		return MaxPackageBytes, nil
	}
	return min(limit, MaxPackageBytes), nil
}

// Create stores a package and appends its activity to a section. The files are
// written first, so a saved activity always has them.
func (s *Service) Create(ctx context.Context, actorID, courseID, sectionID uuid.UUID, input Changes) (Detail, error) {
	fields := input.Activity
	title, err := validateTitle(valueOr(fields.Title, ""))
	if err != nil {
		return Detail{}, err
	}
	window, err := Window{}.apply(input)
	if err != nil {
		return Detail{}, err
	}
	if input.Package == nil {
		return Detail{}, apperr.Invalid("file", "is required")
	}
	if err = s.AuthorizeCreate(ctx, actorID, courseID, sectionID); err != nil {
		return Detail{}, err
	}
	activityID, err := uuid.NewV7()
	if err != nil {
		return Detail{}, fmt.Errorf("h5p.Create: %w", err)
	}
	revision, files, err := s.storeRevision(ctx, actorID, courseID, activityID, *input.Package)
	if err != nil {
		return Detail{}, fmt.Errorf("h5p.Create: %w", err)
	}
	revision.Window = window

	var activity Activity
	committing := false
	err = s.store.InTx(ctx, func(tx Tx) (txErr error) {
		activity, txErr = tx.CreateActivity(ctx, Activity{
			ID: activityID, CourseID: courseID, SectionID: sectionID, Kind: KindH5p, Title: title,
			Summary: valueOr(fields.Summary, ""), IsVisible: valueOr(fields.IsVisible, true), CreatedBy: actorID,
		})
		if txErr != nil {
			return txErr
		}
		txErr = tx.CreatePackage(ctx, revision, files)
		committing = txErr == nil
		return txErr
	})
	if err != nil {
		s.discardRevision(ctx, revision, files, committing)
		return Detail{}, fmt.Errorf("h5p.Create: %w", err)
	}
	s.activities.AnnounceCreated(ctx, activity, actorID)
	return s.detail(ctx, actorID, activity, true)
}

// Get returns the activity with the result of the user.
func (s *Service) Get(ctx context.Context, userID, activityID uuid.UUID) (Detail, error) {
	activity, manage, err := s.view(ctx, userID, activityID)
	if err != nil {
		return Detail{}, fmt.Errorf("h5p.Get: %w", err)
	}
	return s.detail(ctx, userID, activity, manage)
}

func (s *Service) detail(ctx context.Context, userID uuid.UUID, activity Activity, manage bool) (Detail, error) {
	current, err := s.store.GetPackage(ctx, activity.ID)
	if err != nil {
		return Detail{}, fmt.Errorf("h5p.detail: %w", err)
	}
	detail := Detail{
		Activity: activity, Package: current, CanManage: manage, IsOpen: current.Window.checkOpen(s.now(), 0) == nil,
	}
	if detail.MaxUploadBytes, err = s.maxUploadBytes(ctx, activity.CourseID); err != nil {
		return Detail{}, fmt.Errorf("h5p.detail: %w", err)
	}
	if manage {
		stats, statsErr := s.store.ResultStats(ctx, activity.ID)
		if statsErr != nil {
			return Detail{}, fmt.Errorf("h5p.detail: %w", statsErr)
		}
		detail.ResultCount = &stats.Participants
		return detail, nil
	}

	enrolled, err := s.enrolments.ActivelyEnrolled(ctx, activity.CourseID, userID)
	if err != nil {
		return Detail{}, fmt.Errorf("h5p.detail: %w", err)
	}
	detail.CanStart = enrolled && detail.IsOpen
	result, err := s.store.GetResult(ctx, activity.ID, userID)
	switch {
	case err == nil:
		detail.Result = &result
	case !errors.Is(err, apperr.ErrNotFound):
		return Detail{}, fmt.Errorf("h5p.detail: %w", err)
	}
	return detail, nil
}

// Update changes the activity and, if there is an upload, replaces the package
// with a new revision. The files of the old one are deleted after the commit.
// Results stay: what somebody achieved is not undone by a corrected package.
func (s *Service) Update(ctx context.Context, actorID, activityID uuid.UUID, changes Changes) (Detail, error) {
	activity, err := s.manage(ctx, actorID, activityID)
	if err != nil {
		return Detail{}, fmt.Errorf("h5p.Update: %w", err)
	}
	if changes.Activity.Title != nil {
		title, titleErr := validateTitle(*changes.Activity.Title)
		if titleErr != nil {
			return Detail{}, titleErr
		}
		changes.Activity.Title = &title
	}
	var revision Package
	var files, replaced pkgzip.StoredFiles
	if changes.Package != nil {
		if revision, files, err = s.storeRevision(ctx, actorID, activity.CourseID, activityID, *changes.Package); err != nil {
			return Detail{}, fmt.Errorf("h5p.Update: %w", err)
		}
	}

	committing := false
	err = s.store.InTx(ctx, func(tx Tx) (txErr error) {
		if activity, txErr = tx.UpdateActivity(ctx, activityID, changes.Activity); txErr != nil {
			return txErr
		}
		current, txErr := tx.LockPackage(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		window, txErr := current.Window.apply(changes)
		if txErr != nil {
			return txErr
		}
		if changes.Package != nil {
			if replaced, txErr = tx.PackageFiles(ctx, activityID); txErr != nil {
				return txErr
			}
			if txErr = tx.ReplacePackage(ctx, revision, files); txErr != nil {
				return txErr
			}
		}
		txErr = tx.SaveWindow(ctx, activityID, window)
		committing = txErr == nil
		return txErr
	})
	if err != nil {
		if changes.Package != nil {
			s.discardRevision(ctx, revision, files, committing)
		}
		return Detail{}, fmt.Errorf("h5p.Update: %w", err)
	}
	s.removeFiles(ctx, activityID, replaced)
	s.activities.AnnounceUpdated(ctx, activity, actorID)
	return s.detail(ctx, actorID, activity, true)
}

// storeRevision checks an upload and writes the files that the player needs
// under a new revision. Nothing refers to them until the caller saves the
// returned Package.
func (s *Service) storeRevision(ctx context.Context, actorID, courseID, activityID uuid.UUID, upload Upload) (Package, pkgzip.StoredFiles, error) {
	filename := storage.SanitizeFilename(upload.Filename)
	if !strings.HasSuffix(strings.ToLower(filename), ".h5p") {
		return Package{}, nil, pkgzip.Err(pkgzip.CodeNotH5P, "must be an .h5p file")
	}
	limit, err := s.maxUploadBytes(ctx, courseID)
	if err != nil {
		return Package{}, nil, err
	}
	archive, err := pkgzip.Open(upload.Content, upload.Size, limits(limit))
	if err != nil {
		return Package{}, nil, err
	}
	described, err := readManifest(archive)
	if err != nil {
		return Package{}, nil, err
	}
	kept, err := described.playerFiles(archive)
	if err != nil {
		return Package{}, nil, err
	}
	revisionID, err := uuid.NewV7()
	if err != nil {
		return Package{}, nil, err
	}
	revision := Package{
		ActivityID: activityID, RevisionID: revisionID, Filename: filename, Size: upload.Size,
		Title: described.title, MainLibrary: described.mainLibrary, MainLibraryVersion: described.mainVersion,
		Libraries: described.libraries, Meta: described.meta,
		StoragePrefix: pkgzip.RevisionPrefix(courseID, activityID, revisionID), UploadedBy: &actorID,
	}
	files, err := kept.Store(ctx, s.files, revision.StoragePrefix)
	if err != nil {
		s.discardRevision(ctx, revision, files, false)
		return Package{}, nil, err
	}
	revision.FileCount = int32(len(files)) // #nosec G115 -- bounded by Limits.MaxEntries
	revision.TotalBytes = files.TotalBytes()
	return revision, files, nil
}

// discardRevision removes the files of a revision that was not saved. If the
// commit itself failed it may still have reached the database, so they are kept
// unless another revision is known to be current.
func (s *Service) discardRevision(ctx context.Context, revision Package, files pkgzip.StoredFiles, committing bool) {
	if committing {
		checkCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
		defer cancel()
		current, err := s.store.GetPackage(checkCtx, revision.ActivityID)
		if (err == nil && current.RevisionID == revision.RevisionID) || (err != nil && !errors.Is(err, apperr.ErrNotFound)) {
			s.logger.ErrorContext(ctx, "keeping package files after an uncertain commit",
				slog.String("storage_prefix", revision.StoragePrefix), slog.Any("error", err))
			return
		}
	}
	s.removeFiles(ctx, revision.ActivityID, files)
}

// removeFiles deletes files that nothing refers to any more, also if the client
// has gone. What cannot be deleted is left to the orphan cleanup.
func (s *Service) removeFiles(ctx context.Context, activityID uuid.UUID, files pkgzip.StoredFiles) {
	if len(files) == 0 {
		return
	}
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	if err := pkgzip.Remove(cleanupCtx, s.files, files.Keys()); err != nil {
		s.logger.WarnContext(ctx, "package files left for the orphan cleanup",
			slog.String("activity_id", activityID.String()), slog.Any("error", err))
	}
}

func (s *Service) publish(ctx context.Context, event eventbus.Event) {
	if err := s.publisher.PublishAsync(ctx, event); err != nil {
		s.logger.WarnContext(ctx, "publish event", slog.String("event", event.EventName()), slog.Any("error", err))
	}
}

func valueOr[T any](p *T, fallback T) T {
	if p == nil {
		return fallback
	}
	return *p
}
