package forum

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

// ActivityWriter writes the activity row of a forum inside the transaction of
// this module. The activity module implements it through an adapter.
type ActivityWriter interface {
	CreateActivity(ctx context.Context, tx pgx.Tx, activity Activity) (Activity, error)
	UpdateActivity(ctx context.Context, tx pgx.Tx, id uuid.UUID, changes ActivityChanges) (Activity, error)
}

// Repository backs Store with sqlc queries on PostgreSQL.
type Repository struct {
	queries

	pool       *pgxpool.Pool
	activities ActivityWriter
}

var _ Store = (*Repository)(nil)

// NewRepository creates a Repository on pool.
func NewRepository(pool *pgxpool.Pool, activities ActivityWriter) *Repository {
	return &Repository{queries: queries{q: sqlcdb.New(pool)}, pool: pool, activities: activities}
}

// InTx implements Store.
func (r *Repository) InTx(ctx context.Context, fn func(Querier) error) error {
	return db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		return fn(queries{q: sqlcdb.New(tx)})
	})
}

// CreateForum implements Store.
func (r *Repository) CreateForum(ctx context.Context, activity Activity, settings Settings) (Activity, Settings, error) {
	err := db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		// The activity module reports its own domain errors, which pass through.
		created, txErr := r.activities.CreateActivity(ctx, tx, activity)
		if txErr != nil {
			return txErr
		}
		activity = created
		row, txErr := sqlcdb.New(tx).CreateForumSettings(ctx, sqlcdb.CreateForumSettingsParams{
			ActivityID: created.ID, ForumType: settings.Type, AllowStudentThreads: settings.AllowStudentThreads,
		})
		if txErr != nil {
			return translate("CreateForum", txErr)
		}
		settings = Settings{
			ActivityID: row.ActivityID, Type: row.ForumType, AllowStudentThreads: row.AllowStudentThreads,
			CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		}
		return nil
	})
	if err != nil {
		return Activity{}, Settings{}, err
	}
	return activity, settings, nil
}

// UpdateForum implements Store.
func (r *Repository) UpdateForum(ctx context.Context, id uuid.UUID, changes ForumChanges) (Activity, Settings, error) {
	var activity Activity
	var settings Settings
	err := db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		// Locks the activity row, which serializes concurrent updates.
		updated, txErr := r.activities.UpdateActivity(ctx, tx, id, changes.ActivityChanges)
		if txErr != nil {
			return txErr
		}
		activity = updated
		q := queries{q: sqlcdb.New(tx)}
		current, txErr := q.GetSettings(ctx, id)
		if txErr != nil {
			return txErr
		}
		if changes.Type != nil {
			current.Type = *changes.Type
		}
		if changes.AllowStudentThreads != nil {
			current.AllowStudentThreads = *changes.AllowStudentThreads
		}
		row, txErr := q.q.UpdateForumSettings(ctx, sqlcdb.UpdateForumSettingsParams{
			ActivityID: id, ForumType: current.Type, AllowStudentThreads: current.AllowStudentThreads,
		})
		if txErr != nil {
			return translate("UpdateForum", txErr)
		}
		settings = Settings{
			ActivityID: row.ActivityID, Type: row.ForumType, AllowStudentThreads: row.AllowStudentThreads,
			CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
		}
		return nil
	})
	if err != nil {
		return Activity{}, Settings{}, err
	}
	return activity, settings, nil
}

// HaveThreads reports whether any of the activities holds a discussion. It is
// for other modules, which ask inside their own transaction and must not read
// the threads themselves.
func (r *Repository) HaveThreads(ctx context.Context, tx pgx.Tx, activityIDs []uuid.UUID) (bool, error) {
	found, err := sqlcdb.New(tx).ForumThreadsExist(ctx, activityIDs)
	return found, translate("HaveThreads", err)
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
		return fmt.Errorf("forum.%s: %w", operation, apperr.ErrNotFound)
	}
	return fmt.Errorf("forum.%s: %w", operation, err)
}

// GetSettings implements Store.
func (s queries) GetSettings(ctx context.Context, forumID uuid.UUID) (Settings, error) {
	row, err := s.q.GetForumSettings(ctx, forumID)
	if err != nil {
		return Settings{}, translate("GetSettings", err)
	}
	return Settings{
		ActivityID: row.ActivityID, Type: row.ForumType, AllowStudentThreads: row.AllowStudentThreads,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}, nil
}

// The thread queries return identical row shapes, so they all convert to one.
func toThread(row sqlcdb.GetForumThreadRow) Thread {
	return Thread{
		ID: row.ID, ActivityID: row.ActivityID, AuthorID: row.AuthorID, Title: row.Title,
		BodyHTML: row.BodyHtml, Pinned: row.Pinned, Locked: row.Locked, ReplyCount: row.ReplyCount,
		LastActivityAt: row.LastActivityAt.UTC(), CreatedAt: row.CreatedAt.UTC(), UpdatedAt: row.UpdatedAt.UTC(),
		GroupID: row.GroupID,
	}
}

// The reply queries do too.
func toPost(row sqlcdb.GetForumPostRow) Post {
	return Post{
		ID: row.ID, ThreadID: row.ThreadID, ParentPostID: row.ParentPostID, AuthorID: row.AuthorID,
		BodyHTML: row.BodyHtml, CreatedAt: row.CreatedAt.UTC(), UpdatedAt: row.UpdatedAt.UTC(),
		DeletedAt: row.DeletedAt,
	}
}

