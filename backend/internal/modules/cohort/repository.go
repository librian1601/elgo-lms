package cohort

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
	uniqueViolation        = "23505"
	constraintIDNumber     = "uq_cohorts_id_number_active"
	constraintCourseCohort = "uq_course_cohort_syncs_course_cohort"
)

// Repository persists cohort tables using sqlc queries.
type Repository struct {
	queries
	pool *pgxpool.Pool
}

var _ Store = (*Repository)(nil)

// NewRepository creates a Repository on pool.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{queries: queries{q: sqlcdb.New(pool)}, pool: pool}
}

// InTx runs fn in a single PostgreSQL transaction.
func (r *Repository) InTx(ctx context.Context, fn func(Querier) error) error {
	return db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		return fn(queries{q: sqlcdb.New(tx)})
	})
}

type queries struct {
	q *sqlcdb.Queries
}

func translate(operation string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("cohort.%s: %w", operation, apperr.ErrNotFound)
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		switch pgErr.ConstraintName {
		case constraintIDNumber:
			return fmt.Errorf("cohort.%s: %w", operation,
				apperr.Conflict(CodeIDNumberTaken, "a cohort with this ID number already exists"))
		case constraintCourseCohort:
			return fmt.Errorf("cohort.%s: %w", operation,
				apperr.Conflict(CodeCohortSyncExists, "this cohort is already synced to the course"))
		default:
			return fmt.Errorf("cohort.%s: %s: %w", operation, pgErr.ConstraintName, apperr.ErrConflict)
		}
	}
	return fmt.Errorf("cohort.%s: %w", operation, err)
}

func affectedOne(operation string, affected int64, err error) error {
	if err == nil && affected == 0 {
		err = pgx.ErrNoRows
	}
	return translate(operation, err)
}

func cohortFromRow(row sqlcdb.GetCohortRow) Cohort {
	return Cohort{
		ID:          row.ID,
		Name:        row.Name,
		IDNumber:    row.IDNumber,
		Description: row.Description,
		Scope:       row.Scope,
		CategoryID:  row.CategoryID,
		Visible:     row.Visible,
		MemberCount: row.MemberCount,
		CreatedBy:   row.CreatedBy,
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}
}

func cohortFromMutation(row sqlcdb.CreateCohortRow) Cohort {
	return Cohort{
		ID:          row.ID,
		Name:        row.Name,
		IDNumber:    row.IDNumber,
		Description: row.Description,
		Scope:       row.Scope,
		CategoryID:  row.CategoryID,
		Visible:     row.Visible,
		CreatedBy:   row.CreatedBy,
		CreatedAt:   row.CreatedAt,
		UpdatedAt:   row.UpdatedAt,
	}
}

func (s queries) GetCohort(ctx context.Context, id uuid.UUID) (Cohort, error) {
	row, err := s.q.GetCohort(ctx, id)
	return cohortFromRow(row), translate("GetCohort", err)
}

func (s queries) LockCohort(ctx context.Context, id uuid.UUID) (Cohort, error) {
	row, err := s.q.LockCohort(ctx, id)
	return cohortFromMutation(sqlcdb.CreateCohortRow(row)), translate("LockCohort", err)
}

func (s queries) ListCohortsByIDNumbers(ctx context.Context, idNumbersLower []string) ([]ResolvedCohort, error) {
	if len(idNumbersLower) == 0 {
		return nil, nil
	}
	rows, err := s.q.ListCohortsByIDNumbers(ctx, idNumbersLower)
	if err != nil {
		return nil, translate("ListCohortsByIDNumbers", err)
	}
	out := make([]ResolvedCohort, 0, len(rows))
	for _, row := range rows {
		if row.IDNumber == nil {
			continue
		}
		out = append(out, ResolvedCohort{
			ID:         row.ID,
			Name:       row.Name,
			IDNumber:   *row.IDNumber,
			Scope:      row.Scope,
			CategoryID: row.CategoryID,
			Visible:    row.Visible,
		})
	}
	return out, nil
}

func nonNilUUIDs(ids []uuid.UUID) []uuid.UUID {
	if ids == nil {
		return []uuid.UUID{}
	}
	return ids
}

