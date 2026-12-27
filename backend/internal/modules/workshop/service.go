package workshop

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/modules/activity"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// Querier reads workshop data outside or inside a transaction.
type Querier interface {
	GetSettings(ctx context.Context, activityID uuid.UUID) (Settings, error)
	ListCriteria(ctx context.Context, activityID uuid.UUID) ([]Criterion, error)
	GetCriterion(ctx context.Context, activityID, criterionID uuid.UUID) (Criterion, error)
	CountCriteria(ctx context.Context, activityID uuid.UUID) (int, error)
	CriterionHasScores(ctx context.Context, criterionID uuid.UUID) (bool, error)
	HasSubmittedAssessments(ctx context.Context, activityID uuid.UUID) (bool, error)

	GetSubmissionByAuthor(ctx context.Context, activityID, authorID uuid.UUID) (Submission, error)
	GetSubmission(ctx context.Context, activityID, submissionID uuid.UUID) (Submission, error)
	ListSubmissions(ctx context.Context, activityID uuid.UUID) ([]Submission, error)

	GetAssessment(ctx context.Context, activityID, assessmentID uuid.UUID) (Assessment, error)
	ListAssessments(ctx context.Context, activityID uuid.UUID) ([]Assessment, error)
	ListAssessmentsByReviewer(ctx context.Context, activityID, reviewerID uuid.UUID) ([]Assessment, error)
	ListAssessmentsBySubmission(ctx context.Context, activityID, submissionID uuid.UUID) ([]Assessment, error)
	ListAssessmentScores(ctx context.Context, assessmentID uuid.UUID) ([]AssessmentScore, error)
	ListAllAssessmentScores(ctx context.Context, activityID uuid.UUID) ([]AssessmentScore, error)
}

// Tx performs transactional reads and writes on workshop tables.
type Tx interface {
	Querier
	CreateActivity(ctx context.Context, activity Activity) (Activity, error)
	UpdateActivity(ctx context.Context, id uuid.UUID, changes ActivityChanges) (Activity, error)
	CreateSettings(ctx context.Context, settings Settings) (Settings, error)
	LockSettings(ctx context.Context, activityID uuid.UUID) (Settings, error)
	ShareSettings(ctx context.Context, activityID uuid.UUID) (Settings, error)
	UpdateSettings(ctx context.Context, settings Settings) (Settings, error)
	UpdatePhase(ctx context.Context, activityID uuid.UUID, phase string) (Settings, error)

	CreateCriterion(ctx context.Context, c Criterion) (Criterion, error)
	UpdateCriterion(ctx context.Context, c Criterion) (Criterion, error)
	DeleteCriterion(ctx context.Context, activityID, criterionID uuid.UUID) error
	ReorderCriteria(ctx context.Context, activityID uuid.UUID, ids []uuid.UUID) error

	LockSubmissionSlot(ctx context.Context, activityID, authorID uuid.UUID) error
	LockSubmission(ctx context.Context, activityID, submissionID uuid.UUID) (Submission, error)
	CreateSubmission(ctx context.Context, sub Submission) (Submission, error)
	UpdateSubmission(ctx context.Context, sub Submission) (Submission, error)
	UpdateSubmissionOverride(ctx context.Context, activityID, submissionID uuid.UUID, override *float64, feedback *string, gradedAt *time.Time) (Submission, error)
	UpdateSubmissionComputedGrade(ctx context.Context, activityID, submissionID uuid.UUID, computed *float64, gradedAt time.Time) error

	CreateAssessment(ctx context.Context, a Assessment) (Assessment, bool, error)
	LockAssessment(ctx context.Context, activityID, assessmentID uuid.UUID) (Assessment, error)
	DeletePendingAssessment(ctx context.Context, activityID, assessmentID uuid.UUID) (bool, error)
	SubmitAssessment(ctx context.Context, activityID, assessmentID uuid.UUID, feedback string, totalScore float64, submittedAt time.Time) (Assessment, error)
	UpdateAssessmentGradingGrade(ctx context.Context, activityID, assessmentID uuid.UUID, grade *float64, gradedAt time.Time) error
	UpdateReviewerOverrideGrade(ctx context.Context, activityID, reviewerID uuid.UUID, override *float64, gradedAt time.Time) (int64, error)
	UpsertAssessmentScore(ctx context.Context, sc AssessmentScore) (AssessmentScore, error)
}

// Store is a Querier that also opens transactions.
type Store interface {
	Querier
	InTx(ctx context.Context, fn func(Tx) error) error
}

// Activities adapts modules/activity.
type Activities interface {
	View(ctx context.Context, userID, activityID uuid.UUID) (Activity, bool, error)
	Find(ctx context.Context, activityID uuid.UUID) (Activity, error)
	AuthorizeSection(ctx context.Context, actorID, courseID, sectionID uuid.UUID) error
	AnnounceCreated(ctx context.Context, activity Activity, actorID uuid.UUID)
	AnnounceUpdated(ctx context.Context, activity Activity, actorID uuid.UUID)
}

// Roster adapts course enrolments and active student listing.
type Roster interface {
	ActivelyEnrolled(ctx context.Context, courseID, userID uuid.UUID) (bool, error)
	ListActiveStudentIDs(ctx context.Context, courseID uuid.UUID) ([]uuid.UUID, error)
}

// CourseLimits reads per-course upload limits.
type CourseLimits interface {
	CourseMaxUploadBytes(ctx context.Context, courseID uuid.UUID) (int64, error)
}

// Directory resolves user summaries from modules/iam.
type Directory interface {
	People(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Person, error)
}

// FileStore abstracts object storage for submission attachments.
type FileStore interface {
	Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) (storage.ObjectInfo, error)
	Delete(ctx context.Context, key string) error
	SignDownloadURL(key, filename string, ttl time.Duration) (string, error)
}

// Publisher dispatches domain events after transaction commit.
type Publisher interface {
	PublishAsync(ctx context.Context, event eventbus.Event) error
}

// Bus is the eventbus subscription contract used for recycle-bin restore.
type Bus interface {
	Subscribe(name string, handler eventbus.Handler) (unsubscribe func())
}

// Dependencies wires a workshop Service.
type Dependencies struct {
	Store        Store
	Activities   Activities
	Roster       Roster
	CourseLimits CourseLimits
	Directory    Directory
	Files        FileStore
	Publisher    Publisher
	Logger       *slog.Logger
}

// Service implements all workshop business rules, phase transitions,
// allocations, anonymous peer assessment, grading, and dual gradebook events.
type Service struct {
	store      Store
	activities Activities
	roster     Roster
	limits     CourseLimits
	directory  Directory
	files      FileStore
	publisher  Publisher
	logger     *slog.Logger
	now        func() time.Time
	randIntn   func(int) int
}

// NewService constructs a Service.
func NewService(deps Dependencies) *Service {
	logger := deps.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Service{
		store:      deps.Store,
		activities: deps.Activities,
		roster:     deps.Roster,
		limits:     deps.CourseLimits,
		directory:  deps.Directory,
		files:      deps.Files,
		publisher:  deps.Publisher,
		logger:     logger,
		now:        time.Now,
		randIntn:   cryptoIntn,
	}
}

type access struct {
	activity Activity
	settings Settings
	manage   bool
	enrolled bool
}

func (s *Service) read(ctx context.Context, userID, activityID uuid.UUID) (access, error) {
	act, manage, err := s.activities.View(ctx, userID, activityID)
	if err != nil {
		return access{}, err
	}
	if act.Kind != KindWorkshop {
		return access{}, fmt.Errorf("not a workshop: %w", apperr.ErrNotFound)
	}
	settings, err := s.store.GetSettings(ctx, activityID)
	if err != nil {
		return access{}, err
	}
	var enrolled bool
	if !manage {
		if enrolled, err = s.roster.ActivelyEnrolled(ctx, act.CourseID, userID); err != nil {
			return access{}, err
		}
	}
	return access{activity: act, settings: settings, manage: manage, enrolled: enrolled}, nil
}

func (s *Service) manageOnly(ctx context.Context, userID, activityID uuid.UUID) (access, error) {
	found, err := s.read(ctx, userID, activityID)
	if err != nil {
		return access{}, err
	}
	if !found.manage {
		return access{}, apperr.ErrForbidden
	}
	return found, nil
}

func (s *Service) courseMaxUploadBytes(ctx context.Context, courseID uuid.UUID) (int64, error) {
	if s.limits == nil {
		return MaxFileSizeLimit, nil
	}
	limit, err := s.limits.CourseMaxUploadBytes(ctx, courseID)
	if err != nil {
		return 0, err
	}
	if limit <= 0 || limit > MaxFileSizeLimit {
		return MaxFileSizeLimit, nil
	}
	return limit, nil
}

func (s *Service) publish(ctx context.Context, event eventbus.Event) {
	if s.publisher == nil {
		return
	}
	if err := s.publisher.PublishAsync(ctx, event); err != nil {
		s.logger.WarnContext(ctx, "workshop publish event failed",
			slog.String("event", event.EventName()), slog.Any("error", err))
	}
}

func (s *Service) signAttachment(sub Submission) (*Attachment, error) {
	if sub.AttachmentKey == nil || sub.AttachmentName == nil || s.files == nil {
		return nil, nil
	}
	url, err := s.files.SignDownloadURL(*sub.AttachmentKey, *sub.AttachmentName, DownloadTTL)
	if err != nil {
		return nil, err
	}
	var size int64
	if sub.AttachmentSize != nil {
		size = *sub.AttachmentSize
	}
	mime := "application/octet-stream"
	if sub.AttachmentMime != nil && *sub.AttachmentMime != "" {
		mime = *sub.AttachmentMime
	}
	return &Attachment{
		FileName:          *sub.AttachmentName,
		FileSize:          size,
		MimeType:          mime,
		DownloadURL:       url,
		DownloadExpiresAt: s.now().Add(DownloadTTL).UTC(),
	}, nil
}

