package quiz

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
	"github.com/librian1601/elgo-lms/backend/internal/platform/realtime"
)

// Querier is the persistence the service needs.
type Querier interface {
	CreateQuestion(ctx context.Context, question Question) (Question, error)
	// GetQuestion and LockQuestion find live questions only.
	GetQuestion(ctx context.Context, id uuid.UUID) (Question, error)
	LockQuestion(ctx context.Context, id uuid.UUID) (Question, error)
	UpdateQuestion(ctx context.Context, question Question) (Question, error)
	// LockCourseQuestionsForDelete returns which of ids are live questions of the
	// course and keeps quizzes from listing them until commit.
	LockCourseQuestionsForDelete(ctx context.Context, courseID uuid.UUID, ids []uuid.UUID) ([]uuid.UUID, error)
	// DeleteQuestions soft-deletes live questions of the course.
	DeleteQuestions(ctx context.Context, courseID uuid.UUID, ids []uuid.UUID) error
	ListQuestions(ctx context.Context, courseID uuid.UUID, filter QuestionFilter, page Page) ([]Question, int64, error)
	// QuizzesDependingOnQuestions lists the quizzes, live and deleted, that list
	// one of the questions or draw random questions from the course's bank.
	QuizzesDependingOnQuestions(ctx context.Context, courseID uuid.UUID, questionIDs []uuid.UUID) ([]uuid.UUID, error)
	// LockCourseQuestions returns the live questions of the course among ids and
	// keeps them from being deleted until commit.
	LockCourseQuestions(ctx context.Context, courseID uuid.UUID, ids []uuid.UUID) ([]Question, error)
	// QuestionsByID includes deleted questions.
	QuestionsByID(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Question, error)
	BulkMoveQuestions(ctx context.Context, courseID uuid.UUID, questionIDs []uuid.UUID, targetCategoryID uuid.UUID) (int64, error)

	// LockQuestionCategoryTree serializes, within a course, what changes the
	// category tree or relies on the size of its pools: see deleteQuestions and
	// guardPools.
	LockQuestionCategoryTree(ctx context.Context, courseID uuid.UUID) error
	// QuestionBankLayout reads where the live questions and categories of the
	// course are.
	QuestionBankLayout(ctx context.Context, courseID uuid.UUID) (bankLayout, error)
	EnsureDefaultQuestionCategory(ctx context.Context, id, courseID uuid.UUID, name string, createdBy *uuid.UUID) error
	GetDefaultQuestionCategory(ctx context.Context, courseID uuid.UUID) (QuestionCategory, error)
	CreateQuestionCategory(ctx context.Context, category QuestionCategory) (QuestionCategory, error)
	ListQuestionCategoriesWithCounts(ctx context.Context, courseID uuid.UUID) ([]QuestionCategory, error)
	GetQuestionCategory(ctx context.Context, courseID, id uuid.UUID) (QuestionCategory, error)
	LockQuestionCategoryForUpdate(ctx context.Context, courseID, id uuid.UUID) (QuestionCategory, error)
	// LockQuestionCategoryForShare keeps a category from being deleted until
	// commit.
	LockQuestionCategoryForShare(ctx context.Context, courseID, id uuid.UUID) (QuestionCategory, error)
	UpdateQuestionCategory(ctx context.Context, category QuestionCategory) (QuestionCategory, error)
	ListQuestionCategoryAncestorIDs(ctx context.Context, courseID, startID uuid.UUID) ([]uuid.UUID, error)
	GetQuestionCategorySubtreeHeight(ctx context.Context, courseID, rootID uuid.UUID) (int32, error)
	ListQuestionCategorySubtreeIDs(ctx context.Context, courseID, rootID uuid.UUID) ([]uuid.UUID, error)
	CountQuestionCategoryQuestions(ctx context.Context, courseID, categoryID uuid.UUID) (int64, error)
	CountQuestionCategorySubcategories(ctx context.Context, courseID, categoryID uuid.UUID) (int64, error)
	ReassignQuestionCategoryQuestions(ctx context.Context, courseID, sourceCategoryID, targetCategoryID uuid.UUID) error
	ReparentQuestionCategoryChildren(ctx context.Context, courseID, sourceParentID, targetParentID uuid.UUID) error
	SoftDeleteQuestionCategory(ctx context.Context, courseID, id uuid.UUID) error

	CreateQuiz(ctx context.Context, settings Settings) (Settings, error)
	GetQuiz(ctx context.Context, quizID uuid.UUID) (Settings, error)
	// LockQuizForShare keeps the settings and the question list unchanged until
	// commit; LockQuizForUpdate is taken to change them.
	LockQuizForShare(ctx context.Context, quizID uuid.UUID) (Settings, error)
	LockQuizForUpdate(ctx context.Context, quizID uuid.UUID) (Settings, error)
	UpdateQuiz(ctx context.Context, settings Settings) (Settings, error)
	ListQuizQuestions(ctx context.Context, quizID uuid.UUID) ([]QuizQuestion, error)
	ReplaceQuizQuestions(ctx context.Context, quizID uuid.UUID, listed []QuizQuestion) error
	// RepaginateQuizQuestions puts perPage slots on each page, or all on page 1
	// for 0.
	RepaginateQuizQuestions(ctx context.Context, quizID uuid.UUID, perPage int32) error
	// SetQuizMaxScore changes the maximum score only, see syncMaxScore.
	SetQuizMaxScore(ctx context.Context, quizID uuid.UUID, maxScore float64) (Settings, error)
	// ListSections lists the sub-tests of a quiz in order.
	ListSections(ctx context.Context, quizID uuid.UUID) ([]Section, error)
	CreateSection(ctx context.Context, section Section) (Section, error)
	UpdateSection(ctx context.Context, section Section) (Section, error)
	// DeleteSection leaves the slots of the sub-test outside of any. It is
	// apperr.ErrNotFound for a sub-test of another quiz.
	DeleteSection(ctx context.Context, quizID, sectionID uuid.UUID) error
	// ReorderSections numbers the sub-tests in the order of ids.
	ReorderSections(ctx context.Context, quizID uuid.UUID, ids []uuid.UUID) error
	// QuizHasAttempts counts real attempts only, not previews.
	QuizHasAttempts(ctx context.Context, quizID uuid.UUID) (bool, error)
	// QuizzesUsingQuestionCategories lists live and deleted quizzes with a
	// random slot drawing from one of the categories.
	QuizzesUsingQuestionCategories(ctx context.Context, categoryIDs []uuid.UUID) ([]uuid.UUID, error)
	// ListLiveQuestionIDsInCategories is the pool of a random slot: the live
	// questions of the course in the categories, but for exclude.
	ListLiveQuestionIDsInCategories(ctx context.Context, courseID uuid.UUID, categoryIDs, exclude []uuid.UUID) ([]uuid.UUID, error)

	// LockAttemptSlot serializes the starts of one user in one quiz until commit.
	LockAttemptSlot(ctx context.Context, quizID, userID uuid.UUID) error
	GetOpenAttempt(ctx context.Context, quizID, userID uuid.UUID) (Attempt, error)
	// LastAttemptNumber is 0 before the first attempt. Previews and real
	// attempts share the numbers.
	LastAttemptNumber(ctx context.Context, quizID, userID uuid.UUID) (int32, error)
	// CountUserAttempts counts real attempts only.
	CountUserAttempts(ctx context.Context, quizID, userID uuid.UUID) (int32, error)
	// GetLatestPreviewAttempt is apperr.ErrNotFound without a preview.
	GetLatestPreviewAttempt(ctx context.Context, quizID, userID uuid.UUID) (Attempt, error)
	// DeleteUserPreviewAttempts removes a user's previews of a quiz, only the
	// closed ones for closedOnly.
	DeleteUserPreviewAttempts(ctx context.Context, quizID, userID uuid.UUID, closedOnly bool) (int64, error)
	// DeleteQuizPreviewAttempts removes every preview of a quiz.
	DeleteQuizPreviewAttempts(ctx context.Context, quizID uuid.UUID) error
	// LockAttemptsForDelete locks real attempts of quizID matching ids in ID order.
	LockAttemptsForDelete(ctx context.Context, quizID uuid.UUID, ids []uuid.UUID) ([]AttemptDeleteTarget, error)
	// DeleteAttemptsByIDs deletes quiz_responses, quiz_proctor_actions, and
	// quiz_attempts for the given IDs within the active transaction.
	DeleteAttemptsByIDs(ctx context.Context, quizID uuid.UUID, ids []uuid.UUID) (int64, error)
	CreateAttempt(ctx context.Context, attempt Attempt) (Attempt, error)
	GetAttempt(ctx context.Context, id uuid.UUID) (Attempt, error)
	// LockAttemptForShare lets answers be saved in parallel, but not while the
	// attempt is closed or graded, which takes LockAttemptForUpdate.
	LockAttemptForShare(ctx context.Context, id uuid.UUID) (Attempt, error)
	LockAttemptForUpdate(ctx context.Context, id uuid.UUID) (Attempt, error)
	// ClaimExpiredAttempt locks the open attempt whose deadline passed before
	// cutoff the longest ago, skipping locked ones and those in exclude.
	// apperr.ErrNotFound if none.
	ClaimExpiredAttempt(ctx context.Context, cutoff time.Time, exclude []uuid.UUID) (Attempt, error)
	// OpenAttemptIDs lists the open attempts of the quiz among ids, or all of
	// them for empty ids.
	OpenAttemptIDs(ctx context.Context, quizID uuid.UUID, ids []uuid.UUID) ([]uuid.UUID, error)
	// ListUserAttempts, ListQuizAttempts, ListAttemptsForExport,
	// QuizAttemptStats, ListAllQuizAttempts, ListGradedUserAttempts,
	// ListGradedQuizAttempts and OpenAttemptIDs leave previews out.
	ListUserAttempts(ctx context.Context, quizID, userID uuid.UUID) ([]Attempt, error)
	ListGradedUserAttempts(ctx context.Context, quizID, userID uuid.UUID) ([]GradedAttempt, error)
	ListGradedQuizAttempts(ctx context.Context, quizID uuid.UUID) ([]GradedAttempt, error)
	ListQuizAttempts(ctx context.Context, quizID uuid.UUID, filter AttemptFilter, page Page) ([]Attempt, int64, error)
	// ListAttemptsForExport lists every attempt of the filter, oldest first,
	// without its Slots, Sections and deadline.
	ListAttemptsForExport(ctx context.Context, quizID uuid.UUID, filter AttemptFilter) ([]Attempt, error)
	ListFinishedQuizAttemptsForAnalysis(ctx context.Context, quizID uuid.UUID, filter AttemptFilter) ([]Attempt, error)
	ListResponsesByAttempts(ctx context.Context, attemptIDs []uuid.UUID) (map[uuid.UUID][]Response, error)
	ListQuestionCategoriesByIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error)
	QuizAttemptStats(ctx context.Context, quizID uuid.UUID, scaleMax float64, filter AttemptFilter) (AttemptStats, error)
	ListAllQuizAttempts(ctx context.Context, quizID uuid.UUID) ([]Attempt, error)
	ListAttemptResponseStats(ctx context.Context, attemptIDs []uuid.UUID) (map[uuid.UUID]AttemptResponseStat, error)
	AttemptTimers(ctx context.Context, ids []uuid.UUID) ([]Timer, error)
	CloseAttempt(ctx context.Context, attempt Attempt) (Attempt, error)
	ExtendAttemptDeadline(ctx context.Context, id uuid.UUID, deadlineAt time.Time) (Attempt, error)
	GradeAttempt(ctx context.Context, id uuid.UUID, score float64, sections []SectionScore, gradedAt time.Time) (Attempt, error)
	CreateProctorAction(ctx context.Context, action ProctorAction) (ProctorAction, error)
	ListProctorActionsByQuiz(ctx context.Context, quizID uuid.UUID, limit int32) ([]ProctorAction, error)

	SaveResponse(ctx context.Context, attemptID uuid.UUID, input AnswerInput) (Saved, error)
	ListResponses(ctx context.Context, attemptID uuid.UUID) ([]Response, error)
	AddBlankResponses(ctx context.Context, attemptID uuid.UUID, questionIDs []uuid.UUID) error
	AutoGrade(ctx context.Context, attemptID uuid.UUID, gradedAt time.Time, grades []AutoGrade) error
	GradeResponse(ctx context.Context, attemptID, questionID uuid.UUID, grade ManualGrade) (Response, error)

	// CreateActivity and UpdateActivity are carried out by the activity module
	// and work inside InTx only.
	CreateActivity(ctx context.Context, activity Activity) (Activity, error)
	UpdateActivity(ctx context.Context, id uuid.UUID, changes ActivityChanges) (Activity, error)
}

