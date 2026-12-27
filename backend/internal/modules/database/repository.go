package database

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/db"
)

// ActivityWriter persists the parent activities row inside the database module's
// transaction via an adapter to modules/activity (zero cross-module SQL).
type ActivityWriter interface {
	CreateActivity(ctx context.Context, tx pgx.Tx, activity Activity) (Activity, error)
	UpdateActivity(ctx context.Context, tx pgx.Tx, id uuid.UUID, changes ActivityChanges) (Activity, error)
}

// Repository persists database settings, dynamic fields, entries, and values.
type Repository struct {
	pool       *pgxpool.Pool
	queries    *sqlcdb.Queries
	activities ActivityWriter
}

// NewRepository builds a Repository.
func NewRepository(pool *pgxpool.Pool, activities ActivityWriter) *Repository {
	return &Repository{
		pool:       pool,
		queries:    sqlcdb.New(pool),
		activities: activities,
	}
}

type txRepo struct {
	tx         pgx.Tx
	queries    *sqlcdb.Queries
	activities ActivityWriter
}

// InTx executes fn inside a single PostgreSQL transaction.
func (r *Repository) InTx(ctx context.Context, fn func(Tx) error) error {
	return db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		return fn(&txRepo{
			tx:         tx,
			queries:    r.queries.WithTx(tx),
			activities: r.activities,
		})
	})
}

func mapErr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.ErrNotFound
	}
	return err
}

func unmarshalOptions(raw []byte) []string {
	if len(raw) == 0 {
		return []string{}
	}
	var out []string
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return []string{}
	}
	return out
}

func marshalOptions(options []string) ([]byte, error) {
	if options == nil {
		options = []string{}
	}
	data, err := json.Marshal(options)
	if err != nil {
		return nil, fmt.Errorf("database.marshalOptions: %w", err)
	}
	return data, nil
}

func mapSettings(activityID uuid.UUID, reqApp, allowStud bool, maxEnt *int32, openAt, closeAt *time.Time, createdAt, updatedAt time.Time) Settings {
	return Settings{
		ActivityID:          activityID,
		RequireApproval:     reqApp,
		AllowStudentEntries: allowStud,
		MaxEntriesPerUser:   maxEnt,
		OpenAt:              openAt,
		CloseAt:             closeAt,
		CreatedAt:           createdAt,
		UpdatedAt:           updatedAt,
	}
}

func mapField(id, activityID uuid.UUID, pos int32, name, ft, desc string, req, show bool, opts []byte, locked bool, createdAt, updatedAt time.Time) Field {
	return Field{
		ID:          id,
		ActivityID:  activityID,
		Position:    pos,
		Name:        name,
		FieldType:   ft,
		Description: desc,
		Required:    req,
		ShowInList:  show,
		Options:     unmarshalOptions(opts),
		Locked:      locked,
		CreatedAt:   createdAt,
		UpdatedAt:   updatedAt,
	}
}

func mapEntry(id, activityID, authorID uuid.UUID, status string, approvedBy *uuid.UUID, approvedAt *time.Time, createdAt, updatedAt time.Time) Entry {
	return Entry{
		ID:         id,
		ActivityID: activityID,
		AuthorID:   authorID,
		Status:     status,
		ApprovedBy: approvedBy,
		ApprovedAt: approvedAt,
		CreatedAt:  createdAt,
		UpdatedAt:  updatedAt,
	}
}

