package h5p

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
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip"
)

// ActivityWriter writes the parent activities row inside a transaction of this
// module, through an adapter to modules/activity.
type ActivityWriter interface {
	CreateActivity(ctx context.Context, tx pgx.Tx, activity Activity) (Activity, error)
	UpdateActivity(ctx context.Context, tx pgx.Tx, id uuid.UUID, changes ActivityChanges) (Activity, error)
}

// Repository persists packages and results.
type Repository struct {
	queries    *sqlcdb.Queries
	pool       *pgxpool.Pool
	activities ActivityWriter
}

var _ Store = (*Repository)(nil)

// NewRepository creates a Repository.
func NewRepository(pool *pgxpool.Pool, activities ActivityWriter) *Repository {
	return &Repository{queries: sqlcdb.New(pool), pool: pool, activities: activities}
}

type txRepo struct {
	queries    *sqlcdb.Queries
	tx         pgx.Tx
	activities ActivityWriter
}

// InTx implements Store.
func (r *Repository) InTx(ctx context.Context, fn func(Tx) error) error {
	return db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		return fn(&txRepo{queries: r.queries.WithTx(tx), tx: tx, activities: r.activities})
	})
}

func translate(operation string, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		err = apperr.ErrNotFound
	}
	return fmt.Errorf("h5p.%s: %w", operation, err)
}

func decode[T any](operation string, raw []byte) (T, error) {
	var value T
	if err := json.Unmarshal(raw, &value); err != nil {
		return value, fmt.Errorf("h5p.%s: %w", operation, err)
	}
	return value, nil
}

func packageOf(row sqlcdb.GetH5pPackageRow) (Package, error) {
	libraries, err := decode[[]Library]("packageOf", row.LibrariesJson)
	if err != nil {
		return Package{}, err
	}
	return Package{
		ActivityID: row.ActivityID, RevisionID: row.RevisionID, Filename: row.PackageFilename, Size: row.PackageSize,
		FileCount: row.FileCount, TotalBytes: row.TotalExtractedBytes, Title: row.H5pTitle,
		MainLibrary: row.MainLibrary, MainLibraryVersion: row.MainLibraryVersion, Libraries: libraries,
		Meta: row.H5pMetaJson, StoragePrefix: row.StoragePrefix, Window: Window{OpenAt: row.OpenAt, CloseAt: row.CloseAt},
		UploadedBy: row.UploadedBy, UpdatedAt: row.UpdatedAt,
	}, nil
}

func resultOf(row sqlcdb.H5pResult) (Result, error) {
	sessions, err := decode[[]Session]("resultOf", row.SessionsJson)
	if err != nil {
		return Result{}, err
	}
	return Result{
		ID: row.ID, ActivityID: row.ActivityID, UserID: row.UserID, Status: row.Status, Completed: row.Completed,
		Success:         row.Success,
		Score:           Score{Raw: row.ScoreRaw, Min: row.ScoreMin, Max: row.ScoreMax, Scaled: row.ScoreScaled},
		DurationSeconds: row.DurationSeconds, StatementCount: row.StatementCount, LastVerb: row.LastVerb, Sessions: sessions,
		FirstInteractedAt: row.FirstInteractedAt, CompletedAt: row.CompletedAt, UpdatedAt: row.UpdatedAt,
	}, nil
}

func resultsOf(rows []sqlcdb.H5pResult) ([]Result, error) {
	results := make([]Result, len(rows))
	for i, row := range rows {
		result, err := resultOf(row)
		if err != nil {
			return nil, err
		}
		results[i] = result
	}
	return results, nil
}

// ---- reading ----

// GetPackage implements Querier.
func (r *Repository) GetPackage(ctx context.Context, activityID uuid.UUID) (Package, error) {
	row, err := r.queries.GetH5pPackage(ctx, activityID)
	if err != nil {
		return Package{}, translate("GetPackage", err)
	}
	return packageOf(row)
}

// GetFile implements Querier.
func (r *Repository) GetFile(ctx context.Context, activityID, revisionID uuid.UUID, name string) (pkgzip.StoredFile, error) {
	raw, err := r.queries.GetH5pPackageFile(ctx, sqlcdb.GetH5pPackageFileParams{
		FilePath: name, ActivityID: activityID, RevisionID: revisionID,
	})
	if err != nil {
		return pkgzip.StoredFile{}, translate("GetFile", err)
	}
	// A path that is not in the package comes back as JSON null.
	file, err := decode[*pkgzip.StoredFile]("GetFile", raw)
	if err != nil {
		return pkgzip.StoredFile{}, err
	}
	if file == nil {
		return pkgzip.StoredFile{}, translate("GetFile", apperr.ErrNotFound)
	}
	return *file, nil
}

