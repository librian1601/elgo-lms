package db

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
)

// fakeTx records the outcome of a transaction. Unused pgx.Tx methods panic.
type fakeTx struct {
	pgx.Tx
	commitErr  error
	committed  bool
	rolledBack bool
	// rollbackCtxErr is the state of the context passed to Rollback.
	rollbackCtxErr error
}

func (f *fakeTx) Commit(context.Context) error {
	f.committed = f.commitErr == nil
	return f.commitErr
}

func (f *fakeTx) Rollback(ctx context.Context) error {
	f.rolledBack = true
	f.rollbackCtxErr = ctx.Err()
	return nil
}

type fakeBeginner struct {
	tx  *fakeTx
	err error
}

func (f fakeBeginner) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) {
	return f.tx, f.err
}

func TestWithTx(t *testing.T) {
	t.Parallel()

	errBegin := errors.New("begin failed")
	errFn := errors.New("fn failed")
	errCommit := errors.New("commit failed")

	tests := []struct {
		name         string
		beginErr     error
		fnErr        error
		commitErr    error
		wantErr      error
		wantCommit   bool
		wantRollback bool
	}{
		{name: "commits on success", wantCommit: true},
		{name: "begin error", beginErr: errBegin, wantErr: errBegin},
		{name: "rolls back on fn error", fnErr: errFn, wantErr: errFn, wantRollback: true},
		{name: "surfaces commit error", commitErr: errCommit, wantErr: errCommit, wantRollback: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			tx := &fakeTx{commitErr: tt.commitErr}
			err := WithTx(context.Background(), fakeBeginner{tx: tx, err: tt.beginErr}, func(pgx.Tx) error {
				return tt.fnErr
			})

			if !errors.Is(err, tt.wantErr) {
				t.Errorf("err = %v, want %v", err, tt.wantErr)
			}
			if tx.committed != tt.wantCommit || tx.rolledBack != tt.wantRollback {
				t.Errorf("committed = %t, rolledBack = %t", tx.committed, tx.rolledBack)
			}
		})
	}
}

func TestWithTxRollsBackOnPanic(t *testing.T) {
	t.Parallel()

	tx := &fakeTx{}
	defer func() {
		if recover() == nil {
			t.Error("panic was swallowed")
		}
		if !tx.rolledBack || tx.committed {
			t.Errorf("committed = %t, rolledBack = %t", tx.committed, tx.rolledBack)
		}
	}()

	err := WithTx(context.Background(), fakeBeginner{tx: tx}, func(pgx.Tx) error { panic("boom") })
	t.Errorf("WithTx returned %v, want panic", err)
}

func TestWithTxRollsBackAfterCancel(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	tx := &fakeTx{}
	err := WithTx(ctx, fakeBeginner{tx: tx}, func(pgx.Tx) error {
		cancel()
		return ctx.Err()
	})

	if !errors.Is(err, context.Canceled) {
		t.Errorf("err = %v, want context.Canceled", err)
	}
	if !tx.rolledBack || tx.rollbackCtxErr != nil {
		t.Errorf("rolledBack = %t with ctx error %v", tx.rolledBack, tx.rollbackCtxErr)
	}
}
