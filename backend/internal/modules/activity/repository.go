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

// SectionGuard answers for the course module, which owns sections, inside the
// transaction that adds an activity. LockLiveSection returns apperr.ErrNotFound
// unless the section of the course is live, after waiting for a change of the
// course in progress, and keeps the section from being deleted until the
// transaction ends. Sections are soft deleted, so the foreign key alone would
// let an activity into a section deleted a moment before.
type SectionGuard interface {
	LockLiveSection(ctx context.Context, tx pgx.Tx, courseID, sectionID uuid.UUID) error
}

// errNoSectionGuard reports a Repository wired without SetSectionGuard: it
// refuses to add activities rather than risk one in a deleted section.
var errNoSectionGuard = errors.New("no section guard set")

// Repository persists the activity tables. It translates driver errors into
// apperr sentinels.
type Repository struct {
	queries
	pool     *pgxpool.Pool
	registry *Registry
	sections SectionGuard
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

// SetSectionGuard sets the course module's guard, which adding an activity
// needs. The course repository asks this one about activities in turn, so one
// of them is wired after both exist. Call it before the repository is used.
func (r *Repository) SetSectionGuard(guard SectionGuard) {
	r.sections = guard
}

// inTx returns the queries of a transaction.
func (r *Repository) inTx(tx pgx.Tx) queries {
	return queries{q: sqlcdb.New(tx), tx: tx, sections: r.sections}
}

// InTx runs fn in one transaction. A nil result means it was committed. fn must
// not use anything that needs a second connection.
func (r *Repository) InTx(ctx context.Context, fn func(Querier) error) error {
	return db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		return fn(r.inTx(tx))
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
	created, err := insert(ctx, r.inTx(tx), activity, nil, nil, nil)
	return created.Activity, err
}

// UpdateInTx changes the title, summary and visibility of an activity; the other
// fields of changes are ignored. It locks the row until the transaction ends.
func (r *Repository) UpdateInTx(ctx context.Context, tx pgx.Tx, id uuid.UUID, changes Changes) (Activity, error) {
	q := r.inTx(tx)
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

// queries implements Querier on either the pool or a transaction; tx and
// sections are set in a transaction only.
type queries struct {
	q        *sqlcdb.Queries
	tx       pgx.Tx
	sections SectionGuard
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

func (s queries) LockPlacement(ctx context.Context, activityID uuid.UUID) error {
	return translate("LockPlacement", s.q.LockSectionActivities(ctx, "activity.placement:"+activityID.String()))
}

func (s queries) LockSection(ctx context.Context, sectionID uuid.UUID) error {
	return translate("LockSection", s.q.LockSectionActivities(ctx, "activity.section:"+sectionID.String()))
}

func (s queries) LockLiveSection(ctx context.Context, courseID, sectionID uuid.UUID) error {
	switch {
	case s.tx == nil:
		return errors.New("activity.LockLiveSection: requires a transaction")
	case s.sections == nil:
		return fmt.Errorf("activity.LockLiveSection: %w", errNoSectionGuard)
	}
	if err := s.sections.LockLiveSection(ctx, s.tx, courseID, sectionID); err != nil {
		return fmt.Errorf("activity.LockLiveSection: %w", err)
	}
	return nil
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

func (s queries) PlaceActivity(ctx context.Context, id, sectionID uuid.UUID, position int32) error {
	affected, err := s.q.PlaceActivityInSection(ctx,
		sqlcdb.PlaceActivityInSectionParams{ID: id, SectionID: sectionID, Position: position})
	if err == nil && affected == 0 {
		err = pgx.ErrNoRows
	}
	return translate("PlaceActivity", err)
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

// ---- text_media ----

func textMediaFrom(row sqlcdb.ActivityTextMedium) TextMedia {
	return TextMedia{ActivityID: row.ActivityID, ContentHTML: row.ContentHtml, UpdatedAt: row.UpdatedAt}
}

func (s queries) CreateTextMedia(ctx context.Context, tm TextMedia) (TextMedia, error) {
	row, err := s.q.CreateActivityTextMedia(ctx, sqlcdb.CreateActivityTextMediaParams{
		ActivityID: tm.ActivityID, ContentHtml: tm.ContentHTML,
	})
	return textMediaFrom(row), translate("CreateTextMedia", err)
}

func (s queries) GetTextMedia(ctx context.Context, activityID uuid.UUID) (TextMedia, error) {
	row, err := s.q.GetActivityTextMedia(ctx, activityID)
	return textMediaFrom(row), translate("GetTextMedia", err)
}

func (s queries) ListCourseTextMedia(ctx context.Context, courseID uuid.UUID) ([]TextMedia, error) {
	rows, err := s.q.ListCourseTextMedia(ctx, courseID)
	if err != nil {
		return nil, translate("ListCourseTextMedia", err)
	}
	out := make([]TextMedia, len(rows))
	for i, row := range rows {
		out[i] = textMediaFrom(row)
	}
	return out, nil
}

func (s queries) UpdateTextMedia(ctx context.Context, tm TextMedia) (TextMedia, error) {
	row, err := s.q.UpdateActivityTextMedia(ctx, sqlcdb.UpdateActivityTextMediaParams{
		ActivityID: tm.ActivityID, ContentHtml: tm.ContentHTML,
	})
	return textMediaFrom(row), translate("UpdateTextMedia", err)
}

// ---- folder files ----

func (s queries) LockFolder(ctx context.Context, activityID uuid.UUID) error {
	return translate("LockFolder", s.q.LockSectionActivities(ctx, "activity.folder:"+activityID.String()))
}

func (s queries) CreateFolderFile(ctx context.Context, file FolderFile) (FolderFile, error) {
	row, err := s.q.CreateFolderFile(ctx, sqlcdb.CreateFolderFileParams{
		ID: file.ID, ActivityID: file.ActivityID, StorageKey: file.StorageKey,
		OriginalFilename: file.OriginalFilename, ContentType: file.ContentType, SizeBytes: file.SizeBytes,
	})
	return FolderFile(row), translate("CreateFolderFile", err)
}

func (s queries) ListFolderFiles(ctx context.Context, activityID uuid.UUID) ([]FolderFile, error) {
	rows, err := s.q.ListFolderFiles(ctx, activityID)
	if err != nil {
		return nil, translate("ListFolderFiles", err)
	}
	out := make([]FolderFile, len(rows))
	for i, row := range rows {
		out[i] = FolderFile(row)
	}
	return out, nil
}

func (s queries) DeleteFolderFile(ctx context.Context, activityID, fileID uuid.UUID) (FolderFile, error) {
	row, err := s.q.DeleteFolderFile(ctx, sqlcdb.DeleteFolderFileParams{ID: fileID, ActivityID: activityID})
	return FolderFile(row), translate("DeleteFolderFile", err)
}

func (s queries) CloseFolderFileGap(ctx context.Context, activityID uuid.UUID, removedPosition int32) error {
	return translate("CloseFolderFileGap", s.q.CloseFolderFileGap(ctx, sqlcdb.CloseFolderFileGapParams{
		ActivityID: activityID, RemovedPosition: removedPosition,
	}))
}

func (s queries) ReorderFolderFiles(ctx context.Context, activityID uuid.UUID, fileIDs []uuid.UUID) error {
	affected, err := s.q.ReorderFolderFiles(ctx, sqlcdb.ReorderFolderFilesParams{
		ActivityID: activityID, FileIds: fileIDs,
	})
	if err == nil && affected != int64(len(fileIDs)) {
		err = apperr.ErrConflict
	}
	return translate("ReorderFolderFiles", err)
}

// ---- book chapters ----

func bookChapterFrom(row sqlcdb.ListBookChaptersRow) BookChapter {
	return BookChapter{
		ID: row.ID, ActivityID: row.ActivityID, Title: row.Title, ContentHTML: row.ContentHtml,
		IsSubchapter: row.IsSubchapter, Position: row.Position, Hidden: row.Hidden,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}

func (s queries) LockBook(ctx context.Context, activityID uuid.UUID) error {
	return translate("LockBook", s.q.LockSectionActivities(ctx, "activity.book:"+activityID.String()))
}

func (s queries) CreateBookChapter(ctx context.Context, ch BookChapter) (BookChapter, error) {
	row, err := s.q.CreateBookChapter(ctx, sqlcdb.CreateBookChapterParams{
		ID: ch.ID, ActivityID: ch.ActivityID, Title: ch.Title, ContentHtml: ch.ContentHTML,
		IsSubchapter: ch.IsSubchapter, Hidden: ch.Hidden,
	})
	return bookChapterFrom(sqlcdb.ListBookChaptersRow(row)), translate("CreateBookChapter", err)
}

func (s queries) ListBookChapters(ctx context.Context, activityID uuid.UUID) ([]BookChapter, error) {
	rows, err := s.q.ListBookChapters(ctx, activityID)
	if err != nil {
		return nil, translate("ListBookChapters", err)
	}
	out := make([]BookChapter, len(rows))
	for i, row := range rows {
		out[i] = bookChapterFrom(row)
	}
	return out, nil
}

func (s queries) LockBookChapter(ctx context.Context, activityID, chapterID uuid.UUID) (BookChapter, error) {
	row, err := s.q.LockBookChapter(ctx, sqlcdb.LockBookChapterParams{ID: chapterID, ActivityID: activityID})
	return bookChapterFrom(sqlcdb.ListBookChaptersRow(row)), translate("LockBookChapter", err)
}

func (s queries) UpdateBookChapter(ctx context.Context, ch BookChapter) (BookChapter, error) {
	row, err := s.q.UpdateBookChapter(ctx, sqlcdb.UpdateBookChapterParams{
		ID: ch.ID, ActivityID: ch.ActivityID, Title: ch.Title, ContentHtml: ch.ContentHTML,
		IsSubchapter: ch.IsSubchapter, Hidden: ch.Hidden,
	})
	return bookChapterFrom(sqlcdb.ListBookChaptersRow(row)), translate("UpdateBookChapter", err)
}

func (s queries) DeleteBookChapter(ctx context.Context, activityID, chapterID uuid.UUID) (BookChapter, error) {
	row, err := s.q.DeleteBookChapter(ctx, sqlcdb.DeleteBookChapterParams{ID: chapterID, ActivityID: activityID})
	return bookChapterFrom(sqlcdb.ListBookChaptersRow(row)), translate("DeleteBookChapter", err)
}

func (s queries) CloseBookChapterGap(ctx context.Context, activityID uuid.UUID, removedPosition int32) error {
	return translate("CloseBookChapterGap", s.q.CloseBookChapterGap(ctx, sqlcdb.CloseBookChapterGapParams{
		ActivityID: activityID, RemovedPosition: removedPosition,
	}))
}

func (s queries) ReorderBookChapters(ctx context.Context, activityID uuid.UUID, chapterIDs []uuid.UUID) error {
	affected, err := s.q.ReorderBookChapters(ctx, sqlcdb.ReorderBookChaptersParams{
		ActivityID: activityID, ChapterIds: chapterIDs,
	})
	if err == nil && affected != int64(len(chapterIDs)) {
		err = apperr.ErrConflict
	}
	return translate("ReorderBookChapters", err)
}

// ---- safe inline course media ----

func (s queries) CreateCourseMedia(ctx context.Context, media CourseMedia) (CourseMedia, error) {
	row, err := s.q.CreateCourseMedia(ctx, sqlcdb.CreateCourseMediaParams{
		ID: media.ID, CourseID: media.CourseID, Filename: media.Filename, StorageKey: media.StorageKey,
		ContentType: media.ContentType, SizeBytes: media.SizeBytes, Width: media.Width, Height: media.Height,
		UploadedBy: media.UploadedBy,
	})
	return CourseMedia(row), translate("CreateCourseMedia", err)
}

func (s queries) GetCourseMediaByFilename(ctx context.Context, filename string) (CourseMedia, error) {
	row, err := s.q.GetCourseMediaByFilename(ctx, filename)
	return CourseMedia(row), translate("GetCourseMediaByFilename", err)
}

func (s queries) DeleteCourseMedia(ctx context.Context, id uuid.UUID) (string, error) {
	key, err := s.q.DeleteCourseMedia(ctx, id)
	return key, translate("DeleteCourseMedia", err)
}

// ReferencedStorageKeys implements worker.KeyReporter for file resources,
// folder files, and inline course media.
func (s queries) ReferencedStorageKeys(ctx context.Context) ([]string, error) {
	keys, err := s.q.ListReferencedActivityStorageKeys(ctx)
	if err != nil {
		return nil, fmt.Errorf("activity.ReferencedStorageKeys: %w", err)
	}
	return keys, nil
}
