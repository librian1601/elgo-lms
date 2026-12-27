package wiki

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/sanitize"
)

// member describes what one viewer is in the wiki's course.
type member struct {
	userID   uuid.UUID
	manage   bool
	enrolled bool
}

func (m member) canCreatePage(settings Settings) bool {
	return m.manage || (m.enrolled && !settings.Locked)
}

func (m member) canEditPage(settings Settings, page Page) bool {
	return m.manage || (m.enrolled && !settings.Locked && !page.Locked)
}

func (m member) checkCreatePage(settings Settings) error {
	if m.manage {
		return nil
	}
	if !m.enrolled {
		return apperr.ErrForbidden
	}
	if settings.Locked {
		return errWikiLocked()
	}
	return nil
}

func (m member) checkEditPage(settings Settings, page Page) error {
	if m.manage {
		return nil
	}
	if !m.enrolled {
		return apperr.ErrForbidden
	}
	if settings.Locked {
		return errWikiLocked()
	}
	if page.Locked {
		return errPageLocked()
	}
	return nil
}

func errWikiLocked() error {
	return apperr.Forbidden(CodeWikiLocked, "this wiki is locked")
}

func errPageLocked() error {
	return apperr.Forbidden(CodePageLocked, "this wiki page is locked")
}

func errVersionConflict(current int) error {
	return apperr.Conflict(CodeVersionConflict, fmt.Sprintf("this page is now at version %d; reload the latest version before saving", current))
}

func errSlugExists() error {
	return apperr.Conflict(CodeSlugExists, "a page with this slug already exists in this wiki")
}

func errHomePageProtected() error {
	return apperr.Conflict(CodeHomePageProtected, "the home page of a wiki cannot be deleted")
}

func errAlreadyCurrent() error {
	return apperr.Conflict(CodeAlreadyCurrent, "this version is already the current version of the page")
}

func errTooManyPages() error {
	return apperr.Conflict(CodeTooManyPages, fmt.Sprintf("wiki cannot exceed %d pages", maxPagesPerWiki))
}

func checkFirstPageTitle(raw string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return defaultFirstPageTitle, nil
	}
	return checkSingleLine("first_page_title", raw, maxPageTitle, true)
}

func checkPageTitle(raw string) (string, error) {
	return checkSingleLine("title", raw, maxPageTitle, true)
}

func checkEditSummary(raw string) (string, error) {
	return checkSingleLine("edit_summary", raw, maxEditSummary, false)
}

func checkSingleLine(field, raw string, maxLen int, required bool) (string, error) {
	value := strings.Join(strings.Fields(raw), " ")
	switch {
	case !utf8.ValidString(value) || strings.ContainsFunc(value, unicode.IsControl):
		return "", apperr.Invalid(field, "contains invalid characters")
	case required && value == "":
		return "", apperr.Invalid(field, "is required")
	case utf8.RuneCountInString(value) > maxLen:
		return "", apperr.Invalid(field, "is too long")
	}
	return value, nil
}

// checkSlug validates a user-supplied slug or derives one from title.
func checkSlug(rawSlug, title, fallback string) (string, error) {
	trimmed := strings.TrimSpace(rawSlug)
	if trimmed == "" {
		derived := slugify(title)
		if derived == "" {
			return fallback, nil
		}
		return derived, nil
	}
	if !utf8.ValidString(trimmed) || len(trimmed) > maxPageSlug {
		return "", apperr.Invalid("slug", "is too long")
	}
	if !isValidSlug(trimmed) {
		return "", apperr.Invalid("slug", "must be letters and digits separated by single hyphens")
	}
	return trimmed, nil
}

func isValidSlug(s string) bool {
	if s == "" || s[0] == '-' || s[len(s)-1] == '-' {
		return false
	}
	prevHyphen := false
	for i := range len(s) {
		c := s[i]
		if c == '-' {
			if prevHyphen {
				return false
			}
			prevHyphen = true
			continue
		}
		prevHyphen = false
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}

// slugify turns an arbitrary title into a clean ASCII URL slug.
func slugify(title string) string {
	var b strings.Builder
	b.Grow(len(title))
	needHyphen := false
	for _, r := range strings.ToLower(title) {
		isASCIIAlphaNum := (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
		if isASCIIAlphaNum {
			if needHyphen && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			needHyphen = false
			if b.Len() >= maxPageSlug {
				break
			}
		} else if b.Len() > 0 {
			needHyphen = true
		}
	}
	return strings.Trim(b.String(), "-")
}

// checkPageContent validates and sanitizes rich HTML for a wiki page.
func checkPageContent(raw string) (string, error) {
	switch {
	case !utf8.ValidString(raw) || strings.ContainsRune(raw, 0):
		return "", apperr.Invalid("content_html", "contains invalid characters")
	case utf8.RuneCountInString(raw) > maxContentHTML:
		return "", apperr.Invalid("content_html", "is too long")
	}
	clean := sanitize.HTML(raw)
	if sanitize.IsBlank(clean) {
		return "", apperr.Invalid("content_html", "is required")
	}
	return clean, nil
}

func checkExpectedVersion(version int) error {
	if version < 1 {
		return apperr.Invalid("expected_version", "must be at least 1")
	}
	return nil
}

func defaultRevertSummary(targetVersion int) string {
	return fmt.Sprintf("Reverted to version %d", targetVersion)
}