func mapEntryValueRow(r sqlcdb.ListDatabaseEntryValuesByEntriesRow) EntryValue {
	val := EntryValue{
		ID:          r.ID,
		EntryID:     r.EntryID,
		FieldID:     r.FieldID,
		ValueText:   r.ValueText,
		ValueNumber: r.ValueNumber,
		ValueBool:   r.ValueBool,
		CreatedAt:   r.CreatedAt,
		UpdatedAt:   r.UpdatedAt,
	}
	if r.ValueDate.Valid {
		s := r.ValueDate.Time.UTC().Format("2006-01-02")
		val.ValueDate = &s
	}
	if len(r.ValueJson) > 0 {
		val.ValueOptions = unmarshalOptions(r.ValueJson)
	}
	if r.FileKey != nil && r.FileName != nil {
		var sz int64
		if r.FileSize != nil {
			sz = *r.FileSize
		}
		var mime string
		if r.FileMime != nil {
			mime = *r.FileMime
		}
		val.File = &FileValue{
			Key:      *r.FileKey,
			FileName: *r.FileName,
			FileSize: sz,
			MimeType: mime,
		}
	}
	return val
}

func mapUpsertValueRow(r sqlcdb.UpsertDatabaseEntryValueRow) EntryValue {
	return mapEntryValueRow(sqlcdb.ListDatabaseEntryValuesByEntriesRow(r))
}

func getSettingsWith(ctx context.Context, q *sqlcdb.Queries, activityID uuid.UUID) (Settings, error) {
	row, err := q.GetDatabaseSettings(ctx, activityID)
	if err != nil {
		return Settings{}, mapErr(err)
	}
	return mapSettings(row.ActivityID, row.RequireApproval, row.AllowStudentEntries, row.MaxEntriesPerUser, row.OpenAt, row.CloseAt, row.CreatedAt, row.UpdatedAt), nil
}

func listFieldsWith(ctx context.Context, q *sqlcdb.Queries, activityID uuid.UUID) ([]Field, error) {
	rows, err := q.ListDatabaseFields(ctx, activityID)
	if err != nil {
		return nil, err
	}
	out := make([]Field, len(rows))
	for i, row := range rows {
		out[i] = mapField(row.ID, row.ActivityID, row.Position, row.Name, row.FieldType, row.Description, row.Required, row.ShowInList, row.Options, row.Locked, row.CreatedAt, row.UpdatedAt)
	}
	return out, nil
}

func getFieldWith(ctx context.Context, q *sqlcdb.Queries, activityID, fieldID uuid.UUID) (Field, error) {
	row, err := q.GetDatabaseField(ctx, sqlcdb.GetDatabaseFieldParams{ActivityID: activityID, ID: fieldID})
	if err != nil {
		return Field{}, mapErr(err)
	}
	return mapField(row.ID, row.ActivityID, row.Position, row.Name, row.FieldType, row.Description, row.Required, row.ShowInList, row.Options, row.Locked, row.CreatedAt, row.UpdatedAt), nil
}

func countSummaryWith(ctx context.Context, q *sqlcdb.Queries, activityID uuid.UUID, includeAllPending bool, viewerID uuid.UUID) (Counts, error) {
	row, err := q.CountDatabaseEntriesSummary(ctx, sqlcdb.CountDatabaseEntriesSummaryParams{
		ActivityID:        activityID,
		IncludeAllPending: includeAllPending,
		ViewerID:          viewerID,
	})
	if err != nil {
		return Counts{}, err
	}
	return Counts{
		ApprovedCount:  int(row.ApprovedCount),
		PendingCount:   int(row.PendingCount),
		MyEntriesCount: int(row.MyEntriesCount),
	}, nil
}

func getEntryWith(ctx context.Context, q *sqlcdb.Queries, activityID, entryID uuid.UUID) (Entry, error) {
	row, err := q.GetDatabaseEntry(ctx, sqlcdb.GetDatabaseEntryParams{ActivityID: activityID, ID: entryID})
	if err != nil {
		return Entry{}, mapErr(err)
	}
	return mapEntry(row.ID, row.ActivityID, row.AuthorID, row.Status, row.ApprovedBy, row.ApprovedAt, row.CreatedAt, row.UpdatedAt), nil
}

