package scorm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"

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

// reader holds the queries that run the same inside and outside a transaction.
type reader struct {
	queries *sqlcdb.Queries
}

// Repository persists packages, attempts and what the SCOs save.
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

type txRepo struct {
	reader
	tx         pgx.Tx
	activities ActivityWriter
}

// InTx implements Store.
func (r *Repository) InTx(ctx context.Context, fn func(Tx) error) error {
	return db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		return fn(&txRepo{reader: reader{queries: r.queries.WithTx(tx)}, tx: tx, activities: r.activities})
	})
}

func translate(operation string, err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		err = apperr.ErrNotFound
	}
	return fmt.Errorf("scorm.%s: %w", operation, err)
}

func decode[T any](operation string, raw []byte) (T, error) {
	var value T
	if err := json.Unmarshal(raw, &value); err != nil {
		return value, fmt.Errorf("scorm.%s: %w", operation, err)
	}
	return value, nil
}

func packageOf(row sqlcdb.GetScormPackageRow) (Package, error) {
	items, err := decode[[]imsmanifest.SCORMItem]("packageOf", row.ScosJson)
	if err != nil {
		return Package{}, err
	}
	return Package{
		ActivityID: row.ActivityID, RevisionID: row.RevisionID, Version: row.ScormVersion, Filename: row.PackageFilename,
		Size: row.PackageSize, FileCount: row.FileCount, TotalBytes: row.TotalExtractedBytes,
		ManifestTitle: row.ManifestTitle, Items: items, DefaultSCO: row.DefaultScoID, StoragePrefix: row.StoragePrefix,
		Settings: Settings{
			MaxScore: row.MaxScore, MaxAttempts: row.MaxAttempts, GradingMethod: row.GradingMethod,
			PassingScore: row.PassingScore, OpenAt: row.OpenAt, CloseAt: row.CloseAt,
		},
		UploadedBy: row.UploadedBy, UpdatedAt: row.UpdatedAt,
	}, nil
}

func attemptOf(row sqlcdb.ScormAttempt) Attempt {
	return Attempt{
		ID: row.ID, ActivityID: row.ActivityID, UserID: row.UserID, Number: row.AttemptNumber, Status: row.Status,
		Completion: row.CompletionStatus, Success: row.SuccessStatus,
		Raw: row.ScoreRaw, Min: row.ScoreMin, Max: row.ScoreMax, Scaled: row.ScoreScaled, Score: row.NormalizedScore,
		TotalTimeSeconds: row.TotalTimeSeconds, StartedAt: row.StartedAt, LastAccessedAt: row.LastAccessedAt,
		CompletedAt: row.CompletedAt,
	}
}

func attemptsOf(rows []sqlcdb.ScormAttempt) []Attempt {
	attempts := make([]Attempt, len(rows))
	for i, row := range rows {
		attempts[i] = attemptOf(row)
	}
	return attempts
}

// ---- reading ----

func (r reader) GetPackage(ctx context.Context, activityID uuid.UUID) (Package, error) {
	row, err := r.queries.GetScormPackage(ctx, activityID)
	if err != nil {
		return Package{}, translate("GetPackage", err)
	}
	return packageOf(row)
}

func (r reader) UserAttempts(ctx context.Context, activityID, userID uuid.UUID) ([]Attempt, error) {
	rows, err := r.queries.ListUserScormAttempts(ctx, sqlcdb.ListUserScormAttemptsParams{ActivityID: activityID, UserID: userID})
	if err != nil {
		return nil, translate("UserAttempts", err)
	}
	return attemptsOf(rows), nil
}

func (r reader) AllAttempts(ctx context.Context, activityID uuid.UUID) ([]Attempt, error) {
	rows, err := r.queries.ListAllScormAttempts(ctx, activityID)
	if err != nil {
		return nil, translate("AllAttempts", err)
	}
	return attemptsOf(rows), nil
}

func (r reader) StateEntries(ctx context.Context, attemptID uuid.UUID, keys []string) (map[string]map[string]string, error) {
	rows, err := r.queries.ListScormEntriesByKey(ctx, sqlcdb.ListScormEntriesByKeyParams{AttemptID: attemptID, Keys: keys})
	if err != nil {
		return nil, translate("StateEntries", err)
	}
	entries := make(map[string]map[string]string)
	for _, row := range rows {
		if entries[row.ScoID] == nil {
			entries[row.ScoID] = make(map[string]string)
		}
		entries[row.ScoID][row.CmiKey] = row.CmiValue
	}
	return entries, nil
}

