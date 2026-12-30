package site

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/oapi-codegen/nullable"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

// homepageCountsTTL is how long visitors may see counts that are out of date.
const homepageCountsTTL = time.Minute

// HomepageRecord is the stored home page. A nil Draft means there is none, a
// nil Published that visitors see the built-in home page.
type HomepageRecord struct {
	Draft                 []byte
	Published             []byte
	DraftUpdatedAt        *time.Time
	PublishedAt           *time.Time
	Version               int
	HasUnpublishedChanges bool
}

// HomepageStore is the persistence contract of portal_homepage_layouts. Every
// write names the version it was made from, and answers with a conflict when
// the home page has changed since.
type HomepageStore interface {
	GetHomepage(ctx context.Context) (HomepageRecord, error)
	GetPublishedHomepage(ctx context.Context) (layout []byte, publishedAt *time.Time, err error)
	SaveHomepageDraft(ctx context.Context, layout []byte, version int, actorID uuid.UUID) (HomepageRecord, error)
	PublishHomepage(ctx context.Context, layout []byte, version int, actorID uuid.UUID) (HomepageRecord, error)
	ResetHomepage(ctx context.Context, version int) (HomepageRecord, error)
}

var _ HomepageStore = (*Repository)(nil)

// InstitutionCounts are the numbers an institution_stats widget can show.
type InstitutionCounts struct {
	Courses     int64
	Students    int64
	Instructors int64
	Categories  int64
}

// InstitutionCounter counts what other modules own (internal/api/homepage.go).
type InstitutionCounter interface {
	CountInstitution(ctx context.Context) (InstitutionCounts, error)
}

// HomepageStats are the counts to show; nil ones are not.
type HomepageStats struct {
	Courses, Students, Instructors, Categories *int64
}

// PublicHomepage is what a visitor gets. A nil Layout means the built-in page.
type PublicHomepage struct {
	Layout      *HomepageLayout
	PublishedAt *time.Time
	Stats       *HomepageStats
}

// AdminHomepage is what the editor works with.
type AdminHomepage struct {
	HomepageRecord
	Default HomepageLayout
	Stats   HomepageStats
}

// countsCache keeps the counts of the public home page, its most expensive part,
// from being made for each visitor.
type countsCache struct {
	mu      sync.Mutex
	counts  InstitutionCounts
	expires time.Time
}

// ---- Service ----

// GetPublicHomepage returns the published layout without its hidden parts. The
// counts in it are only those that a visible widget shows: the others are not
// public.
func (s *Service) GetPublicHomepage(ctx context.Context) (PublicHomepage, error) {
	if s.homepage == nil {
		return PublicHomepage{}, nil
	}
	raw, publishedAt, err := s.homepage.GetPublishedHomepage(ctx)
	if errors.Is(err, apperr.ErrNotFound) {
		return PublicHomepage{}, nil
	}
	if err != nil {
		return PublicHomepage{}, fmt.Errorf("site.GetPublicHomepage: %w", err)
	}
	layout := s.readableLayout(ctx, "published", raw)
	if layout == nil {
		return PublicHomepage{}, nil
	}
	shown := layout.visible()
	return PublicHomepage{Layout: &shown, PublishedAt: publishedAt, Stats: s.shownStats(ctx, shown)}, nil
}

// readableLayout reads a saved layout. One this version cannot read, such as after a
// downgrade, is logged and treated as if there were none, so that the home page
// still opens.
func (s *Service) readableLayout(ctx context.Context, name string, raw []byte) *HomepageLayout {
	if raw == nil {
		return nil
	}
	layout, err := decodeLayout(raw)
	if err != nil {
		s.logger.ErrorContext(ctx, "the saved home page cannot be read",
			slog.String("layout", name), slog.Any("error", err))
		return nil
	}
	return &layout
}