func listValuesByEntriesWith(ctx context.Context, q *sqlcdb.Queries, entryIDs []uuid.UUID) (map[uuid.UUID][]EntryValue, error) {
	if len(entryIDs) == 0 {
		return map[uuid.UUID][]EntryValue{}, nil
	}
	rows, err := q.ListDatabaseEntryValuesByEntries(ctx, entryIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID][]EntryValue, len(entryIDs))
	for _, r := range rows {
		out[r.EntryID] = append(out[r.EntryID], mapEntryValueRow(r))
	}
	return out, nil
}

func listEntriesWith(ctx context.Context, q *sqlcdb.Queries, f ListFilter) ([]Entry, int, error) {
	total, err := q.CountFilteredDatabaseEntries(ctx, sqlcdb.CountFilteredDatabaseEntriesParams{
		ActivityID:        f.ActivityID,
		IncludeAllPending: f.IncludeAllPending,
		ViewerID:          f.ViewerID,
		StatusFilter:      f.StatusFilter,
		SearchPattern:     f.SearchPattern,
		FilterFieldID:     f.FilterFieldID,
		FilterValue:       f.FilterValue,
	})
	if err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return []Entry{}, 0, nil
	}
	rows, err := q.ListFilteredDatabaseEntries(ctx, sqlcdb.ListFilteredDatabaseEntriesParams{
		SortFieldID:       f.SortFieldID,
		ActivityID:        f.ActivityID,
		IncludeAllPending: f.IncludeAllPending,
		ViewerID:          f.ViewerID,
		StatusFilter:      f.StatusFilter,
		SearchPattern:     f.SearchPattern,
		FilterFieldID:     f.FilterFieldID,
		FilterValue:       f.FilterValue,
		SortMode:          f.SortMode,
		PageLimit:         f.Limit,
		PageOffset:        f.Offset,
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]Entry, len(rows))
	for i, r := range rows {
		out[i] = mapEntry(r.ID, r.ActivityID, r.AuthorID, r.Status, r.ApprovedBy, r.ApprovedAt, r.CreatedAt, r.UpdatedAt)
	}
	return out, int(total), nil
}

