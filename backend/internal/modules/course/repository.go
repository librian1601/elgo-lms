package course

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/db"
)

const uniqueViolation = "23505"

// RoleBinder maintains the course roles in the tables another module owns. It
// works inside the transaction that changes the enrolment, so a user can never
// be left with a role and no enrolment, or the reverse. Both methods are
// idempotent.
type RoleBinder interface {
	GrantCourseRole(ctx context.Context, tx pgx.Tx, userID, courseID uuid.UUID, roleSlug string) error
	RevokeCourseRole(ctx context.Context, tx pgx.Tx, userID, courseID uuid.UUID, roleSlug string) error
}

// SectionActivityChecker asks the module that owns the activities whether a
// section still holds any that were not deleted, hidden ones included. It reads
// inside the transaction that deletes the section, after the course row was
// locked.
type SectionActivityChecker interface {
	HasActiveActivities(ctx context.Context, tx pgx.Tx, sectionID uuid.UUID) (bool, error)
}

// Repository persists the course tables. It translates driver errors into apperr
// sentinels.
type Repository struct {
	queries
	pool       *pgxpool.Pool
	roles      RoleBinder
	activities SectionActivityChecker
}

var (
	_ Store           = (*Repository)(nil)
	_ HierarchyReader = (*Repository)(nil)
)

// NewRepository creates a Repository on pool.
func NewRepository(pool *pgxpool.Pool, roles RoleBinder, activities SectionActivityChecker) *Repository {
	return &Repository{
		queries: queries{q: sqlcdb.New(pool)}, pool: pool, roles: roles, activities: activities,
	}
}

// InTx runs fn in one transaction. A nil result means it was committed. fn must
// not use anything that needs a second connection, such as permission checks:
// with a busy pool that deadlocks.
func (r *Repository) InTx(ctx context.Context, fn func(Querier) error) error {
	return db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		return fn(queries{q: sqlcdb.New(tx), tx: tx, roles: r.roles, activities: r.activities})
	})
}

// GrantCourseRole is only available inside InTx.
func (r *Repository) GrantCourseRole(context.Context, uuid.UUID, uuid.UUID, string) error {
	return errors.New("course.GrantCourseRole: requires a transaction")
}

// RevokeCourseRole is only available inside InTx.
func (r *Repository) RevokeCourseRole(context.Context, uuid.UUID, uuid.UUID, string) error {
	return errors.New("course.RevokeCourseRole: requires a transaction")
}

// HasActiveActivities is only available inside InTx.
func (r *Repository) HasActiveActivities(context.Context, uuid.UUID) (bool, error) {
	return false, errors.New("course.HasActiveActivities: requires a transaction")
}

// LockLiveSection is for the activity module, in the transaction that adds an
// activity to a section. It waits for a change of the course in progress, such
// as DeleteSection, which holds the course row until it commits, and then
// returns apperr.ErrNotFound unless the course and the section are still live.
// The share lock it leaves on the course row keeps the next DeleteSection
// waiting until the activity is committed, when that one sees it and refuses.
// The section is read by a later statement than the lock, so that its snapshot
// includes what the change committed.
func (r *Repository) LockLiveSection(ctx context.Context, tx pgx.Tx, courseID, sectionID uuid.UUID) error {
	q := sqlcdb.New(tx)
	if _, err := q.ShareLockCourse(ctx, courseID); err != nil {
		return translate("LockLiveSection", err)
	}
	_, err := q.GetSection(ctx, sqlcdb.GetSectionParams{ID: sectionID, CourseID: courseID})
	return translate("LockLiveSection", err)
}

// queries implements Querier on either the pool or a transaction.
type queries struct {
	q          *sqlcdb.Queries
	tx         pgx.Tx
	roles      RoleBinder
	activities SectionActivityChecker
}

func (s queries) HasActiveActivities(ctx context.Context, sectionID uuid.UUID) (bool, error) {
	found, err := s.activities.HasActiveActivities(ctx, s.tx, sectionID)
	return found, translate("HasActiveActivities", err)
}

func (s queries) GrantCourseRole(ctx context.Context, userID, courseID uuid.UUID, roleSlug string) error {
	return translate("GrantCourseRole", s.roles.GrantCourseRole(ctx, s.tx, userID, courseID, roleSlug))
}

func (s queries) RevokeCourseRole(ctx context.Context, userID, courseID uuid.UUID, roleSlug string) error {
	return translate("RevokeCourseRole", s.roles.RevokeCourseRole(ctx, s.tx, userID, courseID, roleSlug))
}

