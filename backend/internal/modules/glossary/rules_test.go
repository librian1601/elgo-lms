package glossary

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

func wantField(t *testing.T, err error, field string) {
	t.Helper()
	var invalid *apperr.ValidationError
	if !errors.As(err, &invalid) || invalid.Fields[field] == "" {
		t.Errorf("error = %v, want one about %q", err, field)
	}
}

func TestCheckContent(t *testing.T) {
	t.Parallel()
	content, err := checkContent(EntryInput{
		Concept:        "  Sel \t Punca ",
		DefinitionHTML: `<p onclick="x()">Sel <strong>induk</strong> R&amp;D</p><script>alert(1)</script>`,
		Aliases:        []string{"Stem cell", " stem  CELL", "sel punca", "SP"},
	})
	if err != nil {
		t.Fatalf("checkContent: %v", err)
	}
	if content.Concept != "Sel Punca" {
		t.Errorf("concept = %q", content.Concept)
	}
	if want := "<p>Sel <strong>induk</strong> R&amp;D</p>"; content.DefinitionHTML != want {
		t.Errorf("definition_html = %q, want %q", content.DefinitionHTML, want)
	}
	if content.DefinitionText != "Sel induk R&D" {
		t.Errorf("definition_text = %q", content.DefinitionText)
	}
	if got := fmt.Sprint(content.Aliases); got != "[Stem cell SP]" {
		t.Errorf("aliases = %s, want repeated ones dropped", got)
	}

	valid := EntryInput{Concept: "Sel", DefinitionHTML: "<p>x</p>"}
	with := func(change func(*EntryInput)) EntryInput {
		input := valid
		change(&input)
		return input
	}
	tests := []struct {
		name  string
		input EntryInput
		field string
	}{
		{"blank concept", with(func(e *EntryInput) { e.Concept = "  " }), "concept"},
		{"long concept", with(func(e *EntryInput) { e.Concept = strings.Repeat("é", maxConcept+1) }), "concept"},
		{"control character", with(func(e *EntryInput) { e.Concept = "a\x07b" }), "concept"},
		{"blank definition", with(func(e *EntryInput) { e.DefinitionHTML = "<p>&nbsp;</p>" }), "definition_html"},
		{"only a script", with(func(e *EntryInput) { e.DefinitionHTML = "<script>x</script>" }), "definition_html"},
		{"long definition", with(func(e *EntryInput) { e.DefinitionHTML = strings.Repeat("a", maxDefinition+1) }), "definition_html"},
		{"blank alias", with(func(e *EntryInput) { e.Aliases = []string{"a", " "} }), "aliases[1]"},
		{"long alias", with(func(e *EntryInput) { e.Aliases = []string{strings.Repeat("a", maxAlias+1)} }), "aliases[0]"},
		{"too many aliases", with(func(e *EntryInput) { e.Aliases = make([]string, maxAliases+1) }), "aliases"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, contentErr := checkContent(tt.input)
			wantField(t, contentErr, tt.field)
		})
	}
}

func TestMemberRules(t *testing.T) {
	t.Parallel()
	teacher := member{userID: uuid.New(), manage: true}
	author := member{userID: uuid.New(), enrolled: true}
	classmate := member{userID: uuid.New(), enrolled: true}
	auditor := member{userID: uuid.New()}
	open := Settings{RequireApproval: true, AllowStudentEntries: true}
	staffOnly := Settings{RequireApproval: true}
	pending := Entry{AuthorID: author.userID, Status: StatusPending}
	approved := Entry{AuthorID: author.userID, Status: StatusApproved}

	tests := []struct {
		name                        string
		member                      member
		settings                    Settings
		entry                       Entry
		see, add, edit, approveable bool
		editErr                     error
	}{
		{"teacher, pending", teacher, staffOnly, pending, true, true, true, true, nil},
		{"teacher, approved", teacher, staffOnly, approved, true, true, true, false, nil},
		{"author, pending", author, open, pending, true, true, true, false, nil},
		{"author, approved", author, open, approved, true, true, true, false, nil},
		{"author, entries by staff", author, staffOnly, pending, true, false, false, false, apperr.ErrForbidden},
		{"classmate, pending", classmate, open, pending, false, true, false, false, apperr.ErrNotFound},
		{"classmate, approved", classmate, open, approved, true, true, false, false, apperr.ErrForbidden},
		{"auditor, approved", auditor, open, approved, true, false, false, false, apperr.ErrForbidden},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if got := tt.member.canSee(tt.entry); got != tt.see {
				t.Errorf("canSee = %v", got)
			}
			if got := tt.member.canAdd(tt.settings); got != tt.add {
				t.Errorf("canAdd = %v", got)
			}
			if err := tt.member.checkAdd(tt.settings); (err == nil) != tt.add {
				t.Errorf("checkAdd = %v", err)
			}
			if got := tt.member.canEdit(tt.settings, tt.entry); got != tt.edit {
				t.Errorf("canEdit = %v", got)
			}
			if err := tt.member.checkEdit(tt.settings, tt.entry); !errors.Is(err, tt.editErr) {
				t.Errorf("checkEdit = %v, want %v", err, tt.editErr)
			}
			if got := tt.member.canApprove(tt.entry); got != tt.approveable {
				t.Errorf("canApprove = %v", got)
			}
		})
	}
}