// Store is a Querier that can also run transactions.
type Store interface {
	Querier
	InTx(ctx context.Context, fn func(Querier) error) error
}

// Activities answers for the activity module outside of transactions.
type Activities interface {
	// Find returns a live activity of a live course.
	Find(ctx context.Context, activityID uuid.UUID) (Activity, error)
	// View is Find for a reader: apperr.ErrForbidden without access to the
	// content, apperr.ErrNotFound if it is hidden from the user.
	View(ctx context.Context, userID, activityID uuid.UUID) (Activity, error)
	// AuthorizeSection checks that the user may add activities to the section.
	AuthorizeSection(ctx context.Context, actorID, courseID, sectionID uuid.UUID) error
	// AnnounceCreated and AnnounceUpdated publish the activity events, after the
	// commit.
	AnnounceCreated(ctx context.Context, activity Activity, actorID uuid.UUID)
	AnnounceUpdated(ctx context.Context, activity Activity, actorID uuid.UUID)
}

// Courses answers for the course module.
type Courses interface {
	// Live is apperr.ErrNotFound for a course that does not exist or was deleted.
	Live(ctx context.Context, courseID uuid.UUID) error
}

// Enrolments answers for the course module.
type Enrolments interface {
	// ActivelyEnrolled reports whether the user has an active enrolment.
	ActivelyEnrolled(ctx context.Context, courseID, userID uuid.UUID) (bool, error)
}

