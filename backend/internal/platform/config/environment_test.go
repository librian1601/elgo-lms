package config

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// fakeEnv is a process environment for ReadEnvironment.
func fakeEnv(values map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		v, ok := values[key]
		return v, ok
	}
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "elgo.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write elgo.yaml: %v", err)
	}
	return path
}

func TestEnvironmentLayers(t *testing.T) {
	t.Parallel()

	path := writeConfig(t, `
app:
  port: 9100
  frontend_origin: https://lms.example.edu
  trusted_proxies: 127.0.0.1,::1,10.0.0.0/8
database:
  url: postgres://file/db
redis:
  addr: redis.file:6379
  db: 4
jwt:
  secret: `+testSecret+`
storage:
  local_dir: /srv/uploads
`)
	envFile := filepath.Join(t.TempDir(), ".env")
	if err := os.WriteFile(envFile, []byte("APP_PORT=9200\n"), 0o600); err != nil {
		t.Fatalf("write .env: %v", err)
	}

	env, err := ReadEnvironment(Source{
		EnvFiles:   []string{envFile},
		ConfigPath: path,
		LookupEnv: fakeEnv(map[string]string{
			"REDIS_ADDR":        "redis.env:6379",
			"STORAGE_LOCAL_DIR": "", // empty values never hide the file
		}),
	})
	if err != nil {
		t.Fatalf("ReadEnvironment: %v", err)
	}
	if !env.HasConfigFile() || env.Mode() != ModeLive {
		t.Fatalf("file = %v, mode = %s", env.HasConfigFile(), env.Mode())
	}
	cfg, err := env.Config()
	if err != nil {
		t.Fatalf("Config: %v", err)
	}
	if cfg.AppPort != 9200 {
		t.Errorf("AppPort = %d, want the .env value 9200", cfg.AppPort)
	}
	if cfg.RedisAddr != "redis.env:6379" || cfg.RedisDB != 4 {
		t.Errorf("redis = %s/%d, want the environment's address and the file's database", cfg.RedisAddr, cfg.RedisDB)
	}
	if cfg.DatabaseURL != "postgres://file/db" || cfg.FrontendOrigin != "https://lms.example.edu" {
		t.Errorf("database = %q, origin = %q", cfg.DatabaseURL, cfg.FrontendOrigin)
	}
	if cfg.StorageLocalDir != "/srv/uploads" || cfg.JWTSecret != testSecret {
		t.Errorf("storage dir = %q", cfg.StorageLocalDir)
	}
	if len(cfg.TrustedProxies) != 3 {
		t.Errorf("TrustedProxies = %v, want 3 entries from elgo.yaml", cfg.TrustedProxies)
	}
}

func TestEnvironmentConfigPath(t *testing.T) {
	t.Parallel()

	path := writeConfig(t, "app:\n  port: 9300\n")
	env, err := ReadEnvironment(Source{LookupEnv: fakeEnv(map[string]string{ConfigPathEnv: path})})
	if err != nil {
		t.Fatalf("ReadEnvironment: %v", err)
	}
	if env.ConfigPath() != path || !env.HasConfigFile() {
		t.Errorf("path = %q, found = %v", env.ConfigPath(), env.HasConfigFile())
	}

	missing, err := ReadEnvironment(Source{LookupEnv: fakeEnv(nil), ConfigPath: filepath.Join(t.TempDir(), "elgo.yaml")})
	if err != nil {
		t.Fatalf("ReadEnvironment without a file: %v", err)
	}
	if missing.HasConfigFile() {
		t.Error("a missing elgo.yaml is reported as present")
	}
}

func TestReadFileRejectsUnknownKeys(t *testing.T) {
	t.Parallel()

	_, _, err := ReadFile(writeConfig(t, "database:\n  ulr: postgres://typo/db\n"))
	if err == nil || !strings.Contains(err.Error(), "ulr") {
		t.Fatalf("err = %v, want the unknown key named", err)
	}
	file, found, err := ReadFile(writeConfig(t, ""))
	if err != nil || !found || !reflect.DeepEqual(file, File{}) {
		t.Errorf("empty file = %+v, %v, %v", file, found, err)
	}
}

