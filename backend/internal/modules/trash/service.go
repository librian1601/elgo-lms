package trash

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

const (
	// AutoPurgeInterval is how often the worker applies the retention.
	AutoPurgeInterval = time.Hour

	// purgeBatch is how many items of one type a purge run looks up at a time,
	// and maxPurgesPerType how many it tries in one run: what is left waits for
	// the next run, so that one request or tick stays bounded.
	purgeBatch       = 200
	maxPurgesPerType = 5000
	// reclaimScanLimit bounds the items of each type whose files the listing
	// adds up for ReclaimableBytes.
	reclaimScanLimit = 5000
	// clockAllowance moves the cutoff of "everything" past the deletion times
	// the database clock wrote, should it run ahead of ours.
	clockAllowance = time.Hour
	// fileCleanupTimeout bounds the deletion of the files of one purge, which
	// goes on when the request is cancelled: the rows are already gone.
	fileCleanupTimeout = 2 * time.Minute
)

// Bin is the part of a module that serves one entity type of the recycle bin.
// Every method but Restore works in the transaction it is given.
type Bin interface {
	// List returns the deleted entities matching pattern (an ILIKE pattern, ""
	// for all), most recently deleted first.
	List(ctx context.Context, tx pgx.Tx, pattern string, limit, offset int32) ([]Entry, error)
	// Count counts what List lists.
	Count(ctx context.Context, tx pgx.Tx, pattern string) (int64, error)
	// DeletedBefore returns up to limit entities deleted before cutoff, oldest
	// first.
	DeletedBefore(ctx context.Context, tx pgx.Tx, cutoff time.Time, limit int32) ([]uuid.UUID, error)
	// Restore brings the entity back in a transaction of its own. It returns
	// apperr.ErrNotFound unless the entity is deleted, and an
	// apperr.ConflictError with one of the restore codes when it cannot come
	// back as it was.
	Restore(ctx context.Context, actorID, id uuid.UUID) error
	// Lock locks the deleted entity until tx ends and returns its title. It
	// returns apperr.ErrNotFound unless the entity is deleted.
	Lock(ctx context.Context, tx pgx.Tx, id uuid.UUID) (string, error)
	// Purge removes the locked entity for good, with what cascades from it. It
	// returns an apperr.ConflictError CodeEntityInUse while other rows still
	// need it, after which tx can only be rolled back.
	Purge(ctx context.Context, tx pgx.Tx, id uuid.UUID) error
}

// Activities finds the activities inside a scope, deleted ones included, for
// the FileSources.
type Activities interface {
	ScopeActivities(ctx context.Context, tx pgx.Tx, scope Scope) ([]ScopedActivity, error)
}

// FileSource reports the stored files of a scope, deleted rows included. The
// scope it gets lists every activity inside it in ActivityIDs.
type FileSource interface {
	Files(ctx context.Context, tx pgx.Tx, scope Scope) ([]StoredFile, error)
}

// Store keeps the settings and opens the transactions the modules work in.
type Store interface {
	GetSettings(ctx context.Context) (Settings, error)
	SaveSettings(ctx context.Context, retentionDays int, updatedBy uuid.UUID) (Settings, error)
	// InTx runs fn in one transaction. A foreign key checked at COMMIT that
	// fails is an apperr.ConflictError CodeEntityInUse.
	InTx(ctx context.Context, fn func(tx pgx.Tx) error) error
}

// Authorizer is satisfied by *rbac.Checker.
type Authorizer interface {
	Can(ctx context.Context, userID uuid.UUID, capability string, contextType rbac.ContextType, contextID *uuid.UUID) (bool, error)
}

// Files deletes stored objects; satisfied by storage.Store.
type Files interface {
	Delete(ctx context.Context, key string) error
}

// Dependencies wires a Service. Bins needs every entity type.
type Dependencies struct {
	Store      Store
	Authorizer Authorizer
	Bins       map[EntityType]Bin
	Activities Activities
	Sources    []FileSource
	Files      Files
	Logger     *slog.Logger
}

// Service runs the recycle bin.
type Service struct {
	store      Store
	authorizer Authorizer
	bins       map[EntityType]Bin
	activities Activities
	sources    []FileSource
	files      Files
	logger     *slog.Logger
	now        func() time.Time
}

