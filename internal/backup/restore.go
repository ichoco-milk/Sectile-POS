package backup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"

	"pos/internal/database"
	"pos/internal/photos"
	"pos/internal/products"
)

// Restore puts the data of a copy in the place of that of this PC, whose copies go to the same
// folder from then on. What there was is copied there first, to be able to come back.
// It returns how many photos were not found, although the rest of the data is there.
func (k *Keeper) Restore(ctx context.Context, folder, name string) (missingPhotos int, err error) {
	if _, _, ok := readName(name); !ok || filepath.Base(name) != name {
		return 0, ErrCopyNotFound
	}
	k.working.Lock()
	defer k.working.Unlock()

	const fileName = "restoring.db"
	local := filepath.Join(k.dataDir, fileName)
	// A cut may have left the sides of another one, which SQLite would take for those of this one.
	if err := database.Remove(local); err != nil {
		return 0, fmt.Errorf("delete an unfinished restore: %w", err)
	}
	defer database.Remove(local)
	err = copyFile(filepath.Join(folder, name), local)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, ErrCopyNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("read the copy: %w", err)
	}

	if err := database.CheckCopy(ctx, local); err != nil {
		return 0, fmt.Errorf("restore %s: %w", name, err)
	}
	if missingPhotos, err = k.recoverPhotos(ctx, fileName, folder); err != nil {
		return 0, fmt.Errorf("restore the photos of %s: %w", name, err)
	}
	// Replace keeps the files of what there was, so nothing is lost if this fails, such as
	// because they are damaged.
	if err := k.copyCurrent(ctx, folder); err != nil {
		k.logger.Warn("data not copied before restoring", "error", err)
	}
	if _, err := k.connection.Replace(ctx, fileName, nil, nil); err != nil {
		return 0, fmt.Errorf("restore %s: %w", name, err)
	}
	k.logger.Info("data restored", "folder", folder, "name", name, "missing_photos", missingPhotos)
	k.setSound()
	return missingPhotos, k.useFolder(ctx, folder)
}

// recoverPhotos gives a copy its photos before it is in use, from those that are beside the copies or in this PC.
func (k *Keeper) recoverPhotos(ctx context.Context, fileName, folder string) (missing int, err error) {
	copied, err := k.connection.OpenBeside(ctx, fileName)
	if err != nil {
		return 0, err
	}
	missing, err = photos.Recover(ctx, copied, photos.In(folder), func(hash string) ([]byte, error) {
		db, err := k.connection.Get(ctx)
		if err != nil {
			return nil, err
		}
		image, err := products.GetImage(ctx, db, hash)
		return image.Content, err
	})
	return missing, errors.Join(err, copied.Close())
}

func (k *Keeper) copyCurrent(ctx context.Context, folder string) error {
	db, err := k.connection.Get(ctx)
	if err != nil {
		return err
	}
	_, position, err := read(ctx, db)
	if err != nil || position == 0 {
		return err
	}
	return k.copyTo(ctx, db, folder, position)
}
