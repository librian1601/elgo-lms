package wiki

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

// Repository stores wikis, pages, and page versions in PostgreSQL.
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
	return fmt.Errorf("wiki.%s: %w", op, err)
}

func (r reader) GetSettings(ctx context.Context, activityID uuid.UUID) (Settings, error) {
	row, err := r.queries.GetWikiSettings(ctx, activityID)
	if err != nil {
		return Settings{}, notFound("GetSettings", err)
	}
	return toSettings(row), nil
}

func (r reader) ListPages(ctx context.Context, activityID uuid.UUID) ([]Page, error) {
	rows, err := r.queries.ListWikiPages(ctx, activityID)
	if err != nil {
		return nil, fmt.Errorf("wiki.ListPages: %w", err)
	}
	pages := make([]Page, len(rows))
	for i, row := range rows {
		pages[i] = toPage(row)
	}
	return pages, nil
}

func (r reader) CountPages(ctx context.Context, activityID uuid.UUID) (int, error) {
	count, err := r.queries.CountWikiPages(ctx, activityID)
	if err != nil {
		return 0, fmt.Errorf("wiki.CountPages: %w", err)
	}
	return int(count), nil
}

func (r reader) GetPage(ctx context.Context, activityID, pageID uuid.UUID) (Page, error) {
	row, err := r.queries.GetWikiPage(ctx, sqlcdb.GetWikiPageParams{
		ID: pageID, ActivityID: activityID,
	})
	if err != nil {
		return Page{}, notFound("GetPage", err)
	}
	return toPage(row), nil
}

func (r reader) ListPageVersions(ctx context.Context, pageID uuid.UUID) ([]PageVersion, error) {
	rows, err := r.queries.ListWikiPageVersions(ctx, pageID)
	if err != nil {
		return nil, fmt.Errorf("wiki.ListPageVersions: %w", err)
	}
	versions := make([]PageVersion, len(rows))
	for i, row := range rows {
		versions[i] = PageVersion{
			ID:            row.ID,
			PageID:        row.PageID,
			VersionNumber: int(row.VersionNumber),
			EditSummary:   row.EditSummary,
			AuthorID:      row.AuthorID,
			ContentLength: int(row.ContentLength),
			CreatedAt:     row.CreatedAt.UTC(),
		}
	}
	return versions, nil
}

func (r reader) GetPageVersion(ctx context.Context, pageID uuid.UUID, versionNumber int) (PageVersion, error) {
	row, err := r.queries.GetWikiPageVersion(ctx, sqlcdb.GetWikiPageVersionParams{
		PageID: pageID, VersionNumber: int32(versionNumber), // #nosec G115 -- version numbers are small positive ints
	})
	if err != nil {
		return PageVersion{}, notFound("GetPageVersion", err)
	}
	return toVersion(row), nil
}

func (t *transaction) CreateActivity(ctx context.Context, activity Activity) (Activity, error) {
	return t.activities.CreateActivity(ctx, t.tx, activity)
}

func (t *transaction) UpdateActivity(ctx context.Context, id uuid.UUID, changes ActivityChanges) (Activity, error) {
	return t.activities.UpdateActivity(ctx, t.tx, id, changes)
}

func (t *transaction) CreateSettings(ctx context.Context, settings Settings) (Settings, error) {
	row, err := t.queries.CreateWikiSettings(ctx, sqlcdb.CreateWikiSettingsParams{
		ActivityID:     settings.ActivityID,
		FirstPageTitle: settings.FirstPageTitle,
		Locked:         settings.Locked,
	})
	if err != nil {
		return Settings{}, fmt.Errorf("wiki.CreateSettings: %w", err)
	}
	return toSettings(row), nil
}

func (t *transaction) LockSettings(ctx context.Context, activityID uuid.UUID) (Settings, error) {
	row, err := t.queries.LockWikiSettings(ctx, activityID)
	if err != nil {
		return Settings{}, notFound("LockSettings", err)
	}
	return toSettings(row), nil
}

func (t *transaction) ShareSettings(ctx context.Context, activityID uuid.UUID) (Settings, error) {
	row, err := t.queries.ShareWikiSettings(ctx, activityID)
	if err != nil {
		return Settings{}, notFound("ShareSettings", err)
	}
	return toSettings(row), nil
}

func (t *transaction) UpdateSettings(ctx context.Context, settings Settings) (Settings, error) {
	row, err := t.queries.UpdateWikiSettings(ctx, sqlcdb.UpdateWikiSettingsParams{
		ActivityID:     settings.ActivityID,
		FirstPageTitle: settings.FirstPageTitle,
		Locked:         settings.Locked,
	})
	if err != nil {
		return Settings{}, notFound("UpdateSettings", err)
	}
	return toSettings(row), nil
}

