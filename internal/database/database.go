// Package database opens the local SQLite file and keeps its schema up to date.
package database

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"sync"
	"time"

	"github.com/google/uuid"
	"modernc.org/sqlite"
)

const applicationID = 0x504F5331

// Migrations run in file name order, and a file's position is its version. Never
// edit, rename or reorder one that has shipped: add a new file instead.
//
//go:embed migrations/*.sql
var migrationFiles embed.FS

// SchemaVersion returns the one that a database has once it is open.
func SchemaVersion() int {
	// It only fails if the pattern is wrong.
	names, _ := migrationNames()
	return len(names)
}

// Open opens the database at path, creating it if needed, and applies the pending
// migrations, after keeping a copy of the data as it was. The events that are recorded in it
// are of the PC with that ID. The caller owns the returned database and must close it.
func Open(ctx context.Context, path, deviceID string) (*sql.DB, error) {
	if err := registerFunctions(); err != nil {
		return nil, fmt.Errorf("register SQL functions: %w", err)
	}
	// Pragmas go in the DSN so that every pooled connection gets them. Immediate
	// transactions wait for the write lock up front instead of failing midway.
	db, err := sql.Open("sqlite", path+
		"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_txlock=immediate")
	if err != nil {
		return nil, fmt.Errorf("open database %s: %w", path, err)
	}
	if err := prepare(ctx, db, path, deviceID); err != nil {
		return nil, errors.Join(fmt.Errorf("prepare database %s: %w", path, err), db.Close())
	}
	return db, nil
}

// registerFunctions adds to SQLite what the migrations need and it does not have. The driver
// takes each one only once.
var registerFunctions = sync.OnceValue(func() error {
	// In hexadecimal, and NULL for NULL.
	return sqlite.RegisterDeterministicScalarFunction("sha256", 1,
		func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
			switch content := args[0].(type) {
			case nil:
				return nil, nil
			case []byte:
				return fmt.Sprintf("%x", sha256.Sum256(content)), nil
			default:
				return nil, fmt.Errorf("sha256: want a blob, got %T", content)
			}
		})
})

// Read opens a database that nobody is changing, of any version, without changing it. The caller must
// close it.
func Read(path string) (*sql.DB, error) {
	return sql.Open("sqlite", path+"?_pragma=query_only(1)")
}

// Check reports whether the database can be read.
func Check(ctx context.Context, db *sql.DB) error {
	var objects int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM sqlite_schema").Scan(&objects); err != nil {
		return fmt.Errorf("read database: %w", err)
	}
	return nil
}

// prepare leaves the file ready to be used: with the current schema, and with a new run of
// events. If the schema changes, it first keeps a copy, because there is no way back.
func prepare(ctx context.Context, db *sql.DB, path, deviceID string) error {
	names, err := migrationNames()
	if err != nil {
		return err
	}
	version, err := schemaVersion(ctx, db)
	if err != nil {
		return err
	}
	// Version 0 is an empty file.
	if version > 0 && version < len(names) {
		if err := backUp(ctx, db, path, version); err != nil {
			return fmt.Errorf("back up before migrating: %w", err)
		}
	}

	// One transaction covers the version check and every migration, so a second
	// process cannot migrate in between and a failure leaves the file as it was.
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer tx.Rollback()

	if err := migrate(ctx, tx, names); err != nil {
		return err
	}
	if err := startRun(ctx, tx, deviceID); err != nil {
		return fmt.Errorf("start a run of events: %w", err)
	}
	return tx.Commit()
}

func migrationNames() ([]string, error) {
	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		return nil, fmt.Errorf("list migrations: %w", err)
	}
	return names, nil
}

func migrate(ctx context.Context, tx *sql.Tx, names []string) error {
	version, err := schemaVersion(ctx, tx)
	if err != nil {
		return err
	}
	if version > len(names) {
		return fmt.Errorf("%w: its schema version is %d, and this one supports %d", ErrNewer, version, len(names))
	}

	for i, name := range names[version:] {
		script, err := migrationFiles.ReadFile(name)
		if err != nil {
			return fmt.Errorf("read %s: %w", name, err)
		}
		if _, err := tx.ExecContext(ctx, string(script)); err != nil {
			return fmt.Errorf("apply %s: %w", name, err)
		}
		// PRAGMA does not accept bound parameters; the value is our own integer.
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", version+i+1)); err != nil {
			return fmt.Errorf("record %s: %w", name, err)
		}
	}
	return nil
}

// startRun begins the run of the events that will be written until the database is closed.
// Each opening has its own, because the file may be an old copy that somebody restored: with
// the last run it would number new events like those that came after the copy.
func startRun(ctx context.Context, tx *sql.Tx, deviceID string) error {
	// Those without a PC are from before there were others, so they are of this one.
	_, err := tx.ExecContext(ctx, `
		UPDATE runs SET is_current = 0, device_id = coalesce(device_id, ?)
		WHERE is_current = 1 OR device_id IS NULL`, deviceID)
	if err != nil {
		return err
	}
	// The last one is of no use if nothing happened in it.
	_, err = tx.ExecContext(ctx, "DELETE FROM runs WHERE NOT EXISTS (SELECT 1 FROM events WHERE run_id = runs.id)")
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO runs (id, device_id, started_at, is_current) VALUES (?, ?, ?, 1)",
		uuid.NewString(), deviceID, time.Now().UnixMilli())
	return err
}

type queryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// schemaVersion returns 0 for an empty file and fails if the file belongs to
// another program.
func schemaVersion(ctx context.Context, db queryer) (int, error) {
	var id, version, objects int
	err := db.QueryRowContext(ctx, `
		SELECT (SELECT application_id FROM pragma_application_id),
		       (SELECT user_version FROM pragma_user_version),
		       (SELECT count(*) FROM sqlite_schema)`).Scan(&id, &version, &objects)
	if err != nil {
		return 0, fmt.Errorf("read schema version: %w", err)
	}
	isEmpty := id == 0 && version == 0 && objects == 0
	if !isEmpty && id != applicationID {
		return 0, fmt.Errorf("%w: it is not of the POS", ErrDamaged)
	}
	return version, nil
}