func translate(operation string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("course.%s: %w", operation, apperr.ErrNotFound)
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		switch pgErr.ConstraintName {
		case "uq_courses_id_number_active":
			return fmt.Errorf("course.%s: %w", operation, apperr.Conflict(CodeIDNumberTaken, "a course with that ID number already exists"))
		case "uq_courses_code_active":
			return fmt.Errorf("course.%s: %w", operation, apperr.Conflict(CodeCourseCodeTaken, "a course with that code already exists"))
		case "uq_course_groups_name_active":
			return fmt.Errorf("course.%s: %w", operation, apperr.Conflict(CodeGroupNameTaken, "a group with that name already exists in this course"))
		case "uq_course_groups_id_number_active":
			return fmt.Errorf("course.%s: %w", operation, apperr.Conflict(CodeGroupIDNumberTaken, "a group with that ID number already exists in this course"))
		default:
			return fmt.Errorf("course.%s: %s: %w", operation, pgErr.ConstraintName, apperr.ErrConflict)
		}
	}
	return fmt.Errorf("course.%s: %w", operation, err)
}

// affectedOne turns "no row matched" into apperr.ErrNotFound.
func affectedOne(operation string, affected int64, err error) error {
	if err == nil && affected == 0 {
		err = pgx.ErrNoRows
	}
	return translate(operation, err)
}

// ---- categories ----

func (s queries) ListCategories(ctx context.Context) ([]Category, error) {
	rows, err := s.q.ListCategories(ctx)
	if err != nil {
		return nil, translate("ListCategories", err)
	}
	categories := make([]Category, len(rows))
	for i, row := range rows {
		categories[i] = Category(row)
	}
	return categories, nil
}

func (s queries) GetCategory(ctx context.Context, id uuid.UUID) (Category, error) {
	row, err := s.q.GetCategory(ctx, id)
	return Category(row), translate("GetCategory", err)
}

func (s queries) LockCategoryTree(ctx context.Context) error {
	return translate("LockCategoryTree", s.q.LockCategoryTree(ctx))
}

func (s queries) LockCategoryForShare(ctx context.Context, id uuid.UUID) (Category, error) {
	row, err := s.q.LockCategoryForShare(ctx, id)
	return Category(row), translate("LockCategoryForShare", err)
}

func (s queries) LockCategoryForUpdate(ctx context.Context, id uuid.UUID) (Category, error) {
	row, err := s.q.LockCategoryForUpdate(ctx, id)
	return Category(row), translate("LockCategoryForUpdate", err)
}

func (s queries) CreateCategory(ctx context.Context, category Category) (Category, error) {
	row, err := s.q.CreateCategory(ctx, sqlcdb.CreateCategoryParams{
		ID: category.ID, ParentID: category.ParentID, Name: category.Name, Slug: category.Slug,
		Description: category.Description, SortOrder: category.SortOrder, IsVisible: category.IsVisible,
	})
	return Category(row), translate("CreateCategory", err)
}

func (s queries) UpdateCategory(ctx context.Context, category Category) (Category, error) {
	row, err := s.q.UpdateCategory(ctx, sqlcdb.UpdateCategoryParams{
		ID: category.ID, ParentID: category.ParentID, Name: category.Name, Slug: category.Slug,
		Description: category.Description, SortOrder: category.SortOrder, IsVisible: category.IsVisible,
	})
	return Category(row), translate("UpdateCategory", err)
}

func (s queries) SoftDeleteCategory(ctx context.Context, id uuid.UUID) error {
	affected, err := s.q.SoftDeleteCategory(ctx, id)
	return affectedOne("SoftDeleteCategory", affected, err)
}

func (s queries) CountSubcategories(ctx context.Context, id uuid.UUID) (int64, error) {
	count, err := s.q.CountActiveSubcategories(ctx, id)
	return count, translate("CountSubcategories", err)
}

func (s queries) CountCoursesInCategory(ctx context.Context, id uuid.UUID) (int64, error) {
	count, err := s.q.CountActiveCoursesInCategory(ctx, id)
	return count, translate("CountCoursesInCategory", err)
}

func (s queries) ListCategoryAncestors(ctx context.Context, id uuid.UUID) ([]uuid.UUID, error) {
	ids, err := s.q.ListCategoryAncestorIDs(ctx, sqlcdb.ListCategoryAncestorIDsParams{ID: id, MaxDepth: maxCategoryDepth})
	return ids, translate("ListCategoryAncestors", err)
}

func (s queries) CategorySubtreeHeight(ctx context.Context, id uuid.UUID) (int, error) {
	height, err := s.q.GetCategorySubtreeHeight(ctx, sqlcdb.GetCategorySubtreeHeightParams{ID: id, MaxDepth: maxCategoryDepth})
	return int(height), translate("CategorySubtreeHeight", err)
}

func (s queries) ListCategorySubtrees(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error) {
	found, err := s.q.ListCategorySubtreeIDs(ctx, sqlcdb.ListCategorySubtreeIDsParams{Ids: ids, MaxDepth: maxCategoryDepth})
	return found, translate("ListCategorySubtrees", err)
}

// ---- courses ----

