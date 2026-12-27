package stickynotes

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// member describes what one viewer is in the board's course.
type member struct {
	userID   uuid.UUID
	manage   bool
	enrolled bool
}

func (m member) canAddNote(settings Settings, myNoteCount int) bool {
	if m.manage {
		return true
	}
	if !m.enrolled || settings.Locked {
		return false
	}
	return settings.MaxNotesPerUser == nil || myNoteCount < *settings.MaxNotesPerUser
}

func (m member) canVote(settings Settings) bool {
	if !settings.AllowVotes {
		return false
	}
	return m.manage || (m.enrolled && !settings.Locked)
}

func (m member) canModifyNote(settings Settings, note Note) bool {
	if m.manage {
		return true
	}
	return m.enrolled && !settings.Locked && note.AuthorID == m.userID
}

func (m member) checkAddNote(settings Settings, myNoteCount int) error {
	if m.manage {
		return nil
	}
	if !m.enrolled {
		return apperr.ErrForbidden
	}
	if settings.Locked {
		return errBoardLocked()
	}
	if settings.MaxNotesPerUser != nil && myNoteCount >= *settings.MaxNotesPerUser {
		return errNoteLimitReached()
	}
	return nil
}

func (m member) checkModifyNote(settings Settings, note Note) error {
	if m.manage {
		return nil
	}
	if !m.enrolled || note.AuthorID != m.userID {
		return apperr.ErrForbidden
	}
	if settings.Locked {
		return errBoardLocked()
	}
	return nil
}

func (m member) checkVote(settings Settings) error {
	if !settings.AllowVotes {
		return errVotesDisabled()
	}
	if m.manage {
		return nil
	}
	if !m.enrolled {
		return apperr.ErrForbidden
	}
	if settings.Locked {
		return errBoardLocked()
	}
	return nil
}

func (m member) seesAuthor(settings Settings) bool {
	return m.manage || !settings.AnonymousAuthors
}

func errBoardLocked() error {
	return apperr.Forbidden(CodeBoardLocked, "this sticky notes board is locked")
}

func errVotesDisabled() error {
	return apperr.Forbidden(CodeVotesDisabled, "voting is disabled on this board")
}

func errNoteLimitReached() error {
	return apperr.Conflict(CodeNoteLimitReached, "maximum notes per user reached")
}

func errTooManyColumns() error {
	return apperr.Conflict(CodeTooManyColumns, fmt.Sprintf("board cannot exceed %d columns", maxColumns))
}

func validTone(tone string) bool {
	switch tone {
	case ToneNeutral, ToneAccent, ToneInfo, ToneSuccess, ToneWarning:
		return true
	default:
		return false
	}
}

func checkMaxNotesPerUser(limit *int) error {
	if limit == nil {
		return nil
	}
	if *limit < 1 || *limit > maxNotesPerUser {
		return apperr.Invalid("max_notes_per_user", fmt.Sprintf("must be between 1 and %d", maxNotesPerUser))
	}
	return nil
}

func checkColumnTitle(raw string) (string, error) {
	title := strings.Join(strings.Fields(raw), " ")
	switch {
	case !utf8.ValidString(title) || strings.ContainsFunc(title, unicode.IsControl):
		return "", apperr.Invalid("title", "contains invalid characters")
	case title == "":
		return "", apperr.Invalid("title", "is required")
	case utf8.RuneCountInString(title) > maxColumnTitle:
		return "", apperr.Invalid("title", "is too long")
	}
	return title, nil
}

func checkColumnTone(raw string) (string, error) {
	if raw == "" {
		return ToneNeutral, nil
	}
	if !validTone(raw) {
		return "", apperr.Invalid("tone", "must be neutral, accent, info, success or warning")
	}
	return raw, nil
}

func checkNoteBody(raw string) (string, error) {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	body := strings.TrimSpace(normalized)
	invalid := func(r rune) bool {
		return unicode.IsControl(r) && r != '\n' && r != '\t'
	}
	switch {
	case !utf8.ValidString(body) || strings.ContainsFunc(body, invalid):
		return "", apperr.Invalid("body", "contains invalid characters")
	case body == "":
		return "", apperr.Invalid("body", "is required")
	case utf8.RuneCountInString(body) > maxNoteBody:
		return "", apperr.Invalid("body", "is too long")
	}
	return body, nil
}

func checkColumnOrder(existing []Column, requested []uuid.UUID) error {
	if len(requested) != len(existing) {
		return apperr.Invalid("column_ids", "must list every column of the board exactly once")
	}
	known := make(map[uuid.UUID]bool, len(existing))
	for _, col := range existing {
		known[col.ID] = true
	}
	seen := make(map[uuid.UUID]bool, len(requested))
	for _, id := range requested {
		if !known[id] || seen[id] {
			return apperr.Invalid("column_ids", "must list every column of the board exactly once")
		}
		seen[id] = true
	}
	return nil
}
