package imscp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/imsmanifest"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgserve"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// cleanupTimeout bounds deleting the files of one package revision.
const cleanupTimeout = 30 * time.Second

// Querier reads package state.
type Querier interface {
	GetPackage(ctx context.Context, activityID uuid.UUID) (Package, error)
	GetProgress(ctx context.Context, activityID, userID uuid.UUID) (Progress, error)
	// GetFile returns apperr.ErrNotFound unless revisionID is the current one.
	GetFile(ctx context.Context, activityID, revisionID uuid.UUID, name string) (pkgzip.StoredFile, error)
}

// Tx is the part of Store that runs inside a transaction.
type Tx interface {
	CreateActivity(ctx context.Context, a Activity) (Activity, error)
	UpdateActivity(ctx context.Context, id uuid.UUID, changes ActivityChanges) (Activity, error)
	CreatePackage(ctx context.Context, p Package, files pkgzip.StoredFiles) (Package, error)
	// LockFiles returns the current files and holds off other replacements.
	LockFiles(ctx context.Context, activityID uuid.UUID) (pkgzip.StoredFiles, error)
	ReplacePackage(ctx context.Context, p Package, files pkgzip.StoredFiles) (Package, error)
	PruneProgress(ctx context.Context, activityID uuid.UUID, itemIDs []string) error
	// ShareTOC returns the current revision and holds off replacements.
	ShareTOC(ctx context.Context, activityID uuid.UUID) (uuid.UUID, []imsmanifest.Item, error)
	RecordVisit(ctx context.Context, activityID, userID uuid.UUID, itemID string) (Progress, error)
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

// Publisher dispatches domain events after a commit.
type Publisher interface {
	PublishAsync(ctx context.Context, event eventbus.Event) error
}

// Dependencies configures Service.
type Dependencies struct {
	Store        Store
	Activities   Activities
	CourseLimits CourseLimits
	Files        storage.Store
	Signer       *pkgserve.Signer
	Publisher    Publisher
	Logger       *slog.Logger
}

// Service implements the rules of content packages.
type Service struct {
	store        Store
	activities   Activities
	courseLimits CourseLimits
	files        storage.Store
	signer       *pkgserve.Signer
	publisher    Publisher
	logger       *slog.Logger
	now          func() time.Time
}

var _ pkgserve.Source = (*Service)(nil)

// NewService creates a Service.
func NewService(deps Dependencies) *Service {
	return &Service{
		store: deps.Store, activities: deps.Activities, courseLimits: deps.CourseLimits, files: deps.Files,
		signer: deps.Signer, publisher: deps.Publisher, logger: deps.Logger, now: time.Now,
	}
}

func (s *Service) view(ctx context.Context, userID, activityID uuid.UUID) (Activity, bool, error) {
	activity, manage, err := s.activities.View(ctx, userID, activityID)
	if err != nil {
		return Activity{}, false, err
	}
	if activity.Kind != KindImscp {
		return Activity{}, false, fmt.Errorf("not a content package: %w", apperr.ErrNotFound)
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
		return fmt.Errorf("imscp.AuthorizeCreate: %w", err)
	}
	return nil
}

// AuthorizeUpdate checks that the actor may change the activity. Call it before
// reading an upload.
func (s *Service) AuthorizeUpdate(ctx context.Context, actorID, activityID uuid.UUID) error {
	if _, err := s.manage(ctx, actorID, activityID); err != nil {
		return fmt.Errorf("imscp.AuthorizeUpdate: %w", err)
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
func (s *Service) Create(ctx context.Context, actorID, courseID, sectionID uuid.UUID, input NewImscp) (Detail, error) {
	title, err := validateTitle(input.Title)
	if err != nil {
		return Detail{}, err
	}
	if err = s.AuthorizeCreate(ctx, actorID, courseID, sectionID); err != nil {
		return Detail{}, err
	}
	activityID, err := uuid.NewV7()
	if err != nil {
		return Detail{}, fmt.Errorf("imscp.Create: %w", err)
	}
	revision, files, err := s.storeRevision(ctx, actorID, courseID, activityID, input.Package)
	if err != nil {
		return Detail{}, fmt.Errorf("imscp.Create: %w", err)
	}

	var activity Activity
	committing := false
	err = s.store.InTx(ctx, func(tx Tx) (txErr error) {
		activity, txErr = tx.CreateActivity(ctx, Activity{
			ID: activityID, CourseID: courseID, SectionID: sectionID, Kind: KindImscp, Title: title,
			Summary: input.Summary, IsVisible: input.IsVisible, CreatedBy: actorID,
		})
		if txErr != nil {
			return txErr
		}
		revision, txErr = tx.CreatePackage(ctx, revision, files)
		committing = txErr == nil
		return txErr
	})
	if err != nil {
		s.discardRevision(ctx, revision, files, committing)
		return Detail{}, fmt.Errorf("imscp.Create: %w", err)
	}
	s.activities.AnnounceCreated(ctx, activity, actorID)
	return s.detail(ctx, actorID, activity, true)
}

// Get returns the activity with the progress of the user.
func (s *Service) Get(ctx context.Context, userID, activityID uuid.UUID) (Detail, error) {
	activity, manage, err := s.view(ctx, userID, activityID)
	if err != nil {
		return Detail{}, fmt.Errorf("imscp.Get: %w", err)
	}
	return s.detail(ctx, userID, activity, manage)
}

func (s *Service) detail(ctx context.Context, userID uuid.UUID, activity Activity, manage bool) (Detail, error) {
	current, err := s.store.GetPackage(ctx, activity.ID)
	if err != nil {
		return Detail{}, fmt.Errorf("imscp.detail: %w", err)
	}
	progress, err := s.store.GetProgress(ctx, activity.ID, userID)
	if err != nil && !errors.Is(err, apperr.ErrNotFound) {
		return Detail{}, fmt.Errorf("imscp.detail: %w", err)
	}
	limit, err := s.maxUploadBytes(ctx, activity.CourseID)
	if err != nil {
		return Detail{}, fmt.Errorf("imscp.detail: %w", err)
	}
	return Detail{
		Activity: activity, Package: current, Progress: measure(progress, current.RevisionID, current.TOC),
		CanManage: manage, MaxUploadBytes: limit,
	}, nil
}

// Update changes the activity and, if there is an upload, replaces the package
// with a new revision. The files of the old one are deleted after the commit.
func (s *Service) Update(ctx context.Context, actorID, activityID uuid.UUID, changes Changes) (Detail, error) {
	activity, err := s.manage(ctx, actorID, activityID)
	if err != nil {
		return Detail{}, fmt.Errorf("imscp.Update: %w", err)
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
		revision, files, err = s.storeRevision(ctx, actorID, activity.CourseID, activityID, *changes.Package)
		if err != nil {
			return Detail{}, fmt.Errorf("imscp.Update: %w", err)
		}
	}

	committing := false
	err = s.store.InTx(ctx, func(tx Tx) (txErr error) {
		if activity, txErr = tx.UpdateActivity(ctx, activityID, changes.Activity); txErr != nil {
			return txErr
		}
		if changes.Package != nil {
			if replaced, txErr = tx.LockFiles(ctx, activityID); txErr != nil {
				return txErr
			}
			if revision, txErr = tx.ReplacePackage(ctx, revision, files); txErr != nil {
				return txErr
			}
			if txErr = tx.PruneProgress(ctx, activityID, pageIDs(revision.TOC)); txErr != nil {
				return txErr
			}
		}
		committing = true
		return nil
	})
	if err != nil {
		if changes.Package != nil {
			s.discardRevision(ctx, revision, files, committing)
		}
		return Detail{}, fmt.Errorf("imscp.Update: %w", err)
	}
	s.removeFiles(ctx, activityID, replaced)
	s.activities.AnnounceUpdated(ctx, activity, actorID)
	return s.detail(ctx, actorID, activity, true)
}

// storeRevision checks an upload and writes its files under a new revision.
// Nothing refers to them until the caller saves the returned Package.
func (s *Service) storeRevision(ctx context.Context, actorID, courseID, activityID uuid.UUID, upload Upload) (Package, pkgzip.StoredFiles, error) {
	filename := storage.SanitizeFilename(upload.Filename)
	if !strings.EqualFold(extensionOf(filename), ".zip") {
		return Package{}, nil, pkgzip.Err(pkgzip.CodeInvalidZip, "must be a .zip file")
	}
	limit, err := s.maxUploadBytes(ctx, courseID)
	if err != nil {
		return Package{}, nil, err
	}
	archive, err := pkgzip.Open(upload.Content, upload.Size, pkgzip.DefaultLimits(limit))
	if err != nil {
		return Package{}, nil, err
	}
	manifest, err := imsmanifest.Read(archive)
	if err != nil {
		return Package{}, nil, err
	}
	revisionID, err := uuid.NewV7()
	if err != nil {
		return Package{}, nil, err
	}
	revision := Package{
		ActivityID: activityID, RevisionID: revisionID, Filename: filename, Size: upload.Size,
		ManifestTitle: manifest.Title, TOC: manifest.Items, Entry: manifest.Entry,
		StoragePrefix: pkgzip.RevisionPrefix(courseID, activityID, revisionID), UploadedBy: &actorID,
	}
	files, err := archive.Store(ctx, s.files, revision.StoragePrefix)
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

// Launch issues a token that opens the current revision for the user.
func (s *Service) Launch(ctx context.Context, userID, activityID uuid.UUID) (Launch, error) {
	if _, _, err := s.view(ctx, userID, activityID); err != nil {
		return Launch{}, fmt.Errorf("imscp.Launch: %w", err)
	}
	current, err := s.store.GetPackage(ctx, activityID)
	if err != nil {
		return Launch{}, fmt.Errorf("imscp.Launch: %w", err)
	}
	expires := s.now().UTC().Add(pkgserve.TokenTTL).Truncate(time.Second)
	token, err := s.signer.Sign(pkgserve.Claims{
		Kind: KindImscp, ActivityID: activityID, RevisionID: current.RevisionID, UserID: userID, ExpiresAt: expires,
	})
	if err != nil {
		return Launch{}, fmt.Errorf("imscp.Launch: %w", err)
	}
	return Launch{Token: token, BasePath: pkgserve.BasePath(token), RevisionID: current.RevisionID, ExpiresAt: expires}, nil
}

// PackageFile implements pkgserve.Source. A package in the recycle bin is not
// served, nor is a revision that has been replaced.
func (s *Service) PackageFile(ctx context.Context, claims pkgserve.Claims, name string) (pkgzip.StoredFile, error) {
	activity, err := s.activities.Find(ctx, claims.ActivityID)
	if err != nil {
		return pkgzip.StoredFile{}, fmt.Errorf("imscp.PackageFile: %w", err)
	}
	if activity.Kind != KindImscp {
		return pkgzip.StoredFile{}, fmt.Errorf("imscp.PackageFile: %w", apperr.ErrNotFound)
	}
	file, err := s.store.GetFile(ctx, claims.ActivityID, claims.RevisionID, name)
	if err != nil {
		return pkgzip.StoredFile{}, fmt.Errorf("imscp.PackageFile: %w", err)
	}
	return file, nil
}

// RecordProgress saves that the user opened an item of the table of contents.
func (s *Service) RecordProgress(ctx context.Context, userID, activityID uuid.UUID, itemID string) (Progress, error) {
	activity, manage, err := s.view(ctx, userID, activityID)
	if err != nil {
		return Progress{}, fmt.Errorf("imscp.RecordProgress: %w", err)
	}
	var progress Progress
	err = s.store.InTx(ctx, func(tx Tx) error {
		revisionID, toc, txErr := tx.ShareTOC(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		if !slices.Contains(pageIDs(toc), itemID) {
			return apperr.Invalid("item_id", "is not a page of this package")
		}
		if progress, txErr = tx.RecordVisit(ctx, activityID, userID, itemID); txErr != nil {
			return txErr
		}
		progress = measure(progress, revisionID, toc)
		return nil
	})
	if err != nil {
		return Progress{}, fmt.Errorf("imscp.RecordProgress: %w", err)
	}
	// Staff looking through a package do not complete it.
	if !manage {
		s.publish(ctx, ProgressRecorded{
			ActivityID: activityID, CourseID: activity.CourseID, UserID: userID, ItemID: itemID,
			Completed: progress.Completed, OccurredAt: s.now().UTC(),
		})
	}
	return progress, nil
}

func (s *Service) publish(ctx context.Context, event eventbus.Event) {
	if err := s.publisher.PublishAsync(ctx, event); err != nil {
		s.logger.WarnContext(ctx, "publish event", slog.String("event", event.EventName()), slog.Any("error", err))
	}
}

// measure fills in what follows from the table of contents.
func measure(progress Progress, revisionID uuid.UUID, toc []imsmanifest.Item) Progress {
	progress.RevisionID = revisionID
	visited := make(map[string]struct{}, len(progress.Visited))
	for _, id := range progress.Visited {
		visited[id] = struct{}{}
	}
	pages := pageIDs(toc)
	progress.Completed = len(pages) > 0 && !slices.ContainsFunc(pages, func(id string) bool {
		_, found := visited[id]
		return !found
	})
	return progress
}

func pageIDs(toc []imsmanifest.Item) []string {
	pages := imsmanifest.Pages(toc)
	ids := make([]string, len(pages))
	for i, page := range pages {
		ids[i] = page.ID
	}
	return ids
}

func extensionOf(filename string) string {
	if dot := strings.LastIndexByte(filename, '.'); dot >= 0 {
		return filename[dot:]
	}
	return ""
}

func validateTitle(value string) (string, error) {
	title := strings.TrimSpace(value)
	switch {
	case title == "":
		return "", apperr.Invalid("title", "is required")
	case !utf8.ValidString(title):
		return "", apperr.Invalid("title", "must be valid UTF-8")
	case strings.ContainsFunc(title, unicode.IsControl):
		return "", apperr.Invalid("title", "must not contain control characters")
	case utf8.RuneCountInString(title) > maxTitleLen:
		return "", apperr.Invalid("title", "must be at most 200 characters")
	}
	return title, nil
}
