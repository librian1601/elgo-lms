package site

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/authctx"
)

type fakeLanguageStore struct {
	mu    sync.Mutex
	packs map[Locale]LanguagePack
	now   time.Time
}

func newFakeLanguageStore(now time.Time) *fakeLanguageStore {
	return &fakeLanguageStore{
		packs: map[Locale]LanguagePack{},
		now:   now,
	}
}

func (f *fakeLanguageStore) ListLanguagePacks(context.Context) ([]LanguagePackMeta, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	codes := make([]Locale, 0, len(f.packs))
	for c := range f.packs {
		codes = append(codes, c)
	}
	slices.Sort(codes)
	out := make([]LanguagePackMeta, 0, len(codes))
	for _, c := range codes {
		out = append(out, f.packs[c].LanguagePackMeta)
	}
	return out, nil
}

func (f *fakeLanguageStore) ListEnabledLanguagePacks(ctx context.Context) ([]LanguagePackMeta, error) {
	all, err := f.ListLanguagePacks(ctx)
	if err != nil {
		return nil, err
	}
	var out []LanguagePackMeta
	for _, p := range all {
		if p.IsEnabled {
			out = append(out, p)
		}
	}
	return out, nil
}

func (f *fakeLanguageStore) GetLanguagePack(_ context.Context, code Locale) (LanguagePack, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	pack, ok := f.packs[code]
	if !ok {
		return LanguagePack{}, apperr.ErrNotFound
	}
	cp := pack
	cp.Messages = maps.Clone(pack.Messages)
	return cp, nil
}

func (f *fakeLanguageStore) UpsertLanguagePackTx(
	_ context.Context,
	code Locale,
	transform func(existing *LanguagePack) (LanguagePack, error),
) (LanguagePackMeta, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var existing *LanguagePack
	if cur, ok := f.packs[code]; ok {
		cp := cur
		cp.Messages = maps.Clone(cur.Messages)
		existing = &cp
	}
	next, err := transform(existing)
	if err != nil {
		return LanguagePackMeta{}, err
	}
	if existing != nil {
		next.Version = existing.Version + 1
		next.CreatedAt = existing.CreatedAt
	} else {
		next.Version = 1
		next.CreatedAt = f.now
	}
	next.UpdatedAt = f.now
	f.packs[code] = next
	return next.LanguagePackMeta, nil
}

func (f *fakeLanguageStore) UpdateLanguagePackMeta(
	_ context.Context,
	code Locale,
	name, nativeName, bcp47, dir string,
	isEnabled bool,
	updatedBy uuid.UUID,
) (LanguagePackMeta, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	cur, ok := f.packs[code]
	if !ok {
		return LanguagePackMeta{}, apperr.ErrNotFound
	}
	cur.Name = name
	cur.NativeName = nativeName
	cur.BCP47 = bcp47
	cur.Dir = dir
	cur.IsEnabled = isEnabled
	cur.Version++
	cur.UpdatedBy = &updatedBy
	cur.UpdatedAt = f.now
	f.packs[code] = cur
	return cur.LanguagePackMeta, nil
}

func (f *fakeLanguageStore) DeleteLanguagePack(_ context.Context, code Locale) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.packs[code]; !ok {
		return apperr.ErrNotFound
	}
	delete(f.packs, code)
	return nil
}

type langFixture struct {
	*fixture
	langs *fakeLanguageStore
}

func newLangFixture(t *testing.T) *langFixture {
	t.Helper()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	base := &fixture{
		store:     &fakeStore{now: now},
		cache:     newFakeCache(),
		publisher: &fakePublisher{},
		admin:     uuid.New(),
		teacher:   uuid.New(),
	}
	langs := newFakeLanguageStore(now)
	base.service = NewService(Dependencies{
		Store:      base.store,
		Languages:  langs,
		Cache:      base.cache,
		Authorizer: fakeAuthorizer{admins: map[uuid.UUID]bool{base.admin: true}},
		Publisher:  base.publisher,
		Logger:     slog.New(slog.DiscardHandler),
	})
	return &langFixture{fixture: base, langs: langs}
}

func TestDetectDirectionAndLocaleCodeValidation(t *testing.T) {
	t.Parallel()
	for _, rtl := range []string{"ar", "ar-sa", "he", "fa", "ur", "ur-pk"} {
		if got := DetectDirection(rtl); got != DirRTL {
			t.Errorf("DetectDirection(%q) = %q, want rtl", rtl, got)
		}
	}
	for _, ltr := range []string{"id", "en", "ja", "ms", "su", "zh-cn"} {
		if got := DetectDirection(ltr); got != DirLTR {
			t.Errorf("DetectDirection(%q) = %q, want ltr", ltr, got)
		}
	}
	for _, valid := range []string{"id", "en", "ja", "ar", "ms", "su", "zh-cn", "pt-br", "ar-sa"} {
		if !IsValidLocaleCode(valid) {
			t.Errorf("IsValidLocaleCode(%q) = false, want true", valid)
		}
	}
	for _, bad := range []string{"", "a", "AR", "en_US", "../ar", "ar/sa", "english", "zh-hans-cn"} {
		if IsValidLocaleCode(bad) {
			t.Errorf("IsValidLocaleCode(%q) = true, want false", bad)
		}
	}
}

