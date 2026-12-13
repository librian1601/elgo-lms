package attendance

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

// Repository stores attendance sessions and records in PostgreSQL.
type Repository struct {
	pool       *pgxpool.Pool
	queries    *sqlcdb.Queries
	activities ActivityWriter
}

// NewRepository creates a Repository.
func NewRepository(pool *pgxpool.Pool, activities ActivityWriter) *Repository {
	return &Repository{pool: pool, queries: sqlcdb.New(pool), activities: activities}
}

var _ Store = (*Repository)(nil)

type txQuerier struct {
	queries *sqlcdb.Queries
}

var _ Querier = (*txQuerier)(nil)

// InTx runs fn inside one PostgreSQL transaction.
func (r *Repository) InTx(ctx context.Context, fn func(Querier) error) error {
	return db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		return fn(&txQuerier{queries: r.queries.WithTx(tx)})
	})
}

// HaveRecords reports whether any live session of activityIDs already has an
// attendance record. Called by the course module's section deletion guardrail.
func (r *Repository) HaveRecords(ctx context.Context, tx pgx.Tx, activityIDs []uuid.UUID) (bool, error) {
	exists, err := r.queries.WithTx(tx).HaveAttendanceRecords(ctx, activityIDs)
	if err != nil {
		return false, fmt.Errorf("attendance.HaveRecords: %w", err)
	}
	return exists, nil
}

// CreateAttendance creates the attendance activity row in a transaction.
func (r *Repository) CreateAttendance(ctx context.Context, activity Activity) (Activity, error) {
	var created Activity
	err := db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		var txErr error
		created, txErr = r.activities.CreateActivity(ctx, tx, activity)
		return txErr
	})
	if err != nil {
		return Activity{}, fmt.Errorf("attendance.CreateAttendance: %w", err)
	}
	return created, nil
}

// UpdateAttendance updates the attendance activity row in a transaction.
func (r *Repository) UpdateAttendance(ctx context.Context, id uuid.UUID, changes ActivityChanges) (Activity, error) {
	var updated Activity
	err := db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		var txErr error
		updated, txErr = r.activities.UpdateActivity(ctx, tx, id, changes)
		return txErr
	})
	if err != nil {
		return Activity{}, fmt.Errorf("attendance.UpdateAttendance: %w", err)
	}
	return updated, nil
}

// CreateSession implements Store.
func (r *Repository) CreateSession(ctx context.Context, s Session) (Session, error) {
	return (&txQuerier{queries: r.queries}).CreateSession(ctx, s)
}

// GetSession implements Store.
func (r *Repository) GetSession(ctx context.Context, id uuid.UUID) (Session, error) {
	return (&txQuerier{queries: r.queries}).GetSession(ctx, id)
}

// LockSession implements Store.
func (r *Repository) LockSession(ctx context.Context, id uuid.UUID) (Session, error) {
	return (&txQuerier{queries: r.queries}).LockSession(ctx, id)
}

// ListSessions implements Store.
func (r *Repository) ListSessions(ctx context.Context, activityID uuid.UUID) ([]Session, error) {
	return (&txQuerier{queries: r.queries}).ListSessions(ctx, activityID)
}

// UpdateSession implements Store.
func (r *Repository) UpdateSession(ctx context.Context, s Session) (Session, error) {
	return (&txQuerier{queries: r.queries}).UpdateSession(ctx, s)
}

// SoftDeleteSession implements Store.
func (r *Repository) SoftDeleteSession(ctx context.Context, id uuid.UUID) error {
	return (&txQuerier{queries: r.queries}).SoftDeleteSession(ctx, id)
}

// ListSessionRecords implements Store.
func (r *Repository) ListSessionRecords(ctx context.Context, sessionID uuid.UUID) ([]Record, error) {
	return (&txQuerier{queries: r.queries}).ListSessionRecords(ctx, sessionID)
}

// ListActivityRecords implements Store.
func (r *Repository) ListActivityRecords(ctx context.Context, activityID uuid.UUID) ([]Record, error) {
	return (&txQuerier{queries: r.queries}).ListActivityRecords(ctx, activityID)
}

