package installer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"

	"github.com/librian1601/elgo-lms/backend/sql/migrations"
)

// MigrationEntry describes one embedded SQL migration's current state.
type MigrationEntry struct {
	Version   int64
	Source    string
	State     string
	AppliedAt time.Time
}

// Migrate applies the embedded migrations that the database of pool lacks, as
// `make migrate-up` does from disk. A PostgreSQL session lock keeps servers
// that share the database from migrating it at the same time.
func Migrate(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger) (err error) {
	_, err = MigrateUp(ctx, pool, logger)
	return err
}

// MigrateUp applies all pending embedded SQL migrations under a PostgreSQL
// session lock and returns the number of migrations applied.
func MigrateUp(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger) (applied int, err error) {
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return 0, fmt.Errorf("installer.MigrateUp: %w", err)
	}
	// Closing it leaves the pool open.
	sqlDB := stdlib.OpenDBFromPool(pool)
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS,
		goose.WithSessionLocker(locker), goose.WithDisableGlobalRegistry(true))
	if err != nil {
		return 0, errors.Join(fmt.Errorf("installer.MigrateUp: %w", err), sqlDB.Close())
	}
	defer func() {
		if closeErr := provider.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("installer.MigrateUp: close: %w", closeErr))
		}
	}()

	results, err := provider.Up(ctx)
	if err != nil {
		return 0, fmt.Errorf("installer.MigrateUp: %w", err)
	}
	if logger != nil {
		logger.InfoContext(ctx, "database migrated", slog.Int("applied", len(results)))
	}
	return len(results), nil
}

// MigrationStatus inspects the applied/pending state of every embedded SQL
// migration against pool without modifying the schema.
func MigrationStatus(ctx context.Context, pool *pgxpool.Pool) (entries []MigrationEntry, err error) {
	sqlDB := stdlib.OpenDBFromPool(pool)
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS,
		goose.WithDisableGlobalRegistry(true))
	if err != nil {
		return nil, errors.Join(fmt.Errorf("installer.MigrationStatus: %w", err), sqlDB.Close())
	}
	defer func() {
		if closeErr := provider.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("installer.MigrationStatus: close: %w", closeErr))
		}
	}()

	statuses, err := provider.Status(ctx)
	if err != nil {
		return nil, fmt.Errorf("installer.MigrationStatus: %w", err)
	}
	entries = make([]MigrationEntry, len(statuses))
	for i, s := range statuses {
		entries[i] = MigrationEntry{
			Version:   s.Source.Version,
			Source:    s.Source.Path,
			State:     string(s.State),
			AppliedAt: s.AppliedAt,
		}
	}
	return entries, nil
}
