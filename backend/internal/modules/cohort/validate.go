package cohort

import (
	"fmt"
	"math"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/sanitize"
)

const (
	maxNameLen           = 200
	maxIDNumberLen       = 100
	maxDescriptionLen    = 10000
	maxSearchLen         = 200
	maxPageSize          = 100
	defaultPageSize      = 20
	maxBulkMembers       = 200
	minCandidateQueryLen = 2
	maxCandidateQueryLen = 100
	maxCandidatePageSize = 20
)

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func validText(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}

func normalizeLine(field, value string, minLen, maxLen int) (string, error) {
	value = strings.TrimSpace(value)
	if !validText(value) || strings.ContainsFunc(value, unicode.IsControl) {
		return "", apperr.Invalid(field, "contains invalid characters")
	}
	length := utf8.RuneCountInString(value)
	if length < minLen {
		return "", apperr.Invalid(field, "is required")
	}
	if length > maxLen {
		return "", apperr.Invalid(field, "is too long")
	}
	return value, nil
}

func normalizeIDNumber(raw *string) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	trimmed, err := normalizeLine("id_number", *raw, 0, maxIDNumberLen)
	if err != nil {
		return nil, err
	}
	if trimmed == "" {
		return nil, nil
	}
	return &trimmed, nil
}

func normalizeDescription(raw string) (string, error) {
	if !validText(raw) {
		return "", apperr.Invalid("description", "contains invalid characters")
	}
	if utf8.RuneCountInString(raw) > maxDescriptionLen {
		return "", apperr.Invalid("description", "is too long")
	}
	if strings.TrimSpace(raw) == "" {
		return "", nil
	}
	return sanitize.HTML(raw), nil
}

func validateScopeAndCategory(scope string, categoryID *uuid.UUID) error {
	switch scope {
	case ScopeSystem:
		if categoryID != nil {
			return apperr.Invalid("category_id", "must be empty when scope is system")
		}
		return nil
	case ScopeCategory:
		if categoryID == nil || *categoryID == uuid.Nil {
			return apperr.Invalid("category_id", "is required when scope is category")
		}
		return nil
	default:
		return apperr.Invalid("scope", "must be system or category")
	}
}

func validateCourseRole(role string) error {
	if role != RoleStudent && role != RoleTeacher {
		return apperr.Invalid("role_slug", "must be student or teacher")
	}
	return nil
}

func newPage(limit, offset int) (Page, error) {
	if limit < 1 || limit > maxPageSize {
		return Page{}, apperr.Invalid("limit", fmt.Sprintf("must be between 1 and %d", maxPageSize))
	}
	if offset < 0 || offset > math.MaxInt32 {
		return Page{}, apperr.Invalid("offset", "is out of range")
	}
	return Page{Limit: int32(limit), Offset: int32(offset)}, nil // #nosec G115 -- range checked above
}

func normalizeSearch(field, raw string, minLen, maxLen int) (string, error) {
	q := strings.TrimSpace(raw)
	if !validText(q) || strings.ContainsFunc(q, unicode.IsControl) {
		return "", apperr.Invalid(field, "contains invalid characters")
	}
	length := utf8.RuneCountInString(q)
	if length < minLen {
		return "", apperr.Invalid(field, fmt.Sprintf("must be at least %d characters", minLen))
	}
	if length > maxLen {
		return "", apperr.Invalid(field, fmt.Sprintf("must be at most %d characters", maxLen))
	}
	return q, nil
}

func likePattern(search string) string {
	if search == "" {
		return ""
	}
	return "%" + likeEscaper.Replace(search) + "%"
}

func dedupeUUIDs(ids []uuid.UUID) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(ids))
	seen := make(map[uuid.UUID]struct{}, len(ids))
	for _, id := range ids {
		if id == uuid.Nil {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}
