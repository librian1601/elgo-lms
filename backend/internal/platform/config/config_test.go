package config

import (
	"errors"
	"maps"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
)

const testSecret = "unit-test-secret-with-32-characters!"

func TestParse(t *testing.T) {
	t.Parallel()

	base := map[string]string{
		"DATABASE_URL": "postgres://postgres@127.0.0.1:5432/db",
		"JWT_SECRET":   testSecret,
	}

	tests := []struct {
		name      string
		overrides map[string]string
		wantErr   []string
		check     func(t *testing.T, cfg Config)
	}{
		{
			name: "defaults",
			check: func(t *testing.T, cfg Config) {
				t.Helper()
				if cfg.AppEnv != EnvDevelopment || cfg.AppPort != 8080 {
					t.Errorf("app = %q:%d", cfg.AppEnv, cfg.AppPort)
				}
				if cfg.FrontendOrigin != "http://localhost:5173" || cfg.RedisAddr != "127.0.0.1:6379" {
					t.Errorf("origin = %q, redis = %q", cfg.FrontendOrigin, cfg.RedisAddr)
				}
				if cfg.JWTAccessTTL != 15*time.Minute || cfg.JWTRefreshTTL != 168*time.Hour {
					t.Errorf("ttl = %s / %s", cfg.JWTAccessTTL, cfg.JWTRefreshTTL)
				}
				if cfg.StorageDriver != "local" || cfg.StorageLocalDir != "./data/uploads" || cfg.StorageSigningSecret != testSecret {
					t.Errorf("storage = %q in %q", cfg.StorageDriver, cfg.StorageLocalDir)
				}
				if cfg.RateLimitLoginPerMinute != 20 || cfg.RateLimitEnrolPerMinute != 15 {
					t.Errorf("rate limits = %d / %d", cfg.RateLimitLoginPerMinute, cfg.RateLimitEnrolPerMinute)
				}
				if len(cfg.TrustedProxies) != 0 {
					t.Errorf("TrustedProxies = %v, want empty by default", cfg.TrustedProxies)
				}
				if cfg.APIOrigin != cfg.FrontendOrigin || cfg.APIOrigin == "" {
					t.Errorf("APIOrigin = %q, want FRONTEND_ORIGIN %q by default", cfg.APIOrigin, cfg.FrontendOrigin)
				}
			},
		},
		{
			name:      "own api origin",
			overrides: map[string]string{"API_ORIGIN": "http://localhost:8080"},
			check: func(t *testing.T, cfg Config) {
				t.Helper()
				if cfg.APIOrigin != "http://localhost:8080" || cfg.FrontendOrigin == cfg.APIOrigin {
					t.Errorf("api origin = %q, frontend origin = %q", cfg.APIOrigin, cfg.FrontendOrigin)
				}
			},
		},
		{name: "api origin with a path", overrides: map[string]string{"API_ORIGIN": "https://api.example.com/v1"}, wantErr: []string{"API_ORIGIN"}},
		{
			name: "explicit values",
			overrides: map[string]string{
				"APP_ENV": "production", "APP_PORT": "9000", "FRONTEND_ORIGIN": "https://lms.example.com",
				"REDIS_PASSWORD": "pw", "REDIS_DB": "3", "JWT_ACCESS_TTL": "5m",
				"TEST_DATABASE_URL":           "postgres://postgres@127.0.0.1:5432/db_test",
				"RATE_LIMIT_LOGIN_PER_MINUTE": "0", "RATE_LIMIT_ENROL_PER_MINUTE": "5",
			},
			check: func(t *testing.T, cfg Config) {
				t.Helper()
				if cfg.AppPort != 9000 || cfg.RedisDB != 3 || cfg.RedisPassword != "pw" {
					t.Errorf("port = %d, redis db = %d", cfg.AppPort, cfg.RedisDB)
				}
				if cfg.RateLimitLoginPerMinute != 0 || cfg.RateLimitEnrolPerMinute != 5 {
					t.Errorf("rate limits = %d / %d", cfg.RateLimitLoginPerMinute, cfg.RateLimitEnrolPerMinute)
				}
				if cfg.JWTAccessTTL != 5*time.Minute || cfg.TestDatabaseURL == "" {
					t.Errorf("ttl = %s, test db = %q", cfg.JWTAccessTTL, cfg.TestDatabaseURL)
				}
			},
		},
		{
			name: "reports all problems",
			overrides: map[string]string{
				"DATABASE_URL": "", "APP_PORT": "abc", "APP_ENV": "staging", "REDIS_DB": "-1",
				"RATE_LIMIT_LOGIN_PER_MINUTE": "-1", "RATE_LIMIT_ENROL_PER_MINUTE": "x",
			},
			wantErr: []string{
				"DATABASE_URL", "APP_PORT", "APP_ENV", "REDIS_DB", "RATE_LIMIT_LOGIN_PER_MINUTE", "RATE_LIMIT_ENROL_PER_MINUTE",
			},
		},
		{
			name:      "own storage secret",
			overrides: map[string]string{"STORAGE_SIGNING_SECRET": "another-secret-with-32-characters!!!"},
			check: func(t *testing.T, cfg Config) {
				t.Helper()
				if cfg.StorageSigningSecret == cfg.JWTSecret {
					t.Error("the storage secret was replaced by the JWT secret")
				}
			},
		},
		{name: "unknown storage driver", overrides: map[string]string{"STORAGE_DRIVER": "ftp"}, wantErr: []string{"STORAGE_DRIVER"}},
		{name: "short storage secret", overrides: map[string]string{"STORAGE_SIGNING_SECRET": "short"}, wantErr: []string{"STORAGE_SIGNING_SECRET"}},
		{
			name:      "incomplete s3",
			overrides: map[string]string{"STORAGE_DRIVER": "s3"},
			wantErr:   []string{"S3_BUCKET", "S3_ACCESS_KEY_ID", "S3_SECRET_ACCESS_KEY"},
		},
		{
			name: "valid s3 with defaults and custom endpoint",
			overrides: map[string]string{
				"STORAGE_DRIVER":       "s3",
				"S3_ENDPOINT":          "https://s3.campus.local:9000/",
				"S3_BUCKET":            "elgo-uploads",
				"S3_ACCESS_KEY_ID":     "minioadmin",
				"S3_SECRET_ACCESS_KEY": "miniosecret",
				"S3_PREFIX":            "/prod/lms/",
				"S3_FORCE_PATH_STYLE":  "true",
			},
			check: func(t *testing.T, cfg Config) {
				t.Helper()
				if cfg.StorageS3Region != "us-east-1" {
					t.Errorf("StorageS3Region = %q, want us-east-1", cfg.StorageS3Region)
				}
				if cfg.StorageS3Endpoint != "https://s3.campus.local:9000" {
					t.Errorf("StorageS3Endpoint = %q", cfg.StorageS3Endpoint)
				}
				if cfg.StorageS3Bucket != "elgo-uploads" || cfg.StorageS3Prefix != "prod/lms" || !cfg.StorageS3ForcePathStyle {
					t.Errorf("s3 = %q %q %v", cfg.StorageS3Bucket, cfg.StorageS3Prefix, cfg.StorageS3ForcePathStyle)
				}
			},
		},
		{
			name: "invalid s3 endpoint, prefix and bool",
			overrides: map[string]string{
				"STORAGE_DRIVER":       "s3",
				"S3_ENDPOINT":          "ftp://minio:9000",
				"S3_BUCKET":            "elgo-uploads",
				"S3_ACCESS_KEY_ID":     "minioadmin",
				"S3_SECRET_ACCESS_KEY": "miniosecret",
				"S3_PREFIX":            "../escape",
				"S3_FORCE_PATH_STYLE":  "not-a-bool",
			},
			wantErr: []string{"S3_ENDPOINT", "S3_PREFIX", "S3_FORCE_PATH_STYLE"},
		},
		{name: "short secret", overrides: map[string]string{"JWT_SECRET": "short"}, wantErr: []string{"JWT_SECRET"}},
		{name: "bad duration", overrides: map[string]string{"JWT_REFRESH_TTL": "-1h"}, wantErr: []string{"JWT_REFRESH_TTL"}},
		{name: "wildcard origin", overrides: map[string]string{"FRONTEND_ORIGIN": "*"}, wantErr: []string{"FRONTEND_ORIGIN"}},
		{name: "wildcard subdomain", overrides: map[string]string{"FRONTEND_ORIGIN": "https://*.example.com"}, wantErr: []string{"FRONTEND_ORIGIN"}},
		{name: "origin with slash", overrides: map[string]string{"FRONTEND_ORIGIN": "http://localhost:5173/"}, wantErr: []string{"FRONTEND_ORIGIN"}},
		{
			name:      "trusted proxies single IPs and CIDRs",
			overrides: map[string]string{"TRUSTED_PROXIES": "127.0.0.1, ::1, 10.0.0.5/8, 2400:cb00::/32"},
			check: func(t *testing.T, cfg Config) {
				t.Helper()
				want := []netip.Prefix{
					netip.MustParsePrefix("127.0.0.1/32"),
					netip.MustParsePrefix("::1/128"),
					netip.MustParsePrefix("10.0.0.0/8"),
					netip.MustParsePrefix("2400:cb00::/32"),
				}
				if len(cfg.TrustedProxies) != len(want) {
					t.Fatalf("TrustedProxies = %v, want %v", cfg.TrustedProxies, want)
				}
				for i := range want {
					if cfg.TrustedProxies[i] != want[i] {
						t.Errorf("TrustedProxies[%d] = %v, want %v", i, cfg.TrustedProxies[i], want[i])
					}
				}
			},
		},
		{name: "invalid trusted proxy CIDR", overrides: map[string]string{"TRUSTED_PROXIES": "127.0.0.1,not-a-cidr/99"}, wantErr: []string{"TRUSTED_PROXIES"}},
		{name: "invalid trusted proxy IP", overrides: map[string]string{"TRUSTED_PROXIES": "proxy.local"}, wantErr: []string{"TRUSTED_PROXIES"}},
		{name: "empty trusted proxy item", overrides: map[string]string{"TRUSTED_PROXIES": "127.0.0.1,,::1"}, wantErr: []string{"TRUSTED_PROXIES"}},
		{
			name:      "example secret in production",
			overrides: map[string]string{"APP_ENV": "production", "JWT_SECRET": devJWTSecret},
			wantErr:   []string{"JWT_SECRET"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			env := maps.Clone(base)
			maps.Copy(env, tt.overrides)

			cfg, err := parse(func(key string) (string, bool) {
				v, ok := env[key]
				return v, ok
			})

			if len(tt.wantErr) == 0 {
				if err != nil {
					t.Fatalf("parse: %v", err)
				}
				tt.check(t, cfg)
				return
			}
			if !errors.Is(err, apperr.ErrValidation) {
				t.Fatalf("err = %v, want ErrValidation", err)
			}
			for _, key := range tt.wantErr {
				if !strings.Contains(err.Error(), key) {
					t.Errorf("error %q does not mention %s", err, key)
				}
			}
		})
	}
}

