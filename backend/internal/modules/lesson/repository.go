package lesson

import (
	"context"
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

// Repository stores lessons and their attempts in PostgreSQL.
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

// translate wraps err and turns a missing row into apperr.ErrNotFound.
func translate(op string, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, pgx.ErrNoRows):
		return fmt.Errorf("lesson.%s: %w", op, apperr.ErrNotFound)
	default:
		return fmt.Errorf("lesson.%s: %w", op, err)
	}
}

// ---- reading ----

// GetSettings implements Querier.
func (r reader) GetSettings(ctx context.Context, activityID uuid.UUID) (Settings, error) {
	row, err := r.queries.GetLessonSettings(ctx, activityID)
	return toSettings(row), translate("GetSettings", err)
}

// CountPages implements Querier.
func (r reader) CountPages(ctx context.Context, activityID uuid.UUID) (int, error) {
	count, err := r.queries.CountLessonPages(ctx, activityID)
	return int(count), translate("CountPages", err)
}

// ListPages implements Querier.
func (r reader) ListPages(ctx context.Context, activityID uuid.UUID) ([]Page, error) {
	rows, err := r.queries.ListLessonPages(ctx, activityID)
	if err != nil {
		return nil, translate("ListPages", err)
	}
	branches, err := r.queries.ListLessonBranches(ctx, activityID)
	if err != nil {
		return nil, translate("ListPages", err)
	}
	byPage := make(map[uuid.UUID][]Branch, len(rows))
	for _, row := range branches {
		byPage[row.PageID] = append(byPage[row.PageID], toBranch(row))
	}
	pages := make([]Page, len(rows))
	for i, row := range rows {
		pages[i] = toPage(row, byPage[row.ID])
	}
	return pages, nil
}

// CountSteps implements Querier.
func (r reader) CountSteps(ctx context.Context, activityID uuid.UUID) (map[uuid.UUID]int, error) {
	rows, err := r.queries.CountLessonPageSteps(ctx, activityID)
	if err != nil {
		return nil, translate("CountSteps", err)
	}
	counts := make(map[uuid.UUID]int, len(rows))
	for _, row := range rows {
		counts[row.PageID] = int(row.StepCount)
	}
	return counts, nil
}

// GetAttempt implements Querier.
func (r reader) GetAttempt(ctx context.Context, activityID, attemptID uuid.UUID) (Attempt, error) {
	row, err := r.queries.GetLessonAttempt(ctx, sqlcdb.GetLessonAttemptParams{ID: attemptID, ActivityID: activityID})
	return toAttempt(row), translate("GetAttempt", err)
}

// ListUserAttempts implements Querier.
func (r reader) ListUserAttempts(ctx context.Context, activityID, userID uuid.UUID) ([]Attempt, error) {
	rows, err := r.queries.ListUserLessonAttempts(ctx, sqlcdb.ListUserLessonAttemptsParams{ActivityID: activityID, UserID: userID})
	return toAttempts(rows), translate("ListUserAttempts", err)
}

// ListAttemptsOf implements Querier.
func (r reader) ListAttemptsOf(ctx context.Context, activityID uuid.UUID, userIDs []uuid.UUID) ([]Attempt, error) {
	rows, err := r.queries.ListLessonAttemptsOfUsers(ctx, sqlcdb.ListLessonAttemptsOfUsersParams{ActivityID: activityID, UserIds: userIDs})
	return toAttempts(rows), translate("ListAttemptsOf", err)
}

// ListAttempts implements Querier.
func (r reader) ListAttempts(ctx context.Context, activityID uuid.UUID, paging Paging) ([]Attempt, error) {
	rows, err := r.queries.ListLessonAttempts(ctx, sqlcdb.ListLessonAttemptsParams{
		ActivityID: activityID,
		PageLimit:  int32(paging.Limit),  // #nosec G115 -- normalize caps it at MaxPageSize
		PageOffset: int32(paging.Offset), // #nosec G115 -- normalize caps it at 1<<30
	})
	return toAttempts(rows), translate("ListAttempts", err)
}

