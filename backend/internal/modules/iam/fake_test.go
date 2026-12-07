package iam

import (
	"context"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

// fakeData is the in-memory database. Methods not used by a test are left to the
// embedded nil Querier.
type fakeData struct {
	Querier
	users       map[uuid.UUID]User
	deleted     map[uuid.UUID]bool
	tokens      map[uuid.UUID]RefreshToken
	assignments map[uuid.UUID]RoleAssignment
}

func (d *fakeData) snapshot() fakeData {
	return fakeData{
		users: maps.Clone(d.users), deleted: maps.Clone(d.deleted),
		tokens: maps.Clone(d.tokens), assignments: maps.Clone(d.assignments),
	}
}

// fakeStore runs transactions one at a time and rolls them back on error.
type fakeStore struct {
	mu sync.Mutex
	*fakeData
	commitErr error
}

func newFakeStore() *fakeStore {
	return &fakeStore{fakeData: &fakeData{
		users: map[uuid.UUID]User{}, deleted: map[uuid.UUID]bool{},
		tokens: map[uuid.UUID]RefreshToken{}, assignments: map[uuid.UUID]RoleAssignment{},
	}}
}

func (f *fakeStore) InTx(_ context.Context, fn func(Querier) error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	before := f.snapshot()
	err := fn(f.fakeData)
	if err == nil {
		err = f.commitErr
	}
	if err != nil {
		*f.fakeData = before
	}
	return err
}

func (d *fakeData) GetUser(_ context.Context, id uuid.UUID) (User, error) {
	user, ok := d.users[id]
	if !ok || d.deleted[id] {
		return User{}, apperr.ErrNotFound
	}
	return user, nil
}

func (d *fakeData) LockUser(ctx context.Context, id uuid.UUID) (User, error) {
	return d.GetUser(ctx, id)
}

func (d *fakeData) GetUserByLogin(_ context.Context, login string) (User, error) {
	for id, user := range d.users {
		if !d.deleted[id] && (strings.EqualFold(user.Email, login) || user.Username == strings.ToLower(login)) {
			return user, nil
		}
	}
	return User{}, apperr.ErrNotFound
}

func (d *fakeData) CreateUser(_ context.Context, user User) (User, error) {
	for _, existing := range d.users {
		if strings.EqualFold(existing.Email, user.Email) || existing.Username == user.Username {
			return User{}, apperr.ErrConflict
		}
	}
	d.users[user.ID] = user
	return user, nil
}

func (d *fakeData) UpdateUser(_ context.Context, user User) (User, error) {
	d.users[user.ID] = user
	return user, nil
}

func (d *fakeData) SoftDeleteUser(ctx context.Context, id uuid.UUID) error {
	if _, err := d.GetUser(ctx, id); err != nil {
		return err
	}
	d.deleted[id] = true
	return nil
}

func (d *fakeData) CreateRefreshToken(_ context.Context, token RefreshToken) error {
	d.tokens[token.ID] = token
	return nil
}

func (d *fakeData) GetRefreshToken(_ context.Context, hash string) (RefreshToken, error) {
	for _, token := range d.tokens {
		if token.TokenHash == hash {
			return token, nil
		}
	}
	return RefreshToken{}, apperr.ErrNotFound
}

func (d *fakeData) MarkRefreshTokenReplaced(_ context.Context, id, next uuid.UUID) error {
	token := d.tokens[id]
	now := time.Now()
	token.RevokedAt, token.ReplacedByID = &now, &next
	d.tokens[id] = token
	return nil
}

func (d *fakeData) revoke(match func(RefreshToken) bool) {
	now := time.Now()
	for id, token := range d.tokens {
		if token.RevokedAt == nil && match(token) {
			token.RevokedAt = &now
			d.tokens[id] = token
		}
	}
}

func (d *fakeData) RevokeTokenFamily(_ context.Context, familyID uuid.UUID) error {
	d.revoke(func(t RefreshToken) bool { return t.FamilyID == familyID })
	return nil
}

func (d *fakeData) RevokeUserTokens(_ context.Context, userID uuid.UUID) error {
	d.revoke(func(t RefreshToken) bool { return t.UserID == userID })
	return nil
}

func (d *fakeData) SessionActive(ctx context.Context, userID, familyID uuid.UUID, now time.Time) (bool, error) {
	if user, err := d.GetUser(ctx, userID); err != nil || !user.IsActive {
		return false, nil //nolint:nilerr // like the query, an unknown user has no session
	}
	for _, token := range d.tokens {
		if token.UserID == userID && token.FamilyID == familyID && token.RevokedAt == nil && now.Before(token.ExpiresAt) {
			return true, nil
		}
	}
	return false, nil
}

func (d *fakeData) GetRoleBySlug(_ context.Context, slug string) (Role, error) {
	if !slices.Contains([]string{RoleSystemAdmin, "teacher", "student"}, slug) {
		return Role{}, apperr.ErrNotFound
	}
	return Role{ID: uuid.NewSHA1(uuid.Nil, []byte(slug)), Slug: slug, Name: slug}, nil
}

func (d *fakeData) CreateRoleAssignment(_ context.Context, a RoleAssignment) (RoleAssignment, error) {
	for _, existing := range d.assignments {
		if existing.UserID == a.UserID && existing.RoleID == a.RoleID && existing.ContextType == a.ContextType {
			return RoleAssignment{}, apperr.ErrConflict
		}
	}
	d.assignments[a.ID] = a
	return a, nil
}

func (d *fakeData) GetRoleAssignment(_ context.Context, id uuid.UUID) (RoleAssignment, error) {
	a, ok := d.assignments[id]
	if !ok {
		return RoleAssignment{}, apperr.ErrNotFound
	}
	return a, nil
}

func (d *fakeData) ListRoleAssignments(_ context.Context, userID uuid.UUID) ([]RoleAssignment, error) {
	var out []RoleAssignment
	for _, a := range d.assignments {
		if a.UserID == userID {
			out = append(out, a)
		}
	}
	return out, nil
}

func (d *fakeData) DeleteRoleAssignment(_ context.Context, id uuid.UUID) error {
	delete(d.assignments, id)
	return nil
}

func (d *fakeData) ListSystemCapabilities(context.Context, uuid.UUID) ([]string, error) {
	return []string{CapUserRead}, nil
}

// fakeAuthorizer allows the capabilities listed per actor, in any context.
type fakeAuthorizer struct {
	granted     map[uuid.UUID][]string
	invalidated []uuid.UUID
}

func (f *fakeAuthorizer) Require(_ context.Context, userID uuid.UUID, capability string, _ rbac.ContextType, _ *uuid.UUID) error {
	if slices.Contains(f.granted[userID], capability) {
		return nil
	}
	return apperr.ErrForbidden
}

func (f *fakeAuthorizer) InvalidateUser(_ context.Context, userID uuid.UUID) error {
	f.invalidated = append(f.invalidated, userID)
	return nil
}

type fakePublisher struct{ events []string }

func (f *fakePublisher) PublishAsync(_ context.Context, event eventbus.Event) error {
	f.events = append(f.events, event.EventName())
	return nil
}

type fixture struct {
	service    *Service
	store      *fakeStore
	authorizer *fakeAuthorizer
	publisher  *fakePublisher
	adminID    uuid.UUID
	userID     uuid.UUID
}

const userPassword = "s3cret-password"

// newFixture has an administrator and one ordinary user, "ani".
func newFixture(t *testing.T) *fixture {
	t.Helper()

	f := &fixture{
		store: newFakeStore(), publisher: &fakePublisher{},
		adminID: uuid.New(), userID: uuid.New(),
	}
	f.authorizer = &fakeAuthorizer{granted: map[uuid.UUID][]string{
		f.adminID: {CapUserRead, CapUserManage, CapRoleAssign},
	}}
	hash, err := HashPassword(t.Context(), userPassword)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	f.store.users[f.userID] = User{
		ID: f.userID, Email: "ani@example.com", Username: "ani", FullName: "Ani",
		PasswordHash: hash, IsActive: true,
	}
	f.service, err = NewService(t.Context(), f.store, f.authorizer, f.publisher,
		NewTokenIssuer(testSecret, 15*time.Minute), time.Hour, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	return f
}

func (f *fixture) login(t *testing.T) Session {
	t.Helper()
	session, err := f.service.Login(t.Context(), "ani", userPassword, ClientInfo{})
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	return session
}

func (f *fixture) refresh(t *testing.T, raw string) (Session, error) {
	t.Helper()
	return f.service.Refresh(t.Context(), raw, ClientInfo{})
}
