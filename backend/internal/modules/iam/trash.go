package iam

// The recycle bin (modules/trash) lists, restores and purges deleted accounts
// through the methods of this file. Unlike the rest of the module they reach
// deleted rows; the recycle bin checks the permission. Everything but the
// restore works in the recycle bin's transaction.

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
	// CodeEmailConflict: a live account now holds the email of the deleted one.
	CodeEmailConflict = "email_conflict"
	// CodeUsernameConflict: a live account now holds its username.
	CodeUsernameConflict = "username_conflict"
	// CodeEntityInUse: courses, activities, course media or bank questions
	// still name the account as their author.
	CodeEntityInUse = "entity_in_use"
)

// DeletedUser is one deleted account of the recycle bin. EmailTaken and
// UsernameTaken report that a live account now holds the name.
type DeletedUser struct {
	ID            uuid.UUID
	Email         string
	Username      string
	FullName      string
	DeletedAt     time.Time
	EmailTaken    bool
	UsernameTaken bool
}

// StoredAvatar is the stored picture of an account.
type StoredAvatar struct {
	UserID uuid.UUID
	Key    string
}

// ListDeletedUsers returns the deleted accounts whose email, username or full
// name matches pattern (an ILIKE pattern, "" for all), most recently deleted
// first.
func (r *Repository) ListDeletedUsers(ctx context.Context, tx pgx.Tx, pattern string, limit, offset int32) ([]DeletedUser, error) {
	rows, err := sqlcdb.New(tx).ListDeletedUsers(ctx, sqlcdb.ListDeletedUsersParams{
		SearchPattern: pattern, PageLimit: limit, PageOffset: offset,
	})
	if err != nil {
		return nil, translate("ListDeletedUsers", err)
	}
	found := make([]DeletedUser, len(rows))
	for i, row := range rows {
		found[i] = DeletedUser(row)
	}
	return found, nil
}

// CountDeletedUsers counts what ListDeletedUsers lists.
func (r *Repository) CountDeletedUsers(ctx context.Context, tx pgx.Tx, pattern string) (int64, error) {
	n, err := sqlcdb.New(tx).CountDeletedUsers(ctx, pattern)
	return n, translate("CountDeletedUsers", err)
}

// ListUsersDeletedBefore returns up to limit accounts deleted before cutoff,
// oldest first.
func (r *Repository) ListUsersDeletedBefore(ctx context.Context, tx pgx.Tx, cutoff time.Time, limit int32) ([]uuid.UUID, error) {
	ids, err := sqlcdb.New(tx).ListUsersDeletedBefore(ctx, sqlcdb.ListUsersDeletedBeforeParams{Before: cutoff, PageLimit: limit})
	return ids, translate("ListUsersDeletedBefore", err)
}

// AvatarFiles returns the stored pictures of userIDs, deleted or not.
func (r *Repository) AvatarFiles(ctx context.Context, tx pgx.Tx, userIDs []uuid.UUID) ([]StoredAvatar, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	rows, err := sqlcdb.New(tx).ListUserAvatarFiles(ctx, userIDs)
	if err != nil {
		return nil, translate("AvatarFiles", err)
	}
	avatars := make([]StoredAvatar, len(rows))
	for i, row := range rows {
		avatars[i] = StoredAvatar{UserID: row.ID, Key: row.StorageKey}
	}
	return avatars, nil
}

// RestoreDeletedUser brings a deleted account back as it was, with its roles,
// enrolments and picture. The sessions revoked on deletion stay revoked: the
// person signs in again. It returns apperr.ErrNotFound unless the account is
// deleted, and a ConflictError CodeEmailConflict or CodeUsernameConflict when a
// live account now holds its email or username.
func (r *Repository) RestoreDeletedUser(ctx context.Context, id uuid.UUID) error {
	err := db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := sqlcdb.New(tx)
		found, err := q.LockDeletedUser(ctx, id)
		if err != nil {
			return err
		}
		taken, err := q.UserNamesTaken(ctx, sqlcdb.UserNamesTakenParams{ID: id, Email: found.Email, Username: found.Username})
		if err != nil {
			return err
		}
		switch {
		case taken.EmailTaken:
			return emailConflict()
		case taken.UsernameTaken:
			return usernameConflict()
		}
		n, err := q.RestoreUser(ctx, id)
		if err == nil && n == 0 {
			err = pgx.ErrNoRows
		}
		return err
	})
	if err == nil {
		return nil
	}
	var conflict *apperr.ConflictError
	if errors.As(err, &conflict) {
		return fmt.Errorf("iam.RestoreDeletedUser: %w", err)
	}
	// Another account took the name between the check and the update.
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation {
		if pgErr.ConstraintName == "uq_users_username_active" {
			return fmt.Errorf("iam.RestoreDeletedUser: %w", usernameConflict())
		}
		return fmt.Errorf("iam.RestoreDeletedUser: %w", emailConflict())
	}
	return translate("RestoreDeletedUser", err)
}

func emailConflict() error {
	return apperr.Conflict(CodeEmailConflict, "a live account now uses the email of this account")
}

func usernameConflict() error {
	return apperr.Conflict(CodeUsernameConflict, "a live account now uses the username of this account")
}

// LockDeletedUserInTx locks a deleted account until tx ends and returns its
// username. It returns apperr.ErrNotFound unless the account is deleted.
func (r *Repository) LockDeletedUserInTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) (string, error) {
	row, err := sqlcdb.New(tx).LockDeletedUser(ctx, id)
	return row.Username, translate("LockDeletedUserInTx", err)
}

// PurgeUserInTx removes a deleted account for good, with what cascades from
// it: roles, sessions, enrolments, submissions, attempts and grades. While
// courses, activities, course media or bank questions name it as their author
// it returns a ConflictError CodeEntityInUse, and tx can only be rolled back.
func (r *Repository) PurgeUserInTx(ctx context.Context, tx pgx.Tx, id uuid.UUID) error {
	n, err := sqlcdb.New(tx).PurgeUser(ctx, id)
	if stillReferenced(err) {
		return fmt.Errorf("iam.PurgeUserInTx: %w", apperr.Conflict(CodeEntityInUse,
			"courses, activities or questions still name this account as their author"))
	}
	if err == nil && n == 0 {
		err = pgx.ErrNoRows
	}
	return translate("PurgeUserInTx", err)
}
