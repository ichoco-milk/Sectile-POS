// Package secrets encrypts what must not be read elsewhere, such as the key of this PC, before it goes to a file.
package secrets

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
)

// Load reads what Save wrote, or returns an empty one if there is none. One that this PC cannot read, because the folder
// came from another one, for example, is set aside.
func Load[T any](path string) (T, error) {
	var empty, value T
	protected, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return empty, nil
	}
	if err != nil {
		return empty, fmt.Errorf("read a secret: %w", err)
	}
	content, err := Unprotect(protected)
	if err == nil {
		err = json.Unmarshal(content, &value)
	}
	if err != nil {
		slog.Warn("a secret of this PC cannot be read, so it has to be given again", "path", path, "error", err)
		if err := os.Rename(path, path+".old"); err != nil {
			return empty, fmt.Errorf("set a secret aside: %w", err)
		}
		return empty, nil
	}
	return value, nil
}

// Save encrypts a value into a file.
func Save(path string, value any) error {
	encoded, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("encode a secret: %w", err)
	}
	protected, err := Protect(encoded)
	if err != nil {
		return fmt.Errorf("encrypt a secret: %w", err)
	}
	// If the power goes off in the middle, the one that there was is still there.
	beside := path + ".new"
	if err := os.WriteFile(beside, protected, 0o600); err != nil {
		return fmt.Errorf("save a secret: %w", err)
	}
	if err := os.Rename(beside, path); err != nil {
		return fmt.Errorf("save a secret: %w", err)
	}
	return nil
}
