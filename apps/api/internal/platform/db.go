package platform

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DB is the shared Postgres pool. Repositories take it (or a pgx.Tx) and
// pass it to sqlc's generated queries.
type DB struct {
	*pgxpool.Pool
}

// OpenDB creates the pool and waits up to cfg.DBConnectWithin for Postgres
// to accept connections, so the app survives starting before the database.
func OpenDB(ctx context.Context, cfg Config) (*DB, error) {
	pcfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	pcfg.MaxConns = cfg.DBMaxConns
	pool, err := pgxpool.NewWithConfig(ctx, pcfg)
	if err != nil {
		return nil, fmt.Errorf("create pool: %w", err)
	}

	deadline := time.Now().Add(cfg.DBConnectWithin)
	wait := 250 * time.Millisecond
	for {
		pingCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		err = pool.Ping(pingCtx)
		cancel()
		if err == nil {
			return &DB{Pool: pool}, nil
		}
		if time.Now().Add(wait).After(deadline) || ctx.Err() != nil {
			pool.Close()
			return nil, fmt.Errorf("postgres at %s not reachable after %s: %w",
				RedactURL(cfg.DatabaseURL), cfg.DBConnectWithin, err)
		}
		slog.WarnContext(ctx, "waiting for postgres", "retry_in", wait.String(), "err", err)
		select {
		case <-time.After(wait):
		case <-ctx.Done():
		}
		wait = min(wait*2, 4*time.Second)
	}
}

// InTx runs fn in a transaction. It commits when fn returns nil and rolls
// back otherwise (including on panic). Enqueue jobs with Jobs.InsertTx
// inside fn so the job exists only if the data does.
func (db *DB) InTx(ctx context.Context, fn func(tx pgx.Tx) error) (err error) {
	tx, err := db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() {
		if p := recover(); p != nil {
			_ = tx.Rollback(ctx)
			panic(p)
		}
		if err != nil {
			if rbErr := tx.Rollback(ctx); rbErr != nil && !errors.Is(rbErr, pgx.ErrTxClosed) {
				err = errors.Join(err, fmt.Errorf("rollback: %w", rbErr))
			}
		}
	}()
	if err = fn(tx); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}