func TestMode(t *testing.T) {
	t.Parallel()

	complete := map[string]string{
		"DATABASE_URL": "postgres://env/db", "REDIS_ADDR": "127.0.0.1:6379", "JWT_SECRET": testSecret,
	}
	without := func(key string) map[string]string {
		values := map[string]string{}
		for k, v := range complete {
			if k != key {
				values[k] = v
			}
		}
		return values
	}
	tests := []struct {
		name string
		env  map[string]string
		file string
		want Mode
	}{
		{name: "nothing", env: map[string]string{}, want: ModeSetup},
		{name: "complete environment", env: complete, want: ModeLive},
		{name: "no database", env: without("DATABASE_URL"), want: ModeSetup},
		{name: "no redis", env: without("REDIS_ADDR"), want: ModeSetup},
		{name: "no secret", env: without("JWT_SECRET"), want: ModeSetup},
		{name: "blank secret", env: map[string]string{
			"DATABASE_URL": "postgres://env/db", "REDIS_ADDR": "127.0.0.1:6379", "JWT_SECRET": "  ",
		}, want: ModeSetup},
		{name: "redis url", env: map[string]string{
			"DATABASE_URL": "postgres://env/db", "REDIS_URL": "redis://127.0.0.1:6379/0", "JWT_SECRET": testSecret,
		}, want: ModeLive},
		{name: "config file", env: map[string]string{}, file: "app:\n  port: 8080\n", want: ModeLive},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "elgo.yaml")
			if tt.file != "" {
				path = writeConfig(t, tt.file)
			}
			env, err := ReadEnvironment(Source{ConfigPath: path, LookupEnv: fakeEnv(tt.env)})
			if err != nil {
				t.Fatalf("ReadEnvironment: %v", err)
			}
			if got := env.Mode(); got != tt.want {
				t.Errorf("Mode = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestServerInSetupMode(t *testing.T) {
	t.Parallel()

	env, err := ReadEnvironment(Source{
		ConfigPath: filepath.Join(t.TempDir(), "elgo.yaml"),
		LookupEnv:  fakeEnv(map[string]string{"APP_PORT": "8181", SetupTokenEnv: " ELGO-TEST-TOKEN-0001 "}),
	})
	if err != nil {
		t.Fatalf("ReadEnvironment: %v", err)
	}
	srv, err := env.Server()
	if err != nil {
		t.Fatalf("Server: %v", err)
	}
	if srv.AppPort != 8181 || srv.AppEnv != EnvDevelopment || srv.SetupToken != "ELGO-TEST-TOKEN-0001" {
		t.Errorf("server = %+v", srv)
	}
	if _, err = env.Config(); err == nil {
		t.Error("Config succeeded without DATABASE_URL")
	}
}

func TestParseRedisURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		raw     string
		want    Redis
		wantErr bool
	}{
		{raw: "redis://127.0.0.1:6380/3", want: Redis{Addr: "127.0.0.1:6380", DB: 3}},
		{raw: "redis://:s3cret@cache.internal", want: Redis{Addr: "cache.internal:6379", Password: "s3cret"}},
		{raw: "redis://default:s3cret@cache.internal:6379/", want: Redis{Addr: "cache.internal:6379", Password: "s3cret"}},
		{raw: "rediss://cache.internal:6380", wantErr: true},
		{raw: "redis://alice:s3cret@cache.internal", wantErr: true},
		{raw: "redis://cache.internal/x", wantErr: true},
		{raw: "redis://cache.internal?db=1", wantErr: true},
		{raw: "http://cache.internal", wantErr: true},
		{raw: "cache.internal:6379", wantErr: true},
	}
	for _, tt := range tests {
		got, err := ParseRedisURL(tt.raw)
		if tt.wantErr {
			if err == nil {
				t.Errorf("ParseRedisURL(%q) = %+v, want an error", tt.raw, got)
			} else if strings.Contains(err.Error(), "s3cret") {
				t.Errorf("error %q leaks the password", err)
			}
			continue
		}
		if err != nil || got != tt.want {
			t.Errorf("ParseRedisURL(%q) = %+v, %v; want %+v", tt.raw, got, err, tt.want)
		}
	}
}

func TestRedisURLReplacesAddr(t *testing.T) {
	t.Parallel()

	cfg, err := parse(fakeEnv(map[string]string{
		"DATABASE_URL": "postgres://env/db", "JWT_SECRET": testSecret,
		"REDIS_ADDR": "ignored:6379", "REDIS_URL": "redis://:pw@cache:6390/2",
	}))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if cfg.RedisAddr != "cache:6390" || cfg.RedisPassword != "pw" || cfg.RedisDB != 2 {
		t.Errorf("redis = %s %q %d", cfg.RedisAddr, cfg.RedisPassword, cfg.RedisDB)
	}

	_, err = parse(fakeEnv(map[string]string{
		"DATABASE_URL": "postgres://env/db", "JWT_SECRET": testSecret, "REDIS_URL": "redis://:pw@cache/zero",
	}))
	if err == nil || !strings.Contains(err.Error(), "REDIS_URL") || strings.Contains(err.Error(), "pw@") {
		t.Errorf("err = %v, want REDIS_URL named without the address", err)
	}
}

