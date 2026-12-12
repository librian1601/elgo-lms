// Package config loads application settings from the environment, .env files
// and elgo.yaml, decides whether the server runs installed (Live Mode) or waits
// for the web installer (Setup Mode), and writes elgo.yaml.
package config

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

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

// Server holds the settings the HTTP server needs in either mode, including
// Setup Mode, where the rest of Config is not known yet.
type Server struct {
	AppEnv         string
	AppPort        int
	FrontendOrigin string
	// SetupToken is ELGO_SETUP_TOKEN, read from the environment only. Empty
	// means a random token is generated at startup.
	SetupToken string
}

// Config holds the runtime settings of the server.
type Config struct {
	AppEnv         string
	AppPort        int
	FrontendOrigin string
	// AppURL is the public address of the portal, when known.
	AppURL string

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

// Load resolves the configuration of an installed server: the process
// environment first, then the first of envFiles that exists, then elgo.yaml
// (ELGO_CONFIG_PATH, by default ./elgo.yaml), then the built-in defaults.
// Missing files are not an error. The process environment is not modified.
func Load(envFiles ...string) (Config, error) {
	env, err := ReadEnvironment(Source{EnvFiles: envFiles})
	if err != nil {
		return Config{}, err
	}
	return env.Config()
}

// reader reads typed settings and collects every problem, so that they are
// reported at once and never include secret values.
type reader struct {
	lookup func(string) (string, bool)
	errs   []error
}

func (r *reader) invalid(key, reason string) {
	r.errs = append(r.errs, fmt.Errorf("%s %s: %w", key, reason, apperr.ErrValidation))
}

func (r *reader) str(key, fallback string) string {
	if v, ok := r.lookup(key); ok && v != "" {
		return v
	}
	return fallback
}

func (r *reader) integer(key string, fallback int) int {
	raw := r.str(key, strconv.Itoa(fallback))
	n, err := strconv.Atoi(raw)
	if err != nil {
		r.invalid(key, "must be an integer")
	}
	return n
}

func (r *reader) duration(key string, fallback time.Duration) time.Duration {
	d, err := time.ParseDuration(r.str(key, fallback.String()))
	if err != nil || d <= 0 {
		r.invalid(key, "must be a positive duration such as 15m")
	}
	return d
}

func (r *reader) err() error {
	if len(r.errs) == 0 {
		return nil
	}
	return fmt.Errorf("config: %w", errors.Join(r.errs...))
}

// server reads and validates the settings of Server.
func (r *reader) server() Server {
	srv := Server{
		AppEnv:         r.str("APP_ENV", EnvDevelopment),
		AppPort:        r.integer("APP_PORT", 8080),
		FrontendOrigin: r.str("FRONTEND_ORIGIN", "http://localhost:5173"),
	}
	switch srv.AppEnv {
	case EnvDevelopment, EnvTest, EnvProduction:
	default:
		r.invalid("APP_ENV", "must be development, test or production")
	}
	if srv.AppPort < 1 || srv.AppPort > 65535 {
		r.invalid("APP_PORT", "must be between 1 and 65535")
	}
	if !isOrigin(srv.FrontendOrigin) {
		r.invalid("FRONTEND_ORIGIN", "must be a single origin such as https://lms.example.com")
	}
	return srv
}

// redis reads REDIS_URL, which replaces REDIS_ADDR, REDIS_PASSWORD and
// REDIS_DB when it is set.
func (r *reader) redis() Redis {
	if raw := r.str("REDIS_URL", ""); raw != "" {
		parsed, err := ParseRedisURL(raw)
		if err != nil {
			r.invalid("REDIS_URL", err.Error())
		}
		return parsed
	}
	return Redis{
		Addr:     r.str("REDIS_ADDR", defaultRedisAddr),
		Password: r.str("REDIS_PASSWORD", ""),
		DB:       r.integer("REDIS_DB", 0),
	}
}

// parseServer builds and validates the settings of Setup Mode.
func parseServer(lookup func(string) (string, bool)) (Server, error) {
	r := &reader{lookup: lookup}
	srv := r.server()
	return srv, r.err()
}

// parse builds and validates a Config. It reports every invalid setting at once
// and never includes secret values in error messages.
func parse(lookup func(string) (string, bool)) (Config, error) {
	r := &reader{lookup: lookup}
	invalid := r.invalid
	str := r.str
	integer := r.integer
	duration := r.duration

	srv := r.server()
	redis := r.redis()
	cfg := Config{
		AppEnv:          srv.AppEnv,
		AppPort:         srv.AppPort,
		FrontendOrigin:  srv.FrontendOrigin,
		AppURL:          str("APP_URL", ""),
		DatabaseURL:     str("DATABASE_URL", ""),
		TestDatabaseURL: str("TEST_DATABASE_URL", ""),
		RedisAddr:       redis.Addr,
		RedisPassword:   redis.Password,
		RedisDB:         redis.DB,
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

	if cfg.AppURL != "" && !isHTTPURL(cfg.AppURL) {
		invalid("APP_URL", "must be an http or https address")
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

	if err := r.err(); err != nil {
		return Config{}, err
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

// isHTTPURL reports whether s is an absolute http(s) address without
// credentials.
func isHTTPURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.User == nil
}

// OriginOf returns the scheme://host[:port] of an http(s) address, as
// FRONTEND_ORIGIN expects it.
func OriginOf(address string) (string, bool) {
	if !isHTTPURL(address) {
		return "", false
	}
	u, err := url.Parse(address)
	if err != nil {
		return "", false
	}
	origin := strings.ToLower(u.Scheme) + "://" + strings.ToLower(u.Host)
	return origin, isOrigin(origin)
}
