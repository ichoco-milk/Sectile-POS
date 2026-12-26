package backup

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"pos/internal/database"
)

// Restore puts the data of a copy in the place of that of this PC, whose copies go to the same
// folder from then on. What there was is copied there first, to be able to come back.
func (k *Keeper) Restore(ctx context.Context, folder, name string) error {
	if _, _, ok := readName(name); !ok || filepath.Base(name) != name {
		return ErrCopyNotFound
	}
	k.working.Lock()
	defer k.working.Unlock()

	const fileName = "restoring.db"
	local := filepath.Join(k.dataDir, fileName)
	defer os.Remove(local)
	err := copyFile(filepath.Join(folder, name), local)
	if errors.Is(err, fs.ErrNotExist) {
		return ErrCopyNotFound
	}
	if err != nil {
		return fmt.Errorf("read the copy: %w", err)
	}

	if err := database.CheckCopy(ctx, local); err != nil {
		return fmt.Errorf("restore %s: %w", name, err)
	}
	// Replace keeps the files of what there was, so nothing is lost if this fails, such as
	// because they are damaged.
	if err := k.copyCurrent(ctx, folder); err != nil {
		k.logger.Warn("data not copied before restoring", "error", err)
	}
	if _, err := k.connection.Replace(ctx, fileName, nil, nil); err != nil {
		return fmt.Errorf("restore %s: %w", name, err)
	}
	k.logger.Info("data restored", "folder", folder, "name", name)
	k.setSound()
	return k.useFolder(ctx, folder)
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