func getNeighborsWith(ctx context.Context, q *sqlcdb.Queries, activityID, entryID uuid.UUID, includeAllPending bool, viewerID uuid.UUID) (*uuid.UUID, *uuid.UUID, error) {
	row, err := q.GetDatabaseEntryNeighbors(ctx, sqlcdb.GetDatabaseEntryNeighborsParams{
		EntryID:           entryID,
		ActivityID:        activityID,
		IncludeAllPending: includeAllPending,
		ViewerID:          viewerID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	var prevPtr, nextPtr *uuid.UUID
	if row.PrevID != uuid.Nil {
		p := row.PrevID
		prevPtr = &p
	}
	if row.NextID != uuid.Nil {
		n := row.NextID
		nextPtr = &n
	}
	return prevPtr, nextPtr, nil
}

func listAllEntriesForExportWith(ctx context.Context, q *sqlcdb.Queries, activityID uuid.UUID) ([]Entry, error) {
	rows, err := q.ListAllDatabaseEntriesForExport(ctx, activityID)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, len(rows))
	for i, r := range rows {
		out[i] = mapEntry(r.ID, r.ActivityID, r.AuthorID, r.Status, r.ApprovedBy, r.ApprovedAt, r.CreatedAt, r.UpdatedAt)
	}
	return out, nil
}

// ---- Repository Querier methods ----

func (r *Repository) GetSettings(ctx context.Context, activityID uuid.UUID) (Settings, error) {
	return getSettingsWith(ctx, r.queries, activityID)
}

func (r *Repository) ListFields(ctx context.Context, activityID uuid.UUID) ([]Field, error) {
	return listFieldsWith(ctx, r.queries, activityID)
}

func (r *Repository) GetField(ctx context.Context, activityID, fieldID uuid.UUID) (Field, error) {
	return getFieldWith(ctx, r.queries, activityID, fieldID)
}

func (r *Repository) CountSummary(ctx context.Context, activityID uuid.UUID, includeAllPending bool, viewerID uuid.UUID) (Counts, error) {
	return countSummaryWith(ctx, r.queries, activityID, includeAllPending, viewerID)
}

func (r *Repository) GetEntry(ctx context.Context, activityID, entryID uuid.UUID) (Entry, error) {
	return getEntryWith(ctx, r.queries, activityID, entryID)
}

func (r *Repository) ListValuesByEntries(ctx context.Context, entryIDs []uuid.UUID) (map[uuid.UUID][]EntryValue, error) {
	return listValuesByEntriesWith(ctx, r.queries, entryIDs)
}

func (r *Repository) ListEntries(ctx context.Context, f ListFilter) ([]Entry, int, error) {
	return listEntriesWith(ctx, r.queries, f)
}

func (r *Repository) GetEntryNeighbors(ctx context.Context, activityID, entryID uuid.UUID, includeAllPending bool, viewerID uuid.UUID) (*uuid.UUID, *uuid.UUID, error) {
	return getNeighborsWith(ctx, r.queries, activityID, entryID, includeAllPending, viewerID)
}

func (r *Repository) ListAllEntriesForExport(ctx context.Context, activityID uuid.UUID) ([]Entry, error) {
	return listAllEntriesForExportWith(ctx, r.queries, activityID)
}

// ReferencedStorageKeys implements worker.KeyReporter for scheduled and manual
// orphan storage cleanup. Includes soft-deleted database activities so recycle
// bin restores keep files intact.
func (r *Repository) ReferencedStorageKeys(ctx context.Context) ([]string, error) {
	rows, err := r.queries.ListDatabaseStorageKeys(ctx)
	if err != nil {
		return nil, fmt.Errorf("database.ReferencedStorageKeys: %w", err)
	}
	keys := make([]string, 0, len(rows))
	for _, k := range rows {
		if k != nil && *k != "" {
			keys = append(keys, *k)
		}
	}
	return keys, nil
}

// ScopeFiles implements api.TrashDatabases so the recycle bin reports and
// deletes stored files when purging a database activity, section, course, or user.
func (r *Repository) ScopeFiles(ctx context.Context, tx pgx.Tx, activityIDs, authorIDs []uuid.UUID) ([]StoredFile, error) {
	if len(activityIDs) == 0 && len(authorIDs) == 0 {
		return nil, nil
	}
	rows, err := r.queries.WithTx(tx).ListScopeDatabaseFiles(ctx, sqlcdb.ListScopeDatabaseFilesParams{
		ActivityIds: activityIDs,
		AuthorIds:   authorIDs,
	})
	if err != nil {
		return nil, fmt.Errorf("database.ScopeFiles: %w", err)
	}
	files := make([]StoredFile, 0, len(rows))
	for _, row := range rows {
		if row.FileKey == nil || *row.FileKey == "" {
			continue
		}
		files = append(files, StoredFile{
			ActivityID: row.ActivityID,
			AuthorID:   row.AuthorID,
			Key:        *row.FileKey,
			Size:       row.FileSize,
		})
	}
	return files, nil
}

// ---- txRepo Querier & Tx methods ----

func (t *txRepo) GetSettings(ctx context.Context, activityID uuid.UUID) (Settings, error) {
	return getSettingsWith(ctx, t.queries, activityID)
}

func (t *txRepo) ListFields(ctx context.Context, activityID uuid.UUID) ([]Field, error) {
	return listFieldsWith(ctx, t.queries, activityID)
}

func (t *txRepo) GetField(ctx context.Context, activityID, fieldID uuid.UUID) (Field, error) {
	return getFieldWith(ctx, t.queries, activityID, fieldID)
}

func (t *txRepo) CountSummary(ctx context.Context, activityID uuid.UUID, includeAllPending bool, viewerID uuid.UUID) (Counts, error) {
	return countSummaryWith(ctx, t.queries, activityID, includeAllPending, viewerID)
}

func (t *txRepo) GetEntry(ctx context.Context, activityID, entryID uuid.UUID) (Entry, error) {
	return getEntryWith(ctx, t.queries, activityID, entryID)
}

func (t *txRepo) ListValuesByEntries(ctx context.Context, entryIDs []uuid.UUID) (map[uuid.UUID][]EntryValue, error) {
	return listValuesByEntriesWith(ctx, t.queries, entryIDs)
}

func (t *txRepo) ListEntries(ctx context.Context, f ListFilter) ([]Entry, int, error) {
	return listEntriesWith(ctx, t.queries, f)
}

func (t *txRepo) GetEntryNeighbors(ctx context.Context, activityID, entryID uuid.UUID, includeAllPending bool, viewerID uuid.UUID) (*uuid.UUID, *uuid.UUID, error) {
	return getNeighborsWith(ctx, t.queries, activityID, entryID, includeAllPending, viewerID)
}

func (t *txRepo) ListAllEntriesForExport(ctx context.Context, activityID uuid.UUID) ([]Entry, error) {
	return listAllEntriesForExportWith(ctx, t.queries, activityID)
}

func (t *txRepo) CreateActivity(ctx context.Context, a Activity) (Activity, error) {
	return t.activities.CreateActivity(ctx, t.tx, a)
}

func (t *txRepo) UpdateActivity(ctx context.Context, id uuid.UUID, changes ActivityChanges) (Activity, error) {
	return t.activities.UpdateActivity(ctx, t.tx, id, changes)
}

func (t *txRepo) CreateSettings(ctx context.Context, s Settings) (Settings, error) {
	row, err := t.queries.CreateDatabaseSettings(ctx, sqlcdb.CreateDatabaseSettingsParams{
		ActivityID:          s.ActivityID,
		RequireApproval:     s.RequireApproval,
		AllowStudentEntries: s.AllowStudentEntries,
		MaxEntriesPerUser:   s.MaxEntriesPerUser,
		OpenAt:              s.OpenAt,
		CloseAt:             s.CloseAt,
	})
	if err != nil {
		return Settings{}, err
	}
	return mapSettings(row.ActivityID, row.RequireApproval, row.AllowStudentEntries, row.MaxEntriesPerUser, row.OpenAt, row.CloseAt, row.CreatedAt, row.UpdatedAt), nil
}

func (t *txRepo) LockSettings(ctx context.Context, activityID uuid.UUID) (Settings, error) {
	row, err := t.queries.LockDatabaseSettings(ctx, activityID)
	if err != nil {
		return Settings{}, mapErr(err)
	}
	return mapSettings(row.ActivityID, row.RequireApproval, row.AllowStudentEntries, row.MaxEntriesPerUser, row.OpenAt, row.CloseAt, row.CreatedAt, row.UpdatedAt), nil
}

func (t *txRepo) UpdateSettings(ctx context.Context, s Settings) (Settings, error) {
	row, err := t.queries.UpdateDatabaseSettings(ctx, sqlcdb.UpdateDatabaseSettingsParams{
		ActivityID:          s.ActivityID,
		RequireApproval:     s.RequireApproval,
		AllowStudentEntries: s.AllowStudentEntries,
		MaxEntriesPerUser:   s.MaxEntriesPerUser,
		OpenAt:              s.OpenAt,
		CloseAt:             s.CloseAt,
	})
	if err != nil {
		return Settings{}, mapErr(err)
	}
	return mapSettings(row.ActivityID, row.RequireApproval, row.AllowStudentEntries, row.MaxEntriesPerUser, row.OpenAt, row.CloseAt, row.CreatedAt, row.UpdatedAt), nil
}

func (t *txRepo) NextFieldPosition(ctx context.Context, activityID uuid.UUID) (int32, error) {
	return t.queries.NextDatabaseFieldPosition(ctx, activityID)
}

func (t *txRepo) FieldNameTaken(ctx context.Context, activityID uuid.UUID, name string, exceptID uuid.UUID) (bool, error) {
	return t.queries.DatabaseFieldNameTaken(ctx, sqlcdb.DatabaseFieldNameTakenParams{
		ActivityID: activityID,
		Name:       name,
		ExceptID:   exceptID,
	})
}

func (t *txRepo) FieldHasValues(ctx context.Context, fieldID uuid.UUID) (bool, error) {
	return t.queries.DatabaseFieldHasValues(ctx, fieldID)
}

func (t *txRepo) CreateField(ctx context.Context, f Field) (Field, error) {
	opts, err := marshalOptions(f.Options)
	if err != nil {
		return Field{}, err
	}
	row, err := t.queries.CreateDatabaseField(ctx, sqlcdb.CreateDatabaseFieldParams{
		ID:          f.ID,
		ActivityID:  f.ActivityID,
		Position:    f.Position,
		Name:        f.Name,
		FieldType:   f.FieldType,
		Description: f.Description,
		Required:    f.Required,
		ShowInList:  f.ShowInList,
		Options:     opts,
	})
	if err != nil {
		return Field{}, err
	}
	return mapField(row.ID, row.ActivityID, row.Position, row.Name, row.FieldType, row.Description, row.Required, row.ShowInList, row.Options, false, row.CreatedAt, row.UpdatedAt), nil
}

func (t *txRepo) UpdateField(ctx context.Context, f Field) (Field, error) {
	opts, err := marshalOptions(f.Options)
	if err != nil {
		return Field{}, err
	}
	row, err := t.queries.UpdateDatabaseField(ctx, sqlcdb.UpdateDatabaseFieldParams{
		ActivityID:  f.ActivityID,
		ID:          f.ID,
		Name:        f.Name,
		FieldType:   f.FieldType,
		Description: f.Description,
		Required:    f.Required,
		ShowInList:  f.ShowInList,
		Options:     opts,
	})
	if err != nil {
		return Field{}, mapErr(err)
	}
	locked, err := t.queries.DatabaseFieldHasValues(ctx, f.ID)
	if err != nil {
		return Field{}, err
	}
	return mapField(row.ID, row.ActivityID, row.Position, row.Name, row.FieldType, row.Description, row.Required, row.ShowInList, row.Options, locked, row.CreatedAt, row.UpdatedAt), nil
}

func (t *txRepo) UpdateFieldPosition(ctx context.Context, activityID, fieldID uuid.UUID, position int32) error {
	return t.queries.UpdateDatabaseFieldPosition(ctx, sqlcdb.UpdateDatabaseFieldPositionParams{
		ActivityID: activityID,
		ID:         fieldID,
		Position:   position,
	})
}

func (t *txRepo) ListFieldStorageKeys(ctx context.Context, fieldID uuid.UUID) ([]string, error) {
	rows, err := t.queries.ListDatabaseFieldStorageKeys(ctx, fieldID)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows))
	for _, k := range rows {
		if k != nil && *k != "" {
			out = append(out, *k)
		}
	}
	return out, nil
}