func courseFromRow(
	id, categoryID uuid.UUID,
	code string,
	idNumber *string,
	title, shortName, summary, status, visibility string,
	visible bool,
	startDate, endDate *time.Time,
	imageStorageKey *string,
	courseFormat, hiddenSections, courseLayout, forceLanguage string,
	announcementsCount int32,
	showGrades, showActivityDates bool,
	maxUploadBytes int64,
	completionEnabled, showCompletionConditions bool,
	groupMode string,
	forceGroupMode, selfEnrolEnabled bool,
	enrollmentKey *string,
	maxStudents *int32,
	createdBy uuid.UUID,
	createdAt, updatedAt time.Time,
) Course {
	return Course{
		ID: id, CategoryID: categoryID, Code: code, IDNumber: idNumber,
		Title: title, ShortName: shortName, Summary: summary,
		Status: status, Visibility: visibility, Visible: visible,
		StartDate: startDate, EndDate: endDate, ImageStorageKey: imageStorageKey,
		CourseFormat: courseFormat, HiddenSections: hiddenSections, CourseLayout: courseLayout,
		ForceLanguage: forceLanguage, AnnouncementsCount: announcementsCount,
		ShowGrades: showGrades, ShowActivityDates: showActivityDates,
		MaxUploadBytes: maxUploadBytes, CompletionEnabled: completionEnabled,
		ShowCompletionConditions: showCompletionConditions,
		GroupMode:                groupMode, ForceGroupMode: forceGroupMode,
		SelfEnrolEnabled: selfEnrolEnabled, EnrollmentKey: enrollmentKey, MaxStudents: maxStudents,
		CreatedBy: createdBy, CreatedAt: createdAt, UpdatedAt: updatedAt,
	}
}

func (s queries) GetCourse(ctx context.Context, id uuid.UUID) (Course, error) {
	row, err := s.q.GetCourse(ctx, id)
	return courseFromRow(
		row.ID, row.CategoryID, row.Code, row.IDNumber, row.Title, row.ShortName, row.Summary,
		row.Status, row.Visibility, row.Visible, row.StartDate, row.EndDate, row.ImageStorageKey,
		row.CourseFormat, row.HiddenSections, row.CourseLayout, row.ForceLanguage,
		row.AnnouncementsCount, row.ShowGrades, row.ShowActivityDates, row.MaxUploadBytes,
		row.CompletionEnabled, row.ShowCompletionConditions, row.GroupMode, row.ForceGroupMode,
		row.SelfEnrolEnabled, row.EnrollmentKey, row.MaxStudents, row.CreatedBy, row.CreatedAt, row.UpdatedAt,
	), translate("GetCourse", err)
}

func (s queries) GetCourseByImageKey(ctx context.Context, key string) (Course, error) {
	row, err := s.q.GetCourseByImageKey(ctx, key)
	return courseFromRow(
		row.ID, row.CategoryID, row.Code, row.IDNumber, row.Title, row.ShortName, row.Summary,
		row.Status, row.Visibility, row.Visible, row.StartDate, row.EndDate, row.ImageStorageKey,
		row.CourseFormat, row.HiddenSections, row.CourseLayout, row.ForceLanguage,
		row.AnnouncementsCount, row.ShowGrades, row.ShowActivityDates, row.MaxUploadBytes,
		row.CompletionEnabled, row.ShowCompletionConditions, row.GroupMode, row.ForceGroupMode,
		row.SelfEnrolEnabled, row.EnrollmentKey, row.MaxStudents, row.CreatedBy, row.CreatedAt, row.UpdatedAt,
	), translate("GetCourseByImageKey", err)
}

func (s queries) LockCourse(ctx context.Context, id uuid.UUID) (Course, error) {
	row, err := s.q.LockCourse(ctx, id)
	return courseFromRow(
		row.ID, row.CategoryID, row.Code, row.IDNumber, row.Title, row.ShortName, row.Summary,
		row.Status, row.Visibility, row.Visible, row.StartDate, row.EndDate, row.ImageStorageKey,
		row.CourseFormat, row.HiddenSections, row.CourseLayout, row.ForceLanguage,
		row.AnnouncementsCount, row.ShowGrades, row.ShowActivityDates, row.MaxUploadBytes,
		row.CompletionEnabled, row.ShowCompletionConditions, row.GroupMode, row.ForceGroupMode,
		row.SelfEnrolEnabled, row.EnrollmentKey, row.MaxStudents, row.CreatedBy, row.CreatedAt, row.UpdatedAt,
	), translate("LockCourse", err)
}

func (s queries) GetCourseCategoryID(ctx context.Context, courseID uuid.UUID) (uuid.UUID, error) {
	id, err := s.q.GetCourseCategoryID(ctx, courseID)
	return id, translate("GetCourseCategoryID", err)
}