func (s *Service) deleteFile(ctx context.Context, key, reason string) {
	if s.files == nil || key == "" {
		return
	}
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
	defer cancel()
	if err := s.files.Delete(cleanupCtx, key); err != nil {
		s.logger.ErrorContext(ctx, reason, slog.String("storage_key", key), slog.Any("error", err))
	}
}

func (s *Service) markCriteriaLocked(ctx context.Context, criteria []Criterion) ([]Criterion, error) {
	if len(criteria) == 0 {
		return criteria, nil
	}
	out := make([]Criterion, len(criteria))
	for i, c := range criteria {
		locked, err := s.store.CriterionHasScores(ctx, c.ID)
		if err != nil {
			return nil, err
		}
		c.Locked = locked
		out[i] = c
	}
	return out, nil
}

// ---- Workshop CRUD & Phase ----

// CreateWorkshop creates a workshop activity and its initial settings in setup
// phase, then announces WorkshopCreated so the gradebook provisions both
// submission and assessment grade items.
func (s *Service) CreateWorkshop(ctx context.Context, actorID, courseID, sectionID uuid.UUID, input NewWorkshop) (Detail, error) {
	if err := s.activities.AuthorizeSection(ctx, actorID, courseID, sectionID); err != nil {
		return Detail{}, fmt.Errorf("workshop.CreateWorkshop: %w", err)
	}
	title, err := checkTitle(input.Title)
	if err != nil {
		return Detail{}, err
	}
	summary, err := checkProse("summary", input.Summary, MaxDescriptionLen)
	if err != nil {
		return Detail{}, err
	}
	instructions, err := sanitizeWorkshopHTML("instructions_html", input.InstructionsHTML, MaxInstructionsLen)
	if err != nil {
		return Detail{}, err
	}
	assessmentInstructions, err := sanitizeWorkshopHTML("assessment_instructions_html", input.AssessmentInstructionsHTML, MaxInstructionsLen)
	if err != nil {
		return Detail{}, err
	}

	settings := Settings{
		Phase:                      PhaseSetup,
		SubmissionMaxScore:         DefaultSubmissionMaxScore,
		AssessmentMaxScore:         DefaultAssessmentMaxScore,
		PeersPerSubmission:         DefaultPeersPerSubmission,
		AllowLateSubmissions:       false,
		AnonymousPeerReview:        true,
		SubmissionStartAt:          normalizeTime(input.SubmissionStartAt),
		SubmissionEndAt:            normalizeTime(input.SubmissionEndAt),
		AssessmentStartAt:          normalizeTime(input.AssessmentStartAt),
		AssessmentEndAt:            normalizeTime(input.AssessmentEndAt),
		InstructionsHTML:           instructions,
		AssessmentInstructionsHTML: assessmentInstructions,
	}
	if input.SubmissionMaxScore != nil {
		settings.SubmissionMaxScore = *input.SubmissionMaxScore
	}
	if input.AssessmentMaxScore != nil {
		settings.AssessmentMaxScore = *input.AssessmentMaxScore
	}
	if input.PeersPerSubmission != nil {
		settings.PeersPerSubmission = *input.PeersPerSubmission
	}
	if input.AllowLateSubmissions != nil {
		settings.AllowLateSubmissions = *input.AllowLateSubmissions
	}
	if input.AnonymousPeerReview != nil {
		settings.AnonymousPeerReview = *input.AnonymousPeerReview
	}
	if err = validateSettings(settings); err != nil {
		return Detail{}, err
	}

	actID, err := uuid.NewV7()
	if err != nil {
		return Detail{}, fmt.Errorf("workshop.CreateWorkshop: %w", err)
	}
	settings.ActivityID = actID

	var createdAct Activity
	var createdSettings Settings
	err = s.store.InTx(ctx, func(tx Tx) error {
		var txErr error
		createdAct, txErr = tx.CreateActivity(ctx, Activity{
			ID:        actID,
			CourseID:  courseID,
			SectionID: sectionID,
			Kind:      KindWorkshop,
			Title:     title,
			Summary:   summary,
			IsVisible: input.IsVisible,
			CreatedBy: actorID,
		})
		if txErr != nil {
			return txErr
		}
		createdSettings, txErr = tx.CreateSettings(ctx, settings)
		return txErr
	})
	if err != nil {
		return Detail{}, fmt.Errorf("workshop.CreateWorkshop: %w", err)
	}

	s.activities.AnnounceCreated(ctx, createdAct, actorID)
	s.publish(ctx, WorkshopCreated{
		CourseID:           createdAct.CourseID,
		ActivityID:         createdAct.ID,
		Title:              createdAct.Title,
		SubmissionMaxScore: createdSettings.SubmissionMaxScore,
		AssessmentMaxScore: createdSettings.AssessmentMaxScore,
		OccurredAt:         s.now().UTC(),
	})

	return s.buildDetail(ctx, access{activity: createdAct, settings: createdSettings, manage: true}, actorID)
}

// GetWorkshop returns the full workshop state tailored to the caller's role.
func (s *Service) GetWorkshop(ctx context.Context, userID, activityID uuid.UUID) (Detail, error) {
	found, err := s.read(ctx, userID, activityID)
	if err != nil {
		return Detail{}, fmt.Errorf("workshop.GetWorkshop: %w", err)
	}
	return s.buildDetail(ctx, found, userID)
}

