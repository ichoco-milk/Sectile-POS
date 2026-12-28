// Package invoices makes the invoices of what the shop sells, and the credit notes that undo them. ARCA authorizes each one:
// see internal/arca.
//
// To sell does not wait for ARCA. Whoever asks for an invoice gets it pending, and the Office of that PC sends it when it
// can.
package invoices

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"pos/internal/arca"
	"pos/internal/events"
	"pos/internal/sales"
	"pos/internal/store"
)

const (
	PageSize = 50
	// maxToCheck is how many of those that need somebody are listed.
	maxToCheck = 50
)

var (
	// ErrInvalid means that something breaks a rule, which the message explains.
	ErrInvalid  = errors.New("invalid data of an invoice")
	ErrNotFound = errors.New("the invoice does not exist")
	// ErrNotReady means that this PC cannot invoice yet: who invoices, its certificate or its point of sale is missing.
	ErrNotReady = errors.New("this PC is not ready to invoice")
	// ErrWrongCertificate means that a certificate is not for this PC.
	ErrWrongCertificate = errors.New("the certificate is not for this PC")
	// ErrPointTaken means that another PC invoices with that point of sale. With one for both, neither could tell which
	// numbers are its own.
	ErrPointTaken = errors.New("another PC uses that point of sale")
	// ErrNothingToInvoice means that a sale is only of examples, or free.
	ErrNothingToInvoice = errors.New("the sale has nothing to invoice")
	// ErrSaleCancelled means that a sale cannot be invoiced, and ErrSaleNotCancelled that its invoice cannot be undone.
	ErrSaleCancelled    = errors.New("the sale was cancelled")
	ErrSaleNotCancelled = errors.New("the sale was not cancelled")
	// ErrMustIdentify means that for that total the customer has to say who they are.
	ErrMustIdentify = errors.New("the customer has to be identified")
	// ErrUnknownVAT means that a price has an IVA that ARCA does not know.
	ErrUnknownVAT = errors.New("unknown IVA")
	// ErrAlreadySent means that ARCA may have the invoice, so it cannot be left out.
	ErrAlreadySent = errors.New("the invoice may have been sent")
)

// Status is how an invoice is. The table keeps it.
type Status string

const (
	// StatusPending means that ARCA did not answer yet.
	StatusPending    Status = "pending"
	StatusAuthorized Status = "authorized"
	// StatusRejected means that ARCA said why not, and that somebody has to ask for another one.
	StatusRejected Status = "rejected"
	// StatusDiscarded means that somebody no longer wanted it before it was sent.
	StatusDiscarded Status = "discarded"
)

// Need is what somebody has to do about an invoice.
type Need string

const (
	NeedNothing Need = ""
	// NeedRetry means that it was rejected, and there is no other one.
	NeedRetry Need = "retry"
	// NeedCredit means that its sale was cancelled, but there is no credit note.
	NeedCredit Need = "credit"
)

// Receiver is the customer, as it goes in the invoice.
type Receiver struct {
	DocType arca.DocType `json:"docType"`
	// DocNumber is 0 if the customer is not identified.
	DocNumber int64          `json:"docNumber"`
	Condition arca.Condition `json:"condition"`
	Name      string         `json:"name"`
	Address   string         `json:"address"`
}

// Summary is what it takes to tell an invoice from the others.
type Summary struct {
	ID     string
	SaleID string
	// Ticket is that of the sale. It is empty if the sale is not here.
	Ticket      string
	IsTest      bool
	Type        arca.Type
	PointOfSale int64
	// Number and Day are 0 and empty until ARCA is asked about it.
	Number      int64
	Day         string
	RequestedAt time.Time
	Receiver    string
	TotalCents  int64
	Status      Status
	Needs       Need
	// Notes are what ARCA said about it.
	Notes []arca.Note
	// IsHere tells whether this PC is the one that sends it. If not, DeviceName is the one, if it has a name.
	IsHere     bool
	DeviceName string
}

