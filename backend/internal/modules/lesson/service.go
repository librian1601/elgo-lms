package lesson

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
)

// Querier reads lessons and their attempts.
type Querier interface {
	GetSettings(ctx context.Context, activityID uuid.UUID) (Settings, error)
	CountPages(ctx context.Context, activityID uuid.UUID) (int, error)
	// ListPages returns the pages with their branches, in order.
	ListPages(ctx context.Context, activityID uuid.UUID) ([]Page, error)
	// CountSteps counts the steps participants have taken, by page.
	CountSteps(ctx context.Context, activityID uuid.UUID) (map[uuid.UUID]int, error)

	GetAttempt(ctx context.Context, activityID, attemptID uuid.UUID) (Attempt, error)
	// The lists of attempts are in the order of the attempt numbers, and
	// grouped by participant, except ListAttempts: the latest come first there.
	ListUserAttempts(ctx context.Context, activityID, userID uuid.UUID) ([]Attempt, error)
	ListAttemptsOf(ctx context.Context, activityID uuid.UUID, userIDs []uuid.UUID) ([]Attempt, error)
	ListAllAttempts(ctx context.Context, activityID uuid.UUID) ([]Attempt, error)
	ListAttempts(ctx context.Context, activityID uuid.UUID, paging Paging) ([]Attempt, error)
	AttemptStats(ctx context.Context, activityID uuid.UUID) (AttemptStats, error)
	ListSteps(ctx context.Context, attemptID uuid.UUID) ([]Step, error)
}

// Tx reads and writes inside one transaction. Lock the settings before an
// attempt.
type Tx interface {
	Querier
	CreateActivity(ctx context.Context, activity Activity) (Activity, error)
	UpdateActivity(ctx context.Context, id uuid.UUID, changes ActivityChanges) (Activity, error)
	CreateSettings(ctx context.Context, settings Settings) (Settings, error)
	UpdateSettings(ctx context.Context, settings Settings) (Settings, error)
	// LockSettings is taken to change the lesson and to start an attempt. It
	// waits for the steps under way, which take ShareSettings.
	LockSettings(ctx context.Context, activityID uuid.UUID) (Settings, error)
	ShareSettings(ctx context.Context, activityID uuid.UUID) (Settings, error)

	CreatePage(ctx context.Context, page Page) (Page, error)
	// UpdatePage replaces the page and all of its branches.
	UpdatePage(ctx context.Context, page Page) (Page, error)
	DeletePage(ctx context.Context, activityID, pageID uuid.UUID) error
	ReorderPages(ctx context.Context, activityID uuid.UUID, pageIDs []uuid.UUID) error
	PageHasSteps(ctx context.Context, pageID uuid.UUID) (bool, error)
	// PageIsTarget reports whether a branch of another page leads to the page.
	PageIsTarget(ctx context.Context, pageID uuid.UUID) (bool, error)
	// MoveAttempts takes the participants on a page to another one, or to none.
	MoveAttempts(ctx context.Context, from uuid.UUID, to *uuid.UUID) error

	CreateAttempt(ctx context.Context, attempt Attempt) (Attempt, error)
	LockAttempt(ctx context.Context, activityID, attemptID uuid.UUID) (Attempt, error)
	SaveAttempt(ctx context.Context, attempt Attempt) (Attempt, error)
	// RescaleAttempts puts the scores of completed attempts on a new scale.
	RescaleAttempts(ctx context.Context, activityID uuid.UUID, maxScore float64) error
	CreateStep(ctx context.Context, step Step) (Step, error)
}

// Store is a Querier that also runs transactions.
type Store interface {
	Querier
	InTx(ctx context.Context, fn func(Tx) error) error
}

// Activities answers for the activity module.
type Activities interface {
	View(ctx context.Context, userID, activityID uuid.UUID) (Activity, bool, error)
	// Find returns a live activity without checking permissions.
	Find(ctx context.Context, activityID uuid.UUID) (Activity, error)
	AuthorizeSection(ctx context.Context, actorID, courseID, sectionID uuid.UUID) error
	AnnounceCreated(ctx context.Context, activity Activity, actorID uuid.UUID)
	AnnounceUpdated(ctx context.Context, activity Activity, actorID uuid.UUID)
}

