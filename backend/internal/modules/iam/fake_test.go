package iam

import (
	"bytes"
	"context"
	"io"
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
	"github.com/librian1601/elgo-lms/backend/internal/platform/mailer"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// fakeData is the in-memory database. Methods not used by a test are left to the
// embedded nil Querier.
type fakeData struct {
	Querier
	users       map[uuid.UUID]User
	deleted     map[uuid.UUID]bool
	tokens      map[uuid.UUID]RefreshToken
	assignments map[uuid.UUID]RoleAssignment
	profiles    map[uuid.UUID]UserProfile
	interests   map[uuid.UUID][]string
	// verifications are the usable tokens, by hash; used ones are removed.
	verifications map[string]EmailVerificationToken
	// resets are the usable password reset tokens, by hash; used ones are removed.
	resets map[string]PasswordResetToken
	smtp   SMTPSettings
	auth   AuthSettings
	// identities are the linked accounts, by subject; all of them at Google.
	identities map[string]OAuthIdentity
}

func (d *fakeData) snapshot() fakeData {
	return fakeData{
		users: maps.Clone(d.users), deleted: maps.Clone(d.deleted),
		tokens: maps.Clone(d.tokens), assignments: maps.Clone(d.assignments),
		profiles: maps.Clone(d.profiles), interests: maps.Clone(d.interests),
		verifications: maps.Clone(d.verifications), resets: maps.Clone(d.resets), smtp: d.smtp, auth: d.auth,
		identities: maps.Clone(d.identities),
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
		profiles: map[uuid.UUID]UserProfile{}, interests: map[uuid.UUID][]string{},
		verifications: map[string]EmailVerificationToken{},
		resets:        map[string]PasswordResetToken{},
		smtp:          SMTPSettings{Port: 587, Encryption: mailer.EncryptionSTARTTLS},
		auth:          DefaultAuthSettings(),
		identities:    map[string]OAuthIdentity{},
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

func (d *fakeData) CreateUser(ctx context.Context, user User) (User, error) {
	for id, existing := range d.users {
		if d.deleted[id] {
			continue
		}
		if strings.EqualFold(existing.Email, user.Email) || existing.Username == user.Username {
			return User{}, apperr.ErrConflict
		}
	}
	return d.UpdateUser(ctx, user)
}

// CreateUser and UpdateUser derive FullName as the database does.
func (d *fakeData) UpdateUser(_ context.Context, user User) (User, error) {
	user.FullName = strings.TrimSpace(user.FirstName + " " + user.LastName)
	d.users[user.ID] = user
	return user, nil
}

func (d *fakeData) MarkEmailVerified(ctx context.Context, id uuid.UUID, at time.Time) (User, error) {
	user, err := d.GetUser(ctx, id)
	if err != nil {
		return User{}, err
	}
	if user.EmailVerifiedAt == nil {
		user.EmailVerifiedAt = &at
	}
	d.users[id] = user
	return user, nil
}

func (d *fakeData) SaveApproval(ctx context.Context, decided User) (User, error) {
	user, err := d.GetUser(ctx, decided.ID)
	if err != nil {
		return User{}, err
	}
	user.ApprovalStatus, user.ApprovedBy = decided.ApprovalStatus, decided.ApprovedBy
	user.ApprovedAt, user.RejectionReason = decided.ApprovedAt, decided.RejectionReason
	d.users[user.ID] = user
	return user, nil
}

func (d *fakeData) DeleteUnverifiedUser(ctx context.Context, id uuid.UUID) error {
	if user, err := d.GetUser(ctx, id); err != nil || user.EmailVerified() {
		return apperr.ErrNotFound
	}
	delete(d.users, id)
	maps.DeleteFunc(d.assignments, func(_ uuid.UUID, a RoleAssignment) bool { return a.UserID == id })
	return d.CancelEmailVerificationTokens(ctx, id)
}

func (d *fakeData) CreateEmailVerificationToken(_ context.Context, token EmailVerificationToken) error {
	d.verifications[token.TokenHash] = token
	return nil
}

func (d *fakeData) UseEmailVerificationToken(_ context.Context, hash string, now time.Time) (uuid.UUID, error) {
	token, ok := d.verifications[hash]
	if !ok || !now.Before(token.ExpiresAt) {
		return uuid.Nil, apperr.ErrNotFound
	}
	delete(d.verifications, hash)
	return token.UserID, nil
}

func (d *fakeData) CancelEmailVerificationTokens(_ context.Context, userID uuid.UUID) error {
	maps.DeleteFunc(d.verifications, func(_ string, t EmailVerificationToken) bool { return t.UserID == userID })
	return nil
}

func (d *fakeData) CreatePasswordResetToken(_ context.Context, token PasswordResetToken) error {
	d.resets[token.TokenHash] = token
	return nil
}

func (d *fakeData) UsePasswordResetToken(_ context.Context, hash string, now time.Time) (uuid.UUID, error) {
	token, ok := d.resets[hash]
	if !ok || !now.Before(token.ExpiresAt) {
		return uuid.Nil, apperr.ErrNotFound
	}
	delete(d.resets, hash)
	return token.UserID, nil
}

func (d *fakeData) CancelPasswordResetTokens(_ context.Context, userID uuid.UUID) error {
	maps.DeleteFunc(d.resets, func(_ string, t PasswordResetToken) bool { return t.UserID == userID })
	return nil
}

func (d *fakeData) GetSMTPSettings(context.Context) (SMTPSettings, error)  { return d.smtp, nil }
func (d *fakeData) LockSMTPSettings(context.Context) (SMTPSettings, error) { return d.smtp, nil }

func (d *fakeData) UpdateSMTPSettings(_ context.Context, settings SMTPSettings) (SMTPSettings, error) {
	d.smtp = settings
	return settings, nil
}

func (d *fakeData) GetAuthSettings(context.Context) (AuthSettings, error)  { return d.auth, nil }
func (d *fakeData) LockAuthSettings(context.Context) (AuthSettings, error) { return d.auth, nil }

func (d *fakeData) UpdateAuthSettings(_ context.Context, settings AuthSettings) (AuthSettings, error) {
	d.auth = settings
	return settings, nil
}

func fakeIdentityKey(provider, subject string) string {
	if provider == ProviderGoogle {
		return subject
	}
	return provider + ":" + subject
}

func (d *fakeData) OAuthIdentityUser(_ context.Context, provider, subject string) (uuid.UUID, error) {
	identity, ok := d.identities[fakeIdentityKey(provider, subject)]
	if !ok || d.deleted[identity.UserID] {
		return uuid.Nil, apperr.ErrNotFound
	}
	return identity.UserID, nil
}

func (d *fakeData) HasOAuthIdentity(_ context.Context, userID uuid.UUID, provider string) (bool, error) {
	for _, identity := range d.identities {
		if identity.UserID == userID && identity.Provider == provider {
			return true, nil
		}
	}
	return false, nil
}

func (d *fakeData) LinkOAuthIdentity(ctx context.Context, identity OAuthIdentity) error {
	if _, err := d.OAuthIdentityUser(ctx, identity.Provider, identity.Subject); err == nil {
		return apperr.ErrConflict
	}
	d.identities[fakeIdentityKey(identity.Provider, identity.Subject)] = identity
	return nil
}

func (d *fakeData) UpdateOAuthIdentityEmail(_ context.Context, provider, subject, email string) error {
	key := fakeIdentityKey(provider, subject)
	identity := d.identities[key]
	identity.Email = email
	d.identities[key] = identity
	return nil
}

func (d *fakeData) AvatarInUse(_ context.Context, key string) (bool, error) {
	for id, user := range d.users {
		if user.AvatarKey == key && !d.deleted[id] {
			return true, nil
		}
	}
	return false, nil
}

func (d *fakeData) GetUserProfile(_ context.Context, userID uuid.UUID) (UserProfile, error) {
	if profile, ok := d.profiles[userID]; ok {
		return profile, nil
	}
	return DefaultProfile(), nil
}

func (d *fakeData) GetUserPreferredLanguage(_ context.Context, userID uuid.UUID) (string, error) {
	if profile, ok := d.profiles[userID]; ok {
		return profile.PreferredLanguage, nil
	}
	return "", nil
}

func (d *fakeData) SaveUserProfile(_ context.Context, userID uuid.UUID, profile UserProfile) error {
	d.profiles[userID] = profile
	return nil
}

func (d *fakeData) ListUserInterests(_ context.Context, userID uuid.UUID) ([]string, error) {
	return slices.Clone(d.interests[userID]), nil
}

func (d *fakeData) ReplaceUserInterests(_ context.Context, userID uuid.UUID, tags []string) error {
	d.interests[userID] = slices.Clone(tags)
	return nil
}

func (d *fakeData) SearchInterests(_ context.Context, pattern string, limit int32) ([]string, error) {
	prefix := strings.TrimSuffix(pattern, "%")
	var out []string
	for _, tags := range d.interests {
		for _, tag := range tags {
			if strings.HasPrefix(strings.ToLower(tag), prefix) && !slices.Contains(out, tag) {
				out = append(out, tag)
			}
		}
	}
	slices.Sort(out)
	return out[:min(len(out), int(limit))], nil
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

func (d *fakeData) ListUserSummaryRecords(_ context.Context, ids []uuid.UUID) ([]SummaryRecord, error) {
	var records []SummaryRecord
	for _, id := range ids {
		user, ok := d.users[id]
		if !ok || d.deleted[id] {
			continue
		}
		records = append(records, SummaryRecord{
			UserSummary: UserSummary{
				ID: user.ID, Email: user.Email, Username: user.Username, FullName: user.FullName,
				AvatarURL: AvatarURL(user.AvatarKey), IsActive: user.IsActive(),
			},
			EmailVisibility: user.EmailVisibility,
		})
	}
	return records, nil
}

func (d *fakeData) SearchActiveUserSummaryRecords(_ context.Context, pattern string, excludeIDs []uuid.UUID,
	viewerID uuid.UUID, seeAllEmails bool, limit, offset int32,
) ([]SummaryRecord, int64, error) {
	needle := strings.ToLower(strings.Trim(pattern, "%"))
	var matched []SummaryRecord
	for id, user := range d.users {
		if d.deleted[id] || user.Suspended || !user.EmailVerified() || user.ApprovalStatus != ApprovalApproved ||
			slices.Contains(excludeIDs, id) {
			continue
		}
		emailMatch := (seeAllEmails || user.EmailVisibility == EmailVisibleToEveryone || id == viewerID) &&
			strings.Contains(strings.ToLower(user.Email), needle)
		if !strings.Contains(strings.ToLower(user.Username), needle) &&
			!strings.Contains(strings.ToLower(user.FullName), needle) &&
			!emailMatch {
			continue
		}
		matched = append(matched, SummaryRecord{
			UserSummary: UserSummary{
				ID: user.ID, Email: user.Email, Username: user.Username, FullName: user.FullName,
				AvatarURL: AvatarURL(user.AvatarKey), IsActive: user.IsActive(),
			},
			EmailVisibility: user.EmailVisibility,
		})
	}
	slices.SortFunc(matched, func(a, b SummaryRecord) int {
		if c := strings.Compare(a.FullName, b.FullName); c != 0 {
			return c
		}
		return strings.Compare(a.Username, b.Username)
	})
	total := int64(len(matched))
	start := min(int(offset), len(matched))
	end := min(start+int(limit), len(matched))
	return matched[start:end], total, nil
}

func (d *fakeData) SearchUserSummaryRecordsInSet(_ context.Context, ids []uuid.UUID, pattern string,
	viewerID uuid.UUID, seeAllEmails bool, limit, offset int32,
) ([]SummaryRecord, int64, error) {
	needle := strings.ToLower(strings.Trim(pattern, "%"))
	var matched []SummaryRecord
	for _, id := range ids {
		user, ok := d.users[id]
		if !ok || d.deleted[id] {
			continue
		}
		if needle != "" {
			emailMatch := (seeAllEmails || user.EmailVisibility == EmailVisibleToEveryone || id == viewerID) &&
				strings.Contains(strings.ToLower(user.Email), needle)
			if !strings.Contains(strings.ToLower(user.Username), needle) &&
				!strings.Contains(strings.ToLower(user.FullName), needle) &&
				!emailMatch {
				continue
			}
		}
		matched = append(matched, SummaryRecord{
			UserSummary: UserSummary{
				ID: user.ID, Email: user.Email, Username: user.Username, FullName: user.FullName,
				AvatarURL: AvatarURL(user.AvatarKey), IsActive: user.IsActive(),
			},
			EmailVisibility: user.EmailVisibility,
		})
	}
	slices.SortFunc(matched, func(a, b SummaryRecord) int {
		if c := strings.Compare(a.FullName, b.FullName); c != 0 {
			return c
		}
		return strings.Compare(a.Username, b.Username)
	})
	total := int64(len(matched))
	start := min(int(offset), len(matched))
	end := min(start+int(limit), len(matched))
	return matched[start:end], total, nil
}

func (d *fakeData) SessionState(ctx context.Context, userID, familyID uuid.UUID, now time.Time) (SessionState, error) {
	user, err := d.GetUser(ctx, userID)
	if err != nil || signInRefusal(user) != nil {
		return SessionState{}, nil //nolint:nilerr // like the query, an unknown user has no session
	}
	for _, token := range d.tokens {
		if token.UserID == userID && token.FamilyID == familyID && token.RevokedAt == nil && now.Before(token.ExpiresAt) {
			return SessionState{Active: true, MustChangePassword: user.ForcePasswordChange}, nil
		}
	}
	return SessionState{}, nil
}

func (d *fakeData) ListRoles(_ context.Context) ([]Role, error) {
	slugs := []string{RoleSystemAdmin, "course_creator", "teacher", "student"}
	roles := make([]Role, len(slugs))
	for i, slug := range slugs {
		roles[i] = Role{ID: uuid.NewSHA1(uuid.Nil, []byte(slug)), Slug: slug, Name: slug, IsSystem: true}
	}
	return roles, nil
}

func (d *fakeData) GetRoleBySlug(_ context.Context, slug string) (Role, error) {
	if !slices.Contains([]string{RoleSystemAdmin, "course_creator", "teacher", "student"}, slug) {
		return Role{}, apperr.ErrNotFound
	}
	return Role{ID: uuid.NewSHA1(uuid.Nil, []byte(slug)), Slug: slug, Name: slug, IsSystem: true}, nil
}

func (d *fakeData) ListExistingUsernames(_ context.Context, usernames []string) ([]string, error) {
	want := make(map[string]bool, len(usernames))
	for _, u := range usernames {
		want[u] = true
	}
	var out []string
	for _, user := range d.users {
		if want[user.Username] {
			out = append(out, user.Username)
		}
	}
	return out, nil
}

func (d *fakeData) ListExistingEmailsLower(_ context.Context, emailsLower []string) ([]string, error) {
	want := make(map[string]bool, len(emailsLower))
	for _, e := range emailsLower {
		want[strings.ToLower(e)] = true
	}
	var out []string
	for _, user := range d.users {
		lower := strings.ToLower(user.Email)
		if want[lower] {
			out = append(out, lower)
		}
	}
	return out, nil
}

func (d *fakeData) BulkCreateUsers(ctx context.Context, users []User) ([]uuid.UUID, error) {
	var inserted []uuid.UUID
	for _, u := range users {
		if _, err := d.CreateUser(ctx, u); err == nil {
			inserted = append(inserted, u.ID)
		}
	}
	return inserted, nil
}

func (d *fakeData) BulkCreateSystemRoleAssignments(_ context.Context, assignments []RoleAssignment) error {
	for _, a := range assignments {
		dup := false
		for _, existing := range d.assignments {
			if existing.UserID == a.UserID && existing.RoleID == a.RoleID && existing.ContextType == rbac.ContextSystem {
				dup = true
				break
			}
		}
		if !dup {
			d.assignments[a.ID] = a
		}
	}
	return nil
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

type fakePublisher struct {
	events    []string
	published []eventbus.Event
}

func (f *fakePublisher) PublishAsync(_ context.Context, event eventbus.Event) error {
	f.events = append(f.events, event.EventName())
	f.published = append(f.published, event)
	return nil
}

type fixture struct {
	service    *Service
	store      *fakeStore
	authorizer *fakeAuthorizer
	publisher  *fakePublisher
	files      *fakeFiles
	// logs holds everything the service logged.
	logs    syncBuffer
	adminID uuid.UUID
	userID  uuid.UUID
}

// syncBuffer is a bytes.Buffer safe for the concurrent writes of a logger.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// fakeFiles is an in-memory file store.
type fakeFiles struct {
	mu      sync.Mutex
	objects map[string][]byte
}

func newFakeFiles() *fakeFiles { return &fakeFiles{objects: map[string][]byte{}} }

func (f *fakeFiles) Put(_ context.Context, key string, r io.Reader, size int64, _ string) (storage.ObjectInfo, error) {
	raw, err := io.ReadAll(r)
	if err != nil {
		return storage.ObjectInfo{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.objects[key] = raw
	return storage.ObjectInfo{Size: size}, nil
}

func (f *fakeFiles) Open(_ context.Context, key string) (io.ReadCloser, storage.ObjectInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	raw, ok := f.objects[key]
	if !ok {
		return nil, storage.ObjectInfo{}, apperr.ErrNotFound
	}
	return io.NopCloser(bytes.NewReader(raw)), storage.ObjectInfo{Size: int64(len(raw))}, nil
}

func (f *fakeFiles) Delete(_ context.Context, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.objects, key)
	return nil
}

func (f *fakeFiles) keys() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Sorted(maps.Keys(f.objects))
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
	adminRoleID := uuid.NewSHA1(uuid.Nil, []byte(RoleSystemAdmin))
	adminAssignID := uuid.New()
	f.store.assignments[adminAssignID] = RoleAssignment{
		ID: adminAssignID, UserID: f.adminID, RoleID: adminRoleID,
		RoleSlug: RoleSystemAdmin, RoleName: RoleSystemAdmin, ContextType: rbac.ContextSystem,
	}
	hash, err := HashPassword(t.Context(), userPassword)
	if err != nil {
		t.Fatalf("HashPassword: %v", err)
	}
	f.files = newFakeFiles()
	verifiedAt := time.Now()
	f.store.users[f.userID] = User{
		ID: f.userID, Email: "ani@example.com", Username: "ani", FirstName: "Ani", FullName: "Ani",
		PasswordHash: hash, AuthMethod: AuthManual, EmailVisibility: EmailVisibleToCourseParticipants,
		EmailVerifiedAt: &verifiedAt, ApprovalStatus: ApprovalApproved,
	}
	f.service, err = NewService(t.Context(), f.store, f.authorizer, f.publisher, f.files,
		NewTokenIssuer(testSecret, 15*time.Minute), time.Hour, slog.New(slog.NewTextHandler(&f.logs, nil)))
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