// Not parallel: it changes the process environment.
func TestLoadEnvOverridesFile(t *testing.T) {
	for _, key := range []string{"APP_ENV", "APP_PORT", "DATABASE_URL", "JWT_SECRET", "REDIS_ADDR"} {
		t.Setenv(key, "") // registers restoration of the original value
		if err := os.Unsetenv(key); err != nil {
			t.Fatalf("unsetenv %s: %v", key, err)
		}
	}

	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	content := "APP_PORT=7000\nREDIS_ADDR=redis.file:6379\nDATABASE_URL=postgres://file/db\nJWT_SECRET=" + testSecret + "\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write .env: %v", err)
	}
	t.Setenv("APP_PORT", "7001")

	cfg, err := Load(filepath.Join(dir, "missing.env"), path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.AppPort != 7001 {
		t.Errorf("AppPort = %d, want the environment value 7001", cfg.AppPort)
	}
	if cfg.RedisAddr != "redis.file:6379" {
		t.Errorf("RedisAddr = %q, want the file value", cfg.RedisAddr)
	}
	if _, ok := os.LookupEnv("REDIS_ADDR"); ok {
		t.Error("Load must not modify the process environment")
	}
}

func TestElgoYamlClusterFieldsAndBackwardsCompatibility(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	// Legacy elgo.yaml without deployment_profile, drain_delay, or auto_migrate still loads with standalone defaults.
	legacyPath := filepath.Join(dir, "legacy.yaml")
	legacyYAML := "app:\n  env: production\n  port: 8080\n  frontend_origin: https://lms.example.edu\ndatabase:\n  url: postgres://u:p@db/elgo\nredis:\n  addr: 127.0.0.1:6379\njwt:\n  secret: " + testSecret + "\nstorage:\n  driver: local\n  local_dir: ./data/uploads\n"
	if err := os.WriteFile(legacyPath, []byte(legacyYAML), 0o600); err != nil {
		t.Fatalf("write legacy.yaml: %v", err)
	}
	legacyEnv, err := ReadEnvironment(Source{
		ConfigPath: legacyPath,
		LookupEnv:  func(string) (string, bool) { return "", false },
	})
	if err != nil {
		t.Fatalf("ReadEnvironment(legacy): %v", err)
	}
	legacyCfg, err := legacyEnv.Config()
	if err != nil {
		t.Fatalf("legacy Config(): %v", err)
	}
	if legacyCfg.DeploymentProfile != ProfileStandalone || legacyCfg.DrainDelay != 0 || legacyCfg.AutoMigrate {
		t.Errorf("legacy defaults = profile:%q drain:%s autoMigrate:%v", legacyCfg.DeploymentProfile, legacyCfg.DrainDelay, legacyCfg.AutoMigrate)
	}

	// Modern elgo.yaml with cluster fields decodes cleanly.
	clusterPath := filepath.Join(dir, "cluster.yaml")
	clusterYAML := "app:\n  env: production\n  port: 8080\n  frontend_origin: https://lms.example.edu\n  deployment_profile: load_balancer\n  trusted_proxies:\n    - 10.0.0.0/8\n    - 172.16.0.1/32\n  drain_delay: 5s\n  auto_migrate: false\ndatabase:\n  url: postgres://u:p@db/elgo\nredis:\n  addr: 127.0.0.1:6379\njwt:\n  secret: " + testSecret + "\nstorage:\n  driver: local\n"
	if writeErr := os.WriteFile(clusterPath, []byte(clusterYAML), 0o600); writeErr != nil {
		t.Fatalf("write cluster.yaml: %v", writeErr)
	}
	clusterEnv, err := ReadEnvironment(Source{
		ConfigPath: clusterPath,
		LookupEnv:  func(string) (string, bool) { return "", false },
	})
	if err != nil {
		t.Fatalf("ReadEnvironment(cluster): %v", err)
	}
	clusterCfg, err := clusterEnv.Config()
	if err != nil {
		t.Fatalf("cluster Config(): %v", err)
	}
	if clusterCfg.DeploymentProfile != ProfileLoadBalancer || clusterCfg.DrainDelay != 5*time.Second ||
		clusterCfg.AutoMigrate || len(clusterCfg.TrustedProxies) != 2 {
		t.Errorf("cluster cfg = profile:%q drain:%s autoMigrate:%v proxies:%v",
			clusterCfg.DeploymentProfile, clusterCfg.DrainDelay, clusterCfg.AutoMigrate, clusterCfg.TrustedProxies)
	}
}
