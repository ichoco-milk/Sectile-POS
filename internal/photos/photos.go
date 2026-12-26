// Package photos keeps those of the products beside the copies of the data. Each one is there once, and not in every copy,
// because they are most of what the data weighs.
package photos

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"pos/internal/products"
	"pos/internal/store"
)

// folderName is that of the one with the photos, inside the folder of the copies. All the PCs that have their copies there
// share it, since a photo is known by its content.
const folderName = "pos-photos"

// The name of a file is the hash of the photo, and the extension is for the user to be able to open it.
var extensions = map[string]string{"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp"}

// Save writes in the folder of the copies the photos of a database that are not there. If it fails, the next time goes on
// with those that are left. No photo is ever deleted: only an old copy, or one of another PC, may still need it.
func Save(ctx context.Context, db *sql.DB, folder, pc string) error {
	folder = filepath.Join(folder, folderName)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	saved, err := list(folder)
	if err != nil {
		return err
	}
	queries := store.New(db)
	rows, err := queries.ListEventImages(ctx)
	if err != nil {
		return fmt.Errorf("list the photos: %w", err)
	}
	// Always the same name, so that what a power failure leaves is written over.
	partial := filepath.Join(folder, fmt.Sprintf("pos-%s.partial", pc))
	for _, row := range rows {
		if file, isThere := saved[row.Hash]; isThere && file.bytes == row.Bytes {
			continue
		}
		image, err := queries.GetImage(ctx, row.Hash)
		if err != nil {
			return fmt.Errorf("read the photo %s: %w", row.Hash, err)
		}
		if err := write(partial, image.Content); err != nil {
			return err
		}
		if err := os.Rename(partial, filepath.Join(folder, row.Hash+extensions[image.MediaType])); err != nil {
			return err
		}
	}
	return nil
}

// write returns once the disk has the whole file.
func write(path string, content []byte) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	_, err = file.Write(content)
	if err == nil {
		err = file.Sync()
	}
	return errors.Join(err, file.Close())
}

type file struct {
	name  string
	bytes int64
}

// list returns the photos of a folder by their hash.
func list(folder string) (map[string]file, error) {
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}
	files := make(map[string]file, len(entries))
	for _, entry := range entries {
		info, err := entry.Info()
		if errors.Is(err, fs.ErrNotExist) {
			continue // Another PC finished it meanwhile.
		}
		if err != nil {
			return nil, err
		}
		name := entry.Name()
		files[strings.TrimSuffix(name, filepath.Ext(name))] = file{name, info.Size()}
	}
	return files, nil
}

// Source gives the content of the photo with that hash, or an error if it does not have it. The content may be damaged.
type Source func(hash string) ([]byte, error)

// In returns those that are beside the copies of a folder.
func In(folder string) Source {
	folder = filepath.Join(folder, folderName)
	// Only once, because a drive that is not there may take long to answer.
	files, err := list(folder)
	return func(hash string) ([]byte, error) {
		if err != nil {
			return nil, err
		}
		file, isThere := files[hash]
		if !isThere {
			return nil, fs.ErrNotExist
		}
		return os.ReadFile(filepath.Join(folder, file.name))
	}
}

// Recover gives a database the photos that it lacks, each one from the first source that has it whole. It returns how many
// are still missing.
func Recover(ctx context.Context, db *sql.DB, sources ...Source) (missing int, err error) {
	hashes, err := products.ListMissingImages(ctx, db)
	if err != nil {
		return 0, err
	}
	for _, hash := range hashes {
		isSaved, err := recoverOne(ctx, db, hash, sources)
		if err != nil {
			return 0, err
		}
		if !isSaved {
			missing++
		}
	}
	return missing, nil
}

func recoverOne(ctx context.Context, db *sql.DB, hash string, sources []Source) (isSaved bool, err error) {
	for _, source := range sources {
		content, err := source(hash)
		if err != nil {
			continue
		}
		err = products.SaveMissingImage(ctx, db, hash, content)
		if err == nil {
			return true, nil
		}
		if !errors.Is(err, products.ErrInvalid) {
			return false, err
		}
	}
	return false, nil
}
