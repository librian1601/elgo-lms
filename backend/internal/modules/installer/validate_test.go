package installer

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/librian1601/elgo-lms/backend/internal/api/generated/installapi"
	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

func TestPlanValid(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)
	logo := append(slices.Clone(pngMagic), 0, 0, 0)
	plan, err := s.plan(validPayload(t), logo)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	// The password is escaped, so it cannot change the meaning of the URL.
	if want := "postgres://installer:p%40ss%2Fword%3F%23@127.0.0.1:1/elgo?sslmode=disable"; plan.database.url != want {
		t.Errorf("database url = %q, want %q", plan.database.url, want)
	}
	if plan.redis.Addr != "127.0.0.1:1" || plan.redis.DB != 3 || plan.redis.fromEnv {
		t.Errorf("redis = %+v", plan.redis)
	}
	if plan.appOrigin != "https://lms.example.edu" || plan.locale != "en" || plan.presetID != "oxford-navy" {
		t.Errorf("origin = %q, locale = %q, preset = %q", plan.appOrigin, plan.locale, plan.presetID)
	}
	if len(plan.logo) != len(logo) {
		t.Errorf("logo of %d bytes", len(plan.logo))
	}
}

func TestPlanDefaults(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)
	payload := validPayload(t)
	payload.Database.Port, payload.Database.SslMode, payload.Database.Password = nil, nil, nil
	payload.Storage.LocalDir = nil
	payload.Institution.AppUrl = nil
	plan, err := s.plan(payload, nil)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if want := "postgres://installer@127.0.0.1:5432/elgo?sslmode=prefer"; plan.database.url != want {
		t.Errorf("database url = %q, want %q", plan.database.url, want)
	}
	if plan.storage.localDir != defaultLocalDir || plan.appURL != "" || plan.logo != nil {
		t.Errorf("storage = %q, app url = %q", plan.storage.localDir, plan.appURL)
	}
}

func TestPlanReportsEveryProblem(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)
	payload := installapi.InstallCompletePayload{
		Locale: "fr",
		Database: installapi.InstallDatabaseSettings{
			Host: ptr("db.example.edu/evil"), Port: ptr(70000), SslMode: ptr(installapi.InstallSslMode("always")),
		},
		Redis:       installapi.InstallRedisSettings{Addr: ptr("cache-without-port"), Db: ptr(999)},
		Storage:     installapi.InstallStorageSettings{Driver: installapi.S3},
		Institution: installapi.InstallInstitution{PresetId: "neon", AppUrl: ptr("javascript:alert(1)")},
		Admin:       installapi.InstallAdmin{FullName: "A", Password: ptr("onlyletters")},
	}
	_, err := s.plan(payload, []byte("<svg/>"))
	var invalid *apperr.ValidationError
	if !errors.As(err, &invalid) {
		t.Fatalf("err = %v, want a validation error", err)
	}
	want := []string{
		"admin.email", "admin.password", "database.database", "database.host", "database.port", "database.ssl_mode",
		"database.user", "institution.app_url", "institution.name", "institution.preset_id", "locale", "logo",
		"redis.addr", "redis.db", "storage.s3",
	}
	if got := slices.Sorted(maps.Keys(invalid.Fields)); !slices.Equal(got, want) {
		t.Errorf("fields = %v\nwant     %v", got, want)
	}
}

func TestPlanEnvironment(t *testing.T) {
	t.Parallel()

	payload := validPayload(t)
	payload.Database = installapi.InstallDatabaseSettings{UseEnv: ptr(true)}
	payload.Redis = installapi.InstallRedisSettings{UseEnv: ptr(true)}

	s := newTestService(t, map[string]string{
		"DATABASE_URL": "postgres://env@127.0.0.1:5432/elgo_env", "REDIS_URL": "redis://:pw@127.0.0.1:6379/5",
	})
	plan, err := s.plan(payload, nil)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	if !plan.database.fromEnv || plan.database.url != "postgres://env@127.0.0.1:5432/elgo_env" {
		t.Errorf("database = %+v", plan.database)
	}
	if !plan.redis.fromEnv || plan.redis.Password != "pw" || plan.redis.DB != 5 {
		t.Errorf("redis = %+v", plan.redis)
	}
	// Taken from the environment, so not copied into elgo.yaml.
	file := s.configFile(plan, "jwt", "signing")
	if file.Database.URL != "" || file.Redis.Addr != "" || file.Redis.Password != "" {
		t.Errorf("elgo.yaml copies the environment: %+v", file)
	}

	_, err = newTestService(t, map[string]string{"REDIS_URL": "rediss://cache:6380"}).plan(payload, nil)
	var invalid *apperr.ValidationError
	if !errors.As(err, &invalid) || invalid.Fields["database.use_env"] == "" || invalid.Fields["redis.use_env"] == "" {
		t.Fatalf("err = %v, want both use_env fields", err)
	}
	if strings.Contains(invalid.Fields["redis.use_env"], "cache") {
		t.Errorf("the reason %q repeats the address", invalid.Fields["redis.use_env"])
	}
}