// Enrolments answers for the course module.
type Enrolments interface {
	ActivelyEnrolled(ctx context.Context, courseID, userID uuid.UUID) (bool, error)
}

// Directory resolves user summaries from iam.
type Directory interface {
	People(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Person, error)
}

// Publisher publishes domain events after transaction commit.
type Publisher interface {
	PublishAsync(ctx context.Context, event eventbus.Event) error
}

// Dependencies are what Service needs. All are required.
type Dependencies struct {
	Store      Store
	Activities Activities
	Enrolments Enrolments
	Directory  Directory
	Publisher  Publisher
	Logger     *slog.Logger
}

// Service implements the lesson rules and authorization checks.
type Service struct {
	store      Store
	activities Activities
	enrolments Enrolments
	directory  Directory
	publisher  Publisher
	logger     *slog.Logger
	now        func() time.Time
}

// NewService creates a Service.
func NewService(deps Dependencies) *Service {
	return &Service{
		store:      deps.Store,
		activities: deps.Activities,
		enrolments: deps.Enrolments,
		directory:  deps.Directory,
		publisher:  deps.Publisher,
		logger:     deps.Logger,
		now:        time.Now,
	}
}

// access is what one reader may do with a lesson.
type access struct {
	activity Activity
	settings Settings
	// manage is activity:manage; enrolled is only read for everyone else.
	manage   bool
	enrolled bool
}

func (s *Service) read(ctx context.Context, userID, activityID uuid.UUID) (access, error) {
	activity, manage, err := s.activities.View(ctx, userID, activityID)
	if err != nil {
		return access{}, err
	}
	if activity.Kind != KindLesson {
		return access{}, fmt.Errorf("not a lesson: %w", apperr.ErrNotFound)
	}
	settings, err := s.store.GetSettings(ctx, activityID)
	if err != nil {
		return access{}, err
	}
	var enrolled bool
	if !manage {
		if enrolled, err = s.enrolments.ActivelyEnrolled(ctx, activity.CourseID, userID); err != nil {
			return access{}, err
		}
	}
	return access{activity: activity, settings: settings, manage: manage, enrolled: enrolled}, nil
}

// manageOnly is read for the operations that require activity:manage.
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

// participantOnly is read for working on an attempt. Staff who manage the
// lesson cannot: their attempts would end up among the grades.
func (s *Service) participantOnly(ctx context.Context, userID, activityID uuid.UUID) (access, error) {
	found, err := s.read(ctx, userID, activityID)
	if err != nil {
		return access{}, err
	}
	if found.manage || !found.enrolled {
		return access{}, apperr.ErrForbidden
	}
	return found, nil
}

// ---- lessons ----

// CreateLesson adds a lesson without pages to a section. Requires
// activity:manage.
func (s *Service) CreateLesson(ctx context.Context, actorID, courseID, sectionID uuid.UUID, input NewLesson) (Lesson, error) {
	settings := Settings{
		MaxScore:      defaultMaxScore,
		MaxAttempts:   input.MaxAttempts,
		AllowReview:   input.AllowReview,
		GradingMethod: GradingHighest,
		OpenAt:        normalizeTime(input.OpenAt),
		CloseAt:       normalizeTime(input.CloseAt),
	}
	if input.MaxScore != nil {
		settings.MaxScore = *input.MaxScore
	}
	if input.GradingMethod != nil {
		settings.GradingMethod = *input.GradingMethod
	}
	if err := checkSettings(settings); err != nil {
		return Lesson{}, err
	}
	if err := s.activities.AuthorizeSection(ctx, actorID, courseID, sectionID); err != nil {
		return Lesson{}, fmt.Errorf("lesson.CreateLesson: %w", err)
	}
	var err error
	if settings.ActivityID, err = uuid.NewV7(); err != nil {
		return Lesson{}, fmt.Errorf("lesson.CreateLesson: %w", err)
	}
	created := access{manage: true}
	err = s.store.InTx(ctx, func(tx Tx) error {
		var txErr error
		created.activity, txErr = tx.CreateActivity(ctx, Activity{
			ID: settings.ActivityID, CourseID: courseID, SectionID: sectionID, Kind: KindLesson,
			Title: input.Title, Summary: input.Summary, IsVisible: input.IsVisible, CreatedBy: actorID,
		})
		if txErr != nil {
			return txErr
		}
		created.settings, txErr = tx.CreateSettings(ctx, settings)
		return txErr
	})
	if err != nil {
		return Lesson{}, fmt.Errorf("lesson.CreateLesson: %w", err)
	}
	s.activities.AnnounceCreated(ctx, created.activity, actorID)
	s.publish(ctx, s.createdEvent(created.activity, created.settings))
	return s.view(ctx, created, actorID)
}