// ListAllAttempts implements Querier.
func (r reader) ListAllAttempts(ctx context.Context, activityID uuid.UUID) ([]Attempt, error) {
	rows, err := r.queries.ListAllLessonAttempts(ctx, activityID)
	return toAttempts(rows), translate("ListAllAttempts", err)
}

// AttemptStats implements Querier.
func (r reader) AttemptStats(ctx context.Context, activityID uuid.UUID) (AttemptStats, error) {
	row, err := r.queries.LessonAttemptStats(ctx, activityID)
	if err != nil {
		return AttemptStats{}, translate("AttemptStats", err)
	}
	stats := AttemptStats{
		Participants: int(row.ParticipantCount), Attempts: int(row.AttemptCount), Completed: int(row.CompletedCount),
	}
	if stats.Completed > 0 {
		stats.AverageScore, stats.HighestScore = &row.AverageScore, &row.HighestScore
	}
	return stats, nil
}

// ListSteps implements Querier.
func (r reader) ListSteps(ctx context.Context, attemptID uuid.UUID) ([]Step, error) {
	rows, err := r.queries.ListLessonAttemptSteps(ctx, attemptID)
	if err != nil {
		return nil, translate("ListSteps", err)
	}
	steps := make([]Step, len(rows))
	for i, row := range rows {
		steps[i] = toStep(row)
	}
	return steps, nil
}

// ---- writing ----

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
	row, err := t.queries.CreateLessonSettings(ctx, sqlcdb.CreateLessonSettingsParams{
		ActivityID: settings.ActivityID, MaxScore: settings.MaxScore, MaxAttempts: settings.MaxAttempts,
		AllowReview: settings.AllowReview, GradingMethod: settings.GradingMethod,
		OpenAt: settings.OpenAt, CloseAt: settings.CloseAt,
	})
	return toSettings(row), translate("CreateSettings", err)
}

// LockSettings implements Tx.
func (t *transaction) LockSettings(ctx context.Context, activityID uuid.UUID) (Settings, error) {
	row, err := t.queries.LockLessonSettings(ctx, activityID)
	return toSettings(row), translate("LockSettings", err)
}

// ShareSettings implements Tx.
func (t *transaction) ShareSettings(ctx context.Context, activityID uuid.UUID) (Settings, error) {
	row, err := t.queries.ShareLessonSettings(ctx, activityID)
	return toSettings(row), translate("ShareSettings", err)
}

// UpdateSettings implements Tx.
func (t *transaction) UpdateSettings(ctx context.Context, settings Settings) (Settings, error) {
	row, err := t.queries.UpdateLessonSettings(ctx, sqlcdb.UpdateLessonSettingsParams{
		ActivityID: settings.ActivityID, MaxScore: settings.MaxScore, MaxAttempts: settings.MaxAttempts,
		AllowReview: settings.AllowReview, GradingMethod: settings.GradingMethod,
		OpenAt: settings.OpenAt, CloseAt: settings.CloseAt,
	})
	return toSettings(row), translate("UpdateSettings", err)
}

// CreatePage implements Tx.
func (t *transaction) CreatePage(ctx context.Context, page Page) (Page, error) {
	row, err := t.queries.CreateLessonPage(ctx, sqlcdb.CreateLessonPageParams{
		ID: page.ID, ActivityID: page.ActivityID, Kind: page.Kind, QuestionType: nonEmpty(page.QuestionType),
		Title: page.Title, BodyHtml: page.BodyHTML,
	})
	if err != nil {
		return Page{}, translate("CreatePage", err)
	}
	return t.saveBranches(ctx, row, page.Branches)
}

// UpdatePage implements Tx.
func (t *transaction) UpdatePage(ctx context.Context, page Page) (Page, error) {
	row, err := t.queries.UpdateLessonPage(ctx, sqlcdb.UpdateLessonPageParams{
		ID: page.ID, ActivityID: page.ActivityID, Kind: page.Kind, QuestionType: nonEmpty(page.QuestionType),
		Title: page.Title, BodyHtml: page.BodyHTML,
	})
	if err != nil {
		return Page{}, translate("UpdatePage", err)
	}
	keep := make([]uuid.UUID, len(page.Branches))
	for i, branch := range page.Branches {
		keep[i] = branch.ID
	}
	if err = t.queries.DeleteOtherLessonBranches(ctx, sqlcdb.DeleteOtherLessonBranchesParams{PageID: page.ID, KeepIds: keep}); err != nil {
		return Page{}, translate("UpdatePage", err)
	}
	return t.saveBranches(ctx, row, page.Branches)
}

