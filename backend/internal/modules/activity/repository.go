package activity

import (
	"context"
	"errors"
	"fmt"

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

// Repository persists the activity tables. It translates driver errors into
// apperr sentinels.
type Repository struct {
	queries
	pool     *pgxpool.Pool
	registry *Registry
}

var _ Store = (*Repository)(nil)

// NewRepository creates a Repository on pool using DefaultRegistry.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return NewRepositoryWithRegistry(pool, DefaultRegistry())
}

// NewRepositoryWithRegistry creates a Repository validated against registry.
func NewRepositoryWithRegistry(pool *pgxpool.Pool, registry *Registry) *Repository {
	if registry == nil {
		registry = DefaultRegistry()
	}
	return &Repository{queries: queries{q: sqlcdb.New(pool)}, pool: pool, registry: registry}
}

func (r *Repository) activeRegistry() *Registry {
	if r == nil || r.registry == nil {
		return DefaultRegistry()
	}
	return r.registry
}

// InTx runs fn in one transaction. A nil result means it was committed. fn must
// not use anything that needs a second connection.
func (r *Repository) InTx(ctx context.Context, fn func(Querier) error) error {
	return db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		return fn(queries{q: sqlcdb.New(tx)})
	})
}

// The methods below are for other modules, which work in their own transaction
// and must not touch the activities table themselves.

// HasActiveActivities reports whether a section holds activities that were not
// deleted.
func (r *Repository) HasActiveActivities(ctx context.Context, tx pgx.Tx, sectionID uuid.UUID) (bool, error) {
	found, err := sqlcdb.New(tx).HasActiveSectionActivities(ctx, sectionID)
	return found, translate("HasActiveActivities", err)
}

// SectionActivityIDs lists every activity of a section, deleted ones included,
// whose student work other modules keep.
func (r *Repository) SectionActivityIDs(ctx context.Context, tx pgx.Tx, sectionID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := sqlcdb.New(tx).ListSectionActivityIDs(ctx, sectionID)
	return ids, translate("SectionActivityIDs", err)
}

// CreateInTx validates an activity and appends it to its section. The caller
// checks the permission and that the section exists, writes the detail rows in
// the same transaction and announces the activity after committing.
func (r *Repository) CreateInTx(ctx context.Context, tx pgx.Tx, activity Activity) (Activity, error) {
	if !r.activeRegistry().IsKindAvailable(activity.Kind) {
		return Activity{}, apperr.Invalid("kind", "activity kind is not registered or available")
	}
	activity, err := normalizeActivity(activity)
	if err != nil {
		return Activity{}, err
	}
	created, err := insert(ctx, queries{q: sqlcdb.New(tx)}, activity, nil, nil)
	return created.Activity, err
}

// UpdateInTx changes the title, summary and visibility of an activity; the other
// fields of changes are ignored. It locks the row until the transaction ends.
func (r *Repository) UpdateInTx(ctx context.Context, tx pgx.Tx, id uuid.UUID, changes Changes) (Activity, error) {
	q := queries{q: sqlcdb.New(tx)}
	activity, err := q.LockActivity(ctx, id)
	if err != nil {
		return Activity{}, err
	}
	apply(&activity.Title, changes.Title)
	apply(&activity.Summary, changes.Summary)
	apply(&activity.IsVisible, changes.IsVisible)
	if activity, err = normalizeActivity(activity); err != nil {
		return Activity{}, err
	}
	return q.UpdateActivity(ctx, activity)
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
		return fmt.Errorf("activity.%s: %w", operation, apperr.ErrNotFound)
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case uniqueViolation, deadlockDetected:
			return fmt.Errorf("activity.%s: %w: %w", operation, apperr.ErrConflict, err)
		case foreignKeyViolation:
			// The course or section was removed while the request was running.
			return fmt.Errorf("activity.%s: %w: %w", operation, apperr.ErrNotFound, err)
		}
	}
	return fmt.Errorf("activity.%s: %w", operation, err)
}

func (s queries) GetActivity(ctx context.Context, id uuid.UUID) (Activity, error) {
	row, err := s.q.GetActivity(ctx, id)
	return Activity(row), translate("GetActivity", err)
}

func (s queries) LockActivity(ctx context.Context, id uuid.UUID) (Activity, error) {
	row, err := s.q.LockActivity(ctx, id)
	return Activity(row), translate("LockActivity", err)
}

func (s queries) GetActivityCourseID(ctx context.Context, activityID uuid.UUID) (uuid.UUID, error) {
	id, err := s.q.GetActivityCourseID(ctx, activityID)
	return id, translate("GetActivityCourseID", err)
}

func (s queries) ListCourseActivities(ctx context.Context, courseID uuid.UUID) ([]Activity, error) {
	rows, err := s.q.ListCourseActivities(ctx, courseID)
	if err != nil {
		return nil, translate("ListCourseActivities", err)
	}
	activities := make([]Activity, len(rows))
	for i, row := range rows {
		activities[i] = Activity(row)
	}
	return activities, nil
}

func (s queries) ListSectionActivities(ctx context.Context, sectionID uuid.UUID) ([]Activity, error) {
	rows, err := s.q.ListSectionActivities(ctx, sectionID)
	if err != nil {
		return nil, translate("ListSectionActivities", err)
	}
	activities := make([]Activity, len(rows))
	for i, row := range rows {
		activities[i] = Activity(row)
	}
	return activities, nil
}

func resourceFrom(row sqlcdb.ActivityResource) Resource {
	return Resource{
		ActivityID: row.ActivityID, Type: row.ResourceType, ExternalURL: row.ExternalUrl,
		StorageKey: row.StorageKey, FileName: row.FileName, MimeType: row.MimeType,
		FileSize: row.FileSize, UpdatedAt: row.UpdatedAt,
	}
}