func (s *Service) createdEvent(activity Activity, settings Settings) LessonCreated {
	return LessonCreated{
		CourseID: activity.CourseID, ActivityID: activity.ID, Title: activity.Title,
		MaxScore: settings.MaxScore, OccurredAt: s.now().UTC(),
	}
}

// GetLesson returns a lesson, the reader's attempts and what they may do.
func (s *Service) GetLesson(ctx context.Context, userID, activityID uuid.UUID) (Lesson, error) {
	found, err := s.read(ctx, userID, activityID)
	if err != nil {
		return Lesson{}, fmt.Errorf("lesson.GetLesson: %w", err)
	}
	return s.view(ctx, found, userID)
}

// UpdateLesson changes a lesson. Requires activity:manage. A new maximum score
// rescales the completed attempts, and it or a new grading method grades
// everybody again.
func (s *Service) UpdateLesson(ctx context.Context, actorID, activityID uuid.UUID, changes Changes) (Lesson, error) {
	updated, err := s.manageOnly(ctx, actorID, activityID)
	if err != nil {
		return Lesson{}, fmt.Errorf("lesson.UpdateLesson: %w", err)
	}
	previousTitle := updated.activity.Title
	var previous Settings
	var grades []LessonGraded
	var changedAt time.Time
	err = s.store.InTx(ctx, func(tx Tx) error {
		var txErr error
		if previous, txErr = tx.LockSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		// Later than the grade of every step recorded before the lock.
		changedAt = s.now().UTC()
		settings := changes.apply(previous)
		if txErr = checkSettings(settings); txErr != nil {
			return txErr
		}
		if updated.activity, txErr = tx.UpdateActivity(ctx, activityID, changes.ActivityChanges); txErr != nil {
			return txErr
		}
		if updated.settings, txErr = tx.UpdateSettings(ctx, settings); txErr != nil {
			return txErr
		}
		rescaled := settings.MaxScore != previous.MaxScore
		if rescaled {
			if txErr = tx.RescaleAttempts(ctx, activityID, settings.MaxScore); txErr != nil {
				return txErr
			}
		}
		if rescaled || settings.GradingMethod != previous.GradingMethod {
			attempts, listErr := tx.ListAllAttempts(ctx, activityID)
			if listErr != nil {
				return listErr
			}
			grades = gradeEverybody(updated, attempts, &changedAt)
		}
		return nil
	})
	if err != nil {
		return Lesson{}, fmt.Errorf("lesson.UpdateLesson: %w", err)
	}
	s.activities.AnnounceUpdated(ctx, updated.activity, actorID)
	if updated.activity.Title != previousTitle || updated.settings.MaxScore != previous.MaxScore {
		s.publish(ctx, LessonUpdated{
			CourseID: updated.activity.CourseID, ActivityID: activityID, Title: updated.activity.Title,
			PreviousMaxScore: previous.MaxScore, MaxScore: updated.settings.MaxScore, OccurredAt: changedAt,
		})
	}
	for _, grade := range grades {
		s.publish(ctx, grade)
	}
	return s.view(ctx, updated, actorID)
}

