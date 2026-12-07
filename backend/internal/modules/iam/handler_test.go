package iam

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
)

func TestSessionCookie(t *testing.T) {
	t.Parallel()

	for _, secure := range []bool{false, true} {
		f := newFixture(t)
		handler := NewHandler(f.service, secure)

		response, err := handler.Login(t.Context(), generated.LoginRequestObject{
			Body: &generated.LoginRequest{Login: "ani", Password: userPassword},
		})
		if err != nil {
			t.Fatalf("Login: %v", err)
		}
		rec := httptest.NewRecorder()
		if err := response.VisitLoginResponse(rec); err != nil {
			t.Fatalf("write: %v", err)
		}

		cookie := singleCookie(t, rec)
		if cookie.Name != "elgo_refresh_token" || cookie.Value == "" || cookie.Path != "/api/v1/auth" ||
			!cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.Secure != secure ||
			cookie.MaxAge != 3600 {
			t.Errorf("cookie = %+v", cookie)
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if body["access_token"] == "" || body["expires_in"] != float64(900) || body["refresh_token"] != nil {
			t.Errorf("body = %v", body)
		}
		user, ok := body["user"].(map[string]any)
		if !ok || user["password_hash"] != nil {
			t.Errorf("user = %v", body["user"])
		}
	}
}

func TestRejectedRefreshClearsCookie(t *testing.T) {
	t.Parallel()

	handler := NewHandler(newFixture(t).service, false)
	forged := "forged"
	response, err := handler.RefreshSession(t.Context(), generated.RefreshSessionRequestObject{
		Params: generated.RefreshSessionParams{ElgoRefreshToken: &forged},
	})
	if err != nil {
		t.Fatalf("RefreshSession: %v", err)
	}
	rec := httptest.NewRecorder()
	if err := response.VisitRefreshSessionResponse(rec); err != nil {
		t.Fatalf("write: %v", err)
	}
	if rec.Code != http.StatusUnauthorized || rec.Header().Get("Content-Type") != "application/problem+json" {
		t.Errorf("status = %d, type = %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	if cookie := singleCookie(t, rec); cookie.Value != "" || cookie.MaxAge >= 0 || cookie.Path != "/api/v1/auth" {
		t.Errorf("cookie = %+v", cookie)
	}
}

func singleCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	response := rec.Result()
	defer func() {
		if err := response.Body.Close(); err != nil {
			t.Errorf("close: %v", err)
		}
	}()
	cookies := response.Cookies()
	if len(cookies) != 1 {
		t.Fatalf("cookies = %v", cookies)
	}
	return cookies[0]
}