func (t *transaction) saveBranches(ctx context.Context, row sqlcdb.LessonPage, branches []Branch) (Page, error) {
	saved := make([]Branch, len(branches))
	for i, branch := range branches {
		stored, err := t.queries.UpsertLessonBranch(ctx, sqlcdb.UpsertLessonBranchParams{
			ID: branch.ID, PageID: row.ID, Position: branch.Position, Label: branch.Label,
			AnswerText: branch.AnswerText, ResponseHtml: nonEmpty(branch.ResponseHTML),
			IsCorrect: branch.IsCorrect, Score: branch.Score,
			JumpType: branch.JumpType, JumpTargetPageID: branch.JumpTarget,
		})
		if err != nil {
			return Page{}, translate("saveBranches", err)
		}
		saved[i] = toBranch(stored)
	}
	return toPage(row, saved), nil
}

// DeletePage implements Tx.
func (t *transaction) DeletePage(ctx context.Context, activityID, pageID uuid.UUID) error {
	deleted, err := t.queries.DeleteLessonPage(ctx, sqlcdb.DeleteLessonPageParams{ID: pageID, ActivityID: activityID})
	if err == nil && deleted == 0 {
		err = apperr.ErrNotFound
	}
	return translate("DeletePage", err)
}

// ReorderPages implements Tx.
func (t *transaction) ReorderPages(ctx context.Context, activityID uuid.UUID, pageIDs []uuid.UUID) error {
	_, err := t.queries.ReorderLessonPages(ctx, sqlcdb.ReorderLessonPagesParams{ActivityID: activityID, PageIds: pageIDs})
	return translate("ReorderPages", err)
}

// PageHasSteps implements Tx.
func (t *transaction) PageHasSteps(ctx context.Context, pageID uuid.UUID) (bool, error) {
	found, err := t.queries.LessonPageHasSteps(ctx, pageID)
	return found, translate("PageHasSteps", err)
}

// PageIsTarget implements Tx.
func (t *transaction) PageIsTarget(ctx context.Context, pageID uuid.UUID) (bool, error) {
	found, err := t.queries.LessonPageIsTarget(ctx, pageID)
	return found, translate("PageIsTarget", err)
}

// MoveAttempts implements Tx.
func (t *transaction) MoveAttempts(ctx context.Context, from uuid.UUID, to *uuid.UUID) error {
	return translate("MoveAttempts", t.queries.MoveLessonAttempts(ctx, sqlcdb.MoveLessonAttemptsParams{FromPageID: from, ToPageID: to}))
}

// CreateAttempt implements Tx.
func (t *transaction) CreateAttempt(ctx context.Context, attempt Attempt) (Attempt, error) {
	row, err := t.queries.CreateLessonAttempt(ctx, sqlcdb.CreateLessonAttemptParams{
		ID: attempt.ID, ActivityID: attempt.ActivityID, UserID: attempt.UserID, AttemptNumber: attempt.Number,
		CurrentPageID: attempt.CurrentPageID, StartedAt: attempt.StartedAt,
	})
	return toAttempt(row), translate("CreateAttempt", err)
}

// LockAttempt implements Tx.
func (t *transaction) LockAttempt(ctx context.Context, activityID, attemptID uuid.UUID) (Attempt, error) {
	row, err := t.queries.LockLessonAttempt(ctx, sqlcdb.LockLessonAttemptParams{ID: attemptID, ActivityID: activityID})
	return toAttempt(row), translate("LockAttempt", err)
}

