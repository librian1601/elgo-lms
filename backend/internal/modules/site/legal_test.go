package site

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
)

type memLegalStore struct {
	pages map[string]LegalPage
}

func newMemLegalStore() *memLegalStore {
	now := time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)
	return &memLegalStore{
		pages: map[string]LegalPage{
			LegalSlugPrivacy: {
				Slug:          LegalSlugPrivacy,
				TitleID:       "Kebijakan Privasi",
				TitleEN:       "Privacy Policy",
				ContentHTMLID: "<p>Privasi</p>",
				ContentHTMLEN: "<p>Privacy</p>",
				UpdatedAt:     now,
			},
			LegalSlugTerms: {
				Slug:          LegalSlugTerms,
				TitleID:       "Syarat Layanan",
				TitleEN:       "Terms of Service",
				ContentHTMLID: "<p>Syarat</p>",
				ContentHTMLEN: "<p>Terms</p>",
				UpdatedAt:     now,
			},
		},
	}
}

func (m *memLegalStore) GetLegalPage(_ context.Context, slug string) (LegalPage, error) {
	p, ok := m.pages[slug]
	if !ok {
		return LegalPage{}, apperr.ErrNotFound
	}
	return p, nil
}

func (m *memLegalStore) ListLegalPages(_ context.Context) ([]LegalPage, error) {
	return []LegalPage{m.pages[LegalSlugPrivacy], m.pages[LegalSlugTerms]}, nil
}

func (m *memLegalStore) UpdateLegalPage(_ context.Context, slug string, page LegalPage) (LegalPage, error) {
	if _, ok := m.pages[slug]; !ok {
		return LegalPage{}, apperr.ErrNotFound
	}
	page.UpdatedAt = time.Now().UTC()
	m.pages[slug] = page
	return page, nil
}

type legalTestAuth struct{ allow bool }

func (a legalTestAuth) Can(context.Context, uuid.UUID, string, rbac.ContextType, *uuid.UUID) (bool, error) {
	return a.allow, nil
}

type legalEventRecorder struct {
	events []eventbus.Event
}

func (r *legalEventRecorder) PublishAsync(_ context.Context, e eventbus.Event) error {
	r.events = append(r.events, e)
	return nil
}

func TestLegalPagesServiceSanitizationAndPermissions(t *testing.T) {
	t.Parallel()
	store := newMemLegalStore()
	pub := &legalEventRecorder{}
	adminSvc := NewService(Dependencies{
		Legal:      store,
		Authorizer: legalTestAuth{allow: true},
		Publisher:  pub,
	})
	viewerSvc := NewService(Dependencies{
		Legal:      store,
		Authorizer: legalTestAuth{allow: false},
	})

	// Public read works for privacy and terms, rejects unknown slug.
	page, err := viewerSvc.GetLegalPage(t.Context(), LegalSlugPrivacy)
	if err != nil || page.TitleID != "Kebijakan Privasi" {
		t.Fatalf("GetLegalPage(privacy) = %+v, %v", page, err)
	}
	if _, notFoundErr := viewerSvc.GetLegalPage(t.Context(), "cookies"); !errors.Is(notFoundErr, apperr.ErrNotFound) {
		t.Fatalf("GetLegalPage(cookies) = %v, want ErrNotFound", notFoundErr)
	}

	// Non-admin blocked from admin list and update.
	if _, listErr := viewerSvc.ListLegalPages(t.Context(), uuid.New()); !errors.Is(listErr, apperr.ErrForbidden) {
		t.Fatalf("ListLegalPages non-admin = %v, want ErrForbidden", listErr)
	}
	if _, updErr := viewerSvc.UpdateLegalPage(t.Context(), uuid.New(), LegalSlugPrivacy, LegalPageInput{
		TitleID: "A", TitleEN: "B", ContentHTMLID: "<p>A</p>", ContentHTMLEN: "<p>B</p>",
	}); !errors.Is(updErr, apperr.ErrForbidden) {
		t.Fatalf("UpdateLegalPage non-admin = %v, want ErrForbidden", updErr)
	}

	// Admin update sanitizes XSS vectors and publishes post-commit event.
	actorID := uuid.New()
	saved, err := adminSvc.UpdateLegalPage(t.Context(), actorID, LegalSlugTerms, LegalPageInput{
		TitleID:       "  Ketentuan Baru  ",
		TitleEN:       "  Updated Terms  ",
		ContentHTMLID: "<h2>Aturan</h2><p>Aman</p><script>alert(1)</script><img src=x onerror=alert(2)>",
		ContentHTMLEN: "<h2>Rules</h2><p>Safe</p><a href=\"javascript:alert(3)\">Bad</a>",
	})
	if err != nil {
		t.Fatalf("UpdateLegalPage: %v", err)
	}
	if saved.TitleID != "Ketentuan Baru" || saved.TitleEN != "Updated Terms" {
		t.Errorf("titles not trimmed: %+v", saved)
	}
	if strings.Contains(saved.ContentHTMLID, "<script") || strings.Contains(saved.ContentHTMLID, "onerror") {
		t.Errorf("HTML ID not sanitized: %s", saved.ContentHTMLID)
	}
	if strings.Contains(saved.ContentHTMLEN, "javascript:") {
		t.Errorf("HTML EN not sanitized: %s", saved.ContentHTMLEN)
	}
	if len(pub.events) != 1 || pub.events[0].EventName() != EventLegalPageUpdated {
		t.Errorf("events = %+v, want 1 LegalPageUpdated", pub.events)
	}

	// Script-only content becomes blank after sanitization and is rejected.
	if _, blankErr := adminSvc.UpdateLegalPage(t.Context(), actorID, LegalSlugTerms, LegalPageInput{
		TitleID: "A", TitleEN: "B",
		ContentHTMLID: "<script>alert(1)</script>",
		ContentHTMLEN: "<p>Valid</p>",
	}); !errors.Is(blankErr, apperr.ErrValidation) {
		t.Fatalf("blank sanitized HTML = %v, want ErrValidation", blankErr)
	}
}
