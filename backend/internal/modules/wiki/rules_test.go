package wiki

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

func TestCheckFirstPageTitleAndPageTitle(t *testing.T) {
	t.Parallel()

	if got, err := checkFirstPageTitle("   "); err != nil || got != defaultFirstPageTitle {
		t.Fatalf("empty first page title = (%q, %v), want %q", got, err, defaultFirstPageTitle)
	}
	if got, err := checkFirstPageTitle("  Beranda   Utama "); err != nil || got != "Beranda Utama" {
		t.Fatalf("first page title = (%q, %v)", got, err)
	}
	for _, bad := range []string{"", "   ", "bad\x00title", strings.Repeat("a", maxPageTitle+1)} {
		if _, err := checkPageTitle(bad); !errors.Is(err, apperr.ErrValidation) {
			t.Errorf("checkPageTitle(%q) = %v, want ErrValidation", bad, err)
		}
	}
}

func TestCheckSlug(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		raw   string
		title string
		want  string
	}{
		"derived":        {"", "Pengantar Algoritma & Struktur Data!", "pengantar-algoritma-struktur-data"},
		"non-latin":      {"", "!!!", defaultPageSlug},
		"explicit valid": {"bab-1-pengantar", "Ignored", "bab-1-pengantar"},
	}
	for name, tc := range cases {
		got, err := checkSlug(tc.raw, tc.title, defaultPageSlug)
		if err != nil || got != tc.want {
			t.Errorf("%s: checkSlug = (%q, %v), want %q", name, got, err, tc.want)
		}
	}

	for _, bad := range []string{"UpperCase", "has spaces", "double--hyphen", "-leading", "trailing-", "bad/slash", strings.Repeat("a", maxPageSlug+1)} {
		if _, err := checkSlug(bad, "Title", defaultPageSlug); !errors.Is(err, apperr.ErrValidation) {
			t.Errorf("checkSlug(%q) = %v, want ErrValidation", bad, err)
		}
	}
}

func TestCheckPageContentSanitization(t *testing.T) {
	t.Parallel()

	clean, err := checkPageContent(`<h2>Ringkasan</h2><p onclick="alert(1)">Halo <strong>dunia</strong></p><script>evil()</script>`)
	if err != nil {
		t.Fatalf("checkPageContent: %v", err)
	}
	if strings.Contains(clean, "script") || strings.Contains(clean, "onclick") || !strings.Contains(clean, "<strong>dunia</strong>") {
		t.Fatalf("sanitized = %q", clean)
	}

	for _, bad := range []string{"", "   ", "<script>alert(1)</script>", "<p>   </p>", "bad\x00byte"} {
		if _, err = checkPageContent(bad); !errors.Is(err, apperr.ErrValidation) {
			t.Errorf("checkPageContent(%q) = %v, want ErrValidation", bad, err)
		}
	}
}

func TestWikiMemberPermissions(t *testing.T) {
	t.Parallel()

	me := uuid.New()
	manager := member{userID: me, manage: true}
	student := member{userID: me, enrolled: true}
	reader := member{userID: me}

	openWiki := Settings{Locked: false}
	lockedWiki := Settings{Locked: true}
	openPage := Page{Locked: false}
	lockedPage := Page{Locked: true}

	if err := student.checkCreatePage(openWiki); err != nil {
		t.Errorf("student create open: %v", err)
	}
	if err := student.checkCreatePage(lockedWiki); !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("student create locked = %v, want ErrForbidden", err)
	}
	if err := manager.checkCreatePage(lockedWiki); err != nil {
		t.Errorf("manager create locked: %v", err)
	}
	if err := reader.checkCreatePage(openWiki); !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("reader create = %v, want ErrForbidden", err)
	}

	if err := student.checkEditPage(openWiki, openPage); err != nil {
		t.Errorf("student edit open: %v", err)
	}
	if err := student.checkEditPage(lockedWiki, openPage); !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("student edit locked wiki = %v, want ErrForbidden", err)
	}
	if err := student.checkEditPage(openWiki, lockedPage); !errors.Is(err, apperr.ErrForbidden) {
		t.Errorf("student edit locked page = %v, want ErrForbidden", err)
	}
	if err := manager.checkEditPage(lockedWiki, lockedPage); err != nil {
		t.Errorf("manager edit locked: %v", err)
	}
}
