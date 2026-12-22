package course

// The recycle bin (modules/trash) lists, restores and purges deleted
// categories, courses and sections through the methods of this file. Unlike
// the rest of the module they reach deleted rows; the recycle bin checks the
// permission. Everything but the restores works in the recycle bin's
// transaction.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/db"
)

// Codes of a delete that rows elsewhere still need: an ON DELETE RESTRICT key
// raises restrict_violation, a NO ACTION key foreign_key_violation.
const (
	foreignKeyViolation = "23503"
	restrictViolation   = "23001"
)

// stillReferenced reports whether err is a delete refused by a foreign key.
func stillReferenced(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (pgErr.Code == foreignKeyViolation || pgErr.Code == restrictViolation)
}

// Conflicts of the recycle bin.
const (
	// CodeParentDeleted: the category or course above is deleted too.
	CodeParentDeleted = "parent_deleted"
	// CodeCodeConflict: a live course now holds the code or the ID number.
	CodeCodeConflict = "code_conflict"
	// CodeSlugConflict: a live category now holds the slug.
	CodeSlugConflict = "slug_conflict"
	// CodeEntityInUse: subcategories, courses or cohorts still point at the
	// category, so it cannot be purged before them.
	CodeEntityInUse = "entity_in_use"
)

// DeletedCourse is one deleted course of the recycle bin. CodeTaken reports
// that a live course now holds its code or ID number.
type DeletedCourse struct {
	ID           uuid.UUID
	CategoryID   uuid.UUID
	Code         string
	Title        string
	DeletedAt    time.Time
	CategoryName string
	CategoryLive bool
	CodeTaken    bool
}

// DeletedSection is one deleted section of the recycle bin.
type DeletedSection struct {
	ID          uuid.UUID
	CourseID    uuid.UUID
	Title       string
	DeletedAt   time.Time
	CourseCode  string
	CourseTitle string
	CourseLive  bool
}

// DeletedCategory is one deleted category of the recycle bin. InUse reports
// that subcategories or courses, deleted or not, still point at it.
type DeletedCategory struct {
	ID         uuid.UUID
	ParentID   *uuid.UUID
	Name       string
	Slug       string
	DeletedAt  time.Time
	ParentName *string
	ParentLive bool
	SlugTaken  bool
	InUse      bool
}

// SectionLabel describes the section and course of an activity, live or not.
type SectionLabel struct {
	SectionID    uuid.UUID
	SectionTitle string
	SectionLive  bool
	CourseID     uuid.UUID
	CourseCode   string
	CourseTitle  string
	CourseLive   bool
}

// StoredImage is the stored cover image of a course.
type StoredImage struct {
	CourseID uuid.UUID
	Key      string
}

// ---- listing ----

// ListDeletedCourses returns the deleted courses whose title or code matches
// pattern (an ILIKE pattern, "" for all), most recently deleted first.
func (r *Repository) ListDeletedCourses(ctx context.Context, tx pgx.Tx, pattern string, limit, offset int32) ([]DeletedCourse, error) {
	rows, err := sqlcdb.New(tx).ListDeletedCourses(ctx, sqlcdb.ListDeletedCoursesParams{
		SearchPattern: pattern, PageLimit: limit, PageOffset: offset,
	})
	if err != nil {
		return nil, translate("ListDeletedCourses", err)
	}
	found := make([]DeletedCourse, len(rows))
	for i, row := range rows {
		found[i] = DeletedCourse(row)
	}
	return found, nil
}

// CountDeletedCourses counts what ListDeletedCourses lists.
func (r *Repository) CountDeletedCourses(ctx context.Context, tx pgx.Tx, pattern string) (int64, error) {
	n, err := sqlcdb.New(tx).CountDeletedCourses(ctx, pattern)
	return n, translate("CountDeletedCourses", err)
}

