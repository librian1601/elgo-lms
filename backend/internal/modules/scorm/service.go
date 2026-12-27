package scorm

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
	"github.com/librian1601/elgo-lms/backend/internal/platform/imsmanifest"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgserve"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// cleanupTimeout bounds deleting the files of one package revision.
const cleanupTimeout = 30 * time.Second

// Querier reads packages and attempts.
type Querier interface {
	GetPackage(ctx context.Context, activityID uuid.UUID) (Package, error)
	// GetFile returns apperr.ErrNotFound unless revisionID is the current one.
	GetFile(ctx context.Context, activityID, revisionID uuid.UUID, name string) (pkgzip.StoredFile, error)
	// UserAttempts are in the order of their numbers.
	UserAttempts(ctx context.Context, activityID, userID uuid.UUID) ([]Attempt, error)
	// AllAttempts and AttemptsOf are grouped by participant.
	AllAttempts(ctx context.Context, activityID uuid.UUID) ([]Attempt, error)
	AttemptsOf(ctx context.Context, activityID uuid.UUID, userIDs []uuid.UUID) ([]Attempt, error)
	ListAttempts(ctx context.Context, activityID uuid.UUID, paging Paging) ([]Attempt, error)
	AttemptStats(ctx context.Context, activityID uuid.UUID) (AttemptStats, error)
	// Entries is everything one SCO saved.
	Entries(ctx context.Context, attemptID uuid.UUID, scoID string) (map[string]string, error)
	// StateEntries are the elements named by keys, by SCO.
	StateEntries(ctx context.Context, attemptID uuid.UUID, keys []string) (map[string]map[string]string, error)
}

// Tx is the part of Store that runs inside a transaction. The package is locked
// before any attempt.
type Tx interface {
	CreateActivity(ctx context.Context, a Activity) (Activity, error)
	UpdateActivity(ctx context.Context, id uuid.UUID, changes ActivityChanges) (Activity, error)
	CreatePackage(ctx context.Context, p Package, files pkgzip.StoredFiles) error
	// LockPackage holds off everybody else, SharePackage only LockPackage.
	LockPackage(ctx context.Context, activityID uuid.UUID) (Package, error)
	SharePackage(ctx context.Context, activityID uuid.UUID) (Package, error)
	PackageFiles(ctx context.Context, activityID uuid.UUID) (pkgzip.StoredFiles, error)
	ReplacePackage(ctx context.Context, p Package, files pkgzip.StoredFiles) error
	SaveSettings(ctx context.Context, activityID uuid.UUID, s Settings) error
	// PruneEntries forgets what attempts under way hold for any other SCO.
	PruneEntries(ctx context.Context, activityID uuid.UUID, scoIDs []string) error
	RescaleAttempts(ctx context.Context, activityID uuid.UUID, previous, maxScore float64) error
	AllAttempts(ctx context.Context, activityID uuid.UUID) ([]Attempt, error)
	UserAttempts(ctx context.Context, activityID, userID uuid.UUID) ([]Attempt, error)
	CreateAttempt(ctx context.Context, a Attempt) (Attempt, error)
	LockAttempt(ctx context.Context, activityID, attemptID uuid.UUID) (Attempt, error)
	SaveAttempt(ctx context.Context, a Attempt) (Attempt, error)
	StateEntries(ctx context.Context, attemptID uuid.UUID, keys []string) (map[string]map[string]string, error)
	SaveEntries(ctx context.Context, attemptID uuid.UUID, scoID string, values map[string]string) error
	DeleteEntry(ctx context.Context, attemptID uuid.UUID, scoID, key string) error
	CountEntries(ctx context.Context, attemptID uuid.UUID, scoID string) (int, error)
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

// Service implements the rules of SCORM packages.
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
	if activity.Kind != KindScorm {
		return Activity{}, false, fmt.Errorf("not a SCORM package: %w", apperr.ErrNotFound)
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
		return fmt.Errorf("scorm.AuthorizeCreate: %w", err)
	}
	return nil
}

