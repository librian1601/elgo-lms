package choice

import (
	"context"
	"errors"
	"fmt"
	"time"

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

// Repository stores choices, options, and responses in PostgreSQL.
type Repository struct {
	pool       *pgxpool.Pool
	queries    *sqlcdb.Queries
	activities ActivityWriter
}

// NewRepository creates a Repository.
func NewRepository(pool *pgxpool.Pool, activities ActivityWriter) *Repository {
	return &Repository{pool: pool, queries: sqlcdb.New(pool), activities: activities}
}

var _ Store = (*Repository)(nil)

type txQuerier struct {
	queries *sqlcdb.Queries
}

var _ Querier = (*txQuerier)(nil)

// InTx runs fn inside one PostgreSQL transaction.
func (r *Repository) InTx(ctx context.Context, fn func(Querier) error) error {
	return db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		return fn(&txQuerier{queries: r.queries.WithTx(tx)})
	})
}

// HaveResponses reports whether any of activityIDs already has a response.
// Called by the course module's section deletion guardrail inside its tx.
func (r *Repository) HaveResponses(ctx context.Context, tx pgx.Tx, activityIDs []uuid.UUID) (bool, error) {
	exists, err := r.queries.WithTx(tx).HaveChoiceResponses(ctx, activityIDs)
	if err != nil {
		return false, fmt.Errorf("choice.HaveResponses: %w", err)
	}
	return exists, nil
}

// CreateChoice inserts the activity row, activity_choices row, and initial
// choice_options in a single transaction.
func (r *Repository) CreateChoice(ctx context.Context, activity Activity, settings Settings, options []Option) (Activity, Settings, []Option, error) {
	var createdActivity Activity
	var createdSettings Settings
	createdOptions := make([]Option, 0, len(options))

	err := db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		var txErr error
		createdActivity, txErr = r.activities.CreateActivity(ctx, tx, activity)
		if txErr != nil {
			return txErr
		}
		q := r.queries.WithTx(tx)
		row, txErr := q.CreateActivityChoice(ctx, sqlcdb.CreateActivityChoiceParams{
			ActivityID:    createdActivity.ID,
			AllowUpdate:   settings.AllowUpdate,
			AllowMultiple: settings.AllowMultiple,
			ShowResults:   settings.ShowResults,
			ShowNames:     settings.ShowNames,
			OpenAt:        settings.OpenAt,
			CloseAt:       settings.CloseAt,
		})
		if txErr != nil {
			return txErr
		}
		createdSettings = toSettings(row)
		for _, opt := range options {
			optRow, optErr := q.CreateChoiceOption(ctx, sqlcdb.CreateChoiceOptionParams{
				ID:         opt.ID,
				ActivityID: createdActivity.ID,
				Label:      opt.Label,
				MaxAnswers: opt.MaxAnswers,
				Position:   opt.Position,
			})
			if optErr != nil {
				return optErr
			}
			createdOptions = append(createdOptions, toOption(optRow))
		}
		return nil
	})
	if err != nil {
		return Activity{}, Settings{}, nil, fmt.Errorf("choice.CreateChoice: %w", err)
	}
	return createdActivity, createdSettings, createdOptions, nil
}