func (c Changes) apply(settings Settings) Settings {
	if c.MaxScore != nil {
		settings.MaxScore = *c.MaxScore
	}
	if c.MaxAttempts.Set {
		settings.MaxAttempts = c.MaxAttempts.Value
	}
	if c.AllowReview != nil {
		settings.AllowReview = *c.AllowReview
	}
	if c.GradingMethod != nil {
		settings.GradingMethod = *c.GradingMethod
	}
	if c.OpenAt.Set {
		settings.OpenAt = normalizeTime(c.OpenAt.Value)
	}
	if c.CloseAt.Set {
		settings.CloseAt = normalizeTime(c.CloseAt.Value)
	}
	return settings
}

func (s *Service) view(ctx context.Context, found access, userID uuid.UUID) (Lesson, error) {
	pages, err := s.store.CountPages(ctx, found.activity.ID)
	if err != nil {
		return Lesson{}, fmt.Errorf("lesson.view: %w", err)
	}
	view := Lesson{
		Activity:  found.activity,
		Settings:  found.settings,
		PageCount: pages,
		IsOpen:    checkOpen(found.settings, s.now()) == nil,
		CanManage: found.manage,
	}
	if found.manage {
		stats, statsErr := s.store.AttemptStats(ctx, found.activity.ID)
		if statsErr != nil {
			return Lesson{}, fmt.Errorf("lesson.view: %w", statsErr)
		}
		view.AttemptCount = &stats.Attempts
	} else if view.Attempts, err = s.store.ListUserAttempts(ctx, found.activity.ID, userID); err != nil {
		return Lesson{}, fmt.Errorf("lesson.view: %w", err)
	}
	view.AttemptsLeft = attemptsLeft(found.settings, len(view.Attempts))
	view.FinalScore = finalScore(found.settings.GradingMethod, view.Attempts)
	view.CanStart = found.enrolled && !found.manage && view.IsOpen && pages > 0 &&
		(openAttempt(view.Attempts) != nil || view.AttemptsLeft == nil || *view.AttemptsLeft > 0)
	return view, nil
}

// ---- pages ----

// ListPages returns the pages of a lesson with the correct answers. Requires
// activity:manage.
func (s *Service) ListPages(ctx context.Context, actorID, activityID uuid.UUID) ([]PageView, error) {
	if _, err := s.manageOnly(ctx, actorID, activityID); err != nil {
		return nil, fmt.Errorf("lesson.ListPages: %w", err)
	}
	return pageViews(ctx, s.store, activityID)
}

func pageViews(ctx context.Context, q Querier, activityID uuid.UUID) ([]PageView, error) {
	pages, err := q.ListPages(ctx, activityID)
	if err != nil {
		return nil, err
	}
	steps, err := q.CountSteps(ctx, activityID)
	if err != nil {
		return nil, err
	}
	views := make([]PageView, len(pages))
	for i, page := range pages {
		views[i] = PageView{Page: page, Steps: steps[page.ID]}
	}
	return views, nil
}

