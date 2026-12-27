package imscp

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
	"github.com/librian1601/elgo-lms/backend/internal/platform/imsmanifest"
	"github.com/librian1601/elgo-lms/backend/internal/platform/pkgzip"
)

// ActivityWriter writes the parent activities row inside a transaction of this
// module, through an adapter to modules/activity.
type ActivityWriter interface {
	CreateActivity(ctx context.Context, tx pgx.Tx, activity Activity) (Activity, error)
	UpdateActivity(ctx context.Context, tx pgx.Tx, id uuid.UUID, changes ActivityChanges) (Activity, error)
}

// Repository persists packages and reading progress.
type Repository struct {
	pool       *pgxpool.Pool
	queries    *sqlcdb.Queries
	activities ActivityWriter
}

var _ Store = (*Repository)(nil)

// NewRepository creates a Repository.
func NewRepository(pool *pgxpool.Pool, activities ActivityWriter) *Repository {
	return &Repository{pool: pool, queries: sqlcdb.New(pool), activities: activities}
}

type txRepo struct {
	tx         pgx.Tx
	queries    *sqlcdb.Queries
	activities ActivityWriter
}

// InTx implements Store.
func (r *Repository) InTx(ctx context.Context, fn func(Tx) error) error {
	return db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		return fn(&txRepo{tx: tx, queries: r.queries.WithTx(tx), activities: r.activities})
	})
}

func translate(operation string, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		err = apperr.ErrNotFound
	}
	return fmt.Errorf("imscp.%s: %w", operation, err)
}

func decode[T any](operation string, raw []byte) (T, error) {
	var value T
	if err := json.Unmarshal(raw, &value); err != nil {
		return value, fmt.Errorf("imscp.%s: %w", operation, err)
	}
	return value, nil
}

// GetPackage implements Querier.
func (r *Repository) GetPackage(ctx context.Context, activityID uuid.UUID) (Package, error) {
	row, err := r.queries.GetImscpPackage(ctx, activityID)
	if err != nil {
		return Package{}, translate("GetPackage", err)
	}
	toc, err := decode[[]imsmanifest.Item]("GetPackage", row.TocJson)
	if err != nil {
		return Package{}, err
	}
	return Package{
		ActivityID: row.ActivityID, RevisionID: row.RevisionID, Filename: row.PackageFilename, Size: row.PackageSize,
		FileCount: row.FileCount, TotalBytes: row.TotalExtractedBytes, ManifestTitle: row.ManifestTitle, TOC: toc,
		Entry: row.DefaultEntryPath, StoragePrefix: row.StoragePrefix, UploadedBy: row.UploadedBy,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}, nil
}

// GetProgress implements Querier.
func (r *Repository) GetProgress(ctx context.Context, activityID, userID uuid.UUID) (Progress, error) {
	row, err := r.queries.GetImscpProgress(ctx, sqlcdb.GetImscpProgressParams{ActivityID: activityID, UserID: userID})
	if err != nil {
		return Progress{}, translate("GetProgress", err)
	}
	visited, err := decode[[]string]("GetProgress", row.VisitedItemIds)
	return Progress{LastItemID: row.LastItemID, Visited: visited}, err
}