func (s queries) ListCohorts(ctx context.Context, query ListQuery) ([]Cohort, int64, error) {
	visCats := nonNilUUIDs(query.VisibleCategoryIDs)
	hidCats := nonNilUUIDs(query.HiddenCategoryIDs)
	rows, err := s.q.ListCohorts(ctx, sqlcdb.ListCohortsParams{
		SeeAllVisible:      query.SeeAllVisible,
		SeeAllHidden:       query.SeeAllHidden,
		SeeSystemVisible:   query.SeeSystemVisible,
		SeeSystemHidden:    query.SeeSystemHidden,
		VisibleCategoryIds: visCats,
		HiddenCategoryIds:  hidCats,
		Scope:              query.Scope,
		CategoryID:         query.CategoryID,
		SearchPattern:      query.SearchPattern,
		PageLimit:          query.Page.Limit,
		PageOffset:         query.Page.Offset,
	})
	if err != nil {
		return nil, 0, translate("ListCohorts", err)
	}
	total, err := s.q.CountCohorts(ctx, sqlcdb.CountCohortsParams{
		SeeAllVisible:      query.SeeAllVisible,
		SeeAllHidden:       query.SeeAllHidden,
		SeeSystemVisible:   query.SeeSystemVisible,
		SeeSystemHidden:    query.SeeSystemHidden,
		VisibleCategoryIds: visCats,
		HiddenCategoryIds:  hidCats,
		Scope:              query.Scope,
		CategoryID:         query.CategoryID,
		SearchPattern:      query.SearchPattern,
	})
	if err != nil {
		return nil, 0, translate("ListCohorts", err)
	}
	cohorts := make([]Cohort, len(rows))
	for i, row := range rows {
		cohorts[i] = cohortFromRow(sqlcdb.GetCohortRow(row))
	}
	return cohorts, total, nil
}

func (s queries) CreateCohort(ctx context.Context, cohort Cohort) (Cohort, error) {
	row, err := s.q.CreateCohort(ctx, sqlcdb.CreateCohortParams{
		ID:          cohort.ID,
		Name:        cohort.Name,
		IDNumber:    cohort.IDNumber,
		Description: cohort.Description,
		Scope:       cohort.Scope,
		CategoryID:  cohort.CategoryID,
		Visible:     cohort.Visible,
		CreatedBy:   cohort.CreatedBy,
	})
	return cohortFromMutation(row), translate("CreateCohort", err)
}

func (s queries) UpdateCohort(ctx context.Context, cohort Cohort) (Cohort, error) {
	row, err := s.q.UpdateCohort(ctx, sqlcdb.UpdateCohortParams{
		ID:          cohort.ID,
		Name:        cohort.Name,
		IDNumber:    cohort.IDNumber,
		Description: cohort.Description,
		Scope:       cohort.Scope,
		CategoryID:  cohort.CategoryID,
		Visible:     cohort.Visible,
	})
	return cohortFromMutation(sqlcdb.CreateCohortRow(row)), translate("UpdateCohort", err)
}

func (s queries) SoftDeleteCohort(ctx context.Context, id uuid.UUID) error {
	affected, err := s.q.SoftDeleteCohort(ctx, id)
	return affectedOne("SoftDeleteCohort", affected, err)
}

func (s queries) ListCohortMembers(ctx context.Context, cohortID uuid.UUID) ([]MemberRecord, error) {
	rows, err := s.q.ListCohortMembers(ctx, cohortID)
	if err != nil {
		return nil, translate("ListCohortMembers", err)
	}
	out := make([]MemberRecord, len(rows))
	for i, row := range rows {
		out[i] = MemberRecord(row)
	}
	return out, nil
}

func (s queries) AddCohortMembers(ctx context.Context, cohortID uuid.UUID, userIDs []uuid.UUID, addedBy *uuid.UUID) ([]uuid.UUID, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	added, err := s.q.AddCohortMembers(ctx, sqlcdb.AddCohortMembersParams{
		CohortID: cohortID,
		UserIds:  userIDs,
		AddedBy:  addedBy,
	})
	return added, translate("AddCohortMembers", err)
}

func (s queries) RemoveCohortMembers(ctx context.Context, cohortID uuid.UUID, userIDs []uuid.UUID) ([]uuid.UUID, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	removed, err := s.q.RemoveCohortMembers(ctx, sqlcdb.RemoveCohortMembersParams{
		CohortID: cohortID,
		UserIds:  userIDs,
	})
	return removed, translate("RemoveCohortMembers", err)
}

