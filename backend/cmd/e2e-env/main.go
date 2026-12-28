// Command e2e-env prepares and cleans up the isolated PostgreSQL database
// (*_e2e) and Redis database used by Playwright end-to-end tests. It refuses
// to touch development or integration test databases.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/url"
	"os"
	"os/signal"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/librian1601/elgo-lms/backend/internal/platform/config"
	"github.com/librian1601/elgo-lms/backend/internal/platform/redis"
)

const (
	e2eSuffix         = "_e2e"
	defaultDBName     = "elgo_lms_e2e"
	defaultMaintDB    = "postgres"
	defaultE2ERedisDB = 14
	opTimeout         = 30 * time.Second
)

var databaseNamePattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

type resolvedEnv struct {
	DatabaseURL   string `json:"database_url"`
	MaintURL      string `json:"-"`
	DatabaseName  string `json:"database_name"`
	RedisAddr     string `json:"redis_addr"`
	RedisPassword string `json:"redis_password"`
	RedisDB       int    `json:"redis_db"`
}

func main() {
	action := flag.String("action", "", "action to perform: print-env, prepare, or cleanup")
	dbName := flag.String("db-name", envOr("E2E_DB_NAME", defaultDBName), "isolated E2E database name ending in _e2e")
	maintDB := flag.String("maintenance-db", defaultMaintDB, "PostgreSQL maintenance database")
	redisDBFlag := flag.Int("redis-db", envIntOr("E2E_REDIS_DB", defaultE2ERedisDB), "isolated Redis DB index (1..15)")
	flag.Parse()

	if err := run(*action, *dbName, *maintDB, *redisDBFlag); err != nil {
		if _, wErr := fmt.Fprintf(os.Stderr, "e2e-env: %v\n", err); wErr != nil {
			os.Exit(1)
		}
		os.Exit(1)
	}
}

func run(action, dbName, maintDB string, redisDB int) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, opTimeout)
	defer cancel()

	env, err := resolveEnvironment(dbName, maintDB, redisDB)
	if err != nil {
		return err
	}

	switch action {
	case "print-env":
		enc := json.NewEncoder(os.Stdout)
		if err = enc.Encode(env); err != nil {
			return fmt.Errorf("encode env json: %w", err)
		}
		return nil
	case "prepare":
		if err = recreateDatabase(ctx, env.MaintURL, env.DatabaseName); err != nil {
			return err
		}
		return flushRedis(ctx, env.RedisAddr, env.RedisPassword, env.RedisDB)
	case "cleanup":
		dropErr := dropDatabase(ctx, env.MaintURL, env.DatabaseName)
		redisErr := flushRedis(ctx, env.RedisAddr, env.RedisPassword, env.RedisDB)
		return errors.Join(dropErr, redisErr)
	default:
		return fmt.Errorf("invalid -action %q: must be print-env, prepare, or cleanup", action)
	}
}

func resolveEnvironment(dbName, maintDB string, redisDB int) (resolvedEnv, error) {
	cfgEnv, err := config.ReadEnvironment(config.Source{EnvFiles: []string{".env", "../.env"}})
	if err != nil {
		return resolvedEnv{}, fmt.Errorf("read config environment: %w", err)
	}

	// Best-effort read of development/test URLs and Redis settings for safety checks.
	devURL := firstNonEmpty(os.Getenv("DATABASE_URL"), lookupEnvFileValue(cfgEnv, "DATABASE_URL"))
	testURL := firstNonEmpty(os.Getenv("TEST_DATABASE_URL"), lookupEnvFileValue(cfgEnv, "TEST_DATABASE_URL"))
	explicitE2E := strings.TrimSpace(os.Getenv("E2E_DATABASE_URL"))

	redisAddr := "127.0.0.1:6379"
	redisPassword := ""
	devRedisDB := 0
	if r, ok, rErr := cfgEnv.EnvRedis(); rErr == nil && ok {
		redisAddr = r.Addr
		redisPassword = r.Password
		devRedisDB = r.DB
	}
	if override := strings.TrimSpace(os.Getenv("E2E_REDIS_ADDR")); override != "" {
		redisAddr = override
	}

	targetURL, targetName, err := buildTargetURL(explicitE2E, testURL, devURL, dbName)
	if err != nil {
		return resolvedEnv{}, err
	}

	if err = checkTarget(targetName, redisDB, []string{devURL, testURL}, devRedisDB); err != nil {
		return resolvedEnv{}, err
	}

	maintURL, err := withDatabase(targetURL, maintDB)
	if err != nil {
		return resolvedEnv{}, err
	}

	return resolvedEnv{
		DatabaseURL:   targetURL,
		MaintURL:      maintURL,
		DatabaseName:  targetName,
		RedisAddr:     redisAddr,
		RedisPassword: redisPassword,
		RedisDB:       redisDB,
	}, nil
}

