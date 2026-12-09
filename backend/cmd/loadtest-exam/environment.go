package main

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/librian1601/elgo-lms/backend/internal/platform/config"
	"github.com/librian1601/elgo-lms/backend/internal/platform/redis"
)

const (
	// loadtestSuffix marks the databases this tool creates and drops. No other
	// database is ever written to.
	loadtestSuffix = "_loadtest"
	// applicationName tags the connections of this tool, so that the resource
	// monitor counts only the server's.
	applicationName = "elgo-loadtest"
)

// redisPrefixes are the key prefixes the server writes: RBAC cache entries and
// realtime tickets. Only keys with these prefixes are ever deleted.
var redisPrefixes = []string{"rbac:", "elgo:"}

var databaseName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

// environment is the isolated database and Redis database of one run.
type environment struct {
	// URL reaches the load test database; the server gets the same one.
	URL      string
	Name     string
	pool     *pgxpool.Pool
	redis    *redis.Client
	redisDB  int
	maintURL string
	keep     bool
}

// checkTarget refuses any database but a dedicated *_loadtest one, and the
// Redis database of development.
func checkTarget(name string, redisDB int, cfg config.Config) error {
	if !databaseName.MatchString(name) || !strings.HasSuffix(name, loadtestSuffix) {
		return fmt.Errorf("-db-name %q: must be a lower-case name ending in %s, because it is created and dropped",
			name, loadtestSuffix)
	}
	for _, protected := range []string{cfg.DatabaseURL, cfg.TestDatabaseURL} {
		if protected == "" {
			continue
		}
		if other, err := databaseOf(protected); err == nil && other == name {
			return fmt.Errorf("-db-name %q is the database of DATABASE_URL or TEST_DATABASE_URL", name)
		}
	}
	if redisDB == cfg.RedisDB {
		return fmt.Errorf("-redis-db %d is the Redis database of development (REDIS_DB)", redisDB)
	}
	if redisDB < 0 || redisDB > 15 {
		return fmt.Errorf("-redis-db %d: must be between 0 and 15", redisDB)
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

// withDatabase returns rawURL pointing at another database on the same server.
func withDatabase(rawURL, name string) (string, error) {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("parse database url: %w", err)
	}
	parsed.Path = "/" + name
	return parsed.String(), nil
}

// prepareEnvironment creates and migrates a fresh load test database, and
// checks that the Redis database holds nothing but leftovers of this tool.
func prepareEnvironment(ctx context.Context, cfg config.Config, opts options, logf func(string, ...any)) (*environment, error) {
	if err := checkTarget(opts.dbName, opts.redisDB, cfg); err != nil {
		return nil, err
	}
	targetURL, err := withDatabase(cfg.DatabaseURL, opts.dbName)
	if err != nil {
		return nil, err
	}
	maintURL, err := withDatabase(cfg.DatabaseURL, opts.maintenanceDB)
	if err != nil {
		return nil, err
	}
	env := &environment{URL: targetURL, Name: opts.dbName, maintURL: maintURL, redisDB: opts.redisDB, keep: opts.keep}

	if err = env.recreateDatabase(ctx, logf); err != nil {
		return nil, err
	}
	if err = migrate(ctx, opts.goose, opts.migrations, targetURL); err != nil {
		return nil, errors.Join(err, env.dropDatabase(context.WithoutCancel(ctx)))
	}
	if env.pool, err = openPool(ctx, targetURL); err != nil {
		return nil, errors.Join(err, env.dropDatabase(context.WithoutCancel(ctx)))
	}
	env.redis = redis.New(redis.Options{Addr: cfg.RedisAddr, Password: cfg.RedisPassword, DB: opts.redisDB})
	if err = env.claimRedis(ctx, logf); err != nil {
		return nil, errors.Join(err, env.close(context.WithoutCancel(ctx)))
	}
	return env, nil
}

// openPool opens a small pool for the monitor and the checks, tagged so that it
// is not counted as server load.
func openPool(ctx context.Context, rawURL string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(rawURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	cfg.ConnConfig.RuntimeParams["application_name"] = applicationName
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"
	cfg.MaxConns = 4
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("open load test pool: %w", err)
	}
	if err = pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping load test database: %w", err)
	}
	return pool, nil
}

// maintenance runs fn on a connection to the maintenance database.
func (e *environment) maintenance(ctx context.Context, fn func(*pgx.Conn) error) (err error) {
	conn, err := pgx.Connect(ctx, e.maintURL)
	if err != nil {
		return fmt.Errorf("connect to the maintenance database: %w", err)
	}
	defer func() { err = errors.Join(err, conn.Close(context.WithoutCancel(ctx))) }()
	return fn(conn)
}

