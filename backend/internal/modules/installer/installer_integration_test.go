package installer_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"io"
	"io/fs"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"

	"github.com/librian1601/elgo-lms/backend/internal/app"
	"github.com/librian1601/elgo-lms/backend/internal/platform/config"
	"github.com/librian1601/elgo-lms/backend/internal/platform/redis"
	"github.com/librian1601/elgo-lms/backend/internal/webui"
)

const (
	// installDatabase is created empty for the test and dropped afterwards.
	// Its _test suffix marks it as disposable.
	installDatabase = "elgo_lms_install_test"
	// defaultInstallerTestRedisDB isolates installer's FlushDB and singleton
	// theme/site cache writes from the shared TEST_REDIS_DB (14) used by
	// internal/api and platform tests running concurrently under `go test ./...`.
	defaultInstallerTestRedisDB = 13
	testSetupToken              = "ELGO-TEST-0000-0001"
	testCleanupTimeout          = 30 * time.Second

	// testIndex stands in for the index.html of the embedded interface.
	testIndex = `<!doctype html><div id="root"></div>`

	adminEmail    = "founder@example.test"
	adminPassword = "correct-horse-42"
	institution   = "Perpustakaan Nusantara"
)

// TestInstallerIntegration installs elgo-lms on an empty database through
// the web installer and checks that the application takes over without a
// restart.
func TestInstallerIntegration(t *testing.T) {
	baseURL := testSetting(t, "TEST_DATABASE_URL")
	if baseURL == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	database := createInstallDatabase(t, baseURL)
	cache := cleanRedis(t)

	dir := t.TempDir()
	configPath := filepath.Join(dir, "elgo.yaml")
	uploads := filepath.Join(dir, "uploads")
	// Only these variables: the real environment of make test holds
	// DATABASE_URL, REDIS_* and JWT_SECRET, which would start Live Mode.
	vars := map[string]string{
		"APP_ENV":            config.EnvTest,
		"FRONTEND_ORIGIN":    "http://localhost:5173",
		config.SetupTokenEnv: testSetupToken,
	}
	env, err := config.ReadEnvironment(config.Source{
		ConfigPath: configPath,
		LookupEnv: func(key string) (string, bool) {
			value, ok := vars[key]
			return value, ok
		},
	})
	if err != nil {
		t.Fatalf("read environment: %v", err)
	}
	if env.Mode() != config.ModeSetup {
		t.Fatalf("mode = %v, want Setup Mode", env.Mode())
	}
	srv, err := env.Server()
	if err != nil {
		t.Fatalf("server settings: %v", err)
	}
	logger := slog.New(slog.NewTextHandler(t.Output(), &slog.HandlerOptions{Level: slog.LevelError}))
	// The web interface of the single binary, served in both modes.
	ui, err := webui.New(fstest.MapFS{"index.html": {Data: []byte(testIndex)}}, logger)
	if err != nil {
		t.Fatalf("web interface: %v", err)
	}
	application, err := app.Boot(t.Context(), app.Options{
		Env: env, Server: srv, Logger: logger, Banner: io.Discard, UI: ui,
	})
	if err != nil {
		t.Fatalf("boot: %v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), testCleanupTimeout)
		defer cancel()
		if closeErr := application.Close(ctx); closeErr != nil {
			t.Errorf("close application: %v", closeErr)
		}
	})
	server := httptest.NewServer(application.Handler())
	t.Cleanup(server.Close)
	c := client{t: t, base: server.URL}

	// 1. Setup Mode: only the installer answers, next to the interface.
	if page := c.do(http.MethodGet, "/install", nil, "", nil).expect(http.StatusOK); string(page.body) != testIndex {
		t.Errorf("Setup Mode /install = %q, want index.html", page.body)
	}
	notInstalled := c.do(http.MethodGet, "/api/v1/site", nil, "", nil)
	notInstalled.expect(http.StatusServiceUnavailable)
	if code := notInstalled.problemCode(); code != "setup_required" {
		t.Errorf("GET /site code = %q, want setup_required", code)
	}
	var health struct {
		Status string `json:"status"`
	}
	c.do(http.MethodGet, "/api/v1/health", nil, "", nil).expect(http.StatusOK).decode(&health)
	if health.Status != "setup_required" {
		t.Errorf("health status = %q, want setup_required", health.Status)
	}
	var status struct {
		Installed        bool     `json:"installed"`
		SupportedLocales []string `json:"supported_locales"`
		EnvHints         struct {
			HasDatabaseURL bool `json:"has_database_url"`
			HasRedisURL    bool `json:"has_redis_url"`
		} `json:"env_hints"`
	}
	c.do(http.MethodGet, "/api/v1/install/status", nil, "", nil).expect(http.StatusOK).decode(&status)
	if status.Installed || !slices.Contains(status.SupportedLocales, "en") ||
		status.EnvHints.HasDatabaseURL || status.EnvHints.HasRedisURL {
		t.Errorf("install status = %+v, want not installed, en supported, no env hints", status)
	}

	// 2. The setup token.
	wrong := c.do(http.MethodPost, "/api/v1/install/verify-token", nil, "", tokenHeader("ELGO-WRNG-WRNG-WRNG"))
	wrong.expect(http.StatusUnauthorized)
	if code := wrong.problemCode(); code != "invalid_setup_token" {
		t.Errorf("wrong token code = %q, want invalid_setup_token", code)
	}
	var verified struct {
		Valid bool `json:"valid"`
	}
	c.do(http.MethodPost, "/api/v1/install/verify-token", nil, "", tokenHeader(testSetupToken)).
		expect(http.StatusOK).decode(&verified)
	if !verified.Valid {
		t.Error("the right token is not valid")
	}

	// 2b. Host profile requires X-Setup-Token and sets Cache-Control: no-store.
	unauthHost := c.do(http.MethodGet, "/api/v1/install/host-profile", nil, "", nil)
	unauthHost.expect(http.StatusUnauthorized)
	if code := unauthHost.problemCode(); code != "invalid_setup_token" {
		t.Errorf("unauth host-profile code = %q, want invalid_setup_token", code)
	}
	var hostProfile struct {
		CPUCores      int    `json:"cpu_cores"`
		MemoryBytes   int64  `json:"memory_bytes"`
		DiskFreeBytes int64  `json:"disk_free_bytes"`
		Runtime       string `json:"runtime"`
		OS            string `json:"os"`
		Arch          string `json:"arch"`
	}
	hostReply := c.do(http.MethodGet, "/api/v1/install/host-profile", nil, "", tokenHeader(testSetupToken)).
		expect(http.StatusOK)
	if cc := hostReply.header.Get("Cache-Control"); cc != "no-store" {
		t.Errorf("host-profile Cache-Control = %q, want no-store", cc)
	}
	hostReply.decode(&hostProfile)
	if hostProfile.CPUCores < 1 || hostProfile.MemoryBytes < 0 || hostProfile.DiskFreeBytes < 0 ||
		!slices.Contains([]string{"kubernetes", "container", "bare_metal"}, hostProfile.Runtime) ||
		hostProfile.OS == "" || hostProfile.Arch == "" {
		t.Errorf("host-profile = %+v, want valid host snapshot", hostProfile)
	}

	// 3. The connections.
	connections := map[string]any{
		"database": database,
		"redis":    cache,
		"storage":  map[string]any{"driver": "local", "local_dir": uploads},
	}
	var report struct {
		Ready    bool `json:"ready"`
		Database struct {
			Status           string  `json:"status"`
			Code             string  `json:"code"`
			ServerVersion    *string `json:"server_version"`
			AlreadyInstalled bool    `json:"already_installed"`
		} `json:"database"`
		Redis   check `json:"redis"`
		Storage check `json:"storage"`
	}
	c.do(http.MethodPost, "/api/v1/install/test-connections", jsonBody(t, connections), "application/json",
		tokenHeader(testSetupToken)).expect(http.StatusOK).decode(&report)
	if !report.Ready || report.Database.Status != "ok" || report.Redis.Status != "ok" || report.Storage.Status != "ok" {
		t.Fatalf("connection report = %+v, want everything ok", report)
	}
	if report.Database.ServerVersion == nil || report.Database.AlreadyInstalled {
		t.Errorf("database check = %+v, want a server version on a fresh database", report.Database)
	}

	// 4. The installation.
	logo := testPNG(t)
	payload := map[string]any{
		"locale":   "en",
		"database": database,
		"redis":    cache,
		"storage":  map[string]any{"driver": "local", "local_dir": uploads},
		"institution": map[string]any{
			"name": institution, "preset_id": "oxford-navy",
		},
		"admin": map[string]any{
			"full_name": "Founding Administrator", "email": adminEmail, "password": adminPassword,
		},
	}
	form, contentType := completeForm(t, payload, logo)
	var completed struct {
		Installed bool `json:"installed"`
		Admin     struct {
			ID       string `json:"id"`
			Email    string `json:"email"`
			Username string `json:"username"`
		} `json:"admin"`
	}
	c.do(http.MethodPost, "/api/v1/install/complete", form, contentType, tokenHeader(testSetupToken)).
		expect(http.StatusOK).decode(&completed)
	if !completed.Installed || completed.Admin.Email != adminEmail || completed.Admin.ID == "" {
		t.Fatalf("complete = %+v, want the new administrator", completed)
	}
	info, err := os.Stat(configPath)
	if err != nil {
		t.Fatalf("elgo.yaml: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("elgo.yaml mode = %o, want 600", perm)
	}
	written, err := os.ReadFile(configPath) // #nosec G304 -- a file of the test's temp dir
	if err != nil {
		t.Fatalf("read elgo.yaml: %v", err)
	}
	if bytes.Contains(written, []byte(adminPassword)) {
		t.Error("elgo.yaml holds the administrator password")
	}
	reread, err := config.ReadEnvironment(config.Source{ConfigPath: configPath, LookupEnv: func(string) (string, bool) { return "", false }})
	if err != nil {
		t.Fatalf("read the written elgo.yaml: %v", err)
	}
	if reread.Mode() != config.ModeLive {
		t.Error("the written elgo.yaml does not start Live Mode")
	}
	if _, err = reread.Config(); err != nil {
		t.Errorf("the written elgo.yaml is not a valid configuration: %v", err)
	}
	if application.Mode() != config.ModeLive {
		t.Errorf("application mode = %v, want Live Mode", application.Mode())
	}

	// 5. Live Mode, without a restart. The installer routes are gone: a JSON
	// 404 of the API, never the index.html of the interface.
	gone := c.do(http.MethodGet, "/api/v1/install/status", nil, "", nil).expect(http.StatusNotFound)
	if code := gone.problemCode(); code != "not_found" {
		t.Errorf("Live Mode /install/status code = %q, want not_found", code)
	}
	for _, page := range []string{"/install", "/login"} {
		if served := c.do(http.MethodGet, page, nil, "", nil).expect(http.StatusOK); string(served.body) != testIndex {
			t.Errorf("Live Mode %s = %q, want index.html", page, served.body)
		}
	}
	c.do(http.MethodPost, "/api/v1/install/complete", form, contentType, tokenHeader(testSetupToken)).
		expect(http.StatusNotFound)
	c.do(http.MethodGet, "/api/v1/install/host-profile", nil, "", tokenHeader(testSetupToken)).
		expect(http.StatusNotFound)

	var site struct {
		DefaultLocale string `json:"default_locale"`
	}
	c.do(http.MethodGet, "/api/v1/site", nil, "", nil).expect(http.StatusOK).decode(&site)
	if site.DefaultLocale != "en" {
		t.Errorf("default_locale = %q, want en", site.DefaultLocale)
	}

	var theme struct {
		InstitutionName string  `json:"institution_name"`
		LogoURL         *string `json:"logo_url"`
		IsDefault       bool    `json:"is_default"`
	}
	c.do(http.MethodGet, "/api/v1/theme", nil, "", nil).expect(http.StatusOK).decode(&theme)
	if theme.InstitutionName != institution || theme.IsDefault || theme.LogoURL == nil {
		t.Fatalf("theme = %+v, want %q with a logo", theme, institution)
	}
	served := c.do(http.MethodGet, *theme.LogoURL, nil, "", nil).expect(http.StatusOK)
	if !bytes.Equal(served.body, logo) {
		t.Error("the served logo differs from the uploaded one")
	}

	var session struct {
		AccessToken string `json:"access_token"`
		User        struct {
			Email string `json:"email"`
		} `json:"user"`
	}
	login := map[string]string{"login": adminEmail, "password": adminPassword}
	c.do(http.MethodPost, "/api/v1/auth/login", jsonBody(t, login), "application/json", nil).
		expect(http.StatusOK).decode(&session)
	if session.AccessToken == "" || session.User.Email != adminEmail {
		t.Errorf("login = %+v, want a session of the administrator", session)
	}
	c.do(http.MethodGet, "/api/v1/health", nil, "", nil).expect(http.StatusOK).decode(&health)
	if health.Status != "ok" {
		t.Errorf("Live Mode health = %q, want ok", health.Status)
	}
}

type check struct {
	Status  string `json:"status"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// createInstallDatabase creates installDatabase on the server of
// TEST_DATABASE_URL, drops it when the test ends and returns the installer
// settings that reach it.
func createInstallDatabase(t *testing.T, baseURL string) map[string]any {
	t.Helper()
	parsed, err := url.Parse(baseURL)
	if err != nil {
		t.Fatal("TEST_DATABASE_URL is not a URL")
	}
	ident := pgx.Identifier{installDatabase}.Sanitize()
	maintenance := func(statement string) {
		ctx, cancel := context.WithTimeout(context.Background(), testCleanupTimeout)
		defer cancel()
		conn, connErr := pgx.Connect(ctx, baseURL)
		if connErr != nil {
			t.Fatalf("TEST_DATABASE_URL is unreachable: %v", connErr)
		}
		defer func() {
			if closeErr := conn.Close(ctx); closeErr != nil {
				t.Errorf("close maintenance connection: %v", closeErr)
			}
		}()
		if _, execErr := conn.Exec(ctx, statement); execErr != nil {
			t.Fatalf("%s: %v", statement, execErr)
		}
	}
	// A leftover of an interrupted run.
	maintenance("DROP DATABASE IF EXISTS " + ident + " WITH (FORCE)")
	maintenance("CREATE DATABASE " + ident)
	t.Cleanup(func() { maintenance("DROP DATABASE IF EXISTS " + ident + " WITH (FORCE)") })

	settings := map[string]any{"host": parsed.Hostname(), "database": installDatabase}
	if port := parsed.Port(); port != "" {
		number, convErr := strconv.Atoi(port)
		if convErr != nil {
			t.Fatalf("TEST_DATABASE_URL port %q: %v", port, convErr)
		}
		settings["port"] = number
	}
	if parsed.User != nil {
		settings["user"] = parsed.User.Username()
		if password, ok := parsed.User.Password(); ok {
			settings["password"] = password
		}
	}
	if mode := parsed.Query().Get("sslmode"); mode != "" {
		settings["ssl_mode"] = mode
	}
	return settings
}

// cleanRedis empties the test Redis database before and after the test and
// returns the installer settings that reach it.
func cleanRedis(t *testing.T) map[string]any {
	t.Helper()
	addr := testSetting(t, "REDIS_ADDR")
	if addr == "" {
		addr = "127.0.0.1:6379"
	}
	password := testSetting(t, "REDIS_PASSWORD")
	db := testRedisDB(t)
	client := redis.New(redis.Options{Addr: addr, Password: password, DB: db})
	flush := func() {
		ctx, cancel := context.WithTimeout(context.Background(), testCleanupTimeout)
		defer cancel()
		if err := client.FlushDB(ctx).Err(); err != nil {
			t.Errorf("flush redis database %d: %v", db, err)
		}
	}
	flush()
	t.Cleanup(func() {
		flush()
		if err := client.Close(); err != nil {
			t.Errorf("close redis: %v", err)
		}
	})
	settings := map[string]any{"addr": addr, "db": db}
	if password != "" {
		settings["password"] = password
	}
	return settings
}

// testSetting reads key from the environment or the nearest .env file. Tests
// run in the package directory, so the repository root is four levels up.
func testSetting(t *testing.T, key string) string {
	t.Helper()
	if value, ok := os.LookupEnv(key); ok {
		return value
	}
	for _, path := range []string{".env", "../.env", "../../.env", "../../../.env", "../../../../.env"} {
		values, err := godotenv.Read(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		return values[key]
	}
	return ""
}

// testRedisDB is INSTALLER_TEST_REDIS_DB (default 13), isolated from both the
// development Redis database (REDIS_DB) and the shared integration test Redis
// database (TEST_REDIS_DB, default 14) because installer integration flushes
// its entire Redis DB and writes singleton theme/site cache keys.
func testRedisDB(t *testing.T) int {
	t.Helper()
	parse := func(key string, fallback int) int {
		raw := strings.TrimSpace(testSetting(t, key))
		if raw == "" {
			return fallback
		}
		value, err := strconv.Atoi(raw)
		if err != nil || value < 0 {
			t.Fatalf("%s=%q: must be a Redis database number", key, raw)
		}
		return value
	}
	testDB := parse("INSTALLER_TEST_REDIS_DB", defaultInstallerTestRedisDB)
	if devDB := parse("REDIS_DB", 0); testDB == devDB {
		t.Fatalf("INSTALLER_TEST_REDIS_DB=%d is the Redis database of development (REDIS_DB); choose another one", testDB)
	}
	if sharedDB := parse("TEST_REDIS_DB", 14); testDB == sharedDB {
		t.Fatalf("INSTALLER_TEST_REDIS_DB=%d collides with TEST_REDIS_DB; choose another one", testDB)
	}
	return testDB
}

func tokenHeader(token string) http.Header {
	return http.Header{"X-Setup-Token": []string{token}}
}

func jsonBody(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("encode body: %v", err)
	}
	return raw
}

// completeForm is the multipart body of /install/complete.
func completeForm(t *testing.T, payload map[string]any, logo []byte) (body []byte, contentType string) {
	t.Helper()
	var buf bytes.Buffer
	form := multipart.NewWriter(&buf)
	part, err := form.CreatePart(map[string][]string{
		"Content-Disposition": {`form-data; name="payload"`},
		"Content-Type":        {"application/json"},
	})
	if err != nil {
		t.Fatalf("payload part: %v", err)
	}
	if _, err = part.Write(jsonBody(t, payload)); err != nil {
		t.Fatalf("write payload: %v", err)
	}
	file, err := form.CreateFormFile("logo", "crest.png")
	if err != nil {
		t.Fatalf("logo part: %v", err)
	}
	if _, err = file.Write(logo); err != nil {
		t.Fatalf("write logo: %v", err)
	}
	if err = form.Close(); err != nil {
		t.Fatalf("close form: %v", err)
	}
	return buf.Bytes(), form.FormDataContentType()
}

func testPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 32, 32))
	for x := range 32 {
		for y := range 32 {
			img.Set(x, y, color.RGBA{R: 30, G: 58, B: uint8(95 + x), A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

type client struct {
	t    *testing.T
	base string
}

type reply struct {
	t      *testing.T
	label  string
	status int
	header http.Header
	body   []byte
}

func (c client) do(method, path string, body []byte, contentType string, header http.Header) reply {
	c.t.Helper()
	ctx, cancel := context.WithTimeout(c.t.Context(), time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, bytes.NewReader(body))
	if err != nil {
		c.t.Fatalf("%s %s: %v", method, path, err)
	}
	for key, values := range header {
		req.Header[key] = values
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatalf("%s %s: %v", method, path, err)
	}
	defer func() {
		if closeErr := res.Body.Close(); closeErr != nil {
			c.t.Errorf("close body: %v", closeErr)
		}
	}()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		c.t.Fatalf("%s %s: read body: %v", method, path, err)
	}
	return reply{t: c.t, label: method + " " + path, status: res.StatusCode, header: res.Header.Clone(), body: raw}
}

func (r reply) expect(status int) reply {
	r.t.Helper()
	if r.status != status {
		r.t.Fatalf("%s = %d (%s), want %d", r.label, r.status, r.body, status)
	}
	return r
}

func (r reply) decode(target any) {
	r.t.Helper()
	if err := json.Unmarshal(r.body, target); err != nil {
		r.t.Fatalf("%s: decode %s: %v", r.label, r.body, err)
	}
}

func (r reply) problemCode() string {
	r.t.Helper()
	var problem struct {
		Code string `json:"code"`
	}
	r.decode(&problem)
	return problem.Code
}