// NewService creates a Service.
func NewService(deps Dependencies) (*Service, error) {
	for _, t := range displayOrder {
		if deps.Bins[t] == nil {
			return nil, fmt.Errorf("trash.NewService: no bin for %s", t)
		}
	}
	if deps.Store == nil || deps.Authorizer == nil || deps.Activities == nil || deps.Files == nil {
		return nil, errors.New("trash.NewService: missing dependency")
	}
	logger := deps.Logger
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Service{
		store: deps.Store, authorizer: deps.Authorizer, bins: maps.Clone(deps.Bins),
		activities: deps.Activities, sources: slices.Clone(deps.Sources), files: deps.Files,
		logger: logger, now: time.Now,
	}, nil
}

// SetClock overrides the clock, for tests of the retention.
func (s *Service) SetClock(now func() time.Time) {
	if now != nil {
		s.now = now
	}
}

func (s *Service) require(ctx context.Context, actorID uuid.UUID) error {
	allowed, err := s.authorizer.Can(ctx, actorID, CapSystemManage, rbac.ContextSystem, nil)
	if err != nil {
		return err
	}
	if !allowed {
		return apperr.ErrForbidden
	}
	return nil
}

func (s *Service) bin(t EntityType) (Bin, error) {
	if bin, ok := s.bins[t]; ok {
		return bin, nil
	}
	return nil, apperr.Invalid("entity_type", "must be course, section, activity, category or user")
}

// ---- listing ----

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func likePattern(search string) string {
	if search == "" {
		return ""
	}
	return "%" + likeEscaper.Replace(search) + "%"
}

func normalizeQuery(query Query) (Query, error) {
	query.Search = strings.TrimSpace(query.Search)
	switch {
	case query.Type != "" && !slices.Contains(displayOrder, query.Type):
		return Query{}, apperr.Invalid("type", "must be all, course, section, activity, category or user")
	case len([]rune(query.Search)) > MaxSearchLength:
		return Query{}, apperr.Invalid("q", fmt.Sprintf("must be at most %d characters", MaxSearchLength))
	case query.Limit == 0:
		query.Limit = DefaultPageSize
	}
	if query.Limit < 1 || query.Limit > MaxPageSize {
		return Query{}, apperr.Invalid("limit", fmt.Sprintf("must be between 1 and %d", MaxPageSize))
	}
	if query.Offset < 0 || query.Offset > MaxPageOffset {
		return Query{}, apperr.Invalid("offset", fmt.Sprintf("must be between 0 and %d", MaxPageOffset))
	}
	return query, nil
}

// List returns one page of the recycle bin, newest deletion first.
func (s *Service) List(ctx context.Context, actorID uuid.UUID, query Query) (List, error) {
	if err := s.require(ctx, actorID); err != nil {
		return List{}, fmt.Errorf("trash.List: %w", err)
	}
	query, err := normalizeQuery(query)
	if err != nil {
		return List{}, fmt.Errorf("trash.List: %w", err)
	}
	pattern := likePattern(query.Search)
	types := displayOrder
	if query.Type != "" {
		types = []EntityType{query.Type}
	}

	list := List{Limit: query.Limit, Offset: query.Offset, Counts: make(map[EntityType]int64, len(displayOrder))}
	err = s.store.InTx(ctx, func(tx pgx.Tx) error {
		for _, t := range displayOrder {
			n, txErr := s.bins[t].Count(ctx, tx, pattern)
			if txErr != nil {
				return txErr
			}
			list.Counts[t] = n
		}
		for _, t := range types {
			list.Total += list.Counts[t]
		}
		items, txErr := s.page(ctx, tx, types, pattern, query.Limit, query.Offset)
		if txErr != nil {
			return txErr
		}
		if txErr = s.estimate(ctx, tx, items); txErr != nil {
			return txErr
		}
		list.Items = items
		list.ReclaimableBytes, txErr = s.reclaimable(ctx, tx)
		return txErr
	})
	if err != nil {
		return List{}, fmt.Errorf("trash.List: %w", err)
	}
	return list, nil
}

// page lists one type with its own paging, or merges the first offset+limit of
// every type by deletion time and cuts the page out of that.
func (s *Service) page(ctx context.Context, tx pgx.Tx, types []EntityType, pattern string, limit, offset int) ([]Item, error) {
	if len(types) == 1 {
		entries, err := s.bins[types[0]].List(ctx, tx, pattern, int32(limit), int32(offset)) // #nosec G115 -- normalizeQuery bounds both
		if err != nil {
			return nil, err
		}
		return itemsOf(types[0], entries), nil
	}
	var merged []Item
	for _, t := range types {
		entries, err := s.bins[t].List(ctx, tx, pattern, int32(offset+limit), 0) // #nosec G115 -- normalizeQuery bounds both
		if err != nil {
			return nil, err
		}
		merged = append(merged, itemsOf(t, entries)...)
	}
	slices.SortStableFunc(merged, func(a, b Item) int {
		if c := b.DeletedAt.Compare(a.DeletedAt); c != 0 {
			return c
		}
		if a.Type != b.Type {
			return slices.Index(displayOrder, a.Type) - slices.Index(displayOrder, b.Type)
		}
		return bytes.Compare(b.ID[:], a.ID[:])
	})
	if offset >= len(merged) {
		return []Item{}, nil
	}
	return merged[offset:min(offset+limit, len(merged))], nil
}

