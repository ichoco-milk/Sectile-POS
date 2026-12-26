package backup

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestReadName(t *testing.T) {
	tests := map[string]struct {
		pc     string
		madeAt string
		ok     bool
	}{
		"pos-CAJA1-2026-12-25-140532.db":            {"CAJA1", "2026-12-25 14:05:32", true},
		"pos-DESKTOP-7QX-2026-01-02-000000.db":      {"DESKTOP-7QX", "2026-01-02 00:00:00", true},
		"pos-CAJA1-2026-13-25-140532.db":            {"CAJA1", "", false},
		"pos-CAJA1.partial":                         {"", "", false},
		"pos-v010.db":                               {"", "", false},
		"copy of pos-CAJA1-2026-12-25-140532.db":    {"", "", false},
		"pos-CAJA1-2026-12-25-140532.db.crdownload": {"", "", false},
	}
	for name, want := range tests {
		pc, madeAt, ok := readName(name)
		if ok != want.ok || ok && (pc != want.pc || madeAt.Format(time.DateTime) != want.madeAt) {
			t.Errorf("readName(%q) = %q, %v, %v", name, pc, madeAt, ok)
		}
	}
}

// copyAs makes a copy, and gives it the name of another moment.
func copyAs(t *testing.T, keeper *Keeper, db *sql.DB, folder, madeAt string) string {
	t.Helper()
	before := fileNames(t, folder)
	if err := keeper.copyTo(t.Context(), db, folder, 1); err != nil {
		t.Fatal(err)
	}
	for _, name := range fileNames(t, folder) {
		if slices.Contains(before, name) {
			continue
		}
		renamed := fmt.Sprintf("pos-%s-%s.db", keeper.pc, madeAt)
		if err := os.Rename(filepath.Join(folder, name), filepath.Join(folder, renamed)); err != nil {
			t.Fatal(err)
		}
		return renamed
	}
	t.Fatal("there is no new copy")
	return ""
}

func TestOnlyTheLastCopyOfEachDayIsKept(t *testing.T) {
	keeper, db := newKeeper(t)
	addProduct(t, db, "Lápiz")
	folder := t.TempDir()

	copyAs(t, keeper, db, folder, "2026-03-01-090000")
	copyAs(t, keeper, db, folder, "2026-03-01-100000")
	kept := []string{
		copyAs(t, keeper, db, folder, "2026-03-01-110000"),
		copyAs(t, keeper, db, folder, "2026-03-02-090000"),
	}
	if err := keeper.copyTo(t.Context(), db, folder, 1); err != nil {
		t.Fatal(err)
	}
	names := fileNames(t, folder)
	if len(names) != 3 || !slices.Equal(names[:2], kept) {
		t.Errorf("got %q, want %q and that of today", names, kept)
	}
}

func TestOnlyTheLastDaysAreKept(t *testing.T) {
	keeper, db := newKeeper(t)
	addProduct(t, db, "Lápiz")
	folder := t.TempDir()
	for day := range keptDays + 3 {
		copyAs(t, keeper, db, folder, fmt.Sprintf("2026-03-%02d-090000", day+1))
	}
	if err := keeper.copyTo(t.Context(), db, folder, 1); err != nil {
		t.Fatal(err)
	}
	names := fileNames(t, folder)
	if len(names) != keptDays || names[0] != "pos-CAJA1-2026-03-05-090000.db" {
		t.Errorf("got %d: %q", len(names), names)
	}
}

// The battery of the clock of an old PC may be dead.
func TestNewestCopyIsKeptWithAWrongClock(t *testing.T) {
	keeper, db := newKeeper(t)
	addProduct(t, db, "Lápiz")
	folder := t.TempDir()
	for day := range keptDays + 1 {
		copyAs(t, keeper, db, folder, fmt.Sprintf("2090-03-%02d-090000", day+1))
	}
	if err := keeper.copyTo(t.Context(), db, folder, 1); err != nil {
		t.Fatal(err)
	}
	if names := fileNames(t, folder); len(names) != keptDays || names[0] >= "pos-CAJA1-2090" {
		t.Errorf("got %d: %q", len(names), names)
	}
}

// Such as after installing Windows again: the same name, and a database that has nothing yet.
func TestCopiesOfOtherDataAreNotDeleted(t *testing.T) {
	folder := t.TempDir()
	broken, brokenDB := newKeeper(t)
	addProduct(t, brokenDB, "Lápiz")
	otherPC, otherDB := newKeeper(t)
	otherPC.pc = "CAJA2"
	addProduct(t, otherDB, "Lápiz")
	want := []string{
		copyAs(t, broken, brokenDB, folder, "2026-03-01-090000"),
		copyAs(t, broken, brokenDB, folder, "2026-03-02-090000"),
		copyAs(t, otherPC, otherDB, folder, "2026-03-01-090000"),
		copyAs(t, otherPC, otherDB, folder, "2026-03-02-090000"),
	}

	keeper, db := newKeeper(t)
	addProduct(t, db, "Goma")
	for day := range keptDays + 1 {
		copyAs(t, keeper, db, folder, fmt.Sprintf("2026-04-%02d-090000", day+1))
	}
	names := fileNames(t, folder)
	for _, name := range want {
		if !slices.Contains(names, name) {
			t.Errorf("%s was deleted", name)
		}
	}
}

func TestList(t *testing.T) {
	folder := t.TempDir()
	for _, name := range []string{
		"pos-CAJA1-2026-03-01-090000.db", "pos-CAJA2-2026-03-02-090000.db", "pos-CAJA1-2026-03-03-090000.db", "photo.jpg", "pos-CAJA1.partial",
	} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte("1234"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	copies, err := List(folder)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, copied := range copies {
		got = append(got, fmt.Sprintf("%s %s %d", copied.PC, copied.MadeAt.Format(time.DateOnly), copied.Bytes))
	}
	want := []string{"CAJA1 2026-03-03 4", "CAJA2 2026-03-02 4", "CAJA1 2026-03-01 4"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
	if _, err := List(filepath.Join(folder, "missing")); err != ErrFolderNotFound {
		t.Errorf("a missing folder gives %v", err)
	}
}
