package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Connection opens a database when it is first needed, and tries again after a
// failure, so the app works without it and recovers once the cause is gone.
type Connection struct {
	path string
	// deviceID is that of this PC.
	deviceID string

	// using is held for reading by Use, and for writing while the database is replaced. It goes before mu.
	using sync.RWMutex
	// mu is held while opening on purpose: only one caller may migrate the file.
	mu     sync.Mutex
	db     *sql.DB
	wasCut bool
	closed bool
}

// NewConnection returns a connection to the database at path, for the PC with that ID. The
// caller must close it.
func NewConnection(path, deviceID string) *Connection {
	return &Connection{path: path, deviceID: deviceID}
}

// Get returns the open database. It belongs to the Connection: do not close it.
func (c *Connection) Get(ctx context.Context) (*sql.DB, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.closed {
		return nil, sql.ErrConnDone
	}
	if c.db == nil {
		// Closing the database well deletes this file.
		if _, err := os.Stat(c.path + "-wal"); err == nil {
			c.wasCut = true
		}
		if isGone, err := c.isGone(); err != nil {
			return nil, err
		} else if isGone {
			return nil, ErrMissing
		}
		db, err := Open(ctx, c.path, c.deviceID)
		if err != nil {
			return nil, err
		}
		c.db = db
		c.markAsMade()
	}
	return c.db, nil
}

// Use runs something that is quick with the open database, which is not replaced until it ends.
func (c *Connection) Use(ctx context.Context, run func(db *sql.DB)) error {
	if err := c.beginUse(ctx); err != nil {
		return err
	}
	defer c.using.RUnlock()
	db, err := c.Get(ctx)
	if err != nil {
		return err
	}
	run(db)
	return nil
}

// beginUse gives up when ctx does, because replacing a large database takes longer than anybody waits for an answer.
func (c *Connection) beginUse(ctx context.Context) error {
	const lookEvery = 5 * time.Millisecond
	for !c.using.TryRLock() {
		select {
		case <-ctx.Done():
			return fmt.Errorf("%w: %w", ErrBusy, ctx.Err())
		case <-time.After(lookEvery):
		}
	}
	return nil
}

// madeSuffix is that of an empty file beside the database, which tells that there was one here. Without it, a database that is
// gone would look like the first time that the app is opened, and the shop would go on selling with nothing.
const madeSuffix = ".made"

func (c *Connection) isGone() (bool, error) {
	if _, err := os.Stat(c.path); !errors.Is(err, fs.ErrNotExist) {
		return false, nil // If it cannot be read, opening it says why.
	}
	_, err := os.Stat(c.path + madeSuffix)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

func (c *Connection) markAsMade() {
	if err := os.WriteFile(c.path+madeSuffix, nil, 0o600); err != nil {
		slog.Warn("not noted that there is a database", "error", err)
	}
}

// StartOver makes an empty database if the one that there was is gone, because the user wants to go on without it. What is left
// of that one goes to the folder of backups. If there is a database, it stays.
func (c *Connection) StartOver(ctx context.Context) error {
	if err := c.forgetGone(); err != nil {
		return fmt.Errorf("start over: %w", err)
	}
	_, err := c.Get(ctx)
	return err
}

func (c *Connection) forgetGone() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if isGone, err := c.isGone(); err != nil || !isGone {
		return err
	}
	dir, err := makeBackupFolder(c.path)
	if err != nil {
		return err
	}
	if err := moveSides(c.path, filepath.Join(dir, backupNameNow("replaced"))); err != nil {
		return err
	}
	return removeIfThere(c.path + madeSuffix)
}

// IsOpen tells whether Get returns at once, because the database is already open.
func (c *Connection) IsOpen() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.db != nil
}

// WasCut tells whether the last time that the database was open it was not closed, such as because the power went off.
func (c *Connection) WasCut() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.wasCut
}

// DeviceID returns that of this PC.
func (c *Connection) DeviceID() string { return c.deviceID }

