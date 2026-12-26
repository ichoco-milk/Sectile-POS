package database

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// ownRows are what only this PC has and no event says, by its table. The other database is there as "previous".
var ownRows = []struct{ table, copy string }{
	{"products", "SELECT * FROM previous.products WHERE is_example = 1"},
	{"sales", "SELECT * FROM previous.sales WHERE is_example = 1"},
	{"sale_items", "SELECT * FROM previous.sale_items WHERE sale_id IN (SELECT id FROM previous.sales WHERE is_example = 1)"},
	{"payments", "SELECT * FROM previous.payments WHERE sale_id IN (SELECT id FROM previous.sales WHERE is_example = 1)"},
	{"memberships", "SELECT * FROM previous.memberships"},
	{"peers", "SELECT * FROM previous.peers"},
	{"backup_folder", "SELECT * FROM previous.backup_folder"},
}

// CopyOwn gives a database what no event says from that of path, which has to be of the same version. If some cannot be read, it
// goes on with the rest.
func CopyOwn(ctx context.Context, db *sql.DB, path string) error {
	previous, err := Read(path)
	if err != nil {
		return err
	}
	version, err := schemaVersion(ctx, previous)
	if err := errors.Join(err, previous.Close()); err != nil {
		return err
	}
	if version != SchemaVersion() {
		return fmt.Errorf("its schema version is %d, want %d", version, SchemaVersion())
	}

	// Only this connection sees the other database.
	conn, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	if _, err := conn.ExecContext(ctx, "ATTACH DATABASE ? AS previous", path); err != nil {
		return fmt.Errorf("attach %s: %w", path, err)
	}
	var failures []error
	for _, rows := range ownRows {
		if _, err := conn.ExecContext(ctx, "INSERT OR REPLACE INTO main."+rows.table+" "+rows.copy); err != nil {
			failures = append(failures, fmt.Errorf("copy from %s: %w", rows.table, err))
		}
	}
	_, err = conn.ExecContext(ctx, "DETACH DATABASE previous")
	return errors.Join(errors.Join(failures...), err)
}
