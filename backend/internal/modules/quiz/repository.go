package quiz

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/db"
)

const (
	uniqueViolation     = "23505"
	foreignKeyViolation = "23503"
	deadlockDetected    = "40P01"
)

// questionForeignKeys are checked at commit: the deferred references from quiz
// lists and answers to the question bank.
var questionForeignKeys = map[string]bool{
	"quiz_questions_question_id_fkey": true,
	"quiz_responses_question_id_fkey": true,
}

// ActivityWriter lets the activity module write its own table inside the
// transaction that writes a quiz, so that one never exists without the other.
type ActivityWriter interface {
	CreateActivity(ctx context.Context, tx pgx.Tx, activity Activity) (Activity, error)
	UpdateActivity(ctx context.Context, tx pgx.Tx, id uuid.UUID, changes ActivityChanges) (Activity, error)
}

// Timer is what the exam timer of an attempt depends on.
type Timer struct {
	AttemptID    uuid.UUID
	Status       string
	DeadlineAt   *time.Time
	SubmittedAt  *time.Time
	SubmitReason string
}

// AutoGrade is what the grader decided for one answer.
type AutoGrade struct {
	QuestionID uuid.UUID
	Correct    *bool
	Points     float64
}

// ManualGrade is a grader's decision on one answer.
type ManualGrade struct {
	Points   float64
	Feedback string
	GradedBy uuid.UUID
	GradedAt time.Time
}

// Repository persists the quiz tables. It translates driver errors into apperr
// sentinels.
type Repository struct {
	queries
	pool       *pgxpool.Pool
	activities ActivityWriter
}

var _ Store = (*Repository)(nil)

// NewRepository creates a Repository on pool.
func NewRepository(pool *pgxpool.Pool, activities ActivityWriter) *Repository {
	return &Repository{queries: queries{q: sqlcdb.New(pool)}, pool: pool, activities: activities}
}

// InTx runs fn in one transaction. A nil result means it was committed. fn must
// not use anything that needs a second connection.
//
// References to the question bank are checked at commit, so a question deleted
// by a concurrent transaction surfaces here, as the conflict question_removed.
func (r *Repository) InTx(ctx context.Context, fn func(Querier) error) error {
	err := db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		return fn(queries{q: sqlcdb.New(tx), tx: tx, activities: r.activities})
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation && questionForeignKeys[pgErr.ConstraintName] {
		return fmt.Errorf("quiz.InTx: %w: %w",
			apperr.Conflict(CodeQuestionRemoved, "a question was deleted meanwhile, reload the question bank"), err)
	}
	return err
}

// CreateActivity is only available inside InTx.
func (r *Repository) CreateActivity(context.Context, Activity) (Activity, error) {
	return Activity{}, errors.New("quiz.CreateActivity: requires a transaction")
}

// UpdateActivity is only available inside InTx.
func (r *Repository) UpdateActivity(context.Context, uuid.UUID, ActivityChanges) (Activity, error) {
	return Activity{}, errors.New("quiz.UpdateActivity: requires a transaction")
}

// queries implements Querier on either the pool or a transaction.
type queries struct {
	q          *sqlcdb.Queries
	tx         pgx.Tx
	activities ActivityWriter
}

// The activity module reports its own domain errors, which pass through.
func (s queries) CreateActivity(ctx context.Context, activity Activity) (Activity, error) {
	return s.activities.CreateActivity(ctx, s.tx, activity)
}

func (s queries) UpdateActivity(ctx context.Context, id uuid.UUID, changes ActivityChanges) (Activity, error) {
	return s.activities.UpdateActivity(ctx, s.tx, id, changes)
}

func translate(operation string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("quiz.%s: %w", operation, apperr.ErrNotFound)
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case uniqueViolation:
			if pgErr.ConstraintName == "question_categories_sibling_name_unique" {
				return fmt.Errorf("quiz.%s: %w: %w", operation,
					apperr.Conflict(CodeQuestionCategoryNameTaken, "a question category with this name already exists here"), err)
			}
			return fmt.Errorf("quiz.%s: %w: %w", operation, apperr.ErrConflict, err)
		case deadlockDetected:
			return fmt.Errorf("quiz.%s: %w: %w", operation, apperr.ErrConflict, err)
		case foreignKeyViolation:
			// The quiz, attempt or user was removed while the request was running.
			return fmt.Errorf("quiz.%s: %w: %w", operation, apperr.ErrNotFound, err)
		}
	}
	return fmt.Errorf("quiz.%s: %w", operation, err)
}

// ---- conversions ----

