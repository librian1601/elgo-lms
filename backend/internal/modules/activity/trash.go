package activity

// The recycle bin (modules/trash) lists, restores and purges deleted
// activities through the methods of this file. Unlike the rest of the module
// they reach deleted rows; the recycle bin checks the permission.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// CodeParentDeleted is the conflict of restoring an activity whose section or
// course is deleted itself.
const CodeParentDeleted = "parent_deleted"

// DeletedActivity is one row of the recycle bin.
type DeletedActivity struct {
	ID        uuid.UUID
	CourseID  uuid.UUID
	SectionID uuid.UUID
	Kind      string
	Title     string
	DeletedAt time.Time
}

// ScopedActivity is an activity, deleted or not, that a purge removes.
type ScopedActivity struct {
	ID        uuid.UUID
	CourseID  uuid.UUID
	SectionID uuid.UUID
	Kind      string
}

// StoredFile is a stored object of the module and what it belongs to. The
// inline media of a course belong to no activity: ActivityID and SectionID are
// uuid.Nil.
type StoredFile struct {
	Key        string
	Size       int64
	CourseID   uuid.UUID
	SectionID  uuid.UUID
	ActivityID uuid.UUID
}

// RestoreDeleted brings a deleted activity back, at the end of its section, and
// announces it, so that the gradebook takes its grades back. The caller checks
// the permission. It returns apperr.ErrNotFound unless the activity is deleted,
// and a ConflictError CodeParentDeleted while its section or course is.
func (s *Service) RestoreDeleted(ctx context.Context, actorID, activityID uuid.UUID) error {
	deleted, err := s.store.GetDeletedActivity(ctx, activityID)
	if err != nil {
		return fmt.Errorf("activity.RestoreDeleted: %w", err)
	}
	var restored Activity
	err = s.store.InTx(ctx, func(q Querier) error {
		// The order of an insert: the section's activities, then the course.
		if txErr := q.LockSection(ctx, deleted.SectionID); txErr != nil {
			return txErr
		}
		if txErr := q.LockLiveSection(ctx, deleted.CourseID, deleted.SectionID); txErr != nil {
			if errors.Is(txErr, apperr.ErrNotFound) {
				return apperr.Conflict(CodeParentDeleted,
					"the section or course of the activity is deleted; restore it first")
			}
			return txErr
		}
		// Still deleted: a concurrent restore or purge may have won.
		if _, txErr := q.LockDeletedActivity(ctx, activityID); txErr != nil {
			return txErr
		}
		var txErr error
		restored, txErr = q.RestoreActivity(ctx, activityID, deleted.SectionID)
		return txErr
	})
	if err != nil {
		return fmt.Errorf("activity.RestoreDeleted: %w", err)
	}
	s.publish(ctx, ActivityRestored{s.change(restored, actorID)})
	return nil
}

func (s queries) GetDeletedActivity(ctx context.Context, id uuid.UUID) (Activity, error) {
	row, err := s.q.GetDeletedActivity(ctx, id)
	return Activity(row), translate("GetDeletedActivity", err)
}

func (s queries) LockDeletedActivity(ctx context.Context, id uuid.UUID) (Activity, error) {
	row, err := s.q.LockDeletedActivity(ctx, id)
	return Activity(row), translate("LockDeletedActivity", err)
}

func (s queries) RestoreActivity(ctx context.Context, id, sectionID uuid.UUID) (Activity, error) {
	row, err := s.q.RestoreActivity(ctx, sqlcdb.RestoreActivityParams{ID: id, SectionID: sectionID})
	return Activity(row), translate("RestoreActivity", err)
}

// ListDeletedActivities returns the deleted activities whose title matches
// pattern (an ILIKE pattern, "" for all), most recently deleted first.
func (r *Repository) ListDeletedActivities(ctx context.Context, tx pgx.Tx, pattern string, limit, offset int32) ([]DeletedActivity, error) {
	rows, err := sqlcdb.New(tx).ListDeletedActivities(ctx, sqlcdb.ListDeletedActivitiesParams{
		SearchPattern: pattern, PageLimit: limit, PageOffset: offset,
	})
	if err != nil {
		return nil, translate("ListDeletedActivities", err)
	}
	found := make([]DeletedActivity, len(rows))
	for i, row := range rows {
		found[i] = DeletedActivity(row)
	}
	return found, nil
}