// Invoice is all that one says.
type Invoice struct {
	Summary
	Issuer   Issuer
	Customer Receiver
	Items    []Item
	Amounts
	// Credited is the invoice that a credit note undoes, or nil.
	Credited *Reference
	// CAE and CAEDue are empty unless it is authorized.
	CAE    string
	CAEDue string
}

// Reference is what an invoice is called by.
type Reference struct {
	Type        arca.Type
	PointOfSale int64
	Number      int64
}

// VerifyURL is what the QR code of an authorized invoice has. ARCA shows there whether it is real.
func (i Invoice) VerifyURL() (string, error) {
	cuit, err := strconv.ParseInt(i.Issuer.CUIT, 10, 64)
	if err != nil {
		return "", fmt.Errorf("read the CUIT of the issuer: %w", err)
	}
	cae, err := strconv.ParseInt(i.CAE, 10, 64)
	if err != nil {
		return "", fmt.Errorf("read the CAE: %w", err)
	}
	content, err := json.Marshal(struct {
		Version     int          `json:"ver"`
		Day         string       `json:"fecha"`
		CUIT        int64        `json:"cuit"`
		PointOfSale int64        `json:"ptoVta"`
		Type        arca.Type    `json:"tipoCmp"`
		Number      int64        `json:"nroCmp"`
		Total       json.Number  `json:"importe"`
		Currency    string       `json:"moneda"`
		Rate        int          `json:"ctz"`
		DocType     arca.DocType `json:"tipoDocRec"`
		DocNumber   int64        `json:"nroDocRec"`
		CodeType    string       `json:"tipoCodAut"`
		CAE         int64        `json:"codAut"`
	}{
		1, i.Day, cuit, i.PointOfSale, i.Type, i.Number,
		json.Number(fmt.Sprintf("%d.%02d", i.Amounts.TotalCents/100, i.Amounts.TotalCents%100)),
		"PES", 1, i.Customer.DocType, i.Customer.DocNumber, "E", cae,
	})
	if err != nil {
		return "", fmt.Errorf("encode the QR code: %w", err)
	}
	return "https://www.arca.gob.ar/fe/qr/?p=" + base64.StdEncoding.EncodeToString(content), nil
}

// Page is some of the invoices.
type Page struct {
	// Invoices start with the last one.
	Invoices []Summary
	// Number starts at 1, and Count is 1 if there are none.
	Number int64
	Count  int64
}

// List returns a page, or the last one if there are fewer.
func (o *Office) List(ctx context.Context, db *sql.DB, requested int64) (Page, error) {
	var page Page
	err := events.InSnapshot(ctx, db, func(queries *store.Queries) error {
		total, err := queries.CountInvoices(ctx)
		if err != nil {
			return err
		}
		page.Count = max(1, (total+PageSize-1)/PageSize)
		page.Number = min(max(1, requested), page.Count)
		rows, err := queries.ListInvoices(ctx, store.ListInvoicesParams{PageSize: PageSize, Skip: (page.Number - 1) * PageSize})
		page.Invoices = o.newSummaries(rows)
		return err
	})
	if err != nil {
		return Page{}, fmt.Errorf("list the invoices: %w", err)
	}
	return page, nil
}

// ListToCheck returns those that somebody has to do something about.
func (o *Office) ListToCheck(ctx context.Context, db *sql.DB) ([]Summary, error) {
	rows, err := store.New(db).ListInvoicesToCheck(ctx, store.ListInvoicesToCheckParams{IsTest: o.keyring.IsTest(), Count: maxToCheck})
	if err != nil {
		return nil, fmt.Errorf("list the invoices to check: %w", err)
	}
	return o.newSummaries(rows), nil
}

// ListOfSale returns those of a sale, the last one first.
func (o *Office) ListOfSale(ctx context.Context, db *sql.DB, saleID string) ([]Summary, error) {
	rows, err := store.New(db).ListInvoicesOfSale(ctx, saleID)
	if err != nil {
		return nil, fmt.Errorf("list the invoices of sale %s: %w", saleID, err)
	}
	return o.newSummaries(rows), nil
}

