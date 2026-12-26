package invoices

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"pos/internal/arca"
	"pos/internal/events"
	"pos/internal/store"
)

// The types of the events about an invoice. ListInvoiceEvents and an index have them too.
const (
	RequestedType  = "invoice_requested"
	SentType       = "invoice_sent"
	AuthorizedType = "invoice_authorized"
	RejectedType   = "invoice_rejected"
	DiscardedType  = "invoice_discarded"
)

// Appliers are those of the events of this package.
var Appliers = []events.Applier{
	events.NewApplier(SettingsType, applySettings),
	events.NewApplier(RequestedType, func(ctx context.Context, queries *store.Queries, _ events.Event, data requested) error {
		return apply(ctx, queries, data.ID)
	}),
	events.NewApplier(SentType, func(ctx context.Context, queries *store.Queries, _ events.Event, data sent) error {
		return apply(ctx, queries, data.ID)
	}),
	events.NewApplier(AuthorizedType, func(ctx context.Context, queries *store.Queries, _ events.Event, data authorized) error {
		return apply(ctx, queries, data.ID)
	}),
	events.NewApplier(RejectedType, func(ctx context.Context, queries *store.Queries, _ events.Event, data rejected) error {
		return apply(ctx, queries, data.ID)
	}),
	events.NewApplier(DiscardedType, func(ctx context.Context, queries *store.Queries, _ events.Event, data discarded) error {
		return apply(ctx, queries, data.ID)
	}),
}

// These are the events. Other PCs will read them, and they are never written again: a field can be added, but not renamed
// nor given another meaning.

// requested has all that the invoice says, except what ARCA gives. So it does not change if the shop moves, for example.
type requested struct {
	ID     string `json:"id"`
	SaleID string `json:"saleId"`
	// IsTest tells that it is for the environment for tests of ARCA.
	IsTest      bool      `json:"isTest"`
	Type        arca.Type `json:"type"`
	PointOfSale int64     `json:"pointOfSale"`
	// Credited is the invoice that a credit note undoes. It is not there in the others.
	Credited *credited `json:"credited,omitempty"`
	Issuer   Issuer    `json:"issuer"`
	Receiver Receiver  `json:"receiver"`
	Items    []Item    `json:"items"`
	Amounts
}

type credited struct {
	ID          string    `json:"id"`
	Type        arca.Type `json:"type"`
	PointOfSale int64     `json:"pointOfSale"`
	Number      int64     `json:"number"`
	Day         string    `json:"day"`
}

// sent is recorded before ARCA is asked for the CAE. If the answer is lost, this PC knows which number to ask about.
type sent struct {
	ID string `json:"id"`
	// Attempt counts those of the invoice, from 1. It tells which one is the last, however wrong the clocks are.
	Attempt int64  `json:"attempt"`
	Number  int64  `json:"number"`
	Day     string `json:"day"`
}

type authorized struct {
	ID     string `json:"id"`
	Number int64  `json:"number"`
	Day    string `json:"day"`
	CAE    string `json:"cae"`
	CAEDue string `json:"caeDue"`
	// Notes are what ARCA did not like of it anyway.
	Notes []note `json:"notes,omitempty"`
}

// rejected is about an attempt, whose number is still free for ARCA.
type rejected struct {
	ID      string `json:"id"`
	Attempt int64  `json:"attempt"`
	Notes   []note `json:"notes"`
}

type note struct {
	Code    int64  `json:"code"`
	Message string `json:"message"`
}

type discarded struct {
	ID string `json:"id"`
}

func newNotes(list []arca.Note) []note {
	notes := []note{}
	for _, item := range list {
		notes = append(notes, note(item))
	}
	return notes
}

// record adds an event about an invoice, and does what it says.
func record(ctx context.Context, queries *store.Queries, eventType, id string, data any) error {
	if _, err := events.Record(ctx, queries, eventType, data); err != nil {
		return err
	}
	return apply(ctx, queries, id)
}

// apply makes the row of an invoice from all that was said about it. After restoring an old copy, a PC can say something
// again that it no longer remembers, and then the first thing comes back from another PC. So the order in which the events
// are here tells nothing.
func apply(ctx context.Context, queries *store.Queries, id string) error {
	list, err := queries.ListInvoiceEvents(ctx, id)
	if err != nil {
		return fmt.Errorf("read what was said about invoice %s: %w", id, err)
	}
	row, err := newRow(list)
	if err != nil {
		return fmt.Errorf("read what was said about invoice %s: %w", id, err)
	}
	if err := queries.SaveInvoice(ctx, row); err != nil {
		return fmt.Errorf("save invoice %s: %w", id, err)
	}
	return nil
}

func newRow(list []store.Event) (store.SaveInvoiceParams, error) {
	var row store.SaveInvoiceParams
	var request requested
	var last sent
	var authorizations []authorized
	var rejections []rejected
	isDiscarded := false
	for _, event := range list {
		var err error
		switch event.Type {
		case RequestedType:
			err = json.Unmarshal([]byte(event.Data), &request)
			row.RunID, row.EventNumber, row.RequestedAt = event.RunID, event.Number, event.OccurredAt
		case SentType:
			var data sent
			err = json.Unmarshal([]byte(event.Data), &data)
			if data.Attempt > last.Attempt {
				last = data
			}
		case AuthorizedType:
			var data authorized
			err = json.Unmarshal([]byte(event.Data), &data)
			authorizations = append(authorizations, data)
		case RejectedType:
			var data rejected
			err = json.Unmarshal([]byte(event.Data), &data)
			rejections = append(rejections, data)
		case DiscardedType:
			isDiscarded = true
		}
		if err != nil {
			return row, err
		}
	}
	if row.RunID == "" {
		return row, events.ErrMissing
	}

	row.ID, row.SaleID, row.IsTest, row.Type = request.ID, request.SaleID, request.IsTest, int64(request.Type)
	row.PointOfSale, row.TotalCents, row.Attempt = request.PointOfSale, request.TotalCents, last.Attempt
	if request.Credited != nil {
		row.CreditedID = &request.Credited.ID
	}
	if last.Attempt > 0 {
		row.Number, row.Day = &last.Number, &last.Day
	}
	notes := []note{}
	isLast := func(data rejected) bool { return data.Attempt == last.Attempt }
	switch i := slices.IndexFunc(rejections, isLast); {
	case len(authorizations) > 0:
		// There is only one, unless ARCA was asked twice in spite of everything.
		first := slices.MinFunc(authorizations, func(a, b authorized) int { return cmp.Compare(a.Number, b.Number) })
		row.Status, row.Number, row.Day, row.Cae, row.CaeDue = string(StatusAuthorized), &first.Number, &first.Day, &first.CAE, &first.CAEDue
		notes = append(notes, first.Notes...)
	case i >= 0:
		row.Status = string(StatusRejected)
		notes = append(notes, rejections[i].Notes...)
	case isDiscarded:
		row.Status = string(StatusDiscarded)
	default:
		row.Status = string(StatusPending)
	}
	encoded, err := json.Marshal(notes)
	row.Notes = string(encoded)
	return row, err
}