// shownStats returns the counts that the visible widgets of layout show.
func (s *Service) shownStats(ctx context.Context, layout HomepageLayout) *HomepageStats {
	var wanted HomepageStatistics
	for _, widget := range layout.widgets() {
		if props, ok := widget.Props.(*HomepageStatistics); ok {
			wanted.ShowCourses = wanted.ShowCourses || props.ShowCourses
			wanted.ShowStudents = wanted.ShowStudents || props.ShowStudents
			wanted.ShowInstructors = wanted.ShowInstructors || props.ShowInstructors
			wanted.ShowCategories = wanted.ShowCategories || props.ShowCategories
		}
	}
	if wanted == (HomepageStatistics{}) {
		return nil
	}
	stats := s.stats(ctx, wanted)
	return &stats
}

// stats counts what is wanted. Without the counts the page still opens, so a
// failure is only logged.
func (s *Service) stats(ctx context.Context, wanted HomepageStatistics) HomepageStats {
	counts, err := s.institutionCounts(ctx)
	if err != nil {
		s.logger.WarnContext(ctx, "count for the home page failed", slog.Any("error", err))
		return HomepageStats{}
	}
	pick := func(show bool, count int64) *int64 {
		if !show {
			return nil
		}
		return &count
	}
	return HomepageStats{
		Courses:     pick(wanted.ShowCourses, counts.Courses),
		Students:    pick(wanted.ShowStudents, counts.Students),
		Instructors: pick(wanted.ShowInstructors, counts.Instructors),
		Categories:  pick(wanted.ShowCategories, counts.Categories),
	}
}

func (s *Service) institutionCounts(ctx context.Context) (InstitutionCounts, error) {
	if s.counter == nil {
		return InstitutionCounts{}, errors.New("site: no institution counter")
	}
	s.counts.mu.Lock()
	defer s.counts.mu.Unlock()
	if s.now().Before(s.counts.expires) {
		return s.counts.counts, nil
	}
	counts, err := s.counter.CountInstitution(ctx)
	if err != nil {
		return InstitutionCounts{}, fmt.Errorf("site.institutionCounts: %w", err)
	}
	s.counts.counts, s.counts.expires = counts, s.now().Add(homepageCountsTTL)
	return counts, nil
}

// GetAdminHomepage returns the draft, the published layout, and the built-in
// home page as a layout. Requires system:manage.
func (s *Service) GetAdminHomepage(ctx context.Context, actorID uuid.UUID) (AdminHomepage, error) {
	if err := s.authorizeHomepage(ctx, actorID); err != nil {
		return AdminHomepage{}, err
	}
	record, err := s.homepage.GetHomepage(ctx)
	if err != nil {
		return AdminHomepage{}, fmt.Errorf("site.GetAdminHomepage: %w", err)
	}
	return s.adminHomepage(ctx, record)
}

func (s *Service) adminHomepage(ctx context.Context, record HomepageRecord) (AdminHomepage, error) {
	settings, err := s.Get(ctx)
	if err != nil {
		return AdminHomepage{}, fmt.Errorf("site.adminHomepage: %w", err)
	}
	if s.readableLayout(ctx, "draft", record.Draft) == nil {
		record.Draft, record.DraftUpdatedAt, record.HasUnpublishedChanges = nil, nil, false
	}
	if s.readableLayout(ctx, "published", record.Published) == nil {
		record.Published, record.PublishedAt = nil, nil
	}
	everything := HomepageStatistics{ShowCourses: true, ShowStudents: true, ShowInstructors: true, ShowCategories: true}
	return AdminHomepage{
		HomepageRecord: record,
		Default:        DefaultHomepageLayout(settings.DefaultLocale),
		Stats:          s.stats(ctx, everything),
	}, nil
}

// SaveHomepageDraft checks, cleans and saves raw as the draft, which visitors
// do not see. version is the one the changes were made from, or 0 for the
// current one. Requires system:manage.
func (s *Service) SaveHomepageDraft(ctx context.Context, actorID uuid.UUID, raw []byte, version int) (AdminHomepage, error) {
	if err := s.authorizeHomepage(ctx, actorID); err != nil {
		return AdminHomepage{}, err
	}
	_, clean, err := cleanLayout(raw, false)
	if err != nil {
		return AdminHomepage{}, err
	}
	current, err := s.homepage.GetHomepage(ctx)
	if err != nil {
		return AdminHomepage{}, fmt.Errorf("site.SaveHomepageDraft: %w", err)
	}
	saved, err := s.homepage.SaveHomepageDraft(ctx, clean, versionOr(version, current.Version), actorID)
	if err != nil {
		return AdminHomepage{}, fmt.Errorf("site.SaveHomepageDraft: %w", err)
	}
	return s.adminHomepage(ctx, saved)
}

