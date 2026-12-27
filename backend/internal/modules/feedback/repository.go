package feedback

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/db"
)

// ActivityWriter persists the activity row owned by the activity module inside
// this module's transaction.
type ActivityWriter interface {
	CreateActivity(ctx context.Context, tx pgx.Tx, activity Activity) (Activity, error)
	UpdateActivity(ctx context.Context, tx pgx.Tx, id uuid.UUID, changes ActivityChanges) (Activity, error)
}

// reader runs the queries of Querier on a pool or a transaction.
type reader struct {
	queries *sqlcdb.Queries
}

// Repository stores surveys and their responses in PostgreSQL.
type Repository struct {
	reader
	pool       *pgxpool.Pool
	activities ActivityWriter
}

var _ Store = (*Repository)(nil)

// NewRepository creates a Repository.
func NewRepository(pool *pgxpool.Pool, activities ActivityWriter) *Repository {
	return &Repository{reader: reader{queries: sqlcdb.New(pool)}, pool: pool, activities: activities}
}

// transaction is the Tx of one PostgreSQL transaction.
type transaction struct {
	reader
	tx         pgx.Tx
	activities ActivityWriter
}

var _ Tx = (*transaction)(nil)

// InTx runs fn inside one PostgreSQL transaction.
func (r *Repository) InTx(ctx context.Context, fn func(Tx) error) error {
	return db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		return fn(&transaction{reader: reader{queries: r.queries.WithTx(tx)}, tx: tx, activities: r.activities})
	})
}

// questionOptions is the content of feedback_questions.options.
type questionOptions struct {
	Choices   []Option `json:"choices,omitempty"`
	RatingMax int      `json:"rating_max,omitempty"`
}

// answerValue is the content of feedback_answers.value.
type answerValue struct {
	OptionIDs []uuid.UUID `json:"option_ids,omitempty"`
	Rating    *int        `json:"rating,omitempty"`
	Text      *string     `json:"text,omitempty"`
}

// notFound turns a missing row into apperr.ErrNotFound.
func notFound(op string, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.ErrNotFound
	}
	return fmt.Errorf("feedback.%s: %w", op, err)
}

// GetSettings implements Querier.
func (r reader) GetSettings(ctx context.Context, activityID uuid.UUID) (Settings, error) {
	row, err := r.queries.GetFeedbackSettings(ctx, activityID)
	if err != nil {
		return Settings{}, notFound("GetSettings", err)
	}
	return toSettings(row), nil
}

// ListQuestions implements Querier.
func (r reader) ListQuestions(ctx context.Context, activityID uuid.UUID) ([]Question, error) {
	rows, err := r.queries.ListFeedbackQuestions(ctx, activityID)
	if err != nil {
		return nil, fmt.Errorf("feedback.ListQuestions: %w", err)
	}
	questions := make([]Question, len(rows))
	for i, row := range rows {
		if questions[i], err = toQuestion(row); err != nil {
			return nil, err
		}
	}
	return questions, nil
}

// HasResponded implements Querier.
func (r reader) HasResponded(ctx context.Context, activityID, userID uuid.UUID) (bool, error) {
	responded, err := r.queries.HasFeedbackRespondent(ctx, sqlcdb.HasFeedbackRespondentParams{
		ActivityID: activityID, UserID: userID,
	})
	if err != nil {
		return false, fmt.Errorf("feedback.HasResponded: %w", err)
	}
	return responded, nil
}

// CountSubmissions implements Querier.
func (r reader) CountSubmissions(ctx context.Context, activityID uuid.UUID) (int, error) {
	count, err := r.queries.CountFeedbackSubmissions(ctx, activityID)
	if err != nil {
		return 0, fmt.Errorf("feedback.CountSubmissions: %w", err)
	}
	return int(count), nil
}