// CreatePage appends a page to a lesson. Requires activity:manage.
func (s *Service) CreatePage(ctx context.Context, actorID, activityID uuid.UUID, input PageInput) (PageView, error) {
	if _, err := s.manageOnly(ctx, actorID, activityID); err != nil {
		return PageView{}, fmt.Errorf("lesson.CreatePage: %w", err)
	}
	pageID, err := uuid.NewV7()
	if err != nil {
		return PageView{}, fmt.Errorf("lesson.CreatePage: %w", err)
	}
	var created PageView
	err = s.store.InTx(ctx, func(tx Tx) error {
		if _, txErr := tx.LockSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		pages, txErr := tx.ListPages(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		if len(pages) >= maxPages {
			return apperr.Conflict(CodeTooManyPages, fmt.Sprintf("a lesson holds at most %d pages", maxPages))
		}
		page, txErr := buildPage(input, nil, pages)
		if txErr != nil {
			return txErr
		}
		page.ID, page.ActivityID = pageID, activityID
		created.Page, txErr = tx.CreatePage(ctx, page)
		return txErr
	})
	if err != nil {
		return PageView{}, fmt.Errorf("lesson.CreatePage: %w", err)
	}
	return created, nil
}

// UpdatePage replaces the content of a page. Requires activity:manage. The
// steps already taken on it keep their answers and points; see checkAnswered for
// what cannot change any more.
func (s *Service) UpdatePage(ctx context.Context, actorID, activityID, pageID uuid.UUID, input PageInput) (PageView, error) {
	if _, err := s.manageOnly(ctx, actorID, activityID); err != nil {
		return PageView{}, fmt.Errorf("lesson.UpdatePage: %w", err)
	}
	var updated PageView
	err := s.store.InTx(ctx, func(tx Tx) error {
		if _, txErr := tx.LockSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		pages, txErr := tx.ListPages(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		i := indexOf(pages, pageID)
		if i < 0 {
			return fmt.Errorf("page: %w", apperr.ErrNotFound)
		}
		next, txErr := buildPage(input, &pages[i], pages)
		if txErr != nil {
			return txErr
		}
		steps, txErr := tx.CountSteps(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		if updated.Steps = steps[pageID]; updated.Steps > 0 {
			if txErr = checkAnswered(pages[i], next); txErr != nil {
				return txErr
			}
		}
		updated.Page, txErr = tx.UpdatePage(ctx, next)
		return txErr
	})
	if err != nil {
		return PageView{}, fmt.Errorf("lesson.UpdatePage: %w", err)
	}
	return updated, nil
}

// DeletePage removes a page nobody has been through and no other page leads to.
// Requires activity:manage. Participants who are on it go on with the next page,
// or the one before when it was the last.
func (s *Service) DeletePage(ctx context.Context, actorID, activityID, pageID uuid.UUID) error {
	if _, err := s.manageOnly(ctx, actorID, activityID); err != nil {
		return fmt.Errorf("lesson.DeletePage: %w", err)
	}
	err := s.store.InTx(ctx, func(tx Tx) error {
		if _, txErr := tx.LockSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		pages, txErr := tx.ListPages(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		i := indexOf(pages, pageID)
		if i < 0 {
			return fmt.Errorf("page: %w", apperr.ErrNotFound)
		}
		answered, txErr := tx.PageHasSteps(ctx, pageID)
		if txErr != nil {
			return txErr
		}
		if answered {
			return apperr.Conflict(CodePageHasAnswers, "participants have been through this page; it can no longer be deleted")
		}
		targeted, txErr := tx.PageIsTarget(ctx, pageID)
		if txErr != nil {
			return txErr
		}
		if targeted {
			return apperr.Conflict(CodePageReferenced, "another page leads to this page; change its jump first")
		}
		var neighbour *uuid.UUID
		if i+1 < len(pages) {
			neighbour = &pages[i+1].ID
		} else if i > 0 {
			neighbour = &pages[i-1].ID
		}
		if txErr = tx.MoveAttempts(ctx, pageID, neighbour); txErr != nil {
			return txErr
		}
		return tx.DeletePage(ctx, activityID, pageID)
	})
	if err != nil {
		return fmt.Errorf("lesson.DeletePage: %w", err)
	}
	return nil
}

// ReorderPages puts every page of a lesson in the order given. Requires
// activity:manage.
func (s *Service) ReorderPages(ctx context.Context, actorID, activityID uuid.UUID, pageIDs []uuid.UUID) ([]PageView, error) {
	if _, err := s.manageOnly(ctx, actorID, activityID); err != nil {
		return nil, fmt.Errorf("lesson.ReorderPages: %w", err)
	}
	var views []PageView
	err := s.store.InTx(ctx, func(tx Tx) error {
		if _, txErr := tx.LockSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		pages, txErr := tx.ListPages(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		if !samePages(pages, pageIDs) {
			return apperr.Invalid("page_ids", "must list every page of the lesson exactly once")
		}
		if txErr = tx.ReorderPages(ctx, activityID, pageIDs); txErr != nil {
			return txErr
		}
		views, txErr = pageViews(ctx, tx, activityID)
		return txErr
	})
	if err != nil {
		return nil, fmt.Errorf("lesson.ReorderPages: %w", err)
	}
	return views, nil
}

func (s *Service) publish(ctx context.Context, event eventbus.Event) {
	if err := s.publisher.PublishAsync(ctx, event); err != nil {
		s.logger.WarnContext(ctx, "lesson: publish event",
			slog.String("event", event.EventName()), slog.Any("error", err))
	}
}