// GetResult implements Querier.
func (r *Repository) GetResult(ctx context.Context, activityID, userID uuid.UUID) (Result, error) {
	row, err := r.queries.GetH5pResult(ctx, sqlcdb.GetH5pResultParams{ActivityID: activityID, UserID: userID})
	if err != nil {
		return Result{}, translate("GetResult", err)
	}
	return resultOf(row)
}

// ListResults implements Querier.
func (r *Repository) ListResults(ctx context.Context, activityID uuid.UUID, paging Paging) ([]Result, error) {
	rows, err := r.queries.ListH5pResults(ctx, sqlcdb.ListH5pResultsParams{
		ActivityID: activityID,
		PageLimit:  int32(paging.Limit),  // #nosec G115 -- bounded by Paging.normalize
		PageOffset: int32(paging.Offset), // #nosec G115 -- bounded by Paging.normalize
	})
	if err != nil {
		return nil, translate("ListResults", err)
	}
	return resultsOf(rows)
}

// AllResults implements Querier.
func (r *Repository) AllResults(ctx context.Context, activityID uuid.UUID) ([]Result, error) {
	rows, err := r.queries.ListAllH5pResults(ctx, activityID)
	if err != nil {
		return nil, translate("AllResults", err)
	}
	return resultsOf(rows)
}

// ResultStats implements Querier.
func (r *Repository) ResultStats(ctx context.Context, activityID uuid.UUID) (ResultStats, error) {
	row, err := r.queries.H5pResultStats(ctx, activityID)
	if err != nil {
		return ResultStats{}, translate("ResultStats", err)
	}
	return ResultStats{
		Participants: int(row.ParticipantCount), Completed: int(row.CompletedCount), Passed: int(row.PassedCount),
	}, nil
}

// ReferencedStorageKeys implements worker.KeyReporter. Packages in the recycle
// bin count too, so that a restore finds their files.
func (r *Repository) ReferencedStorageKeys(ctx context.Context) ([]string, error) {
	rows, err := r.queries.ListH5pPackageFiles(ctx)
	if err != nil {
		return nil, translate("ReferencedStorageKeys", err)
	}
	var keys []string
	for _, raw := range rows {
		files, decodeErr := decode[pkgzip.StoredFiles]("ReferencedStorageKeys", raw)
		if decodeErr != nil {
			return nil, decodeErr
		}
		keys = append(keys, files.Keys()...)
	}
	return keys, nil
}

// ScopeFiles returns the files of the activities, for the recycle bin.
func (r *Repository) ScopeFiles(ctx context.Context, tx pgx.Tx, activityIDs []uuid.UUID) ([]ScopeFile, error) {
	if len(activityIDs) == 0 {
		return nil, nil
	}
	rows, err := r.queries.WithTx(tx).ListScopeH5pFiles(ctx, activityIDs)
	if err != nil {
		return nil, translate("ScopeFiles", err)
	}
	var found []ScopeFile
	for _, row := range rows {
		files, decodeErr := decode[pkgzip.StoredFiles]("ScopeFiles", row.FilesJson)
		if decodeErr != nil {
			return nil, decodeErr
		}
		for _, file := range files {
			found = append(found, ScopeFile{ActivityID: row.ActivityID, File: file})
		}
	}
	return found, nil
}

// ---- inside a transaction ----

func (t *txRepo) CreateActivity(ctx context.Context, a Activity) (Activity, error) {
	return t.activities.CreateActivity(ctx, t.tx, a)
}

func (t *txRepo) UpdateActivity(ctx context.Context, id uuid.UUID, changes ActivityChanges) (Activity, error) {
	return t.activities.UpdateActivity(ctx, t.tx, id, changes)
}

func (t *txRepo) LockPackage(ctx context.Context, activityID uuid.UUID) (Package, error) {
	row, err := t.queries.LockH5pPackage(ctx, activityID)
	if err != nil {
		return Package{}, translate("LockPackage", err)
	}
	return packageOf(sqlcdb.GetH5pPackageRow(row))
}

func (t *txRepo) ShareWindow(ctx context.Context, activityID uuid.UUID) (Window, error) {
	row, err := t.queries.ShareH5pWindow(ctx, activityID)
	if err != nil {
		return Window{}, translate("ShareWindow", err)
	}
	return Window{OpenAt: row.OpenAt, CloseAt: row.CloseAt}, nil
}

