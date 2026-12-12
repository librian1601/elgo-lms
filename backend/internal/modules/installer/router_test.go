package installer

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated"
	"github.com/librian1601/elgo-lms/backend/internal/api/generated/installapi"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

const testToken = "ELGO-TEST-0000-0001"

func newTestRouter(t *testing.T, env map[string]string) http.Handler {
	t.Helper()
	token, err := NewToken(testToken)
	if err != nil {
		t.Fatalf("NewToken: %v", err)
	}
	return NewRouter(RouterOptions{
		Service: newTestService(t, env), Token: token, Limiter: NewFailureLimiter(MaxTokenFailures, FailureWindow),
		FrontendOrigin: "http://localhost:5173", Logger: slog.New(slog.DiscardHandler),
	})
}

func do(t *testing.T, h http.Handler, method, path, token string, body io.Reader, contentType string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, path, body)
	req.RemoteAddr = "203.0.113.7:50000"
	if token != "" {
		req.Header.Set(TokenHeader, token)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

type problem struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Details map[string]string `json:"details"`
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return v
}

func TestSetupModeRoutes(t *testing.T) {
	t.Parallel()

	h := newTestRouter(t, map[string]string{"REDIS_ADDR": "127.0.0.1:6379"})

	for _, path := range []string{"/api/v1/site", "/api/v1/auth/login", "/api/v1/courses/1/gradebook"} {
		rec := do(t, h, http.MethodGet, path, "", nil, "")
		if rec.Code != http.StatusServiceUnavailable || decode[problem](t, rec).Code != "setup_required" {
			t.Errorf("GET %s = %d %s", path, rec.Code, rec.Body)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
			t.Errorf("GET %s content type = %q", path, ct)
		}
	}

	rec := do(t, h, http.MethodGet, "/api/v1/health", "", nil, "")
	health := decode[generated.HealthResponse](t, rec)
	if rec.Code != http.StatusOK || health.Status != generated.SetupRequired || health.Database != generated.Unconfigured {
		t.Errorf("health = %d %+v", rec.Code, health)
	}

	rec = do(t, h, http.MethodGet, "/api/v1/install/status", "", nil, "")
	status := decode[installapi.InstallStatus](t, rec)
	if rec.Code != http.StatusOK || status.Installed || len(status.SupportedLocales) != 2 {
		t.Errorf("status = %d %+v", rec.Code, status)
	}
	if status.EnvHints.HasDatabaseUrl || !status.EnvHints.HasRedisUrl {
		t.Errorf("env hints = %+v", status.EnvHints)
	}
	if strings.Contains(rec.Body.String(), "6379") {
		t.Errorf("status leaks the environment: %s", rec.Body)
	}

	if rec = do(t, h, http.MethodGet, "/api/v1/install/nothing", "", nil, ""); rec.Code != http.StatusNotFound {
		t.Errorf("unknown installer route = %d", rec.Code)
	}
}

func TestSetupTokenRequired(t *testing.T) {
	t.Parallel()

	h := newTestRouter(t, nil)
	for _, token := range []string{"", "ELGO-WRONG-0000-0000"} {
		rec := do(t, h, http.MethodPost, "/api/v1/install/verify-token", token, nil, "")
		if rec.Code != http.StatusUnauthorized || decode[problem](t, rec).Code != "invalid_setup_token" {
			t.Errorf("token %q = %d %s", token, rec.Code, rec.Body)
		}
	}
	for _, path := range []string{"/api/v1/install/test-connections", "/api/v1/install/complete"} {
		if rec := do(t, h, http.MethodPost, path, "", strings.NewReader("{}"), "application/json"); rec.Code != http.StatusUnauthorized {
			t.Errorf("POST %s without a token = %d", path, rec.Code)
		}
	}

	rec := do(t, h, http.MethodPost, "/api/v1/install/verify-token", strings.ToLower(testToken), nil, "")
	if rec.Code != http.StatusOK || !decode[installapi.SetupTokenVerification](t, rec).Valid {
		t.Errorf("right token = %d %s", rec.Code, rec.Body)
	}
}

func TestSetupTokenRateLimit(t *testing.T) {
	t.Parallel()

	h := newTestRouter(t, nil)
	for range MaxTokenFailures {
		do(t, h, http.MethodPost, "/api/v1/install/verify-token", "ELGO-WRONG-0000-0000", nil, "")
	}
	// Even the right token waits for the window to end.
	rec := do(t, h, http.MethodPost, "/api/v1/install/verify-token", testToken, nil, "")
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Errorf("after %d failures = %d, Retry-After %q", MaxTokenFailures, rec.Code, rec.Header().Get("Retry-After"))
	}
	// The status stays public.
	if rec = do(t, h, http.MethodGet, "/api/v1/install/status", "", nil, ""); rec.Code != http.StatusOK {
		t.Errorf("status while locked out = %d", rec.Code)
	}
}