func lookupEnvFileValue(env config.Environment, key string) string {
	cfg, err := env.Config()
	if err != nil {
		return ""
	}
	switch key {
	case "DATABASE_URL":
		return cfg.DatabaseURL
	case "TEST_DATABASE_URL":
		return cfg.TestDatabaseURL
	default:
		return ""
	}
}

func buildTargetURL(explicitE2E, testURL, devURL, fallbackName string) (targetURL, name string, err error) {
	if explicitE2E != "" {
		parsedName, pErr := databaseOf(explicitE2E)
		if pErr != nil {
			return "", "", pErr
		}
		return explicitE2E, parsedName, nil
	}
	base := firstNonEmpty(testURL, devURL)
	if base == "" {
		return "", "", errors.New("set E2E_DATABASE_URL, TEST_DATABASE_URL, or DATABASE_URL")
	}
	rewritten, err := withDatabase(base, fallbackName)
	if err != nil {
		return "", "", err
	}
	return rewritten, fallbackName, nil
}

// checkTarget refuses any database except a dedicated *_e2e database and never
// allows colliding with development/test databases or the development Redis DB.
func checkTarget(name string, redisDB int, protectedURLs []string, devRedisDB int) error {
	if !databaseNamePattern.MatchString(name) || !strings.HasSuffix(name, e2eSuffix) {
		return fmt.Errorf("database %q must be a lowercase name ending in %s", name, e2eSuffix)
	}
	for _, reserved := range []string{"elgo_lms_dev", "elgo_lms_test", "postgres", "template0", "template1"} {
		if name == reserved {
			return fmt.Errorf("refusing to target protected database %q", name)
		}
	}
	for _, raw := range protectedURLs {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		other, err := databaseOf(raw)
		if err == nil && other == name {
			return fmt.Errorf("refusing to target database %q because it matches DATABASE_URL or TEST_DATABASE_URL", name)
		}
	}
	if redisDB < 1 || redisDB > 15 {
		return fmt.Errorf("redis db %d must be between 1 and 15", redisDB)
	}
	if redisDB == devRedisDB {
		return fmt.Errorf("redis db %d matches development REDIS_DB", redisDB)
	}
	return nil
}

func databaseOf(rawURL string) (string, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("parse database url: %w", err)
	}
	return strings.TrimPrefix(parsed.Path, "/"), nil
}

func withDatabase(rawURL, name string) (string, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("parse database url: %w", err)
	}
	parsed.Path = "/" + name
	return parsed.String(), nil
}

func withMaintenanceConn(ctx context.Context, maintURL string, fn func(*pgx.Conn) error) (err error) {
	conn, err := pgx.Connect(ctx, maintURL)
	if err != nil {
		return fmt.Errorf("connect maintenance database: %w", err)
	}
	defer func() {
		err = errors.Join(err, conn.Close(context.WithoutCancel(ctx)))
	}()
	return fn(conn)
}

func recreateDatabase(ctx context.Context, maintURL, dbName string) error {
	return withMaintenanceConn(ctx, maintURL, func(conn *pgx.Conn) error {
		ident := pgx.Identifier{dbName}.Sanitize()
		if _, err := conn.Exec(ctx, "DROP DATABASE IF EXISTS "+ident+" WITH (FORCE)"); err != nil {
			return fmt.Errorf("drop database %s: %w", dbName, err)
		}
		if _, err := conn.Exec(ctx, "CREATE DATABASE "+ident); err != nil {
			return fmt.Errorf("create database %s: %w", dbName, err)
		}
		return nil
	})
}

func dropDatabase(ctx context.Context, maintURL, dbName string) error {
	return withMaintenanceConn(ctx, maintURL, func(conn *pgx.Conn) error {
		ident := pgx.Identifier{dbName}.Sanitize()
		if _, err := conn.Exec(ctx, "DROP DATABASE IF EXISTS "+ident+" WITH (FORCE)"); err != nil {
			return fmt.Errorf("drop database %s: %w", dbName, err)
		}
		return nil
	})
}

func flushRedis(ctx context.Context, addr, password string, db int) (err error) {
	client := redis.New(redis.Options{Addr: addr, Password: password, DB: db})
	defer func() {
		err = errors.Join(err, client.Close())
	}()
	if err = client.HealthCheck(ctx); err != nil {
		return fmt.Errorf("ping redis db %d: %w", db, err)
	}
	if err = client.FlushDB(ctx).Err(); err != nil {
		return fmt.Errorf("flush redis db %d: %w", db, err)
	}
	return nil
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func envIntOr(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(raw)
	if err != nil {
		return fallback
	}
	return parsed
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
