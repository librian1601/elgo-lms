package glossary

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

// Repository stores glossaries and their entries in PostgreSQL.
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

// notFound turns a missing row into apperr.ErrNotFound.
func notFound(op string, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.ErrNotFound
	}
	return fmt.Errorf("glossary.%s: %w", op, err)
}

// GetSettings implements Querier.
func (r reader) GetSettings(ctx context.Context, activityID uuid.UUID) (Settings, error) {
	row, err := r.queries.GetGlossarySettings(ctx, activityID)
	if err != nil {
		return Settings{}, notFound("GetSettings", err)
	}
	return toSettings(row), nil
}

// CountEntries implements Querier.
func (r reader) CountEntries(ctx context.Context, activityID uuid.UUID, viewer *uuid.UUID) (Counts, error) {
	row, err := r.queries.CountGlossaryEntriesByStatus(ctx, sqlcdb.CountGlossaryEntriesByStatusParams{
		ActivityID: activityID, ViewerID: viewer,
	})
	if err != nil {
		return Counts{}, fmt.Errorf("glossary.CountEntries: %w", err)
	}
	return Counts{Approved: int(row.Approved), Pending: int(row.Pending)}, nil
}

// GetEntry implements Querier.
func (r reader) GetEntry(ctx context.Context, activityID, entryID uuid.UUID) (Entry, error) {
	row, err := r.queries.GetGlossaryEntry(ctx, sqlcdb.GetGlossaryEntryParams{ID: entryID, ActivityID: activityID})
	if err != nil {
		return Entry{}, notFound("GetEntry", err)
	}
	return toEntry(row), nil
}

// ListEntries implements Querier.
func (r reader) ListEntries(ctx context.Context, filter Filter) (entries []Entry, total int, err error) {
	count, err := r.queries.CountGlossaryEntries(ctx, sqlcdb.CountGlossaryEntriesParams{
		ActivityID: filter.ActivityID,
		ViewerID:   filter.Viewer,
		Status:     filter.Status,
		Pattern:    filter.Pattern,
		Letter:     filter.Letter,
	})
	if err != nil {
		return nil, 0, fmt.Errorf("glossary.ListEntries: %w", err)
	}
	rows, err := r.queries.ListGlossaryEntries(ctx, sqlcdb.ListGlossaryEntriesParams{
		ActivityID: filter.ActivityID,
		ViewerID:   filter.Viewer,
		Status:     filter.Status,
		Pattern:    filter.Pattern,
		Letter:     filter.Letter,
		PageLimit:  int32(filter.Page.Limit),  // #nosec G115 -- normalize caps it at MaxPageSize
		PageOffset: int32(filter.Page.Offset), // #nosec G115 -- normalize caps it at 1<<30
	})
	if err != nil {
		return nil, 0, fmt.Errorf("glossary.ListEntries: %w", err)
	}
	entries = make([]Entry, len(rows))
	for i, row := range rows {
		entries[i] = toEntry(row)
	}
	return entries, int(count), nil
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
	row, err := t.queries.CreateGlossarySettings(ctx, sqlcdb.CreateGlossarySettingsParams{
		ActivityID:             settings.ActivityID,
		RequireApproval:        settings.RequireApproval,
		AllowStudentEntries:    settings.AllowStudentEntries,
		AllowDuplicateConcepts: settings.AllowDuplicateConcepts,
	})
	if err != nil {
		return Settings{}, fmt.Errorf("glossary.CreateSettings: %w", err)
	}
	return toSettings(row), nil
}

// LockSettings implements Tx.
func (t *transaction) LockSettings(ctx context.Context, activityID uuid.UUID) (Settings, error) {
	row, err := t.queries.LockGlossarySettings(ctx, activityID)
	if err != nil {
		return Settings{}, notFound("LockSettings", err)
	}
	return toSettings(row), nil
}