func pageFrom(row sqlcdb.ActivityPage) Page {
	return Page{ActivityID: row.ActivityID, Format: row.ContentFormat, Body: row.Body, UpdatedAt: row.UpdatedAt}
}

func (s queries) ListCourseResources(ctx context.Context, courseID uuid.UUID) ([]Resource, error) {
	rows, err := s.q.ListCourseResources(ctx, courseID)
	if err != nil {
		return nil, translate("ListCourseResources", err)
	}
	resources := make([]Resource, len(rows))
	for i, row := range rows {
		resources[i] = resourceFrom(row)
	}
	return resources, nil
}

func (s queries) GetResource(ctx context.Context, activityID uuid.UUID) (Resource, error) {
	row, err := s.q.GetActivityResource(ctx, activityID)
	return resourceFrom(row), translate("GetResource", err)
}

func (s queries) GetPage(ctx context.Context, activityID uuid.UUID) (Page, error) {
	row, err := s.q.GetActivityPage(ctx, activityID)
	return pageFrom(row), translate("GetPage", err)
}

func (s queries) LockSection(ctx context.Context, sectionID uuid.UUID) error {
	return translate("LockSection", s.q.LockSectionActivities(ctx, "activity.section:"+sectionID.String()))
}

func (s queries) CreateActivity(ctx context.Context, activity Activity) (Activity, error) {
	row, err := s.q.CreateActivity(ctx, sqlcdb.CreateActivityParams{
		ID: activity.ID, CourseID: activity.CourseID, SectionID: activity.SectionID, Kind: activity.Kind,
		Title: activity.Title, Summary: activity.Summary, IsVisible: activity.IsVisible, CreatedBy: activity.CreatedBy,
	})
	return Activity(row), translate("CreateActivity", err)
}

func (s queries) CreateResource(ctx context.Context, resource Resource) (Resource, error) {
	row, err := s.q.CreateActivityResource(ctx, sqlcdb.CreateActivityResourceParams{
		ActivityID: resource.ActivityID, ResourceType: resource.Type, ExternalUrl: resource.ExternalURL,
		StorageKey: resource.StorageKey, FileName: resource.FileName, MimeType: resource.MimeType,
		FileSize: resource.FileSize,
	})
	return resourceFrom(row), translate("CreateResource", err)
}

func (s queries) CreatePage(ctx context.Context, page Page) (Page, error) {
	row, err := s.q.CreateActivityPage(ctx, sqlcdb.CreateActivityPageParams{
		ActivityID: page.ActivityID, ContentFormat: page.Format, Body: page.Body,
	})
	return pageFrom(row), translate("CreatePage", err)
}

func (s queries) UpdateActivity(ctx context.Context, activity Activity) (Activity, error) {
	row, err := s.q.UpdateActivity(ctx, sqlcdb.UpdateActivityParams{
		ID: activity.ID, Title: activity.Title, Summary: activity.Summary, IsVisible: activity.IsVisible,
	})
	return Activity(row), translate("UpdateActivity", err)
}

func (s queries) UpdateResourceURL(ctx context.Context, activityID uuid.UUID, externalURL string) (Resource, error) {
	row, err := s.q.UpdateActivityResourceURL(ctx, sqlcdb.UpdateActivityResourceURLParams{
		ActivityID: activityID, ExternalUrl: &externalURL,
	})
	return resourceFrom(row), translate("UpdateResourceURL", err)
}

func (s queries) UpdatePage(ctx context.Context, page Page) (Page, error) {
	row, err := s.q.UpdateActivityPage(ctx, sqlcdb.UpdateActivityPageParams{
		ActivityID: page.ActivityID, ContentFormat: page.Format, Body: page.Body,
	})
	return pageFrom(row), translate("UpdatePage", err)
}

func (s queries) SoftDeleteActivity(ctx context.Context, id uuid.UUID) error {
	affected, err := s.q.SoftDeleteActivity(ctx, id)
	if err == nil && affected == 0 {
		err = pgx.ErrNoRows
	}
	return translate("SoftDeleteActivity", err)
}

func (s queries) CloseActivityGap(ctx context.Context, sectionID uuid.UUID, removedPosition int32) error {
	return translate("CloseActivityGap", s.q.CloseActivityGap(ctx,
		sqlcdb.CloseActivityGapParams{SectionID: sectionID, RemovedPosition: removedPosition}))
}

func (s queries) ReorderActivities(ctx context.Context, sectionID uuid.UUID, activityIDs []uuid.UUID) error {
	affected, err := s.q.ReorderActivities(ctx,
		sqlcdb.ReorderActivitiesParams{SectionID: sectionID, ActivityIds: activityIDs})
	if err == nil && affected != int64(len(activityIDs)) {
		err = apperr.ErrConflict
	}
	return translate("ReorderActivities", err)
}

func (s queries) ListStarredActivityModules(ctx context.Context, userID uuid.UUID) ([]string, error) {
	rows, err := s.q.ListStarredActivityModules(ctx, userID)
	if err != nil {
		return nil, translate("ListStarredActivityModules", err)
	}
	return rows, nil
}

func (s queries) StarActivityModule(ctx context.Context, userID uuid.UUID, moduleType string) error {
	return translate("StarActivityModule", s.q.StarActivityModule(ctx, sqlcdb.StarActivityModuleParams{
		UserID: userID, ModuleType: moduleType,
	}))
}

func (s queries) UnstarActivityModule(ctx context.Context, userID uuid.UUID, moduleType string) error {
	return translate("UnstarActivityModule", s.q.UnstarActivityModule(ctx, sqlcdb.UnstarActivityModuleParams{
		UserID: userID, ModuleType: moduleType,
	}))
}
