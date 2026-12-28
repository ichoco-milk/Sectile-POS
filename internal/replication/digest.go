package replication

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"

	"pos/internal/database"
	"pos/internal/events"
	"pos/internal/store"
)

// Digest sums up what the tables of a PC say. They depend only on the events, so two PCs with the same Source have to have
// the same Tables.
type Digest struct {
	// Source is that of the events that the PC has, the ones that its app did not understand, and the version of its tables.
	Source []byte `json:"source"`
	Tables []byte `json:"tables"`
}

// ReadDigest returns that of this PC.
func ReadDigest(ctx context.Context, db *sql.DB) (Digest, error) {
	var digest Digest
	err := events.InSnapshot(ctx, db, func(queries *store.Queries) error {
		progress, err := readProgress(ctx, queries)
		if err != nil {
			return err
		}
		// The other PCs do not hear of a run until it has an event.
		maps.DeleteFunc(progress, func(_ string, last int64) bool { return last == 0 })
		unapplied, err := queries.ListUnappliedEvents(ctx)
		if err != nil {
			return fmt.Errorf("list the events that were not applied: %w", err)
		}

		products, productsErr := queries.ListAllProducts(ctx)
		variables, variablesErr := queries.ListVariables(ctx)
		settings, settingsErr := queries.GetPaymentSettings(ctx)
		// They are too many to read them all, and one that is there says the same everywhere.
		sales, salesErr := queries.CountSales(ctx)
		issuer, issuerErr := queries.GetInvoiceSettings(ctx)
		receipt, receiptErr := queries.GetReceiptDesign(ctx)
		// An image never changes.
		images, imagesErr := queries.ListReceiptImageIDs(ctx)
		dismissed, dismissedErr := queries.ListDismissedProducts(ctx)
		invoices, invoicesErr := queries.CountInvoicesByStatus(ctx)
		if err := errors.Join(productsErr, variablesErr, settingsErr, salesErr, issuerErr, receiptErr, imagesErr, dismissedErr, invoicesErr); err != nil {
			return fmt.Errorf("read what the tables say: %w", err)
		}

		var sourceErr, tablesErr error
		digest.Source, sourceErr = sumUp(database.SchemaVersion(), progress, unapplied)
		digest.Tables, tablesErr = sumUp(products, variables, settings, sales, issuer, receipt, images, dismissed, invoices)
		return errors.Join(sourceErr, tablesErr)
	})
	if err != nil {
		return Digest{}, fmt.Errorf("sum up the tables: %w", err)
	}
	return digest, nil
}

func sumUp(values ...any) ([]byte, error) {
	sum := sha256.New()
	encoder := json.NewEncoder(sum)
	for _, value := range values {
		if err := encoder.Encode(value); err != nil {
			return nil, err
		}
	}
	return sum.Sum(nil), nil
}