// GetFile implements Querier.
func (r *Repository) GetFile(ctx context.Context, activityID, revisionID uuid.UUID, name string) (pkgzip.StoredFile, error) {
	raw, err := r.queries.GetScormPackageFile(ctx, sqlcdb.GetScormPackageFileParams{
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

// Entries implements Querier.
func (r *Repository) Entries(ctx context.Context, attemptID uuid.UUID, scoID string) (map[string]string, error) {
	rows, err := r.queries.ListScormEntries(ctx, sqlcdb.ListScormEntriesParams{AttemptID: attemptID, ScoID: scoID})
	if err != nil {
		return nil, translate("Entries", err)
	}
	entries := make(map[string]string, len(rows))
	for _, row := range rows {
		entries[row.CmiKey] = row.CmiValue
	}
	return entries, nil
}

// ListAttempts implements Querier.
func (r *Repository) ListAttempts(ctx context.Context, activityID uuid.UUID, paging Paging) ([]Attempt, error) {
	rows, err := r.queries.ListScormAttempts(ctx, sqlcdb.ListScormAttemptsParams{
		ActivityID: activityID,
		PageLimit:  int32(paging.Limit),  // #nosec G115 -- bounded by Paging.normalize
		PageOffset: int32(paging.Offset), // #nosec G115 -- bounded by Paging.normalize
	})
	if err != nil {
		return nil, translate("ListAttempts", err)
	}
	return attemptsOf(rows), nil
}

// AttemptsOf implements Querier.
func (r *Repository) AttemptsOf(ctx context.Context, activityID uuid.UUID, userIDs []uuid.UUID) ([]Attempt, error) {
	rows, err := r.queries.ListScormAttemptsOfUsers(ctx, sqlcdb.ListScormAttemptsOfUsersParams{ActivityID: activityID, UserIds: userIDs})
	if err != nil {
		return nil, translate("AttemptsOf", err)
	}
	return attemptsOf(rows), nil
}

// AttemptStats implements Querier.
func (r *Repository) AttemptStats(ctx context.Context, activityID uuid.UUID) (AttemptStats, error) {
	row, err := r.queries.ScormAttemptStats(ctx, activityID)
	if err != nil {
		return AttemptStats{}, translate("AttemptStats", err)
	}
	return AttemptStats{
		Participants: int(row.ParticipantCount), Attempts: int(row.AttemptCount), Completed: int(row.CompletedCount),
	}, nil
}

// ReferencedStorageKeys implements worker.KeyReporter. Packages in the recycle
// bin count too, so that a restore finds their files.
func (r *Repository) ReferencedStorageKeys(ctx context.Context) ([]string, error) {
	rows, err := r.queries.ListScormPackageFiles(ctx)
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
	rows, err := r.queries.WithTx(tx).ListScopeScormFiles(ctx, activityIDs)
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
	row, err := t.queries.LockScormPackage(ctx, activityID)
	if err != nil {
		return Package{}, translate("LockPackage", err)
	}
	return packageOf(sqlcdb.GetScormPackageRow(row))
}

func (t *txRepo) SharePackage(ctx context.Context, activityID uuid.UUID) (Package, error) {
	row, err := t.queries.ShareScormPackage(ctx, activityID)
	if err != nil {
		return Package{}, translate("SharePackage", err)
	}
	return packageOf(sqlcdb.GetScormPackageRow(row))
}

func (t *txRepo) PackageFiles(ctx context.Context, activityID uuid.UUID) (pkgzip.StoredFiles, error) {
	raw, err := t.queries.GetScormPackageFiles(ctx, activityID)
	if err != nil {
		return nil, translate("PackageFiles", err)
	}
	return decode[pkgzip.StoredFiles]("PackageFiles", raw)
}

func encode(p Package, files pkgzip.StoredFiles) (items, stored []byte, err error) {
	if items, err = json.Marshal(p.Items); err != nil {
		return nil, nil, fmt.Errorf("scorm.encode: %w", err)
	}
	if stored, err = json.Marshal(files); err != nil {
		return nil, nil, fmt.Errorf("scorm.encode: %w", err)
	}
	return items, stored, nil
}

func (t *txRepo) CreatePackage(ctx context.Context, p Package, files pkgzip.StoredFiles) error {
	items, stored, err := encode(p, files)
	if err != nil {
		return err
	}
	_, err = t.queries.CreateScormPackage(ctx, sqlcdb.CreateScormPackageParams{
		ActivityID: p.ActivityID, RevisionID: p.RevisionID, ScormVersion: p.Version, PackageFilename: p.Filename,
		PackageSize: p.Size, FileCount: p.FileCount, TotalExtractedBytes: p.TotalBytes, ManifestTitle: p.ManifestTitle,
		ScosJson: items, DefaultScoID: p.DefaultSCO, StoragePrefix: p.StoragePrefix, FilesJson: stored,
		MaxScore: p.Settings.MaxScore, MaxAttempts: p.Settings.MaxAttempts, GradingMethod: p.Settings.GradingMethod,
		PassingScore: p.Settings.PassingScore, OpenAt: p.Settings.OpenAt, CloseAt: p.Settings.CloseAt, UploadedBy: p.UploadedBy,
	})
	if err != nil {
		return translate("CreatePackage", err)
	}
	return nil
}

func (t *txRepo) ReplacePackage(ctx context.Context, p Package, files pkgzip.StoredFiles) error {
	items, stored, err := encode(p, files)
	if err != nil {
		return err
	}
	_, err = t.queries.ReplaceScormPackage(ctx, sqlcdb.ReplaceScormPackageParams{
		ActivityID: p.ActivityID, RevisionID: p.RevisionID, ScormVersion: p.Version, PackageFilename: p.Filename,
		PackageSize: p.Size, FileCount: p.FileCount, TotalExtractedBytes: p.TotalBytes, ManifestTitle: p.ManifestTitle,
		ScosJson: items, DefaultScoID: p.DefaultSCO, StoragePrefix: p.StoragePrefix, FilesJson: stored, UploadedBy: p.UploadedBy,
	})
	if err != nil {
		return translate("ReplacePackage", err)
	}
	return nil
}

func (t *txRepo) PruneEntries(ctx context.Context, activityID uuid.UUID, scoIDs []string) error {
	err := t.queries.PruneScormEntries(ctx, sqlcdb.PruneScormEntriesParams{ActivityID: activityID, ScoIds: scoIDs})
	if err != nil {
		return translate("PruneEntries", err)
	}
	return nil
}

func (t *txRepo) SaveSettings(ctx context.Context, activityID uuid.UUID, s Settings) error {
	err := t.queries.UpdateScormSettings(ctx, sqlcdb.UpdateScormSettingsParams{
		ActivityID: activityID, MaxScore: s.MaxScore, MaxAttempts: s.MaxAttempts, GradingMethod: s.GradingMethod,
		PassingScore: s.PassingScore, OpenAt: s.OpenAt, CloseAt: s.CloseAt,
	})
	if err != nil {
		return translate("SaveSettings", err)
	}
	return nil
}

func (t *txRepo) RescaleAttempts(ctx context.Context, activityID uuid.UUID, previous, maxScore float64) error {
	err := t.queries.RescaleScormAttempts(ctx, sqlcdb.RescaleScormAttemptsParams{
		ActivityID: activityID, PreviousMaxScore: previous, MaxScore: maxScore,
	})
	if err != nil {
		return translate("RescaleAttempts", err)
	}
	return nil
}

func (t *txRepo) CreateAttempt(ctx context.Context, a Attempt) (Attempt, error) {
	row, err := t.queries.CreateScormAttempt(ctx, sqlcdb.CreateScormAttemptParams{
		ID: a.ID, ActivityID: a.ActivityID, UserID: a.UserID, AttemptNumber: a.Number, StartedAt: a.StartedAt,
	})
	if err != nil {
		return Attempt{}, translate("CreateAttempt", err)
	}
	return attemptOf(row), nil
}

func (t *txRepo) LockAttempt(ctx context.Context, activityID, attemptID uuid.UUID) (Attempt, error) {
	row, err := t.queries.LockScormAttempt(ctx, sqlcdb.LockScormAttemptParams{ID: attemptID, ActivityID: activityID})
	if err != nil {
		return Attempt{}, translate("LockAttempt", err)
	}
	return attemptOf(row), nil
}

func (t *txRepo) SaveAttempt(ctx context.Context, a Attempt) (Attempt, error) {
	row, err := t.queries.SaveScormAttempt(ctx, sqlcdb.SaveScormAttemptParams{
		ID: a.ID, Status: a.Status, CompletionStatus: a.Completion, SuccessStatus: a.Success,
		ScoreRaw: a.Raw, ScoreMin: a.Min, ScoreMax: a.Max, ScoreScaled: a.Scaled, NormalizedScore: a.Score,
		TotalTimeSeconds: a.TotalTimeSeconds, LastAccessedAt: a.LastAccessedAt, CompletedAt: a.CompletedAt,
	})
	if err != nil {
		return Attempt{}, translate("SaveAttempt", err)
	}
	return attemptOf(row), nil
}

func (t *txRepo) SaveEntries(ctx context.Context, attemptID uuid.UUID, scoID string, values map[string]string) error {
	if len(values) == 0 {
		return nil
	}
	params := sqlcdb.UpsertScormEntriesParams{AttemptID: attemptID, ScoID: scoID}
	for key := range values {
		params.Keys = append(params.Keys, key)
	}
	// Transactions that write the same rows take their locks in one order.
	slices.Sort(params.Keys)
	for _, key := range params.Keys {
		params.Vals = append(params.Vals, values[key])
	}
	if err := t.queries.UpsertScormEntries(ctx, params); err != nil {
		return translate("SaveEntries", err)
	}
	return nil
}

func (t *txRepo) DeleteEntry(ctx context.Context, attemptID uuid.UUID, scoID, key string) error {
	err := t.queries.DeleteScormEntry(ctx, sqlcdb.DeleteScormEntryParams{AttemptID: attemptID, ScoID: scoID, CmiKey: key})
	if err != nil {
		return translate("DeleteEntry", err)
	}
	return nil
}

func (t *txRepo) CountEntries(ctx context.Context, attemptID uuid.UUID, scoID string) (int, error) {
	n, err := t.queries.CountScormEntries(ctx, sqlcdb.CountScormEntriesParams{AttemptID: attemptID, ScoID: scoID})
	if err != nil {
		return 0, translate("CountEntries", err)
	}
	return int(n), nil
}
