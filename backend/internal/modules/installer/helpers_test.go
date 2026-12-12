package installer

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated/installapi"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/config"
	"github.com/librian1601/elgo-lms/backend/internal/platform/redis"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

var pngMagic = []byte("\x89PNG\r\n\x1a\n")

// fakeModules validates like the real modules in outline and refuses to touch
// a database: the unit tests never get that far.
type fakeModules struct{}

func (fakeModules) SupportedLocales() []string { return []string{"id", "en"} }

func (fakeModules) CheckAdmin(admin AdminSeed) error {
	if admin.Email == "" {
		return apperr.Invalid("email", "must be a valid email address")
	}
	return nil
}

func (fakeModules) CheckInstitution(name, presetID string) error {
	fields := map[string]string{}
	if name == "" {
		fields["name"] = "is required"
	}
	if !slices.Contains([]string{"paper-ink", "oxford-navy", "botanical-sage", "terracotta-library"}, presetID) {
		fields["preset_id"] = "is not a known theme preset"
	}
	if len(fields) > 0 {
		return &apperr.ValidationError{Fields: fields}
	}
	return nil
}

func (fakeModules) ValidateLogo(raw []byte) error {
	if !bytes.HasPrefix(raw, pngMagic) {
		return apperr.Invalid("file", "must be a PNG, JPEG, or WebP image")
	}
	return nil
}

var errNoDatabase = errors.New("fakeModules: no database in unit tests")

func (fakeModules) SaveLogo(context.Context, storage.Store, []byte) (string, error) {
	return "", errNoDatabase
}

func (fakeModules) DeleteLogo(context.Context, storage.Store, string) error { return errNoDatabase }

func (fakeModules) SystemAdminExists(context.Context, *pgxpool.Pool) (bool, error) {
	return false, errNoDatabase
}

func (fakeModules) Seed(context.Context, pgx.Tx, Seed) (Admin, error) { return Admin{}, errNoDatabase }

func (fakeModules) ForgetCached(context.Context, *redis.Client) error { return errNoDatabase }

// refuseActivation fails the test if an installation gets as far as starting
// Live Mode.
type refuseActivation struct{ t *testing.T }

func (r refuseActivation) Prepare(context.Context, config.Config) (Activation, error) {
	r.t.Error("Prepare was called")
	return nil, errNoDatabase
}

func testEnvironment(t *testing.T, values map[string]string) config.Environment {
	t.Helper()
	env, err := config.ReadEnvironment(config.Source{
		ConfigPath: filepath.Join(t.TempDir(), "elgo.yaml"),
		LookupEnv: func(key string) (string, bool) {
			v, ok := values[key]
			return v, ok
		},
	})
	if err != nil {
		t.Fatalf("ReadEnvironment: %v", err)
	}
	return env
}

func newTestService(t *testing.T, env map[string]string) *Service {
	t.Helper()
	return NewService(Dependencies{
		Env:       testEnvironment(t, env),
		Server:    config.Server{AppEnv: config.EnvTest, AppPort: 8080, FrontendOrigin: "http://localhost:5173"},
		Modules:   fakeModules{},
		Activator: refuseActivation{t: t},
		Logger:    slog.New(slog.DiscardHandler),
	})
}

func ptr[T any](v T) *T { return &v }

// validPayload installs against servers that refuse connections at once.
func validPayload(t *testing.T) installapi.InstallCompletePayload {
	t.Helper()
	return installapi.InstallCompletePayload{
		Locale: installapi.En,
		Database: installapi.InstallDatabaseSettings{
			Host: ptr("127.0.0.1"), Port: ptr(1), Database: ptr("elgo"), User: ptr("installer"),
			Password: ptr("p@ss/word?#"), SslMode: ptr(installapi.Disable),
		},
		Redis:       installapi.InstallRedisSettings{Addr: ptr("127.0.0.1:1"), Db: ptr(3)},
		Storage:     installapi.InstallStorageSettings{Driver: installapi.Local, LocalDir: ptr(filepath.Join(t.TempDir(), "uploads"))},
		Institution: installapi.InstallInstitution{Name: "Universitas Contoh", PresetId: installapi.OxfordNavy, AppUrl: ptr("https://LMS.example.edu/portal")},
		Admin:       installapi.InstallAdmin{FullName: "Dewi Admin", Email: "dewi@example.edu", Password: ptr("kampus-aman-2026")},
	}
}