func (s queries) ListCourses(ctx context.Context, query CatalogQuery) ([]Course, int64, error) {
	rows, err := s.q.ListCourses(ctx, sqlcdb.ListCoursesParams{
		SeeAll: query.SeeAll, EditCategoryIds: query.EditCategoryIDs,
		EditCourseIds: query.EditCourseIDs, ReadCategoryIds: query.ReadCategoryIDs,
		ReadCourseIds: query.ReadCourseIDs, ViewerID: query.ViewerID,
		CategoryID: query.CategoryID, Status: query.Status, SearchPattern: query.SearchPattern,
		PageLimit: query.Page.Limit, PageOffset: query.Page.Offset,
	})
	if err != nil {
		return nil, 0, translate("ListCourses", err)
	}
	total, err := s.q.CountCourses(ctx, sqlcdb.CountCoursesParams{
		SeeAll: query.SeeAll, EditCategoryIds: query.EditCategoryIDs,
		EditCourseIds: query.EditCourseIDs, ReadCategoryIds: query.ReadCategoryIDs,
		ReadCourseIds: query.ReadCourseIDs, ViewerID: query.ViewerID,
		CategoryID: query.CategoryID, Status: query.Status, SearchPattern: query.SearchPattern,
	})
	if err != nil {
		return nil, 0, translate("ListCourses", err)
	}
	courses := make([]Course, len(rows))
	for i, row := range rows {
		courses[i] = courseFromRow(
			row.ID, row.CategoryID, row.Code, row.IDNumber, row.Title, row.ShortName, row.Summary,
			row.Status, row.Visibility, row.Visible, row.StartDate, row.EndDate, row.ImageStorageKey,
			row.CourseFormat, row.HiddenSections, row.CourseLayout, row.ForceLanguage,
			row.AnnouncementsCount, row.ShowGrades, row.ShowActivityDates, row.MaxUploadBytes,
			row.CompletionEnabled, row.ShowCompletionConditions, row.GroupMode, row.ForceGroupMode,
			row.SelfEnrolEnabled, row.EnrollmentKey, row.MaxStudents, row.CreatedBy, row.CreatedAt, row.UpdatedAt,
		)
	}
	return courses, total, nil
}

func (s queries) ListMyCourses(ctx context.Context, userID uuid.UUID, teaching []uuid.UUID, page Page) ([]Course, int64, error) {
	rows, err := s.q.ListMyCourses(ctx, sqlcdb.ListMyCoursesParams{
		UserID: userID, TeachingCourseIds: teaching, PageLimit: page.Limit, PageOffset: page.Offset,
	})
	if err != nil {
		return nil, 0, translate("ListMyCourses", err)
	}
	total, err := s.q.CountMyCourses(ctx, sqlcdb.CountMyCoursesParams{UserID: userID, TeachingCourseIds: teaching})
	if err != nil {
		return nil, 0, translate("ListMyCourses", err)
	}
	courses := make([]Course, len(rows))
	for i, row := range rows {
		courses[i] = courseFromRow(
			row.ID, row.CategoryID, row.Code, row.IDNumber, row.Title, row.ShortName, row.Summary,
			row.Status, row.Visibility, row.Visible, row.StartDate, row.EndDate, row.ImageStorageKey,
			row.CourseFormat, row.HiddenSections, row.CourseLayout, row.ForceLanguage,
			row.AnnouncementsCount, row.ShowGrades, row.ShowActivityDates, row.MaxUploadBytes,
			row.CompletionEnabled, row.ShowCompletionConditions, row.GroupMode, row.ForceGroupMode,
			row.SelfEnrolEnabled, row.EnrollmentKey, row.MaxStudents, row.CreatedBy, row.CreatedAt, row.UpdatedAt,
		)
	}
	return courses, total, nil
}

func (s queries) CreateCourse(ctx context.Context, course Course) (Course, error) {
	row, err := s.q.CreateCourse(ctx, sqlcdb.CreateCourseParams{
		ID: course.ID, CategoryID: course.CategoryID, Code: course.Code, IDNumber: course.IDNumber,
		Title: course.Title, ShortName: course.ShortName, Summary: course.Summary,
		Status: course.Status, Visibility: course.Visibility, Visible: course.Visible,
		StartDate: course.StartDate, EndDate: course.EndDate, ImageStorageKey: course.ImageStorageKey,
		CourseFormat: course.CourseFormat, HiddenSections: course.HiddenSections, CourseLayout: course.CourseLayout,
		ForceLanguage: course.ForceLanguage, AnnouncementsCount: course.AnnouncementsCount,
		ShowGrades: course.ShowGrades, ShowActivityDates: course.ShowActivityDates,
		MaxUploadBytes: course.MaxUploadBytes, CompletionEnabled: course.CompletionEnabled,
		ShowCompletionConditions: course.ShowCompletionConditions,
		GroupMode:                course.GroupMode, ForceGroupMode: course.ForceGroupMode,
		SelfEnrolEnabled: course.SelfEnrolEnabled, EnrollmentKey: course.EnrollmentKey,
		MaxStudents: course.MaxStudents, CreatedBy: course.CreatedBy,
	})
	return courseFromRow(
		row.ID, row.CategoryID, row.Code, row.IDNumber, row.Title, row.ShortName, row.Summary,
		row.Status, row.Visibility, row.Visible, row.StartDate, row.EndDate, row.ImageStorageKey,
		row.CourseFormat, row.HiddenSections, row.CourseLayout, row.ForceLanguage,
		row.AnnouncementsCount, row.ShowGrades, row.ShowActivityDates, row.MaxUploadBytes,
		row.CompletionEnabled, row.ShowCompletionConditions, row.GroupMode, row.ForceGroupMode,
		row.SelfEnrolEnabled, row.EnrollmentKey, row.MaxStudents, row.CreatedBy, row.CreatedAt, row.UpdatedAt,
	), translate("CreateCourse", err)
}

