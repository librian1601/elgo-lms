package gradebook

import (
	"context"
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

// Repository persists the gradebook tables. It translates driver errors into
// apperr sentinels.
type Repository struct {
	queries
	pool *pgxpool.Pool
}

var _ Store = (*Repository)(nil)

// NewRepository creates a Repository on pool.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{queries: queries{q: sqlcdb.New(pool)}, pool: pool}
}

// InTx runs fn in one transaction. A nil result means it was committed.
func (r *Repository) InTx(ctx context.Context, fn func(Querier) error) error {
	return db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		return fn(queries{q: sqlcdb.New(tx)})
	})
}

// queries implements Querier on either the pool or a transaction.
type queries struct {
	q *sqlcdb.Queries
}

func translate(operation string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("gradebook.%s: %w", operation, apperr.ErrNotFound)
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case uniqueViolation, deadlockDetected:
			return fmt.Errorf("gradebook.%s: %w: %w", operation, apperr.ErrConflict, err)
		case foreignKeyViolation:
			// The course, category, item or user was removed meanwhile.
			return fmt.Errorf("gradebook.%s: %w: %w", operation, apperr.ErrNotFound, err)
		}
	}
	return fmt.Errorf("gradebook.%s: %w", operation, err)
}

// affected turns "no row was changed" into apperr.ErrNotFound.
func affected(operation string, rows int64, err error) error {
	if err != nil {
		return translate(operation, err)
	}
	if rows == 0 {
		return fmt.Errorf("gradebook.%s: %w", operation, apperr.ErrNotFound)
	}
	return nil
}

// ---- categories ----

func (s queries) ListCategories(ctx context.Context, courseID uuid.UUID) ([]Category, error) {
	rows, err := s.q.ListGradeCategories(ctx, courseID)
	if err != nil {
		return nil, translate("ListCategories", err)
	}
	categories := make([]Category, len(rows))
	for i, row := range rows {
		categories[i] = Category(row)
	}
	return categories, nil
}

func (s queries) GetCategory(ctx context.Context, id uuid.UUID) (Category, error) {
	row, err := s.q.GetGradeCategory(ctx, id)
	return Category(row), translate("GetCategory", err)
}

func (s queries) CreateCategory(ctx context.Context, category Category) (Category, error) {
	row, err := s.q.CreateGradeCategory(ctx, sqlcdb.CreateGradeCategoryParams{
		ID: category.ID, CourseID: category.CourseID, Name: category.Name,
		Weight: category.Weight, SortOrder: category.SortOrder,
	})
	return Category(row), translate("CreateCategory", err)
}

func (s queries) UpdateCategory(ctx context.Context, category Category) (Category, error) {
	row, err := s.q.UpdateGradeCategory(ctx, sqlcdb.UpdateGradeCategoryParams{
		ID: category.ID, Name: category.Name, Weight: category.Weight, SortOrder: category.SortOrder,
	})
	return Category(row), translate("UpdateCategory", err)
}

func (s queries) DeleteCategory(ctx context.Context, id uuid.UUID) error {
	rows, err := s.q.DeleteGradeCategory(ctx, id)
	return affected("DeleteCategory", rows, err)
}

// ---- items ----

func (s queries) ListItems(ctx context.Context, courseID uuid.UUID) ([]Item, error) {
	rows, err := s.q.ListGradeItems(ctx, courseID)
	if err != nil {
		return nil, translate("ListItems", err)
	}
	items := make([]Item, len(rows))
	for i, row := range rows {
		items[i] = Item(row)
	}
	return items, nil
}

func (s queries) GetItem(ctx context.Context, id uuid.UUID) (Item, error) {
	row, err := s.q.GetGradeItem(ctx, id)
	return Item(row), translate("GetItem", err)
}

func (s queries) LockItemForShare(ctx context.Context, id uuid.UUID) (Item, error) {
	row, err := s.q.LockGradeItemForShare(ctx, id)
	return Item(row), translate("LockItemForShare", err)
}