func TestOriginOf(t *testing.T) {
	t.Parallel()

	for raw, want := range map[string]string{
		"https://LMS.example.edu/portal?x=1": "https://lms.example.edu",
		"http://localhost:5173":              "http://localhost:5173",
		"ftp://example.edu":                  "",
		"https://user:pw@example.edu":        "",
		"lms.example.edu":                    "",
	} {
		got, ok := OriginOf(raw)
		if got != want || ok != (want != "") {
			t.Errorf("OriginOf(%q) = %q, %v; want %q", raw, got, ok, want)
		}
	}
}

func TestWriteFileAtomic(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "elgo.yaml")
	db := 2
	want := File{
		App:      AppFile{Env: EnvProduction, Port: 8080, URL: "https://lms.example.edu", FrontendOrigin: "https://lms.example.edu"},
		Database: DatabaseFile{URL: "postgres://app:secret@db:5432/elgo?sslmode=require"},
		Redis:    RedisFile{Addr: "cache:6379", Password: "pw", DB: &db},
		JWT:      JWTFile{Secret: testSecret},
		Storage:  StorageFile{Driver: "local", LocalDir: "./data/uploads", SigningSecret: testSecret},
	}
	if err := WriteFileAtomic(path, want); err != nil {
		t.Fatalf("WriteFileAtomic: %v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("mode = %o, want 600", perm)
	}
	got, found, err := ReadFile(path)
	if err != nil || !found || !reflect.DeepEqual(got, want) {
		t.Errorf("read back %+v, %v, %v; want %+v", got, found, err, want)
	}

	// Never replaced, and nothing is left behind.
	if err = WriteFileAtomic(path, File{}); !errors.Is(err, ErrConfigExists) {
		t.Errorf("second write err = %v, want ErrConfigExists", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	if len(entries) != 1 {
		t.Errorf("directory holds %d entries, want only elgo.yaml", len(entries))
	}
}

func TestStagedFileDiscard(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "elgo.yaml")
	staged, err := StageFile(path, File{JWT: JWTFile{Secret: testSecret}})
	if err != nil {
		t.Fatalf("StageFile: %v", err)
	}
	if _, err = os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("staging created elgo.yaml: %v", err)
	}
	if err = staged.Discard(); err != nil {
		t.Fatalf("Discard: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Errorf("directory after Discard = %d entries, %v", len(entries), err)
	}
}

func TestWriteFileAtomicS3RoundTrip(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "elgo.yaml")
	fps := true
	db := 0
	want := File{
		App:      AppFile{Env: EnvProduction, Port: 8080, FrontendOrigin: "https://lms.example.edu", TrustedProxies: "127.0.0.1/32,::1/128"},
		Database: DatabaseFile{URL: "postgres://app:secret@db:5432/elgo?sslmode=require"},
		Redis:    RedisFile{Addr: "cache:6379", DB: &db},
		JWT:      JWTFile{Secret: testSecret},
		Storage: StorageFile{
			Driver:        "s3",
			SigningSecret: testSecret,
			S3: S3File{
				Endpoint:        "https://minio.internal:9000",
				Region:          "us-east-1",
				Bucket:          "elgo-bucket",
				AccessKeyID:     "AKIAEXAMPLE",
				SecretAccessKey: "super-secret-value",
				Prefix:          "campus",
				ForcePathStyle:  &fps,
			},
		},
	}
	if err := WriteFileAtomic(path, want); err != nil {
		t.Fatalf("WriteFileAtomic: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("stat mode = %v, %v", info, err)
	}
	env, err := ReadEnvironment(Source{ConfigPath: path, LookupEnv: fakeEnv(nil)})
	if err != nil {
		t.Fatalf("ReadEnvironment: %v", err)
	}
	cfg, err := env.Config()
	if err != nil {
		t.Fatalf("Config: %v", err)
	}
	if cfg.StorageDriver != "s3" || cfg.StorageS3Bucket != "elgo-bucket" || cfg.StorageS3Endpoint != "https://minio.internal:9000" ||
		cfg.StorageS3AccessKeyID != "AKIAEXAMPLE" || cfg.StorageS3SecretAccessKey != "super-secret-value" ||
		cfg.StorageS3Prefix != "campus" || !cfg.StorageS3ForcePathStyle {
		t.Errorf("cfg S3 mismatch: %+v", cfg)
	}
}

func TestTrustedProxiesYAMLList(t *testing.T) {
	t.Parallel()

	path := writeConfig(t, `
app:
  trusted_proxies:
    - 127.0.0.1/32
    - "::1/128"
    - 10.0.0.0/8
database:
  url: postgres://file/db
redis:
  addr: 127.0.0.1:6379
jwt:
  secret: `+testSecret+`
`)
	env, err := ReadEnvironment(Source{ConfigPath: path, LookupEnv: fakeEnv(nil)})
	if err != nil {
		t.Fatalf("ReadEnvironment: %v", err)
	}
	cfg, err := env.Config()
	if err != nil {
		t.Fatalf("Config: %v", err)
	}
	if len(cfg.TrustedProxies) != 3 {
		t.Fatalf("TrustedProxies = %v, want 3 entries", cfg.TrustedProxies)
	}
}

func TestEnvironmentAsFile(t *testing.T) {
	t.Parallel()
	values := map[string]string{
		"APP_ENV": "production", "APP_PORT": "9000", "FRONTEND_ORIGIN": "https://lms.example.edu", "API_ORIGIN": "https://api.example.edu",
		"TRUSTED_PROXIES": "10.0.0.0/8, 192.0.2.1", "DRAIN_DELAY": "5s", "DATABASE_URL": "postgres://u:p@db/elgo",
		"REDIS_URL": "redis://:redispass@cache:6380/3", "JWT_SECRET": testSecret, "JWT_ACCESS_TTL": "10m",
		"STORAGE_DRIVER": "s3", "S3_BUCKET": "media", "S3_ACCESS_KEY_ID": "id", "S3_SECRET_ACCESS_KEY": "key", "S3_FORCE_PATH_STYLE": "true",
	}
	lookup := func(values map[string]string) func(string) (string, bool) {
		return func(key string) (string, bool) { v, ok := values[key]; return v, ok }
	}
	env, err := ReadEnvironment(Source{ConfigPath: t.TempDir() + "/none.yaml", LookupEnv: lookup(values)})
	if err != nil {
		t.Fatal(err)
	}
	want, err := env.Config()
	if err != nil {
		t.Fatal(err)
	}
	file, err := env.File()
	if err != nil {
		t.Fatal(err)
	}
	// A server that has only the file runs with the same settings.
	got, err := env.WithFile(file).withoutEnvironment().Config()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("from the file:        %+v\nfrom the environment: %+v", got, want)
	}
	if file.Storage.SigningSecret != "" {
		t.Error("the signing secret is written although it only follows the JWT secret")
	}
	overridden := env.Overridden()
	if len(overridden) != len(values) || !slices.Contains(overridden, "JWT_SECRET") || !slices.Contains(overridden, "REDIS_URL") {
		t.Errorf("Overridden = %v", overridden)
	}
	if names := env.withoutEnvironment().Overridden(); len(names) != 0 {
		t.Errorf("Overridden without an environment = %v", names)
	}
}