func (s queries) UpdateCourse(ctx context.Context, course Course) (Course, error) {
	row, err := s.q.UpdateCourse(ctx, sqlcdb.UpdateCourseParams{
		ID: course.ID, CategoryID: course.CategoryID, Code: course.Code, IDNumber: course.IDNumber,
		Title: course.Title, ShortName: course.ShortName, Summary: course.Summary,
		Status: course.Status, Visibility: course.Visibility, Visible: course.Visible,
		StartDate: course.StartDate, EndDate: course.EndDate, ImageStorageKey: course.ImageStorageKey,
		CourseFormat: course.CourseFormat, HiddenSections: course.HiddenSections, CourseLayout: course.CourseLayout,
		ForceLanguage: course.ForceLanguage, AnnouncementsCount: course.AnnouncementsCount,
		ShowGrades: course.ShowGrades, ShowActivityDates: course.ShowActivityDates,
		MaxUploadBytes: course.MaxUploadBytes, CompletionEnabled: course.CompletionEnabled,
		ShowCompletionConditions: course.ShowCompletionConditions,
		GroupMode:                course.GroupMode, ForceGroupMode: course.ForceGroupMode,
		SelfEnrolEnabled: course.SelfEnrolEnabled, EnrollmentKey: course.EnrollmentKey,
		MaxStudents: course.MaxStudents,
	})
	return courseFromRow(
		row.ID, row.CategoryID, row.Code, row.IDNumber, row.Title, row.ShortName, row.Summary,
		row.Status, row.Visibility, row.Visible, row.StartDate, row.EndDate, row.ImageStorageKey,
		row.CourseFormat, row.HiddenSections, row.CourseLayout, row.ForceLanguage,
		row.AnnouncementsCount, row.ShowGrades, row.ShowActivityDates, row.MaxUploadBytes,
		row.CompletionEnabled, row.ShowCompletionConditions, row.GroupMode, row.ForceGroupMode,
		row.SelfEnrolEnabled, row.EnrollmentKey, row.MaxStudents, row.CreatedBy, row.CreatedAt, row.UpdatedAt,
	), translate("UpdateCourse", err)
}

func (s queries) SoftDeleteCourse(ctx context.Context, id uuid.UUID) error {
	affected, err := s.q.SoftDeleteCourse(ctx, id)
	return affectedOne("SoftDeleteCourse", affected, err)
}

// ---- course tags ----

func (s queries) ListCourseTags(ctx context.Context, courseID uuid.UUID) ([]string, error) {
	names, err := s.q.ListCourseTags(ctx, courseID)
	return names, translate("ListCourseTags", err)
}

func (s queries) ListCourseTagsByCourseIDs(ctx context.Context, courseIDs []uuid.UUID) (map[uuid.UUID][]string, error) {
	if len(courseIDs) == 0 {
		return map[uuid.UUID][]string{}, nil
	}
	rows, err := s.q.ListCourseTagsByCourseIDs(ctx, courseIDs)
	if err != nil {
		return nil, translate("ListCourseTagsByCourseIDs", err)
	}
	out := make(map[uuid.UUID][]string, len(courseIDs))
	for _, row := range rows {
		out[row.CourseID] = append(out[row.CourseID], row.Name)
	}
	return out, nil
}

func (s queries) ReplaceCourseTags(ctx context.Context, courseID uuid.UUID, tags []string) error {
	if len(tags) > maxCourseTags {
		return fmt.Errorf("course.ReplaceCourseTags: %d tags: %w", len(tags), apperr.ErrValidation)
	}
	if err := s.q.DeleteCourseTags(ctx, courseID); err != nil {
		return translate("ReplaceCourseTags", err)
	}
	for i, name := range tags {
		tagID, err := uuid.NewV7()
		if err != nil {
			return fmt.Errorf("course.ReplaceCourseTags: %w", err)
		}
		ensuredID, err := s.q.EnsureCourseTag(ctx, sqlcdb.EnsureCourseTagParams{ID: tagID, Name: name})
		if err != nil {
			return translate("ReplaceCourseTags", err)
		}
		if err := s.q.AddCourseTag(ctx, sqlcdb.AddCourseTagParams{
			CourseID: courseID, TagID: ensuredID, Position: int16(i), // #nosec G115 -- bounded by maxCourseTags
		}); err != nil {
			return translate("ReplaceCourseTags", err)
		}
	}
	return nil
}

func (s queries) SearchCourseTags(ctx context.Context, pattern string, limit int32) ([]string, error) {
	names, err := s.q.SearchCourseTags(ctx, sqlcdb.SearchCourseTagsParams{
		PrefixPattern: pattern, MaxResults: limit,
	})
	return names, translate("SearchCourseTags", err)
}

// ---- sections ----