// CountDeletedActivities counts what ListDeletedActivities lists.
func (r *Repository) CountDeletedActivities(ctx context.Context, tx pgx.Tx, pattern string) (int64, error) {
	n, err := sqlcdb.New(tx).CountDeletedActivities(ctx, pattern)
	return n, translate("CountDeletedActivities", err)
}

// ListActivitiesDeletedBefore returns up to limit activities deleted before
// cutoff, oldest first.
func (r *Repository) ListActivitiesDeletedBefore(ctx context.Context, tx pgx.Tx, cutoff time.Time, limit int32) ([]uuid.UUID, error) {
	ids, err := sqlcdb.New(tx).ListActivitiesDeletedBefore(ctx, sqlcdb.ListActivitiesDeletedBeforeParams{Before: cutoff, PageLimit: limit})
	return ids, translate("ListActivitiesDeletedBefore", err)
}

// LockDeletedInTx locks a deleted activity until tx ends. It returns
// apperr.ErrNotFound unless the activity exists and is deleted.
func (r *Repository) LockDeletedInTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) (Activity, error) {
	row, err := sqlcdb.New(tx).LockDeletedActivity(ctx, id)
	return Activity(row), translate("LockDeletedInTx", err)
}

// PurgeInTx removes a deleted activity for good, with everything that cascades
// from it. The stored files are the caller's to delete after the commit.
func (r *Repository) PurgeInTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	n, err := sqlcdb.New(tx).PurgeActivity(ctx, id)
	if err != nil {
		return translate("PurgeInTx", err)
	}
	if n == 0 {
		return fmt.Errorf("activity.PurgeInTx: %w", apperr.ErrNotFound)
	}
	return nil
}

// ScopeActivities lists every activity, deleted or not, among activityIDs or
// inside sectionIDs or courseIDs.
func (r *Repository) ScopeActivities(ctx context.Context, tx pgx.Tx, activityIDs, sectionIDs, courseIDs []uuid.UUID) ([]ScopedActivity, error) {
	rows, err := sqlcdb.New(tx).ListScopeActivities(ctx, sqlcdb.ListScopeActivitiesParams{
		ActivityIds: nonNil(activityIDs), SectionIds: nonNil(sectionIDs), CourseIds: nonNil(courseIDs),
	})
	if err != nil {
		return nil, translate("ScopeActivities", err)
	}
	found := make([]ScopedActivity, len(rows))
	for i, row := range rows {
		found[i] = ScopedActivity(row)
	}
	return found, nil
}

// ScopeFiles lists the stored files of the activities ScopeActivities lists,
// and the inline media of courseIDs.
func (r *Repository) ScopeFiles(ctx context.Context, tx pgx.Tx, activityIDs, sectionIDs, courseIDs []uuid.UUID) ([]StoredFile, error) {
	q := sqlcdb.New(tx)
	rows, err := q.ListScopeActivityFiles(ctx, sqlcdb.ListScopeActivityFilesParams{
		ActivityIds: nonNil(activityIDs), SectionIds: nonNil(sectionIDs), CourseIds: nonNil(courseIDs),
	})
	if err != nil {
		return nil, translate("ScopeFiles", err)
	}
	files := make([]StoredFile, 0, len(rows))
	for _, row := range rows {
		files = append(files, StoredFile{
			Key: row.StorageKey, Size: row.SizeBytes,
			CourseID: row.CourseID, SectionID: row.SectionID, ActivityID: row.ActivityID,
		})
	}
	if len(courseIDs) == 0 {
		return files, nil
	}
	media, err := q.ListScopeCourseMediaFiles(ctx, courseIDs)
	if err != nil {
		return nil, translate("ScopeFiles", err)
	}
	for _, row := range media {
		files = append(files, StoredFile{Key: row.StorageKey, Size: row.SizeBytes, CourseID: row.CourseID})
	}
	return files, nil
}

// Authors returns which of userIDs created an activity or uploaded course
// media, deleted activities included: those accounts cannot be purged.
func (r *Repository) Authors(ctx context.Context, tx pgx.Tx, userIDs []uuid.UUID) ([]uuid.UUID, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	ids, err := sqlcdb.New(tx).ListActivityAuthors(ctx, userIDs)
	return ids, translate("Authors", err)
}

// nonNil gives = ANY() an empty array rather than NULL, which matches nothing
// either way but keeps the parameters typed.
func nonNil(ids []uuid.UUID) []uuid.UUID {
	if ids == nil {
		return []uuid.UUID{}
	}
	return ids
}
