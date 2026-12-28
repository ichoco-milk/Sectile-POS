package backup

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"pos/internal/database"
	"pos/internal/products"
	"pos/internal/store"
)

// newKeeper returns the one of a new database, for a PC named CAJA1.
func newKeeper(t *testing.T) (*Keeper, *sql.DB) {
	t.Helper()
	dir := t.TempDir()
	connection := database.NewConnection(filepath.Join(dir, "pos.db"), "pc")
	t.Cleanup(func() { connection.Close() })
	keeper := NewKeeper(connection, dir, slog.New(slog.NewTextHandler(io.Discard, nil)))
	keeper.pc = "CAJA1"
	return keeper, currentDB(t, keeper)
}

func currentDB(t *testing.T, keeper *Keeper) *sql.DB {
	t.Helper()
	db, err := keeper.connection.Get(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func addProduct(t *testing.T, db *sql.DB, name string) {
	t.Helper()
	if _, err := products.Create(t.Context(), db, "", products.Details{Name: new(name), Price: &products.Price{Formula: "1000"}}, nil); err != nil {
		t.Fatal(err)
	}
}

type photo struct {
	hash    string
	content []byte
}

// addPhoto adds a product with one, which is another for each seed.
func addPhoto(t *testing.T, db *sql.DB, name string, seed byte) photo {
	t.Helper()
	content := append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{seed}, 20_000)...)
	image, err := products.NewImage(content)
	if err != nil {
		t.Fatal(err)
	}
	details := products.Details{Name: new(name), Price: &products.Price{Formula: "1000"}}
	if _, err := products.Create(t.Context(), db, "", details, &image); err != nil {
		t.Fatal(err)
	}
	return photo{fmt.Sprintf("%x", sha256.Sum256(content)), content}
}

func setFolder(t *testing.T, keeper *Keeper, folder string) {
	t.Helper()
	if err := keeper.SetFolder(t.Context(), folder); err != nil {
		t.Fatal(err)
	}
}

func always(store.BackupFolder, int64) bool { return true }

func status(t *testing.T, keeper *Keeper, db *sql.DB) Status {
	t.Helper()
	status, err := keeper.Status(t.Context(), db)
	if err != nil {
		t.Fatal(err)
	}
	return status
}

func fileNames(t *testing.T, folder string) []string {
	t.Helper()
	entries, err := os.ReadDir(folder)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		if entry.Name() != "pos-photos" {
			names = append(names, entry.Name())
		}
	}
	return names
}

func productNames(t *testing.T, db *sql.DB) []string {
	t.Helper()
	page, err := products.List(t.Context(), db, "", 1)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, product := range page.Products {
		names = append(names, product.Name)
	}
	return names
}

// productsIn reads those of a copy.
func productsIn(t *testing.T, path string) []string {
	t.Helper()
	// Opening it would write in it.
	copied := filepath.Join(t.TempDir(), "copy.db")
	if err := copyFile(path, copied); err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(t.Context(), copied, "pc")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	return productNames(t, db)
}

func TestCopyHasEverything(t *testing.T) {
	keeper, db := newKeeper(t)
	addProduct(t, db, "Lápiz")
	folder := t.TempDir()

	if got := status(t, keeper, db); got.Folder != "" || got.LastAt != nil || got.PendingChanges == 0 {
		t.Errorf("without a folder: %+v", got)
	}
	setFolder(t, keeper, folder)
	if got := status(t, keeper, db); !got.IsRunning || got.Folder != folder {
		t.Errorf("after choosing the folder: %+v", got)
	}
	keeper.copyIf(always)

	names := fileNames(t, folder)
	if len(names) != 1 {
		t.Fatalf("files = %q", names)
	}
	if got := productsIn(t, filepath.Join(folder, names[0])); !slices.Equal(got, []string{"Lápiz"}) {
		t.Errorf("the copy has %q", got)
	}
	got := status(t, keeper, db)
	if got.IsRunning || got.Err != nil || got.PendingChanges != 0 || got.LastAt == nil || time.Since(*got.LastAt) > time.Minute {
		t.Errorf("after the copy: %+v", got)
	}
	// Nothing is left where it was prepared.
	if names := fileNames(t, keeper.dataDir); slices.Contains(names, "copying.db") {
		t.Errorf("files beside the database = %q", names)
	}

	addProduct(t, db, "Goma")
	if got := status(t, keeper, db); got.PendingChanges != 1 {
		t.Errorf("%d changes are pending, want 1", got.PendingChanges)
	}
}

func TestNothingIsCopiedBeforeTheFirstProduct(t *testing.T) {
	keeper, db := newKeeper(t)
	if err := products.CreateExamples(t.Context(), db, 1); err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	setFolder(t, keeper, folder)
	keeper.copyIf(always)
	if names := fileNames(t, folder); len(names) != 0 {
		t.Errorf("files = %q", names)
	}
	if got := status(t, keeper, db); got.PendingChanges != 0 || got.IsRunning {
		t.Errorf("status = %+v", got)
	}
}