// ListCoursesDeletedBefore returns up to limit courses deleted before cutoff,
// oldest first.
func (r *Repository) ListCoursesDeletedBefore(ctx context.Context, tx pgx.Tx, cutoff time.Time, limit int32) ([]uuid.UUID, error) {
	ids, err := sqlcdb.New(tx).ListCoursesDeletedBefore(ctx, sqlcdb.ListCoursesDeletedBeforeParams{Before: cutoff, PageLimit: limit})
	return ids, translate("ListCoursesDeletedBefore", err)
}

// ListDeletedSections returns the deleted sections whose title, or the title
// or code of whose course, matches pattern, most recently deleted first.
func (r *Repository) ListDeletedSections(ctx context.Context, tx pgx.Tx, pattern string, limit, offset int32) ([]DeletedSection, error) {
	rows, err := sqlcdb.New(tx).ListDeletedSections(ctx, sqlcdb.ListDeletedSectionsParams{
		SearchPattern: pattern, PageLimit: limit, PageOffset: offset,
	})
	if err != nil {
		return nil, translate("ListDeletedSections", err)
	}
	found := make([]DeletedSection, len(rows))
	for i, row := range rows {
		found[i] = DeletedSection(row)
	}
	return found, nil
}

// CountDeletedSections counts what ListDeletedSections lists.
func (r *Repository) CountDeletedSections(ctx context.Context, tx pgx.Tx, pattern string) (int64, error) {
	n, err := sqlcdb.New(tx).CountDeletedSections(ctx, pattern)
	return n, translate("CountDeletedSections", err)
}

// ListSectionsDeletedBefore returns up to limit sections deleted before
// cutoff, oldest first.
func (r *Repository) ListSectionsDeletedBefore(ctx context.Context, tx pgx.Tx, cutoff time.Time, limit int32) ([]uuid.UUID, error) {
	ids, err := sqlcdb.New(tx).ListSectionsDeletedBefore(ctx, sqlcdb.ListSectionsDeletedBeforeParams{Before: cutoff, PageLimit: limit})
	return ids, translate("ListSectionsDeletedBefore", err)
}

// ListDeletedCategories returns the deleted categories whose name or slug
// matches pattern, most recently deleted first.
func (r *Repository) ListDeletedCategories(ctx context.Context, tx pgx.Tx, pattern string, limit, offset int32) ([]DeletedCategory, error) {
	rows, err := sqlcdb.New(tx).ListDeletedCategories(ctx, sqlcdb.ListDeletedCategoriesParams{
		SearchPattern: pattern, PageLimit: limit, PageOffset: offset,
	})
	if err != nil {
		return nil, translate("ListDeletedCategories", err)
	}
	found := make([]DeletedCategory, len(rows))
	for i, row := range rows {
		found[i] = DeletedCategory(row)
	}
	return found, nil
}

// CountDeletedCategories counts what ListDeletedCategories lists.
func (r *Repository) CountDeletedCategories(ctx context.Context, tx pgx.Tx, pattern string) (int64, error) {
	n, err := sqlcdb.New(tx).CountDeletedCategories(ctx, pattern)
	return n, translate("CountDeletedCategories", err)
}

// ListCategoriesDeletedBefore returns up to limit categories deleted before
// cutoff, oldest first.
func (r *Repository) ListCategoriesDeletedBefore(ctx context.Context, tx pgx.Tx, cutoff time.Time, limit int32) ([]uuid.UUID, error) {
	ids, err := sqlcdb.New(tx).ListCategoriesDeletedBefore(ctx, sqlcdb.ListCategoriesDeletedBeforeParams{Before: cutoff, PageLimit: limit})
	return ids, translate("ListCategoriesDeletedBefore", err)
}

// SectionLabels describes the sections of sectionIDs, deleted or not, and
// their courses.
func (r *Repository) SectionLabels(ctx context.Context, tx pgx.Tx, sectionIDs []uuid.UUID) (map[uuid.UUID]SectionLabel, error) {
	labels := make(map[uuid.UUID]SectionLabel, len(sectionIDs))
	if len(sectionIDs) == 0 {
		return labels, nil
	}
	rows, err := sqlcdb.New(tx).ListSectionLabels(ctx, sectionIDs)
	if err != nil {
		return nil, translate("SectionLabels", err)
	}
	for _, row := range rows {
		labels[row.ID] = SectionLabel{
			SectionID: row.ID, SectionTitle: row.Title, SectionLive: row.SectionLive,
			CourseID: row.CourseID, CourseCode: row.CourseCode, CourseTitle: row.CourseTitle, CourseLive: row.CourseLive,
		}
	}
	return labels, nil
}

