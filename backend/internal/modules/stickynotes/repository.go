package stickynotes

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

type reader struct {
	queries *sqlcdb.Queries
}

// Repository stores sticky notes boards, columns, notes, and votes in PostgreSQL.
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

func notFound(op string, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.ErrNotFound
	}
	return fmt.Errorf("stickynotes.%s: %w", op, err)
}

func (r reader) GetSettings(ctx context.Context, activityID uuid.UUID) (Settings, error) {
	row, err := r.queries.GetStickyNotesSettings(ctx, activityID)
	if err != nil {
		return Settings{}, notFound("GetSettings", err)
	}
	return toSettings(row), nil
}

func (r reader) ListColumns(ctx context.Context, activityID uuid.UUID) ([]Column, error) {
	rows, err := r.queries.ListStickyNoteColumns(ctx, activityID)
	if err != nil {
		return nil, fmt.Errorf("stickynotes.ListColumns: %w", err)
	}
	cols := make([]Column, len(rows))
	for i, row := range rows {
		cols[i] = toColumn(row)
	}
	return cols, nil
}

func (r reader) GetColumn(ctx context.Context, activityID, columnID uuid.UUID) (Column, error) {
	row, err := r.queries.GetStickyNoteColumn(ctx, sqlcdb.GetStickyNoteColumnParams{
		ID: columnID, ActivityID: activityID,
	})
	if err != nil {
		return Column{}, notFound("GetColumn", err)
	}
	return toColumn(row), nil
}

func (r reader) CountColumns(ctx context.Context, activityID uuid.UUID) (int, error) {
	count, err := r.queries.CountStickyNoteColumns(ctx, activityID)
	if err != nil {
		return 0, fmt.Errorf("stickynotes.CountColumns: %w", err)
	}
	return int(count), nil
}

func (r reader) ListNotes(ctx context.Context, activityID, viewerID uuid.UUID) ([]Note, error) {
	rows, err := r.queries.ListStickyNotesWithVotes(ctx, sqlcdb.ListStickyNotesWithVotesParams{
		ActivityID: activityID, ViewerID: viewerID,
	})
	if err != nil {
		return nil, fmt.Errorf("stickynotes.ListNotes: %w", err)
	}
	notes := make([]Note, len(rows))
	for i, row := range rows {
		notes[i] = Note{
			ID:         row.ID,
			ActivityID: row.ActivityID,
			ColumnID:   row.ColumnID,
			AuthorID:   row.AuthorID,
			Body:       row.Body,
			Position:   row.Position,
			VoteCount:  int(row.VoteCount),
			MyVoted:    row.MyVoted,
			CreatedAt:  row.CreatedAt.UTC(),
			UpdatedAt:  row.UpdatedAt.UTC(),
		}
	}
	return notes, nil
}

func (r reader) GetNote(ctx context.Context, activityID, noteID uuid.UUID) (Note, error) {
	row, err := r.queries.GetStickyNote(ctx, sqlcdb.GetStickyNoteParams{
		ID: noteID, ActivityID: activityID,
	})
	if err != nil {
		return Note{}, notFound("GetNote", err)
	}
	return toNote(row), nil
}

func (r reader) CountUserNotes(ctx context.Context, activityID, userID uuid.UUID) (int, error) {
	count, err := r.queries.CountUserStickyNotes(ctx, sqlcdb.CountUserStickyNotesParams{
		ActivityID: activityID, AuthorID: userID,
	})
	if err != nil {
		return 0, fmt.Errorf("stickynotes.CountUserNotes: %w", err)
	}
	return int(count), nil
}

func (r reader) GetVoteStats(ctx context.Context, noteID, viewerID uuid.UUID) (voteCount int, myVoted bool, err error) {
	row, err := r.queries.GetStickyNoteVoteStats(ctx, sqlcdb.GetStickyNoteVoteStatsParams{
		NoteID: noteID, ViewerID: viewerID,
	})
	if err != nil {
		return 0, false, fmt.Errorf("stickynotes.GetVoteStats: %w", err)
	}
	return int(row.VoteCount), row.MyVoted, nil
}

func (t *transaction) CreateActivity(ctx context.Context, activity Activity) (Activity, error) {
	return t.activities.CreateActivity(ctx, t.tx, activity)
}

func (t *transaction) UpdateActivity(ctx context.Context, id uuid.UUID, changes ActivityChanges) (Activity, error) {
	return t.activities.UpdateActivity(ctx, t.tx, id, changes)
}