func (s queries) CreateThread(ctx context.Context, thread Thread) (Thread, error) {
	row, err := s.q.CreateForumThread(ctx, sqlcdb.CreateForumThreadParams{
		ID: thread.ID, ActivityID: thread.ActivityID, AuthorID: thread.AuthorID, Title: thread.Title,
		BodyHtml: thread.BodyHTML, Pinned: thread.Pinned, Locked: thread.Locked, GroupID: thread.GroupID,
	})
	if err != nil {
		return Thread{}, translate("CreateThread", err)
	}
	return toThread(sqlcdb.GetForumThreadRow(row)), nil
}

func (s queries) GetThread(ctx context.Context, id uuid.UUID) (Thread, error) {
	row, err := s.q.GetForumThread(ctx, id)
	if err != nil {
		return Thread{}, translate("GetThread", err)
	}
	return toThread(row), nil
}

func (s queries) LockThread(ctx context.Context, id uuid.UUID) (Thread, error) {
	row, err := s.q.LockForumThread(ctx, id)
	if err != nil {
		return Thread{}, translate("LockThread", err)
	}
	return toThread(sqlcdb.GetForumThreadRow(row)), nil
}

func (s queries) ListThreads(ctx context.Context, forumID uuid.UUID, filter ThreadFilter, page Page) ([]Thread, int64, error) {
	visible := filter.VisibleGroupIDs
	if visible == nil {
		visible = []uuid.UUID{}
	}
	total, err := s.q.CountForumThreads(ctx, sqlcdb.CountForumThreadsParams{
		ActivityID: forumID, GroupID: filter.GroupID, RestrictToGroups: filter.Restrict, VisibleGroupIds: visible,
	})
	if err != nil {
		return nil, 0, translate("ListThreads", err)
	}
	rows, err := s.q.ListForumThreads(ctx, sqlcdb.ListForumThreadsParams{
		ActivityID: forumID, GroupID: filter.GroupID, RestrictToGroups: filter.Restrict, VisibleGroupIds: visible,
		PageLimit: int32(page.Limit), PageOffset: int32(page.Offset), //nolint:gosec // bounded by normalize
	})
	if err != nil {
		return nil, 0, translate("ListThreads", err)
	}
	threads := make([]Thread, len(rows))
	for i, row := range rows {
		threads[i] = toThread(sqlcdb.GetForumThreadRow(row))
	}
	return threads, total, nil
}

func (s queries) UpdateThread(ctx context.Context, thread Thread) (Thread, error) {
	row, err := s.q.UpdateForumThread(ctx, sqlcdb.UpdateForumThreadParams{
		ID: thread.ID, Title: thread.Title, BodyHtml: thread.BodyHTML, Pinned: thread.Pinned, Locked: thread.Locked,
	})
	if err != nil {
		return Thread{}, translate("UpdateThread", err)
	}
	return toThread(sqlcdb.GetForumThreadRow(row)), nil
}

func (s queries) DeleteThread(ctx context.Context, id uuid.UUID) error {
	return translate("DeleteThread", s.q.SoftDeleteForumThread(ctx, id))
}

func (s queries) RefreshThreadStats(ctx context.Context, threadID uuid.UUID) error {
	return translate("RefreshThreadStats", s.q.RefreshForumThreadStats(ctx, threadID))
}

func (s queries) CreatePost(ctx context.Context, post Post) (Post, error) {
	row, err := s.q.CreateForumPost(ctx, sqlcdb.CreateForumPostParams{
		ID: post.ID, ThreadID: post.ThreadID, ParentPostID: post.ParentPostID,
		AuthorID: post.AuthorID, BodyHtml: post.BodyHTML,
	})
	if err != nil {
		return Post{}, translate("CreatePost", err)
	}
	return toPost(sqlcdb.GetForumPostRow(row)), nil
}

func (s queries) GetPost(ctx context.Context, id uuid.UUID) (Post, error) {
	row, err := s.q.GetForumPost(ctx, id)
	if err != nil {
		return Post{}, translate("GetPost", err)
	}
	return toPost(row), nil
}

func (s queries) ListPosts(ctx context.Context, threadID uuid.UUID, page Page) ([]Post, int64, error) {
	total, err := s.q.CountForumPosts(ctx, threadID)
	if err != nil {
		return nil, 0, translate("ListPosts", err)
	}
	rows, err := s.q.ListForumPosts(ctx, sqlcdb.ListForumPostsParams{
		ThreadID: threadID, PageLimit: int32(page.Limit), PageOffset: int32(page.Offset), //nolint:gosec // bounded by normalize
	})
	if err != nil {
		return nil, 0, translate("ListPosts", err)
	}
	posts := make([]Post, len(rows))
	for i, row := range rows {
		posts[i] = toPost(sqlcdb.GetForumPostRow(row))
	}
	return posts, total, nil
}

func (s queries) UpdatePost(ctx context.Context, id uuid.UUID, bodyHTML string) (Post, error) {
	row, err := s.q.UpdateForumPost(ctx, sqlcdb.UpdateForumPostParams{ID: id, BodyHtml: bodyHTML})
	if err != nil {
		return Post{}, translate("UpdatePost", err)
	}
	return toPost(sqlcdb.GetForumPostRow(row)), nil
}

func (s queries) DeletePost(ctx context.Context, id uuid.UUID) error {
	return translate("DeletePost", s.q.SoftDeleteForumPost(ctx, id))
}
