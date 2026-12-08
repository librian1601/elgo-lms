package assignment

import (
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

func conflictCode(err error) string {
	var conflict *apperr.ConflictError
	if errors.As(err, &conflict) {
		return conflict.Code
	}
	return ""
}

// invalidField is the field a validation error names.
func invalidField(err error) string {
	var invalid *apperr.ValidationError
	if errors.As(err, &invalid) {
		for field := range invalid.Fields {
			return field
		}
	}
	return ""
}

func TestLateness(t *testing.T) {
	t.Parallel()
	due := time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)
	cutoff := due.Add(48 * time.Hour)
	before, after, past := due.Add(-time.Second), due.Add(time.Microsecond), cutoff.Add(time.Second)

	tests := []struct {
		name         string
		due, cutoff  *time.Time
		allowLate    bool
		now          time.Time
		late, closed bool
	}{
		{name: "no deadline", allowLate: true, now: past},
		{name: "no deadline, late not allowed", now: past},
		{name: "before due", due: &due, allowLate: true, now: before},
		{name: "exactly due", due: &due, now: due},
		{name: "after due, late allowed", due: &due, allowLate: true, now: after, late: true},
		{name: "after due, late not allowed", due: &due, now: after, late: true, closed: true},
		{name: "before due, late not allowed", due: &due, cutoff: &cutoff, now: before},
		{name: "exactly at the cutoff", due: &due, cutoff: &cutoff, allowLate: true, now: cutoff, late: true},
		{name: "after the cutoff", due: &due, cutoff: &cutoff, allowLate: true, now: past, late: true, closed: true},
		{name: "cutoff without due date, open", cutoff: &cutoff, allowLate: true, now: after},
		{name: "cutoff without due date, closed", cutoff: &cutoff, allowLate: true, now: past, closed: true},
		{name: "a cutoff closes even without allow_late", cutoff: &cutoff, now: past, closed: true},
		// The comparison is of instants, not of wall clocks.
		{name: "other time zone", due: &due, now: before.In(time.FixedZone("WIB", 7*3600))},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			late, err := lateness(Settings{DueAt: tt.due, LateCutoffAt: tt.cutoff, AllowLate: tt.allowLate}, tt.now)
			if late != tt.late || (conflictCode(err) == CodeSubmissionsClosed) != tt.closed || (err != nil) != tt.closed {
				t.Errorf("lateness = %v, %v; want late %v, closed %v", late, err, tt.late, tt.closed)
			}
		})
	}
}

func TestCheckWork(t *testing.T) {
	t.Parallel()
	file := func(size int64) *Upload { return &Upload{FileName: "a.pdf", Size: size} }

	tests := []struct {
		name, submissionType, text string
		file                       *Upload
		field                      string // empty when accepted
	}{
		{name: "text", submissionType: TypeText, text: "essay"},
		{name: "text missing", submissionType: TypeText, text: " \n\t", field: "text_content"},
		{name: "text with a file", submissionType: TypeText, text: "essay", file: file(1), field: "file"},
		{name: "file", submissionType: TypeFile, file: file(1)},
		{name: "file missing", submissionType: TypeFile, field: "file"},
		{name: "file with text", submissionType: TypeFile, text: "essay", file: file(1), field: "text_content"},
		{name: "file with blank text", submissionType: TypeFile, text: "  ", file: file(1)},
		{name: "both, text only", submissionType: TypeBoth, text: "essay"},
		{name: "both, file only", submissionType: TypeBoth, file: file(1)},
		{name: "both, both", submissionType: TypeBoth, text: "essay", file: file(1)},
		{name: "both, nothing", submissionType: TypeBoth, field: "text_content"},
		{name: "empty file", submissionType: TypeBoth, file: file(0), field: "file"},
		{name: "file at the limit", submissionType: TypeBoth, file: file(100)},
		{name: "file over the limit", submissionType: TypeBoth, file: file(101), field: "file"},
		{name: "text too long", submissionType: TypeBoth, text: strings.Repeat("é", maxTextLen+1), field: "text_content"},
		{name: "NUL byte", submissionType: TypeText, text: "a\x00", field: "text_content"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := checkWork(Settings{SubmissionType: tt.submissionType, MaxFileSizeBytes: 100},
				Work{Text: tt.text, File: tt.file})
			if invalidField(err) != tt.field || (err == nil) != (tt.field == "") {
				t.Errorf("checkWork = %v, want field %q", err, tt.field)
			}
		})
	}
}

func TestCheckScore(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		score, maxScore float64
		ok              bool
	}{
		{0, 100, true},
		{100, 100, true},
		{87.25, 100, true},
		{0.29, 10, true}, // 0.29*100 is not exactly 29 in binary
		{9999.99, 9999.99, true},
		{-0.01, 100, false},
		{100.01, 100, false},
		{99.999, 100, false},
		{math.NaN(), 100, false},
		{math.Inf(1), 100, false},
	} {
		err := checkScore(tt.score, tt.maxScore)
		if (err == nil) != tt.ok || (err != nil && invalidField(err) != "score") {
			t.Errorf("checkScore(%v, %v) = %v", tt.score, tt.maxScore, err)
		}
	}
}

func TestNormalizeSettings(t *testing.T) {
	t.Parallel()
	valid := Settings{SubmissionType: TypeBoth, MaxScore: 100, MaxFileSizeBytes: DefaultMaxFileSize}
	due := time.Date(2026, 12, 10, 19, 0, 0, 1234, time.FixedZone("WIB", 7*3600))

	same := valid
	same.DueAt, same.LateCutoffAt = &due, &due
	normalized, err := normalizeSettings(same)
	if err != nil || normalized.DueAt.Location() != time.UTC || normalized.DueAt.Nanosecond() != 1000 {
		t.Fatalf("normalizeSettings = %+v, %v", normalized, err)
	}

	for field, change := range map[string]func(*Settings){
		"submission_type":     func(s *Settings) { s.SubmissionType = "video" },
		"max_score":           func(s *Settings) { s.MaxScore = 0 },
		"max_file_size_bytes": func(s *Settings) { s.MaxFileSizeBytes = MaxFileSizeLimit + 1 },
		"instructions":        func(s *Settings) { s.Instructions = strings.Repeat("a", maxInstructionsLen+1) },
		"late_cutoff_at": func(s *Settings) {
			earlier := due.Add(-time.Minute)
			s.DueAt, s.LateCutoffAt = &due, &earlier
		},
	} {
		settings := valid
		change(&settings)
		if _, err := normalizeSettings(settings); invalidField(err) != field {
			t.Errorf("%s = %v", field, err)
		}
	}
	for _, maxScore := range []float64{-1, 10000, 1.005, math.NaN()} {
		settings := valid
		settings.MaxScore = maxScore
		if _, err := normalizeSettings(settings); invalidField(err) != "max_score" {
			t.Errorf("max_score %v = %v", maxScore, err)
		}
	}
}