func (s queries) ListSections(ctx context.Context, courseID uuid.UUID) ([]Section, error) {
	rows, err := s.q.ListSections(ctx, courseID)
	if err != nil {
		return nil, translate("ListSections", err)
	}
	sections := make([]Section, len(rows))
	for i, row := range rows {
		sections[i] = Section(row)
	}
	return sections, nil
}

func (s queries) GetSection(ctx context.Context, courseID, sectionID uuid.UUID) (Section, error) {
	row, err := s.q.GetSection(ctx, sqlcdb.GetSectionParams{ID: sectionID, CourseID: courseID})
	return Section(row), translate("GetSection", err)
}

func (s queries) CreateSection(ctx context.Context, section Section) (Section, error) {
	row, err := s.q.CreateSection(ctx, sqlcdb.CreateSectionParams{
		ID: section.ID, CourseID: section.CourseID, Title: section.Title,
		Summary: section.Summary, IsVisible: section.IsVisible,
	})
	return Section(row), translate("CreateSection", err)
}

func (s queries) UpdateSection(ctx context.Context, section Section) (Section, error) {
	row, err := s.q.UpdateSection(ctx, sqlcdb.UpdateSectionParams{
		ID: section.ID, CourseID: section.CourseID, Title: section.Title,
		Summary: section.Summary, IsVisible: section.IsVisible,
	})
	return Section(row), translate("UpdateSection", err)
}

func (s queries) SoftDeleteSection(ctx context.Context, courseID, sectionID uuid.UUID) error {
	affected, err := s.q.SoftDeleteSection(ctx, sqlcdb.SoftDeleteSectionParams{ID: sectionID, CourseID: courseID})
	return affectedOne("SoftDeleteSection", affected, err)
}

func (s queries) CloseSectionGap(ctx context.Context, courseID uuid.UUID, removedPosition int32) error {
	return translate("CloseSectionGap", s.q.CloseSectionGap(ctx,
		sqlcdb.CloseSectionGapParams{CourseID: courseID, RemovedPosition: removedPosition}))
}

func (s queries) ReorderSections(ctx context.Context, courseID uuid.UUID, sectionIDs []uuid.UUID) error {
	affected, err := s.q.ReorderSections(ctx, sqlcdb.ReorderSectionsParams{CourseID: courseID, SectionIds: sectionIDs})
	if err == nil && affected != int64(len(sectionIDs)) {
		err = apperr.ErrConflict
	}
	return translate("ReorderSections", err)
}

// ---- enrolments ----

func (s queries) ListEnrollments(ctx context.Context, courseID uuid.UUID, filter GroupFilter, page Page) ([]Enrollment, int64, error) {
	visible := filter.VisibleGroupIDs
	if visible == nil {
		visible = []uuid.UUID{}
	}
	rows, err := s.q.ListEnrollments(ctx, sqlcdb.ListEnrollmentsParams{
		CourseID: courseID, GroupID: filter.GroupID, RestrictToGroups: filter.Restrict,
		VisibleGroupIds: visible, PageLimit: page.Limit, PageOffset: page.Offset,
	})
	if err != nil {
		return nil, 0, translate("ListEnrollments", err)
	}
	total, err := s.q.CountEnrollments(ctx, sqlcdb.CountEnrollmentsParams{
		CourseID: courseID, GroupID: filter.GroupID, RestrictToGroups: filter.Restrict, VisibleGroupIds: visible,
	})
	if err != nil {
		return nil, 0, translate("ListEnrollments", err)
	}
	enrollments := make([]Enrollment, len(rows))
	for i, row := range rows {
		enrollments[i] = Enrollment(row)
	}
	return enrollments, total, nil
}

func (s queries) GetEnrollment(ctx context.Context, courseID, enrollmentID uuid.UUID) (Enrollment, error) {
	row, err := s.q.GetEnrollment(ctx, sqlcdb.GetEnrollmentParams{ID: enrollmentID, CourseID: courseID})
	return Enrollment(row), translate("GetEnrollment", err)
}

func (s queries) GetEnrollmentByUser(ctx context.Context, courseID, userID uuid.UUID) (Enrollment, error) {
	row, err := s.q.GetEnrollmentByUser(ctx, sqlcdb.GetEnrollmentByUserParams{CourseID: courseID, UserID: userID})
	return Enrollment(row), translate("GetEnrollmentByUser", err)
}

func (s queries) ListEnrolledUserIDs(ctx context.Context, courseID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := s.q.ListEnrolledUserIDs(ctx, courseID)
	return ids, translate("ListEnrolledUserIDs", err)
}

// ListActiveStudentIDs returns the actively enrolled students of a live course,
// oldest enrolment first.
func (s queries) ListActiveStudentIDs(ctx context.Context, courseID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := s.q.ListActiveStudentIDs(ctx, courseID)
	return ids, translate("ListActiveStudentIDs", err)
}

func (s queries) CountOccupiedSeats(ctx context.Context, courseID uuid.UUID) (int64, error) {
	count, err := s.q.CountOccupiedSeats(ctx, courseID)
	return count, translate("CountOccupiedSeats", err)
}

