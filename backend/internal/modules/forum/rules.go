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
	// groupMode is the group mode of the course and groups the groups of it the
	// member belongs to. Both are read for participants without manage only;
	// groups is nil until read.
	groupMode string
	groups    map[uuid.UUID]bool
}

// grouped reports whether groups scope what the member sees and writes.
func (m member) grouped() bool {
	return !m.manage && (m.groupMode == GroupModeSeparate || m.groupMode == GroupModeVisible)
}

// canSee reports whether the member may read a discussion of the group. In
// separate mode participants read the discussions of their own groups only.
func (m member) canSee(groupID *uuid.UUID) bool {
	if m.manage || groupID == nil || m.groupMode != GroupModeSeparate {
		return true
	}
	return m.groups[*groupID]
}

// inGroupOf reports whether the member may write in a discussion of the group:
// in separate and visible mode, participants write in their own groups only.
func (m member) inGroupOf(groupID *uuid.UUID) bool {
	if groupID == nil || !m.grouped() {
		return true
	}
	return m.groups[*groupID]
}

// listFilter limits a listing to what the member may see.
func (m member) listFilter(groupID *uuid.UUID) ThreadFilter {
	filter := ThreadFilter{GroupID: groupID}
	if !m.manage && m.groupMode == GroupModeSeparate {
		filter.Restrict = true
		filter.VisibleGroupIDs = make([]uuid.UUID, 0, len(m.groups))
		for id := range m.groups {
			filter.VisibleGroupIDs = append(filter.VisibleGroupIDs, id)
		}
	}
	return filter
}

func (m member) canCreateThread(settings Settings) bool {
	return m.manage || (m.enrolled && settings.Type == TypeGeneral && settings.AllowStudentThreads)
}

// checkReply refuses a reply the member may not add to the thread.
func (m member) checkReply(thread Thread) error {
	switch {
	case m.manage:
		return nil
	case !m.enrolled, !m.inGroupOf(thread.GroupID):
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
	if !m.enrolled || authorID != m.userID || !m.inGroupOf(thread.GroupID) {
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