// AuthorizeUpdate checks that the actor may change the activity. Call it before
// reading an upload.
func (s *Service) AuthorizeUpdate(ctx context.Context, actorID, activityID uuid.UUID) error {
	if _, err := s.manage(ctx, actorID, activityID); err != nil {
		return fmt.Errorf("scorm.AuthorizeUpdate: %w", err)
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
	settings, err := Settings{MaxScore: defaultMaxScore, GradingMethod: GradingHighest}.apply(input)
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
		return Detail{}, fmt.Errorf("scorm.Create: %w", err)
	}
	revision, files, err := s.storeRevision(ctx, actorID, courseID, activityID, *input.Package)
	if err != nil {
		return Detail{}, fmt.Errorf("scorm.Create: %w", err)
	}
	revision.Settings = settings

	var activity Activity
	committing := false
	err = s.store.InTx(ctx, func(tx Tx) (txErr error) {
		activity, txErr = tx.CreateActivity(ctx, Activity{
			ID: activityID, CourseID: courseID, SectionID: sectionID, Kind: KindScorm, Title: title,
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
		return Detail{}, fmt.Errorf("scorm.Create: %w", err)
	}
	s.activities.AnnounceCreated(ctx, activity, actorID)
	s.publish(ctx, s.createdEvent(activity, settings))
	return s.detail(ctx, actorID, activity, true)
}

func (s *Service) createdEvent(activity Activity, settings Settings) ScormCreated {
	return ScormCreated{
		CourseID: activity.CourseID, ActivityID: activity.ID, Title: activity.Title,
		MaxScore: settings.MaxScore, OccurredAt: s.now(),
	}
}

// Get returns the activity with the attempts of the user.
func (s *Service) Get(ctx context.Context, userID, activityID uuid.UUID) (Detail, error) {
	activity, manage, err := s.view(ctx, userID, activityID)
	if err != nil {
		return Detail{}, fmt.Errorf("scorm.Get: %w", err)
	}
	return s.detail(ctx, userID, activity, manage)
}

func (s *Service) detail(ctx context.Context, userID uuid.UUID, activity Activity, manage bool) (Detail, error) {
	current, err := s.store.GetPackage(ctx, activity.ID)
	if err != nil {
		return Detail{}, fmt.Errorf("scorm.detail: %w", err)
	}
	detail := Detail{
		Activity: activity, Package: current, CanManage: manage, Attempts: []Attempt{}, States: []SCOState{},
		IsOpen: current.Settings.checkOpen(s.now(), 0) == nil,
	}
	if detail.MaxUploadBytes, err = s.maxUploadBytes(ctx, activity.CourseID); err != nil {
		return Detail{}, fmt.Errorf("scorm.detail: %w", err)
	}
	if manage {
		stats, statsErr := s.store.AttemptStats(ctx, activity.ID)
		if statsErr != nil {
			return Detail{}, fmt.Errorf("scorm.detail: %w", statsErr)
		}
		detail.AttemptCount = &stats.Attempts
		return detail, nil
	}

	enrolled, err := s.enrolments.ActivelyEnrolled(ctx, activity.CourseID, userID)
	if err != nil {
		return Detail{}, fmt.Errorf("scorm.detail: %w", err)
	}
	if detail.Attempts, err = s.store.UserAttempts(ctx, activity.ID, userID); err != nil {
		return Detail{}, fmt.Errorf("scorm.detail: %w", err)
	}
	detail.FinalScore = current.Settings.finalScore(detail.Attempts)
	detail.AttemptsLeft = current.Settings.attemptsLeft(len(detail.Attempts))
	detail.CanStart = enrolled && detail.IsOpen &&
		(openAttempt(detail.Attempts) != nil || detail.AttemptsLeft == nil || *detail.AttemptsLeft > 0)
	if n := len(detail.Attempts); n > 0 {
		if detail.States, err = states(ctx, s.store, current, detail.Attempts[n-1].ID); err != nil {
			return Detail{}, fmt.Errorf("scorm.detail: %w", err)
		}
	}
	return detail, nil
}

func openAttempt(attempts []Attempt) *Attempt {
	for i, attempt := range attempts {
		if attempt.Status == StatusInProgress {
			return &attempts[i]
		}
	}
	return nil
}

// Update changes the activity and, if there is an upload, replaces the package
// with a new revision. The files of the old one are deleted after the commit.
func (s *Service) Update(ctx context.Context, actorID, activityID uuid.UUID, changes Changes) (Detail, error) {
	activity, err := s.manage(ctx, actorID, activityID)
	if err != nil {
		return Detail{}, fmt.Errorf("scorm.Update: %w", err)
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
			return Detail{}, fmt.Errorf("scorm.Update: %w", err)
		}
	}

	previousTitle := activity.Title
	var previous, settings Settings
	var events []eventbus.Event
	var changedAt time.Time
	committing := false
	err = s.store.InTx(ctx, func(tx Tx) (txErr error) {
		if activity, txErr = tx.UpdateActivity(ctx, activityID, changes.Activity); txErr != nil {
			return txErr
		}
		current, txErr := tx.LockPackage(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		previous = current.Settings
		if settings, txErr = previous.apply(changes); txErr != nil {
			return txErr
		}
		if changes.Package != nil {
			if replaced, txErr = s.replace(ctx, tx, current, revision, files); txErr != nil {
				return txErr
			}
		}
		if txErr = tx.SaveSettings(ctx, activityID, settings); txErr != nil {
			return txErr
		}
		changedAt = s.now()
		if events, txErr = regrade(ctx, tx, activity, previous, settings, changedAt); txErr != nil {
			return txErr
		}
		committing = true
		return nil
	})
	if err != nil {
		if changes.Package != nil {
			s.discardRevision(ctx, revision, files, committing)
		}
		return Detail{}, fmt.Errorf("scorm.Update: %w", err)
	}
	s.removeFiles(ctx, activityID, replaced)
	s.activities.AnnounceUpdated(ctx, activity, actorID)
	if activity.Title != previousTitle || settings.MaxScore != previous.MaxScore {
		s.publish(ctx, ScormUpdated{
			CourseID: activity.CourseID, ActivityID: activityID, Title: activity.Title,
			PreviousMaxScore: previous.MaxScore, MaxScore: settings.MaxScore, OccurredAt: changedAt,
		})
	}
	for _, event := range events {
		s.publish(ctx, event)
	}
	return s.detail(ctx, actorID, activity, true)
}

// replace makes revision the current one and returns the files it replaces.
func (s *Service) replace(ctx context.Context, tx Tx, current, revision Package, files pkgzip.StoredFiles) (pkgzip.StoredFiles, error) {
	replaced, err := tx.PackageFiles(ctx, current.ActivityID)
	if err != nil {
		return nil, err
	}
	if err = tx.ReplacePackage(ctx, revision, files); err != nil {
		return nil, err
	}
	// What an SCO saved means nothing to the content of another SCO, nor in the
	// data model of the other version.
	kept := []string{}
	if current.Version == revision.Version {
		for _, sco := range imsmanifest.SCOs(revision.Items) {
			kept = append(kept, sco.ID)
		}
	}
	if err = tx.PruneEntries(ctx, current.ActivityID, kept); err != nil {
		return nil, err
	}
	return replaced, nil
}

// regrade applies changed settings to the attempts there are, and returns the
// grades and completions that follow.
func regrade(ctx context.Context, tx Tx, activity Activity, previous, settings Settings, at time.Time) ([]eventbus.Event, error) {
	rescaled := settings.MaxScore != previous.MaxScore
	regraded := rescaled || settings.GradingMethod != previous.GradingMethod
	passingChanged := number(settings.PassingScore) != number(previous.PassingScore)
	if !regraded && !passingChanged {
		return nil, nil
	}
	before, err := tx.AllAttempts(ctx, activity.ID)
	if err != nil {
		return nil, err
	}
	after := before
	if rescaled {
		if err = tx.RescaleAttempts(ctx, activity.ID, previous.MaxScore, settings.MaxScore); err != nil {
			return nil, err
		}
		if after, err = tx.AllAttempts(ctx, activity.ID); err != nil {
			return nil, err
		}
	}
	var events []eventbus.Event
	if regraded {
		for _, own := range byParticipant(after) {
			if grade := gradeOf(activity, settings, own, &at); grade != nil {
				events = append(events, *grade)
			}
		}
	}
	// Both lists are in the same order.
	for i, attempt := range after {
		if settings.achieved(attempt) && !previous.achieved(before[i]) {
			events = append(events, completionOf(activity, attempt, at))
		}
	}
	return events, nil
}

// gradeOf turns the attempts of one participant into their grade, or nil if
// none counts. It dates from at, or else from the latest attempt that counts.
func gradeOf(activity Activity, settings Settings, attempts []Attempt, at *time.Time) *ScormGraded {
	score := settings.finalScore(attempts)
	if score == nil {
		return nil
	}
	grade := ScormGraded{
		CourseID: activity.CourseID, ActivityID: activity.ID, Title: activity.Title,
		Score: *score, MaxScore: settings.MaxScore,
	}
	for _, attempt := range attempts {
		if attempt.counts() {
			grade.AttemptID, grade.UserID, grade.GradedAt = attempt.ID, attempt.UserID, attempt.LastAccessedAt
		}
	}
	if at != nil {
		grade.GradedAt = *at
	}
	return &grade
}

func completionOf(activity Activity, attempt Attempt, at time.Time) ScormCompleted {
	return ScormCompleted{
		CourseID: activity.CourseID, ActivityID: activity.ID, AttemptID: attempt.ID, UserID: attempt.UserID, OccurredAt: at,
	}
}

// byParticipant cuts attempts that are grouped by participant into those of each.
func byParticipant(attempts []Attempt) [][]Attempt {
	var groups [][]Attempt
	for start := 0; start < len(attempts); {
		end := start + 1
		for end < len(attempts) && attempts[end].UserID == attempts[start].UserID {
			end++
		}
		groups = append(groups, attempts[start:end])
		start = end
	}
	return groups
}

// storeRevision checks an upload and writes its files under a new revision.
// Nothing refers to them until the caller saves the returned Package.
func (s *Service) storeRevision(ctx context.Context, actorID, courseID, activityID uuid.UUID, upload Upload) (Package, pkgzip.StoredFiles, error) {
	filename := storage.SanitizeFilename(upload.Filename)
	if !strings.HasSuffix(strings.ToLower(filename), ".zip") {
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
	manifest, err := imsmanifest.ReadSCORM(archive)
	if err != nil {
		return Package{}, nil, err
	}
	revisionID, err := uuid.NewV7()
	if err != nil {
		return Package{}, nil, err
	}
	revision := Package{
		ActivityID: activityID, RevisionID: revisionID, Version: manifest.Version, Filename: filename, Size: upload.Size,
		ManifestTitle: manifest.Title, Items: manifest.Items, DefaultSCO: imsmanifest.SCOs(manifest.Items)[0].ID,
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