// CourseImages returns the stored cover images of courseIDs, deleted or not.
func (r *Repository) CourseImages(ctx context.Context, tx pgx.Tx, courseIDs []uuid.UUID) ([]StoredImage, error) {
	if len(courseIDs) == 0 {
		return nil, nil
	}
	rows, err := sqlcdb.New(tx).ListCourseImageFiles(ctx, courseIDs)
	if err != nil {
		return nil, translate("CourseImages", err)
	}
	images := make([]StoredImage, len(rows))
	for i, row := range rows {
		images[i] = StoredImage{CourseID: row.ID, Key: row.StorageKey}
	}
	return images, nil
}

// Creators returns which of userIDs created a course, deleted ones included:
// those accounts cannot be purged.
func (r *Repository) Creators(ctx context.Context, tx pgx.Tx, userIDs []uuid.UUID) ([]uuid.UUID, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	ids, err := sqlcdb.New(tx).ListCourseCreators(ctx, userIDs)
	return ids, translate("Creators", err)
}

// ---- restore ----

// RestoreDeletedCourse brings a deleted course back. It returns
// apperr.ErrNotFound unless the course is deleted, a ConflictError
// CodeParentDeleted while its category is deleted and CodeCodeConflict when a
// live course now holds its code or ID number.
func (r *Repository) RestoreDeletedCourse(ctx context.Context, id uuid.UUID) error {
	err := db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := sqlcdb.New(tx)
		found, err := q.LockDeletedCourse(ctx, id)
		if err != nil {
			return err
		}
		// A course row before a category row, as everywhere in this module.
		if _, err = q.LockCategoryForShare(ctx, found.CategoryID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return apperr.Conflict(CodeParentDeleted, "the category of the course is deleted; restore it first")
			}
			return err
		}
		taken, err := q.CourseIdentityTaken(ctx, sqlcdb.CourseIdentityTakenParams{
			ID: id, Code: found.Code, IDNumber: valueOf(found.IDNumber),
		})
		if err != nil {
			return err
		}
		if taken.CodeTaken || taken.IDNumberTaken {
			return codeConflict()
		}
		n, err := q.RestoreCourse(ctx, id)
		return affectedOne("RestoreDeletedCourse", n, err)
	})
	return restoreError("RestoreDeletedCourse", err, codeConflict)
}

// RestoreDeletedSection brings a deleted section back, after the live sections
// of its course. It returns apperr.ErrNotFound unless the section is deleted,
// and a ConflictError CodeParentDeleted while its course is deleted.
func (r *Repository) RestoreDeletedSection(ctx context.Context, id uuid.UUID) error {
	err := db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := sqlcdb.New(tx)
		courseID, err := q.GetDeletedSectionCourseID(ctx, id)
		if err != nil {
			return err
		}
		// LockCourse serializes the order of the sections, as for a new one.
		if _, err = q.LockCourse(ctx, courseID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return apperr.Conflict(CodeParentDeleted, "the course of the section is deleted; restore it first")
			}
			return err
		}
		if _, err = q.LockDeletedSection(ctx, id); err != nil {
			return err
		}
		n, err := q.RestoreSection(ctx, sqlcdb.RestoreSectionParams{ID: id, CourseID: courseID})
		return affectedOne("RestoreDeletedSection", n, err)
	})
	return restoreError("RestoreDeletedSection", err, nil)
}