func itemsOf(t EntityType, entries []Entry) []Item {
	items := make([]Item, len(entries))
	for i, entry := range entries {
		items[i] = Item{Entry: entry, Type: t}
	}
	return items
}

// estimate sets the EstimatedBytes of items.
func (s *Service) estimate(ctx context.Context, tx pgx.Tx, items []Item) error {
	var scope Scope
	for _, item := range items {
		scope.add(item.Type, item.ID)
	}
	files, err := s.inventory(ctx, tx, scope)
	if err != nil {
		return err
	}
	for i := range items {
		var owned []StoredFile
		for _, file := range files {
			if file.ownedBy(items[i].Type, items[i].ID) {
				owned = append(owned, file)
			}
		}
		items[i].EstimatedBytes = distinctBytes(owned)
	}
	return nil
}

// reclaimable adds up the distinct files of everything in the recycle bin.
func (s *Service) reclaimable(ctx context.Context, tx pgx.Tx) (int64, error) {
	cutoff := s.now().Add(clockAllowance)
	var scope Scope
	for _, t := range PurgeOrder {
		ids, err := s.bins[t].DeletedBefore(ctx, tx, cutoff, reclaimScanLimit)
		if err != nil {
			return 0, err
		}
		for _, id := range ids {
			scope.add(t, id)
		}
	}
	files, err := s.inventory(ctx, tx, scope)
	if err != nil {
		return 0, err
	}
	return distinctBytes(files), nil
}

// inventory returns the stored files of scope, with the course and section of
// whatever an activity in the scope owns.
func (s *Service) inventory(ctx context.Context, tx pgx.Tx, scope Scope) ([]StoredFile, error) {
	if scope.empty() {
		return nil, nil
	}
	activities, err := s.activities.ScopeActivities(ctx, tx, scope)
	if err != nil {
		return nil, err
	}
	placed := make(map[uuid.UUID]ScopedActivity, len(activities))
	expanded := scope
	expanded.ActivityIDs = make([]uuid.UUID, 0, len(activities))
	for _, activity := range activities {
		if _, seen := placed[activity.ID]; !seen {
			placed[activity.ID] = activity
			expanded.ActivityIDs = append(expanded.ActivityIDs, activity.ID)
		}
	}
	var files []StoredFile
	for _, source := range s.sources {
		found, err := source.Files(ctx, tx, expanded)
		if err != nil {
			return nil, err
		}
		files = append(files, found...)
	}
	for i, file := range files {
		if activity, ok := placed[file.ActivityID]; ok {
			if file.CourseID == uuid.Nil {
				files[i].CourseID = activity.CourseID
			}
			if file.SectionID == uuid.Nil {
				files[i].SectionID = activity.SectionID
			}
		}
	}
	return files, nil
}

// distinctBytes adds up the sizes of the distinct keys of files.
func distinctBytes(files []StoredFile) int64 {
	seen := make(map[string]struct{}, len(files))
	var total int64
	for _, file := range files {
		if _, dup := seen[file.Key]; dup || file.Key == "" {
			continue
		}
		seen[file.Key] = struct{}{}
		total += max(file.Size, 0)
	}
	return total
}

// ---- restore and purge ----

// Restore brings one item of the recycle bin back.
func (s *Service) Restore(ctx context.Context, actorID uuid.UUID, t EntityType, id uuid.UUID) error {
	if err := s.require(ctx, actorID); err != nil {
		return fmt.Errorf("trash.Restore: %w", err)
	}
	bin, err := s.bin(t)
	if err != nil {
		return fmt.Errorf("trash.Restore: %w", err)
	}
	if err = bin.Restore(ctx, actorID, id); err != nil {
		return fmt.Errorf("trash.Restore: %w", err)
	}
	s.logger.InfoContext(ctx, "recycle bin item restored",
		slog.String("entity_type", string(t)), slog.String("entity_id", id.String()),
		slog.String("user_id", actorID.String()))
	return nil
}

