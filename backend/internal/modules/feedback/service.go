package feedback

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// Querier reads surveys and their responses.
type Querier interface {
	GetSettings(ctx context.Context, activityID uuid.UUID) (Settings, error)
	ListQuestions(ctx context.Context, activityID uuid.UUID) ([]Question, error)
	HasResponded(ctx context.Context, activityID, userID uuid.UUID) (bool, error)
	CountSubmissions(ctx context.Context, activityID uuid.UUID) (int, error)
	ListSubmissions(ctx context.Context, activityID uuid.UUID, page Page) ([]Submission, error)
	ListAllSubmissions(ctx context.Context, activityID uuid.UUID) ([]Submission, error)
	Tally(ctx context.Context, activityID uuid.UUID) (Tally, error)
}

// Tx reads and writes inside one transaction.
type Tx interface {
	Querier
	CreateActivity(ctx context.Context, activity Activity) (Activity, error)
	UpdateActivity(ctx context.Context, id uuid.UUID, changes ActivityChanges) (Activity, error)
	CreateSettings(ctx context.Context, settings Settings) (Settings, error)
	UpdateSettings(ctx context.Context, settings Settings) (Settings, error)
	// LockSettings waits for the submissions under way and holds new ones back
	// while the survey changes; ShareSettings is its counterpart for submissions.
	LockSettings(ctx context.Context, activityID uuid.UUID) (Settings, error)
	ShareSettings(ctx context.Context, activityID uuid.UUID) (Settings, error)
	GetQuestion(ctx context.Context, activityID, questionID uuid.UUID) (Question, error)
	CreateQuestion(ctx context.Context, question Question) (Question, error)
	UpdateQuestion(ctx context.Context, question Question) (Question, error)
	DeleteQuestion(ctx context.Context, activityID, questionID uuid.UUID) error
	ReorderQuestions(ctx context.Context, activityID uuid.UUID, questionIDs []uuid.UUID) error
	QuestionHasAnswers(ctx context.Context, questionID uuid.UUID) (bool, error)
	// AddRespondent reports false when the participant has responded before.
	AddRespondent(ctx context.Context, activityID, userID uuid.UUID) (bool, error)
	CreateSubmission(ctx context.Context, submission Submission) error
}

// Store is a Querier that also runs transactions.
type Store interface {
	Querier
	InTx(ctx context.Context, fn func(Tx) error) error
}