// AttemptFilter narrows a listing of attempts. An empty Status matches every
// status; OnlyUsers keeps the attempts of UserIDs.
type AttemptFilter struct {
	Status    string
	OnlyUsers bool
	UserIDs   []uuid.UUID
}

// Groups answers for the course module about the members of its groups.
type Groups interface {
	// ListGroupMemberIDs returns the members of a live group of the course,
	// apperr.ErrNotFound when the group is not one of it.
	ListGroupMemberIDs(ctx context.Context, courseID, groupID uuid.UUID) ([]uuid.UUID, error)
}

// Directory looks users up. Unknown and deleted users are absent from the result.
type Directory interface {
	Participants(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Participant, error)
}

// Authorizer is satisfied by *rbac.Checker.
type Authorizer interface {
	Can(ctx context.Context, userID uuid.UUID, capability string, contextType rbac.ContextType, contextID *uuid.UUID) (bool, error)
}

// Publisher is satisfied by *eventbus.Bus.
type Publisher interface {
	PublishAsync(ctx context.Context, event eventbus.Event) error
}

// Signals reaches the clients connected to a room; *realtime.Hub satisfies it.
// Delivery is best effort: whatever it announces is already stored.
type Signals interface {
	ForceSubmit(ctx context.Context, room string, attemptID uuid.UUID, reason string) error
	TerminateAttempt(ctx context.Context, quizID, attemptID uuid.UUID, reason string) error
	TimerSync(ctx context.Context, room string, deadlineAt time.Time) error
	Publish(ctx context.Context, room string, msg realtime.Message) error
}

// Tickets issues the credentials that open the live exam WebSocket;
// *realtime.RedisTicketStore satisfies it.
type Tickets interface {
	Issue(ctx context.Context, userID uuid.UUID) (string, error)
}

// StoredMedia describes a validated, EXIF-stripped image stored in course_media.
type StoredMedia struct {
	ID  uuid.UUID
	URL string
}

// CourseMedia stores and deletes safe inline course media images through the
// activity module (zero cross-module SQL). Optional in offline unit fixtures.
type CourseMedia interface {
	MaxUploadBytes(ctx context.Context, courseID uuid.UUID) (int64, error)
	Store(ctx context.Context, actorID, courseID uuid.UUID, raw []byte) (StoredMedia, error)
	Delete(ctx context.Context, mediaID uuid.UUID) error
}

// ReportContext supplies optional institution and course titles for exam
// reports without introducing cross-module SQL joins. Nil-safe in unit tests.
type ReportContext interface {
	InstitutionName(ctx context.Context) (string, error)
	CourseTitle(ctx context.Context, courseID uuid.UUID) (string, error)
}

// Dependencies are what a Service works with. Presence, Media, and Reports are
// optional (nil in offline/unit fixtures); Groups is required to filter
// attempts by group.
type Dependencies struct {
	Store      Store
	Activities Activities
	Courses    Courses
	Enrolments Enrolments
	Groups     Groups
	Directory  Directory
	Authorizer Authorizer
	Publisher  Publisher
	Signals    Signals
	Tickets    Tickets
	Presence   PresenceStore
	Media      CourseMedia
	Reports    ReportContext
	Logger     *slog.Logger
}