// Purge removes one item of the recycle bin for good, and then its stored
// files.
func (s *Service) Purge(ctx context.Context, actorID uuid.UUID, t EntityType, id uuid.UUID) (PurgeResult, error) {
	if err := s.require(ctx, actorID); err != nil {
		return PurgeResult{}, fmt.Errorf("trash.Purge: %w", err)
	}
	if _, err := s.bin(t); err != nil {
		return PurgeResult{}, fmt.Errorf("trash.Purge: %w", err)
	}
	result, _, err := s.purge(ctx, t, id)
	if err != nil {
		return PurgeResult{}, fmt.Errorf("trash.Purge: %w", err)
	}
	s.logger.InfoContext(ctx, "recycle bin item purged",
		slog.String("entity_type", string(t)), slog.String("entity_id", id.String()),
		slog.String("user_id", actorID.String()),
		slog.Int("deleted_files", result.DeletedFiles), slog.Int64("freed_bytes", result.FreedBytes))
	return result, nil
}

// purge locks the item, collects its files and removes it in one transaction,
// then deletes the files. It returns the title it locked even when the purge
// failed afterwards.
func (s *Service) purge(ctx context.Context, t EntityType, id uuid.UUID) (PurgeResult, string, error) {
	bin := s.bins[t]
	var title string
	var files []StoredFile
	err := s.store.InTx(ctx, func(tx pgx.Tx) error {
		var txErr error
		if title, txErr = bin.Lock(ctx, tx, id); txErr != nil {
			return txErr
		}
		var scope Scope
		scope.add(t, id)
		if files, txErr = s.inventory(ctx, tx, scope); txErr != nil {
			return txErr
		}
		return bin.Purge(ctx, tx, id)
	})
	if err != nil {
		return PurgeResult{}, title, err
	}
	freed, deleted := s.deleteFiles(ctx, files)
	return PurgeResult{Type: t, ID: id, FreedBytes: freed, DeletedFiles: deleted}, title, nil
}

// deleteFiles deletes the files of a committed purge. A file that cannot be
// deleted now is left to the orphan storage cleanup, which finds no row
// referencing it.
func (s *Service) deleteFiles(ctx context.Context, files []StoredFile) (freed int64, deleted int) {
	sizes := make(map[string]int64, len(files))
	for _, file := range files {
		if file.Key != "" {
			sizes[file.Key] = max(file.Size, 0)
		}
	}
	if len(sizes) == 0 {
		return 0, 0
	}
	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), fileCleanupTimeout)
	defer cancel()
	for _, key := range slices.Sorted(maps.Keys(sizes)) {
		if err := s.files.Delete(cleanupCtx, key); err != nil {
			s.logger.WarnContext(ctx, "purged file left for the orphan storage cleanup",
				slog.String("storage_key", key), slog.Any("error", err))
			continue
		}
		freed += sizes[key]
		deleted++
	}
	return freed, deleted
}

// Empty purges the recycle bin, or what req selects of it.
func (s *Service) Empty(ctx context.Context, actorID uuid.UUID, req EmptyRequest) (EmptyResult, error) {
	if err := s.require(ctx, actorID); err != nil {
		return EmptyResult{}, fmt.Errorf("trash.Empty: %w", err)
	}
	types := PurgeOrder
	if req.Type != "" {
		if _, err := s.bin(req.Type); err != nil {
			return EmptyResult{}, fmt.Errorf("trash.Empty: %w", err)
		}
		types = []EntityType{req.Type}
	}
	if req.OlderThanDays < 0 || req.OlderThanDays > MaxRetentionDays {
		return EmptyResult{}, fmt.Errorf("trash.Empty: %w",
			apperr.Invalid("older_than_days", fmt.Sprintf("must be between 0 and %d", MaxRetentionDays)))
	}
	cutoff := s.now().Add(clockAllowance)
	if req.OlderThanDays > 0 {
		cutoff = s.now().Add(-days(req.OlderThanDays))
	}
	result, err := s.purgeBefore(ctx, types, cutoff)
	s.logger.InfoContext(ctx, "recycle bin emptied",
		slog.String("user_id", actorID.String()), slog.Int("purged", result.Purged),
		slog.Int("skipped", result.Skipped), slog.Int64("freed_bytes", result.FreedBytes))
	if err != nil {
		return result, fmt.Errorf("trash.Empty: %w", err)
	}
	return result, nil
}