func (s queries) CreateEnrollment(ctx context.Context, enrollment Enrollment) (Enrollment, error) {
	row, err := s.q.CreateEnrollment(ctx, sqlcdb.CreateEnrollmentParams{
		ID: enrollment.ID, CourseID: enrollment.CourseID, UserID: enrollment.UserID,
		RoleSlug: enrollment.RoleSlug, Status: enrollment.Status,
		EnrolMethod: enrollment.EnrolMethod, CohortSyncID: enrollment.CohortSyncID,
		EnrolledBy: enrollment.EnrolledBy,
	})
	return Enrollment(row), translate("CreateEnrollment", err)
}

func (s queries) UpdateEnrollment(ctx context.Context, enrollment Enrollment) (Enrollment, error) {
	row, err := s.q.UpdateEnrollment(ctx, sqlcdb.UpdateEnrollmentParams{
		ID: enrollment.ID, CourseID: enrollment.CourseID,
		RoleSlug: enrollment.RoleSlug, Status: enrollment.Status,
	})
	return Enrollment(row), translate("UpdateEnrollment", err)
}

func (s queries) DeleteEnrollment(ctx context.Context, courseID, enrollmentID uuid.UUID) error {
	affected, err := s.q.DeleteEnrollment(ctx, sqlcdb.DeleteEnrollmentParams{ID: enrollmentID, CourseID: courseID})
	return affectedOne("DeleteEnrollment", affected, err)
}

func (s queries) ListEnrollmentsByCohortSync(ctx context.Context, courseID, cohortSyncID uuid.UUID) ([]Enrollment, error) {
	rows, err := s.q.ListEnrollmentsByCohortSync(ctx, sqlcdb.ListEnrollmentsByCohortSyncParams{
		CourseID: courseID, CohortSyncID: cohortSyncID,
	})
	if err != nil {
		return nil, translate("ListEnrollmentsByCohortSync", err)
	}
	enrollments := make([]Enrollment, len(rows))
	for i, row := range rows {
		enrollments[i] = Enrollment(row)
	}
	return enrollments, nil
}

func (s queries) ListEnrollmentsByCohortSyncAndUsers(ctx context.Context, courseID, cohortSyncID uuid.UUID, userIDs []uuid.UUID) ([]Enrollment, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	rows, err := s.q.ListEnrollmentsByCohortSyncAndUsers(ctx, sqlcdb.ListEnrollmentsByCohortSyncAndUsersParams{
		CourseID: courseID, CohortSyncID: cohortSyncID, UserIds: userIDs,
	})
	if err != nil {
		return nil, translate("ListEnrollmentsByCohortSyncAndUsers", err)
	}
	enrollments := make([]Enrollment, len(rows))
	for i, row := range rows {
		enrollments[i] = Enrollment(row)
	}
	return enrollments, nil
}

func (s queries) ReassignCohortSyncEnrollment(ctx context.Context, courseID, enrollmentID, newCohortSyncID uuid.UUID, roleSlug string) (Enrollment, error) {
	row, err := s.q.ReassignCohortSyncEnrollment(ctx, sqlcdb.ReassignCohortSyncEnrollmentParams{
		ID: enrollmentID, CourseID: courseID, NewCohortSyncID: newCohortSyncID, RoleSlug: roleSlug,
	})
	return Enrollment(row), translate("ReassignCohortSyncEnrollment", err)
}

// ReferencedStorageKeys implements worker.KeyReporter for course cover images.
func (s queries) ReferencedStorageKeys(ctx context.Context) ([]string, error) {
	keys, err := s.q.ListReferencedCourseImageStorageKeys(ctx)
	if err != nil {
		return nil, fmt.Errorf("course.ReferencedStorageKeys: %w", err)
	}
	return keys, nil
}

// ---- groups ----

func (s queries) ListActivelyEnrolledAmong(ctx context.Context, courseID uuid.UUID, userIDs []uuid.UUID) ([]uuid.UUID, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	ids, err := s.q.ListActivelyEnrolledAmong(ctx, sqlcdb.ListActivelyEnrolledAmongParams{CourseID: courseID, UserIds: userIDs})
	return ids, translate("ListActivelyEnrolledAmong", err)
}

func (s queries) ListGroups(ctx context.Context, courseID, viewerID uuid.UUID, onlyMine bool) ([]Group, error) {
	rows, err := s.q.ListCourseGroups(ctx, sqlcdb.ListCourseGroupsParams{
		CourseID: courseID, ViewerID: viewerID, OnlyMine: onlyMine,
	})
	if err != nil {
		return nil, translate("ListGroups", err)
	}
	groups := make([]Group, len(rows))
	for i, row := range rows {
		groups[i] = Group(row)
	}
	return groups, nil
}

func (s queries) GetGroup(ctx context.Context, courseID, groupID, viewerID uuid.UUID) (Group, error) {
	row, err := s.q.GetCourseGroup(ctx, sqlcdb.GetCourseGroupParams{ID: groupID, CourseID: courseID, ViewerID: viewerID})
	return Group(row), translate("GetGroup", err)
}