func (t *txRepo) DeleteField(ctx context.Context, activityID, fieldID uuid.UUID) error {
	n, err := t.queries.DeleteDatabaseField(ctx, sqlcdb.DeleteDatabaseFieldParams{
		ActivityID: activityID,
		ID:         fieldID,
	})
	if err != nil {
		return err
	}
	if n == 0 {
		return apperr.ErrNotFound
	}
	return nil
}

func (t *txRepo) CountUserEntries(ctx context.Context, activityID, authorID uuid.UUID) (int64, error) {
	return t.queries.CountUserDatabaseEntries(ctx, sqlcdb.CountUserDatabaseEntriesParams{
		ActivityID: activityID,
		AuthorID:   authorID,
	})
}

func (t *txRepo) CreateEntry(ctx context.Context, e Entry) (Entry, error) {
	row, err := t.queries.CreateDatabaseEntry(ctx, sqlcdb.CreateDatabaseEntryParams{
		ID:         e.ID,
		ActivityID: e.ActivityID,
		AuthorID:   e.AuthorID,
		Status:     e.Status,
		ApprovedBy: e.ApprovedBy,
		ApprovedAt: e.ApprovedAt,
	})
	if err != nil {
		return Entry{}, err
	}
	return mapEntry(row.ID, row.ActivityID, row.AuthorID, row.Status, row.ApprovedBy, row.ApprovedAt, row.CreatedAt, row.UpdatedAt), nil
}