// AutoPurge applies the retention: with RetentionDays above 0 it purges what
// was deleted longer ago than that, and does nothing otherwise. The worker
// calls it every AutoPurgeInterval.
func (s *Service) AutoPurge(ctx context.Context) (EmptyResult, error) {
	settings, err := s.store.GetSettings(ctx)
	if err != nil {
		return EmptyResult{}, fmt.Errorf("trash.AutoPurge: %w", err)
	}
	if settings.RetentionDays <= 0 {
		return EmptyResult{}, nil
	}
	result, err := s.purgeBefore(ctx, PurgeOrder, s.now().Add(-days(settings.RetentionDays)))
	if result.Purged > 0 || result.Skipped > 0 {
		s.logger.InfoContext(ctx, "recycle bin retention applied",
			slog.Int("retention_days", settings.RetentionDays), slog.Int("purged", result.Purged),
			slog.Int("skipped", result.Skipped), slog.Int64("freed_bytes", result.FreedBytes))
	}
	if err != nil {
		return result, fmt.Errorf("trash.AutoPurge: %w", err)
	}
	return result, nil
}

func days(n int) time.Duration {
	return time.Duration(n) * 24 * time.Hour
}

// purgeBefore purges, one at a time and in the order of types, what was
// deleted before cutoff. An item that cannot be purged is skipped and
// reported; it stays first in the order, so the next batch starts after it.
func (s *Service) purgeBefore(ctx context.Context, types []EntityType, cutoff time.Time) (EmptyResult, error) {
	var result EmptyResult
	for _, t := range PurgeOrder {
		if !slices.Contains(types, t) {
			continue
		}
		skipped, tried := 0, 0
		for tried < maxPurgesPerType {
			var ids []uuid.UUID
			err := s.store.InTx(ctx, func(tx pgx.Tx) error {
				var txErr error
				ids, txErr = s.bins[t].DeletedBefore(ctx, tx, cutoff, int32(skipped+purgeBatch)) // #nosec G115 -- bounded by maxPurgesPerType
				return txErr
			})
			if err != nil {
				return result, err
			}
			if len(ids) <= skipped {
				break
			}
			for _, id := range ids[skipped:] {
				if err = ctx.Err(); err != nil {
					return result, err
				}
				tried++
				purged, title, purgeErr := s.purge(ctx, t, id)
				switch {
				case purgeErr == nil:
					result.Purged++
					result.FreedBytes += purged.FreedBytes
				case errors.Is(purgeErr, apperr.ErrNotFound):
					// Restored or purged by someone else meanwhile.
				default:
					skipped++
					result.Skipped++
					if len(result.Failures) < MaxReportedFailures {
						result.Failures = append(result.Failures, s.failure(ctx, t, id, title, purgeErr))
					}
				}
			}
		}
	}
	return result, nil
}

func (s *Service) failure(ctx context.Context, t EntityType, id uuid.UUID, title string, err error) Failure {
	failure := Failure{Type: t, ID: id, Title: title}
	var conflict *apperr.ConflictError
	if errors.As(err, &conflict) {
		failure.Code, failure.Message = conflict.Code, conflict.Message
		return failure
	}
	s.logger.ErrorContext(ctx, "recycle bin purge failed",
		slog.String("entity_type", string(t)), slog.String("entity_id", id.String()), slog.Any("error", err))
	failure.Code, failure.Message = CodePurgeFailed, "the item could not be purged"
	return failure
}

// ---- settings ----

// Settings returns the retention of the recycle bin.
func (s *Service) Settings(ctx context.Context, actorID uuid.UUID) (Settings, error) {
	if err := s.require(ctx, actorID); err != nil {
		return Settings{}, fmt.Errorf("trash.Settings: %w", err)
	}
	settings, err := s.store.GetSettings(ctx)
	if err != nil {
		return Settings{}, fmt.Errorf("trash.Settings: %w", err)
	}
	return settings, nil
}

// UpdateSettings changes the retention: 0 turns automatic purging off.
func (s *Service) UpdateSettings(ctx context.Context, actorID uuid.UUID, retentionDays int) (Settings, error) {
	if err := s.require(ctx, actorID); err != nil {
		return Settings{}, fmt.Errorf("trash.UpdateSettings: %w", err)
	}
	if retentionDays < 0 || retentionDays > MaxRetentionDays {
		return Settings{}, fmt.Errorf("trash.UpdateSettings: %w",
			apperr.Invalid("retention_days", fmt.Sprintf("must be between 0 and %d", MaxRetentionDays)))
	}
	settings, err := s.store.SaveSettings(ctx, retentionDays, actorID)
	if err != nil {
		return Settings{}, fmt.Errorf("trash.UpdateSettings: %w", err)
	}
	s.logger.InfoContext(ctx, "recycle bin retention changed",
		slog.String("user_id", actorID.String()), slog.Int("retention_days", retentionDays))
	return settings, nil
}
