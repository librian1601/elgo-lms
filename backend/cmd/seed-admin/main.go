// Command seed-admin creates the initial system_admin account of a development
// environment. Running it again changes nothing.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/librian1601/elgo-lms/backend/internal/modules/iam"
	"github.com/librian1601/elgo-lms/backend/internal/platform/config"
	"github.com/librian1601/elgo-lms/backend/internal/platform/db"
	"github.com/librian1601/elgo-lms/backend/internal/platform/eventbus"
	"github.com/librian1601/elgo-lms/backend/internal/platform/rbac"
	"github.com/librian1601/elgo-lms/backend/internal/platform/redis"
)

const (
	defaultEmail = "admin@elgo.local"
	// defaultPassword is public, so it is only accepted for a local database.
	defaultPassword = "elgo-dev-admin" // #nosec G101 -- documented development default
	timeout         = 30 * time.Second
	closeTimeout    = 5 * time.Second
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("seed-admin failed", slog.Any("error", err))
		os.Exit(1)
	}
}

func run(logger *slog.Logger) (err error) {
	signalCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(signalCtx, timeout)
	defer cancel()

	cfg, err := config.Load(".env", "../.env")
	if err != nil {
		return err
	}
	if cfg.AppEnv == config.EnvProduction {
		return errors.New("refusing to seed a development admin in production")
	}

	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	email := envOr("SEED_ADMIN_EMAIL", defaultEmail)
	password := envOr("SEED_ADMIN_PASSWORD", defaultPassword)
	if password == defaultPassword && !isLocal(pool.Config().ConnConfig.Host) {
		return errors.New("SEED_ADMIN_PASSWORD is required for a database that is not local")
	}

	redisClient := redis.New(redis.Options{Addr: cfg.RedisAddr, Password: cfg.RedisPassword, DB: cfg.RedisDB})
	defer func() { err = errors.Join(err, redisClient.Close()) }()

	bus := eventbus.New(logger)
	defer func() {
		closeCtx, cancelClose := context.WithTimeout(context.WithoutCancel(ctx), closeTimeout)
		defer cancelClose()
		err = errors.Join(err, bus.Close(closeCtx))
	}()

	repository := iam.NewRepository(pool)
	checker := rbac.NewChecker(repository, rbac.NewRedisCache(redisClient), nil, logger)
	service, err := iam.NewService(ctx, repository, checker, bus, nil,
		iam.NewTokenIssuer(cfg.JWTSecret, cfg.JWTAccessTTL), cfg.JWTRefreshTTL, logger)
	if err != nil {
		return err
	}

	result, err := service.EnsureAdmin(ctx, iam.NewUser{
		Email:     email,
		Username:  envOr("SEED_ADMIN_USERNAME", "admin"),
		FirstName: "System",
		LastName:  "Administrator",
		Password:  password,
	})
	if err != nil {
		return fmt.Errorf("%w (is the username taken, or the email used by a deleted account?)", err)
	}

	logger.Info("system admin ready",
		slog.String("email", email),
		slog.Bool("created", result.Created),
		slog.Bool("role_granted", result.RoleGranted),
		slog.Bool("active", result.Active))
	switch {
	case !result.Created:
		logger.Info("account already existed; its password was not changed")
	case password == defaultPassword:
		logger.Warn("using the default development password", slog.String("password", defaultPassword))
	}
	return nil
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

// isLocal reports whether a PostgreSQL host is on this machine.
func isLocal(host string) bool {
	if host == "localhost" || strings.HasPrefix(host, "/") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