// ListUserActivityRecords implements Store.
func (r *Repository) ListUserActivityRecords(ctx context.Context, activityID, userID uuid.UUID) ([]Record, error) {
	return (&txQuerier{queries: r.queries}).ListUserActivityRecords(ctx, activityID, userID)
}

// GetSessionUserRecord implements Store.
func (r *Repository) GetSessionUserRecord(ctx context.Context, sessionID, userID uuid.UUID) (*Record, error) {
	return (&txQuerier{queries: r.queries}).GetSessionUserRecord(ctx, sessionID, userID)
}

// UpsertRecord implements Store.
func (r *Repository) UpsertRecord(ctx context.Context, rec Record) (Record, error) {
	return (&txQuerier{queries: r.queries}).UpsertRecord(ctx, rec)
}

// CreateSelfMarkRecord implements Store.
func (r *Repository) CreateSelfMarkRecord(ctx context.Context, rec Record) (Record, bool, error) {
	return (&txQuerier{queries: r.queries}).CreateSelfMarkRecord(ctx, rec)
}

func (q *txQuerier) CreateSession(ctx context.Context, s Session) (Session, error) {
	row, err := q.queries.CreateAttendanceSession(ctx, sqlcdb.CreateAttendanceSessionParams{
		ID:            s.ID,
		ActivityID:    s.ActivityID,
		Title:         s.Title,
		Description:   s.Description,
		StartsAt:      s.StartsAt.UTC(),
		EndsAt:        s.EndsAt.UTC(),
		AllowSelfMark: s.AllowSelfMark,
		SelfMarkCode:  s.SelfMarkCode,
	})
	if err != nil {
		return Session{}, fmt.Errorf("attendance.CreateSession: %w", err)
	}
	return toSession(row), nil
}

func (q *txQuerier) GetSession(ctx context.Context, id uuid.UUID) (Session, error) {
	row, err := q.queries.GetAttendanceSession(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, apperr.ErrNotFound
	}
	if err != nil {
		return Session{}, fmt.Errorf("attendance.GetSession: %w", err)
	}
	return toSession(row), nil
}

func (q *txQuerier) LockSession(ctx context.Context, id uuid.UUID) (Session, error) {
	row, err := q.queries.LockAttendanceSession(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, apperr.ErrNotFound
	}
	if err != nil {
		return Session{}, fmt.Errorf("attendance.LockSession: %w", err)
	}
	return toSession(row), nil
}

func (q *txQuerier) ListSessions(ctx context.Context, activityID uuid.UUID) ([]Session, error) {
	rows, err := q.queries.ListAttendanceSessions(ctx, activityID)
	if err != nil {
		return nil, fmt.Errorf("attendance.ListSessions: %w", err)
	}
	out := make([]Session, len(rows))
	for i, row := range rows {
		out[i] = toSession(row)
	}
	return out, nil
}