// Activities answers for the activity module.
type Activities interface {
	View(ctx context.Context, userID, activityID uuid.UUID) (Activity, bool, error)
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

// Service implements the survey rules and authorization checks.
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

// access is what one reader may do with a survey.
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
	if activity.Kind != KindFeedback {
		return access{}, fmt.Errorf("not a feedback: %w", apperr.ErrNotFound)
	}
	settings, err := s.store.GetSettings(ctx, activityID)
	if err != nil {
		return access{}, err
	}
	var enrolled bool
	if !manage {
		enrolled, err = s.enrolments.ActivelyEnrolled(ctx, activity.CourseID, userID)
		if err != nil {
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

// CreateFeedback adds a survey without questions to a section. Requires
// activity:manage.
func (s *Service) CreateFeedback(ctx context.Context, actorID, courseID, sectionID uuid.UUID, input NewFeedback) (Feedback, error) {
	openAt, closeAt := normalizeTime(input.OpenAt), normalizeTime(input.CloseAt)
	if err := validateWindow(openAt, closeAt); err != nil {
		return Feedback{}, err
	}
	if err := s.activities.AuthorizeSection(ctx, actorID, courseID, sectionID); err != nil {
		return Feedback{}, fmt.Errorf("feedback.CreateFeedback: %w", err)
	}
	activityID, err := uuid.NewV7()
	if err != nil {
		return Feedback{}, fmt.Errorf("feedback.CreateFeedback: %w", err)
	}
	created := access{manage: true}
	err = s.store.InTx(ctx, func(tx Tx) error {
		var txErr error
		created.activity, txErr = tx.CreateActivity(ctx, Activity{
			ID:        activityID,
			CourseID:  courseID,
			SectionID: sectionID,
			Kind:      KindFeedback,
			Title:     input.Title,
			Summary:   input.Summary,
			IsVisible: input.IsVisible,
			CreatedBy: actorID,
		})
		if txErr != nil {
			return txErr
		}
		created.settings, txErr = tx.CreateSettings(ctx, Settings{
			ActivityID:    activityID,
			Anonymous:     input.Anonymous,
			AllowMultiple: input.AllowMultiple,
			ShowSummary:   input.ShowSummary,
			OpenAt:        openAt,
			CloseAt:       closeAt,
		})
		return txErr
	})
	if err != nil {
		return Feedback{}, fmt.Errorf("feedback.CreateFeedback: %w", err)
	}
	s.activities.AnnounceCreated(ctx, created.activity, actorID)
	return s.view(ctx, created, actorID)
}

// GetFeedback returns a survey, its questions and what the caller may do.
func (s *Service) GetFeedback(ctx context.Context, userID, activityID uuid.UUID) (Feedback, error) {
	found, err := s.read(ctx, userID, activityID)
	if err != nil {
		return Feedback{}, fmt.Errorf("feedback.GetFeedback: %w", err)
	}
	return s.view(ctx, found, userID)
}

// UpdateFeedback changes a survey. Requires activity:manage. Whether it is
// anonymous is fixed once there are responses: participants answered under it.
func (s *Service) UpdateFeedback(ctx context.Context, actorID, activityID uuid.UUID, changes Changes) (Feedback, error) {
	updated, err := s.manageOnly(ctx, actorID, activityID)
	if err != nil {
		return Feedback{}, fmt.Errorf("feedback.UpdateFeedback: %w", err)
	}
	err = s.store.InTx(ctx, func(tx Tx) error {
		settings, txErr := tx.LockSettings(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		if changes.Anonymous != nil && *changes.Anonymous != settings.Anonymous {
			responses, countErr := tx.CountSubmissions(ctx, activityID)
			if countErr != nil {
				return countErr
			}
			if responses > 0 {
				return apperr.Conflict(CodeAnonymityLocked, "anonymity cannot change once there are responses")
			}
		}
		settings = changes.apply(settings)
		if txErr = validateWindow(settings.OpenAt, settings.CloseAt); txErr != nil {
			return txErr
		}
		updated.activity, txErr = tx.UpdateActivity(ctx, activityID, changes.ActivityChanges)
		if txErr != nil {
			return txErr
		}
		updated.settings, txErr = tx.UpdateSettings(ctx, settings)
		return txErr
	})
	if err != nil {
		return Feedback{}, fmt.Errorf("feedback.UpdateFeedback: %w", err)
	}
	s.activities.AnnounceUpdated(ctx, updated.activity, actorID)
	return s.view(ctx, updated, actorID)
}

func (c Changes) apply(settings Settings) Settings {
	if c.Anonymous != nil {
		settings.Anonymous = *c.Anonymous
	}
	if c.AllowMultiple != nil {
		settings.AllowMultiple = *c.AllowMultiple
	}
	if c.ShowSummary != nil {
		settings.ShowSummary = *c.ShowSummary
	}
	if c.OpenAt.Set {
		settings.OpenAt = normalizeTime(c.OpenAt.Value)
	}
	if c.CloseAt.Set {
		settings.CloseAt = normalizeTime(c.CloseAt.Value)
	}
	return settings
}

// CreateQuestion appends a question to a survey. Requires activity:manage.
func (s *Service) CreateQuestion(ctx context.Context, actorID, activityID uuid.UUID, input QuestionInput) (Question, error) {
	question, err := buildQuestion(input, nil)
	if err != nil {
		return Question{}, err
	}
	if _, err = s.manageOnly(ctx, actorID, activityID); err != nil {
		return Question{}, fmt.Errorf("feedback.CreateQuestion: %w", err)
	}
	question.ActivityID = activityID
	if question.ID, err = uuid.NewV7(); err != nil {
		return Question{}, fmt.Errorf("feedback.CreateQuestion: %w", err)
	}
	err = s.store.InTx(ctx, func(tx Tx) error {
		if _, txErr := tx.LockSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		questions, txErr := tx.ListQuestions(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		if len(questions) >= maxQuestions {
			return apperr.Conflict(CodeTooManyQuestions, fmt.Sprintf("a feedback holds at most %d questions", maxQuestions))
		}
		question, txErr = tx.CreateQuestion(ctx, question)
		return txErr
	})
	if err != nil {
		return Question{}, fmt.Errorf("feedback.CreateQuestion: %w", err)
	}
	return question, nil
}

// UpdateQuestion replaces the content of a question. Requires activity:manage.
// See checkAnswered for what stays fixed once the question has answers.
func (s *Service) UpdateQuestion(ctx context.Context, actorID, activityID, questionID uuid.UUID, input QuestionInput) (Question, error) {
	if _, err := s.manageOnly(ctx, actorID, activityID); err != nil {
		return Question{}, fmt.Errorf("feedback.UpdateQuestion: %w", err)
	}
	var updated Question
	err := s.store.InTx(ctx, func(tx Tx) error {
		if _, txErr := tx.LockSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		current, txErr := tx.GetQuestion(ctx, activityID, questionID)
		if txErr != nil {
			return txErr
		}
		next, txErr := buildQuestion(input, current.Options)
		if txErr != nil {
			return txErr
		}
		answered, txErr := tx.QuestionHasAnswers(ctx, questionID)
		if txErr != nil {
			return txErr
		}
		if answered {
			if txErr = checkAnswered(current, next); txErr != nil {
				return txErr
			}
		}
		next.ID, next.ActivityID = questionID, activityID
		updated, txErr = tx.UpdateQuestion(ctx, next)
		return txErr
	})
	if err != nil {
		return Question{}, fmt.Errorf("feedback.UpdateQuestion: %w", err)
	}
	return updated, nil
}

// DeleteQuestion removes a question nobody has answered. Requires
// activity:manage.
func (s *Service) DeleteQuestion(ctx context.Context, actorID, activityID, questionID uuid.UUID) error {
	if _, err := s.manageOnly(ctx, actorID, activityID); err != nil {
		return fmt.Errorf("feedback.DeleteQuestion: %w", err)
	}
	err := s.store.InTx(ctx, func(tx Tx) error {
		if _, txErr := tx.LockSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		if _, txErr := tx.GetQuestion(ctx, activityID, questionID); txErr != nil {
			return txErr
		}
		answered, txErr := tx.QuestionHasAnswers(ctx, questionID)
		if txErr != nil {
			return txErr
		}
		if answered {
			return errQuestionAnswered()
		}
		return tx.DeleteQuestion(ctx, activityID, questionID)
	})
	if err != nil {
		return fmt.Errorf("feedback.DeleteQuestion: %w", err)
	}
	return nil
}

// ReorderQuestions puts every question of a survey in the order given. Requires
// activity:manage.
func (s *Service) ReorderQuestions(ctx context.Context, actorID, activityID uuid.UUID, questionIDs []uuid.UUID) ([]Question, error) {
	if _, err := s.manageOnly(ctx, actorID, activityID); err != nil {
		return nil, fmt.Errorf("feedback.ReorderQuestions: %w", err)
	}
	var questions []Question
	err := s.store.InTx(ctx, func(tx Tx) error {
		if _, txErr := tx.LockSettings(ctx, activityID); txErr != nil {
			return txErr
		}
		current, txErr := tx.ListQuestions(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		if !sameQuestions(current, questionIDs) {
			return apperr.Invalid("question_ids", "must list every question of the feedback exactly once")
		}
		if txErr = tx.ReorderQuestions(ctx, activityID, questionIDs); txErr != nil {
			return txErr
		}
		questions, txErr = tx.ListQuestions(ctx, activityID)
		return txErr
	})
	if err != nil {
		return nil, fmt.Errorf("feedback.ReorderQuestions: %w", err)
	}
	return questions, nil
}

func sameQuestions(questions []Question, ids []uuid.UUID) bool {
	if len(questions) != len(ids) {
		return false
	}
	listed := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		listed[id] = true
	}
	for _, question := range questions {
		if !listed[question.ID] {
			return false
		}
	}
	return len(listed) == len(ids)
}

// Submit stores the response of an enrolled participant. Staff who manage the
// survey cannot respond to it, which would distort the results.
//
// That a participant responds only once rests on the primary key of
// feedback_respondents: of two requests at once, the second waits for the first
// and then adds no row.
func (s *Service) Submit(ctx context.Context, userID, activityID uuid.UUID, response Response) (Feedback, error) {
	found, err := s.read(ctx, userID, activityID)
	if err != nil {
		return Feedback{}, fmt.Errorf("feedback.Submit: %w", err)
	}
	if found.manage || !found.enrolled {
		return Feedback{}, fmt.Errorf("feedback.Submit: %w", apperr.ErrForbidden)
	}
	now := s.now().UTC()
	err = s.store.InTx(ctx, func(tx Tx) error {
		settings, txErr := tx.ShareSettings(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		if txErr = checkOpen(settings, now); txErr != nil {
			return txErr
		}
		if settings.Anonymous != response.Anonymous {
			return apperr.Conflict(CodeAnonymityChanged, "whether this feedback is anonymous has changed; read it again before you send it")
		}
		first, txErr := tx.AddRespondent(ctx, activityID, userID)
		if txErr != nil {
			return txErr
		}
		if !first && !settings.AllowMultiple {
			return apperr.Conflict(CodeAlreadySubmitted, "you have already responded to this feedback")
		}
		questions, txErr := tx.ListQuestions(ctx, activityID)
		if txErr != nil {
			return txErr
		}
		if !asksSomething(questions) {
			return apperr.Conflict(CodeNoQuestions, "this feedback has no questions yet")
		}
		answers, txErr := checkAnswers(questions, response.Answers)
		if txErr != nil {
			return txErr
		}
		submission, txErr := newSubmission(settings, userID, now, answers)
		if txErr != nil {
			return txErr
		}
		return tx.CreateSubmission(ctx, submission)
	})
	if err != nil {
		return Feedback{}, fmt.Errorf("feedback.Submit: %w", err)
	}
	s.publish(ctx, ResponseSubmitted{
		ActivityID: activityID, CourseID: found.activity.CourseID, UserID: userID, OccurredAt: now,
	})
	return s.GetFeedback(ctx, userID, activityID)
}

// ListSubmissions returns one page of the responses. Requires activity:manage.
func (s *Service) ListSubmissions(ctx context.Context, actorID, activityID uuid.UUID, page Page) (SubmissionPage, error) {
	page, err := page.normalize()
	if err != nil {
		return SubmissionPage{}, err
	}
	found, err := s.manageOnly(ctx, actorID, activityID)
	if err != nil {
		return SubmissionPage{}, fmt.Errorf("feedback.ListSubmissions: %w", err)
	}
	total, err := s.store.CountSubmissions(ctx, activityID)
	if err != nil {
		return SubmissionPage{}, fmt.Errorf("feedback.ListSubmissions: %w", err)
	}
	submissions, err := s.store.ListSubmissions(ctx, activityID, page)
	if err != nil {
		return SubmissionPage{}, fmt.Errorf("feedback.ListSubmissions: %w", err)
	}
	items, err := s.views(ctx, found.settings, submissions)
	if err != nil {
		return SubmissionPage{}, fmt.Errorf("feedback.ListSubmissions: %w", err)
	}
	return SubmissionPage{Items: items, Total: total, Page: page, Anonymous: found.settings.Anonymous}, nil
}

// GetSummary aggregates the responses. See canViewSummary for who may read it.
func (s *Service) GetSummary(ctx context.Context, userID, activityID uuid.UUID) (Summary, error) {
	found, err := s.read(ctx, userID, activityID)
	if err != nil {
		return Summary{}, fmt.Errorf("feedback.GetSummary: %w", err)
	}
	responded, err := s.responded(ctx, found, userID)
	if err != nil {
		return Summary{}, fmt.Errorf("feedback.GetSummary: %w", err)
	}
	if !canViewSummary(found.settings, found.manage, responded, s.now().UTC()) {
		return Summary{}, apperr.Forbidden(CodeSummaryNotVisible, "the summary of this feedback is not available to you")
	}
	questions, err := s.store.ListQuestions(ctx, activityID)
	if err != nil {
		return Summary{}, fmt.Errorf("feedback.GetSummary: %w", err)
	}
	tally, err := s.store.Tally(ctx, activityID)
	if err != nil {
		return Summary{}, fmt.Errorf("feedback.GetSummary: %w", err)
	}
	return summarize(found.settings, questions, tally), nil
}

// ExportCSV renders every response as a CSV file. Requires activity:manage.
func (s *Service) ExportCSV(ctx context.Context, actorID, activityID uuid.UUID) (CSVExport, error) {
	found, err := s.manageOnly(ctx, actorID, activityID)
	if err != nil {
		return CSVExport{}, fmt.Errorf("feedback.ExportCSV: %w", err)
	}
	questions, err := s.store.ListQuestions(ctx, activityID)
	if err != nil {
		return CSVExport{}, fmt.Errorf("feedback.ExportCSV: %w", err)
	}
	submissions, err := s.store.ListAllSubmissions(ctx, activityID)
	if err != nil {
		return CSVExport{}, fmt.Errorf("feedback.ExportCSV: %w", err)
	}
	views, err := s.views(ctx, found.settings, submissions)
	if err != nil {
		return CSVExport{}, fmt.Errorf("feedback.ExportCSV: %w", err)
	}
	content, err := renderCSV(found.settings.Anonymous, questions, views)
	if err != nil {
		return CSVExport{}, fmt.Errorf("feedback.ExportCSV: %w", err)
	}
	slug := storage.SanitizeFilename(found.activity.Title)
	if slug == "" {
		slug = "responses"
	}
	return CSVExport{Filename: fmt.Sprintf("feedback-%s.csv", slug), Content: content}, nil
}

// views resolves the respondents of a survey that has them and presents its
// submissions.
func (s *Service) views(ctx context.Context, settings Settings, submissions []Submission) ([]SubmissionView, error) {
	var people map[uuid.UUID]Person
	if ids := respondentIDs(settings, submissions); len(ids) > 0 {
		var err error
		if people, err = s.directory.People(ctx, ids); err != nil {
			return nil, fmt.Errorf("feedback.views: %w", err)
		}
	}
	return present(settings, submissions, people), nil
}

// responded reports whether a participant has responded. Managers never do.
func (s *Service) responded(ctx context.Context, found access, userID uuid.UUID) (bool, error) {
	if found.manage {
		return false, nil
	}
	return s.store.HasResponded(ctx, found.activity.ID, userID)
}

func (s *Service) view(ctx context.Context, found access, userID uuid.UUID) (Feedback, error) {
	questions, err := s.store.ListQuestions(ctx, found.activity.ID)
	if err != nil {
		return Feedback{}, fmt.Errorf("feedback.view: %w", err)
	}
	responded, err := s.responded(ctx, found, userID)
	if err != nil {
		return Feedback{}, fmt.Errorf("feedback.view: %w", err)
	}
	now := s.now().UTC()
	open := isOpen(found.settings, now)
	view := Feedback{
		Activity:     found.activity,
		Settings:     found.settings,
		Questions:    questions,
		IsOpen:       open,
		HasResponded: responded,
		CanRespond: found.enrolled && !found.manage && open && asksSomething(questions) &&
			(found.settings.AllowMultiple || !responded),
		CanViewSummary: canViewSummary(found.settings, found.manage, responded, now),
		CanManage:      found.manage,
	}
	if found.manage {
		count, countErr := s.store.CountSubmissions(ctx, found.activity.ID)
		if countErr != nil {
			return Feedback{}, fmt.Errorf("feedback.view: %w", countErr)
		}
		view.ResponseCount = &count
	}
	return view, nil
}

func (s *Service) publish(ctx context.Context, event eventbus.Event) {
	if err := s.publisher.PublishAsync(ctx, event); err != nil {
		s.logger.WarnContext(ctx, "feedback: publish event",
			slog.String("event", event.EventName()), slog.Any("error", err))
	}
}