// UpdateWorkshop updates base activity fields and workshop settings.
func (s *Service) UpdateWorkshop(ctx context.Context, actorID, activityID uuid.UUID, changes WorkshopChanges) (Detail, error) {
	found, err := s.manageOnly(ctx, actorID, activityID)
	if err != nil {
		return Detail{}, fmt.Errorf("workshop.UpdateWorkshop: %w", err)
	}

	var nextTitle *string
	if changes.Activity.Title != nil {
		checked, titleErr := checkTitle(*changes.Activity.Title)
		if titleErr != nil {
			return Detail{}, titleErr
		}
		nextTitle = &checked
	}
	var nextSummary *string
	if changes.Activity.Summary != nil {
		checked, sumErr := checkProse("summary", *changes.Activity.Summary, MaxDescriptionLen)
		if sumErr != nil {
			return Detail{}, sumErr
		}
		nextSummary = &checked
	}
	var nextInstructions *string
	if changes.InstructionsHTML != nil {
		sanitized, htmlErr := sanitizeWorkshopHTML("instructions_html", *changes.InstructionsHTML, MaxInstructionsLen)
		if htmlErr != nil {
			return Detail{}, htmlErr
		}
		nextInstructions = &sanitized
	}
	var nextAssessmentInstructions *string
	if changes.AssessmentInstructionsHTML != nil {
		sanitized, htmlErr := sanitizeWorkshopHTML("assessment_instructions_html", *changes.AssessmentInstructionsHTML, MaxInstructionsLen)
		if htmlErr != nil {
			return Detail{}, htmlErr
		}
		nextAssessmentInstructions = &sanitized
	}

	var updatedAct Activity
	var updatedSettings Settings
	var prevSubMax, prevAssMax float64

	err = s.store.InTx(ctx, func(tx Tx) error {
		locked, txErr := tx.LockSettings(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		prevSubMax = locked.SubmissionMaxScore
		prevAssMax = locked.AssessmentMaxScore

		if changes.SubmissionMaxScore != nil {
			locked.SubmissionMaxScore = *changes.SubmissionMaxScore
		}
		if changes.AssessmentMaxScore != nil {
			locked.AssessmentMaxScore = *changes.AssessmentMaxScore
		}
		if changes.PeersPerSubmission != nil {
			locked.PeersPerSubmission = *changes.PeersPerSubmission
		}
		if changes.AllowLateSubmissions != nil {
			locked.AllowLateSubmissions = *changes.AllowLateSubmissions
		}
		if changes.AnonymousPeerReview != nil {
			locked.AnonymousPeerReview = *changes.AnonymousPeerReview
		}
		if changes.SubmissionStartAt.Set {
			locked.SubmissionStartAt = normalizeTime(changes.SubmissionStartAt.Value)
		}
		if changes.SubmissionEndAt.Set {
			locked.SubmissionEndAt = normalizeTime(changes.SubmissionEndAt.Value)
		}
		if changes.AssessmentStartAt.Set {
			locked.AssessmentStartAt = normalizeTime(changes.AssessmentStartAt.Value)
		}
		if changes.AssessmentEndAt.Set {
			locked.AssessmentEndAt = normalizeTime(changes.AssessmentEndAt.Value)
		}
		if nextInstructions != nil {
			locked.InstructionsHTML = *nextInstructions
		}
		if nextAssessmentInstructions != nil {
			locked.AssessmentInstructionsHTML = *nextAssessmentInstructions
		}
		if txErr = validateSettings(locked); txErr != nil {
			return txErr
		}

		updatedAct = found.activity
		if nextTitle != nil || nextSummary != nil || changes.Activity.IsVisible != nil {
			updatedAct, txErr = tx.UpdateActivity(ctx, activityID, ActivityChanges{
				Title:     nextTitle,
				Summary:   nextSummary,
				IsVisible: changes.Activity.IsVisible,
			})
			if txErr != nil {
				return txErr
			}
		}
		updatedSettings, txErr = tx.UpdateSettings(ctx, locked)
		return txErr
	})
	if err != nil {
		return Detail{}, fmt.Errorf("workshop.UpdateWorkshop: %w", err)
	}

	s.activities.AnnounceUpdated(ctx, updatedAct, actorID)
	if updatedAct.Title != found.activity.Title ||
		updatedSettings.SubmissionMaxScore != prevSubMax ||
		updatedSettings.AssessmentMaxScore != prevAssMax {
		s.publish(ctx, WorkshopUpdated{
			CourseID:                   updatedAct.CourseID,
			ActivityID:                 updatedAct.ID,
			Title:                      updatedAct.Title,
			PreviousSubmissionMaxScore: prevSubMax,
			SubmissionMaxScore:         updatedSettings.SubmissionMaxScore,
			PreviousAssessmentMaxScore: prevAssMax,
			AssessmentMaxScore:         updatedSettings.AssessmentMaxScore,
			OccurredAt:                 s.now().UTC(),
		})
	}

	return s.buildDetail(ctx, access{activity: updatedAct, settings: updatedSettings, manage: true}, actorID)
}

// SetPhase transitions the workshop to targetPhase after checking prerequisites.
func (s *Service) SetPhase(ctx context.Context, actorID, activityID uuid.UUID, targetPhase string) (Detail, error) {
	found, err := s.manageOnly(ctx, actorID, activityID)
	if err != nil {
		return Detail{}, fmt.Errorf("workshop.SetPhase: %w", err)
	}
	if err = checkPhase(targetPhase); err != nil {
		return Detail{}, err
	}

	var updated Settings
	err = s.store.InTx(ctx, func(tx Tx) error {
		if _, txErr := tx.LockSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		criteriaCount, txErr := tx.CountCriteria(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		if txErr = validatePhaseTransition(targetPhase, criteriaCount); txErr != nil {
			return txErr
		}
		updated, txErr = tx.UpdatePhase(ctx, activityID, targetPhase)
		return txErr
	})
	if err != nil {
		return Detail{}, fmt.Errorf("workshop.SetPhase: %w", err)
	}

	found.settings = updated
	return s.buildDetail(ctx, found, actorID)
}

// ---- Rubric Criteria ----

// CreateCriterion appends one rubric criterion to the workshop.
func (s *Service) CreateCriterion(ctx context.Context, actorID, activityID uuid.UUID, input CriterionInput) (Criterion, error) {
	if _, err := s.manageOnly(ctx, actorID, activityID); err != nil {
		return Criterion{}, fmt.Errorf("workshop.CreateCriterion: %w", err)
	}
	normalized, err := validateCriterionInput(input)
	if err != nil {
		return Criterion{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Criterion{}, fmt.Errorf("workshop.CreateCriterion: %w", err)
	}
	normalized.ID = id
	normalized.ActivityID = activityID

	var created Criterion
	err = s.store.InTx(ctx, func(tx Tx) error {
		if _, txErr := tx.LockSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		count, txErr := tx.CountCriteria(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		if count >= MaxCriteriaCount {
			return apperr.Invalid("criteria", "cannot exceed 50 criteria per workshop")
		}
		hasSubmitted, txErr := tx.HasSubmittedAssessments(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		if hasSubmitted {
			return apperr.Conflict(CodeCriterionLocked, "cannot add criteria after peer assessments have been submitted")
		}
		created, txErr = tx.CreateCriterion(ctx, normalized)
		return txErr
	})
	if err != nil {
		return Criterion{}, fmt.Errorf("workshop.CreateCriterion: %w", err)
	}
	return created, nil
}

// UpdateCriterion updates one rubric criterion. Modifying max_points or weight
// after peer assessment scores exist is rejected with 409 workshop_criterion_locked.
func (s *Service) UpdateCriterion(ctx context.Context, actorID, activityID, criterionID uuid.UUID, input CriterionInput) (Criterion, error) {
	if _, err := s.manageOnly(ctx, actorID, activityID); err != nil {
		return Criterion{}, fmt.Errorf("workshop.UpdateCriterion: %w", err)
	}
	normalized, err := validateCriterionInput(input)
	if err != nil {
		return Criterion{}, err
	}

	var updated Criterion
	var locked bool
	err = s.store.InTx(ctx, func(tx Tx) error {
		if _, txErr := tx.LockSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		existing, txErr := tx.GetCriterion(ctx, activityID, criterionID)
		if txErr != nil {
			return txErr
		}
		locked, txErr = tx.CriterionHasScores(ctx, criterionID)
		if txErr != nil {
			return txErr
		}
		if locked && (existing.MaxPoints != normalized.MaxPoints || existing.Weight != normalized.Weight) {
			return apperr.Conflict(CodeCriterionLocked,
				"cannot change max_points or weight of a criterion that already has assessment scores")
		}
		normalized.ID = criterionID
		normalized.ActivityID = activityID
		updated, txErr = tx.UpdateCriterion(ctx, normalized)
		return txErr
	})
	if err != nil {
		return Criterion{}, fmt.Errorf("workshop.UpdateCriterion: %w", err)
	}
	updated.Locked = locked
	return updated, nil
}

// DeleteCriterion deletes a rubric criterion unless peer assessment scores
// reference it (409 workshop_criterion_locked).
func (s *Service) DeleteCriterion(ctx context.Context, actorID, activityID, criterionID uuid.UUID) error {
	if _, err := s.manageOnly(ctx, actorID, activityID); err != nil {
		return fmt.Errorf("workshop.DeleteCriterion: %w", err)
	}
	return s.store.InTx(ctx, func(tx Tx) error {
		if _, txErr := tx.LockSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		if _, txErr := tx.GetCriterion(ctx, activityID, criterionID); txErr != nil {
			return txErr
		}
		locked, txErr := tx.CriterionHasScores(ctx, criterionID)
		if txErr != nil {
			return txErr
		}
		if locked {
			return apperr.Conflict(CodeCriterionLocked,
				"cannot delete a criterion that already has assessment scores")
		}
		return tx.DeleteCriterion(ctx, activityID, criterionID)
	})
}

// ReorderCriteria sets the display order of all criteria in a workshop.
func (s *Service) ReorderCriteria(ctx context.Context, actorID, activityID uuid.UUID, ids []uuid.UUID) ([]Criterion, error) {
	if _, err := s.manageOnly(ctx, actorID, activityID); err != nil {
		return nil, fmt.Errorf("workshop.ReorderCriteria: %w", err)
	}
	var ordered []Criterion
	err := s.store.InTx(ctx, func(tx Tx) error {
		if _, txErr := tx.LockSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		existing, txErr := tx.ListCriteria(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		if len(ids) != len(existing) {
			return apperr.Invalid("criterion_ids", "must include every criterion of this workshop exactly once")
		}
		known := make(map[uuid.UUID]bool, len(existing))
		for _, c := range existing {
			known[c.ID] = true
		}
		seen := make(map[uuid.UUID]bool, len(ids))
		for _, id := range ids {
			if !known[id] || seen[id] {
				return apperr.Invalid("criterion_ids", "must include every criterion of this workshop exactly once")
			}
			seen[id] = true
		}
		if len(ids) > 0 {
			if txErr = tx.ReorderCriteria(ctx, activityID, ids); txErr != nil {
				return txErr
			}
		}
		ordered, txErr = tx.ListCriteria(ctx, activityID)
		return txErr
	})
	if err != nil {
		return nil, fmt.Errorf("workshop.ReorderCriteria: %w", err)
	}
	return s.markCriteriaLocked(ctx, ordered)
}

// ---- Submissions ----

// CheckSubmission verifies authorization and submission phase/window before
// parsing a large multipart upload body.
func (s *Service) CheckSubmission(ctx context.Context, userID, activityID uuid.UUID) error {
	found, err := s.read(ctx, userID, activityID)
	if err != nil {
		return fmt.Errorf("workshop.CheckSubmission: %w", err)
	}
	if found.manage || !found.enrolled {
		return apperr.ErrForbidden
	}
	return checkSubmissionOpen(found.settings, s.now())
}

// UpsertSubmission creates or updates the caller's single workshop submission
// with sanitized HTML and an optional attachment obeying course max_upload_bytes.
func (s *Service) UpsertSubmission(ctx context.Context, userID, activityID uuid.UUID, input SubmissionInput) (SubmissionView, error) {
	found, err := s.read(ctx, userID, activityID)
	if err != nil {
		return SubmissionView{}, fmt.Errorf("workshop.UpsertSubmission: %w", err)
	}
	if found.manage || !found.enrolled {
		return SubmissionView{}, apperr.ErrForbidden
	}
	if err = checkSubmissionOpen(found.settings, s.now()); err != nil {
		return SubmissionView{}, err
	}

	title, err := checkTitle(input.Title)
	if err != nil {
		return SubmissionView{}, err
	}
	contentHTML, err := sanitizeWorkshopHTML("content_html", input.ContentHTML, MaxSubmissionHTMLLen)
	if err != nil {
		return SubmissionView{}, err
	}

	var uploadedKey, uploadedName, uploadedMime *string
	var uploadedSize *int64
	if input.File != nil {
		if s.files == nil {
			return SubmissionView{}, errors.New("workshop.UpsertSubmission: file store not configured")
		}
		courseLimit, limitErr := s.courseMaxUploadBytes(ctx, found.activity.CourseID)
		if limitErr != nil {
			return SubmissionView{}, fmt.Errorf("workshop.UpsertSubmission: %w", limitErr)
		}
		if input.File.Size > courseLimit {
			return SubmissionView{}, apperr.Invalid("file", "is larger than this course allows")
		}
		filename := storage.SanitizeFilename(input.File.FileName)
		if filename == "" {
			return SubmissionView{}, apperr.Invalid("file", "needs a file name")
		}
		// Keep authorID out of storage keys so signed download URLs never leak
		// identity during anonymous peer review.
		key := fmt.Sprintf("courses/%s/workshops/%s/submissions/%s",
			found.activity.CourseID, found.activity.ID, uuid.NewString())
		contentType := storage.ContentType(input.File.ContentType, filename)
		if _, putErr := s.files.Put(ctx, key, input.File.Content, input.File.Size, contentType); putErr != nil {
			return SubmissionView{}, fmt.Errorf("workshop.UpsertSubmission: %w", putErr)
		}
		size := input.File.Size
		uploadedKey, uploadedName, uploadedMime, uploadedSize = &key, &filename, &contentType, &size
	}

	var saved Submission
	var replacedKey *string
	committing := false
	err = s.store.InTx(ctx, func(tx Tx) error {
		if txErr := tx.LockSubmissionSlot(ctx, activityID, userID); txErr != nil {
			return txErr
		}
		lockedSettings, txErr := tx.ShareSettings(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		now := s.now().UTC().Truncate(time.Microsecond)
		if txErr = checkSubmissionOpen(lockedSettings, now); txErr != nil {
			return txErr
		}

		existing, getErr := tx.GetSubmissionByAuthor(ctx, activityID, userID)
		if getErr != nil && !errors.Is(getErr, apperr.ErrNotFound) {
			return getErr
		}

		if errors.Is(getErr, apperr.ErrNotFound) {
			subID, idErr := uuid.NewV7()
			if idErr != nil {
				return idErr
			}
			saved, txErr = tx.CreateSubmission(ctx, Submission{
				ID:             subID,
				ActivityID:     activityID,
				AuthorID:       userID,
				Title:          title,
				ContentHTML:    contentHTML,
				AttachmentKey:  uploadedKey,
				AttachmentName: uploadedName,
				AttachmentSize: uploadedSize,
				AttachmentMime: uploadedMime,
				SubmittedAt:    now,
			})
			committing = txErr == nil
			return txErr
		}

		next := existing
		next.Title = title
		next.ContentHTML = contentHTML
		next.SubmittedAt = now
		switch {
		case uploadedKey != nil:
			replacedKey = existing.AttachmentKey
			next.AttachmentKey = uploadedKey
			next.AttachmentName = uploadedName
			next.AttachmentSize = uploadedSize
			next.AttachmentMime = uploadedMime
		case input.RemoveAttachment:
			replacedKey = existing.AttachmentKey
			next.AttachmentKey = nil
			next.AttachmentName = nil
			next.AttachmentSize = nil
			next.AttachmentMime = nil
		}
		saved, txErr = tx.UpdateSubmission(ctx, next)
		committing = txErr == nil
		return txErr
	})
	if err != nil {
		if uploadedKey != nil {
			s.discardUpload(ctx, activityID, userID, *uploadedKey, committing)
		}
		return SubmissionView{}, fmt.Errorf("workshop.UpsertSubmission: %w", err)
	}
	if replacedKey != nil {
		s.deleteFile(ctx, *replacedKey, "replaced workshop attachment left behind")
	}

	s.publish(ctx, SubmissionSubmitted{
		CourseID:     found.activity.CourseID,
		ActivityID:   activityID,
		SubmissionID: saved.ID,
		AuthorID:     userID,
		SubmittedAt:  saved.SubmittedAt,
	})

	att, err := s.signAttachment(saved)
	if err != nil {
		return SubmissionView{}, fmt.Errorf("workshop.UpsertSubmission: %w", err)
	}
	people, err := s.directory.People(ctx, []uuid.UUID{userID})
	if err != nil {
		return SubmissionView{}, fmt.Errorf("workshop.UpsertSubmission: %w", err)
	}
	var author *Person
	if p, ok := people[userID]; ok {
		author = &p
	}
	return SubmissionView{
		Submission: saved,
		Author:     author,
		Attachment: att,
	}, nil
}

func (s *Service) discardUpload(ctx context.Context, activityID, authorID uuid.UUID, key string, committing bool) {
	if committing {
		lookupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cleanupTimeout)
		defer cancel()
		stored, err := s.store.GetSubmissionByAuthor(lookupCtx, activityID, authorID)
		if err == nil && stored.AttachmentKey != nil && *stored.AttachmentKey == key {
			return
		}
		if err != nil && !errors.Is(err, apperr.ErrNotFound) {
			s.logger.ErrorContext(ctx, "keeping workshop upload after uncertain commit",
				slog.String("storage_key", key), slog.Any("error", err))
			return
		}
	}
	s.deleteFile(ctx, key, "orphaned workshop attachment")
}

// ListSubmissions lists all submissions in the workshop for instructors.
func (s *Service) ListSubmissions(ctx context.Context, actorID, activityID uuid.UUID) ([]SubmissionView, error) {
	if _, err := s.manageOnly(ctx, actorID, activityID); err != nil {
		return nil, fmt.Errorf("workshop.ListSubmissions: %w", err)
	}
	subs, err := s.store.ListSubmissions(ctx, activityID)
	if err != nil {
		return nil, fmt.Errorf("workshop.ListSubmissions: %w", err)
	}
	assessments, err := s.store.ListAssessments(ctx, activityID)
	if err != nil {
		return nil, fmt.Errorf("workshop.ListSubmissions: %w", err)
	}
	return s.decorateSubmissions(ctx, subs, assessments)
}

// GetSubmission returns one submission with its rubric and assessments.
// Instructors see full reviewer identities; authors only see assessments once
// in grading/closed phase and anonymized when anonymous_peer_review is true.
func (s *Service) GetSubmission(ctx context.Context, userID, activityID, submissionID uuid.UUID) (SubmissionDetail, error) {
	found, err := s.read(ctx, userID, activityID)
	if err != nil {
		return SubmissionDetail{}, fmt.Errorf("workshop.GetSubmission: %w", err)
	}
	sub, err := s.store.GetSubmission(ctx, activityID, submissionID)
	if err != nil {
		return SubmissionDetail{}, fmt.Errorf("workshop.GetSubmission: %w", err)
	}
	if !found.manage && sub.AuthorID != userID {
		return SubmissionDetail{}, apperr.ErrForbidden
	}

	criteria, err := s.store.ListCriteria(ctx, activityID)
	if err != nil {
		return SubmissionDetail{}, fmt.Errorf("workshop.GetSubmission: %w", err)
	}
	criteria, err = s.markCriteriaLocked(ctx, criteria)
	if err != nil {
		return SubmissionDetail{}, fmt.Errorf("workshop.GetSubmission: %w", err)
	}
	assessments, err := s.store.ListAssessmentsBySubmission(ctx, activityID, submissionID)
	if err != nil {
		return SubmissionDetail{}, fmt.Errorf("workshop.GetSubmission: %w", err)
	}
	allScores, err := s.store.ListAllAssessmentScores(ctx, activityID)
	if err != nil {
		return SubmissionDetail{}, fmt.Errorf("workshop.GetSubmission: %w", err)
	}
	scoresByAssessment := groupScoresByAssessment(allScores)

	// Decide which people we actually look up so anonymous reviewers are never
	// even resolved for non-managers.
	lookupIDs := []uuid.UUID{sub.AuthorID}
	revealFeedback := found.manage || found.settings.Phase == PhaseGrading || found.settings.Phase == PhaseClosed
	revealReviewers := found.manage || !found.settings.AnonymousPeerReview
	if revealFeedback && revealReviewers {
		for _, a := range assessments {
			lookupIDs = append(lookupIDs, a.ReviewerID)
		}
	}
	people, err := s.directory.People(ctx, lookupIDs)
	if err != nil {
		return SubmissionDetail{}, fmt.Errorf("workshop.GetSubmission: %w", err)
	}
	att, err := s.signAttachment(sub)
	if err != nil {
		return SubmissionDetail{}, fmt.Errorf("workshop.GetSubmission: %w", err)
	}

	var author *Person
	if p, ok := people[sub.AuthorID]; ok {
		author = &p
	}

	receivedCount := 0
	var summaries []AssessmentSummary
	for _, a := range assessments {
		if a.Status == StatusAssessmentSubmitted {
			receivedCount++
		}
		if !revealFeedback {
			continue
		}
		if !found.manage && a.Status != StatusAssessmentSubmitted {
			continue
		}
		summary := AssessmentSummary{
			Assessment:      a,
			SubmissionTitle: sub.Title,
			Scores:          scoresByAssessment[a.ID],
		}
		if revealReviewers {
			if p, ok := people[a.ReviewerID]; ok {
				summary.Reviewer = &p
			}
		}
		summaries = append(summaries, summary)
	}
	if summaries == nil {
		summaries = []AssessmentSummary{}
	}

	return SubmissionDetail{
		Submission: SubmissionView{
			Submission:           sub,
			Author:               author,
			Attachment:           att,
			ReviewsReceivedCount: receivedCount,
			ReviewsAssignedCount: len(assessments),
		},
		Criteria:    criteria,
		Assessments: summaries,
	}, nil
}

// ---- Peer Allocation ----

// ListAllocations returns all allocations, submissions, and enrolled candidate
// reviewers for teacher management.
func (s *Service) ListAllocations(ctx context.Context, actorID, activityID uuid.UUID) (AllocationOverview, error) {
	found, err := s.manageOnly(ctx, actorID, activityID)
	if err != nil {
		return AllocationOverview{}, fmt.Errorf("workshop.ListAllocations: %w", err)
	}
	subs, err := s.store.ListSubmissions(ctx, activityID)
	if err != nil {
		return AllocationOverview{}, fmt.Errorf("workshop.ListAllocations: %w", err)
	}
	assessments, err := s.store.ListAssessments(ctx, activityID)
	if err != nil {
		return AllocationOverview{}, fmt.Errorf("workshop.ListAllocations: %w", err)
	}
	studentIDs, err := s.roster.ListActiveStudentIDs(ctx, found.activity.CourseID)
	if err != nil {
		return AllocationOverview{}, fmt.Errorf("workshop.ListAllocations: %w", err)
	}

	subViews, err := s.decorateSubmissions(ctx, subs, assessments)
	if err != nil {
		return AllocationOverview{}, fmt.Errorf("workshop.ListAllocations: %w", err)
	}
	allocViews, err := s.decorateAllocations(ctx, subs, assessments)
	if err != nil {
		return AllocationOverview{}, fmt.Errorf("workshop.ListAllocations: %w", err)
	}
	people, err := s.directory.People(ctx, studentIDs)
	if err != nil {
		return AllocationOverview{}, fmt.Errorf("workshop.ListAllocations: %w", err)
	}
	reviewers := make([]Person, 0, len(studentIDs))
	for _, id := range studentIDs {
		if p, ok := people[id]; ok {
			reviewers = append(reviewers, p)
		}
	}
	slices.SortFunc(reviewers, func(a, b Person) int {
		if c := cmp.Compare(strings.ToLower(a.FullName), strings.ToLower(b.FullName)); c != 0 {
			return c
		}
		return cmp.Compare(a.ID.String(), b.ID.String())
	})

	return AllocationOverview{
		Allocations: allocViews,
		Submissions: subViews,
		Reviewers:   reviewers,
	}, nil
}

// AutoAllocate assigns balanced peer reviewers across all submissions without
// self-reviews or duplicates.
func (s *Service) AutoAllocate(ctx context.Context, actorID, activityID uuid.UUID) (AutoAllocateResult, error) {
	if _, err := s.manageOnly(ctx, actorID, activityID); err != nil {
		return AutoAllocateResult{}, fmt.Errorf("workshop.AutoAllocate: %w", err)
	}

	var subs []Submission
	var allAssessments []Assessment
	createdCount := 0

	err := s.store.InTx(ctx, func(tx Tx) error {
		lockedSettings, txErr := tx.LockSettings(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		subs, txErr = tx.ListSubmissions(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		existing, txErr := tx.ListAssessments(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		planned, txErr := planAutoAllocations(subs, existing, int(lockedSettings.PeersPerSubmission), s.randIntn)
		if txErr != nil {
			return txErr
		}
		for _, pair := range planned {
			id, idErr := uuid.NewV7()
			if idErr != nil {
				return idErr
			}
			_, inserted, createErr := tx.CreateAssessment(ctx, Assessment{
				ID:           id,
				ActivityID:   activityID,
				SubmissionID: pair.SubmissionID,
				ReviewerID:   pair.ReviewerID,
			})
			if createErr != nil {
				return createErr
			}
			if inserted {
				createdCount++
			}
		}
		allAssessments, txErr = tx.ListAssessments(ctx, activityID)
		return txErr
	})
	if err != nil {
		return AutoAllocateResult{}, fmt.Errorf("workshop.AutoAllocate: %w", err)
	}

	allocViews, err := s.decorateAllocations(ctx, subs, allAssessments)
	if err != nil {
		return AutoAllocateResult{}, fmt.Errorf("workshop.AutoAllocate: %w", err)
	}
	return AutoAllocateResult{
		CreatedCount:     createdCount,
		TotalAllocations: len(allocViews),
		Allocations:      allocViews,
	}, nil
}

// CreateAllocation manually assigns reviewerID to submissionID.
func (s *Service) CreateAllocation(ctx context.Context, actorID, activityID, submissionID, reviewerID uuid.UUID) (AllocationView, error) {
	found, err := s.manageOnly(ctx, actorID, activityID)
	if err != nil {
		return AllocationView{}, fmt.Errorf("workshop.CreateAllocation: %w", err)
	}
	enrolled, err := s.roster.ActivelyEnrolled(ctx, found.activity.CourseID, reviewerID)
	if err != nil {
		return AllocationView{}, fmt.Errorf("workshop.CreateAllocation: %w", err)
	}
	if !enrolled {
		return AllocationView{}, apperr.Invalid("reviewer_id", "must be an actively enrolled participant in this course")
	}

	var sub Submission
	var created Assessment
	err = s.store.InTx(ctx, func(tx Tx) error {
		if _, txErr := tx.LockSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		var txErr error
		sub, txErr = tx.GetSubmission(ctx, activityID, submissionID)
		if txErr != nil {
			return txErr
		}
		if sub.AuthorID == reviewerID {
			return apperr.Conflict(CodeSelfReview, "a participant cannot be assigned to assess their own submission")
		}
		id, idErr := uuid.NewV7()
		if idErr != nil {
			return idErr
		}
		var inserted bool
		created, inserted, txErr = tx.CreateAssessment(ctx, Assessment{
			ID:           id,
			ActivityID:   activityID,
			SubmissionID: submissionID,
			ReviewerID:   reviewerID,
		})
		if txErr != nil {
			return txErr
		}
		if !inserted {
			return apperr.Conflict(CodeAllocationExists, "this reviewer is already assigned to this submission")
		}
		return nil
	})
	if err != nil {
		return AllocationView{}, fmt.Errorf("workshop.CreateAllocation: %w", err)
	}

	views, err := s.decorateAllocations(ctx, []Submission{sub}, []Assessment{created})
	if err != nil {
		return AllocationView{}, fmt.Errorf("workshop.CreateAllocation: %w", err)
	}
	return views[0], nil
}

// DeleteAllocation removes a pending allocation; already-submitted assessments
// are protected with 409 workshop_assessment_submitted.
func (s *Service) DeleteAllocation(ctx context.Context, actorID, activityID, allocationID uuid.UUID) error {
	if _, err := s.manageOnly(ctx, actorID, activityID); err != nil {
		return fmt.Errorf("workshop.DeleteAllocation: %w", err)
	}
	return s.store.InTx(ctx, func(tx Tx) error {
		if _, txErr := tx.LockSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		existing, txErr := tx.GetAssessment(ctx, activityID, allocationID)
		if txErr != nil {
			return txErr
		}
		if existing.Status == StatusAssessmentSubmitted {
			return apperr.Conflict(CodeAssessmentSubmitted,
				"cannot remove an allocation whose assessment has already been submitted")
		}
		deleted, txErr := tx.DeletePendingAssessment(ctx, activityID, allocationID)
		if txErr != nil {
			return txErr
		}
		if !deleted {
			return apperr.Conflict(CodeAssessmentSubmitted,
				"cannot remove an allocation whose assessment has already been submitted")
		}
		return nil
	})
}

// ---- Peer Assessment ----

// GetAssessment returns an allocated assessment and target peer submission.
// Author identity is omitted when anonymous_peer_review is true and caller is
// not an instructor.
func (s *Service) GetAssessment(ctx context.Context, userID, activityID, assessmentID uuid.UUID) (AssessmentDetail, error) {
	found, err := s.read(ctx, userID, activityID)
	if err != nil {
		return AssessmentDetail{}, fmt.Errorf("workshop.GetAssessment: %w", err)
	}
	assessment, err := s.store.GetAssessment(ctx, activityID, assessmentID)
	if err != nil {
		return AssessmentDetail{}, fmt.Errorf("workshop.GetAssessment: %w", err)
	}
	if !found.manage && assessment.ReviewerID != userID {
		return AssessmentDetail{}, apperr.ErrForbidden
	}
	return s.buildAssessmentDetail(ctx, found, userID, assessment)
}

// SubmitAssessment records rubric scores and overall feedback for an allocated
// peer submission during the assessment phase.
func (s *Service) SubmitAssessment(ctx context.Context, userID, activityID, assessmentID uuid.UUID, input SubmitAssessmentInput) (AssessmentDetail, error) {
	found, err := s.read(ctx, userID, activityID)
	if err != nil {
		return AssessmentDetail{}, fmt.Errorf("workshop.SubmitAssessment: %w", err)
	}
	feedback, err := checkProse("overall_feedback", input.OverallFeedback, MaxFeedbackLen)
	if err != nil {
		return AssessmentDetail{}, err
	}

	var saved Assessment
	allCompleted := false

	err = s.store.InTx(ctx, func(tx Tx) error {
		lockedSettings, txErr := tx.ShareSettings(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		now := s.now().UTC().Truncate(time.Microsecond)
		if txErr = checkAssessmentOpen(lockedSettings, now); txErr != nil {
			return txErr
		}
		assessment, txErr := tx.LockAssessment(ctx, activityID, assessmentID)
		if txErr != nil {
			return txErr
		}
		if assessment.ReviewerID != userID {
			return apperr.ErrForbidden
		}
		criteria, txErr := tx.ListCriteria(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		normalizedScores, totalScore, txErr := validateAndScoreAssessment(criteria, input.Scores, lockedSettings.SubmissionMaxScore)
		if txErr != nil {
			return txErr
		}
		for _, sc := range normalizedScores {
			scID, idErr := uuid.NewV7()
			if idErr != nil {
				return idErr
			}
			sc.ID = scID
			sc.AssessmentID = assessmentID
			if _, txErr = tx.UpsertAssessmentScore(ctx, sc); txErr != nil {
				return txErr
			}
		}
		saved, txErr = tx.SubmitAssessment(ctx, activityID, assessmentID, feedback, totalScore, now)
		if txErr != nil {
			return txErr
		}
		mine, txErr := tx.ListAssessmentsByReviewer(ctx, activityID, userID)
		if txErr != nil {
			return txErr
		}
		allCompleted = len(mine) > 0
		for _, item := range mine {
			if item.Status != StatusAssessmentSubmitted {
				allCompleted = false
				break
			}
		}
		return nil
	})
	if err != nil {
		return AssessmentDetail{}, fmt.Errorf("workshop.SubmitAssessment: %w", err)
	}

	submittedAt := s.now().UTC()
	if saved.SubmittedAt != nil {
		submittedAt = *saved.SubmittedAt
	}
	s.publish(ctx, AssessmentSubmitted{
		CourseID:     found.activity.CourseID,
		ActivityID:   activityID,
		AssessmentID: saved.ID,
		ReviewerID:   userID,
		AllCompleted: allCompleted,
		SubmittedAt:  submittedAt,
	})

	return s.buildAssessmentDetail(ctx, found, userID, saved)
}

// ---- Grading, Overrides, Dual Gradebook Sync & CSV Export ----

// ListGrades returns the current teacher grading table for the workshop.
func (s *Service) ListGrades(ctx context.Context, actorID, activityID uuid.UUID) (GradeReport, error) {
	found, err := s.manageOnly(ctx, actorID, activityID)
	if err != nil {
		return GradeReport{}, fmt.Errorf("workshop.ListGrades: %w", err)
	}
	return s.buildGradeReport(ctx, found)
}

// CalculateGrades computes and persists submission computed grades and
// per-assessment grading grades, then publishes dual post-commit events to
// Gradebook (workshop_submission & workshop_assessment) and Completion.
func (s *Service) CalculateGrades(ctx context.Context, actorID, activityID uuid.UUID) (GradeReport, error) {
	found, err := s.manageOnly(ctx, actorID, activityID)
	if err != nil {
		return GradeReport{}, fmt.Errorf("workshop.CalculateGrades: %w", err)
	}

	var subEvents []SubmissionGraded
	var assEvents []AssessmentGraded

	err = s.store.InTx(ctx, func(tx Tx) error {
		lockedSettings, txErr := tx.LockSettings(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		if lockedSettings.Phase != PhaseGrading && lockedSettings.Phase != PhaseClosed {
			return apperr.Conflict(CodePhaseClosed,
				"grades can only be calculated during the grading or closed phase")
		}
		criteria, txErr := tx.ListCriteria(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		subs, txErr := tx.ListSubmissions(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		assessments, txErr := tx.ListAssessments(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		allScores, txErr := tx.ListAllAssessmentScores(ctx, activityID)
		if txErr != nil {
			return txErr
		}

		calc := computeWorkshopGrades(lockedSettings, criteria, subs, assessments, allScores)
		now := s.now().UTC().Truncate(time.Microsecond)

		for _, sub := range subs {
			computed := calc.SubmissionComputed[sub.ID]
			if txErr = tx.UpdateSubmissionComputedGrade(ctx, activityID, sub.ID, computed, now); txErr != nil {
				return txErr
			}
			effective := sub.OverrideGrade
			if effective == nil {
				effective = computed
			}
			if effective != nil {
				subEvents = append(subEvents, SubmissionGraded{
					CourseID:     found.activity.CourseID,
					ActivityID:   activityID,
					SubmissionID: sub.ID,
					UserID:       sub.AuthorID,
					Title:        found.activity.Title,
					Score:        *effective,
					MaxScore:     lockedSettings.SubmissionMaxScore,
					GradedAt:     now,
				})
			}
		}

		firstAllocByReviewer := make(map[uuid.UUID]uuid.UUID)
		for _, a := range assessments {
			if _, ok := firstAllocByReviewer[a.ReviewerID]; !ok {
				firstAllocByReviewer[a.ReviewerID] = a.ID
			}
			grade := calc.AssessmentGrading[a.ID]
			if txErr = tx.UpdateAssessmentGradingGrade(ctx, activityID, a.ID, grade, now); txErr != nil {
				return txErr
			}
		}

		for reviewerID, effective := range calc.ReviewerEffective {
			if effective == nil {
				continue
			}
			assEvents = append(assEvents, AssessmentGraded{
				CourseID:   found.activity.CourseID,
				ActivityID: activityID,
				RecordID:   firstAllocByReviewer[reviewerID],
				UserID:     reviewerID,
				Title:      found.activity.Title,
				Score:      *effective,
				MaxScore:   lockedSettings.AssessmentMaxScore,
				GradedAt:   now,
			})
		}

		found.settings = lockedSettings
		return nil
	})
	if err != nil {
		return GradeReport{}, fmt.Errorf("workshop.CalculateGrades: %w", err)
	}

	// Publish all gradebook & completion events strictly after commit.
	for _, ev := range subEvents {
		s.publish(ctx, ev)
	}
	for _, ev := range assEvents {
		s.publish(ctx, ev)
	}

	return s.buildGradeReport(ctx, found)
}

// OverrideSubmissionGrade lets an instructor set or clear a submission's
// override grade and teacher feedback, publishing the updated submission grade
// to the gradebook post-commit.
func (s *Service) OverrideSubmissionGrade(ctx context.Context, actorID, activityID, submissionID uuid.UUID, input SubmissionGradeOverride) (SubmissionView, error) {
	found, err := s.manageOnly(ctx, actorID, activityID)
	if err != nil {
		return SubmissionView{}, fmt.Errorf("workshop.OverrideSubmissionGrade: %w", err)
	}

	var saved Submission
	var gradeEvent *SubmissionGraded

	err = s.store.InTx(ctx, func(tx Tx) error {
		lockedSettings, txErr := tx.ShareSettings(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		sub, txErr := tx.LockSubmission(ctx, activityID, submissionID)
		if txErr != nil {
			return txErr
		}

		nextOverride := sub.OverrideGrade
		if input.OverrideGrade.Set {
			if input.OverrideGrade.Value != nil {
				if txErr = checkRangeScore("override_grade", *input.OverrideGrade.Value, lockedSettings.SubmissionMaxScore); txErr != nil {
					return txErr
				}
				v := round2(*input.OverrideGrade.Value)
				nextOverride = &v
			} else {
				nextOverride = nil
			}
		}

		nextFeedback := sub.TeacherFeedback
		if input.TeacherFeedback.Set {
			if input.TeacherFeedback.Value != nil {
				cleaned, fErr := checkProse("teacher_feedback", *input.TeacherFeedback.Value, MaxFeedbackLen)
				if fErr != nil {
					return fErr
				}
				if cleaned == "" {
					nextFeedback = nil
				} else {
					nextFeedback = &cleaned
				}
			} else {
				nextFeedback = nil
			}
		}

		now := s.now().UTC().Truncate(time.Microsecond)
		gradedAt := sub.GradedAt
		if nextOverride != nil || sub.ComputedGrade != nil {
			gradedAt = &now
		}

		saved, txErr = tx.UpdateSubmissionOverride(ctx, activityID, submissionID, nextOverride, nextFeedback, gradedAt)
		if txErr != nil {
			return txErr
		}
		if effective := saved.EffectiveGrade(); effective != nil {
			gradeEvent = &SubmissionGraded{
				CourseID:     found.activity.CourseID,
				ActivityID:   activityID,
				SubmissionID: saved.ID,
				UserID:       saved.AuthorID,
				Title:        found.activity.Title,
				Score:        *effective,
				MaxScore:     lockedSettings.SubmissionMaxScore,
				GradedAt:     now,
			}
		}
		return nil
	})
	if err != nil {
		return SubmissionView{}, fmt.Errorf("workshop.OverrideSubmissionGrade: %w", err)
	}

	if gradeEvent != nil {
		s.publish(ctx, *gradeEvent)
	}

	assessments, err := s.store.ListAssessmentsBySubmission(ctx, activityID, submissionID)
	if err != nil {
		return SubmissionView{}, fmt.Errorf("workshop.OverrideSubmissionGrade: %w", err)
	}
	views, err := s.decorateSubmissions(ctx, []Submission{saved}, assessments)
	if err != nil {
		return SubmissionView{}, fmt.Errorf("workshop.OverrideSubmissionGrade: %w", err)
	}
	return views[0], nil
}

// OverrideAssessmentGrade lets an instructor set or clear a reviewer's
// assessment grade override and publishes the updated assessment grade to the
// gradebook post-commit.
func (s *Service) OverrideAssessmentGrade(ctx context.Context, actorID, activityID, reviewerID uuid.UUID, override OptionalFloat) (GradeRow, error) {
	found, err := s.manageOnly(ctx, actorID, activityID)
	if err != nil {
		return GradeRow{}, fmt.Errorf("workshop.OverrideAssessmentGrade: %w", err)
	}

	var gradeEvent *AssessmentGraded
	err = s.store.InTx(ctx, func(tx Tx) error {
		lockedSettings, txErr := tx.ShareSettings(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		var nextOverride *float64
		if override.Set && override.Value != nil {
			if txErr = checkRangeScore("override_grade", *override.Value, lockedSettings.AssessmentMaxScore); txErr != nil {
				return txErr
			}
			v := round2(*override.Value)
			nextOverride = &v
		}
		now := s.now().UTC().Truncate(time.Microsecond)
		affected, txErr := tx.UpdateReviewerOverrideGrade(ctx, activityID, reviewerID, nextOverride, now)
		if txErr != nil {
			return txErr
		}
		if affected == 0 {
			return apperr.ErrNotFound
		}
		allocs, txErr := tx.ListAssessmentsByReviewer(ctx, activityID, reviewerID)
		if txErr != nil {
			return txErr
		}
		_, _, effective := summarizeReviewerGrade(allocs, lockedSettings.AssessmentMaxScore)
		if effective != nil && len(allocs) > 0 {
			gradeEvent = &AssessmentGraded{
				CourseID:   found.activity.CourseID,
				ActivityID: activityID,
				RecordID:   allocs[0].ID,
				UserID:     reviewerID,
				Title:      found.activity.Title,
				Score:      *effective,
				MaxScore:   lockedSettings.AssessmentMaxScore,
				GradedAt:   now,
			}
		}
		return nil
	})
	if err != nil {
		return GradeRow{}, fmt.Errorf("workshop.OverrideAssessmentGrade: %w", err)
	}

	if gradeEvent != nil {
		s.publish(ctx, *gradeEvent)
	}

	report, err := s.buildGradeReport(ctx, found)
	if err != nil {
		return GradeRow{}, fmt.Errorf("workshop.OverrideAssessmentGrade: %w", err)
	}
	for _, row := range report.Rows {
		if row.User.ID == reviewerID {
			return row, nil
		}
	}
	return GradeRow{}, apperr.ErrNotFound
}

// ExportGradesCSV renders the workshop grade report as a formula-safe UTF-8 CSV.
func (s *Service) ExportGradesCSV(ctx context.Context, actorID, activityID uuid.UUID) (Export, error) {
	found, err := s.manageOnly(ctx, actorID, activityID)
	if err != nil {
		return Export{}, fmt.Errorf("workshop.ExportGradesCSV: %w", err)
	}
	report, err := s.buildGradeReport(ctx, found)
	if err != nil {
		return Export{}, fmt.Errorf("workshop.ExportGradesCSV: %w", err)
	}
	content, err := renderGradesCSV(report)
	if err != nil {
		return Export{}, fmt.Errorf("workshop.ExportGradesCSV: %w", err)
	}
	filename := storage.SanitizeFilename(found.activity.Title)
	if filename == "" {
		filename = "workshop"
	}
	return Export{
		Filename: filename + "-grades.csv",
		Content:  content,
	}, nil
}

// ---- Recycle Bin Restore ----

// Subscribe listens for activity.restored events to re-announce workshop dual
// gradebook items and any previously computed grades.
func (s *Service) Subscribe(bus Bus) (unsubscribe func()) {
	return bus.Subscribe(activity.EventActivityRestored, s.onActivityRestored)
}

func (s *Service) onActivityRestored(ctx context.Context, event eventbus.Event) error {
	restored, ok := event.(activity.ActivityRestored)
	if !ok {
		return fmt.Errorf("workshop: unexpected payload %T for %s", event, event.EventName())
	}
	if restored.Kind != KindWorkshop {
		return nil
	}
	act, err := s.activities.Find(ctx, restored.ActivityID)
	if err != nil {
		return fmt.Errorf("workshop.onActivityRestored: %w", err)
	}
	settings, err := s.store.GetSettings(ctx, restored.ActivityID)
	if err != nil {
		return fmt.Errorf("workshop.onActivityRestored: %w", err)
	}
	subs, err := s.store.ListSubmissions(ctx, restored.ActivityID)
	if err != nil {
		return fmt.Errorf("workshop.onActivityRestored: %w", err)
	}
	assessments, err := s.store.ListAssessments(ctx, restored.ActivityID)
	if err != nil {
		return fmt.Errorf("workshop.onActivityRestored: %w", err)
	}

	s.publish(ctx, WorkshopCreated{
		CourseID:           act.CourseID,
		ActivityID:         act.ID,
		Title:              act.Title,
		SubmissionMaxScore: settings.SubmissionMaxScore,
		AssessmentMaxScore: settings.AssessmentMaxScore,
		OccurredAt:         s.now().UTC(),
	})

	for _, sub := range subs {
		effective := sub.EffectiveGrade()
		if effective == nil {
			continue
		}
		gradedAt := sub.UpdatedAt
		if sub.GradedAt != nil {
			gradedAt = *sub.GradedAt
		}
		s.publish(ctx, SubmissionGraded{
			CourseID:     act.CourseID,
			ActivityID:   act.ID,
			SubmissionID: sub.ID,
			UserID:       sub.AuthorID,
			Title:        act.Title,
			Score:        *effective,
			MaxScore:     settings.SubmissionMaxScore,
			GradedAt:     gradedAt,
		})
	}

	allocsByReviewer := make(map[uuid.UUID][]Assessment)
	for _, a := range assessments {
		allocsByReviewer[a.ReviewerID] = append(allocsByReviewer[a.ReviewerID], a)
	}
	for reviewerID, allocs := range allocsByReviewer {
		_, _, effective := summarizeReviewerGrade(allocs, settings.AssessmentMaxScore)
		if effective == nil || len(allocs) == 0 {
			continue
		}
		gradedAt := allocs[0].UpdatedAt
		for _, a := range allocs {
			if a.GradedAt != nil && a.GradedAt.After(gradedAt) {
				gradedAt = *a.GradedAt
			}
		}
		s.publish(ctx, AssessmentGraded{
			CourseID:   act.CourseID,
			ActivityID: act.ID,
			RecordID:   allocs[0].ID,
			UserID:     reviewerID,
			Title:      act.Title,
			Score:      *effective,
			MaxScore:   settings.AssessmentMaxScore,
			GradedAt:   gradedAt,
		})
	}
	return nil
}

// ---- Internal View Builders ----

func (s *Service) buildDetail(ctx context.Context, found access, userID uuid.UUID) (Detail, error) {
	criteria, err := s.store.ListCriteria(ctx, found.activity.ID)
	if err != nil {
		return Detail{}, fmt.Errorf("workshop.buildDetail: %w", err)
	}
	criteria, err = s.markCriteriaLocked(ctx, criteria)
	if err != nil {
		return Detail{}, fmt.Errorf("workshop.buildDetail: %w", err)
	}
	subs, err := s.store.ListSubmissions(ctx, found.activity.ID)
	if err != nil {
		return Detail{}, fmt.Errorf("workshop.buildDetail: %w", err)
	}
	assessments, err := s.store.ListAssessments(ctx, found.activity.ID)
	if err != nil {
		return Detail{}, fmt.Errorf("workshop.buildDetail: %w", err)
	}
	allScores, err := s.store.ListAllAssessmentScores(ctx, found.activity.ID)
	if err != nil {
		return Detail{}, fmt.Errorf("workshop.buildDetail: %w", err)
	}
	scoresByAssessment := groupScoresByAssessment(allScores)

	subByID := make(map[uuid.UUID]Submission, len(subs))
	var mySub *Submission
	gradedCount := 0
	for i := range subs {
		sub := subs[i]
		subByID[sub.ID] = sub
		if sub.AuthorID == userID {
			copied := sub
			mySub = &copied
		}
		if sub.EffectiveGrade() != nil {
			gradedCount++
		}
	}

	submittedAssessmentsCount := 0
	var myAllocations []Assessment
	var receivedAllocs []Assessment
	for _, a := range assessments {
		if a.Status == StatusAssessmentSubmitted {
			submittedAssessmentsCount++
		}
		if a.ReviewerID == userID {
			myAllocations = append(myAllocations, a)
		}
		if mySub != nil && a.SubmissionID == mySub.ID {
			receivedAllocs = append(receivedAllocs, a)
		}
	}

	// Only resolve identities allowed by anonymous_peer_review.
	revealPeerIdentity := found.manage || !found.settings.AnonymousPeerReview
	lookupIDs := make([]uuid.UUID, 0, len(myAllocations)+len(receivedAllocs)+1)
	if mySub != nil {
		lookupIDs = append(lookupIDs, mySub.AuthorID)
	}
	if revealPeerIdentity {
		for _, a := range myAllocations {
			if target, ok := subByID[a.SubmissionID]; ok {
				lookupIDs = append(lookupIDs, target.AuthorID)
			}
		}
		for _, a := range receivedAllocs {
			lookupIDs = append(lookupIDs, a.ReviewerID)
		}
	}
	people, err := s.directory.People(ctx, lookupIDs)
	if err != nil {
		return Detail{}, fmt.Errorf("workshop.buildDetail: %w", err)
	}

	var mySubView *SubmissionView
	if mySub != nil {
		att, attErr := s.signAttachment(*mySub)
		if attErr != nil {
			return Detail{}, fmt.Errorf("workshop.buildDetail: %w", attErr)
		}
		var author *Person
		if p, ok := people[mySub.AuthorID]; ok {
			author = &p
		}
		recDone := 0
		for _, a := range receivedAllocs {
			if a.Status == StatusAssessmentSubmitted {
				recDone++
			}
		}
		mySubView = &SubmissionView{
			Submission:           *mySub,
			Author:               author,
			Attachment:           att,
			ReviewsReceivedCount: recDone,
			ReviewsAssignedCount: len(receivedAllocs),
		}
	}

	myAssessments := make([]AssessmentSummary, 0, len(myAllocations))
	for _, a := range myAllocations {
		target := subByID[a.SubmissionID]
		summary := AssessmentSummary{
			Assessment:      a,
			SubmissionTitle: target.Title,
			Scores:          scoresByAssessment[a.ID],
		}
		if revealPeerIdentity {
			if p, ok := people[target.AuthorID]; ok {
				summary.Author = &p
			}
		}
		myAssessments = append(myAssessments, summary)
	}

	revealReceived := found.manage || found.settings.Phase == PhaseGrading || found.settings.Phase == PhaseClosed
	receivedSummaries := make([]AssessmentSummary, 0, len(receivedAllocs))
	if revealReceived && mySub != nil {
		for _, a := range receivedAllocs {
			if !found.manage && a.Status != StatusAssessmentSubmitted {
				continue
			}
			summary := AssessmentSummary{
				Assessment:      a,
				SubmissionTitle: mySub.Title,
				Scores:          scoresByAssessment[a.ID],
			}
			if revealPeerIdentity {
				if p, ok := people[a.ReviewerID]; ok {
					summary.Reviewer = &p
				}
			}
			receivedSummaries = append(receivedSummaries, summary)
		}
	}

	_, _, myAssessmentGrade := summarizeReviewerGrade(myAllocations, found.settings.AssessmentMaxScore)

	maxUpload, err := s.courseMaxUploadBytes(ctx, found.activity.CourseID)
	if err != nil {
		return Detail{}, fmt.Errorf("workshop.buildDetail: %w", err)
	}

	now := s.now()
	canSubmit := !found.manage && found.enrolled && checkSubmissionOpen(found.settings, now) == nil
	canAssess := !found.manage && found.enrolled && len(myAllocations) > 0 && checkAssessmentOpen(found.settings, now) == nil

	return Detail{
		Activity: found.activity,
		Settings: found.settings,
		Criteria: criteria,
		Stats: Stats{
			CriteriaCount:             len(criteria),
			SubmissionsCount:          len(subs),
			AllocationsCount:          len(assessments),
			AssessmentsSubmittedCount: submittedAssessmentsCount,
			GradedSubmissionsCount:    gradedCount,
		},
		MySubmission:        mySubView,
		MyAssessments:       myAssessments,
		ReceivedAssessments: receivedSummaries,
		MyAssessmentGrade:   myAssessmentGrade,
		CanManage:           found.manage,
		CanSubmit:           canSubmit,
		CanAssess:           canAssess,
		MaxUploadBytes:      maxUpload,
	}, nil
}

func (s *Service) buildAssessmentDetail(ctx context.Context, found access, userID uuid.UUID, assessment Assessment) (AssessmentDetail, error) {
	sub, err := s.store.GetSubmission(ctx, found.activity.ID, assessment.SubmissionID)
	if err != nil {
		return AssessmentDetail{}, fmt.Errorf("workshop.buildAssessmentDetail: %w", err)
	}
	criteria, err := s.store.ListCriteria(ctx, found.activity.ID)
	if err != nil {
		return AssessmentDetail{}, fmt.Errorf("workshop.buildAssessmentDetail: %w", err)
	}
	criteria, err = s.markCriteriaLocked(ctx, criteria)
	if err != nil {
		return AssessmentDetail{}, fmt.Errorf("workshop.buildAssessmentDetail: %w", err)
	}
	scores, err := s.store.ListAssessmentScores(ctx, assessment.ID)
	if err != nil {
		return AssessmentDetail{}, fmt.Errorf("workshop.buildAssessmentDetail: %w", err)
	}
	att, err := s.signAttachment(sub)
	if err != nil {
		return AssessmentDetail{}, fmt.Errorf("workshop.buildAssessmentDetail: %w", err)
	}

	revealAuthor := found.manage || !found.settings.AnonymousPeerReview
	lookupIDs := make([]uuid.UUID, 0, 2)
	if revealAuthor {
		lookupIDs = append(lookupIDs, sub.AuthorID)
	}
	if found.manage {
		lookupIDs = append(lookupIDs, assessment.ReviewerID)
	}
	people, err := s.directory.People(ctx, lookupIDs)
	if err != nil {
		return AssessmentDetail{}, fmt.Errorf("workshop.buildAssessmentDetail: %w", err)
	}

	var author *Person
	if revealAuthor {
		if p, ok := people[sub.AuthorID]; ok {
			author = &p
		}
	}
	var reviewer *Person
	if found.manage {
		if p, ok := people[assessment.ReviewerID]; ok {
			reviewer = &p
		}
	}

	canEdit := assessment.ReviewerID == userID && checkAssessmentOpen(found.settings, s.now()) == nil

	return AssessmentDetail{
		Assessment:          assessment,
		Phase:               found.settings.Phase,
		AnonymousPeerReview: found.settings.AnonymousPeerReview,
		CanEdit:             canEdit,
		SubmissionMaxScore:  found.settings.SubmissionMaxScore,
		Reviewer:            reviewer,
		Submission: PeerSubmission{
			ID:          sub.ID,
			Title:       sub.Title,
			ContentHTML: sub.ContentHTML,
			Attachment:  att,
			Author:      author,
			SubmittedAt: sub.SubmittedAt,
		},
		Criteria: criteria,
		Scores:   scores,
	}, nil
}

func (s *Service) decorateSubmissions(ctx context.Context, subs []Submission, assessments []Assessment) ([]SubmissionView, error) {
	authorIDs := make([]uuid.UUID, len(subs))
	for i, sub := range subs {
		authorIDs[i] = sub.AuthorID
	}
	people, err := s.directory.People(ctx, authorIDs)
	if err != nil {
		return nil, err
	}

	assignedCount := make(map[uuid.UUID]int, len(subs))
	receivedCount := make(map[uuid.UUID]int, len(subs))
	for _, a := range assessments {
		assignedCount[a.SubmissionID]++
		if a.Status == StatusAssessmentSubmitted {
			receivedCount[a.SubmissionID]++
		}
	}

	views := make([]SubmissionView, len(subs))
	for i, sub := range subs {
		att, attErr := s.signAttachment(sub)
		if attErr != nil {
			return nil, attErr
		}
		var author *Person
		if p, ok := people[sub.AuthorID]; ok {
			author = &p
		}
		views[i] = SubmissionView{
			Submission:           sub,
			Author:               author,
			Attachment:           att,
			ReviewsReceivedCount: receivedCount[sub.ID],
			ReviewsAssignedCount: assignedCount[sub.ID],
		}
	}
	return views, nil
}

func (s *Service) decorateAllocations(ctx context.Context, subs []Submission, assessments []Assessment) ([]AllocationView, error) {
	subByID := make(map[uuid.UUID]Submission, len(subs))
	userIDs := make([]uuid.UUID, 0, len(subs)+len(assessments))
	for _, sub := range subs {
		subByID[sub.ID] = sub
		userIDs = append(userIDs, sub.AuthorID)
	}
	for _, a := range assessments {
		userIDs = append(userIDs, a.ReviewerID)
	}
	people, err := s.directory.People(ctx, userIDs)
	if err != nil {
		return nil, err
	}

	views := make([]AllocationView, 0, len(assessments))
	for _, a := range assessments {
		sub := subByID[a.SubmissionID]
		author := people[sub.AuthorID]
		if author.ID == uuid.Nil {
			author.ID = sub.AuthorID
		}
		reviewer := people[a.ReviewerID]
		if reviewer.ID == uuid.Nil {
			reviewer.ID = a.ReviewerID
		}
		views = append(views, AllocationView{
			ID:              a.ID,
			SubmissionID:    a.SubmissionID,
			SubmissionTitle: sub.Title,
			Author:          author,
			Reviewer:        reviewer,
			Status:          a.Status,
			TotalScore:      a.TotalScore,
			SubmittedAt:     a.SubmittedAt,
			CreatedAt:       a.CreatedAt,
		})
	}
	return views, nil
}

func (s *Service) buildGradeReport(ctx context.Context, found access) (GradeReport, error) {
	subs, err := s.store.ListSubmissions(ctx, found.activity.ID)
	if err != nil {
		return GradeReport{}, err
	}
	assessments, err := s.store.ListAssessments(ctx, found.activity.ID)
	if err != nil {
		return GradeReport{}, err
	}

	subByAuthor := make(map[uuid.UUID]Submission, len(subs))
	allocsByReviewer := make(map[uuid.UUID][]Assessment)
	receivedBySub := make(map[uuid.UUID]int, len(subs))
	participantSet := make(map[uuid.UUID]bool, len(subs)+len(assessments))
	var calculatedAt *time.Time

	for _, sub := range subs {
		subByAuthor[sub.AuthorID] = sub
		participantSet[sub.AuthorID] = true
		if sub.GradedAt != nil && (calculatedAt == nil || sub.GradedAt.After(*calculatedAt)) {
			t := *sub.GradedAt
			calculatedAt = &t
		}
	}
	for _, a := range assessments {
		allocsByReviewer[a.ReviewerID] = append(allocsByReviewer[a.ReviewerID], a)
		participantSet[a.ReviewerID] = true
		if a.Status == StatusAssessmentSubmitted {
			receivedBySub[a.SubmissionID]++
		}
		if a.GradedAt != nil && (calculatedAt == nil || a.GradedAt.After(*calculatedAt)) {
			t := *a.GradedAt
			calculatedAt = &t
		}
	}

	participantIDs := make([]uuid.UUID, 0, len(participantSet))
	for id := range participantSet {
		participantIDs = append(participantIDs, id)
	}
	people, err := s.directory.People(ctx, participantIDs)
	if err != nil {
		return GradeReport{}, err
	}

	rows := make([]GradeRow, 0, len(participantIDs))
	for _, id := range participantIDs {
		person := people[id]
		if person.ID == uuid.Nil {
			person.ID = id
		}
		row := GradeRow{User: person}
		if sub, ok := subByAuthor[id]; ok {
			subID := sub.ID
			submittedAt := sub.SubmittedAt
			row.SubmissionID = &subID
			row.SubmissionTitle = sub.Title
			row.SubmittedAt = &submittedAt
			row.ReviewsReceivedCount = receivedBySub[sub.ID]
			row.ComputedSubmissionGrade = sub.ComputedGrade
			row.OverrideSubmissionGrade = sub.OverrideGrade
			row.EffectiveSubmissionGrade = sub.EffectiveGrade()
			if sub.TeacherFeedback != nil {
				row.TeacherFeedback = *sub.TeacherFeedback
			}
		}
		allocs := allocsByReviewer[id]
		row.AllocationsTotal = len(allocs)
		for _, a := range allocs {
			if a.Status == StatusAssessmentSubmitted {
				row.AllocationsCompleted++
			}
		}
		compAss, ovAss, effAss := summarizeReviewerGrade(allocs, found.settings.AssessmentMaxScore)
		row.ComputedAssessmentGrade = compAss
		row.OverrideAssessmentGrade = ovAss
		row.EffectiveAssessmentGrade = effAss
		rows = append(rows, row)
	}

	slices.SortFunc(rows, func(a, b GradeRow) int {
		if c := cmp.Compare(strings.ToLower(a.User.FullName), strings.ToLower(b.User.FullName)); c != 0 {
			return c
		}
		return cmp.Compare(a.User.ID.String(), b.User.ID.String())
	})

	return GradeReport{
		SubmissionMaxScore: found.settings.SubmissionMaxScore,
		AssessmentMaxScore: found.settings.AssessmentMaxScore,
		CalculatedAt:       calculatedAt,
		Rows:               rows,
	}, nil
}

func groupScoresByAssessment(all []AssessmentScore) map[uuid.UUID][]AssessmentScore {
	byID := make(map[uuid.UUID][]AssessmentScore)
	for _, sc := range all {
		byID[sc.AssessmentID] = append(byID[sc.AssessmentID], sc)
	}
	return byID
}