func TestConfigFile(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)
	plan, err := s.plan(validPayload(t), nil)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	file := s.configFile(plan, strings.Repeat("a", 64), strings.Repeat("b", 64))
	if file.App.FrontendOrigin != "https://lms.example.edu" || file.App.URL != "https://LMS.example.edu/portal" {
		t.Errorf("app = %+v", file.App)
	}
	if file.App.Env != "test" || file.App.Port != 8080 || file.Database.URL != plan.database.url {
		t.Errorf("app = %+v, database = %q", file.App, file.Database.URL)
	}
	if file.Redis.DB == nil || *file.Redis.DB != 3 || file.Storage.Driver != "local" || file.JWT.Secret == file.Storage.SigningSecret {
		t.Errorf("redis = %+v, storage = %+v", file.Redis, file.Storage)
	}
	// What the next start reads back is a complete configuration.
	cfg, err := s.env.WithFile(file).Config()
	if err != nil {
		t.Fatalf("Config: %v", err)
	}
	if cfg.DatabaseURL != plan.database.url || cfg.RedisDB != 3 || cfg.FrontendOrigin != "https://lms.example.edu" {
		t.Errorf("config = %+v", cfg)
	}
}

func TestCheckAdminPassword(t *testing.T) {
	t.Parallel()

	for password, ok := range map[string]bool{
		"kampus-aman":                true,
		"Universitas2026":            true,
		"rahasia!!!!":                true,
		"short-1":                    false,
		"onlyletterslong":            false,
		"1234567890123":              false,
		strings.Repeat("a1", 65):     false,
		"sangat aman sekali ✓":       true,
		"ÄÖÜäöüßéèêëÀÂÆÇ1":           true,
		strings.Repeat("é", 9) + "1": true,
	} {
		if got := checkAdminPassword(password) == ""; got != ok {
			t.Errorf("checkAdminPassword(%q) ok = %v, want %v", password, got, ok)
		}
	}
}

func TestResolveStorage(t *testing.T) {
	t.Parallel()

	if _, v := resolveStorage(installapi.InstallStorageSettings{Driver: installapi.S3}); v == nil || v.code != codeInvalidSettings || v.fields["s3"] == "" {
		t.Errorf("s3 without block = %+v", v)
	}
	if _, v := resolveStorage(installapi.InstallStorageSettings{
		Driver: installapi.S3,
		S3: &installapi.InstallS3Settings{
			Endpoint: ptr("ftp://minio:9000"),
			Region:   ptr("bad region"),
			Bucket:   "",
			Prefix:   ptr("../escape"),
		},
	}); v == nil || v.code != codeInvalidSettings ||
		v.fields["s3.endpoint"] == "" || v.fields["s3.region"] == "" || v.fields["s3.bucket"] == "" ||
		v.fields["s3.access_key_id"] == "" || v.fields["s3.secret_access_key"] == "" || v.fields["s3.prefix"] == "" {
		t.Errorf("invalid s3 fields = %+v", v)
	}

	s3Target, v := resolveStorage(installapi.InstallStorageSettings{
		Driver: installapi.S3,
		S3: &installapi.InstallS3Settings{
			Endpoint:        ptr("https://minio.local:9000/"),
			Bucket:          "elgo-uploads",
			AccessKeyId:     ptr("AKIAEXAMPLE"),
			SecretAccessKey: ptr("secret-value"),
			Prefix:          ptr("/campus/"),
			ForcePathStyle:  ptr(true),
		},
	})
	if v != nil {
		t.Fatalf("valid s3 = %+v", v)
	}
	if s3Target.driver != "s3" || s3Target.s3.Endpoint != "https://minio.local:9000" ||
		s3Target.s3.Region != "us-east-1" || s3Target.s3.Prefix != "campus" || !s3Target.s3.ForcePathStyle {
		t.Errorf("s3Target = %+v", s3Target)
	}

	if _, v := resolveStorage(installapi.InstallStorageSettings{Driver: "ftp"}); v == nil || v.code != codeInvalidSettings {
		t.Errorf("ftp = %+v", v)
	}
	if _, v := resolveStorage(installapi.InstallStorageSettings{Driver: installapi.Local, LocalDir: ptr("up\x00loads")}); v == nil {
		t.Error("a NUL byte in the directory was accepted")
	}
}

func TestConfigFileS3(t *testing.T) {
	t.Parallel()

	s := newTestService(t, nil)
	payload := validPayload(t)
	payload.Storage = installapi.InstallStorageSettings{
		Driver: installapi.S3,
		S3: &installapi.InstallS3Settings{
			Endpoint:        ptr("https://r2.example.com"),
			Region:          ptr("auto"),
			Bucket:          "campus-lms",
			AccessKeyId:     ptr("r2-access-key"),
			SecretAccessKey: ptr("r2-secret-key"),
			Prefix:          ptr("media"),
			ForcePathStyle:  ptr(true),
		},
	}
	plan, err := s.plan(payload, nil)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	file := s.configFile(plan, strings.Repeat("a", 64), strings.Repeat("b", 64))
	if file.Storage.Driver != "s3" || file.Storage.LocalDir != "" || file.Storage.S3.Bucket != "campus-lms" {
		t.Errorf("storage file = %+v", file.Storage)
	}
	cfg, err := s.env.WithFile(file).Config()
	if err != nil {
		t.Fatalf("Config: %v", err)
	}
	if cfg.StorageDriver != "s3" || cfg.StorageS3Endpoint != "https://r2.example.com" ||
		cfg.StorageS3Region != "auto" || cfg.StorageS3Bucket != "campus-lms" ||
		cfg.StorageS3AccessKeyID != "r2-access-key" || cfg.StorageS3SecretAccessKey != "r2-secret-key" ||
		cfg.StorageS3Prefix != "media" || !cfg.StorageS3ForcePathStyle {
		t.Errorf("s3 config mismatch: %+v", cfg)
	}
}
