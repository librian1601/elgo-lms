// Package audit keeps the append-only log of high-impact administrative
// actions: who did what to which resource, when and from where. The modules
// that own those actions publish events; this module turns them into entries.
// It reads and writes nothing but audit_logs, which the database itself keeps
// from being changed.
package audit

import (
	"context"
	"encoding/base64"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

// CapSystemManage is needed to read the log.
const CapSystemManage = "system:manage"

// Actions are named <area>.<resource>.<what happened>.
const (
	ActionRoleAssigned         = "iam.role.assigned"
	ActionRoleRevoked          = "iam.role.revoked"
	ActionUserSuspended        = "iam.user.suspended"
	ActionUserActivated        = "iam.user.activated"
	ActionUserDeleted          = "iam.user.deleted"
	ActionUserPasswordReset    = "iam.user.password_reset" // #nosec G101 -- the name of an action, not a password
	ActionUserSignInUpdated    = "iam.user.sign_in_updated"
	ActionGradeOverridden      = "gradebook.grade.overridden"
	ActionGradeOverrideRemoved = "gradebook.grade.override_removed"
	ActionAttemptsDeleted      = "quiz.attempts.deleted"
	ActionAttemptForceSubmit   = "quiz.attempt.force_submitted"
	ActionAttemptTimeExtended  = "quiz.attempt.time_extended"
	ActionSMTPUpdated          = "site.smtp.updated"
	ActionAuthProviderUpdated  = "site.auth_provider.updated"
	ActionRegistrationUpdated  = "site.registration.updated"
	ActionSettingsUpdated      = "site.settings.updated"
	ActionLegalPageUpdated     = "site.legal_page.updated"
	ActionHomepagePublished    = "site.homepage.published"
	ActionHomepageReset        = "site.homepage.reset"
	ActionCertificateIssued    = "certificate.issued"
	ActionCertificateRevoked   = "certificate.revoked"
	ActionCertificateRestored  = "certificate.reinstated"
)

// Types of resources that actions are recorded on.
const (
	ResourceUser           = "user"
	ResourceRoleAssignment = "role_assignment"
	ResourceGrade          = "grade"
	ResourceQuiz           = "quiz"
	ResourceQuizAttempt    = "quiz_attempt"
	ResourceSiteSettings   = "site_settings"
	ResourceAuthProvider   = "auth_provider"
	ResourceLegalPage      = "legal_page"
	ResourceHomepage       = "homepage"
	ResourceCertificate    = "certificate"
)

// Actions returns every action that is recorded, in the order of the filter.
func Actions() []string {
	return []string{
		ActionRoleAssigned, ActionRoleRevoked,
		ActionUserSuspended, ActionUserActivated, ActionUserDeleted, ActionUserPasswordReset, ActionUserSignInUpdated,
		ActionGradeOverridden, ActionGradeOverrideRemoved,
		ActionAttemptsDeleted, ActionAttemptForceSubmit, ActionAttemptTimeExtended,
		ActionSMTPUpdated, ActionAuthProviderUpdated, ActionRegistrationUpdated, ActionSettingsUpdated, ActionLegalPageUpdated,
		ActionHomepagePublished, ActionHomepageReset,
		ActionCertificateIssued, ActionCertificateRevoked, ActionCertificateRestored,
	}
}

// ResourceTypes returns every type of resource that actions are recorded on.
func ResourceTypes() []string {
	return []string{
		ResourceUser, ResourceRoleAssignment, ResourceGrade, ResourceQuiz, ResourceQuizAttempt,
		ResourceSiteSettings, ResourceAuthProvider, ResourceLegalPage, ResourceHomepage, ResourceCertificate,
	}
}

// Limits of a page of the log and of the stored texts, in characters.
const (
	DefaultLimit = 50
	MaxLimit     = 200
	exportBatch  = 500

	maxFilterRunes    = 200
	maxNameRunes      = 320
	maxIDRunes        = 200
	maxUserAgentRunes = 512
	maxSummaryRunes   = 500
	maxDetailRunes    = 1000
	// maxListedIDs bounds the lists of IDs in the details of one entry.
	maxListedIDs = 200
)

// Entry is one recorded action.
type Entry struct {
	ID uuid.UUID
	// ActorID is who acted; the account may have been deleted since. Name and
	// email are those at the time.
	ActorID      *uuid.UUID
	ActorEmail   string
	ActorName    string
	Action       string
	ResourceType string
	ResourceID   string
	ContextType  string
	ContextID    *uuid.UUID
	IPAddress    string
	UserAgent    string
	RequestID    string
	Summary      string
	// Details holds structured facts. Secrets never belong here: a changed one
	// is only named.
	Details   map[string]any
	CreatedAt time.Time
}

// Record is an action to put in the log. The request it came with is taken from
// the context.
type Record struct {
	ActorID      uuid.UUID
	Action       string
	ResourceType string
	ResourceID   string
	// ContextType is the system when empty.
	ContextType rbac.ContextType
	ContextID   *uuid.UUID
	Summary     string
	Details     map[string]any
	OccurredAt  time.Time
}

// Filter selects entries. Zero fields select everything.
type Filter struct {
	Action       string
	ResourceType string
	ActorID      *uuid.UUID
	// Search is looked for in the summary, the actor, the resource ID, the IP
	// address and the request ID.
	Search string
	// From is inclusive and Before exclusive.
	From   *time.Time
	Before *time.Time
}

func (f Filter) normalize() (Filter, error) {
	invalid := map[string]string{}
	for _, field := range []struct {
		name  string
		value *string
	}{{"action", &f.Action}, {"resource_type", &f.ResourceType}, {"q", &f.Search}} {
		*field.value = strings.TrimSpace(*field.value)
		switch {
		case !utf8.ValidString(*field.value) || strings.ContainsRune(*field.value, 0):
			invalid[field.name] = "must be valid text"
		case utf8.RuneCountInString(*field.value) > maxFilterRunes:
			invalid[field.name] = "is too long"
		}
	}
	if f.From != nil && f.Before != nil && !f.From.Before(*f.Before) {
		invalid["to"] = "must be after from"
	}
	if len(invalid) > 0 {
		return Filter{}, &apperr.ValidationError{Fields: invalid}
	}
	return f, nil
}

// Page is one page of the log. NextCursor is nil on the last one.
type Page struct {
	Items      []Entry
	NextCursor *string
}

// Person is an account as the log names it.
type Person struct {
	Name  string
	Email string
}

// Directory names accounts; the iam module answers. Unknown and deleted
// accounts are left out.
type Directory interface {
	People(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Person, error)
}

// Courses names courses; the course module answers.
type Courses interface {
	CourseTitle(ctx context.Context, courseID uuid.UUID) (string, error)
}

// Portal knows the default language, in which summaries are written.
type Portal interface {
	DefaultLocale(ctx context.Context) (string, error)
}

// Authorizer checks permissions; *rbac.Checker satisfies it.
type Authorizer interface {
	Can(ctx context.Context, userID uuid.UUID, capability string, contextType rbac.ContextType, contextID *uuid.UUID) (bool, error)
}

// Store is the persistence surface of the module. There is no way to change or
// remove an entry.
type Store interface {
	Create(ctx context.Context, entry Entry) error
	// List returns at most limit entries after the cursor, newest first.
	List(ctx context.Context, filter Filter, after *cursor, limit int) ([]Entry, error)
}

// cursor is the position of an entry in the log.
type cursor struct {
	CreatedAt time.Time
	ID        uuid.UUID
}

func cursorOf(entry Entry) cursor { return cursor{CreatedAt: entry.CreatedAt, ID: entry.ID} }

func (c cursor) encode() string {
	return base64.RawURLEncoding.EncodeToString([]byte(c.CreatedAt.UTC().Format(time.RFC3339Nano) + "|" + c.ID.String()))
}

func decodeCursor(raw string) (cursor, error) {
	malformed := apperr.Invalid("cursor", "is malformed")
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return cursor{}, malformed
	}
	at, id, ok := strings.Cut(string(decoded), "|")
	if !ok {
		return cursor{}, malformed
	}
	createdAt, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return cursor{}, malformed
	}
	entryID, err := uuid.Parse(id)
	if err != nil {
		return cursor{}, malformed
	}
	return cursor{CreatedAt: createdAt.UTC(), ID: entryID}, nil
}

// cleanText makes text from outside storable and printable on one line: some of
// it, such as the User-Agent header, may hold bytes that PostgreSQL refuses.
func cleanText(text string, maxRunes int) string {
	text = strings.Map(func(r rune) rune {
		switch {
		case r == utf8.RuneError:
			return -1
		case unicode.IsSpace(r):
			return ' '
		case unicode.IsControl(r):
			return -1
		}
		return r
	}, strings.ToValidUTF8(text, ""))
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > maxRunes {
		text = string([]rune(text)[:maxRunes-1]) + "…"
	}
	return text
}

// cleanDetails applies cleanText to every text in details.
func cleanDetails(details map[string]any) map[string]any {
	cleaned := make(map[string]any, len(details))
	for key, value := range details {
		switch v := value.(type) {
		case string:
			value = cleanText(v, maxDetailRunes)
		case []string:
			texts := make([]string, len(v))
			for i, text := range v {
				texts[i] = cleanText(text, maxDetailRunes)
			}
			value = texts
		case map[string]any:
			value = cleanDetails(v)
		}
		cleaned[key] = value
	}
	return cleaned
}