func (t *txRepo) UpdateEntry(ctx context.Context, e Entry) (Entry, error) {
	row, err := t.queries.UpdateDatabaseEntry(ctx, sqlcdb.UpdateDatabaseEntryParams{
		ActivityID: e.ActivityID,
		ID:         e.ID,
		Status:     e.Status,
		ApprovedBy: e.ApprovedBy,
		ApprovedAt: e.ApprovedAt,
	})
	if err != nil {
		return Entry{}, mapErr(err)
	}
	return mapEntry(row.ID, row.ActivityID, row.AuthorID, row.Status, row.ApprovedBy, row.ApprovedAt, row.CreatedAt, row.UpdatedAt), nil
}

func (t *txRepo) ListEntryStorageKeys(ctx context.Context, entryID uuid.UUID) ([]string, error) {
	rows, err := t.queries.ListDatabaseEntryStorageKeys(ctx, entryID)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(rows))
	for _, k := range rows {
		if k != nil && *k != "" {
			out = append(out, *k)
		}
	}
	return out, nil
}

func (t *txRepo) DeleteEntry(ctx context.Context, activityID, entryID uuid.UUID) error {
	n, err := t.queries.DeleteDatabaseEntry(ctx, sqlcdb.DeleteDatabaseEntryParams{
		ActivityID: activityID,
		ID:         entryID,
	})
	if err != nil {
		return err
	}
	if n == 0 {
		return apperr.ErrNotFound
	}
	return nil
}

