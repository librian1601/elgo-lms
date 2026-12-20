package assignment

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

// ActivityWriter lets the activity module write its own table inside the
// transaction that writes an assignment, so that one never exists without the
// other.
type ActivityWriter interface {
	CreateActivity(ctx context.Context, tx pgx.Tx, activity Activity) (Activity, error)
	UpdateActivity(ctx context.Context, tx pgx.Tx, id uuid.UUID, changes ActivityChanges) (Activity, error)
}

// Repository persists the assignment tables. It translates driver errors into
// apperr sentinels.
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

// InTx runs fn in one transaction. A nil result means it was committed. fn must
// not use anything that needs a second connection.
func (r *Repository) InTx(ctx context.Context, fn func(Querier) error) error {
	return db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		return fn(queries{q: sqlcdb.New(tx), tx: tx, activities: r.activities})
	})
}

// CreateActivity is only available inside InTx.
func (r *Repository) CreateActivity(context.Context, Activity) (Activity, error) {
	return Activity{}, errors.New("assignment.CreateActivity: requires a transaction")
}

// UpdateActivity is only available inside InTx.
func (r *Repository) UpdateActivity(context.Context, uuid.UUID, ActivityChanges) (Activity, error) {
	return Activity{}, errors.New("assignment.UpdateActivity: requires a transaction")
}

// HaveSubmissions reports whether any of the assignments, deleted ones
// included, has a submission. It is for other modules, which ask inside their
// own transaction and must not read the submissions themselves.
func (r *Repository) HaveSubmissions(ctx context.Context, tx pgx.Tx, assignmentIDs []uuid.UUID) (bool, error) {
	found, err := sqlcdb.New(tx).AssignmentsHaveSubmissions(ctx, assignmentIDs)
	return found, translate("HaveSubmissions", err)
}

// queries implements Querier on either the pool or a transaction.
type queries struct {
	q          *sqlcdb.Queries
	tx         pgx.Tx
	activities ActivityWriter
}

// The activity module reports its own domain errors, which pass through.
func (s queries) CreateActivity(ctx context.Context, activity Activity) (Activity, error) {
	return s.activities.CreateActivity(ctx, s.tx, activity)
}

func (s queries) UpdateActivity(ctx context.Context, id uuid.UUID, changes ActivityChanges) (Activity, error) {
	return s.activities.UpdateActivity(ctx, s.tx, id, changes)
}

func translate(operation string, err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("assignment.%s: %w", operation, apperr.ErrNotFound)
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case uniqueViolation, deadlockDetected:
			return fmt.Errorf("assignment.%s: %w: %w", operation, apperr.ErrConflict, err)
		case foreignKeyViolation:
			// The assignment or the user was removed while the request was running.
			return fmt.Errorf("assignment.%s: %w: %w", operation, apperr.ErrNotFound, err)
		}
	}
	return fmt.Errorf("assignment.%s: %w", operation, err)
}

// ---- assignments ----

func (s queries) GetAssignment(ctx context.Context, activityID uuid.UUID) (Settings, error) {
	row, err := s.q.GetAssignment(ctx, activityID)
	return Settings(row), translate("GetAssignment", err)
}

func (s queries) LockAssignmentForShare(ctx context.Context, activityID uuid.UUID) (Settings, error) {
	row, err := s.q.LockAssignmentForShare(ctx, activityID)
	return Settings(row), translate("LockAssignmentForShare", err)
}

func (s queries) LockAssignmentForUpdate(ctx context.Context, activityID uuid.UUID) (Settings, error) {
	row, err := s.q.LockAssignmentForUpdate(ctx, activityID)
	return Settings(row), translate("LockAssignmentForUpdate", err)
}

func (s queries) CreateAssignment(ctx context.Context, settings Settings) (Settings, error) {
	row, err := s.q.CreateAssignment(ctx, sqlcdb.CreateAssignmentParams{
		ActivityID: settings.ActivityID, Instructions: settings.Instructions,
		SubmissionType: settings.SubmissionType, MaxScore: settings.MaxScore, DueAt: settings.DueAt,
		AllowLate: settings.AllowLate, LateCutoffAt: settings.LateCutoffAt,
		MaxFileSizeBytes: settings.MaxFileSizeBytes,
	})
	return Settings(row), translate("CreateAssignment", err)
}

func (s queries) UpdateAssignment(ctx context.Context, settings Settings) (Settings, error) {
	row, err := s.q.UpdateAssignment(ctx, sqlcdb.UpdateAssignmentParams{
		ActivityID: settings.ActivityID, Instructions: settings.Instructions,
		SubmissionType: settings.SubmissionType, MaxScore: settings.MaxScore, DueAt: settings.DueAt,
		AllowLate: settings.AllowLate, LateCutoffAt: settings.LateCutoffAt,
		MaxFileSizeBytes: settings.MaxFileSizeBytes,
	})
	return Settings(row), translate("UpdateAssignment", err)
}