// PublishHomepage shows raw, or without it the saved draft, to visitors, and
// publishes site.homepage_published after the commit. Requires system:manage.
func (s *Service) PublishHomepage(ctx context.Context, actorID uuid.UUID, raw []byte, version int) (AdminHomepage, error) {
	if err := s.authorizeHomepage(ctx, actorID); err != nil {
		return AdminHomepage{}, err
	}
	current, err := s.homepage.GetHomepage(ctx)
	if err != nil {
		return AdminHomepage{}, fmt.Errorf("site.PublishHomepage: %w", err)
	}
	if raw == nil {
		raw = current.Draft
	}
	if raw == nil {
		return AdminHomepage{}, apperr.Conflict("homepage_no_draft", "There is no home page draft to publish.")
	}
	layout, clean, err := cleanLayout(raw, true)
	if err != nil {
		return AdminHomepage{}, err
	}
	saved, err := s.homepage.PublishHomepage(ctx, clean, versionOr(version, current.Version), actorID)
	if err != nil {
		return AdminHomepage{}, fmt.Errorf("site.PublishHomepage: %w", err)
	}

	event := HomepagePublished{
		ActorID: actorID, Version: saved.Version,
		Sections: len(layout.Sections), Widgets: len(layout.widgets()), OccurredAt: s.now().UTC(),
	}
	if saved.PublishedAt != nil {
		event.OccurredAt = *saved.PublishedAt
	}
	s.publish(ctx, event)
	return s.adminHomepage(ctx, saved)
}

// ResetHomepage returns to the built-in home page, and publishes
// site.homepage_reset if there was anything to discard. Requires system:manage.
func (s *Service) ResetHomepage(ctx context.Context, actorID uuid.UUID) (AdminHomepage, error) {
	if err := s.authorizeHomepage(ctx, actorID); err != nil {
		return AdminHomepage{}, err
	}
	current, err := s.homepage.GetHomepage(ctx)
	if err != nil {
		return AdminHomepage{}, fmt.Errorf("site.ResetHomepage: %w", err)
	}
	if current.Draft == nil && current.Published == nil {
		return s.adminHomepage(ctx, current)
	}
	saved, err := s.homepage.ResetHomepage(ctx, current.Version)
	if err != nil {
		return AdminHomepage{}, fmt.Errorf("site.ResetHomepage: %w", err)
	}
	s.publish(ctx, HomepageReset{
		ActorID: actorID, Version: saved.Version, WasPublished: current.Published != nil, OccurredAt: s.now().UTC(),
	})
	return s.adminHomepage(ctx, saved)
}

// authorizeHomepage requires system:manage. Without a store there is no home
// page to edit.
func (s *Service) authorizeHomepage(ctx context.Context, actorID uuid.UUID) error {
	if err := s.authorizeManage(ctx, actorID); err != nil {
		return err
	}
	if s.homepage == nil {
		return fmt.Errorf("site: no home page store: %w", apperr.ErrNotFound)
	}
	return nil
}

func cleanLayout(raw []byte, complete bool) (HomepageLayout, []byte, error) {
	layout, err := ParseHomepageLayout(raw, complete)
	if err != nil {
		return HomepageLayout{}, nil, err
	}
	clean, err := json.Marshal(layout)
	if err != nil {
		return HomepageLayout{}, nil, fmt.Errorf("site: marshal home page: %w", err)
	}
	return layout, clean, nil
}

func versionOr(version, current int) int {
	if version == 0 {
		return current
	}
	return version
}

// ---- Repository ----

func homepageRecord(row sqlcdb.GetHomepageLayoutRow) HomepageRecord {
	return HomepageRecord{
		Draft: row.DraftLayout, Published: row.PublishedLayout,
		DraftUpdatedAt: row.DraftUpdatedAt, PublishedAt: row.PublishedAt,
		Version: int(row.Version), HasUnpublishedChanges: row.HasUnpublishedChanges,
	}
}