func (q *txQuerier) UpdateSession(ctx context.Context, s Session) (Session, error) {
	row, err := q.queries.UpdateAttendanceSession(ctx, sqlcdb.UpdateAttendanceSessionParams{
		ID:            s.ID,
		Title:         s.Title,
		Description:   s.Description,
		StartsAt:      s.StartsAt.UTC(),
		EndsAt:        s.EndsAt.UTC(),
		AllowSelfMark: s.AllowSelfMark,
		SelfMarkCode:  s.SelfMarkCode,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, apperr.ErrNotFound
	}
	if err != nil {
		return Session{}, fmt.Errorf("attendance.UpdateSession: %w", err)
	}
	return toSession(row), nil
}

func (q *txQuerier) SoftDeleteSession(ctx context.Context, id uuid.UUID) error {
	affected, err := q.queries.SoftDeleteAttendanceSession(ctx, id)
	if err != nil {
		return fmt.Errorf("attendance.SoftDeleteSession: %w", err)
	}
	if affected == 0 {
		return apperr.ErrNotFound
	}
	return nil
}

func (q *txQuerier) ListSessionRecords(ctx context.Context, sessionID uuid.UUID) ([]Record, error) {
	rows, err := q.queries.ListSessionAttendanceRecords(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("attendance.ListSessionRecords: %w", err)
	}
	return toRecords(rows), nil
}

func (q *txQuerier) ListActivityRecords(ctx context.Context, activityID uuid.UUID) ([]Record, error) {
	rows, err := q.queries.ListActivityAttendanceRecords(ctx, activityID)
	if err != nil {
		return nil, fmt.Errorf("attendance.ListActivityRecords: %w", err)
	}
	return toRecords(rows), nil
}

func (q *txQuerier) ListUserActivityRecords(ctx context.Context, activityID, userID uuid.UUID) ([]Record, error) {
	rows, err := q.queries.ListUserActivityAttendanceRecords(ctx, sqlcdb.ListUserActivityAttendanceRecordsParams{
		ActivityID: activityID, UserID: userID,
	})
	if err != nil {
		return nil, fmt.Errorf("attendance.ListUserActivityRecords: %w", err)
	}
	return toRecords(rows), nil
}

func (q *txQuerier) GetSessionUserRecord(ctx context.Context, sessionID, userID uuid.UUID) (*Record, error) {
	row, err := q.queries.GetSessionUserAttendanceRecord(ctx, sqlcdb.GetSessionUserAttendanceRecordParams{
		SessionID: sessionID, UserID: userID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("attendance.GetSessionUserRecord: %w", err)
	}
	rec := toRecord(row)
	return &rec, nil
}

func (q *txQuerier) UpsertRecord(ctx context.Context, rec Record) (Record, error) {
	row, err := q.queries.UpsertAttendanceRecord(ctx, sqlcdb.UpsertAttendanceRecordParams{
		ID:         rec.ID,
		SessionID:  rec.SessionID,
		UserID:     rec.UserID,
		Status:     rec.Status,
		Remarks:    rec.Remarks,
		MarkedBy:   rec.MarkedBy,
		MarkedAt:   rec.MarkedAt.UTC(),
		SelfMarked: rec.SelfMarked,
	})
	if err != nil {
		return Record{}, fmt.Errorf("attendance.UpsertRecord: %w", err)
	}
	return toRecord(row), nil
}

func (q *txQuerier) CreateSelfMarkRecord(ctx context.Context, rec Record) (Record, bool, error) {
	row, err := q.queries.CreateSelfMarkAttendanceRecord(ctx, sqlcdb.CreateSelfMarkAttendanceRecordParams{
		ID:        rec.ID,
		SessionID: rec.SessionID,
		UserID:    rec.UserID,
		Status:    rec.Status,
		MarkedBy:  rec.MarkedBy,
		MarkedAt:  rec.MarkedAt.UTC(),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Record{}, false, nil
	}
	if err != nil {
		return Record{}, false, fmt.Errorf("attendance.CreateSelfMarkRecord: %w", err)
	}
	return toRecord(row), true, nil
}

func toSession(row sqlcdb.AttendanceSession) Session {
	return Session{
		ID:            row.ID,
		ActivityID:    row.ActivityID,
		Title:         row.Title,
		Description:   row.Description,
		StartsAt:      row.StartsAt.UTC(),
		EndsAt:        row.EndsAt.UTC(),
		AllowSelfMark: row.AllowSelfMark,
		SelfMarkCode:  cloneString(row.SelfMarkCode),
		CreatedAt:     row.CreatedAt.UTC(),
		UpdatedAt:     row.UpdatedAt.UTC(),
	}
}

func toRecord(row sqlcdb.AttendanceRecord) Record {
	return Record{
		ID:         row.ID,
		SessionID:  row.SessionID,
		UserID:     row.UserID,
		Status:     row.Status,
		Remarks:    row.Remarks,
		MarkedBy:   row.MarkedBy,
		MarkedAt:   row.MarkedAt.UTC(),
		SelfMarked: row.SelfMarked,
	}
}

func toRecords(rows []sqlcdb.AttendanceRecord) []Record {
	out := make([]Record, len(rows))
	for i, row := range rows {
		out[i] = toRecord(row)
	}
	return out
}

func cloneString(s *string) *string {
	if s == nil {
		return nil
	}
	v := *s
	return &v
}