func TestKeeperCopiesEachHourAndAtTheEnd(t *testing.T) {
	// The clock of a bubble moves on by itself when everything in it waits.
	synctest.Test(t, func(t *testing.T) {
		keeper, db := newKeeper(t)
		stop := keeper.Start()

		addProduct(t, db, "Lápiz")
		setFolder(t, keeper, t.TempDir())
		synctest.Wait()
		if got := status(t, keeper, db); got.PendingChanges != 0 {
			t.Errorf("choosing the folder left %d changes", got.PendingChanges)
		}

		addProduct(t, db, "Goma")
		time.Sleep(copyInterval - checkInterval)
		synctest.Wait()
		if got := status(t, keeper, db); got.PendingChanges != 1 {
			t.Errorf("%d changes are pending before an hour, want 1", got.PendingChanges)
		}
		time.Sleep(2 * checkInterval)
		synctest.Wait()
		if got := status(t, keeper, db); got.PendingChanges != 0 {
			t.Errorf("%d changes are pending after an hour, want 0", got.PendingChanges)
		}

		addProduct(t, db, "Regla")
		stop()
		if got := status(t, keeper, db); got.PendingChanges != 0 {
			t.Errorf("stopping left %d changes", got.PendingChanges)
		}
	})
}

func TestCopyWaitsForItsFolder(t *testing.T) {
	keeper, db := newKeeper(t)
	addProduct(t, db, "Lápiz")
	folder := filepath.Join(t.TempDir(), "drive")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	setFolder(t, keeper, folder)
	if err := os.Remove(folder); err != nil {
		t.Fatal(err)
	}

	keeper.copyIf(keeper.isTime)
	if got := status(t, keeper, db); !errors.Is(got.Err, ErrFolderNotFound) || got.PendingChanges == 0 {
		t.Errorf("without the folder: %+v", got)
	}
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	// After a failure it does not wait an hour.
	keeper.copyIf(keeper.isTime)
	if got := status(t, keeper, db); got.Err != nil || got.PendingChanges != 0 {
		t.Errorf("with the folder back: %+v", got)
	}

	// Without the drive there is nothing to do, since it has everything.
	copied := filepath.Join(folder, fileNames(t, folder)[0])
	if err := os.Rename(folder, folder+"-away"); err != nil {
		t.Fatal(err)
	}
	keeper.lastTry = time.Time{}
	keeper.copyIf(keeper.isTime)
	if got := status(t, keeper, db); got.Err != nil {
		t.Errorf("with everything copied: %+v", got)
	}
	// Another drive needs its copy.
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	keeper.copyIf(keeper.isTime)
	if names := fileNames(t, folder); len(names) != 1 {
		t.Errorf("the other drive has %q, and %s is in the first one", names, copied)
	}
}

func TestCopyReportsAFolderThatCannotBeWritten(t *testing.T) {
	keeper, db := newKeeper(t)
	addProduct(t, db, "Lápiz")
	folder := t.TempDir()
	setFolder(t, keeper, folder)
	// A folder in the place of the file.
	if err := os.Mkdir(filepath.Join(folder, "pos-CAJA1.partial"), 0o700); err != nil {
		t.Fatal(err)
	}
	keeper.copyIf(always)
	if got := status(t, keeper, db); !errors.Is(got.Err, ErrFolderNotWritable) || got.PendingChanges == 0 || got.LastAt != nil {
		t.Errorf("status = %+v", got)
	}
}

func TestSetFolderRejectsWhatIsNotAFolder(t *testing.T) {
	keeper, db := newKeeper(t)
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"", "copies", file, filepath.Join(t.TempDir(), "missing")} {
		if err := keeper.SetFolder(t.Context(), path); !errors.Is(err, ErrFolderNotFound) {
			t.Errorf("SetFolder(%q) = %v", path, err)
		}
	}
	if got := status(t, keeper, db); got.Folder != "" || got.IsRunning {
		t.Errorf("status = %+v", got)
	}
}

func TestChangingTheFolderCopiesEverythingAgain(t *testing.T) {
	keeper, db := newKeeper(t)
	addProduct(t, db, "Lápiz")
	first, second := t.TempDir(), t.TempDir()
	for _, folder := range []string{first, second} {
		setFolder(t, keeper, folder)
		if got := status(t, keeper, db); got.LastAt != nil || got.PendingChanges == 0 {
			t.Errorf("before the copy to %s: %+v", folder, got)
		}
		keeper.copyIf(always)
		if names := fileNames(t, folder); len(names) != 1 {
			t.Errorf("files = %q", names)
		}
	}
	if names := fileNames(t, first); len(names) != 1 {
		t.Errorf("the first folder has %q", names)
	}
}