func (e Environment) withoutEnvironment() Environment {
	e.env = func(string) (string, bool) { return "", false }
	return e
}

// TestFileKeysAreComplete keeps the names in step with the fields of File.
func TestFileKeysAreComplete(t *testing.T) {
	t.Parallel()
	yes, number := true, 1
	full := File{
		App:      AppFile{Env: "x", Port: 1, URL: "x", FrontendOrigin: "x", APIOrigin: "x", DeploymentProfile: "x", TrustedProxies: "x", DrainDelay: "x", AutoMigrate: &yes},
		Database: DatabaseFile{URL: "x"},
		Redis:    RedisFile{Addr: "x", Password: "x", DB: &number},
		JWT:      JWTFile{Secret: "x", AccessTTL: "x", RefreshTTL: "x"},
		Storage: StorageFile{Driver: "x", LocalDir: "x", SigningSecret: "x", S3: S3File{
			Endpoint: "x", Region: "x", Bucket: "x", AccessKeyID: "x", SecretAccessKey: "x", Prefix: "x", ForcePathStyle: &yes,
		}},
	}
	for key := range full.values() {
		if !slices.Contains(fileKeys, key) {
			t.Errorf("fileKeys lacks %s", key)
		}
	}
	if len(fileKeys) != len(full.values())+1 { // REDIS_URL
		t.Errorf("fileKeys has %d names, the file %d", len(fileKeys), len(full.values()))
	}
}
