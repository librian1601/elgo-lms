package completion

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/librian1601/elgo-lms/backend/internal/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// Repository persists activity completion rules, prerequisites, and completion
// states via sqlc queries.
type Repository struct {
	pool *pgxpool.Pool
	q    *db.Queries
}

var _ Store = (*Repository)(nil)

// NewRepository constructs a Repository backed by pool.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool, q: db.New(pool)}
}

// InTx executes fn inside a PostgreSQL transaction.
func (r *Repository) InTx(ctx context.Context, fn func(Querier) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("completion.InTx: begin: %w", err)
	}
	txRepo := &Repository{pool: r.pool, q: r.q.WithTx(tx)}
	if err = fn(txRepo); err != nil {
		if rbErr := tx.Rollback(ctx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
			return fmt.Errorf("%w (rollback: %w)", err, rbErr)
		}
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("completion.InTx: commit: %w", err)
	}
	return nil
}

// LockCourseGraph acquires a transaction-scoped advisory lock for courseID so
// concurrent prerequisite updates serialize their cycle checks.
func (r *Repository) LockCourseGraph(ctx context.Context, courseID uuid.UUID) error {
	if err := r.q.LockCourseCompletionGraph(ctx, courseID.String()); err != nil {
		return fmt.Errorf("completion.LockCourseGraph: %w", err)
	}
	return nil
}

// GetRule returns the completion rule for activityID or apperr.ErrNotFound.
func (r *Repository) GetRule(ctx context.Context, activityID uuid.UUID) (Rule, error) {
	row, err := r.q.GetActivityCompletionRule(ctx, activityID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Rule{}, apperr.ErrNotFound
	}
	if err != nil {
		return Rule{}, fmt.Errorf("completion.GetRule: %w", err)
	}
	return toRule(row), nil
}

// ListRules returns all configured completion rules among activityIDs.
func (r *Repository) ListRules(ctx context.Context, activityIDs []uuid.UUID) ([]Rule, error) {
	if len(activityIDs) == 0 {
		return nil, nil
	}
	rows, err := r.q.ListCompletionRulesByActivities(ctx, activityIDs)
	if err != nil {
		return nil, fmt.Errorf("completion.ListRules: %w", err)
	}
	out := make([]Rule, len(rows))
	for i, row := range rows {
		out[i] = toRule(row)
	}
	return out, nil
}

// UpsertRule creates or updates an activity's completion rule.
func (r *Repository) UpsertRule(ctx context.Context, rule Rule) (Rule, error) {
	meta := rule.Metadata
	if len(meta) == 0 {
		meta = []byte("{}")
	}
	row, err := r.q.UpsertActivityCompletionRule(ctx, db.UpsertActivityCompletionRuleParams{
		ActivityID:      rule.ActivityID,
		Mode:            rule.Mode,
		RequireView:     rule.RequireView,
		RequireSubmit:   rule.RequireSubmit,
		RequireGrade:    rule.RequireGrade,
		MinGradePercent: rule.MinGradePercent,
		Metadata:        meta,
	})
	if err != nil {
		return Rule{}, fmt.Errorf("completion.UpsertRule: %w", err)
	}
	return toRule(row), nil
}

// ListActivityPrerequisites returns the direct prerequisite activity IDs for activityID.
func (r *Repository) ListActivityPrerequisites(ctx context.Context, activityID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := r.q.ListActivityPrerequisites(ctx, activityID)
	if err != nil {
		return nil, fmt.Errorf("completion.ListActivityPrerequisites: %w", err)
	}
	return ids, nil
}

// ListPrerequisitesByActivities returns all prerequisite edges originating from activityIDs.
func (r *Repository) ListPrerequisitesByActivities(ctx context.Context, activityIDs []uuid.UUID) ([]PrerequisiteEdge, error) {
	if len(activityIDs) == 0 {
		return nil, nil
	}
	rows, err := r.q.ListPrerequisitesByActivities(ctx, activityIDs)
	if err != nil {
		return nil, fmt.Errorf("completion.ListPrerequisitesByActivities: %w", err)
	}
	out := make([]PrerequisiteEdge, len(rows))
	for i, row := range rows {
		out[i] = PrerequisiteEdge{
			ActivityID:             row.ActivityID,
			PrerequisiteActivityID: row.PrerequisiteActivityID,
			CreatedAt:              row.CreatedAt.UTC(),
		}
	}
	return out, nil
}

// ReplacePrerequisites atomically replaces the direct prerequisite list of
// activityID. Callers should run it inside InTx after LockCourseGraph.
func (r *Repository) ReplacePrerequisites(ctx context.Context, activityID uuid.UUID, prereqIDs []uuid.UUID) error {
	if err := r.q.DeleteActivityPrerequisites(ctx, activityID); err != nil {
		return fmt.Errorf("completion.ReplacePrerequisites: delete: %w", err)
	}
	for _, pid := range prereqIDs {
		if err := r.q.InsertActivityPrerequisite(ctx, db.InsertActivityPrerequisiteParams{
			ActivityID:             activityID,
			PrerequisiteActivityID: pid,
		}); err != nil {
			return fmt.Errorf("completion.ReplacePrerequisites: insert: %w", err)
		}
	}
	return nil
}

