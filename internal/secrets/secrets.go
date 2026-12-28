// Package secrets encrypts what must not be read elsewhere, such as the key of this PC, before it goes to a file.
package secrets

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"sync"
	"time"
)

// File is a value that is encrypted in a file. It is safe for concurrent use.
//
// If the file is there and cannot be read, such as because an antivirus has it, the value is not known. It is not taken for
// an empty one, which would be saved over it with the next change: each use tries to read it again.
type File[T any] struct {
	path string

	mu     sync.Mutex
	value  T
	isRead bool
}

// Open returns the one at path. If there is an error it cannot be read for now, and it still can be used.
func Open[T any](path string) (*File[T], error) {
	file := &File[T]{path: path}
	file.mu.Lock()
	defer file.mu.Unlock()
	return file, whenFree(file.read)
}

// busyTimeout is for another program to close the file.
const busyTimeout = time.Second

func whenFree(read func() error) error {
	for start := time.Now(); ; time.Sleep(20 * time.Millisecond) {
		err := read()
		if err == nil || errors.Is(err, fs.ErrNotExist) || errors.Is(err, ErrNotOurs) || time.Since(start) > busyTimeout {
			return err
		}
	}
}

// read expects mu to be held.
func (f *File[T]) read() error {
	if f.isRead {
		return nil
	}
	value, err := load[T](f.path)
	if err != nil {
		return err
	}
	f.value, f.isRead = value, true
	return nil
}

// Get returns the value, which is an empty one if there is none or if it cannot be read for now.
func (f *File[T]) Get() T {
	f.mu.Lock()
	defer f.mu.Unlock()
	_ = f.read() // Open said it, and Change does.
	return f.value
}

// Change saves what edit does, or leaves everything as it was.
func (f *File[T]) Change(edit func(value *T) error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.read(); err != nil {
		return err
	}
	changed := f.value
	if err := edit(&changed); err != nil {
		return err
	}
	encoded, err := json.Marshal(changed)
	if err != nil {
		return fmt.Errorf("encode a secret: %w", err)
	}
	if err := WriteFile(f.path, encoded); err != nil {
		return err
	}
	f.value = changed
	return nil
}

// load returns an empty value if there is no file. One that this PC cannot decrypt, because the folder came from another one,
// for example, is set aside.
func load[T any](path string) (T, error) {
	var empty, value T
	content, err := readFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return empty, nil
	}
	if err == nil {
		if err = json.Unmarshal(content, &value); err == nil {
			return value, nil
		}
		err = fmt.Errorf("%w: %w", ErrNotOurs, err)
	}
	if !errors.Is(err, ErrNotOurs) {
		return empty, err
	}
	slog.Warn("a secret of this PC cannot be read, so it has to be given again", "path", path, "error", err)
	return empty, SetAside(path)
}

// ErrNotOurs means that this user of this PC did not encrypt a file, or that it is damaged.
var ErrNotOurs = errors.New("the secret cannot be decrypted here")

// ReadFile returns what WriteFile was given.
func ReadFile(path string) (content []byte, err error) {
	err = whenFree(func() error {
		content, err = readFile(path)
		return err
	})
	return content, err
}

func readFile(path string) ([]byte, error) {
	protected, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read a secret: %w", err)
	}
	content, err := Unprotect(protected)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNotOurs, err)
	}
	return content, nil
}

// WriteFile encrypts some content into a file. If the power goes off in the middle, the one that there was is still there.
func WriteFile(path string, content []byte) error {
	protected, err := Protect(content)
	if err != nil {
		return fmt.Errorf("encrypt a secret: %w", err)
	}
	beside := path + ".new"
	file, err := os.OpenFile(beside, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("save a secret: %w", err)
	}
	_, err = file.Write(protected)
	if err == nil {
		// Otherwise the disk may have the new name before what is in it.
		err = file.Sync()
	}
	if err = errors.Join(err, file.Close()); err == nil {
		err = os.Rename(beside, path)
	}
	if err != nil {
		return fmt.Errorf("save a secret: %w", err)
	}
	return nil
}

// SetAside gives a file that cannot be read here another name, without losing those that were set aside before.
func SetAside(path string) error {
	target := path + ".old"
	for i := 2; ; i++ {
		if _, err := os.Lstat(target); errors.Is(err, fs.ErrNotExist) {
			break
		} else if err != nil {
			return fmt.Errorf("set a secret aside: %w", err)
		}
		target = fmt.Sprintf("%s.old%d", path, i)
	}
	if err := os.Rename(path, target); err != nil {
		return fmt.Errorf("set a secret aside: %w", err)
	}
	return nil
}
