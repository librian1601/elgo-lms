package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/modules/site"
)

func TestIntegrationDynamicLanguagePacks(t *testing.T) {
	it := newIntegration(t, nil)
	it.cleanSiteState(t)

	cleanPacks := func() {
		ctx, cancel := context.WithTimeout(context.Background(), cleanupTimeout)
		defer cancel()
		if _, err := it.pool.Exec(ctx, "DELETE FROM language_packs WHERE code IN ('ar', 'ja')"); err != nil {
			t.Errorf("clean language_packs: %v", err)
		}
		if err := it.redis.Del(ctx, site.CacheKey, site.BundleCacheKey("ar"), site.BundleCacheKey("ja")).Err(); err != nil {
			t.Errorf("clean language redis keys: %v", err)
		}
	}
	cleanPacks()
	t.Cleanup(func() {
		it.cleanSiteState(t)
		cleanPacks()
	})

	admin := it.member(t, "system_admin")
	teacher := it.member(t, "teacher")
	student := it.member(t, "student")
	cat := it.category(t, admin.token, nil, 0)

	// 1. RBAC: anonymous, student, and teacher cannot manage language packs.
	it.expect(t, http.StatusUnauthorized, call{method: http.MethodGet, path: "/api/v1/admin/languages"})
	for _, nonAdmin := range []member{teacher, student} {
		it.expect(t, http.StatusForbidden, call{
			method: http.MethodGet, path: "/api/v1/admin/languages", token: nonAdmin.token,
		})
		it.expect(t, http.StatusForbidden, call{
			method: http.MethodPut, path: "/api/v1/admin/languages/ar", token: nonAdmin.token,
			body: map[string]any{
				"name": "Arabic", "native_name": "العربية", "bcp47": "ar-SA",
				"messages": map[string]string{"nav.home": "الرئيسية"},
			},
		})
	}

	// 2. Capture initial GET /api/v1/site ETag before adding Arabic.
	bootBefore := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: sitePath})
	etagBefore := bootBefore.header.Get("ETag")

	// 3. Admin imports Arabic pack (omitting dir -> auto-detects rtl).
	arCreated := decode[generated.LanguagePackSummary](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPut,
		path:   "/api/v1/admin/languages/ar",
		token:  admin.token,
		body: map[string]any{
			"name":        "Arabic",
			"native_name": "العربية",
			"bcp47":       "ar-SA",
			"messages": map[string]string{
				"nav.home":      "الرئيسية",
				"nav.dashboard": "لوحة التحكم",
			},
		},
	}))
	if arCreated.Code != "ar" || arCreated.Dir != generated.Rtl || arCreated.KeyCount != 2 || arCreated.Version != 1 || !arCreated.IsEnabled {
		t.Fatalf("ar created = %+v", arCreated)
	}

	// 4. GET /api/v1/site now lists id, en, ar with updated ETag.
	bootAfter := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: sitePath})
	if bootAfter.header.Get("ETag") == etagBefore {
		t.Errorf("site ETag did not change after adding language pack")
	}
	siteSettings := decode[generated.SiteSettings](t, bootAfter)
	if siteSettings.SupportedLocales == nil || len(*siteSettings.SupportedLocales) < 3 {
		t.Fatalf("supported_locales = %+v, want ar included", siteSettings.SupportedLocales)
	}
	foundAR := false
	for _, loc := range *siteSettings.SupportedLocales {
		if loc.Code == "ar" && loc.Dir == generated.Rtl && loc.Bcp47 == "ar-SA" && !loc.IsBuiltin && loc.Version == 1 {
			foundAR = true
		}
	}
	if !foundAR {
		t.Fatalf("ar metadata missing or wrong in GET /api/v1/site: %+v", *siteSettings.SupportedLocales)
	}

	// 5. Public GET /api/v1/languages/ar/bundle returns bundle, caches in Redis, and supports ETag 304.
	bundleRes := it.expect(t, http.StatusOK, call{method: http.MethodGet, path: "/api/v1/languages/ar/bundle"})
	bundleETag := bundleRes.header.Get("ETag")
	if bundleETag == "" {
		t.Fatalf("bundle response missing ETag")
	}
	bundle := decode[generated.LanguageBundle](t, bundleRes)
	if bundle.Code != "ar" || bundle.Dir != generated.Rtl || bundle.Version != 1 || bundle.Messages["nav.home"] != "الرئيسية" {
		t.Fatalf("bundle = %+v", bundle)
	}
	if exists, err := it.redis.Exists(t.Context(), site.BundleCacheKey("ar")).Result(); err != nil || exists != 1 {
		t.Errorf("redis bundle cache exists = %d, err = %v", exists, err)
	}
	notMod := it.getWithHeaders(t, "/api/v1/languages/ar/bundle", map[string]string{"If-None-Match": bundleETag})
	if notMod.status != http.StatusNotModified || len(notMod.body) != 0 {
		t.Fatalf("conditional bundle GET = %d %q, want 304", notMod.status, notMod.body)
	}

	// 6. Delta merge via PUT mode=merge preserves existing keys, adds new key, invalidates Redis cache & changes ETag.
	arMerged := decode[generated.LanguagePackSummary](t, it.expect(t, http.StatusOK, call{
		method: http.MethodPut,
		path:   "/api/v1/admin/languages/ar",
		token:  admin.token,
		body: map[string]any{
			"name":        "Arabic",
			"native_name": "العربية",
			"bcp47":       "ar-SA",
			"mode":        "merge",
			"messages": map[string]string{
				"common.save": "حفظ",
			},
		},
	}))
	if arMerged.Version != 2 || arMerged.KeyCount != 3 {
		t.Fatalf("merged summary = %+v, want v2 keys=3", arMerged)
	}
	bundleV2Res := it.getWithHeaders(t, "/api/v1/languages/ar/bundle", map[string]string{"If-None-Match": bundleETag})
	if bundleV2Res.status != http.StatusOK || bundleV2Res.header.Get("ETag") == bundleETag {
		t.Fatalf("stale ETag after merge = %d etag=%q", bundleV2Res.status, bundleV2Res.header.Get("ETag"))
	}
	bundleV2 := decode[generated.LanguageBundle](t, bundleV2Res)
	if bundleV2.Version != 2 || bundleV2.Messages["nav.home"] != "الرئيسية" || bundleV2.Messages["common.save"] != "حفظ" {
		t.Fatalf("merged bundle = %+v", bundleV2)
	}

	// 7. Cross-module dynamic locale validation: site default_locale, user preferred_language, course force_language.
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: sitePath, token: admin.token,
		body: generated.UpdateSiteSettingsRequest{DefaultLocale: "ar"},
	})
	// Cannot disable or delete the active site default language (409 Conflict).
	disable := false
	it.expect(t, http.StatusConflict, call{
		method: http.MethodPatch, path: "/api/v1/admin/languages/ar", token: admin.token,
		body: generated.PatchLanguagePackRequest{IsEnabled: &disable},
	})
	it.expect(t, http.StatusConflict, call{
		method: http.MethodDelete, path: "/api/v1/admin/languages/ar", token: admin.token,
	})
	// Built-in language delete rejected with 409 Conflict.
	it.expect(t, http.StatusConflict, call{
		method: http.MethodDelete, path: "/api/v1/admin/languages/id", token: admin.token,
	})

	// User sets preferred_language = "ar" via /api/v1/account/profile -> reflected in /api/v1/auth/me.
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: "/api/v1/account/profile", token: student.token,
		body: map[string]any{"preferred_language": "ar"},
	})
	me := decode[generated.MeResponse](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: "/api/v1/auth/me", token: student.token,
	}))
	if me.PreferredLanguage == nil || *me.PreferredLanguage != "ar" {
		t.Fatalf("GET /auth/me preferred_language = %v, want ar", me.PreferredLanguage)
	}
	// Unknown/inactive language rejected on profile and course.
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPatch, path: "/api/v1/account/profile", token: student.token,
		body: map[string]any{"preferred_language": "zz"},
	})

	// Course accepts force_language = "ar" and rejects inactive "zz".
	langAR := "ar"
	courseReq := newCourseRequest(cat.Id)
	courseReq.ForceLanguage = &langAR
	createdCourse := decode[generated.Course](t, it.expect(t, http.StatusCreated, call{
		method: http.MethodPost, path: "/api/v1/courses", token: admin.token, body: courseReq,
	}))
	if createdCourse.ForceLanguage != "ar" {
		t.Fatalf("course force_language = %q, want ar", createdCourse.ForceLanguage)
	}
	badLang := "zz"
	badCourseReq := newCourseRequest(cat.Id)
	badCourseReq.ForceLanguage = &badLang
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPost, path: "/api/v1/courses", token: admin.token, body: badCourseReq,
	})

	// 8. Switch default back to id, disable ar -> public bundle 404, admin bundle 200 private,
	//    existing user with preferred_language=ar can still update city without error, new selection rejected.
	it.expect(t, http.StatusOK, call{
		method: http.MethodPut, path: sitePath, token: admin.token,
		body: generated.UpdateSiteSettingsRequest{DefaultLocale: "id"},
	})
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: "/api/v1/admin/languages/ar", token: admin.token,
		body: generated.PatchLanguagePackRequest{IsEnabled: &disable},
	})
	it.expect(t, http.StatusNotFound, call{method: http.MethodGet, path: "/api/v1/languages/ar/bundle"})
	adminDisabledBundle := it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: "/api/v1/languages/ar/bundle", token: admin.token,
	})
	if cc := adminDisabledBundle.header.Get("Cache-Control"); cc != "private, no-store" {
		t.Errorf("disabled admin bundle Cache-Control = %q, want private, no-store", cc)
	}
	// Existing student can still update other profile fields while their old ar pack is disabled.
	it.expect(t, http.StatusOK, call{
		method: http.MethodPatch, path: "/api/v1/account/profile", token: student.token,
		body: map[string]any{"city": "Bandung"},
	})
	// Setting disabled "ar" on another user is refused.
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPatch, path: "/api/v1/account/profile", token: teacher.token,
		body: map[string]any{"preferred_language": "ar"},
	})

	// 9. Validation rejections over HTTP: non-string message value, invalid code, oversize > 2 MiB.
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPut, path: "/api/v1/admin/languages/ja", token: admin.token,
		body: map[string]any{
			"name": "Japanese", "native_name": "日本語", "bcp47": "ja-JP",
			"messages": map[string]any{"nav.home": 123},
		},
	})
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPut, path: "/api/v1/admin/languages/BAD_CODE", token: admin.token,
		body: map[string]any{
			"name": "Bad", "native_name": "Bad", "bcp47": "bad",
			"messages": map[string]string{"nav.home": "x"},
		},
	})
	oversizeMsgs := make(map[string]string, 350)
	chunk := strings.Repeat("x", 7000)
	for i := range 350 {
		oversizeMsgs[fmt.Sprintf("k.%03d", i)] = chunk
	}
	it.expect(t, http.StatusBadRequest, call{
		method: http.MethodPut, path: "/api/v1/admin/languages/ja", token: admin.token,
		body: map[string]any{
			"name": "Japanese", "native_name": "日本語", "bcp47": "ja-JP",
			"messages": oversizeMsgs,
		},
	})

	// 10. Admin list shows id, en, and ar; then DELETE ar removes it cleanly.
	listed := decode[generated.LanguagePackList](t, it.expect(t, http.StatusOK, call{
		method: http.MethodGet, path: "/api/v1/admin/languages", token: admin.token,
	}))
	if len(listed.Items) < 3 {
		t.Fatalf("admin languages list = %+v, want id, en, ar", listed.Items)
	}
	it.expect(t, http.StatusNoContent, call{
		method: http.MethodDelete, path: "/api/v1/admin/languages/ar", token: admin.token,
	})
	it.expect(t, http.StatusNotFound, call{
		method: http.MethodGet, path: "/api/v1/languages/ar/bundle", token: admin.token,
	})
}
