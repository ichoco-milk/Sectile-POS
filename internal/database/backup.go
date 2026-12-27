package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"time"
)

const (
	backupFolder = "backups"
	// With zeros, so that sorting the names also sorts the versions.
	backupName    = "pos-v%03d.db"
	backupPattern = "pos-v*.db"
	// keptBackups bounds the folder, since each copy is as large as the data.
	keptBackups = 5
)

// backUp keeps a copy of the database at path, as it is with that schema version, in a folder
// beside it. It is the way back from a migration. The copies against losing this PC are those
// of internal/backup.
func backUp(ctx context.Context, db *sql.DB, path string, version int) error {
	start := time.Now()
	dir, err := makeBackupFolder(path)
	if err != nil {
		return err
	}
	target := filepath.Join(dir, fmt.Sprintf(backupName, version))
	if err := Copy(ctx, db, target); err != nil {
		return err
	}
	slog.Info("database backed up", "path", target, "duration", time.Since(start))

	// The new copy is there, so this is no reason to stop.
	if err := deleteOldBackups(dir, backupPattern); err != nil {
		slog.Warn("old backups not deleted", "error", err)
	}
	return nil
}

// makeBackupFolder returns the folder beside the database at path, creating it if needed.
func makeBackupFolder(path string) (string, error) {
	dir := filepath.Join(filepath.Dir(path), backupFolder)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create the folder of backups: %w", err)
	}
	return dir, nil
}

// deleteOldBackups leaves the newest ones of those whose name matches the pattern.
func deleteOldBackups(dir, pattern string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	var names []string
	for _, entry := range entries {
		if matches, _ := filepath.Match(pattern, entry.Name()); matches {
			names = append(names, entry.Name())
		}
	}
	slices.Sort(names)
	var failures []error
	for _, name := range names[:max(0, len(names)-keptBackups)] {
		failures = append(failures, os.Remove(filepath.Join(dir, name)))
	}
	return errors.Join(failures...)
}