func (s queries) LockGroup(ctx context.Context, courseID, groupID uuid.UUID) error {
	_, err := s.q.LockCourseGroup(ctx, sqlcdb.LockCourseGroupParams{ID: groupID, CourseID: courseID})
	return translate("LockGroup", err)
}

func groupFromRow(row sqlcdb.CreateCourseGroupRow) Group {
	return Group{
		ID: row.ID, CourseID: row.CourseID, Name: row.Name, IDNumber: row.IDNumber,
		Description: row.Description, CreatedBy: row.CreatedBy, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}
}

func (s queries) CreateGroup(ctx context.Context, group Group) (Group, error) {
	row, err := s.q.CreateCourseGroup(ctx, sqlcdb.CreateCourseGroupParams{
		ID: group.ID, CourseID: group.CourseID, Name: group.Name, IDNumber: group.IDNumber,
		Description: group.Description, CreatedBy: group.CreatedBy,
	})
	if err != nil {
		return Group{}, translate("CreateGroup", err)
	}
	return groupFromRow(row), nil
}

func (s queries) UpdateGroup(ctx context.Context, group Group) (Group, error) {
	row, err := s.q.UpdateCourseGroup(ctx, sqlcdb.UpdateCourseGroupParams{
		ID: group.ID, CourseID: group.CourseID, Name: group.Name, IDNumber: group.IDNumber,
		Description: group.Description,
	})
	if err != nil {
		return Group{}, translate("UpdateGroup", err)
	}
	return groupFromRow(sqlcdb.CreateCourseGroupRow(row)), nil
}

func (s queries) SoftDeleteGroup(ctx context.Context, courseID, groupID uuid.UUID) error {
	affected, err := s.q.SoftDeleteCourseGroup(ctx, sqlcdb.SoftDeleteCourseGroupParams{ID: groupID, CourseID: courseID})
	return affectedOne("SoftDeleteGroup", affected, err)
}

func (s queries) ClearGroupMembers(ctx context.Context, groupID uuid.UUID) error {
	return translate("ClearGroupMembers", s.q.ClearCourseGroupMembers(ctx, groupID))
}

func (s queries) ListGroupNames(ctx context.Context, courseID uuid.UUID) ([]string, error) {
	names, err := s.q.ListCourseGroupNames(ctx, courseID)
	return names, translate("ListGroupNames", err)
}

func (s queries) ListGroupMembers(ctx context.Context, groupID uuid.UUID) ([]GroupMember, error) {
	rows, err := s.q.ListCourseGroupMembers(ctx, groupID)
	if err != nil {
		return nil, translate("ListGroupMembers", err)
	}
	members := make([]GroupMember, len(rows))
	for i, row := range rows {
		members[i] = GroupMember{UserID: row.UserID, AddedAt: row.AddedAt, RoleSlug: row.RoleSlug}
	}
	return members, nil
}

func (s queries) AddGroupMembers(ctx context.Context, groupID uuid.UUID, userIDs []uuid.UUID) error {
	if len(userIDs) == 0 {
		return nil
	}
	_, err := s.q.AddCourseGroupMembers(ctx, sqlcdb.AddCourseGroupMembersParams{GroupID: groupID, UserIds: userIDs})
	return translate("AddGroupMembers", err)
}

func (s queries) RemoveGroupMember(ctx context.Context, groupID, userID uuid.UUID) error {
	affected, err := s.q.RemoveCourseGroupMember(ctx, sqlcdb.RemoveCourseGroupMemberParams{GroupID: groupID, UserID: userID})
	return affectedOne("RemoveGroupMember", affected, err)
}

func (s queries) RemoveUserFromGroups(ctx context.Context, courseID, userID uuid.UUID) error {
	return translate("RemoveUserFromGroups", s.q.RemoveUserFromCourseGroups(ctx,
		sqlcdb.RemoveUserFromCourseGroupsParams{CourseID: courseID, UserID: userID}))
}

func (s queries) ListUserGroupIDs(ctx context.Context, courseID, userID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := s.q.ListUserCourseGroupIDs(ctx, sqlcdb.ListUserCourseGroupIDsParams{CourseID: courseID, UserID: userID})
	return ids, translate("ListUserGroupIDs", err)
}

func (s queries) ListGroupedUserIDs(ctx context.Context, courseID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := s.q.ListGroupedUserIDs(ctx, courseID)
	return ids, translate("ListGroupedUserIDs", err)
}

// ListGroupMemberIDs returns the members of a live group of a live course, for
// the modules that filter their views by group. It is apperr.ErrNotFound when
// the group is not one of the course.
func (s queries) ListGroupMemberIDs(ctx context.Context, courseID, groupID uuid.UUID) ([]uuid.UUID, error) {
	if _, err := s.GetGroup(ctx, courseID, groupID, uuid.Nil); err != nil {
		return nil, err
	}
	ids, err := s.q.ListCourseGroupMemberIDs(ctx, sqlcdb.ListCourseGroupMemberIDsParams{GroupID: groupID, CourseID: courseID})
	return ids, translate("ListGroupMemberIDs", err)
}
