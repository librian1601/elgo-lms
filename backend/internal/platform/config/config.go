// Package config loads application settings from the environment, .env files
// and elgo.yaml, decides whether the server runs installed (Live Mode) or waits
// for the web installer (Setup Mode), and writes elgo.yaml.
package config

import (
	"errors"
	"fmt"
	"net/netip"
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

	// Supported DEPLOYMENT_PROFILE values.
	ProfileStandalone   = "standalone"
	ProfileLoadBalancer = "load_balancer"
	ProfileKubernetes   = "kubernetes"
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
	// TrustedProxies lists the IP addresses or CIDRs whose X-Forwarded-For and
	// X-Real-IP headers are trusted. Empty means ignore forwarding headers.
	TrustedProxies []netip.Prefix
	// SetupToken is ELGO_SETUP_TOKEN, read from the environment only. Empty
	// means a random token is generated at startup.
	SetupToken string
	// DrainDelay pauses after marking /readyz 503 on SIGTERM/SIGINT so load
	// balancers and Kubernetes Endpoints stop sending new traffic before HTTP
	// shutdown begins.
	DrainDelay time.Duration
	// MetricsEnabled enables the Prometheus text exposition endpoint /metrics.
	MetricsEnabled bool
	// MetricsToken, when non-empty, requires `Authorization: Bearer <token>` on /metrics.
	MetricsToken string
}

