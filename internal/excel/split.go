package excel

import (
	"archive/zip"
	"fmt"
	"io"
	"time"

	"pos/internal/xlsx"
)

// Split says how what goes out is divided in files.
type Split struct {
	// Rows is how many each file has at most. It is 0 for as many as fit in a sheet.
	Rows int
	// ByMonth puts the sales of each month in their own file.
	ByMonth bool
}

const (
	// MinSplitRows keeps a wrong number from making thousands of files.
	MinSplitRows = 100
	// maxSheetRows leaves room for the titles.
	maxSheetRows = xlsx.MaxRows - 1
)

func (s Split) check() error {
	if s.Rows != 0 && (s.Rows < MinSplitRows || s.Rows > maxSheetRows) {
		return fmt.Errorf("%w: a file must have %d to %d rows, got %d", ErrInvalid, MinSplitRows, maxSheetRows, s.Rows)
	}
	return nil
}

func (s Split) limit() int {
	if s.Rows == 0 {
		return maxSheetRows
	}
	return s.Rows
}

// position says which file it is, as in "03 de 12". The zeros keep them in order in a folder.
func position(index, count int) string {
	return fmt.Sprintf("%0*d de %d", len(fmt.Sprint(count)), index+1, count)
}

// writeFiles writes one as it is, and several in a zip. The names are only for the zip.
func writeFiles(target io.Writer, names []string, write func(file int, target io.Writer) error) error {
	if len(names) == 1 {
		return write(0, target)
	}
	archive := zip.NewWriter(target)
	for i, name := range names {
		// An .xlsx is already compressed.
		file, err := archive.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store, Modified: time.Now()})
		if err != nil {
			return err
		}
		if err := write(i, file); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return archive.Close()
}
