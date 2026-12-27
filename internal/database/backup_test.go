package database

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func listFolder(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

func TestOpenBacksUpBeforeMigrating(t *testing.T) {
	path := fileAfter(t, lastWithNumbers, "INSERT INTO products (id, name, search_name) VALUES (7, 'Lápiz', 'lapiz');")
	dir := filepath.Join(filepath.Dir(path), backupFolder)
	// What a power failure and a previous attempt left.
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"pos-v010.db", "pos-v010.db.partial"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("incomplete"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	open(t, path)
	if names := listFolder(t, dir); !slices.Equal(names, []string{"pos-v010.db"}) {
		t.Fatalf("backups = %q", names)
	}
	copied := filepath.Join(dir, "pos-v010.db")
	if version := execAndReadVersion(t, copied, "UPDATE products SET name = 'Goma' WHERE id = 7 AND name = 'Lápiz'"); version != lastWithNumbers {
		t.Errorf("the copy has version %d, want %d", version, lastWithNumbers)
	}

	// The copy is as good as the file was.
	db := open(t, copied)
	checkQuery(t, db, "product", "SELECT name FROM products", "Goma")
}

func TestOpenDoesNotBackUpWithoutMigrating(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pos.db")
	for range 2 {
		if err := open(t, path).Close(); err != nil {
			t.Fatal(err)
		}
	}
	if names := listFolder(t, filepath.Dir(path)); !slices.Equal(names, []string{"pos.db"}) {
		t.Errorf("files = %q", names)
	}
}

func TestOpenDoesNotMigrateWithoutABackup(t *testing.T) {
	path := fileAfter(t, lastWithNumbers, "")
	// A file where the folder should be.
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), backupFolder), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if db, err := Open(t.Context(), path, "pc"); err == nil {
		db.Close()
		t.Error("Open succeeded")
	}
	if version := execAndReadVersion(t, path, ""); version != lastWithNumbers {
		t.Errorf("schema version = %d, want %d", version, lastWithNumbers)
	}
}

func TestOnlyTheLastBackupsAreKept(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{
		"pos-v009.db", "pos-v010.db", "pos-v011.db", "pos-v012.db", "pos-v013.db", "pos-v100.db", "pos-v008.db", "mine.db",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := deleteOldBackups(dir, backupPattern); err != nil {
		t.Fatal(err)
	}
	want := []string{"mine.db", "pos-v010.db", "pos-v011.db", "pos-v012.db", "pos-v013.db", "pos-v100.db"}
	if got := listFolder(t, dir); !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestOnlyTheLastCopiesOfEachReasonStay(t *testing.T) {
	dir := t.TempDir()
	connection := NewConnection(filepath.Join(dir, "pos.db"), "pc")
	t.Cleanup(func() { connection.Close() })
	if err := connection.BackUp(t.Context(), "before-linking"); err != nil {
		t.Fatal(err)
	}
	for range 7 {
		if err := connection.BackUp(t.Context(), "before-import"); err != nil {
			t.Fatal(err)
		}
	}
	for pattern, want := range map[string]int{"pos-before-import-*.db": 5, "pos-before-linking-*.db": 1} {
		if found, _ := filepath.Glob(filepath.Join(dir, backupFolder, pattern)); len(found) != want {
			t.Errorf("%s: %d copies, want %d", pattern, len(found), want)
		}
	}
}