func (t *transaction) CreateSettings(ctx context.Context, settings Settings) (Settings, error) {
	row, err := t.queries.CreateStickyNotesSettings(ctx, sqlcdb.CreateStickyNotesSettingsParams{
		ActivityID:       settings.ActivityID,
		AllowVotes:       settings.AllowVotes,
		AnonymousAuthors: settings.AnonymousAuthors,
		MaxNotesPerUser:  toInt32Ptr(settings.MaxNotesPerUser),
		Locked:           settings.Locked,
	})
	if err != nil {
		return Settings{}, fmt.Errorf("stickynotes.CreateSettings: %w", err)
	}
	return toSettings(row), nil
}

func (t *transaction) LockSettings(ctx context.Context, activityID uuid.UUID) (Settings, error) {
	row, err := t.queries.LockStickyNotesSettings(ctx, activityID)
	if err != nil {
		return Settings{}, notFound("LockSettings", err)
	}
	return toSettings(row), nil
}

func (t *transaction) ShareSettings(ctx context.Context, activityID uuid.UUID) (Settings, error) {
	row, err := t.queries.ShareStickyNotesSettings(ctx, activityID)
	if err != nil {
		return Settings{}, notFound("ShareSettings", err)
	}
	return toSettings(row), nil
}

func (t *transaction) UpdateSettings(ctx context.Context, settings Settings) (Settings, error) {
	row, err := t.queries.UpdateStickyNotesSettings(ctx, sqlcdb.UpdateStickyNotesSettingsParams{
		ActivityID:       settings.ActivityID,
		AllowVotes:       settings.AllowVotes,
		AnonymousAuthors: settings.AnonymousAuthors,
		MaxNotesPerUser:  toInt32Ptr(settings.MaxNotesPerUser),
		Locked:           settings.Locked,
	})
	if err != nil {
		return Settings{}, notFound("UpdateSettings", err)
	}
	return toSettings(row), nil
}

func (t *transaction) CreateColumn(ctx context.Context, col Column) (Column, error) {
	row, err := t.queries.CreateStickyNoteColumn(ctx, sqlcdb.CreateStickyNoteColumnParams{
		ID:         col.ID,
		ActivityID: col.ActivityID,
		Title:      col.Title,
		Tone:       col.Tone,
	})
	if err != nil {
		return Column{}, fmt.Errorf("stickynotes.CreateColumn: %w", err)
	}
	return toColumn(row), nil
}

func (t *transaction) UpdateColumn(ctx context.Context, col Column) (Column, error) {
	row, err := t.queries.UpdateStickyNoteColumn(ctx, sqlcdb.UpdateStickyNoteColumnParams{
		ID:         col.ID,
		ActivityID: col.ActivityID,
		Title:      col.Title,
		Tone:       col.Tone,
	})
	if err != nil {
		return Column{}, notFound("UpdateColumn", err)
	}
	return toColumn(row), nil
}

func (t *transaction) DeleteColumn(ctx context.Context, activityID, columnID uuid.UUID) error {
	pos, err := t.queries.DeleteStickyNoteColumn(ctx, sqlcdb.DeleteStickyNoteColumnParams{
		ID: columnID, ActivityID: activityID,
	})
	if err != nil {
		return notFound("DeleteColumn", err)
	}
	if err = t.queries.CloseStickyNoteColumnGap(ctx, sqlcdb.CloseStickyNoteColumnGapParams{
		ActivityID: activityID, Position: pos,
	}); err != nil {
		return fmt.Errorf("stickynotes.DeleteColumn: close gap: %w", err)
	}
	return nil
}

func (t *transaction) ReorderColumns(ctx context.Context, activityID uuid.UUID, columnIDs []uuid.UUID) error {
	if _, err := t.queries.ReorderStickyNoteColumns(ctx, sqlcdb.ReorderStickyNoteColumnsParams{
		ActivityID: activityID, ColumnIds: columnIDs,
	}); err != nil {
		return fmt.Errorf("stickynotes.ReorderColumns: %w", err)
	}
	return nil
}

func (t *transaction) LockNote(ctx context.Context, activityID, noteID uuid.UUID) (Note, error) {
	row, err := t.queries.LockStickyNote(ctx, sqlcdb.LockStickyNoteParams{
		ID: noteID, ActivityID: activityID,
	})
	if err != nil {
		return Note{}, notFound("LockNote", err)
	}
	return toNote(row), nil
}

func (t *transaction) CreateNote(ctx context.Context, note Note) (Note, error) {
	row, err := t.queries.CreateStickyNote(ctx, sqlcdb.CreateStickyNoteParams{
		ID:         note.ID,
		ActivityID: note.ActivityID,
		ColumnID:   note.ColumnID,
		AuthorID:   note.AuthorID,
		Body:       note.Body,
	})
	if err != nil {
		return Note{}, fmt.Errorf("stickynotes.CreateNote: %w", err)
	}
	return toNote(row), nil
}