func (s queries) LockItemForUpdate(ctx context.Context, id uuid.UUID) (Item, error) {
	row, err := s.q.LockGradeItemForUpdate(ctx, id)
	return Item(row), translate("LockItemForUpdate", err)
}

func (s queries) FindSourceItem(ctx context.Context, sourceType string, sourceID uuid.UUID) (Item, error) {
	row, err := s.q.FindSourceGradeItem(ctx, sqlcdb.FindSourceGradeItemParams{
		SourceType: sourceType, SourceID: &sourceID,
	})
	return Item(row), translate("FindSourceItem", err)
}

func (s queries) CreateSourceItem(ctx context.Context, item Item) (Item, bool, error) {
	row, err := s.q.CreateSourceGradeItem(ctx, sqlcdb.CreateSourceGradeItemParams{
		ID: item.ID, CourseID: item.CourseID, SourceType: item.SourceType, SourceID: item.SourceID,
		Title: item.Title, MaxScore: item.MaxScore,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		// Another event created it first.
		return Item{}, false, nil
	}
	if err != nil {
		return Item{}, false, translate("CreateSourceItem", err)
	}
	return Item(row), true, nil
}

func (s queries) CreateManualItem(ctx context.Context, item Item, position *int32) (Item, error) {
	row, err := s.q.CreateManualGradeItem(ctx, sqlcdb.CreateManualGradeItemParams{
		ID: item.ID, CourseID: item.CourseID, CategoryID: item.CategoryID, Title: item.Title,
		MaxScore: item.MaxScore, Weight: item.Weight, IsHidden: item.IsHidden, Position: position,
	})
	return Item(row), translate("CreateManualItem", err)
}

func (s queries) UpdateItem(ctx context.Context, item Item) (Item, error) {
	row, err := s.q.UpdateGradeItem(ctx, sqlcdb.UpdateGradeItemParams{
		ID: item.ID, CategoryID: item.CategoryID, Title: item.Title, MaxScore: item.MaxScore,
		Weight: item.Weight, IsHidden: item.IsHidden, Position: item.Position,
	})
	return Item(row), translate("UpdateItem", err)
}

func (s queries) RenameSourceItem(ctx context.Context, id uuid.UUID, title string) error {
	return translate("RenameSourceItem",
		s.q.RenameSourceGradeItem(ctx, sqlcdb.RenameSourceGradeItemParams{ID: id, Title: title}))
}

func (s queries) DeleteItem(ctx context.Context, id uuid.UUID) error {
	rows, err := s.q.DeleteGradeItem(ctx, id)
	return affected("DeleteItem", rows, err)
}

func (s queries) DeleteSourceItems(ctx context.Context, sourceType string, sourceID uuid.UUID) (int64, error) {
	rows, err := s.q.DeleteSourceGradeItems(ctx, sqlcdb.DeleteSourceGradeItemsParams{
		SourceType: sourceType, SourceID: &sourceID,
	})
	return rows, translate("DeleteSourceItems", err)
}

func (s queries) RescaleEntries(ctx context.Context, itemID uuid.UUID, oldMax, newMax float64) error {
	return translate("RescaleEntries", s.q.RescaleGradeEntries(ctx, sqlcdb.RescaleGradeEntriesParams{
		GradeItemID: itemID, OldMaxScore: oldMax, NewMaxScore: newMax,
	}))
}

func (s queries) RefreshRawScores(ctx context.Context, itemID uuid.UUID, itemMaxScore float64) error {
	return translate("RefreshRawScores", s.q.RefreshItemRawScores(ctx, sqlcdb.RefreshItemRawScoresParams{
		GradeItemID: itemID, ItemMaxScore: itemMaxScore,
	}))
}

// ---- entries ----

func (s queries) LockEntrySlot(ctx context.Context, itemID, userID uuid.UUID) error {
	return translate("LockEntrySlot", s.q.LockGradeEntrySlot(ctx,
		"gradebook.entry:"+itemID.String()+":"+userID.String()))
}

func (s queries) LatestUserSourceTime(ctx context.Context, itemID, userID uuid.UUID) (time.Time, bool, error) {
	gradedAt, err := s.q.GetLatestGradeEntrySourceTime(ctx, sqlcdb.GetLatestGradeEntrySourceTimeParams{
		GradeItemID: itemID, UserID: userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return time.Time{}, false, nil
	}
	if err != nil {
		return time.Time{}, false, translate("LatestUserSourceTime", err)
	}
	return gradedAt, true, nil
}

func (s queries) DeleteUserSources(ctx context.Context, itemID, userID uuid.UUID) error {
	return translate("DeleteUserSources", s.q.DeleteUserGradeEntrySources(ctx, sqlcdb.DeleteUserGradeEntrySourcesParams{
		GradeItemID: itemID, UserID: userID,
	}))
}

func (s queries) ClearUserRawScore(ctx context.Context, itemID, userID uuid.UUID) error {
	if err := s.q.ClearGradeEntryRawScore(ctx, sqlcdb.ClearGradeEntryRawScoreParams{
		GradeItemID: itemID, UserID: userID,
	}); err != nil {
		return translate("ClearUserRawScore", err)
	}
	return translate("ClearUserRawScore", s.q.DeleteEmptyGradeEntry(ctx, sqlcdb.DeleteEmptyGradeEntryParams{
		GradeItemID: itemID, UserID: userID,
	}))
}

func (s queries) RecordSource(ctx context.Context, record SourceRecord) (bool, error) {
	_, err := s.q.UpsertGradeEntrySource(ctx, sqlcdb.UpsertGradeEntrySourceParams{
		ID: record.ID, GradeItemID: record.ItemID, UserID: record.UserID,
		SourceRecordID: record.RecordID, Score: record.Score, MaxScore: record.MaxScore,
		GradedAt: record.GradedAt,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		// The stored grade of the record is newer.
		return false, nil
	}
	if err != nil {
		return false, translate("RecordSource", err)
	}
	return true, nil
}

func (s queries) RefreshRawScore(ctx context.Context, entryID, itemID, userID uuid.UUID, itemMaxScore float64) (Entry, error) {
	row, err := s.q.RefreshGradeEntryRawScore(ctx, sqlcdb.RefreshGradeEntryRawScoreParams{
		ID: entryID, GradeItemID: itemID, UserID: userID, ItemMaxScore: itemMaxScore,
	})
	return Entry(row), translate("RefreshRawScore", err)
}

func (s queries) GetEntry(ctx context.Context, itemID, userID uuid.UUID) (Entry, error) {
	row, err := s.q.GetGradeEntry(ctx, sqlcdb.GetGradeEntryParams{GradeItemID: itemID, UserID: userID})
	return Entry(row), translate("GetEntry", err)
}

func (s queries) SetOverride(ctx context.Context, entry Entry) (Entry, error) {
	row, err := s.q.SetGradeEntryOverride(ctx, sqlcdb.SetGradeEntryOverrideParams{
		ID: entry.ID, GradeItemID: entry.GradeItemID, UserID: entry.UserID,
		OverrideScore: entry.OverrideScore, Feedback: entry.Feedback,
		OverriddenBy: entry.OverriddenBy, OverriddenAt: entry.OverriddenAt,
	})
	return Entry(row), translate("SetOverride", err)
}

func (s queries) ListCourseEntries(ctx context.Context, courseID uuid.UUID) ([]Entry, error) {
	rows, err := s.q.ListCourseGradeEntries(ctx, courseID)
	if err != nil {
		return nil, translate("ListCourseEntries", err)
	}
	entries := make([]Entry, len(rows))
	for i, row := range rows {
		entries[i] = Entry(row)
	}
	return entries, nil
}

func (s queries) ListUserEntries(ctx context.Context, courseID, userID uuid.UUID) ([]Entry, error) {
	rows, err := s.q.ListUserGradeEntries(ctx, sqlcdb.ListUserGradeEntriesParams{CourseID: courseID, UserID: userID})
	if err != nil {
		return nil, translate("ListUserEntries", err)
	}
	entries := make([]Entry, len(rows))
	for i, row := range rows {
		entries[i] = Entry(row)
	}
	return entries, nil
}
