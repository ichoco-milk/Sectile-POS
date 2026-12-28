package database

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestConnectionRecoversOnceItsFolderIsBack(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing")
	connection := NewConnection(filepath.Join(dir, "pos.db"), "pc")
	defer connection.Close()

	if _, err := connection.Get(t.Context()); err == nil {
		t.Fatal("Get succeeded without a folder")
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Get(t.Context()); err != nil {
		t.Errorf("Get still fails: %v", err)
	}
}

func TestConnectionStaysClosed(t *testing.T) {
	connection := NewConnection(filepath.Join(t.TempDir(), "pos.db"), "pc")
	if _, err := connection.Get(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := connection.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := connection.Get(t.Context()); err == nil {
		t.Error("Get succeeded after Close")
	}
}

// connect opens a database in a new folder, with one variable of that name besides the first.
func connect(t *testing.T, variable string) (connection *Connection, dir string) {
	t.Helper()
	dir = t.TempDir()
	connection = NewConnection(filepath.Join(dir, "pos.db"), "pc")
	t.Cleanup(func() { connection.Close() })
	db, err := connection.Get(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("INSERT INTO variables (id, name, formula) VALUES ('mine', ?, '+1')", variable); err != nil {
		t.Fatal(err)
	}
	return connection, dir
}

const copiedName = "copied.db"

// copyInto leaves a copy of the data of a connection where another one can move it.
func copyInto(t *testing.T, connection *Connection, dir string) {
	t.Helper()
	db, err := connection.Get(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := Copy(t.Context(), db, filepath.Join(dir, copiedName)); err != nil {
		t.Fatal(err)
	}
}

func replaceWithCopied(t *testing.T, connection *Connection) (previous string) {
	t.Helper()
	previous, err := connection.Replace(t.Context(), copiedName, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return previous
}

func checkVariable(t *testing.T, connection *Connection, want string) {
	t.Helper()
	db, err := connection.Get(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	checkQuery(t, db, "variable", "SELECT name FROM variables WHERE id = 'mine'", want)
}

func TestReplaceUsesTheCopyAndKeepsWhatThereWas(t *testing.T) {
	broken, _ := connect(t, "COPIED")
	connection, dir := connect(t, "REPLACED")

	copyInto(t, broken, dir)
	kept := replaceWithCopied(t, connection)
	checkVariable(t, connection, "COPIED")

	// Its events go in a run of their own, after those of the copy.
	db, err := connection.Get(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	checkQuery(t, db, "runs without events", `
		SELECT count(*) FROM runs WHERE NOT EXISTS (SELECT 1 FROM events WHERE run_id = runs.id)`, "1")

	if err := connection.Close(); err != nil {
		t.Fatal(err)
	}
	if names := listFolder(t, dir); !slices.Equal(names, []string{"backups", "pos.db", "pos.db.made"}) {
		t.Errorf("files = %q", names)
	}
	names := listFolder(t, filepath.Join(dir, backupFolder))
	if len(names) != 1 || !strings.HasPrefix(names[0], "pos-replaced-") || filepath.Join(dir, backupFolder, names[0]) != kept {
		t.Fatalf("backups = %q, and what there was in %s", names, kept)
	}
	previous := NewConnection(kept, "pc")
	defer previous.Close()
	checkVariable(t, previous, "REPLACED")
}

func TestReplaceWaitsForWhatIsRunning(t *testing.T) {
	connection, dir := connect(t, "NOW")
	other, _ := connect(t, "COPIED")
	copyInto(t, other, dir)
	db, err := connection.Get(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	running, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(50 * time.Millisecond)
		running.Commit()
	}()
	replaceWithCopied(t, connection)
	checkVariable(t, connection, "COPIED")
	// With the file still open, there would also be a -wal.
	kept, err := os.ReadDir(filepath.Join(dir, "backups"))
	if err != nil || len(kept) != 1 {
		t.Errorf("got the files %v, %v, want only the database that there was", kept, err)
	}
}

func TestReplaceWorksWithADamagedDatabase(t *testing.T) {
	good, _ := connect(t, "COPIED")
	dir := t.TempDir()
	path := filepath.Join(dir, "pos.db")
	for _, suffix := range []string{"", "-wal", "-shm"} {
		writeFile(t, path+suffix, "damaged")
	}
	connection := NewConnection(path, "pc")
	defer connection.Close()
	if _, err := connection.Get(t.Context()); err == nil {
		t.Fatal("Get succeeded")
	}
	copyInto(t, good, dir)
	replaceWithCopied(t, connection)
	checkVariable(t, connection, "COPIED")

	kept := listFolder(t, filepath.Join(dir, backupFolder))
	if len(kept) != 1 {
		t.Fatalf("backups = %q", kept)
	}
	if content, err := os.ReadFile(filepath.Join(dir, backupFolder, kept[0])); err != nil || string(content) != "damaged" {
		t.Errorf("kept %q, error %v", content, err)
	}
}

func TestReplaceWaitsForTheRequests(t *testing.T) {
	connection, dir := connect(t, "NOW")
	other, _ := connect(t, "COPIED")
	copyInto(t, other, dir)
	started, replaced := make(chan struct{}), make(chan error)
	go func() {
		<-started
		_, err := connection.Replace(t.Context(), copiedName, nil, nil)
		replaced <- err
	}()
	err := connection.Use(t.Context(), func(db *sql.DB) {
		close(started)
		time.Sleep(50 * time.Millisecond)
		checkQuery(t, db, "variable meanwhile", "SELECT name FROM variables WHERE id = 'mine'", "NOW")
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := <-replaced; err != nil {
		t.Fatal(err)
	}
	checkVariable(t, connection, "COPIED")
}

func TestReplaceLetsTheOtherOneGetWhatItLacks(t *testing.T) {
	connection, dir := connect(t, "MINE")
	copyInto(t, connection, dir)
	db, err := connection.Get(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("UPDATE variables SET name = 'LATER' WHERE id = 'mine'"); err != nil {
		t.Fatal(err)
	}
	finish := func(ctx context.Context, path string) error {
		other, err := Read(path)
		if err != nil {
			return err
		}
		defer other.Close()
		var name string
		if err := other.QueryRowContext(ctx, "SELECT name FROM variables WHERE id = 'mine'").Scan(&name); err != nil {
			return err
		}
		copied, err := connection.OpenBeside(ctx, copiedName)
		if err != nil {
			return err
		}
		_, err = copied.ExecContext(ctx, "UPDATE variables SET name = ? WHERE id = 'mine'", "WAS "+name)
		return errors.Join(err, copied.Close())
	}
	if _, err := connection.Replace(t.Context(), copiedName, nil, finish); err != nil {
		t.Fatal(err)
	}
	checkVariable(t, connection, "WAS LATER")

	// If it cannot, nothing changes.
	failure := errors.New("the disk is full")
	copyInto(t, connection, dir)
	if _, err := connection.Replace(t.Context(), copiedName, nil, func(context.Context, string) error { return failure }); !errors.Is(err, failure) {
		t.Errorf("got %v, want %v", err, failure)
	}
	checkVariable(t, connection, "WAS LATER")
}

// One that was made from a database that is no longer in use would bring it back.
func TestReplaceOnlyTheOneThatItWasMadeFrom(t *testing.T) {
	connection, dir := connect(t, "MINE")
	first, err := connection.Get(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []error{nil, ErrReplaced} {
		copyInto(t, connection, dir)
		if _, err := connection.Replace(t.Context(), copiedName, first, nil); !errors.Is(err, want) {
			t.Errorf("got %v, want %v", err, want)
		}
		checkVariable(t, connection, "MINE")
	}
}

func TestThereIsAlwaysADatabaseWhileItIsReplaced(t *testing.T) {
	dir := t.TempDir()
	path, target := filepath.Join(dir, "pos.db"), filepath.Join(dir, "aside.db")
	check := func(when string, want map[string]string) {
		t.Helper()
		got := make(map[string]string)
		for _, name := range listFolder(t, dir) {
			content, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				t.Fatal(err)
			}
			got[name] = string(content)
		}
		if !maps.Equal(got, want) {
			t.Errorf("%s: got %q, want %q", when, got, want)
		}
	}
	before := map[string]string{"pos.db": "old", "pos.db-wal": "old wal"}
	for name, content := range before {
		writeFile(t, filepath.Join(dir, name), content)
	}

	if err := setAside(path, target); err != nil {
		t.Fatal(err)
	}
	check("aside", map[string]string{"pos.db": "old", "aside.db": "old", "aside.db-wal": "old wal"})
	if err := bringBack(target, path); err != nil {
		t.Fatal(err)
	}
	check("back", before)

	// Another one took its place, but cannot be used.
	if err := setAside(path, target); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, "new")
	writeFile(t, path+"-shm", "new shm")
	if err := bringBack(target, path); err != nil {
		t.Fatal(err)
	}
	check("back again", before)

	// There was none.
	if err := Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := setAside(path, target); err != nil {
		t.Fatal(err)
	}
	writeFile(t, path, "new")
	if err := bringBack(target, path); err != nil {
		t.Fatal(err)
	}
	check("without any", nil)
}

func TestAConnectionKnowsIfItWasCut(t *testing.T) {
	connection, dir := connect(t, "MINE")
	if connection.WasCut() {
		t.Error("a new database was cut")
	}
	// As if the power went off: the files are as they are while the database is open.
	cut := t.TempDir()
	if err := os.CopyFS(cut, os.DirFS(dir)); err != nil {
		t.Fatal(err)
	}
	after := NewConnection(filepath.Join(cut, "pos.db"), "pc")
	defer after.Close()
	checkVariable(t, after, "MINE")
	if !after.WasCut() {
		t.Error("it does not know that it was not closed")
	}
	if err := after.Close(); err != nil {
		t.Fatal(err)
	}
	again := NewConnection(filepath.Join(cut, "pos.db"), "pc")
	defer again.Close()
	checkVariable(t, again, "MINE")
	if again.WasCut() {
		t.Error("it was closed well, but it says that it was cut")
	}
}

func TestCheckCopyRejectsWhatIsNotACopy(t *testing.T) {
	tests := map[string]struct {
		write func(t *testing.T, path string)
		want  error
	}{
		"another file": {func(t *testing.T, path string) { writeFile(t, path, "a photo") }, ErrUnusable},
		"empty":        {func(t *testing.T, path string) { writeFile(t, path, "") }, ErrUnusable},
		"cut short": {func(t *testing.T, path string) {
			connection, _ := connect(t, "CUT")
			dir := t.TempDir()
			copyInto(t, connection, dir)
			content, err := os.ReadFile(filepath.Join(dir, copiedName))
			if err != nil {
				t.Fatal(err)
			}
			writeFile(t, path, string(content[:len(content)/2]))
		}, ErrUnusable},
		"of another program": {func(t *testing.T, path string) {
			execAndReadVersion(t, path, "CREATE TABLE notes (id INTEGER)")
		}, ErrUnusable},
		"of a newer version": {func(t *testing.T, path string) {
			execAndReadVersion(t, path, "PRAGMA application_id = 0x504F5331; PRAGMA user_version = 9999")
		}, ErrNewer},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			copied := filepath.Join(t.TempDir(), copiedName)
			test.write(t, copied)
			if err := CheckCopy(t.Context(), copied); !errors.Is(err, test.want) {
				t.Errorf("CheckCopy = %v, want %v", err, test.want)
			}
		})
	}
}

// A copy that is good but whose data does not fit in the tables of today.
func TestReplaceLeavesEverythingAsItWasIfTheCopyCannotBeUsed(t *testing.T) {
	connection, dir := connect(t, "MINE")
	copied := filepath.Join(dir, copiedName)
	execAndReadVersion(t, copied, "PRAGMA application_id = 0x504F5331; PRAGMA user_version = 10; CREATE TABLE products (id INTEGER)")

	if _, err := connection.Replace(t.Context(), copiedName, nil, nil); err == nil {
		t.Fatal("Replace succeeded")
	}
	checkVariable(t, connection, "MINE")
	if err := connection.Close(); err != nil {
		t.Fatal(err)
	}
	if names := listFolder(t, dir); !slices.Equal(names, []string{"backups", "pos.db", "pos.db.made"}) {
		t.Errorf("files = %q", names)
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestADatabaseThatIsGoneIsNotTakenForTheFirstOne(t *testing.T) {
	connection, dir := connect(t, "LOST")
	copyInto(t, connection, dir)
	if err := connection.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "pos.db")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	reopen := func() *Connection {
		connection := NewConnection(path, "pc")
		t.Cleanup(func() { connection.Close() })
		return connection
	}

	connection = reopen()
	for range 2 {
		if _, err := connection.Get(t.Context()); !errors.Is(err, ErrMissing) {
			t.Fatalf("got %v, want ErrMissing", err)
		}
	}
	if _, err := os.Stat(path); err == nil {
		t.Error("an empty one took its place")
	}
	replaceWithCopied(t, connection)
	checkVariable(t, connection, "LOST")

	// The user may also want to go on without it, and only then.
	if err := connection.StartOver(t.Context()); err != nil {
		t.Fatal(err)
	}
	checkVariable(t, connection, "LOST")
	if err := errors.Join(connection.Close(), os.Remove(path), os.WriteFile(path+"-wal", []byte("left"), 0o600)); err != nil {
		t.Fatal(err)
	}
	connection = reopen()
	if err := connection.StartOver(t.Context()); err != nil {
		t.Fatal(err)
	}
	db, err := connection.Get(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	checkQuery(t, db, "variables that the user made", "SELECT count(*) FROM variables WHERE id = 'mine'", "0")
	left := listFolder(t, filepath.Join(dir, backupFolder))
	if !slices.ContainsFunc(left, func(name string) bool { return strings.HasSuffix(name, "-wal") }) {
		t.Errorf("what was left of it is not in %q", left)
	}
}

func TestADatabaseOfANewerVersionIsToldApart(t *testing.T) {
	connection, dir := connect(t, "NEW")
	db, err := connection.Get(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("PRAGMA user_version = 9999"); err != nil {
		t.Fatal(err)
	}
	if err := connection.Close(); err != nil {
		t.Fatal(err)
	}
	connection = NewConnection(filepath.Join(dir, "pos.db"), "pc")
	defer connection.Close()
	if _, err := connection.Get(t.Context()); !errors.Is(err, ErrNewer) {
		t.Errorf("got %v, want ErrNewer", err)
	}
}

func TestUseDoesNotWaitForAReplacementLongerThanAsked(t *testing.T) {
	connection, dir := connect(t, "KEPT")
	copyInto(t, connection, dir)
	started, end := make(chan struct{}), make(chan struct{})
	replaced := make(chan error, 1)
	go func() {
		_, err := connection.Replace(t.Context(), copiedName, nil, func(context.Context, string) error {
			close(started)
			<-end
			return nil
		})
		replaced <- err
	}()
	<-started
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	used := make(chan error, 1)
	go func() { used <- connection.Use(ctx, func(*sql.DB) { t.Error("it was used meanwhile") }) }()
	select {
	case err := <-used:
		if !errors.Is(err, ErrBusy) {
			t.Errorf("got %v, want ErrBusy", err)
		}
	case <-time.After(5 * time.Second):
		t.Error("it goes on waiting")
	}
	close(end)
	if err := <-replaced; err != nil {
		t.Fatal(err)
	}
	checkVariable(t, connection, "KEPT")
}