// Folder returns the one that has the database.
func (c *Connection) Folder() string { return filepath.Dir(c.path) }

// OpenBeside opens another database of this PC in the same folder, creating it if needed. The caller must close it.
func (c *Connection) OpenBeside(ctx context.Context, name string) (*sql.DB, error) {
	return Open(ctx, filepath.Join(c.Folder(), name), c.deviceID)
}

// BackUp keeps a copy of the database, as it is, in the folder of backups. Its name says why, and only the last ones with that
// reason stay.
func (c *Connection) BackUp(ctx context.Context, reason string) error {
	db, err := c.Get(ctx)
	if err != nil {
		return err
	}
	dir, err := makeBackupFolder(c.path)
	if err != nil {
		return err
	}
	if err := Copy(ctx, db, filepath.Join(dir, backupNameNow(reason))); err != nil {
		return err
	}
	// The new copy is there, so this is no reason to stop.
	if err := deleteOldBackups(dir, "pos-"+reason+"-*.db"); err != nil {
		slog.Warn("old backups not deleted", "reason", reason, "error", err)
	}
	return nil
}

func backupNameNow(reason string) string {
	return "pos-" + reason + time.Now().Format("-20060102-150405.000.db")
}

// ErrReplaced means that another database took the place of the one that was open.
var ErrReplaced = errors.New("the database is not the one that there was")

// Replace puts another database, whose file is in the same folder, in the place of this one. It
// works even if this one cannot be opened. If the other one is from elsewhere, call CheckCopy before.
//
// If the other one was made from what this one had, from is what Get returned then. Replace returns
// ErrReplaced if it is no longer the one in use, such as because somebody restored a copy.
//
// Nobody can use this database meanwhile, and that is when finish runs, if it is not nil. It gets the
// path of this one, to give the other one what it still lacks.
//
// The files that there were go to the folder of backups, and previous is their path there. If
// anything fails, they stay as they were.
func (c *Connection) Replace(ctx context.Context, name string, from *sql.DB, finish func(ctx context.Context, path string) error) (previous string, err error) {
	c.using.Lock()
	defer c.using.Unlock()
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.closed {
		return "", sql.ErrConnDone
	}
	if from != nil && from != c.db {
		return "", ErrReplaced
	}
	dir, err := makeBackupFolder(c.path)
	if err != nil {
		return "", err
	}
	if err := c.close(); err != nil {
		return "", fmt.Errorf("close the database: %w", err)
	}
	if finish != nil {
		if err := finish(ctx, c.path); err != nil {
			return "", fmt.Errorf("finish the other database: %w", err)
		}
	}
	previous = filepath.Join(dir, backupNameNow("replaced"))
	if err := setAside(c.path, previous); err != nil {
		return "", fmt.Errorf("set the database aside: %w", err)
	}
	err = rename(filepath.Join(c.Folder(), name), c.path)
	if err == nil {
		c.db, err = Open(ctx, c.path, c.deviceID)
	}
	if err != nil {
		return "", fmt.Errorf("use the other database: %w", errors.Join(err, bringBack(previous, c.path)))
	}
	c.wasCut = false
	c.markAsMade()
	return previous, nil
}

// Close closes the database. Later calls to Get fail.
func (c *Connection) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.closed = true
	return c.close()
}

// closeTimeout is for what was running to end.
const closeTimeout = 10 * time.Second

func (c *Connection) close() error {
	if c.db == nil {
		return nil
	}
	db := c.db
	c.db = nil
	if err := db.Close(); err != nil {
		return err
	}
	// What is running, such as another PC that sends its changes, keeps the file open until it ends. Windows would not let
	// move it.
	for start := time.Now(); db.Stats().OpenConnections > 0; time.Sleep(5 * time.Millisecond) {
		if time.Since(start) > closeTimeout {
			return errors.New("the database is still in use")
		}
	}
	return nil
}
