package iam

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
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

// InstallerAdminUsername is the username of the administrator that the web
// installer creates; they may also sign in with their email.
const InstallerAdminUsername = "admin"

// undefinedTable is the SQLSTATE of a query against a missing table.
const undefinedTable = "42P01"

// SystemAdminExists reports whether any account holds system_admin in the system
// context. A database without the IAM tables, not migrated yet, has none.
func SystemAdminExists(ctx context.Context, conn sqlcdb.DBTX) (bool, error) {
	exists, err := sqlcdb.New(conn).SystemAdminExists(ctx)
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == undefinedTable {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("iam.SystemAdminExists: %w", err)
	}
	return exists, nil
}

// CheckNewUser validates an account as CreateUser would, without saving it, so
// that the installer can reject bad input before it changes anything.
func CheckNewUser(input NewUser) error {
	_, err := normalizeNewUser(input)
	return err
}

// errAlreadyInstalled is returned instead of creating a second first
// administrator.
func errAlreadyInstalled() error {
	return apperr.Conflict("already_installed", "the database already has a system administrator")
}

// CreateFirstAdmin creates the first system administrator inside tx, which the
// caller commits. It fails with the conflict already_installed when any
// account already holds system_admin, so an existing installation is never
// taken over; concurrent installers wait for each other's transaction. No
// events are published: the installer runs before the event bus does.
func CreateFirstAdmin(ctx context.Context, tx pgx.Tx, input NewUser) (User, error) {
	input.RoleSlug = RoleSystemAdmin
	input, err := normalizeNewUser(input)
	if err != nil {
		return User{}, err
	}

	q := sqlcdb.New(tx)
	if err = q.LockInstallation(ctx); err != nil {
		return User{}, fmt.Errorf("iam.CreateFirstAdmin: lock: %w", err)
	}
	exists, err := q.SystemAdminExists(ctx)
	if err != nil {
		return User{}, fmt.Errorf("iam.CreateFirstAdmin: %w", err)
	}
	if exists {
		return User{}, errAlreadyInstalled()
	}

	hash, err := HashPassword(ctx, input.Password)
	if err != nil {
		return User{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return User{}, err
	}
	store := queries{q: q}
	now := time.Now().UTC()
	user, err := store.CreateUser(ctx, User{
		ID: id, Email: input.Email, Username: input.Username,
		FirstName: input.FirstName, LastName: input.LastName, PasswordHash: hash,
		AuthMethod: AuthManual, EmailVisibility: EmailVisibleToCourseParticipants,
		EmailVerifiedAt: &now, ApprovalStatus: ApprovalApproved,
	})
	if err != nil {
		return User{}, fmt.Errorf("iam.CreateFirstAdmin: %w", err)
	}
	if _, err = assign(ctx, store, id, RoleSystemAdmin, rbac.ContextSystem, nil); err != nil {
		return User{}, fmt.Errorf("iam.CreateFirstAdmin: %w", err)
	}
	return user, nil
}