// UpdateChoice atomically locks and updates the activity row, choice settings,
// and optionally the option list.
func (r *Repository) UpdateChoice(ctx context.Context, activityID uuid.UUID, changes ChoiceChanges) (Activity, Settings, []Option, error) {
	var updatedActivity Activity
	var updatedSettings Settings
	var finalOptions []Option

	err := db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.queries.WithTx(tx)
		currentRow, txErr := q.LockActivityChoice(ctx, activityID)
		if txErr != nil {
			if errors.Is(txErr, pgx.ErrNoRows) {
				return apperr.ErrNotFound
			}
			return txErr
		}
		current := toSettings(currentRow)

		existingOptionRows, txErr := q.LockChoiceOptions(ctx, activityID)
		if txErr != nil {
			return txErr
		}

		updatedActivity, txErr = r.activities.UpdateActivity(ctx, tx, activityID, changes.ActivityChanges)
		if txErr != nil {
			return txErr
		}

		if changes.AllowUpdate != nil {
			current.AllowUpdate = *changes.AllowUpdate
		}
		if changes.AllowMultiple != nil {
			current.AllowMultiple = *changes.AllowMultiple
		}
		if changes.ShowResults != nil {
			current.ShowResults = *changes.ShowResults
		}
		if changes.ShowNames != nil {
			current.ShowNames = *changes.ShowNames
		}
		if changes.OpenAt.Set {
			current.OpenAt = normalizeTime(changes.OpenAt.Value)
		}
		if changes.CloseAt.Set {
			current.CloseAt = normalizeTime(changes.CloseAt.Value)
		}
		if txErr = validateWindow(current.OpenAt, current.CloseAt); txErr != nil {
			return txErr
		}

		savedRow, txErr := q.UpdateActivityChoice(ctx, sqlcdb.UpdateActivityChoiceParams{
			ActivityID:    activityID,
			AllowUpdate:   current.AllowUpdate,
			AllowMultiple: current.AllowMultiple,
			ShowResults:   current.ShowResults,
			ShowNames:     current.ShowNames,
			OpenAt:        current.OpenAt,
			CloseAt:       current.CloseAt,
		})
		if txErr != nil {
			return txErr
		}
		updatedSettings = toSettings(savedRow)

		if changes.Options != nil {
			existingByID := make(map[uuid.UUID]Option, len(existingOptionRows))
			for _, row := range existingOptionRows {
				existingByID[row.ID] = toOption(row)
			}
			countRows, countErr := q.CountChoiceResponsesByOption(ctx, activityID)
			if countErr != nil {
				return countErr
			}
			counts := make(map[uuid.UUID]int64, len(countRows))
			for _, c := range countRows {
				counts[c.OptionID] = c.ResponseCount
			}

			keptIDs := make(map[uuid.UUID]struct{}, len(changes.Options))
			for i, opt := range changes.Options {
				if opt.ID != nil {
					if _, ok := existingByID[*opt.ID]; !ok {
						return apperr.Invalid(fmt.Sprintf("options[%d].id", i), "does not belong to this choice")
					}
					if opt.MaxAnswers != nil && int64(*opt.MaxAnswers) < counts[*opt.ID] {
						return apperr.Conflict("choice_quota_below_responses",
							"maximum answers cannot be lower than existing responses for an option")
					}
					keptIDs[*opt.ID] = struct{}{}
				}
			}

			// Delete removed options first.
			for id := range existingByID {
				if _, keep := keptIDs[id]; !keep {
					if delErr := q.DeleteChoiceOption(ctx, sqlcdb.DeleteChoiceOptionParams{
						ID: id, ActivityID: activityID,
					}); delErr != nil {
						return delErr
					}
				}
			}

			// Upsert options in requested position order.
			finalOptions = make([]Option, 0, len(changes.Options))
			for i, opt := range changes.Options {
				pos := int32(i)
				if opt.ID != nil {
					row, updErr := q.UpdateChoiceOption(ctx, sqlcdb.UpdateChoiceOptionParams{
						ID:         *opt.ID,
						ActivityID: activityID,
						Label:      opt.Label,
						MaxAnswers: opt.MaxAnswers,
						Position:   pos,
					})
					if updErr != nil {
						return updErr
					}
					finalOptions = append(finalOptions, toOption(row))
				} else {
					optID, idErr := uuid.NewV7()
					if idErr != nil {
						return idErr
					}
					row, addErr := q.CreateChoiceOption(ctx, sqlcdb.CreateChoiceOptionParams{
						ID:         optID,
						ActivityID: activityID,
						Label:      opt.Label,
						MaxAnswers: opt.MaxAnswers,
						Position:   pos,
					})
					if addErr != nil {
						return addErr
					}
					finalOptions = append(finalOptions, toOption(row))
				}
			}
		} else {
			rows, listErr := q.ListChoiceOptions(ctx, activityID)
			if listErr != nil {
				return listErr
			}
			finalOptions = make([]Option, len(rows))
			for i, row := range rows {
				finalOptions[i] = toOption(row)
			}
		}
		return nil
	})
	if err != nil {
		return Activity{}, Settings{}, nil, fmt.Errorf("choice.UpdateChoice: %w", err)
	}
	return updatedActivity, updatedSettings, finalOptions, nil
}