func (t *txRepo) UpsertEntryValue(ctx context.Context, v EntryValue, dateVal *time.Time) (EntryValue, error) {
	var pgDate pgtype.Date
	if dateVal != nil {
		pgDate = pgtype.Date{Time: dateVal.UTC(), Valid: true}
	}
	var jsonBytes []byte
	if len(v.ValueOptions) > 0 {
		var err error
		jsonBytes, err = marshalOptions(v.ValueOptions)
		if err != nil {
			return EntryValue{}, err
		}
	}
	var fKey, fName, fMime *string
	var fSize *int64
	if v.File != nil {
		k, n, m := v.File.Key, v.File.FileName, v.File.MimeType
		sz := v.File.FileSize
		fKey, fName, fMime, fSize = &k, &n, &m, &sz
	}
	row, err := t.queries.UpsertDatabaseEntryValue(ctx, sqlcdb.UpsertDatabaseEntryValueParams{
		ID:          v.ID,
		EntryID:     v.EntryID,
		FieldID:     v.FieldID,
		ValueText:   v.ValueText,
		ValueNumber: v.ValueNumber,
		ValueBool:   v.ValueBool,
		ValueDate:   pgDate,
		ValueJson:   jsonBytes,
		FileKey:     fKey,
		FileName:    fName,
		FileSize:    fSize,
		FileMime:    fMime,
	})
	if err != nil {
		return EntryValue{}, err
	}
	out := mapUpsertValueRow(row)
	out.FieldType = v.FieldType
	return out, nil
}

func (t *txRepo) DeleteEntryValue(ctx context.Context, entryID, fieldID uuid.UUID) error {
	return t.queries.DeleteDatabaseEntryValue(ctx, sqlcdb.DeleteDatabaseEntryValueParams{
		EntryID: entryID,
		FieldID: fieldID,
	})
}