func TestReview(t *testing.T) {
	t.Parallel()
	now := time.Now().UTC()
	earlier := now.Add(-time.Hour)
	teacher := member{userID: uuid.New(), manage: true}
	student := member{userID: uuid.New(), enrolled: true}
	strict, free := Settings{RequireApproval: true}, Settings{}
	approved := Entry{Status: StatusApproved, ApprovedAt: &earlier, ApprovedBy: &teacher.userID}

	if got := student.review(strict, Entry{}, now); got.Status != StatusPending || got.ApprovedAt != nil {
		t.Errorf("new entry of a participant = %+v", got)
	}
	if got := student.review(strict, approved, now); got.Status != StatusPending || got.ApprovedAt != nil || got.ApprovedBy != nil {
		t.Errorf("a changed entry stays approved: %+v", got)
	}
	if got := student.review(free, Entry{}, now); got.Status != StatusApproved || got.ApprovedAt == nil || got.ApprovedBy != nil {
		t.Errorf("new entry without approval = %+v", got)
	}
	if got := student.review(free, approved, now); !got.ApprovedAt.Equal(earlier) {
		t.Errorf("approved_at moved to %s", got.ApprovedAt)
	}
	if got := teacher.review(strict, Entry{Status: StatusPending}, now); got.Status != StatusApproved || *got.ApprovedBy != teacher.userID {
		t.Errorf("entry a teacher approved = %+v", got)
	}
}

func TestFilter(t *testing.T) {
	t.Parallel()
	activityID := uuid.New()
	student := member{userID: uuid.New(), enrolled: true}

	filter, err := student.filter(activityID, Search{Query: ` 50%_a\b  c `, Letter: "#", Status: StatusPending})
	if err != nil {
		t.Fatalf("filter: %v", err)
	}
	if *filter.Pattern != `%50\%\_a\\b c%` {
		t.Errorf("pattern = %q", *filter.Pattern)
	}
	if filter.Viewer == nil || *filter.Viewer != student.userID {
		t.Errorf("viewer = %v, want pending entries limited to the student", filter.Viewer)
	}
	if *filter.Letter != "#" || *filter.Status != StatusPending || filter.Page.Limit != DefaultPageSize {
		t.Errorf("filter = %+v", filter)
	}

	filter, err = member{manage: true}.filter(activityID, Search{Query: "  "})
	if err != nil || filter.Viewer != nil || filter.Pattern != nil || filter.Letter != nil || filter.Status != nil {
		t.Errorf("empty search of a teacher = %+v, %v", filter, err)
	}

	for field, search := range map[string]Search{
		"q":      {Query: strings.Repeat("a", maxSearch+1)},
		"letter": {Letter: "a"},
		"status": {Status: "rejected"},
		"limit":  {Page: Page{Limit: MaxPageSize + 1}},
		"offset": {Page: Page{Offset: -1}},
	} {
		_, err = student.filter(activityID, search)
		wantField(t, err, field)
	}
	for _, letter := range []string{"AB", "É", "0", "["} {
		_, err = student.filter(activityID, Search{Letter: letter})
		wantField(t, err, "letter")
	}
}