// GetSettings implements Store.
func (r *Repository) GetSettings(ctx context.Context, activityID uuid.UUID) (Settings, error) {
	return (&txQuerier{queries: r.queries}).GetSettings(ctx, activityID)
}

// LockSettings implements Store.
func (r *Repository) LockSettings(ctx context.Context, activityID uuid.UUID) (Settings, error) {
	return (&txQuerier{queries: r.queries}).LockSettings(ctx, activityID)
}

// ListOptions implements Store.
func (r *Repository) ListOptions(ctx context.Context, activityID uuid.UUID) ([]Option, error) {
	return (&txQuerier{queries: r.queries}).ListOptions(ctx, activityID)
}

// LockOptions implements Store.
func (r *Repository) LockOptions(ctx context.Context, activityID uuid.UUID) ([]Option, error) {
	return (&txQuerier{queries: r.queries}).LockOptions(ctx, activityID)
}

// ListResponses implements Store.
func (r *Repository) ListResponses(ctx context.Context, activityID uuid.UUID) ([]Response, error) {
	return (&txQuerier{queries: r.queries}).ListResponses(ctx, activityID)
}

// ListUserOptionIDs implements Store.
func (r *Repository) ListUserOptionIDs(ctx context.Context, activityID, userID uuid.UUID) ([]uuid.UUID, error) {
	return (&txQuerier{queries: r.queries}).ListUserOptionIDs(ctx, activityID, userID)
}

// CountResponsesByOptionExcludingUser implements Store.
func (r *Repository) CountResponsesByOptionExcludingUser(ctx context.Context, activityID, userID uuid.UUID) (map[uuid.UUID]int64, error) {
	return (&txQuerier{queries: r.queries}).CountResponsesByOptionExcludingUser(ctx, activityID, userID)
}

// DeleteUserResponses implements Store.
func (r *Repository) DeleteUserResponses(ctx context.Context, activityID, userID uuid.UUID) error {
	return (&txQuerier{queries: r.queries}).DeleteUserResponses(ctx, activityID, userID)
}

// CreateResponse implements Store.
func (r *Repository) CreateResponse(ctx context.Context, response Response) (Response, error) {
	return (&txQuerier{queries: r.queries}).CreateResponse(ctx, response)
}

func (q *txQuerier) GetSettings(ctx context.Context, activityID uuid.UUID) (Settings, error) {
	row, err := q.queries.GetActivityChoice(ctx, activityID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Settings{}, apperr.ErrNotFound
	}
	if err != nil {
		return Settings{}, fmt.Errorf("choice.GetSettings: %w", err)
	}
	return toSettings(row), nil
}

func (q *txQuerier) LockSettings(ctx context.Context, activityID uuid.UUID) (Settings, error) {
	row, err := q.queries.LockActivityChoice(ctx, activityID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Settings{}, apperr.ErrNotFound
	}
	if err != nil {
		return Settings{}, fmt.Errorf("choice.LockSettings: %w", err)
	}
	return toSettings(row), nil
}

func (q *txQuerier) ListOptions(ctx context.Context, activityID uuid.UUID) ([]Option, error) {
	rows, err := q.queries.ListChoiceOptions(ctx, activityID)
	if err != nil {
		return nil, fmt.Errorf("choice.ListOptions: %w", err)
	}
	out := make([]Option, len(rows))
	for i, row := range rows {
		out[i] = toOption(row)
	}
	return out, nil
}

func (q *txQuerier) LockOptions(ctx context.Context, activityID uuid.UUID) ([]Option, error) {
	rows, err := q.queries.LockChoiceOptions(ctx, activityID)
	if err != nil {
		return nil, fmt.Errorf("choice.LockOptions: %w", err)
	}
	out := make([]Option, len(rows))
	for i, row := range rows {
		out[i] = toOption(row)
	}
	return out, nil
}