// homepageWrite reads the outcome of a write. No row means that the version was
// not the current one.
func homepageWrite(op string, row sqlcdb.GetHomepageLayoutRow, err error) (HomepageRecord, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return HomepageRecord{}, apperr.Conflict("homepage_changed", "The home page was changed by somebody else in the meantime.")
	}
	if err != nil {
		return HomepageRecord{}, fmt.Errorf("site.%s: %w", op, err)
	}
	return homepageRecord(row), nil
}

// storedVersion never matches a row when version does not fit the column.
func storedVersion(version int) int32 {
	if version < 1 || version > math.MaxInt32 {
		return 0
	}
	return int32(version)
}

// GetHomepage implements HomepageStore.
func (r *Repository) GetHomepage(ctx context.Context) (HomepageRecord, error) {
	row, err := r.queries.GetHomepageLayout(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return HomepageRecord{}, fmt.Errorf("site.GetHomepage: %w", apperr.ErrNotFound)
	}
	if err != nil {
		return HomepageRecord{}, fmt.Errorf("site.GetHomepage: %w", err)
	}
	return homepageRecord(row), nil
}

// GetPublishedHomepage implements HomepageStore.
func (r *Repository) GetPublishedHomepage(ctx context.Context) ([]byte, *time.Time, error) {
	row, err := r.queries.GetPublishedHomepageLayout(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, fmt.Errorf("site.GetPublishedHomepage: %w", apperr.ErrNotFound)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("site.GetPublishedHomepage: %w", err)
	}
	return row.PublishedLayout, row.PublishedAt, nil
}

// SaveHomepageDraft implements HomepageStore.
func (r *Repository) SaveHomepageDraft(ctx context.Context, layout []byte, version int, actorID uuid.UUID) (HomepageRecord, error) {
	row, err := r.queries.SaveHomepageDraft(ctx, sqlcdb.SaveHomepageDraftParams{
		Layout: layout, ActorID: &actorID, Version: storedVersion(version),
	})
	return homepageWrite("SaveHomepageDraft", sqlcdb.GetHomepageLayoutRow(row), err)
}

// PublishHomepage implements HomepageStore.
func (r *Repository) PublishHomepage(ctx context.Context, layout []byte, version int, actorID uuid.UUID) (HomepageRecord, error) {
	row, err := r.queries.PublishHomepageLayout(ctx, sqlcdb.PublishHomepageLayoutParams{
		Layout: layout, ActorID: &actorID, Version: storedVersion(version),
	})
	return homepageWrite("PublishHomepage", sqlcdb.GetHomepageLayoutRow(row), err)
}

// ResetHomepage implements HomepageStore.
func (r *Repository) ResetHomepage(ctx context.Context, version int) (HomepageRecord, error) {
	row, err := r.queries.ResetHomepageLayout(ctx, storedVersion(version))
	return homepageWrite("ResetHomepage", sqlcdb.GetHomepageLayoutRow(row), err)
}

// ---- HTTP Handler ----

func nullableOf[T any](value *T) nullable.Nullable[T] {
	if value == nil {
		return nullable.NewNullNullable[T]()
	}
	return nullable.NewNullableWithValue(*value)
}

func nullableJSON(raw []byte) nullable.Nullable[generated.HomepageLayout] {
	if raw == nil {
		return nullable.NewNullNullable[generated.HomepageLayout]()
	}
	return nullable.NewNullableWithValue(json.RawMessage(raw))
}

func statsResponse(stats HomepageStats) generated.HomepageStats {
	return generated.HomepageStats{
		Courses: stats.Courses, Students: stats.Students, Instructors: stats.Instructors, Categories: stats.Categories,
	}
}

func adminHomepageResponse(page AdminHomepage) (generated.AdminHomepageResultJSONResponse, error) {
	preset, err := json.Marshal(page.Default)
	if err != nil {
		return generated.AdminHomepageResultJSONResponse{}, fmt.Errorf("site: marshal default home page: %w", err)
	}
	return generated.AdminHomepageResultJSONResponse{
		DraftLayout:           nullableJSON(page.Draft),
		PublishedLayout:       nullableJSON(page.Published),
		DefaultLayout:         preset,
		HasUnpublishedChanges: page.HasUnpublishedChanges,
		DraftUpdatedAt:        nullableOf(page.DraftUpdatedAt),
		PublishedAt:           nullableOf(page.PublishedAt),
		Version:               page.Version,
		Stats:                 statsResponse(page.Stats),
	}, nil
}

