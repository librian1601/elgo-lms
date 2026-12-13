package forum

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/sanitize"
)

// member is what one reader of a forum is in its course.
type member struct {
	userID uuid.UUID
	// manage is activity:manage on the forum: teachers and administrators.
	manage bool
	// enrolled is an active enrolment. Staff who only read have neither.
	enrolled bool
}

func (m member) canCreateThread(settings Settings) bool {
	return m.manage || (m.enrolled && settings.Type == TypeGeneral && settings.AllowStudentThreads)
}

// checkReply refuses a reply the member may not add to the thread.
func (m member) checkReply(thread Thread) error {
	switch {
	case m.manage:
		return nil
	case !m.enrolled:
		return apperr.ErrForbidden
	case thread.Locked:
		return errThreadLocked()
	}
	return nil
}

// checkModify refuses to let the member edit or delete something authorID wrote
// in the thread.
func (m member) checkModify(thread Thread, authorID uuid.UUID) error {
	if m.manage {
		return nil
	}
	if !m.enrolled || authorID != m.userID {
		return apperr.ErrForbidden
	}
	if thread.Locked {
		return errThreadLocked()
	}
	return nil
}

func errThreadLocked() error {
	return apperr.Forbidden(CodeThreadLocked, "this discussion is locked")
}

func validType(forumType string) error {
	if forumType != TypeGeneral && forumType != TypeAnnouncements {
		return apperr.Invalid("forum_type", "must be general or announcements")
	}
	return nil
}

// threadTitle trims and checks the title of a discussion.
func threadTitle(raw string) (string, error) {
	title := strings.TrimSpace(raw)
	switch {
	case !utf8.ValidString(title) || strings.ContainsFunc(title, unicode.IsControl):
		return "", apperr.Invalid("title", "contains invalid characters")
	case title == "":
		return "", apperr.Invalid("title", "is required")
	case utf8.RuneCountInString(title) > maxTitleLen:
		return "", apperr.Invalid("title", "is too long")
	}
	return title, nil
}

// bodyHTML returns the sanitized form of an author's rich text, which is the
// only form that is stored.
func bodyHTML(raw string) (string, error) {
	switch {
	case !utf8.ValidString(raw) || strings.ContainsRune(raw, 0):
		return "", apperr.Invalid("body_html", "contains invalid characters")
	case utf8.RuneCountInString(raw) > maxBodyLen:
		return "", apperr.Invalid("body_html", "is too long")
	}
	clean := sanitize.HTML(raw)
	if sanitize.IsBlank(clean) {
		return "", apperr.Invalid("body_html", "is required")
	}
	return clean, nil
}

// normalize applies the default page size and rejects values out of range.
func (p Page) normalize() (Page, error) {
	if p.Limit == 0 {
		p.Limit = DefaultPageSize
	}
	if p.Limit < 1 || p.Limit > MaxPageSize {
		return Page{}, apperr.Invalid("limit", "must be between 1 and 100")
	}
	if p.Offset < 0 || p.Offset > 1<<30 {
		return Page{}, apperr.Invalid("offset", "is out of range")
	}
	return p, nil
}