// RestoreDeletedCategory brings a deleted category back. It returns
// apperr.ErrNotFound unless the category is deleted, a ConflictError
// CodeParentDeleted while its parent is deleted and CodeSlugConflict when a
// live category now holds its slug.
func (r *Repository) RestoreDeletedCategory(ctx context.Context, id uuid.UUID) error {
	err := db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := sqlcdb.New(tx)
		if err := q.LockCategoryTree(ctx); err != nil {
			return err
		}
		found, err := q.LockDeletedCategory(ctx, id)
		if err != nil {
			return err
		}
		if found.ParentID != nil {
			if _, err = q.LockCategoryForShare(ctx, *found.ParentID); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return apperr.Conflict(CodeParentDeleted, "the parent category is deleted; restore it first")
				}
				return err
			}
		}
		taken, err := q.CategorySlugTaken(ctx, sqlcdb.CategorySlugTakenParams{ID: id, Slug: found.Slug})
		if err != nil {
			return err
		}
		if taken {
			return slugConflict()
		}
		n, err := q.RestoreCategory(ctx, id)
		return affectedOne("RestoreDeletedCategory", n, err)
	})
	return restoreError("RestoreDeletedCategory", err, slugConflict)
}

func codeConflict() error {
	return apperr.Conflict(CodeCodeConflict, "a live course now uses the code or ID number of this course")
}

func slugConflict() error {
	return apperr.Conflict(CodeSlugConflict, "a live category now uses the slug of this category")
}

// restoreError wraps the error of a restore. A unique violation means another
// row took the name between the check and the update: onDuplicate says which
// conflict that is.
func restoreError(operation string, err error, onDuplicate func() error) error {
	if err == nil {
		return nil
	}
	var conflict *apperr.ConflictError
	if errors.As(err, &conflict) {
		return fmt.Errorf("course.%s: %w", operation, err)
	}
	var pgErr *pgconn.PgError
	if onDuplicate != nil && errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		return fmt.Errorf("course.%s: %w", operation, onDuplicate())
	}
	return translate(operation, err)
}

// ---- purge ----

// LockDeletedCourseInTx locks a deleted course until tx ends and returns its
// title. It returns apperr.ErrNotFound unless the course is deleted.
func (r *Repository) LockDeletedCourseInTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) (string, error) {
	row, err := sqlcdb.New(tx).LockDeletedCourse(ctx, id)
	return row.Title, translate("LockDeletedCourseInTx", err)
}

// PurgeCourseInTx removes a deleted course for good, with everything in it. The
// question bank of the course must be gone first (see modules/quiz).
func (r *Repository) PurgeCourseInTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	n, err := sqlcdb.New(tx).PurgeCourse(ctx, id)
	return affectedOne("PurgeCourseInTx", n, err)
}

// LockDeletedSectionInTx locks a deleted section until tx ends and returns its
// title. It returns apperr.ErrNotFound unless the section is deleted.
func (r *Repository) LockDeletedSectionInTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) (string, error) {
	row, err := sqlcdb.New(tx).LockDeletedSection(ctx, id)
	return row.Title, translate("LockDeletedSectionInTx", err)
}

// PurgeSectionInTx removes a deleted section for good, with the deleted
// activities still in it.
func (r *Repository) PurgeSectionInTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	n, err := sqlcdb.New(tx).PurgeSection(ctx, id)
	return affectedOne("PurgeSectionInTx", n, err)
}

// LockDeletedCategoryInTx locks a deleted category until tx ends and returns
// its name. It returns apperr.ErrNotFound unless the category is deleted.
func (r *Repository) LockDeletedCategoryInTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) (string, error) {
	row, err := sqlcdb.New(tx).LockDeletedCategory(ctx, id)
	return row.Name, translate("LockDeletedCategoryInTx", err)
}

// PurgeCategoryInTx removes a deleted category for good. While subcategories,
// courses or cohorts, deleted or not, still point at it, it returns a
// ConflictError CodeEntityInUse, and tx can only be rolled back.
func (r *Repository) PurgeCategoryInTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	n, err := sqlcdb.New(tx).PurgeCategory(ctx, id)
	if stillReferenced(err) {
		return fmt.Errorf("course.PurgeCategoryInTx: %w", apperr.Conflict(CodeEntityInUse,
			"subcategories, courses or cohorts still use this category; purge or move them first"))
	}
	return affectedOne("PurgeCategoryInTx", n, err)
}

func valueOf(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}