func (t *txRepo) PackageFiles(ctx context.Context, activityID uuid.UUID) (pkgzip.StoredFiles, error) {
	raw, err := t.queries.GetH5pPackageFiles(ctx, activityID)
	if err != nil {
		return nil, translate("PackageFiles", err)
	}
	return decode[pkgzip.StoredFiles]("PackageFiles", raw)
}

func encode(p Package, files pkgzip.StoredFiles) (libraries, stored []byte, err error) {
	if libraries, err = json.Marshal(p.Libraries); err != nil {
		return nil, nil, fmt.Errorf("h5p.encode: %w", err)
	}
	if stored, err = json.Marshal(files); err != nil {
		return nil, nil, fmt.Errorf("h5p.encode: %w", err)
	}
	return libraries, stored, nil
}

func (t *txRepo) CreatePackage(ctx context.Context, p Package, files pkgzip.StoredFiles) error {
	libraries, stored, err := encode(p, files)
	if err != nil {
		return err
	}
	err = t.queries.CreateH5pPackage(ctx, sqlcdb.CreateH5pPackageParams{
		ActivityID: p.ActivityID, RevisionID: p.RevisionID, PackageFilename: p.Filename, PackageSize: p.Size,
		FileCount: p.FileCount, TotalExtractedBytes: p.TotalBytes, H5pTitle: p.Title, MainLibrary: p.MainLibrary,
		MainLibraryVersion: p.MainLibraryVersion, LibrariesJson: libraries, H5pMetaJson: p.Meta,
		StoragePrefix: p.StoragePrefix, FilesJson: stored, OpenAt: p.Window.OpenAt, CloseAt: p.Window.CloseAt,
		UploadedBy: p.UploadedBy,
	})
	if err != nil {
		return translate("CreatePackage", err)
	}
	return nil
}

func (t *txRepo) ReplacePackage(ctx context.Context, p Package, files pkgzip.StoredFiles) error {
	libraries, stored, err := encode(p, files)
	if err != nil {
		return err
	}
	err = t.queries.ReplaceH5pPackage(ctx, sqlcdb.ReplaceH5pPackageParams{
		ActivityID: p.ActivityID, RevisionID: p.RevisionID, PackageFilename: p.Filename, PackageSize: p.Size,
		FileCount: p.FileCount, TotalExtractedBytes: p.TotalBytes, H5pTitle: p.Title, MainLibrary: p.MainLibrary,
		MainLibraryVersion: p.MainLibraryVersion, LibrariesJson: libraries, H5pMetaJson: p.Meta,
		StoragePrefix: p.StoragePrefix, FilesJson: stored, UploadedBy: p.UploadedBy,
	})
	if err != nil {
		return translate("ReplacePackage", err)
	}
	return nil
}

func (t *txRepo) SaveWindow(ctx context.Context, activityID uuid.UUID, w Window) error {
	err := t.queries.UpdateH5pWindow(ctx, sqlcdb.UpdateH5pWindowParams{ActivityID: activityID, OpenAt: w.OpenAt, CloseAt: w.CloseAt})
	if err != nil {
		return translate("SaveWindow", err)
	}
	return nil
}

func (t *txRepo) StartResult(ctx context.Context, fresh Result) (Result, error) {
	err := t.queries.StartH5pResult(ctx, sqlcdb.StartH5pResultParams{
		ID: fresh.ID, ActivityID: fresh.ActivityID, UserID: fresh.UserID, FirstInteractedAt: fresh.FirstInteractedAt,
	})
	if err != nil {
		return Result{}, translate("StartResult", err)
	}
	row, err := t.queries.LockH5pResult(ctx, sqlcdb.LockH5pResultParams{ActivityID: fresh.ActivityID, UserID: fresh.UserID})
	if err != nil {
		return Result{}, translate("StartResult", err)
	}
	return resultOf(row)
}

func (t *txRepo) SaveResult(ctx context.Context, result Result) error {
	sessions, err := json.Marshal(result.Sessions)
	if err != nil {
		return fmt.Errorf("h5p.SaveResult: %w", err)
	}
	err = t.queries.SaveH5pResult(ctx, sqlcdb.SaveH5pResultParams{
		ID: result.ID, Status: result.Status, Completed: result.Completed, Success: result.Success,
		ScoreRaw: result.Score.Raw, ScoreMin: result.Score.Min, ScoreMax: result.Score.Max, ScoreScaled: result.Score.Scaled,
		DurationSeconds: result.DurationSeconds, StatementCount: result.StatementCount, LastVerb: result.LastVerb,
		SessionsJson: sessions, CompletedAt: result.CompletedAt, UpdatedAt: result.UpdatedAt,
	})
	if err != nil {
		return translate("SaveResult", err)
	}
	return nil
}
