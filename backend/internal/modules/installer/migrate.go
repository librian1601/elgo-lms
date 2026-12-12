package installer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"

	"github.com/librian1601/elgo-lms/backend/sql/migrations"
)

// Migrate applies the embedded migrations that the database of pool lacks, as
// `make migrate-up` does from disk. A PostgreSQL session lock keeps servers
// that share the database from migrating it at the same time.
func Migrate(ctx context.Context, pool *pgxpool.Pool, logger *slog.Logger) (err error) {
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return fmt.Errorf("installer.Migrate: %w", err)
	}
	// Closing it leaves the pool open.
	sqlDB := stdlib.OpenDBFromPool(pool)
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS,
		goose.WithSessionLocker(locker), goose.WithDisableGlobalRegistry(true))
	if err != nil {
		return errors.Join(fmt.Errorf("installer.Migrate: %w", err), sqlDB.Close())
	}
	defer func() {
		if closeErr := provider.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("installer.Migrate: close: %w", closeErr))
		}
	}()

	results, err := provider.Up(ctx)
	if err != nil {
		return fmt.Errorf("installer.Migrate: %w", err)
	}
	logger.InfoContext(ctx, "database migrated", slog.Int("applied", len(results)))
	return nil
}