// UpdateSettings implements Tx.
func (t *transaction) UpdateSettings(ctx context.Context, settings Settings) (Settings, error) {
	row, err := t.queries.UpdateGlossarySettings(ctx, sqlcdb.UpdateGlossarySettingsParams{
		ActivityID:             settings.ActivityID,
		RequireApproval:        settings.RequireApproval,
		AllowStudentEntries:    settings.AllowStudentEntries,
		AllowDuplicateConcepts: settings.AllowDuplicateConcepts,
	})
	if err != nil {
		return Settings{}, notFound("UpdateSettings", err)
	}
	return toSettings(row), nil
}

// ConceptTaken implements Tx.
func (t *transaction) ConceptTaken(ctx context.Context, activityID uuid.UUID, concept string, except uuid.UUID) (bool, error) {
	taken, err := t.queries.GlossaryConceptTaken(ctx, sqlcdb.GlossaryConceptTakenParams{
		ActivityID: activityID, Concept: concept, ExceptID: except,
	})
	if err != nil {
		return false, fmt.Errorf("glossary.ConceptTaken: %w", err)
	}
	return taken, nil
}

// CreateEntry implements Tx.
func (t *transaction) CreateEntry(ctx context.Context, entry Entry) (Entry, error) {
	row, err := t.queries.CreateGlossaryEntry(ctx, sqlcdb.CreateGlossaryEntryParams{
		ID:             entry.ID,
		ActivityID:     entry.ActivityID,
		AuthorID:       entry.AuthorID,
		Concept:        entry.Concept,
		DefinitionHtml: entry.DefinitionHTML,
		DefinitionText: entry.DefinitionText,
		Aliases:        entry.Aliases,
		Status:         entry.Status,
		ApprovedBy:     entry.ApprovedBy,
		ApprovedAt:     entry.ApprovedAt,
	})
	if err != nil {
		return Entry{}, fmt.Errorf("glossary.CreateEntry: %w", err)
	}
	return toEntry(row), nil
}

// UpdateEntry implements Tx.
func (t *transaction) UpdateEntry(ctx context.Context, entry Entry) (Entry, error) {
	row, err := t.queries.UpdateGlossaryEntry(ctx, sqlcdb.UpdateGlossaryEntryParams{
		ID:             entry.ID,
		ActivityID:     entry.ActivityID,
		Concept:        entry.Concept,
		DefinitionHtml: entry.DefinitionHTML,
		DefinitionText: entry.DefinitionText,
		Aliases:        entry.Aliases,
		Status:         entry.Status,
		ApprovedBy:     entry.ApprovedBy,
		ApprovedAt:     entry.ApprovedAt,
	})
	if err != nil {
		return Entry{}, notFound("UpdateEntry", err)
	}
	return toEntry(row), nil
}

// DeleteEntry implements Tx.
func (t *transaction) DeleteEntry(ctx context.Context, activityID, entryID uuid.UUID) error {
	deleted, err := t.queries.DeleteGlossaryEntry(ctx, sqlcdb.DeleteGlossaryEntryParams{ID: entryID, ActivityID: activityID})
	if err != nil {
		return fmt.Errorf("glossary.DeleteEntry: %w", err)
	}
	if deleted == 0 {
		return apperr.ErrNotFound
	}
	return nil
}

func toSettings(row sqlcdb.GlossarySetting) Settings {
	return Settings{
		ActivityID:             row.ActivityID,
		RequireApproval:        row.RequireApproval,
		AllowStudentEntries:    row.AllowStudentEntries,
		AllowDuplicateConcepts: row.AllowDuplicateConcepts,
	}
}

func toEntry(row sqlcdb.GlossaryEntry) Entry {
	entry := Entry{
		ID:         row.ID,
		ActivityID: row.ActivityID,
		AuthorID:   row.AuthorID,
		Content: Content{
			Concept:        row.Concept,
			DefinitionHTML: row.DefinitionHtml,
			DefinitionText: row.DefinitionText,
			Aliases:        row.Aliases,
		},
		Status:     row.Status,
		ApprovedBy: row.ApprovedBy,
		CreatedAt:  row.CreatedAt.UTC(),
		UpdatedAt:  row.UpdatedAt.UTC(),
	}
	if row.ApprovedAt != nil {
		approvedAt := row.ApprovedAt.UTC()
		entry.ApprovedAt = &approvedAt
	}
	return entry
}