func courseCohortSyncFrom(row sqlcdb.ListCourseCohortSyncsRow) CourseCohortSync {
	return CourseCohortSync{
		SyncLink: SyncLink{
			ID:        row.ID,
			CourseID:  row.CourseID,
			CohortID:  row.CohortID,
			RoleSlug:  row.RoleSlug,
			CreatedBy: row.CreatedBy,
			CreatedAt: row.CreatedAt,
		},
		CohortName:       row.CohortName,
		CohortIDNumber:   row.CohortIDNumber,
		CohortScope:      row.CohortScope,
		CohortCategoryID: row.CohortCategoryID,
		CohortVisible:    row.CohortVisible,
		MemberCount:      row.MemberCount,
	}
}

func (s queries) ListCourseCohortSyncs(ctx context.Context, courseID uuid.UUID) ([]CourseCohortSync, error) {
	rows, err := s.q.ListCourseCohortSyncs(ctx, courseID)
	if err != nil {
		return nil, translate("ListCourseCohortSyncs", err)
	}
	out := make([]CourseCohortSync, len(rows))
	for i, row := range rows {
		out[i] = courseCohortSyncFrom(row)
	}
	return out, nil
}

func (s queries) GetCourseCohortSync(ctx context.Context, courseID, syncID uuid.UUID) (CourseCohortSync, error) {
	row, err := s.q.GetCourseCohortSync(ctx, sqlcdb.GetCourseCohortSyncParams{ID: syncID, CourseID: courseID})
	return courseCohortSyncFrom(sqlcdb.ListCourseCohortSyncsRow(row)), translate("GetCourseCohortSync", err)
}

func (s queries) ListSyncsByCohort(ctx context.Context, cohortID uuid.UUID) ([]SyncLink, error) {
	rows, err := s.q.ListSyncsByCohort(ctx, cohortID)
	if err != nil {
		return nil, translate("ListSyncsByCohort", err)
	}
	out := make([]SyncLink, len(rows))
	for i, row := range rows {
		out[i] = SyncLink(row)
	}
	return out, nil
}

func (s queries) CreateCourseCohortSync(ctx context.Context, link SyncLink) (SyncLink, error) {
	row, err := s.q.CreateCourseCohortSync(ctx, sqlcdb.CreateCourseCohortSyncParams{
		ID:        link.ID,
		CourseID:  link.CourseID,
		CohortID:  link.CohortID,
		RoleSlug:  link.RoleSlug,
		CreatedBy: link.CreatedBy,
	})
	return SyncLink(row), translate("CreateCourseCohortSync", err)
}

func (s queries) DeleteCourseCohortSync(ctx context.Context, courseID, syncID uuid.UUID) error {
	affected, err := s.q.DeleteCourseCohortSync(ctx, sqlcdb.DeleteCourseCohortSyncParams{ID: syncID, CourseID: courseID})
	return affectedOne("DeleteCourseCohortSync", affected, err)
}

func (s queries) DeleteSyncsByCohort(ctx context.Context, cohortID uuid.UUID) ([]SyncLink, error) {
	rows, err := s.q.DeleteSyncsByCohort(ctx, cohortID)
	if err != nil {
		return nil, translate("DeleteSyncsByCohort", err)
	}
	out := make([]SyncLink, len(rows))
	for i, row := range rows {
		out[i] = SyncLink(row)
	}
	return out, nil
}

func (s queries) ListAlternativeCourseSyncs(ctx context.Context, courseID, excludeSyncID uuid.UUID, userIDs []uuid.UUID) ([]AlternativeSync, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	rows, err := s.q.ListAlternativeCourseSyncs(ctx, sqlcdb.ListAlternativeCourseSyncsParams{
		CourseID:      courseID,
		ExcludeSyncID: excludeSyncID,
		UserIds:       userIDs,
	})
	if err != nil {
		return nil, translate("ListAlternativeCourseSyncs", err)
	}
	out := make([]AlternativeSync, len(rows))
	for i, row := range rows {
		out[i] = AlternativeSync{UserID: row.UserID, SyncID: row.SyncID, RoleSlug: row.RoleSlug}
	}
	return out, nil
}