func TestLanguagePackMergeReplaceCacheAndGuards(t *testing.T) {
	t.Parallel()
	f := newLangFixture(t)
	h := NewHandler(f.service)
	ctx := t.Context()

	// 1. Create Arabic pack without explicit dir -> auto-detects rtl.
	created, err := f.service.UpsertLanguagePack(ctx, f.admin, "ar", UpsertLanguagePackInput{
		Name:       "Arabic",
		NativeName: "العربية",
		BCP47:      "ar-SA",
		Messages: map[string]string{
			"nav.home":      "الرئيسية",
			"nav.dashboard": "لوحة التحكم",
		},
	})
	if err != nil {
		t.Fatalf("UpsertLanguagePack(ar): %v", err)
	}
	if created.Dir != DirRTL || created.Version != 1 || created.KeyCount != 2 || !created.IsEnabled {
		t.Fatalf("created = %+v, want rtl v1 keys=2 enabled", created)
	}

	// Active locale check sees ar.
	enabled, err := f.service.IsLocaleEnabled(ctx, "ar")
	if err != nil || !enabled {
		t.Fatalf("IsLocaleEnabled(ar) = %t, %v, want true", enabled, err)
	}

	// 2. Conditional GET /api/v1/languages/ar/bundle returns ETag + 304 and populates cache.
	resp, err := h.GetLanguageBundle(ctx, generated.GetLanguageBundleRequestObject{Code: "ar"})
	if err != nil {
		t.Fatalf("GetLanguageBundle: %v", err)
	}
	rec := httptest.NewRecorder()
	if err = resp.VisitGetLanguageBundleResponse(rec); err != nil {
		t.Fatalf("visit bundle: %v", err)
	}
	etag1 := rec.Header().Get("ETag")
	if rec.Code != http.StatusOK || etag1 == "" {
		t.Fatalf("bundle GET = %d etag=%q", rec.Code, etag1)
	}

	resp304, err := h.GetLanguageBundle(ctx, generated.GetLanguageBundleRequestObject{
		Code:   "ar",
		Params: generated.GetLanguageBundleParams{IfNoneMatch: &etag1},
	})
	if err != nil {
		t.Fatalf("GetLanguageBundle 304: %v", err)
	}
	rec304 := httptest.NewRecorder()
	if err = resp304.VisitGetLanguageBundleResponse(rec304); err != nil {
		t.Fatalf("visit 304: %v", err)
	}
	if rec304.Code != http.StatusNotModified {
		t.Fatalf("conditional GET = %d, want 304", rec304.Code)
	}

	// 3. Delta merge preserves existing keys, overrides updated key, adds new key, bumps version & invalidates cache.
	merged, err := f.service.UpsertLanguagePack(ctx, f.admin, "ar", UpsertLanguagePackInput{
		Name:       "Arabic",
		NativeName: "العربية",
		BCP47:      "ar-SA",
		Mode:       ImportModeMerge,
		Messages: map[string]string{
			"nav.dashboard": "لوحة القيادة",
			"common.save":   "حفظ",
		},
	})
	if err != nil {
		t.Fatalf("UpsertLanguagePack(merge): %v", err)
	}
	if merged.Version != 2 || merged.KeyCount != 3 {
		t.Fatalf("merged = %+v, want v2 keys=3", merged)
	}
	bundle, pub, err := f.service.GetLanguageBundle(ctx, "ar", nil)
	if err != nil || !pub {
		t.Fatalf("GetLanguageBundle after merge = %v, pub=%t", err, pub)
	}
	if bundle.Messages["nav.home"] != "الرئيسية" || bundle.Messages["nav.dashboard"] != "لوحة القيادة" || bundle.Messages["common.save"] != "حفظ" {
		t.Fatalf("merged messages = %v", bundle.Messages)
	}
	if bundle.ETag() == etag1 {
		t.Errorf("bundle ETag did not change after merge")
	}

	// 4. Replace replaces all messages.
	replaced, err := f.service.UpsertLanguagePack(ctx, f.admin, "ar", UpsertLanguagePackInput{
		Name:       "Arabic",
		NativeName: "العربية",
		BCP47:      "ar-SA",
		Mode:       ImportModeReplace,
		Messages:   map[string]string{"nav.home": "الرئيسية"},
	})
	if err != nil {
		t.Fatalf("UpsertLanguagePack(replace): %v", err)
	}
	if replaced.Version != 3 || replaced.KeyCount != 1 {
		t.Fatalf("replaced = %+v, want v3 keys=1", replaced)
	}

	// 5. Switch site.default_locale to "ar", then verify disable & delete return 409 Conflict.
	if _, err = f.service.Update(ctx, f.admin, Input{DefaultLocale: "ar"}); err != nil {
		t.Fatalf("Update(default_locale=ar): %v", err)
	}
	disable := false
	if _, err = f.service.UpdateLanguagePack(ctx, f.admin, "ar", PatchLanguagePackInput{IsEnabled: &disable}); !errors.Is(err, apperr.ErrConflict) {
		t.Fatalf("disable default locale err = %v, want ErrConflict", err)
	}
	if err = f.service.DeleteLanguagePack(ctx, f.admin, "ar"); !errors.Is(err, apperr.ErrConflict) {
		t.Fatalf("delete default locale err = %v, want ErrConflict", err)
	}

	// 6. Built-in id/en cannot be modified or deleted.
	if err = f.service.DeleteLanguagePack(ctx, f.admin, "id"); !errors.Is(err, apperr.ErrConflict) {
		t.Fatalf("delete built-in id err = %v, want ErrConflict", err)
	}
	if _, err = f.service.UpsertLanguagePack(ctx, f.admin, "en", UpsertLanguagePackInput{
		Name: "English", NativeName: "English", BCP47: "en-US", Messages: map[string]string{"a": "b"},
	}); !errors.Is(err, apperr.ErrConflict) {
		t.Fatalf("upsert built-in en err = %v, want ErrConflict", err)
	}

	// 7. Validation caps: > 10,000 keys and > 2 MiB rejected.
	tooMany := make(map[string]string, MaxLanguagePackKeys+1)
	for i := range MaxLanguagePackKeys + 1 {
		tooMany[fmt.Sprintf("k.%05d", i)] = "v"
	}
	if _, err = f.service.UpsertLanguagePack(ctx, f.admin, "ja", UpsertLanguagePackInput{
		Name: "Japanese", NativeName: "日本語", BCP47: "ja-JP", Messages: tooMany,
	}); !errors.Is(err, apperr.ErrValidation) {
		t.Fatalf(">10000 keys err = %v, want ErrValidation", err)
	}

	tooBig := map[string]string{}
	bigVal := strings.Repeat("a", 7000)
	for i := range 320 {
		tooBig[fmt.Sprintf("big.%03d", i)] = bigVal
	}
	if _, err = f.service.UpsertLanguagePack(ctx, f.admin, "ja", UpsertLanguagePackInput{
		Name: "Japanese", NativeName: "日本語", BCP47: "ja-JP", Messages: tooBig,
	}); !errors.Is(err, apperr.ErrValidation) {
		t.Fatalf(">2MiB err = %v, want ErrValidation", err)
	}

	// 8. Switch default back to id, disable ar -> anonymous gets 404, admin gets private bundle.
	if _, err = f.service.Update(ctx, f.admin, Input{DefaultLocale: LocaleID}); err != nil {
		t.Fatalf("Update(default_locale=id): %v", err)
	}
	if _, err = f.service.UpdateLanguagePack(ctx, f.admin, "ar", PatchLanguagePackInput{IsEnabled: &disable}); err != nil {
		t.Fatalf("disable ar: %v", err)
	}
	if _, _, err = f.service.GetLanguageBundle(ctx, "ar", nil); !errors.Is(err, apperr.ErrNotFound) {
		t.Fatalf("anonymous disabled bundle err = %v, want ErrNotFound", err)
	}
	adminCtx := authctx.WithUserID(ctx, f.admin)
	adminResp, err := h.GetLanguageBundle(adminCtx, generated.GetLanguageBundleRequestObject{Code: "ar"})
	if err != nil {
		t.Fatalf("admin disabled bundle: %v", err)
	}
	adminRec := httptest.NewRecorder()
	if err = adminResp.VisitGetLanguageBundleResponse(adminRec); err != nil {
		t.Fatalf("visit admin disabled bundle: %v", err)
	}
	if adminRec.Code != http.StatusOK || adminRec.Header().Get("Cache-Control") != privateBundleCacheControl {
		t.Fatalf("admin disabled bundle = %d cc=%q", adminRec.Code, adminRec.Header().Get("Cache-Control"))
	}

	// Non-admin forbidden.
	if _, err = f.service.ListAdminLanguages(ctx, f.teacher); !errors.Is(err, apperr.ErrForbidden) {
		t.Fatalf("teacher ListAdminLanguages err = %v, want ErrForbidden", err)
	}
}
