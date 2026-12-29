package site

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	sqlcdb "github.com/librian1601/elgo-lms/backend/internal/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/db"
)

// Record is the persisted site_settings row of institution_settings.
type Record struct {
	Payload   []byte
	UpdatedAt time.Time
}

// Store is the persistence contract used by Service.
type Store interface {
	// Get returns apperr.ErrNotFound while no settings have been saved.
	Get(ctx context.Context) (Record, error)
	// Upsert saves payload in a single statement, so the change is committed
	// when it returns without error.
	Upsert(ctx context.Context, payload []byte, updatedBy uuid.UUID) (Record, error)
}

// TermRecord is the persisted academic term row of site_settings.
type TermRecord struct {
	Term      AcademicTerm
	UpdatedBy *uuid.UUID
	UpdatedAt time.Time
}

// TermStore is the persistence contract for dynamic academic term settings.
type TermStore interface {
	GetAcademicTerm(ctx context.Context) (TermRecord, error)
	UpsertAcademicTerm(ctx context.Context, term AcademicTerm, updatedBy uuid.UUID) (TermRecord, error)
}

// Repository backs Store, TermStore, PortalStore, LanguageStore, and LegalStore with sqlc queries on PostgreSQL.
type Repository struct {
	queries *sqlcdb.Queries
	pool    *pgxpool.Pool
}

var (
	_ Store         = (*Repository)(nil)
	_ TermStore     = (*Repository)(nil)
	_ LanguageStore = (*Repository)(nil)
)

// NewRepository creates a Repository on pool.
func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{queries: sqlcdb.New(pool), pool: pool}
}

// Get implements Store.
func (r *Repository) Get(ctx context.Context) (Record, error) {
	row, err := r.queries.GetSiteSettings(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return Record{}, fmt.Errorf("site.Get: %w", apperr.ErrNotFound)
	}
	if err != nil {
		return Record{}, fmt.Errorf("site.Get: %w", err)
	}
	return mapRecord(row), nil
}

// Upsert implements Store.
func (r *Repository) Upsert(ctx context.Context, payload []byte, updatedBy uuid.UUID) (Record, error) {
	row, err := r.queries.UpsertSiteSettings(ctx, sqlcdb.UpsertSiteSettingsParams{
		Payload:   payload,
		Metadata:  []byte(`{}`),
		UpdatedBy: &updatedBy,
	})
	if err != nil {
		return Record{}, fmt.Errorf("site.Upsert: %w", err)
	}
	return mapRecord(row), nil
}

func mapRecord(row sqlcdb.InstitutionSetting) Record {
	return Record{
		Payload:   row.Payload,
		UpdatedAt: row.UpdatedAt.UTC(),
	}
}

// ---- TermStore ----

// GetAcademicTerm implements TermStore.
func (r *Repository) GetAcademicTerm(ctx context.Context) (TermRecord, error) {
	row, err := r.queries.GetSiteAcademicTerm(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return TermRecord{Term: DefaultAcademicTerm()}, nil
	}
	if err != nil {
		return TermRecord{}, fmt.Errorf("site.GetAcademicTerm: %w", err)
	}
	return mapTermRecord(row.AcademicTermName, row.AcademicTermStartDate, row.AcademicTermEndDate,
		row.AcademicTermActive, row.AcademicTermVisible, row.UpdatedBy, row.UpdatedAt), nil
}

// UpsertAcademicTerm implements TermStore.
func (r *Repository) UpsertAcademicTerm(ctx context.Context, term AcademicTerm, updatedBy uuid.UUID) (TermRecord, error) {
	startDate, err := toPGDate(term.StartDate)
	if err != nil {
		return TermRecord{}, fmt.Errorf("site.UpsertAcademicTerm: %w", err)
	}
	endDate, err := toPGDate(term.EndDate)
	if err != nil {
		return TermRecord{}, fmt.Errorf("site.UpsertAcademicTerm: %w", err)
	}
	row, err := r.queries.UpsertSiteAcademicTerm(ctx, sqlcdb.UpsertSiteAcademicTermParams{
		AcademicTermName:      term.Name,
		AcademicTermStartDate: startDate,
		AcademicTermEndDate:   endDate,
		AcademicTermActive:    term.IsActive,
		AcademicTermVisible:   term.IsVisible,
		UpdatedBy:             &updatedBy,
	})
	if err != nil {
		return TermRecord{}, fmt.Errorf("site.UpsertAcademicTerm: %w", err)
	}
	return mapTermRecord(row.AcademicTermName, row.AcademicTermStartDate, row.AcademicTermEndDate,
		row.AcademicTermActive, row.AcademicTermVisible, row.UpdatedBy, row.UpdatedAt), nil
}

