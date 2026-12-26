package payments

import (
	"database/sql"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"pos/internal/database"
)

func openDatabase(t *testing.T) *sql.DB {
	t.Helper()
	db, err := database.Open(t.Context(), filepath.Join(t.TempDir(), "pos.db"), "pc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func checkSettings(t *testing.T, db *sql.DB, want Settings) {
	t.Helper()
	if got, err := Get(t.Context(), db); err != nil || got != want {
		t.Errorf("got %+v, %v; want %+v", got, err, want)
	}
}

func recorded(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query("SELECT replace(data, run_id, 'RUN') FROM events WHERE type = ? ORDER BY position", ChangeType)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var list []string
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			t.Fatal(err)
		}
		list = append(list, data)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return list
}

func TestSettings(t *testing.T) {
	db := openDatabase(t)
	checkSettings(t, db, Settings{CashStepCents: 1_000})
	for _, step := range []int64{1_000, 5_000, 5_000, 1} {
		if err := Save(t.Context(), db, Settings{CashStepCents: step}); err != nil {
			t.Fatal(err)
		}
		checkSettings(t, db, Settings{CashStepCents: step})
	}
	for _, step := range []int64{-1, 0, 100, 1_001} {
		if err := Save(t.Context(), db, Settings{CashStepCents: step}); !errors.Is(err, ErrInvalid) {
			t.Errorf("step of %d: got %v, want ErrInvalid", step, err)
		}
	}

	for _, alias := range []string{"corto", "con espacio", "uno.que.es.muy.largo.1", "ñandu.mp", "123456789012345678901"} {
		if err := Save(t.Context(), db, Settings{CashStepCents: 1, TransferAlias: alias}); !errors.Is(err, ErrInvalid) {
			t.Errorf("alias %q: got %v, want ErrInvalid", alias, err)
		}
	}
	for _, alias := range []string{"0000003100012345678901", "kiosco.mp"} {
		if err := Save(t.Context(), db, Settings{CashStepCents: 1, TransferAlias: alias}); err != nil {
			t.Fatal(err)
		}
		checkSettings(t, db, Settings{CashStepCents: 1, TransferAlias: alias})
	}

	// The text is checked whole, because other PCs will read it and it can never change.
	want := []string{
		`{"id":"payment_settings","changes":{"cashStepCents":{"value":5000,"replaces":[]}}}`,
		`{"id":"payment_settings","changes":{"cashStepCents":{"value":1,"replaces":["RUN:1"]}}}`,
		`{"id":"payment_settings","changes":{"transferAlias":{"value":"0000003100012345678901","replaces":[]}}}`,
		`{"id":"payment_settings","changes":{"transferAlias":{"value":"kiosco.mp","replaces":["RUN:3"]}}}`,
	}
	if got := recorded(t, db); !slices.Equal(got, want) {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
