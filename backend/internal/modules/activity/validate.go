package activity

import (
	"net/url"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/sanitize"
)

const (
	maxTitleLen   = 200
	maxSummaryLen = 10000
	maxBodyLen    = 100000
	maxURLLen     = 2048
)

// validText rejects strings PostgreSQL cannot store.
func validText(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}

// prose checks a free text value, which may span lines.
func prose(field, value string, maxLen int) error {
	if !validText(value) {
		return apperr.Invalid(field, "contains invalid characters")
	}
	if utf8.RuneCountInString(value) > maxLen {
		return apperr.Invalid(field, "is too long")
	}
	return nil
}

// normalizeActivity trims and checks the fields every kind has.
func normalizeActivity(activity Activity) (Activity, error) {
	title := strings.TrimSpace(activity.Title)
	switch {
	case !validText(title) || strings.ContainsFunc(title, unicode.IsControl):
		return Activity{}, apperr.Invalid("title", "contains invalid characters")
	case title == "":
		return Activity{}, apperr.Invalid("title", "is required")
	case utf8.RuneCountInString(title) > maxTitleLen:
		return Activity{}, apperr.Invalid("title", "is too long")
	}
	activity.Title = title
	if err := prose("summary", activity.Summary, maxSummaryLen); err != nil {
		return Activity{}, err
	}
	return activity, nil
}

// externalURL accepts absolute web addresses only, so that a link can never run
// script (javascript:, data:) or hide its destination behind a user name.
func externalURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	invalid := apperr.Invalid("external_url", "must be an http or https URL")
	if len(raw) > maxURLLen || !validText(raw) || strings.ContainsFunc(raw, unicode.IsControl) {
		return "", invalid
	}
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" || parsed.User != nil {
		return "", invalid
	}
	return raw, nil
}

func normalizePage(page Page) (Page, error) {
	if page.Format != FormatMarkdown && page.Format != FormatHTML {
		return Page{}, apperr.Invalid("content_format", "must be markdown or html")
	}
	if err := prose("body", page.Body, maxBodyLen); err != nil {
		return Page{}, err
	}
	if page.Format == FormatHTML {
		// Stored clean, so that no reader of the body depends on sanitizing it
		// first. Markdown stays as written: cleaning it as HTML would mangle
		// it, and it only becomes markup when it is rendered.
		page.Body = sanitize.HTML(page.Body)
	}
	return page, nil
}