// ListSubmissions implements Querier.
func (r reader) ListSubmissions(ctx context.Context, activityID uuid.UUID, page Page) ([]Submission, error) {
	rows, err := r.queries.ListFeedbackSubmissions(ctx, sqlcdb.ListFeedbackSubmissionsParams{
		ActivityID: activityID,
		PageLimit:  int32(page.Limit),  // #nosec G115 -- normalize caps it at MaxPageSize
		PageOffset: int32(page.Offset), // #nosec G115 -- normalize caps it at 1<<30
	})
	if err != nil {
		return nil, fmt.Errorf("feedback.ListSubmissions: %w", err)
	}
	ids := make([]uuid.UUID, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	answers, err := r.queries.ListFeedbackAnswersOf(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("feedback.ListSubmissions: %w", err)
	}
	return toSubmissions(rows, answers)
}

// ListAllSubmissions implements Querier.
func (r reader) ListAllSubmissions(ctx context.Context, activityID uuid.UUID) ([]Submission, error) {
	rows, err := r.queries.ListAllFeedbackSubmissions(ctx, activityID)
	if err != nil {
		return nil, fmt.Errorf("feedback.ListAllSubmissions: %w", err)
	}
	answers, err := r.queries.ListAllFeedbackAnswers(ctx, activityID)
	if err != nil {
		return nil, fmt.Errorf("feedback.ListAllSubmissions: %w", err)
	}
	return toSubmissions(rows, answers)
}

// Tally implements Querier.
func (r reader) Tally(ctx context.Context, activityID uuid.UUID) (Tally, error) {
	tally := Tally{
		Answers: make(map[uuid.UUID]int),
		Options: make(map[uuid.UUID]int),
		Ratings: make(map[uuid.UUID]map[int]int),
		Texts:   make(map[uuid.UUID][]string),
	}
	var err error
	if tally.Responses, err = r.CountSubmissions(ctx, activityID); err != nil {
		return Tally{}, err
	}
	answers, err := r.queries.CountFeedbackAnswers(ctx, activityID)
	if err != nil {
		return Tally{}, fmt.Errorf("feedback.Tally: %w", err)
	}
	for _, row := range answers {
		tally.Answers[row.QuestionID] = int(row.AnswerCount)
	}
	options, err := r.queries.CountFeedbackOptionAnswers(ctx, activityID)
	if err != nil {
		return Tally{}, fmt.Errorf("feedback.Tally: %w", err)
	}
	for _, row := range options {
		optionID, parseErr := uuid.Parse(row.OptionID)
		if parseErr != nil {
			return Tally{}, fmt.Errorf("feedback.Tally: option of question %s: %w", row.QuestionID, parseErr)
		}
		tally.Options[optionID] = int(row.AnswerCount)
	}
	ratings, err := r.queries.CountFeedbackRatings(ctx, activityID)
	if err != nil {
		return Tally{}, fmt.Errorf("feedback.Tally: %w", err)
	}
	for _, row := range ratings {
		if tally.Ratings[row.QuestionID] == nil {
			tally.Ratings[row.QuestionID] = make(map[int]int)
		}
		tally.Ratings[row.QuestionID][int(row.Rating)] = int(row.AnswerCount)
	}
	texts, err := r.queries.ListFeedbackTextAnswers(ctx, sqlcdb.ListFeedbackTextAnswersParams{
		ActivityID: activityID, PerQuestion: maxSummaryTexts,
	})
	if err != nil {
		return Tally{}, fmt.Errorf("feedback.Tally: %w", err)
	}
	for _, row := range texts {
		tally.Texts[row.QuestionID] = append(tally.Texts[row.QuestionID], row.Body)
	}
	return tally, nil
}

// CreateActivity implements Tx.
func (t *transaction) CreateActivity(ctx context.Context, activity Activity) (Activity, error) {
	return t.activities.CreateActivity(ctx, t.tx, activity)
}

// UpdateActivity implements Tx.
func (t *transaction) UpdateActivity(ctx context.Context, id uuid.UUID, changes ActivityChanges) (Activity, error) {
	return t.activities.UpdateActivity(ctx, t.tx, id, changes)
}

// CreateSettings implements Tx.
func (t *transaction) CreateSettings(ctx context.Context, settings Settings) (Settings, error) {
	row, err := t.queries.CreateFeedbackSettings(ctx, sqlcdb.CreateFeedbackSettingsParams{
		ActivityID:            settings.ActivityID,
		Anonymous:             settings.Anonymous,
		AllowMultiple:         settings.AllowMultiple,
		ShowSummaryToStudents: settings.ShowSummary,
		OpenAt:                settings.OpenAt,
		CloseAt:               settings.CloseAt,
	})
	if err != nil {
		return Settings{}, fmt.Errorf("feedback.CreateSettings: %w", err)
	}
	return toSettings(row), nil
}

// LockSettings implements Tx.
func (t *transaction) LockSettings(ctx context.Context, activityID uuid.UUID) (Settings, error) {
	row, err := t.queries.LockFeedbackSettings(ctx, activityID)
	if err != nil {
		return Settings{}, notFound("LockSettings", err)
	}
	return toSettings(row), nil
}

// ShareSettings implements Tx.
func (t *transaction) ShareSettings(ctx context.Context, activityID uuid.UUID) (Settings, error) {
	row, err := t.queries.ShareFeedbackSettings(ctx, activityID)
	if err != nil {
		return Settings{}, notFound("ShareSettings", err)
	}
	return toSettings(row), nil
}

// UpdateSettings implements Tx.
func (t *transaction) UpdateSettings(ctx context.Context, settings Settings) (Settings, error) {
	row, err := t.queries.UpdateFeedbackSettings(ctx, sqlcdb.UpdateFeedbackSettingsParams{
		ActivityID:            settings.ActivityID,
		Anonymous:             settings.Anonymous,
		AllowMultiple:         settings.AllowMultiple,
		ShowSummaryToStudents: settings.ShowSummary,
		OpenAt:                settings.OpenAt,
		CloseAt:               settings.CloseAt,
	})
	if err != nil {
		return Settings{}, notFound("UpdateSettings", err)
	}
	return toSettings(row), nil
}

// GetQuestion implements Tx.
func (t *transaction) GetQuestion(ctx context.Context, activityID, questionID uuid.UUID) (Question, error) {
	row, err := t.queries.GetFeedbackQuestion(ctx, sqlcdb.GetFeedbackQuestionParams{ID: questionID, ActivityID: activityID})
	if err != nil {
		return Question{}, notFound("GetQuestion", err)
	}
	return toQuestion(row)
}

// CreateQuestion implements Tx.
func (t *transaction) CreateQuestion(ctx context.Context, question Question) (Question, error) {
	options, err := json.Marshal(questionOptions{Choices: question.Options, RatingMax: question.RatingMax})
	if err != nil {
		return Question{}, fmt.Errorf("feedback.CreateQuestion: %w", err)
	}
	row, err := t.queries.CreateFeedbackQuestion(ctx, sqlcdb.CreateFeedbackQuestionParams{
		ID:         question.ID,
		ActivityID: question.ActivityID,
		Kind:       question.Kind,
		Prompt:     question.Prompt,
		Required:   question.Required,
		Options:    options,
	})
	if err != nil {
		return Question{}, fmt.Errorf("feedback.CreateQuestion: %w", err)
	}
	return toQuestion(row)
}

// UpdateQuestion implements Tx.
func (t *transaction) UpdateQuestion(ctx context.Context, question Question) (Question, error) {
	options, err := json.Marshal(questionOptions{Choices: question.Options, RatingMax: question.RatingMax})
	if err != nil {
		return Question{}, fmt.Errorf("feedback.UpdateQuestion: %w", err)
	}
	row, err := t.queries.UpdateFeedbackQuestion(ctx, sqlcdb.UpdateFeedbackQuestionParams{
		ID:         question.ID,
		ActivityID: question.ActivityID,
		Kind:       question.Kind,
		Prompt:     question.Prompt,
		Required:   question.Required,
		Options:    options,
	})
	if err != nil {
		return Question{}, notFound("UpdateQuestion", err)
	}
	return toQuestion(row)
}

// DeleteQuestion implements Tx.
func (t *transaction) DeleteQuestion(ctx context.Context, activityID, questionID uuid.UUID) error {
	deleted, err := t.queries.DeleteFeedbackQuestion(ctx, sqlcdb.DeleteFeedbackQuestionParams{
		ID: questionID, ActivityID: activityID,
	})
	if err != nil {
		return fmt.Errorf("feedback.DeleteQuestion: %w", err)
	}
	if deleted == 0 {
		return apperr.ErrNotFound
	}
	return nil
}

// ReorderQuestions implements Tx.
func (t *transaction) ReorderQuestions(ctx context.Context, activityID uuid.UUID, questionIDs []uuid.UUID) error {
	if _, err := t.queries.ReorderFeedbackQuestions(ctx, sqlcdb.ReorderFeedbackQuestionsParams{
		ActivityID: activityID, QuestionIds: questionIDs,
	}); err != nil {
		return fmt.Errorf("feedback.ReorderQuestions: %w", err)
	}
	return nil
}

// QuestionHasAnswers implements Tx.
func (t *transaction) QuestionHasAnswers(ctx context.Context, questionID uuid.UUID) (bool, error) {
	answered, err := t.queries.FeedbackQuestionHasAnswers(ctx, questionID)
	if err != nil {
		return false, fmt.Errorf("feedback.QuestionHasAnswers: %w", err)
	}
	return answered, nil
}

// AddRespondent implements Tx.
func (t *transaction) AddRespondent(ctx context.Context, activityID, userID uuid.UUID) (bool, error) {
	added, err := t.queries.AddFeedbackRespondent(ctx, sqlcdb.AddFeedbackRespondentParams{
		ActivityID: activityID, UserID: userID,
	})
	if err != nil {
		return false, fmt.Errorf("feedback.AddRespondent: %w", err)
	}
	return added > 0, nil
}

// CreateSubmission implements Tx.
func (t *transaction) CreateSubmission(ctx context.Context, submission Submission) error {
	if err := t.queries.CreateFeedbackSubmission(ctx, sqlcdb.CreateFeedbackSubmissionParams{
		ID:          submission.ID,
		ActivityID:  submission.ActivityID,
		UserID:      submission.UserID,
		SubmittedAt: submission.SubmittedAt,
	}); err != nil {
		return fmt.Errorf("feedback.CreateSubmission: %w", err)
	}
	for _, answer := range submission.Answers {
		value, err := json.Marshal(answerValue{OptionIDs: answer.OptionIDs, Rating: answer.Rating, Text: answer.Text})
		if err != nil {
			return fmt.Errorf("feedback.CreateSubmission: %w", err)
		}
		id, err := newResponseID(submission.UserID == nil)
		if err != nil {
			return err
		}
		if err = t.queries.CreateFeedbackAnswer(ctx, sqlcdb.CreateFeedbackAnswerParams{
			ID: id, SubmissionID: submission.ID, QuestionID: answer.QuestionID, Value: value,
		}); err != nil {
			return fmt.Errorf("feedback.CreateSubmission: %w", err)
		}
	}
	return nil
}

func toSettings(row sqlcdb.FeedbackSetting) Settings {
	return Settings{
		ActivityID:    row.ActivityID,
		Anonymous:     row.Anonymous,
		AllowMultiple: row.AllowMultiple,
		ShowSummary:   row.ShowSummaryToStudents,
		OpenAt:        normalizeTime(row.OpenAt),
		CloseAt:       normalizeTime(row.CloseAt),
	}
}

func toQuestion(row sqlcdb.FeedbackQuestion) (Question, error) {
	var options questionOptions
	if err := json.Unmarshal(row.Options, &options); err != nil {
		return Question{}, fmt.Errorf("feedback.toQuestion: options of %s: %w", row.ID, err)
	}
	return Question{
		ID:         row.ID,
		ActivityID: row.ActivityID,
		Position:   row.Position,
		Kind:       row.Kind,
		Prompt:     row.Prompt,
		Required:   row.Required,
		Options:    options.Choices,
		RatingMax:  options.RatingMax,
		CreatedAt:  row.CreatedAt.UTC(),
		UpdatedAt:  row.UpdatedAt.UTC(),
	}, nil
}

func toSubmissions(rows []sqlcdb.FeedbackSubmission, answers []sqlcdb.FeedbackAnswer) ([]Submission, error) {
	bySubmission := make(map[uuid.UUID][]Answer, len(rows))
	for _, row := range answers {
		var value answerValue
		if err := json.Unmarshal(row.Value, &value); err != nil {
			return nil, fmt.Errorf("feedback.toSubmissions: answer to %s: %w", row.QuestionID, err)
		}
		bySubmission[row.SubmissionID] = append(bySubmission[row.SubmissionID], Answer{
			QuestionID: row.QuestionID, OptionIDs: value.OptionIDs, Rating: value.Rating, Text: value.Text,
		})
	}
	submissions := make([]Submission, len(rows))
	for i, row := range rows {
		submissions[i] = Submission{
			ID:          row.ID,
			ActivityID:  row.ActivityID,
			UserID:      row.UserID,
			SubmittedAt: row.SubmittedAt.UTC(),
			Answers:     bySubmission[row.ID],
		}
	}
	return submissions, nil
}