// Config holds the runtime settings of the server.
type Config struct {
	AppEnv         string
	AppPort        int
	FrontendOrigin string
	// APIOrigin is the origin at which browsers reach this API. It is
	// FrontendOrigin unless the two are served from different hosts, as in
	// development.
	APIOrigin string
	// AppURL is the public address of the portal, when known.
	AppURL string
	// DeploymentProfile records the chosen topology ("standalone",
	// "load_balancer", or "kubernetes"). Defaults to "standalone".
	DeploymentProfile string
	// TrustedProxies lists the IP addresses or CIDRs whose forwarding headers
	// are trusted. Empty means always use the direct peer address.
	TrustedProxies []netip.Prefix
	// AutoMigrate optionally applies embedded SQL migrations on Live Mode boot.
	// Keep false in Kubernetes multi-replica deployments and run `elgo-lms migrate up`
	// in an InitContainer or Migration Job instead.
	AutoMigrate bool
	// DrainDelay pauses after switching /readyz to 503 before HTTP shutdown.
	DrainDelay time.Duration
	// MetricsEnabled turns on GET /metrics in Prometheus text format.
	MetricsEnabled bool
	// MetricsToken optionally guards GET /metrics with a static Bearer token.
	MetricsToken string
	// Cluster node identity metadata (Downward API in Kubernetes).
	NodeID       string
	PodName      string
	PodNamespace string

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
	StorageSigningSecret     string
	StorageS3Endpoint        string
	StorageS3Region          string
	StorageS3Bucket          string
	StorageS3AccessKeyID     string
	StorageS3SecretAccessKey string
	StorageS3Prefix          string
	StorageS3ForcePathStyle  bool

	// RateLimitLoginPerMinute and RateLimitEnrolPerMinute bound the attempts at
	// guessing a password (per client address and login name) and an enrolment
	// key (per user and course). 0 turns a limit off.
	RateLimitLoginPerMinute int
	RateLimitEnrolPerMinute int

	// Background worker settings (Redis Streams). WorkerEnabled can be turned
	// off per instance in multi-pod clusters that dedicate separate worker pods.
	WorkerEnabled         bool
	WorkerConcurrency     int
	OrphanCleanupGrace    time.Duration
	OrphanCleanupInterval time.Duration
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

func (r *reader) nonNegativeDuration(key string, fallback time.Duration) time.Duration {
	raw, ok := r.lookup(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return fallback
	}
	d, err := time.ParseDuration(strings.TrimSpace(raw))
	if err != nil || d < 0 {
		r.invalid(key, "must be a non-negative duration such as 0s or 5s")
		return fallback
	}
	return d
}

func (r *reader) boolean(key string, fallback bool) bool {
	raw, ok := r.lookup(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return fallback
	}
	v, err := strconv.ParseBool(strings.TrimSpace(raw))
	if err != nil {
		r.invalid(key, "must be true or false")
		return fallback
	}
	return v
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
		DrainDelay:     r.nonNegativeDuration("DRAIN_DELAY", r.nonNegativeDuration("GRACEFUL_SHUTDOWN_WAIT", 0)),
		MetricsEnabled: r.boolean("METRICS_ENABLED", false),
		MetricsToken:   strings.TrimSpace(r.str("METRICS_TOKEN", "")),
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
	if raw := r.str("TRUSTED_PROXIES", ""); raw != "" {
		prefixes, err := ParseTrustedProxies(raw)
		if err != nil {
			r.invalid("TRUSTED_PROXIES", err.Error())
		} else {
			srv.TrustedProxies = prefixes
		}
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
		AppEnv:            srv.AppEnv,
		AppPort:           srv.AppPort,
		FrontendOrigin:    srv.FrontendOrigin,
		APIOrigin:         str("API_ORIGIN", srv.FrontendOrigin),
		AppURL:            str("APP_URL", ""),
		DeploymentProfile: strings.TrimSpace(str("DEPLOYMENT_PROFILE", ProfileStandalone)),
		TrustedProxies:    srv.TrustedProxies,
		AutoMigrate:       r.boolean("AUTO_MIGRATE", false),
		DrainDelay:        srv.DrainDelay,
		MetricsEnabled:    srv.MetricsEnabled,
		MetricsToken:      srv.MetricsToken,
		NodeID:            strings.TrimSpace(str("NODE_ID", "")),
		PodName:           strings.TrimSpace(str("POD_NAME", "")),
		PodNamespace:      strings.TrimSpace(str("POD_NAMESPACE", "")),
		DatabaseURL:       str("DATABASE_URL", ""),
		TestDatabaseURL:   str("TEST_DATABASE_URL", ""),
		RedisAddr:         redis.Addr,
		RedisPassword:     redis.Password,
		RedisDB:           redis.DB,
		JWTSecret:         str("JWT_SECRET", ""),
		JWTAccessTTL:      duration("JWT_ACCESS_TTL", 15*time.Minute),
		JWTRefreshTTL:     duration("JWT_REFRESH_TTL", 168*time.Hour),

		StorageDriver:            str("STORAGE_DRIVER", storage.DriverLocal),
		StorageLocalDir:          str("STORAGE_LOCAL_DIR", "./data/uploads"),
		StorageSigningSecret:     str("STORAGE_SIGNING_SECRET", ""),
		StorageS3Endpoint:        str("S3_ENDPOINT", ""),
		StorageS3Region:          str("S3_REGION", storage.DefaultS3Region),
		StorageS3Bucket:          str("S3_BUCKET", ""),
		StorageS3AccessKeyID:     str("S3_ACCESS_KEY_ID", ""),
		StorageS3SecretAccessKey: str("S3_SECRET_ACCESS_KEY", ""),
		StorageS3Prefix:          str("S3_PREFIX", ""),
		StorageS3ForcePathStyle:  r.boolean("S3_FORCE_PATH_STYLE", false),

		RateLimitLoginPerMinute: integer("RATE_LIMIT_LOGIN_PER_MINUTE", 20),
		RateLimitEnrolPerMinute: integer("RATE_LIMIT_ENROL_PER_MINUTE", 15),

		WorkerEnabled:         r.boolean("WORKER_ENABLED", true),
		WorkerConcurrency:     integer("WORKER_CONCURRENCY", 4),
		OrphanCleanupGrace:    duration("ORPHAN_CLEANUP_GRACE", 24*time.Hour),
		OrphanCleanupInterval: duration("ORPHAN_CLEANUP_INTERVAL", time.Hour),
	}

	if cfg.AppURL != "" && !isHTTPURL(cfg.AppURL) {
		invalid("APP_URL", "must be an http or https address")
	}
	// The default is checked as FRONTEND_ORIGIN.
	if cfg.APIOrigin != srv.FrontendOrigin && !isOrigin(cfg.APIOrigin) {
		invalid("API_ORIGIN", "must be a single origin such as https://api.example.com")
	}
	switch cfg.DeploymentProfile {
	case ProfileStandalone, ProfileLoadBalancer, ProfileKubernetes:
	default:
		invalid("DEPLOYMENT_PROFILE", "must be standalone, load_balancer or kubernetes")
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
	if cfg.WorkerConcurrency < 1 {
		invalid("WORKER_CONCURRENCY", "must be at least 1")
	}
	if cfg.OrphanCleanupGrace < 0 {
		invalid("ORPHAN_CLEANUP_GRACE", "must not be negative")
	}
	if cfg.OrphanCleanupInterval < time.Second {
		invalid("ORPHAN_CLEANUP_INTERVAL", "must be at least 1s")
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
			invalid("S3_BUCKET", "is required for the s3 driver")
		}
		if cfg.StorageS3AccessKeyID == "" {
			invalid("S3_ACCESS_KEY_ID", "is required for the s3 driver")
		}
		if cfg.StorageS3SecretAccessKey == "" {
			invalid("S3_SECRET_ACCESS_KEY", "is required for the s3 driver")
		}
		if cfg.StorageS3Endpoint != "" {
			endpoint, err := storage.ValidateS3Endpoint(cfg.StorageS3Endpoint)
			if err != nil {
				invalid("S3_ENDPOINT", "must be an http or https address")
			} else {
				cfg.StorageS3Endpoint = endpoint
			}
		}
		if cfg.StorageS3Prefix != "" {
			prefix, err := storage.NormalizePrefix(cfg.StorageS3Prefix)
			if err != nil {
				invalid("S3_PREFIX", "must contain slash-separated segments without traversal")
			} else {
				cfg.StorageS3Prefix = prefix
			}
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

// ParseTrustedProxies parses a comma-separated list of IP addresses or CIDRs
// (for example "127.0.0.1/32,::1/128,10.0.0.0/8"). Bare IP addresses without a
// prefix length are normalized to /32 (IPv4) or /128 (IPv6).
func ParseTrustedProxies(raw string) ([]netip.Prefix, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, nil
	}
	parts := strings.Split(trimmed, ",")
	prefixes := make([]netip.Prefix, 0, len(parts))
	for _, part := range parts {
		item := strings.TrimSpace(part)
		if item == "" {
			return nil, errors.New("must not contain empty entries in comma-separated list")
		}
		prefix, err := parseTrustedProxyEntry(item)
		if err != nil {
			return nil, err
		}
		prefixes = append(prefixes, prefix)
	}
	return prefixes, nil
}

func parseTrustedProxyEntry(item string) (netip.Prefix, error) {
	if strings.Contains(item, "/") {
		prefix, err := netip.ParsePrefix(item)
		if err != nil || !prefix.IsValid() || prefix.Addr().Zone() != "" {
			return netip.Prefix{}, fmt.Errorf("contains invalid CIDR %q", item)
		}
		if prefix.Addr().Is4In6() && prefix.Bits() >= 96 {
			prefix = netip.PrefixFrom(prefix.Addr().Unmap(), prefix.Bits()-96)
		}
		return prefix.Masked(), nil
	}
	addr, err := netip.ParseAddr(item)
	if err != nil || !addr.IsValid() || addr.Zone() != "" {
		return netip.Prefix{}, fmt.Errorf("contains invalid IP %q", item)
	}
	addr = addr.Unmap()
	return netip.PrefixFrom(addr, addr.BitLen()), nil
}
