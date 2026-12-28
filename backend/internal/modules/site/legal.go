package site

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/sanitize"
)

// Supported slugs of editable legal pages.
const (
	LegalSlugPrivacy = "privacy"
	LegalSlugTerms   = "terms"
)

// IsLegalSlug reports whether slug names one of the editable legal documents.
func IsLegalSlug(slug string) bool {
	return slug == LegalSlugPrivacy || slug == LegalSlugTerms
}

// LegalPage is a bilingual legal document shown publicly at /privacy or /terms.
type LegalPage struct {
	Slug          string
	TitleID       string
	TitleEN       string
	ContentHTMLID string
	ContentHTMLEN string
	UpdatedBy     *uuid.UUID
	UpdatedAt     time.Time
}

// LegalPageInput is the input of UpdateLegalPage.
type LegalPageInput struct {
	TitleID       string
	TitleEN       string
	ContentHTMLID string
	ContentHTMLEN string
}

// LegalStore is the persistence contract of site_legal_pages.
type LegalStore interface {
	GetLegalPage(ctx context.Context, slug string) (LegalPage, error)
	ListLegalPages(ctx context.Context) ([]LegalPage, error)
	UpdateLegalPage(ctx context.Context, slug string, page LegalPage) (LegalPage, error)
}

var _ LegalStore = (*Repository)(nil)

// ---- Service ----

// GetLegalPage returns a single legal document for public display.
func (s *Service) GetLegalPage(ctx context.Context, slug string) (LegalPage, error) {
	if !IsLegalSlug(slug) {
		return LegalPage{}, fmt.Errorf("site.GetLegalPage: %w", apperr.ErrNotFound)
	}
	if s.legal == nil {
		return LegalPage{}, fmt.Errorf("site.GetLegalPage: %w", apperr.ErrNotFound)
	}
	page, err := s.legal.GetLegalPage(ctx, slug)
	if err != nil {
		return LegalPage{}, fmt.Errorf("site.GetLegalPage: %w", err)
	}
	return page, nil
}

// ListLegalPages returns all editable legal pages. Requires system:manage.
func (s *Service) ListLegalPages(ctx context.Context, actorID uuid.UUID) ([]LegalPage, error) {
	if err := s.authorizeManage(ctx, actorID); err != nil {
		return nil, err
	}
	if s.legal == nil {
		return []LegalPage{}, nil
	}
	pages, err := s.legal.ListLegalPages(ctx)
	if err != nil {
		return nil, fmt.Errorf("site.ListLegalPages: %w", err)
	}
	return pages, nil
}

// UpdateLegalPage validates titles, sanitizes both Indonesian and English HTML
// bodies via platform/sanitize.HTML, saves the document, and publishes
// site.legal_page_updated after commit. Requires system:manage.
func (s *Service) UpdateLegalPage(ctx context.Context, actorID uuid.UUID, slug string, in LegalPageInput) (LegalPage, error) {
	if err := s.authorizeManage(ctx, actorID); err != nil {
		return LegalPage{}, err
	}
	if !IsLegalSlug(slug) {
		return LegalPage{}, fmt.Errorf("site.UpdateLegalPage: %w", apperr.ErrNotFound)
	}
	if s.legal == nil {
		return LegalPage{}, fmt.Errorf("site.UpdateLegalPage: %w", apperr.ErrNotFound)
	}

	titleID, err := lineField("title_id", in.TitleID, true)
	if err != nil {
		return LegalPage{}, err
	}
	titleEN, err := lineField("title_en", in.TitleEN, true)
	if err != nil {
		return LegalPage{}, err
	}
	htmlID, err := legalHTMLField("content_html_id", in.ContentHTMLID)
	if err != nil {
		return LegalPage{}, err
	}
	htmlEN, err := legalHTMLField("content_html_en", in.ContentHTMLEN)
	if err != nil {
		return LegalPage{}, err
	}

	saved, err := s.legal.UpdateLegalPage(ctx, slug, LegalPage{
		Slug:          slug,
		TitleID:       titleID,
		TitleEN:       titleEN,
		ContentHTMLID: htmlID,
		ContentHTMLEN: htmlEN,
		UpdatedBy:     &actorID,
	})
	if err != nil {
		return LegalPage{}, fmt.Errorf("site.UpdateLegalPage: %w", err)
	}

	s.publish(ctx, LegalPageUpdated{
		Slug:       saved.Slug,
		ActorID:    actorID,
		OccurredAt: saved.UpdatedAt,
	})
	return saved, nil
}

func legalHTMLField(field, raw string) (string, error) {
	if !utf8.ValidString(raw) || strings.ContainsRune(raw, 0) {
		return "", apperr.Invalid(field, "contains invalid characters")
	}
	if utf8.RuneCountInString(raw) > maxBodyLen {
		return "", apperr.Invalid(field, "is too long")
	}
	clean := sanitize.HTML(raw)
	if sanitize.IsBlank(clean) {
		return "", apperr.Invalid(field, "is required")
	}
	return clean, nil
}

