// Package config loads application settings from the environment and .env files.
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"

	"github.com/librian1601/elgo-lms/backend/internal/platform/apperr"
	"github.com/librian1601/elgo-lms/backend/internal/platform/storage"
)

// Supported APP_ENV values.
const (
	EnvDevelopment = "development"
	EnvTest        = "test"
	EnvProduction  = "production"
)

const (
	minJWTSecretLen = 32
	// devJWTSecret is the public placeholder shipped in .env.example.
	devJWTSecret = "dev-only-change-this-to-32-chars-minimum" // #nosec G101 -- not a credential
)

// Config holds the runtime settings of the server.
type Config struct {
	AppEnv         string
	AppPort        int
	FrontendOrigin string

	DatabaseURL     string
	TestDatabaseURL string

	RedisAddr     string
	RedisPassword string
	RedisDB       int

	JWTSecret     string
	JWTAccessTTL  time.Duration
	JWTRefreshTTL time.Duration

	StorageDriver   string
	StorageLocalDir string
	// StorageSigningSecret signs download URLs. It defaults to JWTSecret; the
	// storage package derives a separate key from it.
	StorageSigningSecret string
	StorageS3Bucket      string
	StorageS3Endpoint    string
	StorageS3Region      string

	// RateLimitLoginPerMinute and RateLimitEnrolPerMinute bound the attempts at
	// guessing a password (per client address and login name) and an enrolment
	// key (per user and course). 0 turns a limit off.
	RateLimitLoginPerMinute int
	RateLimitEnrolPerMinute int
}

// Load reads the first of envFiles that exists, then overlays the process
// environment, which always takes precedence. Missing files are not an error.
// The process environment is not modified.
func Load(envFiles ...string) (Config, error) {
	fileValues, err := readFirstEnvFile(envFiles)
	if err != nil {
		return Config{}, err
	}

	return parse(func(key string) (string, bool) {
		if v, ok := os.LookupEnv(key); ok {
			return v, true
		}
		v, ok := fileValues[key]
		return v, ok
	})
}

func readFirstEnvFile(paths []string) (map[string]string, error) {
	for _, path := range paths {
		values, err := godotenv.Read(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("config.Load: read %s: %w", path, err)
		}
		return values, nil
	}
	return map[string]string{}, nil
}

// parse builds and validates a Config. It reports every invalid setting at once
// and never includes secret values in error messages.
func parse(lookup func(string) (string, bool)) (Config, error) {
	var errs []error
	invalid := func(key, reason string) {
		errs = append(errs, fmt.Errorf("%s %s: %w", key, reason, apperr.ErrValidation))
	}

	str := func(key, fallback string) string {
		if v, ok := lookup(key); ok && v != "" {
			return v
		}
		return fallback
	}
	integer := func(key string, fallback int) int {
		raw := str(key, strconv.Itoa(fallback))
		n, err := strconv.Atoi(raw)
		if err != nil {
			invalid(key, "must be an integer")
		}
		return n
	}
	duration := func(key string, fallback time.Duration) time.Duration {
		d, err := time.ParseDuration(str(key, fallback.String()))
		if err != nil || d <= 0 {
			invalid(key, "must be a positive duration such as 15m")
		}
		return d
	}

	cfg := Config{
		AppEnv:          str("APP_ENV", EnvDevelopment),
		AppPort:         integer("APP_PORT", 8080),
		FrontendOrigin:  str("FRONTEND_ORIGIN", "http://localhost:5173"),
		DatabaseURL:     str("DATABASE_URL", ""),
		TestDatabaseURL: str("TEST_DATABASE_URL", ""),
		RedisAddr:       str("REDIS_ADDR", "127.0.0.1:6379"),
		RedisPassword:   str("REDIS_PASSWORD", ""),
		RedisDB:         integer("REDIS_DB", 0),
		JWTSecret:       str("JWT_SECRET", ""),
		JWTAccessTTL:    duration("JWT_ACCESS_TTL", 15*time.Minute),
		JWTRefreshTTL:   duration("JWT_REFRESH_TTL", 168*time.Hour),

		StorageDriver:        str("STORAGE_DRIVER", storage.DriverLocal),
		StorageLocalDir:      str("STORAGE_LOCAL_DIR", "./data/uploads"),
		StorageSigningSecret: str("STORAGE_SIGNING_SECRET", ""),
		StorageS3Bucket:      str("STORAGE_S3_BUCKET", ""),
		StorageS3Endpoint:    str("STORAGE_S3_ENDPOINT", ""),
		StorageS3Region:      str("STORAGE_S3_REGION", ""),

		RateLimitLoginPerMinute: integer("RATE_LIMIT_LOGIN_PER_MINUTE", 20),
		RateLimitEnrolPerMinute: integer("RATE_LIMIT_ENROL_PER_MINUTE", 15),
	}

	switch cfg.AppEnv {
	case EnvDevelopment, EnvTest, EnvProduction:
	default:
		invalid("APP_ENV", "must be development, test or production")
	}
	if cfg.AppPort < 1 || cfg.AppPort > 65535 {
		invalid("APP_PORT", "must be between 1 and 65535")
	}
	if !isOrigin(cfg.FrontendOrigin) {
		invalid("FRONTEND_ORIGIN", "must be a single origin such as https://lms.example.com")
	}
	if cfg.DatabaseURL == "" {
		invalid("DATABASE_URL", "is required")
	}
	if cfg.RedisDB < 0 {
		invalid("REDIS_DB", "must not be negative")
	}
	if cfg.RateLimitLoginPerMinute < 0 {
		invalid("RATE_LIMIT_LOGIN_PER_MINUTE", "must not be negative")
	}
	if cfg.RateLimitEnrolPerMinute < 0 {
		invalid("RATE_LIMIT_ENROL_PER_MINUTE", "must not be negative")
	}
	if len(cfg.JWTSecret) < minJWTSecretLen {
		invalid("JWT_SECRET", fmt.Sprintf("must be at least %d characters", minJWTSecretLen))
	}
	if cfg.AppEnv == EnvProduction && cfg.JWTSecret == devJWTSecret {
		invalid("JWT_SECRET", "must not be the example value in production")
	}

	switch cfg.StorageDriver {
	case storage.DriverLocal:
	case storage.DriverS3:
		if cfg.StorageS3Bucket == "" {
			invalid("STORAGE_S3_BUCKET", "is required for the s3 driver")
		}
		if cfg.StorageS3Region == "" {
			invalid("STORAGE_S3_REGION", "is required for the s3 driver")
		}
	default:
		invalid("STORAGE_DRIVER", "must be local or s3")
	}
	switch {
	case cfg.StorageSigningSecret == "":
		cfg.StorageSigningSecret = cfg.JWTSecret
	case len(cfg.StorageSigningSecret) < minJWTSecretLen:
		invalid("STORAGE_SIGNING_SECRET", fmt.Sprintf("must be at least %d characters", minJWTSecretLen))
	case cfg.AppEnv == EnvProduction && cfg.StorageSigningSecret == devJWTSecret:
		invalid("STORAGE_SIGNING_SECRET", "must not be the example value in production")
	}

	if len(errs) > 0 {
		return Config{}, fmt.Errorf("config: %w", errors.Join(errs...))
	}
	return cfg, nil
}

// isOrigin reports whether s is exactly scheme://host[:port]. Wildcards and
// paths are rejected because browsers compare the Origin header literally.
func isOrigin(s string) bool {
	u, err := url.Parse(s)
	if err != nil || strings.Contains(s, "*") {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && s == u.Scheme+"://"+u.Host
}