// GetCompletion returns one user's completion record for activityID or apperr.ErrNotFound.
func (r *Repository) GetCompletion(ctx context.Context, activityID, userID uuid.UUID) (State, error) {
	row, err := r.q.GetActivityCompletion(ctx, db.GetActivityCompletionParams{
		ActivityID: activityID,
		UserID:     userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return State{}, apperr.ErrNotFound
	}
	if err != nil {
		return State{}, fmt.Errorf("completion.GetCompletion: %w", err)
	}
	return toState(row), nil
}

// LockCompletion locks one user's completion FOR UPDATE inside a transaction. The
// lock also holds when it returns apperr.ErrNotFound, so that two first signals
// cannot overwrite each other.
func (r *Repository) LockCompletion(ctx context.Context, activityID, userID uuid.UUID) (State, error) {
	// A separate statement: the read below must see what the previous holder of
	// the lock committed.
	if err := r.q.LockActivityCompletionSlot(ctx, db.LockActivityCompletionSlotParams{
		ActivityID: activityID.String(),
		UserID:     userID.String(),
	}); err != nil {
		return State{}, fmt.Errorf("completion.LockCompletion: %w", err)
	}
	row, err := r.q.LockActivityCompletion(ctx, db.LockActivityCompletionParams{
		ActivityID: activityID,
		UserID:     userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return State{}, apperr.ErrNotFound
	}
	if err != nil {
		return State{}, fmt.Errorf("completion.LockCompletion: %w", err)
	}
	return toState(row), nil
}

// UpsertCompletion inserts or updates one user's completion state.
func (r *Repository) UpsertCompletion(ctx context.Context, state State) (State, error) {
	meta := state.Metadata
	if len(meta) == 0 {
		meta = []byte("{}")
	}
	row, err := r.q.UpsertActivityCompletion(ctx, db.UpsertActivityCompletionParams{
		ActivityID:  state.ActivityID,
		UserID:      state.UserID,
		Status:      state.Status,
		Source:      state.Source,
		CompletedAt: state.CompletedAt,
		Metadata:    meta,
	})
	if err != nil {
		return State{}, fmt.Errorf("completion.UpsertCompletion: %w", err)
	}
	return toState(row), nil
}

// ListUserCompletions returns a user's completion rows for activityIDs.
func (r *Repository) ListUserCompletions(ctx context.Context, userID uuid.UUID, activityIDs []uuid.UUID) ([]State, error) {
	if len(activityIDs) == 0 {
		return nil, nil
	}
	rows, err := r.q.ListUserCompletionsByActivities(ctx, db.ListUserCompletionsByActivitiesParams{
		UserID:      userID,
		ActivityIds: activityIDs,
	})
	if err != nil {
		return nil, fmt.Errorf("completion.ListUserCompletions: %w", err)
	}
	out := make([]State, len(rows))
	for i, row := range rows {
		out[i] = toState(row)
	}
	return out, nil
}

// ListCompletionsByUsers returns completion rows for activityIDs and userIDs.
func (r *Repository) ListCompletionsByUsers(ctx context.Context, activityIDs, userIDs []uuid.UUID) ([]State, error) {
	if len(activityIDs) == 0 || len(userIDs) == 0 {
		return nil, nil
	}
	rows, err := r.q.ListCompletionsByActivitiesAndUsers(ctx, db.ListCompletionsByActivitiesAndUsersParams{
		ActivityIds: activityIDs,
		UserIds:     userIDs,
	})
	if err != nil {
		return nil, fmt.Errorf("completion.ListCompletionsByUsers: %w", err)
	}
	out := make([]State, len(rows))
	for i, row := range rows {
		out[i] = toState(row)
	}
	return out, nil
}

func toRule(row db.ActivityCompletionRule) Rule {
	return Rule{
		ActivityID:      row.ActivityID,
		Mode:            row.Mode,
		RequireView:     row.RequireView,
		RequireSubmit:   row.RequireSubmit,
		RequireGrade:    row.RequireGrade,
		MinGradePercent: row.MinGradePercent,
		Metadata:        row.Metadata,
		CreatedAt:       row.CreatedAt.UTC(),
		UpdatedAt:       row.UpdatedAt.UTC(),
	}
}

func toState(row db.ActivityCompletion) State {
	var completedAt *time.Time
	if row.CompletedAt != nil {
		t := row.CompletedAt.UTC()
		completedAt = &t
	}
	return State{
		ActivityID:  row.ActivityID,
		UserID:      row.UserID,
		Status:      row.Status,
		Source:      row.Source,
		CompletedAt: completedAt,
		Metadata:    row.Metadata,
		UpdatedAt:   row.UpdatedAt.UTC(),
	}
}