// ---- submissions ----

func (s queries) LockSubmissionSlot(ctx context.Context, assignmentID, userID uuid.UUID) error {
	return translate("LockSubmissionSlot", s.q.LockSubmissionSlot(ctx,
		"assignment.submission:"+assignmentID.String()+":"+userID.String()))
}

func (s queries) GetSubmissionByUser(ctx context.Context, assignmentID, userID uuid.UUID) (Submission, error) {
	row, err := s.q.GetSubmissionByUser(ctx,
		sqlcdb.GetSubmissionByUserParams{AssignmentID: assignmentID, UserID: userID})
	return Submission(row), translate("GetSubmissionByUser", err)
}

func (s queries) LockSubmissionByUser(ctx context.Context, assignmentID, userID uuid.UUID) (Submission, error) {
	row, err := s.q.LockSubmissionByUser(ctx,
		sqlcdb.LockSubmissionByUserParams{AssignmentID: assignmentID, UserID: userID})
	return Submission(row), translate("LockSubmissionByUser", err)
}

func (s queries) LockSubmission(ctx context.Context, assignmentID, submissionID uuid.UUID) (Submission, error) {
	row, err := s.q.LockSubmission(ctx, sqlcdb.LockSubmissionParams{ID: submissionID, AssignmentID: assignmentID})
	return Submission(row), translate("LockSubmission", err)
}

func (s queries) CreateSubmission(ctx context.Context, submission Submission) (Submission, error) {
	row, err := s.q.CreateSubmission(ctx, sqlcdb.CreateSubmissionParams{
		ID: submission.ID, AssignmentID: submission.AssignmentID, UserID: submission.UserID,
		TextContent: submission.TextContent, StorageKey: submission.StorageKey, FileName: submission.FileName,
		MimeType: submission.MimeType, FileSize: submission.FileSize,
		SubmittedAt: submission.SubmittedAt, IsLate: submission.IsLate,
	})
	return Submission(row), translate("CreateSubmission", err)
}

func (s queries) ReplaceSubmission(ctx context.Context, submission Submission) (Submission, error) {
	row, err := s.q.ReplaceSubmission(ctx, sqlcdb.ReplaceSubmissionParams{
		ID: submission.ID, TextContent: submission.TextContent, StorageKey: submission.StorageKey,
		FileName: submission.FileName, MimeType: submission.MimeType, FileSize: submission.FileSize,
		SubmittedAt: submission.SubmittedAt, IsLate: submission.IsLate,
	})
	return Submission(row), translate("ReplaceSubmission", err)
}

func (s queries) GradeSubmission(ctx context.Context, submission Submission) (Submission, error) {
	if submission.Score == nil || submission.GradedBy == nil || submission.GradedAt == nil {
		return Submission{}, errors.New("assignment.GradeSubmission: incomplete grade")
	}
	row, err := s.q.GradeSubmission(ctx, sqlcdb.GradeSubmissionParams{
		ID: submission.ID, Score: *submission.Score, Feedback: submission.Feedback,
		GradedBy: *submission.GradedBy, GradedAt: *submission.GradedAt,
	})
	return Submission(row), translate("GradeSubmission", err)
}

func (s queries) HighestScore(ctx context.Context, assignmentID uuid.UUID) (float64, error) {
	score, err := s.q.GetHighestScore(ctx, assignmentID)
	return score, translate("HighestScore", err)
}

func (s queries) ListSubmissions(ctx context.Context, assignmentID uuid.UUID, filter SubmissionFilter, page Page) ([]Submission, int64, error) {
	users := filter.UserIDs
	if users == nil {
		users = []uuid.UUID{}
	}
	rows, err := s.q.ListSubmissions(ctx, sqlcdb.ListSubmissionsParams{
		AssignmentID: assignmentID, Status: filter.Status, FilterUsers: filter.OnlyUsers, UserIds: users,
		PageLimit: page.Limit, PageOffset: page.Offset,
	})
	if err != nil {
		return nil, 0, translate("ListSubmissions", err)
	}
	total, err := s.q.CountSubmissions(ctx, sqlcdb.CountSubmissionsParams{
		AssignmentID: assignmentID, Status: filter.Status, FilterUsers: filter.OnlyUsers, UserIds: users,
	})
	if err != nil {
		return nil, 0, translate("ListSubmissions", err)
	}
	submissions := make([]Submission, len(rows))
	for i, row := range rows {
		submissions[i] = Submission(row)
	}
	return submissions, total, nil
}

// ReferencedStorageKeys implements worker.KeyReporter for assignment submissions.
func (s queries) ReferencedStorageKeys(ctx context.Context) ([]string, error) {
	keys, err := s.q.ListReferencedSubmissionStorageKeys(ctx)
	if err != nil {
		return nil, fmt.Errorf("assignment.ReferencedStorageKeys: %w", err)
	}
	return keys, nil
}
