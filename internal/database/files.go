package database

import (
	"errors"
	"io/fs"
	"os"
	"time"
)

// sideSuffixes are those of the files that a database has beside the main one. They are gone once it is closed well. They
// always go with it, because those of another one would damage it.
var sideSuffixes = []string{"-wal", "-shm"}

// Remove deletes a database that nobody has open, if there is one.
func Remove(path string) error {
	return errors.Join(removeSides(path), removeIfThere(path))
}

func removeSides(path string) error {
	var failures []error
	for _, suffix := range sideSuffixes {
		failures = append(failures, removeIfThere(path+suffix))
	}
	return errors.Join(failures...)
}

func removeIfThere(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// setAside keeps the files of a database in another place of the same disk, for those of another one to take theirs. Until
// they do, the main one is in both. So there is always a database, even if the power goes off. If it fails, all stays as it was.
func setAside(path, target string) error {
	err := moveSides(path, target)
	if err == nil && os.Link(path, target) != nil {
		// Not every disk can have a file in two places.
		err = moveIfThere(path, target)
	}
	if err != nil {
		return errors.Join(err, moveSides(target, path))
	}
	return nil
}

// bringBack undoes setAside. What took the place of that database is deleted.
func bringBack(target, path string) error {
	if err := errors.Join(removeSides(path), moveSides(target, path)); err != nil {
		return err
	}
	if err := rename(target, path); errors.Is(err, fs.ErrNotExist) {
		return removeIfThere(path) // There was none.
	} else if err != nil {
		return err
	}
	// Moving a file to where it also is may do nothing.
	return removeIfThere(target)
}

func moveSides(from, to string) error {
	for _, suffix := range sideSuffixes {
		if err := moveIfThere(from+suffix, to+suffix); err != nil {
			return err
		}
	}
	return nil
}

func moveIfThere(from, to string) error {
	if err := rename(from, to); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// renameTimeout is for another program to close the file. On Windows, an antivirus may have any new one open for a moment.
const renameTimeout = 2 * time.Second

func rename(from, to string) error {
	for start := time.Now(); ; time.Sleep(20 * time.Millisecond) {
		err := os.Rename(from, to)
		if err == nil || errors.Is(err, fs.ErrNotExist) || time.Since(start) > renameTimeout {
			return err
		}
	}
}
