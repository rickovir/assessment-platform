package platform

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strconv"
	"strings"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/pgx/v5" // registers pgx5://
	"github.com/golang-migrate/migrate/v4/source/iofs"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"

	dbfiles "github.com/assessment-platform/api/db"
)

// riverMigrateLockID serialises River's own migrations when two deploys run
// `app migrate up` at once. golang-migrate takes its own advisory lock.
const riverMigrateLockID int64 = 0x41_50_52_49_56_45_52 // "APRIVER"

const migrateUsage = `usage: app migrate <command>
  up              apply River's schema, then every pending module migration
  down [N|all]    roll back N module migrations (default 1), or all of them
  version         print the current module migration version
  force VERSION   mark VERSION as applied and clean, after fixing a failed migration`

// RunMigrate implements `app migrate`.
func RunMigrate(ctx context.Context, cfg Config, args []string, out io.Writer) error {
	if len(args) == 0 {
		return errors.New(migrateUsage)
	}
	db, err := OpenDB(ctx, cfg)
	if err != nil {
		return err
	}
	defer db.Close()

	m, err := newMigrator(cfg)
	if err != nil {
		return err
	}
	defer func() { _, _ = m.Close() }()

	switch cmd := args[0]; cmd {
	case "up":
		if err := migrateRiver(ctx, db, out); err != nil {
			return err
		}
		if err := explainDirty(m.Up()); err != nil && !errors.Is(err, migrate.ErrNoChange) {
			return fmt.Errorf("module migrations up: %w", err)
		}
	case "down":
		switch {
		case len(args) > 1 && args[1] == "all":
			err = m.Down()
		default:
			n := 1
			if len(args) > 1 {
				if n, err = strconv.Atoi(args[1]); err != nil || n < 1 {
					return fmt.Errorf("down takes a positive number or \"all\", got %q", args[1])
				}
			}
			err = m.Steps(-n)
		}
		if err := explainDirty(err); err != nil && !errors.Is(err, migrate.ErrNoChange) {
			return fmt.Errorf("module migrations down: %w", err)
		}
	case "version":
		// handled below
	case "force":
		if len(args) < 2 {
			return errors.New("force needs a VERSION")
		}
		v, err := strconv.Atoi(args[1])
		if err != nil {
			return fmt.Errorf("VERSION must be a number, got %q", args[1])
		}
		if err := m.Force(v); err != nil {
			return fmt.Errorf("force %d: %w", v, err)
		}
	default:
		return fmt.Errorf("unknown migrate command %q\n%s", cmd, migrateUsage)
	}

	v, dirty, err := m.Version()
	switch {
	case errors.Is(err, migrate.ErrNilVersion):
		fmt.Fprintln(out, "module migrations: none applied")
	case err != nil:
		return fmt.Errorf("read version: %w", err)
	default:
		fmt.Fprintf(out, "module migrations: version %d dirty=%t\n", v, dirty)
	}
	return nil
}

func newMigrator(cfg Config) (*migrate.Migrate, error) {
	src, err := iofs.New(dbfiles.Migrations, "migrations")
	if err != nil {
		return nil, fmt.Errorf("load embedded migrations: %w", err)
	}
	m, err := migrate.NewWithSourceInstance("iofs", src, pgx5URL(cfg.DatabaseURL))
	if err != nil {
		return nil, fmt.Errorf("open migrator: %w", err)
	}
	m.Log = migrateLogger{}
	return m, nil
}

func migrateRiver(ctx context.Context, db *DB, out io.Writer) error {
	conn, err := db.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("acquire conn: %w", err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "SELECT pg_advisory_lock($1)", riverMigrateLockID); err != nil {
		return fmt.Errorf("lock river migrations: %w", err)
	}
	defer func() { _, _ = conn.Exec(context.Background(), "SELECT pg_advisory_unlock($1)", riverMigrateLockID) }()

	migrator, err := rivermigrate.New(riverpgxv5.New(db.Pool), nil)
	if err != nil {
		return fmt.Errorf("create river migrator: %w", err)
	}
	res, err := migrator.Migrate(ctx, rivermigrate.DirectionUp, nil)
	if err != nil {
		return fmt.Errorf("river migrations up: %w", err)
	}
	fmt.Fprintf(out, "river migrations: %d applied\n", len(res.Versions))
	return nil
}

// pgx5URL turns postgres:// into golang-migrate's pgx5:// scheme.
func pgx5URL(u string) string {
	for _, p := range []string{"postgresql://", "postgres://"} {
		if strings.HasPrefix(u, p) {
			return "pgx5://" + strings.TrimPrefix(u, p)
		}
	}
	return u
}

func explainDirty(err error) error {
	var dirty migrate.ErrDirty
	if errors.As(err, &dirty) {
		return fmt.Errorf("database is dirty at version %d: fix the failed migration, check what it applied, "+
			"then run `app migrate force <last good version>` and retry: %w", dirty.Version, err)
	}
	return err
}

type migrateLogger struct{}

func (migrateLogger) Printf(format string, v ...any) {
	slog.Info(strings.TrimSpace(fmt.Sprintf(format, v...)))
}
func (migrateLogger) Verbose() bool { return false }