// recreateDatabase drops a leftover of an interrupted run, which the name
// suffix proves is ours, and creates the database afresh.
func (e *environment) recreateDatabase(ctx context.Context, logf func(string, ...any)) error {
	return e.maintenance(ctx, func(conn *pgx.Conn) error {
		var exists bool
		if err := conn.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", e.Name).
			Scan(&exists); err != nil {
			return fmt.Errorf("look up database %s: %w", e.Name, err)
		}
		ident := pgx.Identifier{e.Name}.Sanitize()
		if exists {
			logf("dropping %s left over by an interrupted run", e.Name)
			if _, err := conn.Exec(ctx, "DROP DATABASE "+ident+" WITH (FORCE)"); err != nil {
				return fmt.Errorf("drop leftover database %s: %w", e.Name, err)
			}
		}
		if _, err := conn.Exec(ctx, "CREATE DATABASE "+ident); err != nil {
			return fmt.Errorf("create database %s: %w", e.Name, err)
		}
		return nil
	})
}

func (e *environment) dropDatabase(ctx context.Context) error {
	return e.maintenance(ctx, func(conn *pgx.Conn) error {
		if _, err := conn.Exec(ctx, "DROP DATABASE IF EXISTS "+pgx.Identifier{e.Name}.Sanitize()+" WITH (FORCE)"); err != nil {
			return fmt.Errorf("drop database %s: %w", e.Name, err)
		}
		return nil
	})
}

// migrate applies every migration with goose, as make migrate-up does.
func migrate(ctx context.Context, goose, dir, targetURL string) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, goose, "-dir", dir, "postgres", targetURL, "up") // #nosec G204 -- operator-chosen goose binary and paths
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("goose up: %w\n%s", err, output)
	}
	return nil
}

// claimRedis checks that the Redis database is empty but for keys this tool's
// server writes, and removes those.
func (e *environment) claimRedis(ctx context.Context, logf func(string, ...any)) error {
	if err := e.redis.HealthCheck(ctx); err != nil {
		return err
	}
	foreign, err := e.redisKeys(ctx, func(key string) bool { return !hasRedisPrefix(key) })
	if err != nil {
		return err
	}
	if len(foreign) > 0 {
		return fmt.Errorf("redis database %d holds keys this tool did not write (such as %q); choose another -redis-db",
			e.redisDB, foreign[0])
	}
	removed, err := e.clearRedis(ctx)
	if removed > 0 {
		logf("removed %d redis keys left over by an interrupted run", removed)
	}
	return err
}

func hasRedisPrefix(key string) bool {
	for _, prefix := range redisPrefixes {
		if strings.HasPrefix(key, prefix) {
			return true
		}
	}
	return false
}

func (e *environment) redisKeys(ctx context.Context, keep func(string) bool) ([]string, error) {
	var keys []string
	iter := e.redis.Scan(ctx, 0, "*", 1000).Iterator()
	for key := range iter.Vals(ctx) {
		if keep(key) {
			keys = append(keys, key)
		}
	}
	if err := iter.Err(); err != nil {
		return nil, fmt.Errorf("scan redis database %d: %w", e.redisDB, err)
	}
	return keys, nil
}

// clearRedis deletes the keys of the server under test.
func (e *environment) clearRedis(ctx context.Context) (int, error) {
	keys, err := e.redisKeys(ctx, hasRedisPrefix)
	if err != nil || len(keys) == 0 {
		return 0, err
	}
	for start := 0; start < len(keys); start += 500 {
		batch := keys[start:min(start+500, len(keys))]
		if err = e.redis.Unlink(ctx, batch...).Err(); err != nil {
			return start, fmt.Errorf("delete redis keys: %w", err)
		}
	}
	return len(keys), nil
}

// close releases the connections and, unless -keep is set, removes the
// database and the Redis keys of the run.
func (e *environment) close(ctx context.Context) error {
	var errs []error
	if e.pool != nil {
		e.pool.Close()
	}
	if e.redis != nil {
		if !e.keep {
			if _, err := e.clearRedis(ctx); err != nil {
				errs = append(errs, err)
			}
		}
		errs = append(errs, e.redis.Close())
	}
	if !e.keep {
		errs = append(errs, e.dropDatabase(ctx))
	}
	return errors.Join(errs...)
}

// leftovers reports what a run left behind after close, for the report.
func (e *environment) leftovers(ctx context.Context, cfg config.Config) (databaseExists bool, redisKeys int64, err error) {
	err = e.maintenance(ctx, func(conn *pgx.Conn) error {
		return conn.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", e.Name).
			Scan(&databaseExists)
	})
	if err != nil {
		return false, 0, err
	}
	client := redis.New(redis.Options{Addr: cfg.RedisAddr, Password: cfg.RedisPassword, DB: e.redisDB})
	defer func() { err = errors.Join(err, client.Close()) }()
	redisKeys, err = client.DBSize(ctx).Result()
	if err != nil {
		return databaseExists, 0, fmt.Errorf("count redis keys: %w", err)
	}
	return databaseExists, redisKeys, nil
}