func mapTermRecord(
	name string,
	startDate, endDate pgtype.Date,
	isActive, isVisible bool,
	updatedBy *uuid.UUID,
	updatedAt time.Time,
) TermRecord {
	var startStr, endStr *string
	if startDate.Valid {
		s := startDate.Time.UTC().Format(dateLayout)
		startStr = &s
	}
	if endDate.Valid {
		s := endDate.Time.UTC().Format(dateLayout)
		endStr = &s
	}
	return TermRecord{
		Term: AcademicTerm{
			Name:      name,
			StartDate: startStr,
			EndDate:   endStr,
			IsActive:  isActive,
			IsVisible: isVisible,
		},
		UpdatedBy: updatedBy,
		UpdatedAt: updatedAt.UTC(),
	}
}

func toPGDate(raw *string) (pgtype.Date, error) {
	if raw == nil || *raw == "" {
		return pgtype.Date{Valid: false}, nil
	}
	parsed, err := time.Parse(dateLayout, *raw)
	if err != nil {
		return pgtype.Date{}, apperr.Invalid("academic_term", "invalid date format")
	}
	return pgtype.Date{Time: parsed.UTC(), Valid: true}, nil
}

// ---- LanguageStore ----

// ListLanguagePacks implements LanguageStore.
func (r *Repository) ListLanguagePacks(ctx context.Context) ([]LanguagePackMeta, error) {
	rows, err := r.queries.ListLanguagePacks(ctx)
	if err != nil {
		return nil, fmt.Errorf("site.ListLanguagePacks: %w", err)
	}
	out := make([]LanguagePackMeta, len(rows))
	for i, row := range rows {
		out[i] = mapLanguagePackMeta(row.Code, row.Name, row.NativeName, row.Bcp47, row.Dir,
			row.IsEnabled, row.KeyCount, row.Version, row.UpdatedBy, row.CreatedAt, row.UpdatedAt)
	}
	return out, nil
}

// ListEnabledLanguagePacks implements LanguageStore.
func (r *Repository) ListEnabledLanguagePacks(ctx context.Context) ([]LanguagePackMeta, error) {
	rows, err := r.queries.ListEnabledLanguagePacks(ctx)
	if err != nil {
		return nil, fmt.Errorf("site.ListEnabledLanguagePacks: %w", err)
	}
	out := make([]LanguagePackMeta, len(rows))
	for i, row := range rows {
		out[i] = mapLanguagePackMeta(row.Code, row.Name, row.NativeName, row.Bcp47, row.Dir,
			row.IsEnabled, row.KeyCount, row.Version, row.UpdatedBy, row.CreatedAt, row.UpdatedAt)
	}
	return out, nil
}

// GetLanguagePack implements LanguageStore.
func (r *Repository) GetLanguagePack(ctx context.Context, code Locale) (LanguagePack, error) {
	row, err := r.queries.GetLanguagePack(ctx, string(code))
	if errors.Is(err, pgx.ErrNoRows) {
		return LanguagePack{}, fmt.Errorf("site.GetLanguagePack: %w", apperr.ErrNotFound)
	}
	if err != nil {
		return LanguagePack{}, fmt.Errorf("site.GetLanguagePack: %w", err)
	}
	return mapLanguagePack(row)
}