func (q *txQuerier) ListResponses(ctx context.Context, activityID uuid.UUID) ([]Response, error) {
	rows, err := q.queries.ListChoiceResponses(ctx, activityID)
	if err != nil {
		return nil, fmt.Errorf("choice.ListResponses: %w", err)
	}
	out := make([]Response, len(rows))
	for i, row := range rows {
		out[i] = Response{
			ID:         row.ID,
			ActivityID: row.ActivityID,
			OptionID:   row.OptionID,
			UserID:     row.UserID,
			CreatedAt:  row.CreatedAt.UTC(),
		}
	}
	return out, nil
}

func (q *txQuerier) ListUserOptionIDs(ctx context.Context, activityID, userID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := q.queries.ListUserChoiceOptionIDs(ctx, sqlcdb.ListUserChoiceOptionIDsParams{
		ActivityID: activityID, UserID: userID,
	})
	if err != nil {
		return nil, fmt.Errorf("choice.ListUserOptionIDs: %w", err)
	}
	return ids, nil
}

func (q *txQuerier) CountResponsesByOptionExcludingUser(ctx context.Context, activityID, userID uuid.UUID) (map[uuid.UUID]int64, error) {
	rows, err := q.queries.CountChoiceResponsesByOptionExcludingUser(ctx, sqlcdb.CountChoiceResponsesByOptionExcludingUserParams{
		ActivityID: activityID, UserID: userID,
	})
	if err != nil {
		return nil, fmt.Errorf("choice.CountResponsesByOptionExcludingUser: %w", err)
	}
	counts := make(map[uuid.UUID]int64, len(rows))
	for _, row := range rows {
		counts[row.OptionID] = row.ResponseCount
	}
	return counts, nil
}

func (q *txQuerier) DeleteUserResponses(ctx context.Context, activityID, userID uuid.UUID) error {
	if err := q.queries.DeleteUserChoiceResponses(ctx, sqlcdb.DeleteUserChoiceResponsesParams{
		ActivityID: activityID, UserID: userID,
	}); err != nil {
		return fmt.Errorf("choice.DeleteUserResponses: %w", err)
	}
	return nil
}

func (q *txQuerier) CreateResponse(ctx context.Context, response Response) (Response, error) {
	row, err := q.queries.CreateChoiceResponse(ctx, sqlcdb.CreateChoiceResponseParams{
		ID:         response.ID,
		ActivityID: response.ActivityID,
		OptionID:   response.OptionID,
		UserID:     response.UserID,
	})
	if err != nil {
		return Response{}, fmt.Errorf("choice.CreateResponse: %w", err)
	}
	return Response{
		ID:         row.ID,
		ActivityID: row.ActivityID,
		OptionID:   row.OptionID,
		UserID:     row.UserID,
		CreatedAt:  row.CreatedAt.UTC(),
	}, nil
}

func toSettings(row sqlcdb.ActivityChoice) Settings {
	return Settings{
		ActivityID:    row.ActivityID,
		AllowUpdate:   row.AllowUpdate,
		AllowMultiple: row.AllowMultiple,
		ShowResults:   row.ShowResults,
		ShowNames:     row.ShowNames,
		OpenAt:        cloneUTC(row.OpenAt),
		CloseAt:       cloneUTC(row.CloseAt),
		CreatedAt:     row.CreatedAt.UTC(),
		UpdatedAt:     row.UpdatedAt.UTC(),
	}
}

func toOption(row sqlcdb.ChoiceOption) Option {
	return Option{
		ID:         row.ID,
		ActivityID: row.ActivityID,
		Label:      row.Label,
		MaxAnswers: cloneInt32(row.MaxAnswers),
		Position:   row.Position,
		CreatedAt:  row.CreatedAt.UTC(),
	}
}

func cloneUTC(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

func cloneInt32(v *int32) *int32 {
	if v == nil {
		return nil
	}
	val := *v
	return &val
}