func questionFrom(row sqlcdb.GetQuestionRow) (Question, error) {
	question := Question{
		ID: row.ID, CourseID: row.CourseID, CategoryID: row.CategoryID, Kind: row.Kind, Prompt: row.Prompt,
		DefaultPoints: row.DefaultPoints, Tags: row.Tags, CreatedBy: row.CreatedBy,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
	if err := json.Unmarshal(row.Payload, &question.Payload); err != nil {
		return Question{}, fmt.Errorf("quiz: decode payload of question %s: %w", row.ID, err)
	}
	if question.Tags == nil {
		question.Tags = []string{}
	}
	return question, nil
}

// questionRow is the column set every question query returns.
type questionRow = struct {
	ID            uuid.UUID  `json:"id"`
	CourseID      uuid.UUID  `json:"course_id"`
	CategoryID    *uuid.UUID `json:"category_id"`
	Kind          string     `json:"kind"`
	Prompt        string     `json:"prompt"`
	Payload       []byte     `json:"payload"`
	DefaultPoints float64    `json:"default_points"`
	Tags          []string   `json:"tags"`
	CreatedBy     uuid.UUID  `json:"created_by"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

func questionsFrom[T ~questionRow](rows []T) ([]Question, error) {
	questions := make([]Question, len(rows))
	for i, row := range rows {
		question, err := questionFrom(sqlcdb.GetQuestionRow(row))
		if err != nil {
			return nil, err
		}
		questions[i] = question
	}
	return questions, nil
}

func attemptFrom(row sqlcdb.GetAttemptRow) (Attempt, error) {
	attempt := Attempt{
		ID: row.ID, QuizID: row.QuizID, UserID: row.UserID, Number: row.AttemptNumber,
		Status: row.Status, StartedAt: row.StartedAt, DeadlineAt: row.DeadlineAt,
		SubmittedAt: row.SubmittedAt, Score: row.Score, MaxScore: row.MaxScore,
		GradedAt: row.GradedAt, SubmitReason: row.SubmitReason, IsPreview: row.IsPreview,
		MixSections: row.MixSections,
	}
	if err := json.Unmarshal(row.QuestionOrder, &attempt.Slots); err != nil {
		return Attempt{}, fmt.Errorf("quiz: decode question order of attempt %s: %w", row.ID, err)
	}
	if err := json.Unmarshal(row.SectionSnapshot, &attempt.Sections); err != nil {
		return Attempt{}, fmt.Errorf("quiz: decode sub-tests of attempt %s: %w", row.ID, err)
	}
	if err := json.Unmarshal(row.SectionScores, &attempt.SectionScores); err != nil {
		return Attempt{}, fmt.Errorf("quiz: decode sub-test scores of attempt %s: %w", row.ID, err)
	}
	return attempt, nil
}

// jsonArray encodes a list for a column that only takes arrays: nil becomes [].
func jsonArray[T any](list []T) ([]byte, error) {
	if list == nil {
		list = []T{}
	}
	return json.Marshal(list)
}

// attemptRow is the column set every attempt query returns.
type attemptRow = struct {
	ID              uuid.UUID  `json:"id"`
	QuizID          uuid.UUID  `json:"quiz_id"`
	UserID          uuid.UUID  `json:"user_id"`
	AttemptNumber   int32      `json:"attempt_number"`
	Status          string     `json:"status"`
	StartedAt       time.Time  `json:"started_at"`
	DeadlineAt      *time.Time `json:"deadline_at"`
	SubmittedAt     *time.Time `json:"submitted_at"`
	QuestionOrder   []byte     `json:"question_order"`
	Score           *float64   `json:"score"`
	MaxScore        float64    `json:"max_score"`
	GradedAt        *time.Time `json:"graded_at"`
	SubmitReason    string     `json:"submit_reason"`
	IsPreview       bool       `json:"is_preview"`
	SectionSnapshot []byte     `json:"section_snapshot"`
	SectionScores   []byte     `json:"section_scores"`
	MixSections     bool       `json:"mix_sections"`
}

// oneAttempt converts the result of a query for one attempt.
func oneAttempt[T ~attemptRow](operation string, row T, err error) (Attempt, error) {
	if err != nil {
		return Attempt{}, translate(operation, err)
	}
	return attemptFrom(sqlcdb.GetAttemptRow(row))
}

func attemptsFrom[T ~attemptRow](rows []T) ([]Attempt, error) {
	attempts := make([]Attempt, len(rows))
	for i, row := range rows {
		attempt, err := attemptFrom(sqlcdb.GetAttemptRow(row))
		if err != nil {
			return nil, err
		}
		attempts[i] = attempt
	}
	return attempts, nil
}

func responseFrom(row sqlcdb.ListResponsesRow) (Response, error) {
	response := Response{
		QuestionID: row.QuestionID, Seq: row.Seq, IsCorrect: row.IsCorrect,
		PointsAwarded: row.PointsAwarded, Feedback: row.Feedback, GradedBy: row.GradedBy,
		GradedAt: row.GradedAt, AnsweredAt: row.AnsweredAt,
	}
	if err := json.Unmarshal(row.AnswerPayload, &response.Answer); err != nil {
		return Response{}, fmt.Errorf("quiz: decode answer to question %s: %w", row.QuestionID, err)
	}
	return response, nil
}

// ---- questions ----

func (s queries) CreateQuestion(ctx context.Context, question Question) (Question, error) {
	payload, err := json.Marshal(question.Payload)
	if err != nil {
		return Question{}, fmt.Errorf("quiz.CreateQuestion: %w", err)
	}
	row, err := s.q.CreateQuestion(ctx, sqlcdb.CreateQuestionParams{
		ID: question.ID, CourseID: question.CourseID, CategoryID: question.CategoryID, Kind: question.Kind, Prompt: question.Prompt,
		Payload: payload, DefaultPoints: question.DefaultPoints, Tags: question.Tags,
		CreatedBy: question.CreatedBy,
	})
	if err != nil {
		return Question{}, translate("CreateQuestion", err)
	}
	return questionFrom(sqlcdb.GetQuestionRow(row))
}

func (s queries) GetQuestion(ctx context.Context, id uuid.UUID) (Question, error) {
	row, err := s.q.GetQuestion(ctx, id)
	if err != nil {
		return Question{}, translate("GetQuestion", err)
	}
	return questionFrom(row)
}

func (s queries) LockQuestion(ctx context.Context, id uuid.UUID) (Question, error) {
	row, err := s.q.LockQuestion(ctx, id)
	if err != nil {
		return Question{}, translate("LockQuestion", err)
	}
	return questionFrom(sqlcdb.GetQuestionRow(row))
}

func (s queries) UpdateQuestion(ctx context.Context, question Question) (Question, error) {
	payload, err := json.Marshal(question.Payload)
	if err != nil {
		return Question{}, fmt.Errorf("quiz.UpdateQuestion: %w", err)
	}
	row, err := s.q.UpdateQuestion(ctx, sqlcdb.UpdateQuestionParams{
		ID: question.ID, CategoryID: question.CategoryID, Prompt: question.Prompt, Payload: payload,
		DefaultPoints: question.DefaultPoints, Tags: question.Tags,
	})
	if err != nil {
		return Question{}, translate("UpdateQuestion", err)
	}
	return questionFrom(sqlcdb.GetQuestionRow(row))
}

func (s queries) LockCourseQuestionsForDelete(ctx context.Context, courseID uuid.UUID, ids []uuid.UUID) ([]uuid.UUID, error) {
	live, err := s.q.LockCourseQuestionsForDelete(ctx, sqlcdb.LockCourseQuestionsForDeleteParams{Ids: ids, CourseID: courseID})
	return live, translate("LockCourseQuestionsForDelete", err)
}

func (s queries) DeleteQuestions(ctx context.Context, courseID uuid.UUID, ids []uuid.UUID) error {
	deleted, err := s.q.SoftDeleteQuestions(ctx, sqlcdb.SoftDeleteQuestionsParams{CourseID: courseID, Ids: ids})
	if err != nil {
		return translate("DeleteQuestions", err)
	}
	if deleted != int64(len(ids)) {
		return fmt.Errorf("quiz.DeleteQuestions: %w", apperr.ErrNotFound)
	}
	return nil
}

func (s queries) ListQuestions(ctx context.Context, courseID uuid.UUID, filter QuestionFilter, page Page) ([]Question, int64, error) {
	categoryIDs := filter.CategoryIDs
	if categoryIDs == nil {
		categoryIDs = []uuid.UUID{}
	}
	rows, err := s.q.ListQuestions(ctx, sqlcdb.ListQuestionsParams{
		CourseID: courseID, Kind: filter.Kind, Tag: filter.Tag, Search: filter.Search,
		CategoryIds: categoryIDs, PageLimit: page.Limit, PageOffset: page.Offset,
	})
	if err != nil {
		return nil, 0, translate("ListQuestions", err)
	}
	total, err := s.q.CountQuestions(ctx, sqlcdb.CountQuestionsParams{
		CourseID: courseID, Kind: filter.Kind, Tag: filter.Tag, Search: filter.Search,
		CategoryIds: categoryIDs,
	})
	if err != nil {
		return nil, 0, translate("ListQuestions", err)
	}
	questions, err := questionsFrom(rows)
	return questions, total, err
}

func (s queries) BulkMoveQuestions(ctx context.Context, courseID uuid.UUID, questionIDs []uuid.UUID, targetCategoryID uuid.UUID) (int64, error) {
	moved, err := s.q.BulkMoveQuestions(ctx, sqlcdb.BulkMoveQuestionsParams{
		CourseID: courseID, QuestionIds: questionIDs, TargetCategoryID: &targetCategoryID,
	})
	return moved, translate("BulkMoveQuestions", err)
}

// ---- question categories ----

type questionCategoryRow = struct {
	ID          uuid.UUID  `json:"id"`
	CourseID    uuid.UUID  `json:"course_id"`
	ParentID    *uuid.UUID `json:"parent_id"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Position    int32      `json:"position"`
	IsDefault   bool       `json:"is_default"`
	CreatedBy   *uuid.UUID `json:"created_by"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

func questionCategoryFrom[T ~questionCategoryRow](row T) QuestionCategory {
	r := questionCategoryRow(row)
	return QuestionCategory{
		ID:          r.ID,
		CourseID:    r.CourseID,
		ParentID:    r.ParentID,
		Name:        r.Name,
		Description: r.Description,
		Position:    r.Position,
		IsDefault:   r.IsDefault,
		CreatedBy:   r.CreatedBy,
		CreatedAt:   r.CreatedAt,
		UpdatedAt:   r.UpdatedAt,
	}
}

func (s queries) LockQuestionCategoryTree(ctx context.Context, courseID uuid.UUID) error {
	return translate("LockQuestionCategoryTree", s.q.LockQuestionCategoryTree(ctx, courseID.String()))
}

func (s queries) QuestionBankLayout(ctx context.Context, courseID uuid.UUID) (bankLayout, error) {
	categories, err := s.q.ListQuestionCategoryParents(ctx, courseID)
	if err != nil {
		return bankLayout{}, translate("ListQuestionCategoryParents", err)
	}
	places, err := s.q.ListCourseQuestionPlaces(ctx, courseID)
	if err != nil {
		return bankLayout{}, translate("ListCourseQuestionPlaces", err)
	}
	layout := bankLayout{
		parents:   make(map[uuid.UUID]uuid.UUID, len(categories)),
		questions: make(map[uuid.UUID][]uuid.UUID, len(categories)),
	}
	for _, category := range categories {
		layout.parents[category.ID] = valueOr(category.ParentID, uuid.Nil)
	}
	for _, place := range places {
		if place.CategoryID != nil {
			layout.questions[*place.CategoryID] = append(layout.questions[*place.CategoryID], place.ID)
		}
	}
	return layout, nil
}

func (s queries) EnsureDefaultQuestionCategory(ctx context.Context, id, courseID uuid.UUID, name string, createdBy *uuid.UUID) error {
	return translate("EnsureDefaultQuestionCategory", s.q.EnsureDefaultQuestionCategory(ctx, sqlcdb.EnsureDefaultQuestionCategoryParams{
		ID: id, CourseID: courseID, Name: name, CreatedBy: createdBy,
	}))
}

func (s queries) GetDefaultQuestionCategory(ctx context.Context, courseID uuid.UUID) (QuestionCategory, error) {
	row, err := s.q.GetDefaultQuestionCategory(ctx, courseID)
	if err != nil {
		return QuestionCategory{}, translate("GetDefaultQuestionCategory", err)
	}
	return questionCategoryFrom(row), nil
}

func (s queries) CreateQuestionCategory(ctx context.Context, category QuestionCategory) (QuestionCategory, error) {
	row, err := s.q.CreateQuestionCategory(ctx, sqlcdb.CreateQuestionCategoryParams{
		ID:          category.ID,
		CourseID:    category.CourseID,
		ParentID:    category.ParentID,
		Name:        category.Name,
		Description: category.Description,
		Position:    category.Position,
		CreatedBy:   category.CreatedBy,
	})
	if err != nil {
		return QuestionCategory{}, translate("CreateQuestionCategory", err)
	}
	return questionCategoryFrom(row), nil
}

func (s queries) ListQuestionCategoriesWithCounts(ctx context.Context, courseID uuid.UUID) ([]QuestionCategory, error) {
	rows, err := s.q.ListQuestionCategoriesWithCounts(ctx, courseID)
	if err != nil {
		return nil, translate("ListQuestionCategoriesWithCounts", err)
	}
	items := make([]QuestionCategory, len(rows))
	for i, row := range rows {
		items[i] = QuestionCategory{
			ID:            row.ID,
			CourseID:      row.CourseID,
			ParentID:      row.ParentID,
			Name:          row.Name,
			Description:   row.Description,
			Position:      row.Position,
			IsDefault:     row.IsDefault,
			QuestionCount: row.QuestionCount,
			CreatedBy:     row.CreatedBy,
			CreatedAt:     row.CreatedAt,
			UpdatedAt:     row.UpdatedAt,
		}
	}
	return items, nil
}

func (s queries) GetQuestionCategory(ctx context.Context, courseID, id uuid.UUID) (QuestionCategory, error) {
	row, err := s.q.GetQuestionCategory(ctx, sqlcdb.GetQuestionCategoryParams{ID: id, CourseID: courseID})
	if err != nil {
		return QuestionCategory{}, translate("GetQuestionCategory", err)
	}
	return questionCategoryFrom(row), nil
}

func (s queries) LockQuestionCategoryForUpdate(ctx context.Context, courseID, id uuid.UUID) (QuestionCategory, error) {
	row, err := s.q.LockQuestionCategoryForUpdate(ctx, sqlcdb.LockQuestionCategoryForUpdateParams{ID: id, CourseID: courseID})
	if err != nil {
		return QuestionCategory{}, translate("LockQuestionCategoryForUpdate", err)
	}
	return questionCategoryFrom(row), nil
}

func (s queries) LockQuestionCategoryForShare(ctx context.Context, courseID, id uuid.UUID) (QuestionCategory, error) {
	row, err := s.q.LockQuestionCategoryForShare(ctx, sqlcdb.LockQuestionCategoryForShareParams{ID: id, CourseID: courseID})
	if err != nil {
		return QuestionCategory{}, translate("LockQuestionCategoryForShare", err)
	}
	return questionCategoryFrom(row), nil
}

func (s queries) UpdateQuestionCategory(ctx context.Context, category QuestionCategory) (QuestionCategory, error) {
	row, err := s.q.UpdateQuestionCategory(ctx, sqlcdb.UpdateQuestionCategoryParams{
		ID:          category.ID,
		CourseID:    category.CourseID,
		ParentID:    category.ParentID,
		Name:        category.Name,
		Description: category.Description,
		Position:    category.Position,
	})
	if err != nil {
		return QuestionCategory{}, translate("UpdateQuestionCategory", err)
	}
	return questionCategoryFrom(row), nil
}

func (s queries) ListQuestionCategoryAncestorIDs(ctx context.Context, courseID, startID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := s.q.ListQuestionCategoryAncestorIDs(ctx, sqlcdb.ListQuestionCategoryAncestorIDsParams{
		StartID: startID, CourseID: courseID,
	})
	return ids, translate("ListQuestionCategoryAncestorIDs", err)
}

func (s queries) GetQuestionCategorySubtreeHeight(ctx context.Context, courseID, rootID uuid.UUID) (int32, error) {
	height, err := s.q.GetQuestionCategorySubtreeHeight(ctx, sqlcdb.GetQuestionCategorySubtreeHeightParams{
		RootID: rootID, CourseID: courseID,
	})
	return height, translate("GetQuestionCategorySubtreeHeight", err)
}

func (s queries) ListQuestionCategorySubtreeIDs(ctx context.Context, courseID, rootID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := s.q.ListQuestionCategorySubtreeIDs(ctx, sqlcdb.ListQuestionCategorySubtreeIDsParams{
		RootID: rootID, CourseID: courseID,
	})
	return ids, translate("ListQuestionCategorySubtreeIDs", err)
}

func (s queries) CountQuestionCategoryQuestions(ctx context.Context, courseID, categoryID uuid.UUID) (int64, error) {
	count, err := s.q.CountQuestionCategoryQuestions(ctx, sqlcdb.CountQuestionCategoryQuestionsParams{
		CourseID: courseID, CategoryID: &categoryID,
	})
	return count, translate("CountQuestionCategoryQuestions", err)
}

func (s queries) CountQuestionCategorySubcategories(ctx context.Context, courseID, categoryID uuid.UUID) (int64, error) {
	count, err := s.q.CountQuestionCategorySubcategories(ctx, sqlcdb.CountQuestionCategorySubcategoriesParams{
		CourseID: courseID, CategoryID: &categoryID,
	})
	return count, translate("CountQuestionCategorySubcategories", err)
}

func (s queries) ReassignQuestionCategoryQuestions(ctx context.Context, courseID, sourceCategoryID, targetCategoryID uuid.UUID) error {
	_, err := s.q.ReassignQuestionCategoryQuestions(ctx, sqlcdb.ReassignQuestionCategoryQuestionsParams{
		CourseID: courseID, SourceCategoryID: &sourceCategoryID, TargetCategoryID: &targetCategoryID,
	})
	return translate("ReassignQuestionCategoryQuestions", err)
}

func (s queries) ReparentQuestionCategoryChildren(ctx context.Context, courseID, sourceParentID, targetParentID uuid.UUID) error {
	_, err := s.q.ReparentQuestionCategoryChildren(ctx, sqlcdb.ReparentQuestionCategoryChildrenParams{
		CourseID: courseID, SourceParentID: &sourceParentID, TargetParentID: &targetParentID,
	})
	return translate("ReparentQuestionCategoryChildren", err)
}

func (s queries) SoftDeleteQuestionCategory(ctx context.Context, courseID, id uuid.UUID) error {
	deleted, err := s.q.SoftDeleteQuestionCategory(ctx, sqlcdb.SoftDeleteQuestionCategoryParams{
		ID: id, CourseID: courseID,
	})
	if err != nil {
		return translate("SoftDeleteQuestionCategory", err)
	}
	if deleted == 0 {
		return fmt.Errorf("quiz.SoftDeleteQuestionCategory: %w", apperr.ErrNotFound)
	}
	return nil
}

func (s queries) QuizzesDependingOnQuestions(ctx context.Context, courseID uuid.UUID, questionIDs []uuid.UUID) ([]uuid.UUID, error) {
	ids, err := s.q.ListQuizzesDependingOnQuestions(ctx, sqlcdb.ListQuizzesDependingOnQuestionsParams{
		QuestionIds: questionIDs, CourseID: courseID,
	})
	return ids, translate("QuizzesDependingOnQuestions", err)
}

func (s queries) LockCourseQuestions(ctx context.Context, courseID uuid.UUID, ids []uuid.UUID) ([]Question, error) {
	rows, err := s.q.LockCourseQuestionsForShare(ctx,
		sqlcdb.LockCourseQuestionsForShareParams{Ids: ids, CourseID: courseID})
	if err != nil {
		return nil, translate("LockCourseQuestions", err)
	}
	return questionsFrom(rows)
}

func (s queries) QuestionsByID(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Question, error) {
	rows, err := s.q.GetQuestionsByIDs(ctx, ids)
	if err != nil {
		return nil, translate("QuestionsByID", err)
	}
	questions, err := questionsFrom(rows)
	if err != nil {
		return nil, err
	}
	byID := make(map[uuid.UUID]Question, len(questions))
	for _, question := range questions {
		byID[question.ID] = question
	}
	return byID, nil
}

// ---- quizzes ----

func (s queries) CreateQuiz(ctx context.Context, settings Settings) (Settings, error) {
	row, err := s.q.CreateQuiz(ctx, sqlcdb.CreateQuizParams{
		ActivityID: settings.ActivityID, Instructions: settings.Instructions,
		TimeLimitSeconds: settings.TimeLimitSeconds, OpenAt: settings.OpenAt, CloseAt: settings.CloseAt,
		MaxAttempts: settings.MaxAttempts, GradingMethod: settings.GradingMethod,
		ExamMode:         settings.ExamMode,
		ShuffleQuestions: settings.ShuffleQuestions, ShuffleOptions: settings.ShuffleOptions,
		MixSections: settings.MixSections, ShowResultsMode: settings.ShowResultsMode, MaxScore: settings.MaxScore,
	})
	return Settings(row), translate("CreateQuiz", err)
}

func (s queries) GetQuiz(ctx context.Context, quizID uuid.UUID) (Settings, error) {
	row, err := s.q.GetQuiz(ctx, quizID)
	return Settings(row), translate("GetQuiz", err)
}

func (s queries) LockQuizForShare(ctx context.Context, quizID uuid.UUID) (Settings, error) {
	row, err := s.q.LockQuizForShare(ctx, quizID)
	return Settings(row), translate("LockQuizForShare", err)
}

func (s queries) LockQuizForUpdate(ctx context.Context, quizID uuid.UUID) (Settings, error) {
	row, err := s.q.LockQuizForUpdate(ctx, quizID)
	return Settings(row), translate("LockQuizForUpdate", err)
}

func (s queries) UpdateQuiz(ctx context.Context, settings Settings) (Settings, error) {
	row, err := s.q.UpdateQuiz(ctx, sqlcdb.UpdateQuizParams{
		ActivityID: settings.ActivityID, Instructions: settings.Instructions,
		TimeLimitSeconds: settings.TimeLimitSeconds, OpenAt: settings.OpenAt, CloseAt: settings.CloseAt,
		MaxAttempts: settings.MaxAttempts, GradingMethod: settings.GradingMethod,
		ExamMode:         settings.ExamMode,
		ShuffleQuestions: settings.ShuffleQuestions, ShuffleOptions: settings.ShuffleOptions,
		MixSections: settings.MixSections, ShowResultsMode: settings.ShowResultsMode, MaxScore: settings.MaxScore,
	})
	return Settings(row), translate("UpdateQuiz", err)
}

func (s queries) ListQuizQuestions(ctx context.Context, quizID uuid.UUID) ([]QuizQuestion, error) {
	rows, err := s.q.ListQuizQuestions(ctx, quizID)
	if err != nil {
		return nil, translate("ListQuizQuestions", err)
	}
	listed := make([]QuizQuestion, len(rows))
	for i, row := range rows {
		listed[i] = QuizQuestion{
			SlotType: row.SlotType, CategoryID: row.RandomCategoryID,
			IncludeSubcategories: row.RandomIncludeSubcategories,
			Position:             row.Position, PageNumber: row.PageNumber, Points: row.Points,
			SectionID: row.SectionID,
		}
		if row.QuestionID != nil {
			listed[i].QuestionID = *row.QuestionID
		}
	}
	return listed, nil
}

// ReplaceQuizQuestions writes the whole list of a quiz in two statements.
func (s queries) ReplaceQuizQuestions(ctx context.Context, quizID uuid.UUID, listed []QuizQuestion) error {
	if err := s.q.DeleteQuizQuestions(ctx, quizID); err != nil {
		return translate("ReplaceQuizQuestions", err)
	}
	if len(listed) == 0 {
		return nil
	}
	n := len(listed)
	params := sqlcdb.InsertQuizQuestionsParams{
		QuizID: quizID, Ids: make([]uuid.UUID, n), QuestionIds: make([]uuid.UUID, n),
		Positions: make([]int32, n), Points: make([]float64, n), PageNumbers: make([]int32, n),
		SlotTypes: make([]string, n), RandomCategoryIds: make([]uuid.UUID, n),
		RandomIncludeSubcategories: make([]bool, n), SectionIds: make([]uuid.UUID, n),
	}
	for i, entry := range listed {
		id, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("quiz.ReplaceQuizQuestions: %w", err)
		}
		// The nil UUID is stored as NULL.
		params.Ids[i], params.QuestionIds[i] = id, entry.QuestionID
		params.Positions[i], params.Points[i] = entry.Position, entry.Points
		params.PageNumbers[i], params.SlotTypes[i] = max(entry.PageNumber, 1), entry.SlotType
		if params.SlotTypes[i] == "" {
			params.SlotTypes[i] = SlotFixed
		}
		if entry.CategoryID != nil {
			params.RandomCategoryIds[i] = *entry.CategoryID
		}
		params.RandomIncludeSubcategories[i] = entry.IncludeSubcategories
		params.SectionIds[i] = valueOr(entry.SectionID, uuid.Nil)
	}
	return translate("ReplaceQuizQuestions", s.q.InsertQuizQuestions(ctx, params))
}

func (s queries) RepaginateQuizQuestions(ctx context.Context, quizID uuid.UUID, perPage int32) error {
	_, err := s.q.RepaginateQuizQuestions(ctx, sqlcdb.RepaginateQuizQuestionsParams{QuizID: quizID, PerPage: perPage})
	return translate("RepaginateQuizQuestions", err)
}

func (s queries) SetQuizMaxScore(ctx context.Context, quizID uuid.UUID, maxScore float64) (Settings, error) {
	row, err := s.q.SetQuizMaxScore(ctx, sqlcdb.SetQuizMaxScoreParams{ActivityID: quizID, MaxScore: maxScore})
	return Settings(row), translate("SetQuizMaxScore", err)
}

// ---- sub-tests ----

func (s queries) ListSections(ctx context.Context, quizID uuid.UUID) ([]Section, error) {
	rows, err := s.q.ListQuizSections(ctx, quizID)
	if err != nil {
		return nil, translate("ListSections", err)
	}
	sections := make([]Section, len(rows))
	for i, row := range rows {
		sections[i] = Section(row)
	}
	return sections, nil
}

func (s queries) CreateSection(ctx context.Context, section Section) (Section, error) {
	row, err := s.q.CreateQuizSection(ctx, sqlcdb.CreateQuizSectionParams{
		ID: section.ID, QuizID: section.QuizID, Title: section.Title, Position: section.Position,
		MaxScore: section.MaxScore, PassingScore: section.PassingScore, ShuffleQuestions: section.ShuffleQuestions,
	})
	return Section(row), translate("CreateSection", err)
}

func (s queries) UpdateSection(ctx context.Context, section Section) (Section, error) {
	row, err := s.q.UpdateQuizSection(ctx, sqlcdb.UpdateQuizSectionParams{
		ID: section.ID, QuizID: section.QuizID, Title: section.Title,
		MaxScore: section.MaxScore, PassingScore: section.PassingScore, ShuffleQuestions: section.ShuffleQuestions,
	})
	return Section(row), translate("UpdateSection", err)
}

func (s queries) DeleteSection(ctx context.Context, quizID, sectionID uuid.UUID) error {
	deleted, err := s.q.DeleteQuizSection(ctx, sqlcdb.DeleteQuizSectionParams{ID: sectionID, QuizID: quizID})
	if err != nil {
		return translate("DeleteSection", err)
	}
	if deleted == 0 {
		return fmt.Errorf("quiz.DeleteSection: %w", apperr.ErrNotFound)
	}
	return nil
}

func (s queries) ReorderSections(ctx context.Context, quizID uuid.UUID, ids []uuid.UUID) error {
	return translate("ReorderSections",
		s.q.ReorderQuizSections(ctx, sqlcdb.ReorderQuizSectionsParams{QuizID: quizID, Ids: ids}))
}

func (s queries) QuizzesUsingQuestionCategories(ctx context.Context, categoryIDs []uuid.UUID) ([]uuid.UUID, error) {
	ids, err := s.q.ListQuizzesUsingQuestionCategories(ctx, categoryIDs)
	return ids, translate("QuizzesUsingQuestionCategories", err)
}

func (s queries) ListLiveQuestionIDsInCategories(ctx context.Context, courseID uuid.UUID, categoryIDs, exclude []uuid.UUID) ([]uuid.UUID, error) {
	ids, err := s.q.ListLiveQuestionIDsInCategories(ctx, sqlcdb.ListLiveQuestionIDsInCategoriesParams{
		CourseID: courseID, CategoryIds: categoryIDs, ExcludeIds: exclude,
	})
	return ids, translate("ListLiveQuestionIDsInCategories", err)
}

func (s queries) QuizHasAttempts(ctx context.Context, quizID uuid.UUID) (bool, error) {
	has, err := s.q.QuizHasAttempts(ctx, quizID)
	return has, translate("QuizHasAttempts", err)
}

// ---- attempts ----

func (s queries) LockAttemptSlot(ctx context.Context, quizID, userID uuid.UUID) error {
	return translate("LockAttemptSlot",
		s.q.LockAttemptSlot(ctx, "quiz.attempt:"+quizID.String()+":"+userID.String()))
}

func (s queries) GetOpenAttempt(ctx context.Context, quizID, userID uuid.UUID) (Attempt, error) {
	row, err := s.q.GetOpenAttempt(ctx, sqlcdb.GetOpenAttemptParams{QuizID: quizID, UserID: userID})
	return oneAttempt("GetOpenAttempt", row, err)
}

func (s queries) LastAttemptNumber(ctx context.Context, quizID, userID uuid.UUID) (int32, error) {
	number, err := s.q.LastAttemptNumber(ctx, sqlcdb.LastAttemptNumberParams{QuizID: quizID, UserID: userID})
	return number, translate("LastAttemptNumber", err)
}

func (s queries) CountUserAttempts(ctx context.Context, quizID, userID uuid.UUID) (int32, error) {
	count, err := s.q.CountUserAttempts(ctx, sqlcdb.CountUserAttemptsParams{QuizID: quizID, UserID: userID})
	return count, translate("CountUserAttempts", err)
}

func (s queries) GetLatestPreviewAttempt(ctx context.Context, quizID, userID uuid.UUID) (Attempt, error) {
	row, err := s.q.GetLatestPreviewAttempt(ctx, sqlcdb.GetLatestPreviewAttemptParams{QuizID: quizID, UserID: userID})
	return oneAttempt("GetLatestPreviewAttempt", row, err)
}

func (s queries) DeleteUserPreviewAttempts(ctx context.Context, quizID, userID uuid.UUID, closedOnly bool) (int64, error) {
	deleted, err := s.q.DeleteUserPreviewAttempts(ctx, sqlcdb.DeleteUserPreviewAttemptsParams{
		QuizID: quizID, UserID: userID, ClosedOnly: closedOnly,
	})
	return deleted, translate("DeleteUserPreviewAttempts", err)
}

func (s queries) DeleteQuizPreviewAttempts(ctx context.Context, quizID uuid.UUID) error {
	_, err := s.q.DeleteQuizPreviewAttempts(ctx, quizID)
	return translate("DeleteQuizPreviewAttempts", err)
}

func (s queries) LockAttemptsForDelete(ctx context.Context, quizID uuid.UUID, ids []uuid.UUID) ([]AttemptDeleteTarget, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := s.q.LockQuizAttemptsForDelete(ctx, sqlcdb.LockQuizAttemptsForDeleteParams{
		QuizID: quizID,
		Ids:    ids,
	})
	if err != nil {
		return nil, translate("LockAttemptsForDelete", err)
	}
	out := make([]AttemptDeleteTarget, len(rows))
	for i, row := range rows {
		out[i] = AttemptDeleteTarget{
			ID:        row.ID,
			QuizID:    row.QuizID,
			UserID:    row.UserID,
			Number:    row.AttemptNumber,
			Status:    row.Status,
			IsPreview: row.IsPreview,
		}
	}
	return out, nil
}

func (s queries) DeleteAttemptsByIDs(ctx context.Context, quizID uuid.UUID, ids []uuid.UUID) (int64, error) {
	if len(ids) == 0 {
		return 0, nil
	}
	if _, err := s.q.DeleteQuizResponsesByAttempts(ctx, ids); err != nil {
		return 0, translate("DeleteAttemptsByIDs.responses", err)
	}
	if _, err := s.q.DeleteQuizProctorActionsByAttempts(ctx, ids); err != nil {
		return 0, translate("DeleteAttemptsByIDs.proctor_actions", err)
	}
	deleted, err := s.q.DeleteQuizAttemptsByIDs(ctx, sqlcdb.DeleteQuizAttemptsByIDsParams{
		QuizID:     quizID,
		AttemptIds: ids,
	})
	return deleted, translate("DeleteAttemptsByIDs.attempts", err)
}

func (s queries) CreateAttempt(ctx context.Context, attempt Attempt) (Attempt, error) {
	order, err := json.Marshal(attempt.Slots)
	if err != nil {
		return Attempt{}, fmt.Errorf("quiz.CreateAttempt: %w", err)
	}
	snapshot, err := jsonArray(attempt.Sections)
	if err != nil {
		return Attempt{}, fmt.Errorf("quiz.CreateAttempt: %w", err)
	}
	row, err := s.q.CreateAttempt(ctx, sqlcdb.CreateAttemptParams{
		ID: attempt.ID, QuizID: attempt.QuizID, UserID: attempt.UserID, AttemptNumber: attempt.Number,
		StartedAt: attempt.StartedAt, DeadlineAt: attempt.DeadlineAt, QuestionOrder: order,
		MaxScore: attempt.MaxScore, IsPreview: attempt.IsPreview, SectionSnapshot: snapshot,
		MixSections: attempt.MixSections,
	})
	return oneAttempt("CreateAttempt", row, err)
}

func (s queries) GetAttempt(ctx context.Context, id uuid.UUID) (Attempt, error) {
	row, err := s.q.GetAttempt(ctx, id)
	return oneAttempt("GetAttempt", row, err)
}

func (s queries) LockAttemptForShare(ctx context.Context, id uuid.UUID) (Attempt, error) {
	row, err := s.q.LockAttemptForShare(ctx, id)
	return oneAttempt("LockAttemptForShare", row, err)
}

func (s queries) LockAttemptForUpdate(ctx context.Context, id uuid.UUID) (Attempt, error) {
	row, err := s.q.LockAttemptForUpdate(ctx, id)
	return oneAttempt("LockAttemptForUpdate", row, err)
}

func (s queries) ClaimExpiredAttempt(ctx context.Context, cutoff time.Time, exclude []uuid.UUID) (Attempt, error) {
	row, err := s.q.ClaimExpiredAttempt(ctx, sqlcdb.ClaimExpiredAttemptParams{Cutoff: &cutoff, ExcludeIds: exclude})
	return oneAttempt("ClaimExpiredAttempt", row, err)
}

func (s queries) OpenAttemptIDs(ctx context.Context, quizID uuid.UUID, ids []uuid.UUID) ([]uuid.UUID, error) {
	if ids == nil {
		ids = []uuid.UUID{}
	}
	found, err := s.q.ListOpenAttemptIDs(ctx, sqlcdb.ListOpenAttemptIDsParams{QuizID: quizID, Ids: ids})
	return found, translate("OpenAttemptIDs", err)
}

func (s queries) ListUserAttempts(ctx context.Context, quizID, userID uuid.UUID) ([]Attempt, error) {
	rows, err := s.q.ListUserAttempts(ctx, sqlcdb.ListUserAttemptsParams{QuizID: quizID, UserID: userID})
	if err != nil {
		return nil, translate("ListUserAttempts", err)
	}
	return attemptsFrom(rows)
}

func (s queries) ListGradedUserAttempts(ctx context.Context, quizID, userID uuid.UUID) ([]GradedAttempt, error) {
	rows, err := s.q.ListGradedUserAttempts(ctx, sqlcdb.ListGradedUserAttemptsParams{QuizID: quizID, UserID: userID})
	if err != nil {
		return nil, translate("ListGradedUserAttempts", err)
	}
	return gradedAttemptsFrom(rows), nil
}

func (s queries) ListGradedQuizAttempts(ctx context.Context, quizID uuid.UUID) ([]GradedAttempt, error) {
	rows, err := s.q.ListGradedQuizAttempts(ctx, quizID)
	if err != nil {
		return nil, translate("ListGradedQuizAttempts", err)
	}
	return gradedAttemptsFrom(rows), nil
}

type gradedAttemptRow = struct {
	ID            uuid.UUID  `json:"id"`
	UserID        uuid.UUID  `json:"user_id"`
	AttemptNumber int32      `json:"attempt_number"`
	Score         *float64   `json:"score"`
	MaxScore      float64    `json:"max_score"`
	GradedAt      *time.Time `json:"graded_at"`
}

func gradedAttemptsFrom[T ~gradedAttemptRow](rows []T) []GradedAttempt {
	out := make([]GradedAttempt, 0, len(rows))
	for _, raw := range rows {
		row := gradedAttemptRow(raw)
		if row.Score == nil {
			continue
		}
		gradedAt := time.Time{}
		if row.GradedAt != nil {
			gradedAt = *row.GradedAt
		}
		out = append(out, GradedAttempt{
			ID:       row.ID,
			UserID:   row.UserID,
			Number:   row.AttemptNumber,
			Score:    *row.Score,
			MaxScore: row.MaxScore,
			GradedAt: gradedAt,
		})
	}
	return out
}

func (s queries) ListQuizAttempts(ctx context.Context, quizID uuid.UUID, filter AttemptFilter, page Page) ([]Attempt, int64, error) {
	users := filter.UserIDs
	if users == nil {
		users = []uuid.UUID{}
	}
	rows, err := s.q.ListQuizAttempts(ctx, sqlcdb.ListQuizAttemptsParams{
		QuizID: quizID, Status: filter.Status, FilterUsers: filter.OnlyUsers, UserIds: users,
		PageLimit: page.Limit, PageOffset: page.Offset,
	})
	if err != nil {
		return nil, 0, translate("ListQuizAttempts", err)
	}
	total, err := s.q.CountQuizAttempts(ctx, sqlcdb.CountQuizAttemptsParams{
		QuizID: quizID, Status: filter.Status, FilterUsers: filter.OnlyUsers, UserIds: users,
	})
	if err != nil {
		return nil, 0, translate("ListQuizAttempts", err)
	}
	attempts, err := attemptsFrom(rows)
	return attempts, total, err
}

func (s queries) ListAttemptsForExport(ctx context.Context, quizID uuid.UUID, filter AttemptFilter) ([]Attempt, error) {
	users := filter.UserIDs
	if users == nil {
		users = []uuid.UUID{}
	}
	rows, err := s.q.ListQuizAttemptsForExport(ctx, sqlcdb.ListQuizAttemptsForExportParams{
		QuizID: quizID, Status: filter.Status, FilterUsers: filter.OnlyUsers, UserIds: users,
	})
	if err != nil {
		return nil, translate("ListAttemptsForExport", err)
	}
	attempts := make([]Attempt, len(rows))
	for i, row := range rows {
		attempts[i] = Attempt{
			ID: row.ID, QuizID: quizID, UserID: row.UserID, Number: row.AttemptNumber, Status: row.Status,
			StartedAt: row.StartedAt, SubmittedAt: row.SubmittedAt, Score: row.Score, MaxScore: row.MaxScore,
			GradedAt: row.GradedAt,
		}
		if err = json.Unmarshal(row.SectionScores, &attempts[i].SectionScores); err != nil {
			return nil, fmt.Errorf("quiz: decode sub-test scores of attempt %s: %w", row.ID, err)
		}
	}
	return attempts, nil
}

func (s queries) QuizAttemptStats(ctx context.Context, quizID uuid.UUID, scaleMax float64, filter AttemptFilter) (AttemptStats, error) {
	users := filter.UserIDs
	if users == nil {
		users = []uuid.UUID{}
	}
	row, err := s.q.QuizAttemptStats(ctx, sqlcdb.QuizAttemptStatsParams{
		QuizID: quizID, ScaleMax: scaleMax, FilterUsers: filter.OnlyUsers, UserIds: users,
	})
	if err != nil {
		return AttemptStats{}, translate("QuizAttemptStats", err)
	}
	return AttemptStats{
		FinishedParticipants: int(row.FinishedParticipants), FinishedAttempts: int(row.FinishedAttempts),
		InProgressAttempts: int(row.InProgressAttempts), GradingAttempts: int(row.GradingAttempts),
		GradedAttempts: int(row.GradedAttempts), AverageScore: round2(row.AverageScore),
		HighestScore: round2(row.HighestScore), LowestScore: round2(row.LowestScore), MaxScore: scaleMax,
	}, nil
}

func (s queries) AttemptTimers(ctx context.Context, ids []uuid.UUID) ([]Timer, error) {
	rows, err := s.q.GetAttemptTimers(ctx, ids)
	if err != nil {
		return nil, translate("AttemptTimers", err)
	}
	timers := make([]Timer, len(rows))
	for i, row := range rows {
		timers[i] = Timer{
			AttemptID: row.ID, Status: row.Status, DeadlineAt: row.DeadlineAt,
			SubmittedAt: row.SubmittedAt, SubmitReason: row.SubmitReason,
		}
	}
	return timers, nil
}

// CloseAttempt ends an open attempt with the Status, SubmittedAt, Score,
// SectionScores, GradedAt and SubmitReason of attempt. It is apperr.ErrNotFound
// if the attempt is no longer open.
func (s queries) CloseAttempt(ctx context.Context, attempt Attempt) (Attempt, error) {
	sections, err := jsonArray(attempt.SectionScores)
	if err != nil {
		return Attempt{}, fmt.Errorf("quiz.CloseAttempt: %w", err)
	}
	row, err := s.q.CloseAttempt(ctx, sqlcdb.CloseAttemptParams{
		ID: attempt.ID, Status: attempt.Status, SubmittedAt: attempt.SubmittedAt,
		Score: attempt.Score, SectionScores: sections, GradedAt: attempt.GradedAt, SubmitReason: attempt.SubmitReason,
	})
	return oneAttempt("CloseAttempt", row, err)
}

func (s queries) GradeAttempt(ctx context.Context, id uuid.UUID, score float64, sections []SectionScore, gradedAt time.Time) (Attempt, error) {
	encoded, err := jsonArray(sections)
	if err != nil {
		return Attempt{}, fmt.Errorf("quiz.GradeAttempt: %w", err)
	}
	row, err := s.q.GradeAttempt(ctx, sqlcdb.GradeAttemptParams{
		ID: id, Score: score, SectionScores: encoded, GradedAt: gradedAt,
	})
	return oneAttempt("GradeAttempt", row, err)
}

// ---- responses ----

// SaveResponse stores an answer unless a newer one is stored already. Either
// way it returns what is stored now.
func (s queries) SaveResponse(ctx context.Context, attemptID uuid.UUID, input AnswerInput) (Saved, error) {
	payload, err := json.Marshal(input.Answer)
	if err != nil {
		return Saved{}, fmt.Errorf("quiz.SaveResponse: %w", err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Saved{}, fmt.Errorf("quiz.SaveResponse: %w", err)
	}
	row, err := s.q.SaveResponse(ctx, sqlcdb.SaveResponseParams{
		ID: id, AttemptID: attemptID, QuestionID: input.QuestionID, Seq: input.Seq, AnswerPayload: payload,
	})
	if err == nil {
		return Saved{QuestionID: row.QuestionID, Seq: row.Seq, SavedAt: row.AnsweredAt, Applied: true}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Saved{}, translate("SaveResponse", err)
	}
	stored, err := s.q.GetResponseVersion(ctx,
		sqlcdb.GetResponseVersionParams{AttemptID: attemptID, QuestionID: input.QuestionID})
	if err != nil {
		return Saved{}, translate("SaveResponse", err)
	}
	return Saved{QuestionID: stored.QuestionID, Seq: stored.Seq, SavedAt: stored.AnsweredAt}, nil
}

func (s queries) ListResponses(ctx context.Context, attemptID uuid.UUID) ([]Response, error) {
	rows, err := s.q.ListResponses(ctx, attemptID)
	if err != nil {
		return nil, translate("ListResponses", err)
	}
	responses := make([]Response, len(rows))
	for i, row := range rows {
		if responses[i], err = responseFrom(row); err != nil {
			return nil, err
		}
	}
	return responses, nil
}

func (s queries) ListFinishedQuizAttemptsForAnalysis(ctx context.Context, quizID uuid.UUID, filter AttemptFilter) ([]Attempt, error) {
	rows, err := s.q.ListFinishedQuizAttemptsForAnalysis(ctx, sqlcdb.ListFinishedQuizAttemptsForAnalysisParams{
		QuizID:      quizID,
		FilterUsers: filter.OnlyUsers,
		UserIds:     filter.UserIDs,
	})
	if err != nil {
		return nil, translate("ListFinishedQuizAttemptsForAnalysis", err)
	}
	return attemptsFrom(rows)
}

func (s queries) ListResponsesByAttempts(ctx context.Context, attemptIDs []uuid.UUID) (map[uuid.UUID][]Response, error) {
	out := make(map[uuid.UUID][]Response, len(attemptIDs))
	if len(attemptIDs) == 0 {
		return out, nil
	}
	rows, err := s.q.ListResponsesByAttempts(ctx, attemptIDs)
	if err != nil {
		return nil, translate("ListResponsesByAttempts", err)
	}
	for _, row := range rows {
		resp, convErr := responseFrom(sqlcdb.ListResponsesRow(row))
		if convErr != nil {
			return nil, convErr
		}
		out[row.AttemptID] = append(out[row.AttemptID], resp)
	}
	return out, nil
}

func (s queries) ListQuestionCategoriesByIDs(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	out := make(map[uuid.UUID]string, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.q.ListQuestionCategoriesByIDs(ctx, ids)
	if err != nil {
		return nil, translate("ListQuestionCategoriesByIDs", err)
	}
	for _, row := range rows {
		out[row.ID] = row.Name
	}
	return out, nil
}

// AddBlankResponses gives the questions without an answer an empty one.
func (s queries) AddBlankResponses(ctx context.Context, attemptID uuid.UUID, questionIDs []uuid.UUID) error {
	if len(questionIDs) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(questionIDs))
	for i := range ids {
		id, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("quiz.AddBlankResponses: %w", err)
		}
		ids[i] = id
	}
	return translate("AddBlankResponses", s.q.InsertBlankResponses(ctx,
		sqlcdb.InsertBlankResponsesParams{Ids: ids, AttemptID: attemptID, QuestionIds: questionIDs}))
}

func (s queries) AutoGrade(ctx context.Context, attemptID uuid.UUID, gradedAt time.Time, grades []AutoGrade) error {
	if len(grades) == 0 {
		return nil
	}
	params := sqlcdb.AutoGradeResponsesParams{
		AttemptID: attemptID, GradedAt: gradedAt, QuestionIds: make([]uuid.UUID, len(grades)),
		IsCorrect: make([]string, len(grades)), Points: make([]float64, len(grades)),
	}
	for i, grade := range grades {
		params.QuestionIds[i], params.Points[i] = grade.QuestionID, grade.Points
		params.IsCorrect[i] = "null"
		if grade.Correct != nil {
			params.IsCorrect[i] = fmt.Sprint(*grade.Correct)
		}
	}
	return translate("AutoGrade", s.q.AutoGradeResponses(ctx, params))
}

func (s queries) GradeResponse(ctx context.Context, attemptID, questionID uuid.UUID, grade ManualGrade) (Response, error) {
	row, err := s.q.GradeResponse(ctx, sqlcdb.GradeResponseParams{
		AttemptID: attemptID, QuestionID: questionID, PointsAwarded: grade.Points,
		Feedback: grade.Feedback, GradedBy: grade.GradedBy, GradedAt: grade.GradedAt,
	})
	if err != nil {
		return Response{}, translate("GradeResponse", err)
	}
	return responseFrom(sqlcdb.ListResponsesRow(row))
}

// ---- proctoring ----

func (s queries) ListAllQuizAttempts(ctx context.Context, quizID uuid.UUID) ([]Attempt, error) {
	rows, err := s.q.ListAllQuizAttempts(ctx, quizID)
	if err != nil {
		return nil, translate("ListAllQuizAttempts", err)
	}
	return attemptsFrom(rows)
}

func (s queries) ListAttemptResponseStats(ctx context.Context, attemptIDs []uuid.UUID) (map[uuid.UUID]AttemptResponseStat, error) {
	out := make(map[uuid.UUID]AttemptResponseStat, len(attemptIDs))
	if len(attemptIDs) == 0 {
		return out, nil
	}
	rows, err := s.q.ListAttemptResponseStats(ctx, attemptIDs)
	if err != nil {
		return nil, translate("ListAttemptResponseStats", err)
	}
	for _, row := range rows {
		savedAt := row.LastSavedAt.UTC()
		out[row.AttemptID] = AttemptResponseStat{
			AttemptID:     row.AttemptID,
			AnsweredCount: int(row.AnsweredCount),
			LastSavedAt:   &savedAt,
		}
	}
	return out, nil
}

func (s queries) ExtendAttemptDeadline(ctx context.Context, id uuid.UUID, deadlineAt time.Time) (Attempt, error) {
	row, err := s.q.ExtendAttemptDeadline(ctx, sqlcdb.ExtendAttemptDeadlineParams{
		ID:         id,
		DeadlineAt: deadlineAt.UTC(),
	})
	return oneAttempt("ExtendAttemptDeadline", row, err)
}

func (s queries) CreateProctorAction(ctx context.Context, action ProctorAction) (ProctorAction, error) {
	meta := action.Metadata
	if len(meta) == 0 {
		meta = []byte("{}")
	}
	row, err := s.q.CreateProctorAction(ctx, sqlcdb.CreateProctorActionParams{
		ID:           action.ID,
		QuizID:       action.QuizID,
		AttemptID:    action.AttemptID,
		ActorID:      action.ActorID,
		Action:       action.Action,
		Reason:       action.Reason,
		DeltaSeconds: action.DeltaSeconds,
		Metadata:     meta,
	})
	if err != nil {
		return ProctorAction{}, translate("CreateProctorAction", err)
	}
	return proctorActionFrom(row), nil
}

func (s queries) ListProctorActionsByQuiz(ctx context.Context, quizID uuid.UUID, limit int32) ([]ProctorAction, error) {
	rows, err := s.q.ListProctorActionsByQuiz(ctx, sqlcdb.ListProctorActionsByQuizParams{
		QuizID:    quizID,
		PageLimit: limit,
	})
	if err != nil {
		return nil, translate("ListProctorActionsByQuiz", err)
	}
	out := make([]ProctorAction, len(rows))
	for i, row := range rows {
		out[i] = proctorActionFrom(row)
	}
	return out, nil
}

func proctorActionFrom(row sqlcdb.QuizProctorAction) ProctorAction {
	return ProctorAction{
		ID:           row.ID,
		QuizID:       row.QuizID,
		AttemptID:    row.AttemptID,
		ActorID:      row.ActorID,
		Action:       row.Action,
		Reason:       row.Reason,
		DeltaSeconds: row.DeltaSeconds,
		Metadata:     row.Metadata,
		CreatedAt:    row.CreatedAt.UTC(),
	}
}
