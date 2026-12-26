package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// Copy writes a whole copy of the database in a new file, and reads it back to check it.
// Copying the file itself would lose what is still in the -wal.
func Copy(ctx context.Context, db *sql.DB, target string) error {
	version, err := schemaVersion(ctx, db)
	if err != nil {
		return err
	}
	// It has another name until it is known to be good, so that one cut short by a power
	// failure is never taken for a copy.
	partial := target + ".partial"
	if err := os.Remove(partial); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("delete an unfinished copy: %w", err)
	}
	if _, err := db.ExecContext(ctx, "VACUUM INTO ?", partial); err != nil {
		return fmt.Errorf("copy to %s: %w", partial, err)
	}
	copied, err := checkFile(ctx, partial)
	if err != nil {
		return fmt.Errorf("check %s: %w", partial, err)
	}
	if copied != version {
		return fmt.Errorf("check %s: it has schema version %d, want %d", partial, copied, version)
	}
	if err := rename(partial, target); err != nil {
		return fmt.Errorf("finish the copy: %w", err)
	}
	return nil
}

// Shrink changes a copy that nobody else uses, and leaves its file without the room of what is no longer there.
func Shrink(ctx context.Context, path string, change func(db *sql.DB) error) error {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return fmt.Errorf("open %s: %w", path, err)
	}
	err = change(db)
	if err == nil {
		_, err = db.ExecContext(ctx, "VACUUM")
	}
	if err := errors.Join(err, db.Close()); err != nil {
		return fmt.Errorf("shrink %s: %w", path, err)
	}
	if _, err := checkFile(ctx, path); err != nil {
		return fmt.Errorf("check %s: %w", path, err)
	}
	return nil
}

// CheckCopy tells whether a file is a whole copy of a database that this version of the app can use. It
// returns ErrUnusable or ErrNewer if it is not.
func CheckCopy(ctx context.Context, path string) error {
	version, err := checkFile(ctx, path)
	switch {
	case err != nil:
		return fmt.Errorf("%w: %w", ErrUnusable, err)
	case version == 0:
		return fmt.Errorf("%w: it is empty", ErrUnusable)
	case version > SchemaVersion():
		return ErrNewer
	default:
		return nil
	}
}

// checkFile reads a whole file that is not in use, and returns its schema version.
func checkFile(ctx context.Context, path string) (version int, err error) {
	db, err := Read(path)
	if err != nil {
		return 0, err
	}
	defer db.Close()

	version, err = schemaVersion(ctx, db)
	if err != nil {
		return 0, err
	}
	return version, CheckWhole(ctx, db)
}
