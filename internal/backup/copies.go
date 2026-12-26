package backup

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"pos/internal/database"
	"pos/internal/photos"
	"pos/internal/store"
)

// keptDays bounds the folder, since each copy is as large as the data.
const keptDays = 14

// Copy is a file with all the data that there was in a PC, but the photos, which are beside it. Those from before December 2026
// have them inside.
type Copy struct {
	Name string
	// PC is the name of the one that made it.
	PC     string
	MadeAt time.Time
	Bytes  int64
}

// The name of a copy, such as pos-CAJA1-2026-12-25-140532.db.
var namePattern = regexp.MustCompile(`^pos-(.+)-(\d{4}-\d{2}-\d{2}-\d{6})\.db$`)

const nameTime = "2006-01-02-150405"

// freeName returns the name for a new copy, with a later second if there is already one with it.
// A copy is never written over, because it may have what this one does not.
func (k *Keeper) freeName(folder string, now time.Time) (name string, madeAt time.Time) {
	for madeAt = now; ; madeAt = madeAt.Add(time.Second) {
		name = fmt.Sprintf("pos-%s-%s.db", k.pc, madeAt.Format(nameTime))
		if _, err := os.Stat(filepath.Join(folder, name)); err != nil {
			return name, madeAt
		}
	}
}

// readName returns false for the name of any other file.
func readName(name string) (pc string, madeAt time.Time, ok bool) {
	parts := namePattern.FindStringSubmatch(name)
	if parts == nil {
		return "", time.Time{}, false
	}
	madeAt, err := time.ParseInLocation(nameTime, parts[2], time.Local)
	return parts[1], madeAt, err == nil
}

// pcName returns the name of this PC, with only what can be in that of a file.
func pcName() string {
	name, err := os.Hostname()
	if err != nil || name == "" {
		return "pc"
	}
	return strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' {
			return r
		}
		return '_'
	}, name)
}

// List returns the copies that are in a folder, of any PC, with the newest first.
func List(folder string) ([]Copy, error) {
	entries, err := os.ReadDir(folder)
	if errors.Is(err, fs.ErrNotExist) || !filepath.IsAbs(folder) {
		return nil, ErrFolderNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("list the copies: %w", err)
	}
	var copies []Copy
	for _, entry := range entries {
		pc, madeAt, ok := readName(entry.Name())
		if !ok {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return nil, fmt.Errorf("list the copies: %w", err)
		}
		copies = append(copies, Copy{Name: entry.Name(), PC: pc, MadeAt: madeAt, Bytes: info.Size()})
	}
	slices.SortFunc(copies, func(a, b Copy) int { return b.MadeAt.Compare(a.MadeAt) })
	return copies, nil
}

// copyTo makes a copy in the folder. It has at least everything up to the event of that position.
func (k *Keeper) copyTo(ctx context.Context, db *sql.DB, folder string, position int64) error {
	if !isFolder(folder) {
		return ErrFolderNotFound
	}
	start := time.Now()
	// It is made here first, and then it is a file like any other. SQLite does not trust the
	// disks of other PCs, and somebody may take out a drive at any moment.
	local := filepath.Join(k.dataDir, "copying.db")
	defer os.Remove(local)
	if err := database.Copy(ctx, db, local); err != nil {
		return err
	}
	// The photos go first, so that no copy is ever there without its own.
	if err := k.savePhotos(ctx, local, folder); err != nil {
		return err
	}
	if err := database.Shrink(ctx, local, func(db *sql.DB) error { return store.New(db).DeleteEventImages(ctx) }); err != nil {
		return err
	}
	// Always the same name, so that what a power failure leaves is written over.
	partial := filepath.Join(folder, fmt.Sprintf("pos-%s.partial", k.pc))
	if err := copyFile(local, partial); err != nil {
		return fmt.Errorf("%w: %w", ErrFolderNotWritable, err)
	}
	name, madeAt := k.freeName(folder, start)
	if err := os.Rename(partial, filepath.Join(folder, name)); err != nil {
		return fmt.Errorf("%w: %w", ErrFolderNotWritable, err)
	}
	err := store.New(db).SaveLastBackup(ctx, store.SaveLastBackupParams{
		LastName: &name, LastAt: new(madeAt.UnixMilli()), LastPosition: position, Path: folder,
	})
	if err != nil {
		return fmt.Errorf("save which is the last copy: %w", err)
	}
	k.logger.Info("data copied", "folder", folder, "name", name, "duration", time.Since(start))

	// The new one is there, so this is not a failure.
	if err := k.deleteOld(ctx, db, folder, name); err != nil {
		k.logger.Warn("old copies not deleted", "error", err)
	}
	return nil
}

func (k *Keeper) savePhotos(ctx context.Context, path, folder string) error {
	db, err := database.Read(path)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := photos.Save(ctx, db, folder, k.pc); err != nil {
		return fmt.Errorf("%w: %w", ErrFolderNotWritable, err)
	}
	return nil
}

// copyFile returns once the disk has the whole file.
func copyFile(source, target string) error {
	from, err := os.Open(source)
	if err != nil {
		return err
	}
	defer from.Close()
	to, err := os.Create(target)
	if err != nil {
		return err
	}
	_, err = io.Copy(to, from)
	if err == nil {
		err = to.Sync()
	}
	return errors.Join(err, to.Close())
}

// deleteOld leaves the last copy of each day, for the last days that have one. The folder may
// also have copies of other data, such as those of a PC that broke and had the name of this one.
// So it deletes only those without anything that is not in this database.
func (k *Keeper) deleteOld(ctx context.Context, db *sql.DB, folder, newest string) error {
	copies, err := List(folder)
	if err != nil {
		return err
	}
	own, err := lastNumbers(ctx, db)
	if err != nil {
		return err
	}
	_, now, _ := readName(newest)
	days := map[string]bool{now.Format(time.DateOnly): true}
	var failures []error
	for _, old := range copies {
		if old.PC != k.pc || old.Name == newest {
			continue
		}
		day := old.MadeAt.Format(time.DateOnly)
		if !days[day] && len(days) < keptDays {
			days[day] = true
			continue
		}
		path := filepath.Join(folder, old.Name)
		isExtra, err := hasNothingElse(ctx, path, own)
		if err == nil && isExtra {
			err = os.Remove(path)
		}
		if err != nil {
			failures = append(failures, fmt.Errorf("%s: %w", old.Name, err))
		}
	}
	return errors.Join(failures...)
}

// hasNothingElse tells whether the runs have all the events of a copy.
func hasNothingElse(ctx context.Context, path string, runs map[string]int64) (bool, error) {
	db, err := database.Read(path)
	if err != nil {
		return false, err
	}
	defer db.Close()
	copied, err := lastNumbers(ctx, db)
	if err != nil {
		return false, err
	}
	for run, number := range copied {
		if number > runs[run] {
			return false, nil
		}
	}
	return true, nil
}

// lastNumbers returns the number of the last event of each run, before the first one that was lost if there is any. So a copy
// that has it is kept.
func lastNumbers(ctx context.Context, db *sql.DB) (map[string]int64, error) {
	rows, err := store.New(db).ListRuns(ctx)
	if err != nil {
		return nil, fmt.Errorf("read the runs: %w", err)
	}
	numbers := make(map[string]int64, len(rows))
	for _, row := range rows {
		numbers[row.ID] = row.LastNumber
		if row.FirstLost > 0 {
			numbers[row.ID] = row.FirstLost - 1
		}
	}
	return numbers, nil
}