// ---- Repository ----

func mapLegalPage(row sqlcdb.GetLegalPageRow) LegalPage {
	return LegalPage{
		Slug:          row.Slug,
		TitleID:       row.TitleID,
		TitleEN:       row.TitleEn,
		ContentHTMLID: row.ContentHtmlID,
		ContentHTMLEN: row.ContentHtmlEn,
		UpdatedBy:     row.UpdatedBy,
		UpdatedAt:     row.UpdatedAt.UTC(),
	}
}

// GetLegalPage implements LegalStore.
func (r *Repository) GetLegalPage(ctx context.Context, slug string) (LegalPage, error) {
	row, err := r.queries.GetLegalPage(ctx, slug)
	if errors.Is(err, pgx.ErrNoRows) {
		return LegalPage{}, fmt.Errorf("site.GetLegalPage: %w", apperr.ErrNotFound)
	}
	if err != nil {
		return LegalPage{}, fmt.Errorf("site.GetLegalPage: %w", err)
	}
	return mapLegalPage(row), nil
}

// ListLegalPages implements LegalStore.
func (r *Repository) ListLegalPages(ctx context.Context) ([]LegalPage, error) {
	rows, err := r.queries.ListLegalPages(ctx)
	if err != nil {
		return nil, fmt.Errorf("site.ListLegalPages: %w", err)
	}
	out := make([]LegalPage, len(rows))
	for i, row := range rows {
		out[i] = mapLegalPage(sqlcdb.GetLegalPageRow(row))
	}
	return out, nil
}

// UpdateLegalPage implements LegalStore.
func (r *Repository) UpdateLegalPage(ctx context.Context, slug string, page LegalPage) (LegalPage, error) {
	row, err := r.queries.UpdateLegalPage(ctx, sqlcdb.UpdateLegalPageParams{
		Slug:          slug,
		TitleID:       page.TitleID,
		TitleEn:       page.TitleEN,
		ContentHtmlID: page.ContentHTMLID,
		ContentHtmlEn: page.ContentHTMLEN,
		UpdatedBy:     page.UpdatedBy,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return LegalPage{}, fmt.Errorf("site.UpdateLegalPage: %w", apperr.ErrNotFound)
	}
	if err != nil {
		return LegalPage{}, fmt.Errorf("site.UpdateLegalPage: %w", err)
	}
	return mapLegalPage(sqlcdb.GetLegalPageRow(row)), nil
}

// ---- HTTP Handler ----

func legalPageResponse(page LegalPage) generated.LegalPage {
	return generated.LegalPage{
		Slug:          generated.LegalPageSlug(page.Slug),
		TitleId:       page.TitleID,
		TitleEn:       page.TitleEN,
		ContentHtmlId: page.ContentHTMLID,
		ContentHtmlEn: page.ContentHTMLEN,
		UpdatedAt:     page.UpdatedAt,
	}
}

// GetLegalPage implements generated.StrictServerInterface.
func (h *Handler) GetLegalPage(ctx context.Context, request generated.GetLegalPageRequestObject) (generated.GetLegalPageResponseObject, error) {
	page, err := h.service.GetLegalPage(ctx, string(request.Slug))
	if err != nil {
		return nil, err
	}
	return generated.GetLegalPage200JSONResponse(legalPageResponse(page)), nil
}

// ListAdminLegalPages implements generated.StrictServerInterface.
func (h *Handler) ListAdminLegalPages(ctx context.Context, _ generated.ListAdminLegalPagesRequestObject) (generated.ListAdminLegalPagesResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	pages, err := h.service.ListLegalPages(ctx, actorID)
	if err != nil {
		return nil, err
	}
	items := make([]generated.LegalPage, len(pages))
	for i, page := range pages {
		items[i] = legalPageResponse(page)
	}
	return generated.ListAdminLegalPages200JSONResponse{Items: items}, nil
}

// UpdateAdminLegalPage implements generated.StrictServerInterface.
func (h *Handler) UpdateAdminLegalPage(ctx context.Context, request generated.UpdateAdminLegalPageRequestObject) (generated.UpdateAdminLegalPageResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	saved, err := h.service.UpdateLegalPage(ctx, actorID, string(request.Slug), LegalPageInput{
		TitleID:       request.Body.TitleId,
		TitleEN:       request.Body.TitleEn,
		ContentHTMLID: request.Body.ContentHtmlId,
		ContentHTMLEN: request.Body.ContentHtmlEn,
	})
	if err != nil {
		return nil, err
	}
	return generated.UpdateAdminLegalPage200JSONResponse(legalPageResponse(saved)), nil
}