func (t *transaction) UpdateNoteBody(ctx context.Context, activityID, noteID uuid.UUID, body string) (Note, error) {
	row, err := t.queries.UpdateStickyNoteBody(ctx, sqlcdb.UpdateStickyNoteBodyParams{
		ID: noteID, ActivityID: activityID, Body: body,
	})
	if err != nil {
		return Note{}, notFound("UpdateNoteBody", err)
	}
	return toNote(row), nil
}

func (t *transaction) MoveNote(ctx context.Context, activityID, noteID, targetColumnID uuid.UUID, body string, oldColumnID uuid.UUID, oldPosition int32) (Note, error) {
	row, err := t.queries.MoveStickyNote(ctx, sqlcdb.MoveStickyNoteParams{
		ID: noteID, ActivityID: activityID, ColumnID: targetColumnID, Body: body,
	})
	if err != nil {
		return Note{}, notFound("MoveNote", err)
	}
	if err = t.queries.CloseStickyNoteGap(ctx, sqlcdb.CloseStickyNoteGapParams{
		ActivityID: activityID, ColumnID: oldColumnID, Position: oldPosition,
	}); err != nil {
		return Note{}, fmt.Errorf("stickynotes.MoveNote: close gap: %w", err)
	}
	return toNote(row), nil
}

func (t *transaction) DeleteNote(ctx context.Context, activityID, noteID uuid.UUID) error {
	deleted, err := t.queries.DeleteStickyNote(ctx, sqlcdb.DeleteStickyNoteParams{
		ID: noteID, ActivityID: activityID,
	})
	if err != nil {
		return notFound("DeleteNote", err)
	}
	if err = t.queries.CloseStickyNoteGap(ctx, sqlcdb.CloseStickyNoteGapParams{
		ActivityID: activityID, ColumnID: deleted.ColumnID, Position: deleted.Position,
	}); err != nil {
		return fmt.Errorf("stickynotes.DeleteNote: close gap: %w", err)
	}
	return nil
}

func (t *transaction) ToggleVote(ctx context.Context, noteID, userID uuid.UUID) (voted bool, voteCount int, err error) {
	removed, err := t.queries.DeleteStickyNoteVote(ctx, sqlcdb.DeleteStickyNoteVoteParams{
		NoteID: noteID, UserID: userID,
	})
	if err != nil {
		return false, 0, fmt.Errorf("stickynotes.ToggleVote: delete: %w", err)
	}
	if removed == 0 {
		if _, err = t.queries.AddStickyNoteVote(ctx, sqlcdb.AddStickyNoteVoteParams{
			NoteID: noteID, UserID: userID,
		}); err != nil {
			return false, 0, fmt.Errorf("stickynotes.ToggleVote: add: %w", err)
		}
		voted = true
	}
	count, err := t.queries.CountStickyNoteVotes(ctx, noteID)
	if err != nil {
		return false, 0, fmt.Errorf("stickynotes.ToggleVote: count: %w", err)
	}
	return voted, int(count), nil
}

func toInt32Ptr(v *int) *int32 {
	if v == nil {
		return nil
	}
	n := int32(*v) // #nosec G115 -- validated to 1..200
	return &n
}

func toSettings(row sqlcdb.StickyNotesSetting) Settings {
	settings := Settings{
		ActivityID:       row.ActivityID,
		AllowVotes:       row.AllowVotes,
		AnonymousAuthors: row.AnonymousAuthors,
		Locked:           row.Locked,
	}
	if row.MaxNotesPerUser != nil {
		n := int(*row.MaxNotesPerUser)
		settings.MaxNotesPerUser = &n
	}
	return settings
}

func toColumn(row sqlcdb.StickyNoteColumn) Column {
	return Column{
		ID:         row.ID,
		ActivityID: row.ActivityID,
		Title:      row.Title,
		Position:   row.Position,
		Tone:       row.Tone,
		CreatedAt:  row.CreatedAt.UTC(),
		UpdatedAt:  row.UpdatedAt.UTC(),
	}
}

func toNote(row sqlcdb.StickyNote) Note {
	return Note{
		ID:         row.ID,
		ActivityID: row.ActivityID,
		ColumnID:   row.ColumnID,
		AuthorID:   row.AuthorID,
		Body:       row.Body,
		Position:   row.Position,
		CreatedAt:  row.CreatedAt.UTC(),
		UpdatedAt:  row.UpdatedAt.UTC(),
	}
}