// UpsertLanguagePackTx implements LanguageStore.
func (r *Repository) UpsertLanguagePackTx(
	ctx context.Context,
	code Locale,
	transform func(existing *LanguagePack) (LanguagePack, error),
) (LanguagePackMeta, error) {
	var saved LanguagePackMeta
	err := db.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := sqlcdb.New(tx)
		var existing *LanguagePack
		row, err := q.LockLanguagePack(ctx, string(code))
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("lock language pack: %w", err)
		}
		if err == nil {
			mapped, mapErr := mapLanguagePack(sqlcdb.GetLanguagePackRow(row))
			if mapErr != nil {
				return mapErr
			}
			existing = &mapped
		}

		next, err := transform(existing)
		if err != nil {
			return err
		}
		messagesRaw, err := json.Marshal(next.Messages)
		if err != nil {
			return fmt.Errorf("marshal language messages: %w", err)
		}
		upserted, err := q.UpsertLanguagePack(ctx, sqlcdb.UpsertLanguagePackParams{
			Code:       string(next.Code),
			Name:       next.Name,
			NativeName: next.NativeName,
			Bcp47:      next.BCP47,
			Dir:        next.Dir,
			IsEnabled:  next.IsEnabled,
			Messages:   messagesRaw,
			KeyCount:   int32(next.KeyCount), // #nosec G115 -- capped at MaxLanguagePackKeys (10,000)
			UpdatedBy:  next.UpdatedBy,
		})
		if err != nil {
			return fmt.Errorf("upsert language pack: %w", err)
		}
		saved = mapLanguagePackMeta(upserted.Code, upserted.Name, upserted.NativeName, upserted.Bcp47, upserted.Dir,
			upserted.IsEnabled, upserted.KeyCount, upserted.Version, upserted.UpdatedBy, upserted.CreatedAt, upserted.UpdatedAt)
		return nil
	})
	if err != nil {
		return LanguagePackMeta{}, err
	}
	return saved, nil
}

// UpdateLanguagePackMeta implements LanguageStore.
func (r *Repository) UpdateLanguagePackMeta(
	ctx context.Context,
	code Locale,
	name, nativeName, bcp47, dir string,
	isEnabled bool,
	updatedBy uuid.UUID,
) (LanguagePackMeta, error) {
	row, err := r.queries.UpdateLanguagePackMeta(ctx, sqlcdb.UpdateLanguagePackMetaParams{
		Code:       string(code),
		Name:       name,
		NativeName: nativeName,
		Bcp47:      bcp47,
		Dir:        dir,
		IsEnabled:  isEnabled,
		UpdatedBy:  &updatedBy,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return LanguagePackMeta{}, fmt.Errorf("site.UpdateLanguagePackMeta: %w", apperr.ErrNotFound)
	}
	if err != nil {
		return LanguagePackMeta{}, fmt.Errorf("site.UpdateLanguagePackMeta: %w", err)
	}
	return mapLanguagePackMeta(row.Code, row.Name, row.NativeName, row.Bcp47, row.Dir,
		row.IsEnabled, row.KeyCount, row.Version, row.UpdatedBy, row.CreatedAt, row.UpdatedAt), nil
}

// DeleteLanguagePack implements LanguageStore.
func (r *Repository) DeleteLanguagePack(ctx context.Context, code Locale) error {
	affected, err := r.queries.DeleteLanguagePack(ctx, string(code))
	if err != nil {
		return fmt.Errorf("site.DeleteLanguagePack: %w", err)
	}
	if affected == 0 {
		return fmt.Errorf("site.DeleteLanguagePack: %w", apperr.ErrNotFound)
	}
	return nil
}

func mapLanguagePack(row sqlcdb.GetLanguagePackRow) (LanguagePack, error) {
	messages := map[string]string{}
	if len(row.Messages) > 0 {
		if err := json.Unmarshal(row.Messages, &messages); err != nil {
			return LanguagePack{}, fmt.Errorf("decode language messages for %q: %w", row.Code, err)
		}
	}
	return LanguagePack{
		LanguagePackMeta: mapLanguagePackMeta(row.Code, row.Name, row.NativeName, row.Bcp47, row.Dir,
			row.IsEnabled, row.KeyCount, row.Version, row.UpdatedBy, row.CreatedAt, row.UpdatedAt),
		Messages: messages,
	}, nil
}

func mapLanguagePackMeta(
	code, name, nativeName, bcp47, dir string,
	isEnabled bool,
	keyCount, version int32,
	updatedBy *uuid.UUID,
	createdAt, updatedAt time.Time,
) LanguagePackMeta {
	return LanguagePackMeta{
		Code:       Locale(code),
		Name:       name,
		NativeName: nativeName,
		BCP47:      bcp47,
		Dir:        dir,
		IsEnabled:  isEnabled,
		KeyCount:   int(keyCount),
		Version:    int(version),
		UpdatedBy:  updatedBy,
		CreatedAt:  createdAt.UTC(),
		UpdatedAt:  updatedAt.UTC(),
	}
}
