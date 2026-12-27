package stickynotes

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

func TestCheckColumnTitleAndTone(t *testing.T) {
	t.Parallel()

	title, err := checkColumnTitle("  Ide   Utama  ")
	if err != nil || title != "Ide Utama" {
		t.Fatalf("checkColumnTitle = (%q, %v), want (Ide Utama, nil)", title, err)
	}
	for _, bad := range []string{"", "   ", "\x00bad", strings.Repeat("a", maxColumnTitle+1)} {
		if _, err = checkColumnTitle(bad); !errors.Is(err, apperr.ErrValidation) {
			t.Errorf("checkColumnTitle(%q) = %v, want ErrValidation", bad, err)
		}
	}

	if tone, err := checkColumnTone(""); err != nil || tone != ToneNeutral {
		t.Errorf("checkColumnTone(empty) = (%q, %v), want neutral", tone, err)
	}
	for _, valid := range []string{ToneNeutral, ToneAccent, ToneInfo, ToneSuccess, ToneWarning} {
		if tone, err := checkColumnTone(valid); err != nil || tone != valid {
			t.Errorf("checkColumnTone(%q) = (%q, %v)", valid, tone, err)
		}
	}
	if _, err := checkColumnTone("rainbow"); !errors.Is(err, apperr.ErrValidation) {
		t.Errorf("checkColumnTone(rainbow) = %v, want ErrValidation", err)
	}
}

func TestCheckNoteBody(t *testing.T) {
	t.Parallel()

	body, err := checkNoteBody("  Baris 1\r\nBaris 2\toke  ")
	if err != nil || body != "Baris 1\nBaris 2\toke" {
		t.Fatalf("checkNoteBody = (%q, %v)", body, err)
	}
	for _, bad := range []string{"", " \n\t ", "bad\x00char", "bell\x07", strings.Repeat("x", maxNoteBody+1)} {
		if _, err = checkNoteBody(bad); !errors.Is(err, apperr.ErrValidation) {
			t.Errorf("checkNoteBody(%q) = %v, want ErrValidation", bad, err)
		}
	}
}

func TestCheckMaxNotesPerUser(t *testing.T) {
	t.Parallel()

	if err := checkMaxNotesPerUser(nil); err != nil {
		t.Errorf("nil limit = %v, want nil", err)
	}
	for _, okVal := range []int{1, 5, maxNotesPerUser} {
		v := okVal
		if err := checkMaxNotesPerUser(&v); err != nil {
			t.Errorf("limit %d = %v, want nil", okVal, err)
		}
	}
	for _, badVal := range []int{-1, 0, maxNotesPerUser + 1} {
		v := badVal
		if err := checkMaxNotesPerUser(&v); !errors.Is(err, apperr.ErrValidation) {
			t.Errorf("limit %d = %v, want ErrValidation", badVal, err)
		}
	}
}

func TestCheckColumnOrder(t *testing.T) {
	t.Parallel()

	c1, c2, c3 := uuid.New(), uuid.New(), uuid.New()
	existing := []Column{{ID: c1}, {ID: c2}, {ID: c3}}

	if err := checkColumnOrder(existing, []uuid.UUID{c3, c1, c2}); err != nil {
		t.Fatalf("valid reorder = %v", err)
	}
	for name, req := range map[string][]uuid.UUID{
		"missing":   {c1, c2},
		"duplicate": {c1, c1, c2},
		"unknown":   {c1, c2, uuid.New()},
	} {
		if err := checkColumnOrder(existing, req); !errors.Is(err, apperr.ErrValidation) {
			t.Errorf("%s = %v, want ErrValidation", name, err)
		}
	}
}

func TestMemberPermissions(t *testing.T) {
	t.Parallel()

	me := uuid.New()
	other := uuid.New()
	limitTwo := 2

	manager := member{userID: me, manage: true}
	student := member{userID: me, enrolled: true}
	reader := member{userID: me}

	unlocked := Settings{AllowVotes: true, MaxNotesPerUser: &limitTwo}
	locked := Settings{AllowVotes: true, MaxNotesPerUser: &limitTwo, Locked: true}
	noVotes := Settings{AllowVotes: false}

	// Add note rules
	if err := student.checkAddNote(unlocked, 1); err != nil {
		t.Errorf("student under limit: %v", err)
	}
	if err := student.checkAddNote(unlocked, 2); !errors.Is(err, apperr.ErrConflict) {
		t.Errorf("student at limit = %v, want ErrConflict", err)
	}
	if err := student.checkAddNote(locked, 0); !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("student on locked board = %v, want ErrForbidden", err)
	}
	if err := manager.checkAddNote(locked, 10); err != nil {
		t.Errorf("manager bypasses lock and limit: %v", err)
	}
	if err := reader.checkAddNote(unlocked, 0); !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("unenrolled reader = %v, want ErrForbidden", err)
	}

	// Modify note rules
	ownNote := Note{AuthorID: me}
	otherNote := Note{AuthorID: other}
	if err := student.checkModifyNote(unlocked, ownNote); err != nil {
		t.Errorf("student own note unlocked: %v", err)
	}
	if err := student.checkModifyNote(locked, ownNote); !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("student own note locked = %v, want ErrForbidden", err)
	}
	if err := student.checkModifyNote(unlocked, otherNote); !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("student other note = %v, want ErrForbidden", err)
	}
	if err := manager.checkModifyNote(locked, otherNote); err != nil {
		t.Errorf("manager modifies any note on locked board: %v", err)
	}

	// Vote rules
	if err := student.checkVote(unlocked); err != nil {
		t.Errorf("student vote unlocked: %v", err)
	}
	if err := student.checkVote(locked); !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("student vote locked = %v, want ErrForbidden", err)
	}
	if err := manager.checkVote(noVotes); !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("manager vote when disabled = %v, want ErrForbidden", err)
	}
	if err := manager.checkVote(locked); err != nil {
		t.Errorf("manager vote when allow_votes=true: %v", err)
	}

	// Anonymous visibility
	anon := Settings{AnonymousAuthors: true}
	if student.seesAuthor(anon) {
		t.Error("student must not see authors when anonymous_authors=true")
	}
	if !manager.seesAuthor(anon) {
		t.Error("manager sees authors even when anonymous_authors=true")
	}
	if !student.seesAuthor(unlocked) {
		t.Error("student sees authors when anonymous_authors=false")
	}
}