// Service holds the quiz business rules and permission checks.
type Service struct {
	store      Store
	activities Activities
	courses    Courses
	enrolments Enrolments
	groups     Groups
	directory  Directory
	authorizer Authorizer
	publisher  Publisher
	signals    Signals
	tickets    Tickets
	presence   PresenceStore
	media      CourseMedia
	reports    ReportContext
	logger     *slog.Logger
	now        func() time.Time
	shuffle    shuffleFunc
	pick       pickFunc
}

// NewService creates a Service.
func NewService(deps Dependencies) *Service {
	return &Service{
		store: deps.Store, activities: deps.Activities, courses: deps.Courses,
		enrolments: deps.Enrolments, groups: deps.Groups, directory: deps.Directory,
		authorizer: deps.Authorizer, publisher: deps.Publisher, signals: deps.Signals,
		tickets: deps.Tickets, presence: deps.Presence, media: deps.Media, reports: deps.Reports,
		logger: deps.Logger, now: time.Now, shuffle: cryptoShuffle, pick: cryptoPick,
	}
}

// SetReportContext attaches institution and course metadata lookup for exam
// reports after services have been constructed.
func (s *Service) SetReportContext(rc ReportContext) {
	s.reports = rc
}

// clock is the current time as the database stores it.
func (s *Service) clock() time.Time {
	return s.now().UTC().Truncate(time.Microsecond)
}

// ---- permissions ----

func (s *Service) can(ctx context.Context, userID uuid.UUID, capability string, contextType rbac.ContextType, id uuid.UUID) (bool, error) {
	return s.authorizer.Can(ctx, userID, capability, contextType, &id)
}

func (s *Service) require(ctx context.Context, userID uuid.UUID, capability string, contextType rbac.ContextType, id uuid.UUID) error {
	allowed, err := s.can(ctx, userID, capability, contextType, id)
	if err != nil {
		return err
	}
	if !allowed {
		return fmt.Errorf("quiz: missing %s: %w", capability, apperr.ErrForbidden)
	}
	return nil
}

// manageBank checks that the user may edit the question bank of a live course.
func (s *Service) manageBank(ctx context.Context, userID, courseID uuid.UUID) error {
	if err := s.courses.Live(ctx, courseID); err != nil {
		return err
	}
	return s.require(ctx, userID, CapManage, rbac.ContextCourse, courseID)
}

// isStaff reports whether the user sees every result of the quiz.
func (s *Service) isStaff(ctx context.Context, userID, quizID uuid.UUID) (bool, error) {
	for _, capability := range []string{CapGrade, CapManage} {
		allowed, err := s.can(ctx, userID, capability, rbac.ContextActivity, quizID)
		if err != nil || allowed {
			return allowed, err
		}
	}
	return false, nil
}

// isQuiz turns an activity of another kind into apperr.ErrNotFound.
func isQuiz(activity Activity) error {
	if activity.Kind != kindQuiz {
		return fmt.Errorf("quiz: activity is a %s: %w", activity.Kind, apperr.ErrNotFound)
	}
	return nil
}

// readable loads a quiz for a user who may read it.
func (s *Service) readable(ctx context.Context, userID, quizID uuid.UUID) (Quiz, error) {
	activity, err := s.activities.View(ctx, userID, quizID)
	if err != nil {
		return Quiz{}, err
	}
	return s.load(ctx, activity)
}

// privileged loads a quiz for a user holding the capability on it.
func (s *Service) privileged(ctx context.Context, userID, quizID uuid.UUID, capability string) (Quiz, error) {
	activity, err := s.activities.Find(ctx, quizID)
	if err != nil {
		return Quiz{}, err
	}
	if err = isQuiz(activity); err != nil {
		return Quiz{}, err
	}
	if err = s.require(ctx, userID, capability, rbac.ContextActivity, activity.ID); err != nil {
		return Quiz{}, err
	}
	return s.load(ctx, activity)
}

func (s *Service) load(ctx context.Context, activity Activity) (Quiz, error) {
	if err := isQuiz(activity); err != nil {
		return Quiz{}, err
	}
	settings, err := s.store.GetQuiz(ctx, activity.ID)
	if err != nil {
		return Quiz{}, err
	}
	return Quiz{Activity: activity, Settings: settings}, nil
}

// ---- question bank ----

// CreateQuestion adds a question to the bank of a course. If input.CategoryID
// is omitted, it is placed into the course's Default question category.
func (s *Service) CreateQuestion(ctx context.Context, actorID, courseID uuid.UUID, input NewQuestion) (Question, error) {
	question, err := normalizeQuestion(Question{
		CourseID: courseID, CategoryID: input.CategoryID, Kind: input.Kind, Prompt: input.Prompt, Payload: input.Payload,
		DefaultPoints: valueOr(input.DefaultPoints, DefaultPoints), Tags: input.Tags, CreatedBy: actorID,
	})
	if err != nil {
		return Question{}, err
	}
	if err = s.manageBank(ctx, actorID, courseID); err != nil {
		return Question{}, fmt.Errorf("quiz.CreateQuestion: %w", err)
	}
	if question.ID, err = uuid.NewV7(); err != nil {
		return Question{}, fmt.Errorf("quiz.CreateQuestion: %w", err)
	}

	var created Question
	err = s.store.InTx(ctx, func(q Querier) error {
		if question.CategoryID != nil {
			if _, txErr := q.GetQuestionCategory(ctx, courseID, *question.CategoryID); txErr != nil {
				if errors.Is(txErr, apperr.ErrNotFound) {
					return apperr.Invalid("category_id", "category does not exist in this course")
				}
				return txErr
			}
		} else {
			def, txErr := s.ensureDefaultCategory(ctx, q, courseID, actorID)
			if txErr != nil {
				return txErr
			}
			question.CategoryID = &def.ID
		}
		var txErr error
		created, txErr = q.CreateQuestion(ctx, question)
		return txErr
	})
	if err != nil {
		return Question{}, fmt.Errorf("quiz.CreateQuestion: %w", err)
	}
	return created, nil
}