func (t *transaction) LockPage(ctx context.Context, activityID, pageID uuid.UUID) (Page, error) {
	row, err := t.queries.LockWikiPage(ctx, sqlcdb.LockWikiPageParams{
		ID: pageID, ActivityID: activityID,
	})
	if err != nil {
		return Page{}, notFound("LockPage", err)
	}
	return toPage(row), nil
}

func (t *transaction) SlugTaken(ctx context.Context, activityID uuid.UUID, slug string, except uuid.UUID) (bool, error) {
	taken, err := t.queries.WikiSlugTaken(ctx, sqlcdb.WikiSlugTakenParams{
		ActivityID: activityID, Slug: slug, ExceptID: except,
	})
	if err != nil {
		return false, fmt.Errorf("wiki.SlugTaken: %w", err)
	}
	return taken, nil
}

func (t *transaction) CreatePage(ctx context.Context, page Page) (Page, error) {
	row, err := t.queries.CreateWikiPage(ctx, sqlcdb.CreateWikiPageParams{
		ID:                   page.ID,
		ActivityID:           page.ActivityID,
		Slug:                 page.Slug,
		Title:                page.Title,
		IsHome:               page.IsHome,
		CurrentVersionNumber: int32(page.CurrentVersionNumber), // #nosec G115 -- starts at 1
		Locked:               page.Locked,
		CreatedBy:            page.CreatedBy,
	})
	if err != nil {
		return Page{}, fmt.Errorf("wiki.CreatePage: %w", err)
	}
	return toPage(row), nil
}

func (t *transaction) UpdatePageVersion(ctx context.Context, activityID, pageID uuid.UUID, title string, versionNumber int) (Page, error) {
	row, err := t.queries.UpdateWikiPageVersion(ctx, sqlcdb.UpdateWikiPageVersionParams{
		ID:                   pageID,
		ActivityID:           activityID,
		Title:                title,
		CurrentVersionNumber: int32(versionNumber), // #nosec G115 -- monotonic positive int
	})
	if err != nil {
		return Page{}, notFound("UpdatePageVersion", err)
	}
	return toPage(row), nil
}

func (t *transaction) SetPageLocked(ctx context.Context, activityID, pageID uuid.UUID, locked bool) (Page, error) {
	row, err := t.queries.SetWikiPageLocked(ctx, sqlcdb.SetWikiPageLockedParams{
		ID: pageID, ActivityID: activityID, Locked: locked,
	})
	if err != nil {
		return Page{}, notFound("SetPageLocked", err)
	}
	return toPage(row), nil
}

func (t *transaction) DeletePage(ctx context.Context, activityID, pageID uuid.UUID) error {
	deleted, err := t.queries.DeleteWikiPage(ctx, sqlcdb.DeleteWikiPageParams{
		ID: pageID, ActivityID: activityID,
	})
	if err != nil {
		return fmt.Errorf("wiki.DeletePage: %w", err)
	}
	if deleted == 0 {
		return apperr.ErrNotFound
	}
	return nil
}

func (t *transaction) CreatePageVersion(ctx context.Context, version PageVersion) (PageVersion, error) {
	row, err := t.queries.CreateWikiPageVersion(ctx, sqlcdb.CreateWikiPageVersionParams{
		ID:            version.ID,
		PageID:        version.PageID,
		VersionNumber: int32(version.VersionNumber), // #nosec G115 -- positive version counter
		ContentHtml:   version.ContentHTML,
		EditSummary:   version.EditSummary,
		AuthorID:      version.AuthorID,
	})
	if err != nil {
		return PageVersion{}, fmt.Errorf("wiki.CreatePageVersion: %w", err)
	}
	return toVersion(row), nil
}

func toSettings(row sqlcdb.WikiSetting) Settings {
	return Settings{
		ActivityID:     row.ActivityID,
		FirstPageTitle: row.FirstPageTitle,
		Locked:         row.Locked,
	}
}

func toPage(row sqlcdb.WikiPage) Page {
	return Page{
		ID:                   row.ID,
		ActivityID:           row.ActivityID,
		Slug:                 row.Slug,
		Title:                row.Title,
		IsHome:               row.IsHome,
		CurrentVersionNumber: int(row.CurrentVersionNumber),
		Locked:               row.Locked,
		CreatedBy:            row.CreatedBy,
		CreatedAt:            row.CreatedAt.UTC(),
		UpdatedAt:            row.UpdatedAt.UTC(),
	}
}

func toVersion(row sqlcdb.WikiPageVersion) PageVersion {
	return PageVersion{
		ID:            row.ID,
		PageID:        row.PageID,
		VersionNumber: int(row.VersionNumber),
		ContentHTML:   row.ContentHtml,
		EditSummary:   row.EditSummary,
		AuthorID:      row.AuthorID,
		ContentLength: len([]rune(row.ContentHtml)),
		CreatedAt:     row.CreatedAt.UTC(),
	}
}
