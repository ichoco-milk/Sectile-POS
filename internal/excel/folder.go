package excel

import (
	"archive/zip"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"pos/internal/xlsx"
)

// Folder has the files that the user is importing, and those that are being written to export. They are on the disk so that a
// large one is never whole in memory.
type Folder struct {
	path string

	mu      sync.Mutex
	uploads map[string]upload
}

// Upload is a file that the user chose.
type Upload struct{ ID, Name string }

type upload struct {
	name    string
	addedAt time.Time
}

// Part is a file to import. If the user divided the products in several, there is one for each.
type Part struct {
	Name    string
	Content io.ReaderAt
	Size    int64
}

const (
	// MaxParts is how many files can be imported together.
	MaxParts = 100
	// maxUnpackedBytes bounds what a small zip can grow to.
	maxUnpackedBytes = 500 << 20
	// uploadLife is for one that the user left in the middle.
	uploadLife = 24 * time.Hour
)

// ErrGone means that a file that the user chose is no longer there.
var ErrGone = errors.New("the file has to be chosen again")

// NewFolder empties the folder, because what it had was of another time that the app was open. It is created when needed.
func NewFolder(path string) (*Folder, error) {
	folder := &Folder{path: path, uploads: make(map[string]upload)}
	return folder, os.RemoveAll(path)
}

// Create returns a new file that is deleted once it is closed.
func (f *Folder) Create() (file *os.File, closeAndDelete func(), err error) {
	if err := os.MkdirAll(f.path, 0o700); err != nil {
		return nil, nil, fmt.Errorf("create the folder of the files of Excel: %w", err)
	}
	file, err = os.CreateTemp(f.path, "export-*")
	if err != nil {
		return nil, nil, fmt.Errorf("create a file: %w", err)
	}
	return file, func() {
		file.Close()
		os.Remove(file.Name())
	}, nil
}

// Add keeps a file that the user chose. A zip with several of Excel, as the one of the export, gives one for each.
func (f *Folder) Add(name string, content io.Reader) ([]Upload, error) {
	f.deleteOld()
	id, err := f.save(content)
	if err != nil {
		return nil, err
	}
	inside, err := f.unpack(id)
	if err != nil || len(inside) > 0 {
		os.Remove(f.pathOf(id))
	} else {
		inside = []Upload{{ID: id, Name: name}}
	}
	if err != nil {
		return nil, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, added := range inside {
		f.uploads[added.ID] = upload{added.Name, time.Now()}
	}
	return inside, nil
}

func (f *Folder) pathOf(id string) string { return filepath.Join(f.path, id) }

func (f *Folder) save(content io.Reader) (string, error) {
	if err := os.MkdirAll(f.path, 0o700); err != nil {
		return "", fmt.Errorf("create the folder of the files of Excel: %w", err)
	}
	id := rand.Text()
	file, err := os.OpenFile(f.pathOf(id), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", fmt.Errorf("keep the file: %w", err)
	}
	_, err = io.Copy(file, content)
	if err := errors.Join(err, file.Close()); err != nil {
		os.Remove(file.Name())
		return "", fmt.Errorf("keep the file: %w", err)
	}
	return id, nil
}

// unpack saves each file of Excel that is in a zip. It returns none if it is not a zip of those, and does not say why, because
// whoever reads it does.
func (f *Folder) unpack(id string) (saved []Upload, err error) {
	archive, err := zip.OpenReader(f.pathOf(id))
	if err != nil {
		return nil, nil
	}
	defer archive.Close()
	type entry struct {
		name string
		file *zip.File
	}
	var files []entry
	for _, file := range archive.File {
		name := path.Base(strings.ReplaceAll(file.Name, `\`, "/"))
		if strings.EqualFold(file.Name, "[Content_Types].xml") {
			return nil, nil // It is one of Excel.
		}
		extension := strings.ToLower(path.Ext(name))
		// Those that start so are leftovers of Excel and of macOS.
		if (extension == ".xlsx" || extension == ".xlsm") && !strings.HasPrefix(name, "~$") && !strings.HasPrefix(name, ".") {
			files = append(files, entry{name, file})
		}
	}
	if len(files) > MaxParts {
		return nil, fmt.Errorf("%w: it has %d files", xlsx.ErrTooLarge, len(files))
	}
	defer func() {
		if err != nil {
			for _, done := range saved {
				os.Remove(f.pathOf(done.ID))
			}
			saved = nil
		}
	}()
	left := int64(maxUnpackedBytes)
	for _, entry := range files {
		content, err := entry.file.Open()
		if err != nil {
			return saved, fmt.Errorf("%w: %w", xlsx.ErrInvalid, err)
		}
		limited := &io.LimitedReader{R: content, N: left}
		id, err := f.save(limited)
		content.Close()
		if err != nil {
			if errors.Is(err, zip.ErrChecksum) || errors.Is(err, zip.ErrAlgorithm) || errors.Is(err, io.ErrUnexpectedEOF) {
				err = fmt.Errorf("%w: %w", xlsx.ErrInvalid, err)
			}
			return saved, err
		}
		saved = append(saved, Upload{ID: id, Name: entry.name})
		if left = limited.N; left <= 0 {
			return saved, fmt.Errorf("%w: what is in the zip", xlsx.ErrTooLarge)
		}
	}
	return saved, nil
}

// Open returns the files with those IDs, and what closes them. It returns ErrGone if one is not there.
func (f *Folder) Open(ids []string) (parts []Part, closeAll func(), err error) {
	var files []*os.File
	closeFiles := func() {
		for _, file := range files {
			file.Close()
		}
	}
	defer func() {
		if err != nil {
			closeFiles()
		}
	}()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(ids) == 0 || len(ids) > MaxParts {
		return nil, nil, fmt.Errorf("%w: there must be 1 to %d files, got %d", ErrInvalid, MaxParts, len(ids))
	}
	for _, id := range ids {
		// Only what is in the list is opened, so an ID is never a path.
		known, exists := f.uploads[id]
		if !exists {
			return nil, nil, ErrGone
		}
		file, err := os.Open(f.pathOf(id))
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil, ErrGone
		}
		if err != nil {
			return nil, nil, fmt.Errorf("open the file: %w", err)
		}
		files = append(files, file)
		info, err := file.Stat()
		if err != nil {
			return nil, nil, fmt.Errorf("open the file: %w", err)
		}
		parts = append(parts, Part{Name: known.name, Content: file, Size: info.Size()})
	}
	return parts, closeFiles, nil
}

// Remove deletes a file that is not needed anymore. It does nothing if it is not there.
func (f *Folder) Remove(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, exists := f.uploads[id]; exists {
		delete(f.uploads, id)
		os.Remove(f.pathOf(id))
	}
}

func (f *Folder) deleteOld() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for id, added := range f.uploads {
		if time.Since(added.addedAt) > uploadLife {
			delete(f.uploads, id)
			os.Remove(f.pathOf(id))
		}
	}
}