// bankQuestion loads a live question for a user who may edit its bank.
func (s *Service) bankQuestion(ctx context.Context, actorID, questionID uuid.UUID) (Question, error) {
	question, err := s.store.GetQuestion(ctx, questionID)
	if err != nil {
		return Question{}, err
	}
	if err = s.manageBank(ctx, actorID, question.CourseID); err != nil {
		return Question{}, err
	}
	return question, nil
}

// GetQuestion returns a question with its answer key.
func (s *Service) GetQuestion(ctx context.Context, actorID, questionID uuid.UUID) (Question, error) {
	question, err := s.bankQuestion(ctx, actorID, questionID)
	if err != nil {
		return Question{}, fmt.Errorf("quiz.GetQuestion: %w", err)
	}
	return question, nil
}

// ListQuestions returns a page of the bank of a course, newest first.
func (s *Service) ListQuestions(ctx context.Context, actorID, courseID uuid.UUID, filter QuestionFilter, page Page) (QuestionPage, error) {
	filter, err := normalizeFilter(filter)
	if err != nil {
		return QuestionPage{}, err
	}
	if err = s.manageBank(ctx, actorID, courseID); err != nil {
		return QuestionPage{}, fmt.Errorf("quiz.ListQuestions: %w", err)
	}
	if filter.CategoryID != nil {
		if filter.IncludeSubcategories {
			ids, subErr := s.store.ListQuestionCategorySubtreeIDs(ctx, courseID, *filter.CategoryID)
			if subErr != nil {
				return QuestionPage{}, fmt.Errorf("quiz.ListQuestions: %w", subErr)
			}
			if len(ids) == 0 {
				return QuestionPage{Items: []Question{}, Total: 0, Page: page}, nil
			}
			filter.CategoryIDs = ids
		} else {
			filter.CategoryIDs = []uuid.UUID{*filter.CategoryID}
		}
	}
	questions, total, err := s.store.ListQuestions(ctx, courseID, filter, page)
	if err != nil {
		return QuestionPage{}, fmt.Errorf("quiz.ListQuestions: %w", err)
	}
	return QuestionPage{Items: questions, Total: total, Page: page}, nil
}

// UpdateQuestion changes a question. The kind is fixed. Attempts already graded
// keep their grades; attempts graded later use the question as it is then. It
// cannot leave a category that needs it for the random slots of a live quiz.
func (s *Service) UpdateQuestion(ctx context.Context, actorID, questionID uuid.UUID, changes QuestionChanges) (Question, error) {
	found, err := s.bankQuestion(ctx, actorID, questionID)
	if err != nil {
		return Question{}, fmt.Errorf("quiz.UpdateQuestion: %w", err)
	}
	// Forms send the category with every save, most often the same one. If the
	// question moves between this look and the lock, every quiz counts as live.
	var deletedQuizzes map[uuid.UUID]bool
	if changes.CategoryID != nil && valueOr(found.CategoryID, uuid.Nil) != *changes.CategoryID {
		if deletedQuizzes, err = s.deletedQuizzes(ctx, found.CourseID, nil); err != nil {
			return Question{}, fmt.Errorf("quiz.UpdateQuestion: %w", err)
		}
	}
	var updated Question
	err = s.store.InTx(ctx, func(q Querier) error {
		if changes.CategoryID != nil {
			// Before the question row, as in deletes and moves.
			if txErr := q.LockQuestionCategoryTree(ctx, found.CourseID); txErr != nil {
				return txErr
			}
		}
		question, txErr := q.LockQuestion(ctx, questionID)
		if txErr != nil {
			return txErr
		}
		moves := changes.CategoryID != nil && valueOr(question.CategoryID, uuid.Nil) != *changes.CategoryID
		if changes.CategoryID != nil {
			if _, catErr := q.GetQuestionCategory(ctx, question.CourseID, *changes.CategoryID); catErr != nil {
				if errors.Is(catErr, apperr.ErrNotFound) {
					return apperr.Invalid("category_id", "category does not exist in this course")
				}
				return catErr
			}
			question.CategoryID = changes.CategoryID
		}
		apply(&question.Prompt, changes.Prompt)
		apply(&question.Payload, changes.Payload)
		apply(&question.DefaultPoints, changes.DefaultPoints)
		apply(&question.Tags, changes.Tags)
		if question, txErr = normalizeQuestion(question); txErr != nil {
			return txErr
		}
		if moves {
			txErr = guardPools(ctx, q, question.CourseID, deletedQuizzes, func(bank bankLayout) {
				bank.moveQuestions([]uuid.UUID{questionID}, *changes.CategoryID)
			})
			if txErr != nil {
				return txErr
			}
		}
		updated, txErr = q.UpdateQuestion(ctx, question)
		return txErr
	})
	if err != nil {
		return Question{}, fmt.Errorf("quiz.UpdateQuestion: %w", err)
	}
	return updated, nil
}

// ---- quizzes ----