func TestTestConnectionsReport(t *testing.T) {
	t.Parallel()

	h := newTestRouter(t, nil)
	body, err := json.Marshal(installapi.InstallConnectionsRequest{
		Database: installapi.InstallDatabaseSettings{UseEnv: ptr(true)},
		Redis:    installapi.InstallRedisSettings{Addr: ptr("not-an-address")},
		Storage:  installapi.InstallStorageSettings{Driver: installapi.S3},
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	rec := do(t, h, http.MethodPost, "/api/v1/install/test-connections", testToken, bytes.NewReader(body), "application/json")
	report := decode[installapi.InstallConnectionsReport](t, rec)
	if rec.Code != http.StatusOK || report.Ready {
		t.Fatalf("report = %d %s", rec.Code, rec.Body)
	}
	if report.Database.Code != codeEnvMissing || report.Redis.Code != codeInvalidSettings || report.Storage.Code != codeUnsupportedDriver {
		t.Errorf("codes = %s / %s / %s", report.Database.Code, report.Redis.Code, report.Storage.Code)
	}

	dir := t.TempDir()
	body, err = json.Marshal(installapi.InstallConnectionsRequest{
		Database: installapi.InstallDatabaseSettings{Host: ptr("127.0.0.1"), Port: ptr(1), Database: ptr("x"), User: ptr("u"), Password: ptr("hunter2")},
		Redis:    installapi.InstallRedisSettings{Addr: ptr("127.0.0.1:1")},
		Storage:  installapi.InstallStorageSettings{Driver: installapi.Local, LocalDir: &dir},
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	rec = do(t, h, http.MethodPost, "/api/v1/install/test-connections", testToken, bytes.NewReader(body), "application/json")
	report = decode[installapi.InstallConnectionsReport](t, rec)
	if report.Database.Code != codeUnreachable || report.Redis.Code != codeUnreachable || report.Storage.Status != installapi.Ok {
		t.Errorf("report = %+v", report)
	}
	if strings.Contains(rec.Body.String(), "hunter2") {
		t.Errorf("the report leaks the password: %s", rec.Body)
	}
}

// completeForm builds the multipart body of POST /api/v1/install/complete.
func completeForm(t *testing.T, parts map[string][]byte) (io.Reader, string) {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	for _, name := range []string{"payload", "logo", "extra"} {
		content, ok := parts[name]
		if !ok {
			continue
		}
		var w io.Writer
		var err error
		if name == "logo" {
			w, err = form.CreateFormFile(name, "logo.png")
		} else {
			w, err = form.CreateFormField(name)
		}
		if err == nil {
			_, err = w.Write(content)
		}
		if err != nil {
			t.Fatalf("write part %s: %v", name, err)
		}
	}
	if err := form.Close(); err != nil {
		t.Fatalf("close form: %v", err)
	}
	return &body, form.FormDataContentType()
}

func TestCompleteRequestErrors(t *testing.T) {
	t.Parallel()

	payload, err := json.Marshal(validPayload(t))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	weak := validPayload(t)
	weak.Admin.Password = ptr("weak")
	weakPayload, err := json.Marshal(weak)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	badEmail := strings.Replace(string(payload), "dewi@example.edu", "not an email", 1)

	tests := []struct {
		name   string
		parts  map[string][]byte
		status int
		code   string
		field  string
	}{
		{name: "no payload", parts: map[string][]byte{"logo": pngMagic}, status: 400, code: "validation_failed", field: "payload"},
		{name: "not json", parts: map[string][]byte{"payload": []byte("{")}, status: 400, code: "validation_failed", field: "payload"},
		{name: "unknown field", parts: map[string][]byte{"payload": payload, "extra": []byte("x")}, status: 400, code: "validation_failed", field: "form"},
		{name: "bad email", parts: map[string][]byte{"payload": []byte(badEmail)}, status: 400, code: "validation_failed", field: "admin.email"},
		{name: "weak password", parts: map[string][]byte{"payload": weakPayload}, status: 400, code: "validation_failed", field: "admin.password"},
		{name: "svg logo", parts: map[string][]byte{"payload": payload, "logo": []byte("<svg/>")}, status: 400, code: "validation_failed", field: "logo"},
		{name: "large logo", parts: map[string][]byte{"payload": payload, "logo": bytes.Repeat([]byte{1}, maxLogoBytes+1)}, status: 400, code: "validation_failed", field: "logo"},
		// Nothing listens on port 1: both connections fail at once.
		{name: "unreachable", parts: map[string][]byte{"payload": payload}, status: 422, code: "connection_failed", field: "database"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			h := newTestRouter(t, nil)
			body, contentType := completeForm(t, tt.parts)
			rec := do(t, h, http.MethodPost, "/api/v1/install/complete", testToken, body, contentType)
			got := decode[problem](t, rec)
			if rec.Code != tt.status || got.Code != tt.code || got.Details[tt.field] == "" {
				t.Errorf("= %d %s", rec.Code, rec.Body)
			}
			if strings.Contains(rec.Body.String(), "p@ss") {
				t.Errorf("the response leaks the password: %s", rec.Body)
			}
		})
	}
}

func TestCompleteRunsOnce(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)
	s.installing.Lock()
	_, err := s.Complete(t.Context(), validPayload(t), nil)
	var conflict *apperr.ConflictError
	if !errors.As(err, &conflict) || conflict.Code != "install_in_progress" {
		t.Errorf("concurrent Complete = %v", err)
	}
	s.installing.Unlock()

	s.installed.Store(true)
	_, err = s.Complete(t.Context(), validPayload(t), nil)
	if !errors.As(err, &conflict) || conflict.Code != "already_installed" {
		t.Errorf("Complete after an installation = %v", err)
	}
}

func TestPrintBanner(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer
	if err := PrintBanner(&out, "http://localhost:5173/install", testToken, false); err != nil {
		t.Fatalf("PrintBanner: %v", err)
	}
	if !strings.Contains(out.String(), testToken) || !strings.Contains(out.String(), "/install") {
		t.Errorf("banner = %q", out.String())
	}
	out.Reset()
	if err := PrintBanner(&out, "http://localhost:5173/install", "my-own-setup-secret", true); err != nil {
		t.Fatalf("PrintBanner: %v", err)
	}
	if strings.Contains(out.String(), "my-own-setup-secret") {
		t.Error("the banner repeats ELGO_SETUP_TOKEN")
	}
}