// ListNotInvoiced returns those of some sales that this PC could still invoice, or none if it does not invoice.
func (o *Office) ListNotInvoiced(ctx context.Context, db *sql.DB, saleIDs []string) ([]string, error) {
	isTest := o.keyring.IsTest()
	settings, err := GetSettings(ctx, db)
	if err != nil || !isReady(settings, o.keyring.State(isTest)) {
		return nil, err
	}
	asked, err := json.Marshal(saleIDs)
	if err != nil {
		return nil, fmt.Errorf("encode the IDs of the sales: %w", err)
	}
	ids, err := store.New(db).ListSalesWithoutInvoice(ctx, store.ListSalesWithoutInvoiceParams{SaleIds: string(asked), IsTest: isTest})
	if err != nil {
		return nil, fmt.Errorf("list the sales without an invoice: %w", err)
	}
	return ids, nil
}

func (o *Office) newSummaries(rows []store.ListedInvoice) []Summary {
	list := make([]Summary, len(rows))
	for i, row := range rows {
		list[i] = Summary{
			ID: row.ID, SaleID: row.SaleID, IsTest: row.IsTest, Type: arca.Type(row.Type), PointOfSale: row.PointOfSale,
			RequestedAt: time.UnixMilli(row.RequestedAt), Receiver: row.Receiver, TotalCents: row.TotalCents,
			Status: Status(row.Status), Needs: Need(row.Needs), Notes: decodeNotes(row.Notes),
			IsHere: row.DeviceID == o.connection.DeviceID(), DeviceName: row.DeviceName,
		}
		if row.TicketLetter != "" {
			list[i].Ticket = sales.FormatTicket(row.TicketLetter, row.TicketNumber)
		}
		if row.Number != nil && row.Day != nil {
			list[i].Number, list[i].Day = *row.Number, *row.Day
		}
	}
	return list
}

// decodeNotes leaves out what cannot be read, because only this app writes it.
func decodeNotes(encoded string) []arca.Note {
	var notes []note
	if err := json.Unmarshal([]byte(encoded), &notes); err != nil {
		return nil
	}
	list := make([]arca.Note, len(notes))
	for i, one := range notes {
		list[i] = arca.Note(one)
	}
	return list
}

// Get returns ErrNotFound if there is no such invoice.
func (o *Office) Get(ctx context.Context, db *sql.DB, id string) (Invoice, error) {
	var invoice Invoice
	err := events.InSnapshot(ctx, db, func(queries *store.Queries) error {
		row, request, err := find(ctx, queries, id)
		if err != nil {
			return err
		}
		rows, err := queries.ListInvoicesOfSale(ctx, row.SaleID)
		if err != nil {
			return err
		}
		for _, summary := range o.newSummaries(rows) {
			if summary.ID == id {
				invoice.Summary = summary
			}
		}
		invoice.Issuer, invoice.Customer, invoice.Items, invoice.Amounts = request.Issuer, request.Receiver, request.Items, request.Amounts
		if credited := request.Credited; credited != nil {
			invoice.Credited = &Reference{credited.Type, credited.PointOfSale, credited.Number}
		}
		if row.Cae != nil && row.CaeDue != nil {
			invoice.CAE, invoice.CAEDue = *row.Cae, *row.CaeDue
		}
		return nil
	})
	if err != nil {
		return Invoice{}, fmt.Errorf("read invoice %s: %w", id, err)
	}
	return invoice, nil
}

func find(ctx context.Context, queries *store.Queries, id string) (store.Invoice, requested, error) {
	row, err := queries.GetInvoice(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return store.Invoice{}, requested{}, ErrNotFound
	}
	if err != nil {
		return store.Invoice{}, requested{}, err
	}
	var request requested
	if err := json.Unmarshal([]byte(row.Data), &request); err != nil {
		return store.Invoice{}, requested{}, fmt.Errorf("read what was asked for: %w", err)
	}
	return row.Invoice, request, nil
}