// CreateQuiz appends a quiz to a section. The activity and its settings are
// written in one transaction.
func (s *Service) CreateQuiz(ctx context.Context, actorID, courseID, sectionID uuid.UUID, input NewQuiz) (QuizDetail, error) {
	settings, err := normalizeSettings(Settings{
		Instructions: input.Instructions, TimeLimitSeconds: input.TimeLimitSeconds,
		OpenAt: input.OpenAt, CloseAt: input.CloseAt,
		MaxAttempts:      valueOr(input.MaxAttempts, DefaultMaxAttempts),
		GradingMethod:    valueOr(input.GradingMethod, GradingMethodHighest),
		ExamMode:         valueOr(input.ExamMode, ExamModeStandard),
		ShuffleQuestions: input.ShuffleQuestions, ShuffleOptions: input.ShuffleOptions,
		MixSections:     input.MixSections,
		ShowResultsMode: valueOr(input.ShowResultsMode, ResultsAfterClose),
		MaxScore:        valueOr(input.MaxScore, DefaultMaxScore),
	})
	if err != nil {
		return QuizDetail{}, err
	}
	// activity:manage on the section, then quiz:manage on the course.
	if err = s.activities.AuthorizeSection(ctx, actorID, courseID, sectionID); err != nil {
		return QuizDetail{}, fmt.Errorf("quiz.CreateQuiz: %w", err)
	}
	if err = s.require(ctx, actorID, CapManage, rbac.ContextCourse, courseID); err != nil {
		return QuizDetail{}, fmt.Errorf("quiz.CreateQuiz: %w", err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return QuizDetail{}, fmt.Errorf("quiz.CreateQuiz: %w", err)
	}

	var created Quiz
	err = s.store.InTx(ctx, func(q Querier) (txErr error) {
		created.Activity, txErr = q.CreateActivity(ctx, Activity{
			ID: id, CourseID: courseID, SectionID: sectionID, Kind: kindQuiz,
			Title: input.Title, Summary: input.Summary, IsVisible: input.IsVisible, CreatedBy: actorID,
		})
		if txErr != nil {
			return txErr
		}
		settings.ActivityID = created.Activity.ID
		created.Settings, txErr = q.CreateQuiz(ctx, settings)
		return txErr
	})
	if err != nil {
		return QuizDetail{}, fmt.Errorf("quiz.CreateQuiz: %w", err)
	}

	s.activities.AnnounceCreated(ctx, created.Activity, actorID)
	return QuizDetail{Quiz: created, MyAttempts: []Attempt{}, Questions: []QuizQuestionDetail{}}, nil
}

// GetQuiz returns a quiz with the caller's attempts, and its questions for the
// holders of quiz:manage.
func (s *Service) GetQuiz(ctx context.Context, userID, quizID uuid.UUID) (QuizDetail, error) {
	found, err := s.readable(ctx, userID, quizID)
	if err != nil {
		return QuizDetail{}, fmt.Errorf("quiz.GetQuiz: %w", err)
	}
	detail, err := s.detail(ctx, userID, found)
	if err != nil {
		return QuizDetail{}, fmt.Errorf("quiz.GetQuiz: %w", err)
	}
	return detail, nil
}

func (s *Service) detail(ctx context.Context, userID uuid.UUID, found Quiz) (QuizDetail, error) {
	detail := QuizDetail{Quiz: found}
	listed, err := s.store.ListQuizQuestions(ctx, found.Activity.ID)
	if err != nil {
		return QuizDetail{}, err
	}
	detail.QuestionCount = len(listed)
	for _, entry := range listed {
		detail.TotalPoints += entry.Points
	}
	detail.TotalPoints = round2(detail.TotalPoints)
	sections, err := s.store.ListSections(ctx, found.Activity.ID)
	if err != nil {
		return QuizDetail{}, err
	}
	detail.Sections = sectionDetails(sections, listed)

	if detail.MyAttempts, err = s.store.ListUserAttempts(ctx, found.Activity.ID, userID); err != nil {
		return QuizDetail{}, err
	}
	staff, err := s.isStaff(ctx, userID, found.Activity.ID)
	if err != nil {
		return QuizDetail{}, err
	}
	now := s.clock()
	for i, attempt := range detail.MyAttempts {
		if !staff && !resultsVisible(found.Settings.ShowResultsMode, found.Settings.CloseAt, attempt.Status, now) {
			detail.MyAttempts[i] = withoutResults(attempt)
		}
	}

	manager, err := s.can(ctx, userID, CapManage, rbac.ContextActivity, found.Activity.ID)
	if err != nil || !manager {
		return detail, err
	}
	if err = s.authorDetail(ctx, userID, found, listed, &detail); err != nil {
		return QuizDetail{}, err
	}
	return detail, nil
}

// authorDetail adds what holders of quiz:manage see: the slots with their
// questions or pools, whether the list is locked, and their latest preview.
func (s *Service) authorDetail(ctx context.Context, userID uuid.UUID, found Quiz, listed []QuizQuestion, detail *QuizDetail) error {
	locked, err := s.store.QuizHasAttempts(ctx, found.Activity.ID)
	if err != nil {
		return err
	}
	detail.QuestionsLocked = &locked

	preview, err := s.store.GetLatestPreviewAttempt(ctx, found.Activity.ID, userID)
	switch {
	case err == nil:
		detail.PreviewAttempt = &preview
	case !errors.Is(err, apperr.ErrNotFound):
		return err
	}

	questions, err := s.store.QuestionsByID(ctx, fixedIDs(listed))
	if err != nil {
		return err
	}
	available, err := availableCounts(ctx, s.store, found.Activity.CourseID, listed)
	if err != nil {
		return err
	}
	categories := map[uuid.UUID]*QuestionCategory{}
	detail.Questions = make([]QuizQuestionDetail, 0, len(listed))
	for _, entry := range listed {
		if entry.SlotType != SlotRandom {
			if question, ok := questions[entry.QuestionID]; ok {
				detail.Questions = append(detail.Questions, QuizQuestionDetail{QuizQuestion: entry, Question: &question})
			}
			continue
		}
		key := entry.pool()
		category, seen := categories[key.CategoryID]
		if !seen {
			loaded, findErr := s.store.GetQuestionCategory(ctx, found.Activity.CourseID, key.CategoryID)
			switch {
			case findErr == nil:
				category = &loaded
			case !errors.Is(findErr, apperr.ErrNotFound):
				return findErr
			}
			categories[key.CategoryID] = category
		}
		detail.Questions = append(detail.Questions, QuizQuestionDetail{
			QuizQuestion: entry, Category: category, AvailableCount: available[key],
		})
	}
	return nil
}

// UpdateQuiz changes a quiz. Running attempts keep the deadline, points,
// maximum score and way of showing sub-tests they started with. The maximum
// score of a quiz with sub-tests does not change here.
func (s *Service) UpdateQuiz(ctx context.Context, actorID, quizID uuid.UUID, changes QuizChanges) (QuizDetail, error) {
	current, err := s.privileged(ctx, actorID, quizID, CapManage)
	if err != nil {
		return QuizDetail{}, fmt.Errorf("quiz.UpdateQuiz: %w", err)
	}
	// The title, summary and visibility belong to the activity.
	if !changes.Activity.empty() {
		if err = s.require(ctx, actorID, CapActivityManage, rbac.ContextActivity, quizID); err != nil {
			return QuizDetail{}, fmt.Errorf("quiz.UpdateQuiz: %w", err)
		}
	}

	updated := Quiz{Activity: current.Activity}
	var prevGradingMethod string
	err = s.store.InTx(ctx, func(q Querier) (txErr error) {
		// The activity row is locked before the quiz row.
		if !changes.Activity.empty() {
			if updated.Activity, txErr = q.UpdateActivity(ctx, quizID, changes.Activity); txErr != nil {
				return txErr
			}
		}
		settings, txErr := q.LockQuizForUpdate(ctx, quizID)
		if txErr != nil {
			return txErr
		}
		prevGradingMethod = settings.GradingMethod
		apply(&settings.Instructions, changes.Instructions)
		apply(&settings.MaxAttempts, changes.MaxAttempts)
		apply(&settings.GradingMethod, changes.GradingMethod)
		apply(&settings.ExamMode, changes.ExamMode)
		apply(&settings.ShuffleQuestions, changes.ShuffleQuestions)
		apply(&settings.ShuffleOptions, changes.ShuffleOptions)
		apply(&settings.MixSections, changes.MixSections)
		apply(&settings.ShowResultsMode, changes.ShowResultsMode)
		if changes.MaxScore != nil {
			sections, listErr := q.ListSections(ctx, quizID)
			if listErr != nil {
				return listErr
			}
			// With sub-tests the maximum is their sum, see syncMaxScore.
			if len(sections) == 0 {
				settings.MaxScore = *changes.MaxScore
			}
		}
		if changes.TimeLimitSeconds.Set {
			settings.TimeLimitSeconds = changes.TimeLimitSeconds.Value
		}
		if changes.OpenAt.Set {
			settings.OpenAt = changes.OpenAt.Value
		}
		if changes.CloseAt.Set {
			settings.CloseAt = changes.CloseAt.Value
		}
		if settings, txErr = normalizeSettings(settings); txErr != nil {
			return txErr
		}
		updated.Settings, txErr = q.UpdateQuiz(ctx, settings)
		return txErr
	})
	if err != nil {
		return QuizDetail{}, fmt.Errorf("quiz.UpdateQuiz: %w", err)
	}

	if !changes.Activity.empty() {
		s.activities.AnnounceUpdated(ctx, updated.Activity, actorID)
	}
	if updated.Settings.GradingMethod != prevGradingMethod {
		s.reaggregateQuizGrades(ctx, updated, &actorID)
	}
	detail, err := s.detail(ctx, actorID, updated)
	if err != nil {
		return QuizDetail{}, fmt.Errorf("quiz.UpdateQuiz: %w", err)
	}
	return detail, nil
}

// reaggregateQuizGrades recalculates and publishes the aggregated quiz.graded
// event for every participant who has at least one non-preview graded attempt
// on updated, after UpdateQuiz commits a grading_method change.
func (s *Service) reaggregateQuizGrades(ctx context.Context, updated Quiz, actorID *uuid.UUID) {
	all, err := s.store.ListGradedQuizAttempts(ctx, updated.Activity.ID)
	if err != nil {
		s.logger.ErrorContext(ctx, "reaggregate quiz grades: list attempts",
			slog.String("quiz_id", updated.Activity.ID.String()), slog.Any("error", err))
		return
	}
	if len(all) == 0 {
		return
	}
	// Rows come ordered by (user_id, attempt_number, id).
	now := s.clock()
	for i := 0; i < len(all); {
		j := i + 1
		for j < len(all) && all[j].UserID == all[i].UserID {
			j++
		}
		userAttempts := all[i:j]
		i = j

		score, ok := aggregateQuizScore(updated.Settings.GradingMethod, updated.Settings.MaxScore, userAttempts)
		if !ok {
			continue
		}
		effectiveAt := now
		for _, a := range userAttempts {
			if a.GradedAt.After(effectiveAt) {
				effectiveAt = a.GradedAt.Add(time.Microsecond)
			}
		}
		last := userAttempts[len(userAttempts)-1]
		s.publish(ctx, QuizGraded{
			CourseID:   updated.Activity.CourseID,
			ActivityID: updated.Activity.ID,
			AttemptID:  last.ID,
			UserID:     last.UserID,
			Title:      updated.Activity.Title,
			Score:      score,
			MaxScore:   updated.Settings.MaxScore,
			GradedBy:   actorID,
			GradedAt:   effectiveAt,
			Aggregated: true,
		})
	}
}

// SetQuizQuestions replaces the slots of a quiz, in the order given: fixed
// questions, which must be live questions of the quiz's course, and random
// slots, which draw from a category of the course for each attempt. The bank
// must hold enough questions for the random slots besides the fixed ones. The
// quiz must not have real attempts yet, which are graded against the list they
// started with; previews are removed instead, as the list they showed is gone.
// The slots of a quiz with sub-tests are stored sub-test by sub-test.
func (s *Service) SetQuizQuestions(ctx context.Context, actorID, quizID uuid.UUID, choices []QuestionChoice) (QuizDetail, error) {
	choices, err := normalizeChoices(choices)
	if err != nil {
		return QuizDetail{}, err
	}
	found, err := s.privileged(ctx, actorID, quizID, CapManage)
	if err != nil {
		return QuizDetail{}, fmt.Errorf("quiz.SetQuizQuestions: %w", err)
	}

	err = s.store.InTx(ctx, func(q Querier) error {
		settings, txErr := lockForEdit(ctx, q, quizID)
		if txErr != nil {
			return txErr
		}
		sections, txErr := q.ListSections(ctx, quizID)
		if txErr != nil {
			return txErr
		}
		ids := make([]uuid.UUID, 0, len(choices))
		for _, choice := range choices {
			if choice.SlotType == SlotFixed {
				ids = append(ids, choice.QuestionID)
			}
		}
		if len(ids) < len(choices) {
			// Random slots count on the pools of the bank: until commit, no question
			// of them is deleted or moved. Taken before the question rows, as deletes
			// and moves do.
			if txErr = q.LockQuestionCategoryTree(ctx, found.Activity.CourseID); txErr != nil {
				return txErr
			}
		}
		live, txErr := q.LockCourseQuestions(ctx, found.Activity.CourseID, ids)
		if txErr != nil {
			return txErr
		}
		byID := make(map[uuid.UUID]Question, len(live))
		for _, question := range live {
			byID[question.ID] = question
		}
		listed := make([]QuizQuestion, len(choices))
		for i, choice := range choices {
			entry := QuizQuestion{
				SlotType: choice.SlotType, Position: int32(i), // #nosec G115 -- at most maxQuizQuestions
				PageNumber: *choice.PageNumber, SectionID: choice.SectionID,
			}
			if choice.SectionID != nil && indexOfSection(sections, *choice.SectionID) < 0 {
				return apperr.Invalid("section_id", "sub-test "+choice.SectionID.String()+" is not one of this quiz")
			}
			if choice.SlotType == SlotRandom {
				entry.CategoryID, entry.IncludeSubcategories = choice.CategoryID, choice.IncludeSubcategories
				entry.Points = valueOr(choice.Points, DefaultPoints)
			} else {
				question, ok := byID[choice.QuestionID]
				if !ok {
					return apperr.Invalid("questions", "question "+choice.QuestionID.String()+
						" is not in the question bank of this course")
				}
				entry.QuestionID, entry.Points = question.ID, valueOr(choice.Points, question.DefaultPoints)
			}
			listed[i] = entry
		}
		if txErr = checkRandomSlots(ctx, q, found.Activity.CourseID, listed); txErr != nil {
			return txErr
		}
		if txErr = q.ReplaceQuizQuestions(ctx, quizID, groupBySection(listed, sections)); txErr != nil {
			return txErr
		}
		if found.Settings, _, txErr = syncMaxScore(ctx, q, settings); txErr != nil {
			return txErr
		}
		return q.DeleteQuizPreviewAttempts(ctx, quizID)
	})
	if err != nil {
		return QuizDetail{}, fmt.Errorf("quiz.SetQuizQuestions: %w", err)
	}

	detail, err := s.detail(ctx, actorID, found)
	if err != nil {
		return QuizDetail{}, fmt.Errorf("quiz.SetQuizQuestions: %w", err)
	}
	return detail, nil
}

// RepaginateQuiz puts perPage slots on each page of a quiz, in its order, or
// every slot on page 1 for 0. Like SetQuizQuestions, it is refused once the
// quiz has real attempts, and removes the previews.
func (s *Service) RepaginateQuiz(ctx context.Context, actorID, quizID uuid.UUID, perPage int) (QuizDetail, error) {
	if perPage < 0 || perPage > MaxQuestionsPerPage {
		return QuizDetail{}, apperr.Invalid("questions_per_page", "must be between 0 and 50")
	}
	found, err := s.privileged(ctx, actorID, quizID, CapManage)
	if err != nil {
		return QuizDetail{}, fmt.Errorf("quiz.RepaginateQuiz: %w", err)
	}
	err = s.store.InTx(ctx, func(q Querier) error {
		if _, txErr := lockForEdit(ctx, q, quizID); txErr != nil {
			return txErr
		}
		if txErr := q.RepaginateQuizQuestions(ctx, quizID, int32(perPage)); txErr != nil { // #nosec G115 -- range checked above
			return txErr
		}
		return q.DeleteQuizPreviewAttempts(ctx, quizID)
	})
	if err != nil {
		return QuizDetail{}, fmt.Errorf("quiz.RepaginateQuiz: %w", err)
	}
	detail, err := s.detail(ctx, actorID, found)
	if err != nil {
		return QuizDetail{}, fmt.Errorf("quiz.RepaginateQuiz: %w", err)
	}
	return detail, nil
}

// lockForEdit locks a quiz to change its slots or sub-tests, which real
// attempts forbid.
func lockForEdit(ctx context.Context, q Querier, quizID uuid.UUID) (Settings, error) {
	settings, err := q.LockQuizForUpdate(ctx, quizID)
	if err != nil {
		return Settings{}, err
	}
	attempted, err := q.QuizHasAttempts(ctx, quizID)
	if err != nil {
		return Settings{}, err
	}
	if attempted {
		return Settings{}, apperr.Conflict(CodeQuizHasAttempts, "the quiz has attempts, its questions can no longer change")
	}
	return settings, nil
}

// ---- helpers ----

// publish is called only after a successful commit. Failures are logged because
// the change itself already happened.
func (s *Service) publish(ctx context.Context, event eventbus.Event) {
	if err := s.publisher.PublishAsync(ctx, event); err != nil {
		s.logger.ErrorContext(ctx, "publish event",
			slog.String("event", event.EventName()), slog.Any("error", err))
	}
}

func apply[T any](target, value *T) {
	if value != nil {
		*target = *value
	}
}

func valueOr[T any](value *T, fallback T) T {
	if value != nil {
		return *value
	}
	return fallback
}
