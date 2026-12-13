package attendance

import (
	"crypto/sha256"
	"crypto/subtle"
	"fmt"
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

func validStatus(status string) error {
	switch status {
	case StatusPresent, StatusLate, StatusExcused, StatusAbsent:
		return nil
	default:
		return apperr.Invalid("status", "must be present, late, excused or absent")
	}
}

func normalizeTitle(raw string) (string, error) {
	title := strings.TrimSpace(raw)
	if !utf8.ValidString(title) || strings.ContainsFunc(title, unicode.IsControl) {
		return "", apperr.Invalid("title", "contains invalid characters")
	}
	if utf8.RuneCountInString(title) > maxTitleLen {
		return "", apperr.Invalid("title", "is too long")
	}
	return title, nil
}

func normalizeProse(field, raw string, maxLen int) (string, error) {
	if !utf8.ValidString(raw) || strings.ContainsFunc(raw, func(r rune) bool {
		return unicode.IsControl(r) && r != '\n' && r != '\r' && r != '\t'
	}) {
		return "", apperr.Invalid(field, "contains invalid characters")
	}
	if utf8.RuneCountInString(raw) > maxLen {
		return "", apperr.Invalid(field, "is too long")
	}
	return strings.TrimSpace(raw), nil
}

func normalizeCode(raw *string) (*string, error) {
	if raw == nil {
		return nil, nil
	}
	code := strings.TrimSpace(*raw)
	if code == "" {
		return nil, nil
	}
	if !utf8.ValidString(code) || strings.ContainsFunc(code, unicode.IsControl) || strings.ContainsFunc(code, unicode.IsSpace) {
		return nil, apperr.Invalid("self_mark_code", "must not contain spaces or control characters")
	}
	if utf8.RuneCountInString(code) > maxCodeLen {
		return nil, apperr.Invalid("self_mark_code", "is too long")
	}
	return &code, nil
}

func validateSessionWindow(startsAt, endsAt time.Time) error {
	if startsAt.IsZero() {
		return apperr.Invalid("starts_at", "is required")
	}
	if endsAt.IsZero() {
		return apperr.Invalid("ends_at", "is required")
	}
	if !endsAt.After(startsAt) {
		return apperr.Invalid("ends_at", "must be after starts_at")
	}
	return nil
}

func validateBulkRecords(inputs []RecordInput) ([]RecordInput, error) {
	if len(inputs) == 0 || len(inputs) > maxBulkRecords {
		return nil, apperr.Invalid("records", fmt.Sprintf("must contain between 1 and %d entries", maxBulkRecords))
	}
	seen := make(map[uuid.UUID]struct{}, len(inputs))
	out := make([]RecordInput, len(inputs))
	for i, item := range inputs {
		if item.UserID == uuid.Nil {
			return nil, apperr.Invalid(fmt.Sprintf("records[%d].user_id", i), "is required")
		}
		if _, dup := seen[item.UserID]; dup {
			return nil, apperr.Invalid(fmt.Sprintf("records[%d].user_id", i), "duplicate user_id")
		}
		seen[item.UserID] = struct{}{}
		if err := validStatus(item.Status); err != nil {
			return nil, apperr.Invalid(fmt.Sprintf("records[%d].status", i), "must be present, late, excused or absent")
		}
		remarks, err := normalizeProse(fmt.Sprintf("records[%d].remarks", i), item.Remarks, maxRemarksLen)
		if err != nil {
			return nil, err
		}
		out[i] = RecordInput{UserID: item.UserID, Status: item.Status, Remarks: remarks}
	}
	return out, nil
}

// isSelfMarkOpen reports whether a session accepts student self-marking at now.
func isSelfMarkOpen(session Session, now time.Time) bool {
	return session.AllowSelfMark && !now.Before(session.StartsAt) && !now.After(session.EndsAt)
}

// verifySelfMarkCode compares a submitted PIN against expected in constant time
// via SHA-256 digests so neither content nor length leaks via timing.
func verifySelfMarkCode(expected *string, provided string) bool {
	if expected == nil {
		return true
	}
	expectedSum := sha256.Sum256([]byte(*expected))
	providedSum := sha256.Sum256([]byte(strings.TrimSpace(provided)))
	return subtle.ConstantTimeCompare(expectedSum[:], providedSum[:]) == 1
}

// attendanceRate computes (present + late + excused) / taken * 100 rounded to
// one decimal place, returning 0 when no session has been recorded yet.
func attendanceRate(present, late, excused, absent int) float64 {
	taken := present + late + excused + absent
	if taken == 0 {
		return 0
	}
	return math.Round(float64(present+late+excused)/float64(taken)*1000) / 10
}