// GetPortalHomepage implements generated.StrictServerInterface.
func (h *Handler) GetPortalHomepage(ctx context.Context, _ generated.GetPortalHomepageRequestObject) (generated.GetPortalHomepageResponseObject, error) {
	page, err := h.service.GetPublicHomepage(ctx)
	if err != nil {
		return nil, err
	}
	response := generated.GetPortalHomepage200JSONResponse{
		IsCustom: page.Layout != nil, PublishedAt: nullableOf(page.PublishedAt), Layout: nullableJSON(nil),
	}
	if page.Layout != nil {
		layout, marshalErr := json.Marshal(page.Layout)
		if marshalErr != nil {
			return nil, fmt.Errorf("site: marshal home page: %w", marshalErr)
		}
		response.Layout = nullableJSON(layout)
	}
	if page.Stats != nil {
		stats := statsResponse(*page.Stats)
		response.Stats = &stats
	}
	return response, nil
}

// GetAdminHomepage implements generated.StrictServerInterface.
func (h *Handler) GetAdminHomepage(ctx context.Context, _ generated.GetAdminHomepageRequestObject) (generated.GetAdminHomepageResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	page, err := h.service.GetAdminHomepage(ctx, actorID)
	if err != nil {
		return nil, err
	}
	response, err := adminHomepageResponse(page)
	if err != nil {
		return nil, err
	}
	return generated.GetAdminHomepage200JSONResponse{AdminHomepageResultJSONResponse: response}, nil
}

// SaveHomepageDraft implements generated.StrictServerInterface.
func (h *Handler) SaveHomepageDraft(ctx context.Context, request generated.SaveHomepageDraftRequestObject) (generated.SaveHomepageDraftResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	if request.Body == nil {
		return nil, apperr.ErrValidation
	}
	version, err := requestedVersion(request.Body.Version)
	if err != nil {
		return nil, err
	}
	page, err := h.service.SaveHomepageDraft(ctx, actorID, request.Body.Layout, version)
	if err != nil {
		return nil, err
	}
	response, err := adminHomepageResponse(page)
	if err != nil {
		return nil, err
	}
	return generated.SaveHomepageDraft200JSONResponse{AdminHomepageResultJSONResponse: response}, nil
}

// PublishHomepage implements generated.StrictServerInterface.
func (h *Handler) PublishHomepage(ctx context.Context, request generated.PublishHomepageRequestObject) (generated.PublishHomepageResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	var layout []byte
	version := 0
	if request.Body != nil {
		if request.Body.Layout != nil {
			layout = *request.Body.Layout
		}
		if version, err = requestedVersion(request.Body.Version); err != nil {
			return nil, err
		}
	}
	page, err := h.service.PublishHomepage(ctx, actorID, layout, version)
	if err != nil {
		return nil, err
	}
	response, err := adminHomepageResponse(page)
	if err != nil {
		return nil, err
	}
	return generated.PublishHomepage200JSONResponse{AdminHomepageResultJSONResponse: response}, nil
}

// ResetHomepage implements generated.StrictServerInterface.
func (h *Handler) ResetHomepage(ctx context.Context, _ generated.ResetHomepageRequestObject) (generated.ResetHomepageResponseObject, error) {
	actorID, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	page, err := h.service.ResetHomepage(ctx, actorID)
	if err != nil {
		return nil, err
	}
	response, err := adminHomepageResponse(page)
	if err != nil {
		return nil, err
	}
	return generated.ResetHomepage200JSONResponse{AdminHomepageResultJSONResponse: response}, nil
}

// requestedVersion is 0 when the client does not name one.
func requestedVersion(version *int) (int, error) {
	if version == nil {
		return 0, nil
	}
	if *version < 1 {
		return 0, apperr.Invalid("version", reasonRange)
	}
	return *version, nil
}
