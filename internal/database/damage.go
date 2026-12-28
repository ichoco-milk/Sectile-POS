package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

var (
	// ErrDamaged means that the file has something that is not as it was written.
	ErrDamaged = errors.New("the database is damaged")
	// ErrUnusable means that a file is not a copy of a POS database, or that it is damaged.
	ErrUnusable = errors.New("the file is not a whole copy of a POS database")
	// ErrMissing means that the file of a database that there was is gone, such as because an antivirus took it.
	ErrMissing = errors.New("the file of the database is gone")
	// ErrBusy means that the database is being replaced, such as by a repair.
	ErrBusy = errors.New("the database is being replaced")
	// ErrNewer means that a newer version of the app made the file.
	ErrNewer = errors.New("the file is of a newer version of the app")
)

// IsDamaged tells whether something failed because the file of a database is damaged, or because the disk cannot read a
// part of it.
func IsDamaged(err error) bool {
	if errors.Is(err, ErrDamaged) {
		return true
	}
	var failure *sqlite.Error
	if !errors.As(err, &failure) {
		return false
	}
	switch failure.Code() {
	case sqlite3.SQLITE_IOERR_READ, sqlite3.SQLITE_IOERR_SHORT_READ, sqlite3.SQLITE_IOERR_DATA, sqlite3.SQLITE_IOERR_CORRUPTFS:
		return true
	}
	primary := failure.Code() & primaryCode
	return primary == sqlite3.SQLITE_CORRUPT || primary == sqlite3.SQLITE_NOTADB
}

// IsFull tells whether something was not saved because there is no room left in the disk.
func IsFull(err error) bool {
	var failure *sqlite.Error
	return errors.As(err, &failure) && failure.Code()&primaryCode == sqlite3.SQLITE_FULL
}

// primaryCode leaves the kind of an error of SQLite, without its details.
const primaryCode = 0xFF

// CheckWhole reads the whole database, and returns ErrDamaged if something in it is damaged. Others can write meanwhile.
func CheckWhole(ctx context.Context, db *sql.DB) error {
	var problem string
	if err := db.QueryRowContext(ctx, "PRAGMA quick_check(1)").Scan(&problem); err != nil {
		return fmt.Errorf("check the database: %w", err)
	}
	if problem != "ok" {
		return fmt.Errorf("%w: %s", ErrDamaged, problem)
	}
	return nil
}