// GetFile implements Querier.
func (r *Repository) GetFile(ctx context.Context, activityID, revisionID uuid.UUID, name string) (pkgzip.StoredFile, error) {
	raw, err := r.queries.GetImscpPackageFile(ctx, sqlcdb.GetImscpPackageFileParams{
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

// ReferencedStorageKeys implements worker.KeyReporter. Packages in the recycle
// bin count too, so that a restore finds their files.
func (r *Repository) ReferencedStorageKeys(ctx context.Context) ([]string, error) {
	rows, err := r.queries.ListImscpPackageFiles(ctx)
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
	rows, err := r.queries.WithTx(tx).ListScopeImscpFiles(ctx, activityIDs)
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

func encode(p Package, files pkgzip.StoredFiles) (toc, stored []byte, err error) {
	if toc, err = json.Marshal(p.TOC); err != nil {
		return nil, nil, fmt.Errorf("imscp.encode: %w", err)
	}
	if stored, err = json.Marshal(files); err != nil {
		return nil, nil, fmt.Errorf("imscp.encode: %w", err)
	}
	return toc, stored, nil
}

func (t *txRepo) CreatePackage(ctx context.Context, p Package, files pkgzip.StoredFiles) (Package, error) {
	toc, stored, err := encode(p, files)
	if err != nil {
		return p, err
	}
	row, err := t.queries.CreateImscpPackage(ctx, sqlcdb.CreateImscpPackageParams{
		ActivityID: p.ActivityID, RevisionID: p.RevisionID, PackageFilename: p.Filename, PackageSize: p.Size,
		FileCount: p.FileCount, TotalExtractedBytes: p.TotalBytes, ManifestTitle: p.ManifestTitle, TocJson: toc,
		DefaultEntryPath: p.Entry, StoragePrefix: p.StoragePrefix, FilesJson: stored, UploadedBy: p.UploadedBy,
	})
	if err != nil {
		return p, translate("CreatePackage", err)
	}
	p.CreatedAt, p.UpdatedAt = row.CreatedAt, row.UpdatedAt
	return p, nil
}

func (t *txRepo) LockFiles(ctx context.Context, activityID uuid.UUID) (pkgzip.StoredFiles, error) {
	raw, err := t.queries.LockImscpPackageFiles(ctx, activityID)
	if err != nil {
		return nil, translate("LockFiles", err)
	}
	return decode[pkgzip.StoredFiles]("LockFiles", raw)
}

func (t *txRepo) ReplacePackage(ctx context.Context, p Package, files pkgzip.StoredFiles) (Package, error) {
	toc, stored, err := encode(p, files)
	if err != nil {
		return p, err
	}
	row, err := t.queries.ReplaceImscpPackage(ctx, sqlcdb.ReplaceImscpPackageParams{
		ActivityID: p.ActivityID, RevisionID: p.RevisionID, PackageFilename: p.Filename, PackageSize: p.Size,
		FileCount: p.FileCount, TotalExtractedBytes: p.TotalBytes, ManifestTitle: p.ManifestTitle, TocJson: toc,
		DefaultEntryPath: p.Entry, StoragePrefix: p.StoragePrefix, FilesJson: stored, UploadedBy: p.UploadedBy,
	})
	if err != nil {
		return p, translate("ReplacePackage", err)
	}
	p.CreatedAt, p.UpdatedAt = row.CreatedAt, row.UpdatedAt
	return p, nil
}

func (t *txRepo) PruneProgress(ctx context.Context, activityID uuid.UUID, itemIDs []string) error {
	err := t.queries.PruneImscpProgress(ctx, sqlcdb.PruneImscpProgressParams{ActivityID: activityID, ItemIds: itemIDs})
	if err != nil {
		return translate("PruneProgress", err)
	}
	return nil
}

func (t *txRepo) ShareTOC(ctx context.Context, activityID uuid.UUID) (uuid.UUID, []imsmanifest.Item, error) {
	row, err := t.queries.ShareImscpPackageToc(ctx, activityID)
	if err != nil {
		return uuid.Nil, nil, translate("ShareTOC", err)
	}
	toc, err := decode[[]imsmanifest.Item]("ShareTOC", row.TocJson)
	return row.RevisionID, toc, err
}

func (t *txRepo) RecordVisit(ctx context.Context, activityID, userID uuid.UUID, itemID string) (Progress, error) {
	row, err := t.queries.RecordImscpVisit(ctx, sqlcdb.RecordImscpVisitParams{
		ActivityID: activityID, UserID: userID, ItemID: itemID,
	})
	if err != nil {
		return Progress{}, translate("RecordVisit", err)
	}
	visited, err := decode[[]string]("RecordVisit", row.VisitedItemIds)
	return Progress{LastItemID: row.LastItemID, Visited: visited}, err
}