// SaveAttempt implements Tx.
func (t *transaction) SaveAttempt(ctx context.Context, attempt Attempt) (Attempt, error) {
	row, err := t.queries.SaveLessonAttempt(ctx, sqlcdb.SaveLessonAttemptParams{
		ID: attempt.ID, Status: attempt.Status, CurrentPageID: attempt.CurrentPageID, StepCount: attempt.StepCount,
		EarnedPoints: attempt.EarnedPoints, MaxPoints: attempt.MaxPoints, Score: attempt.Score, CompletedAt: attempt.CompletedAt,
	})
	return toAttempt(row), translate("SaveAttempt", err)
}

// RescaleAttempts implements Tx.
func (t *transaction) RescaleAttempts(ctx context.Context, activityID uuid.UUID, maxScore float64) error {
	return translate("RescaleAttempts", t.queries.RescaleLessonAttempts(ctx, sqlcdb.RescaleLessonAttemptsParams{
		ActivityID: activityID, MaxScore: maxScore,
	}))
}

// CreateStep implements Tx.
func (t *transaction) CreateStep(ctx context.Context, step Step) (Step, error) {
	row, err := t.queries.CreateLessonAttemptStep(ctx, sqlcdb.CreateLessonAttemptStepParams{
		ID: step.ID, AttemptID: step.AttemptID, PageID: step.PageID, BranchID: step.BranchID,
		AnswerText: step.AnswerText, IsCorrect: step.IsCorrect,
		PointsAwarded: step.PointsAwarded, PointsPossible: step.PointsPossible,
		StepOrder: step.Order, AnsweredAt: step.AnsweredAt,
	})
	return toStep(row), translate("CreateStep", err)
}

// ---- rows ----

func nonEmpty(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func textOr(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func toSettings(row sqlcdb.LessonSetting) Settings {
	return Settings{
		ActivityID: row.ActivityID, MaxScore: row.MaxScore, MaxAttempts: row.MaxAttempts,
		AllowReview: row.AllowReview, GradingMethod: row.GradingMethod,
		OpenAt: normalizeTime(row.OpenAt), CloseAt: normalizeTime(row.CloseAt),
	}
}

func toPage(row sqlcdb.LessonPage, branches []Branch) Page {
	return Page{
		ID: row.ID, ActivityID: row.ActivityID, Position: row.Position,
		Kind: row.Kind, QuestionType: textOr(row.QuestionType),
		Title: row.Title, BodyHTML: row.BodyHtml, Branches: branches,
		CreatedAt: row.CreatedAt.UTC(), UpdatedAt: row.UpdatedAt.UTC(),
	}
}

func toBranch(row sqlcdb.LessonBranch) Branch {
	return Branch{
		ID: row.ID, PageID: row.PageID, Position: row.Position, Label: row.Label,
		AnswerText: row.AnswerText, ResponseHTML: textOr(row.ResponseHtml),
		IsCorrect: row.IsCorrect, Score: row.Score, JumpType: row.JumpType, JumpTarget: row.JumpTargetPageID,
	}
}

func toAttempt(row sqlcdb.LessonAttempt) Attempt {
	return Attempt{
		ID: row.ID, ActivityID: row.ActivityID, UserID: row.UserID, Number: row.AttemptNumber,
		Status: row.Status, CurrentPageID: row.CurrentPageID, StepCount: row.StepCount,
		EarnedPoints: row.EarnedPoints, MaxPoints: row.MaxPoints, Score: row.Score,
		StartedAt: row.StartedAt.UTC(), CompletedAt: normalizeTime(row.CompletedAt),
	}
}

func toAttempts(rows []sqlcdb.LessonAttempt) []Attempt {
	attempts := make([]Attempt, len(rows))
	for i, row := range rows {
		attempts[i] = toAttempt(row)
	}
	return attempts
}

func toStep(row sqlcdb.LessonAttemptStep) Step {
	return Step{
		ID: row.ID, AttemptID: row.AttemptID, PageID: row.PageID, BranchID: row.BranchID,
		AnswerText: row.AnswerText, IsCorrect: row.IsCorrect,
		PointsAwarded: row.PointsAwarded, PointsPossible: row.PointsPossible,
		Order: row.StepOrder, AnsweredAt: row.AnsweredAt.UTC(),
	}
}
