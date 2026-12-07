// Package db owns the PostgreSQL connection pool and transaction handling.
package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	connectTimeout  = 5 * time.Second
	rollbackTimeout = 5 * time.Second
)

// Open creates a connection pool. Connections are established lazily, so an
// unreachable server is not an error here; use Ping to check connectivity.
func Open(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("db.Open: parse config: %w", err)
	}
	if cfg.ConnConfig.ConnectTimeout == 0 {
		cfg.ConnConfig.ConnectTimeout = connectTimeout
	}
	// Evaluate date functions in UTC regardless of the server's default zone.
	cfg.ConnConfig.RuntimeParams["timezone"] = "UTC"
	cfg.AfterConnect = scanTimestamptzAsUTC

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("db.Open: create pool: %w", err)
	}
	return pool, nil
}

// scanTimestamptzAsUTC overrides pgx, which otherwise decodes timestamptz into
// the local zone of this process.
func scanTimestamptzAsUTC(_ context.Context, conn *pgx.Conn) error {
	conn.TypeMap().RegisterType(&pgtype.Type{
		Name:  "timestamptz",
		OID:   pgtype.TimestamptzOID,
		Codec: &pgtype.TimestamptzCodec{ScanLocation: time.UTC},
	})
	return nil
}

// Ping verifies that a connection to the database can be used.
func Ping(ctx context.Context, pool *pgxpool.Pool) error {
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("db.Ping: %w", err)
	}
	return nil
}

// TxBeginner starts transactions. *pgxpool.Pool satisfies it.
type TxBeginner interface {
	BeginTx(ctx context.Context, opts pgx.TxOptions) (pgx.Tx, error)
}

// WithTx runs fn inside a transaction. It commits when fn returns nil and rolls
// back when fn returns an error or panics. A nil result means the commit
// succeeded, so it is safe to publish domain events afterwards.
func WithTx(ctx context.Context, beginner TxBeginner, fn func(tx pgx.Tx) error) (err error) {
	tx, err := beginner.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return fmt.Errorf("db.WithTx: begin: %w", err)
	}

	committed := false
	defer func() {
		if committed {
			return
		}
		// Roll back even if ctx is already cancelled.
		rollbackCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), rollbackTimeout)
		defer cancel()
		if rbErr := tx.Rollback(rollbackCtx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
			err = errors.Join(err, fmt.Errorf("db.WithTx: rollback: %w", rbErr))
		}
	}()

	if err := fn(tx); err != nil {
		return fmt.Errorf("db.WithTx: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("db.WithTx: commit: %w", err)
	}
	committed = true
	return nil
}
