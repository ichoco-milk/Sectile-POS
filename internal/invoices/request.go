package invoices

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"

	"pos/internal/arca"
	"pos/internal/events"
	"pos/internal/sales"
	"pos/internal/store"
)

// Request asks for the invoice of a sale, and returns its ID. If the sale already has one that is not rejected, it returns
// that one.
func (o *Office) Request(ctx context.Context, db *sql.DB, saleID string, receiver Receiver) (string, error) {
	isTest := o.keyring.IsTest()
	state := o.keyring.State(isTest)
	receiver.Name, receiver.Address = strings.TrimSpace(receiver.Name), strings.TrimSpace(receiver.Address)
	if err := receiver.check(); err != nil {
		return "", err
	}
	var id string
	err := events.InTransaction(ctx, db, func(queries *store.Queries) error {
		var err error
		if id, err = findLive(ctx, queries, saleID, isTest, nil); err != nil || id != "" {
			return err
		}
		settings, err := readSettings(ctx, queries)
		if err != nil {
			return err
		}
		if !isReady(settings, state) {
			return ErrNotReady
		}
		if err := checkSale(ctx, queries, saleID); err != nil {
			return err
		}
		request, err := newRequest(ctx, queries, saleID, settings, receiver)
		if err != nil {
			return err
		}
		id = uuid.NewString()
		request.ID, request.IsTest, request.PointOfSale = id, isTest, state.PointOfSale
		return record(ctx, queries, RequestedType, id, request)
	})
	if err != nil {
		return "", fmt.Errorf("ask for the invoice of sale %s: %w", saleID, err)
	}
	o.Wake()
	return id, nil
}

func isReady(settings Settings, state AccessState) bool {
	isMine := state.CertificateCUIT == "" || state.CertificateCUIT == settings.CUIT
	return settings.Condition != "" && state.HasCertificate && isMine && state.PointOfSale > 0
}

func checkSale(ctx context.Context, queries *store.Queries, id string) error {
	sale, err := queries.GetSale(ctx, id)
	if errors.Is(err, sql.ErrNoRows) {
		return sales.ErrNotFound
	}
	if err != nil {
		return err
	}
	if sale.CancelledAt != nil {
		return ErrSaleCancelled
	}
	return nil
}

func newRequest(ctx context.Context, queries *store.Queries, saleID string, settings Settings, receiver Receiver) (requested, error) {
	sold, err := sales.ListSold(ctx, queries, saleID)
	if err != nil {
		return requested{}, err
	}
	payments, err := queries.ListPayments(ctx, saleID)
	if err != nil {
		return requested{}, err
	}
	var paid int64
	for _, payment := range payments {
		paid += payment.AmountCents
	}
	if len(sold) == 0 || paid == 0 {
		return requested{}, ErrNothingToInvoice
	}
	if receiver.DocType == arca.DocNone && paid >= settings.IdentifyFromCents {
		return requested{}, ErrMustIdentify
	}
	if receiver.DocType == arca.DocCUIT && strconv.FormatInt(receiver.DocNumber, 10) == settings.CUIT {
		return requested{}, fmt.Errorf("%w: the shop cannot invoice itself", ErrInvalid)
	}
	items, err := newItems(sold, settings)
	if err != nil {
		return requested{}, err
	}
	return requested{
		SaleID: saleID, Type: typeFor(settings.Condition, receiver.Condition), Issuer: settings.Issuer, Receiver: receiver,
		Items: items, Amounts: newAmounts(items, paid, settings.Condition),
	}, nil
}

// typeFor returns that of the invoice of a customer. Those who can use its IVA get an A.
func typeFor(issuer IssuerCondition, receiver arca.Condition) arca.Type {
	switch {
	case issuer == IssuerMonotributo:
		return arca.InvoiceC
	case needsCUIT(receiver):
		return arca.InvoiceA
	default:
		return arca.InvoiceB
	}
}

func needsCUIT(condition arca.Condition) bool {
	switch condition {
	case arca.ConditionRegistered, arca.ConditionMonotributo, arca.ConditionSocialTaxpayer, arca.ConditionPromotedTaxpayer:
		return true
	}
	return false
}

func (r Receiver) check() error {
	switch r.Condition {
	case arca.ConditionRegistered, arca.ConditionExempt, arca.ConditionFinalConsumer, arca.ConditionMonotributo,
		arca.ConditionNotCategorized, arca.ConditionSocialTaxpayer, arca.ConditionNotReached, arca.ConditionPromotedTaxpayer:
	default:
		return fmt.Errorf("%w: unknown condition of the customer %d", ErrInvalid, r.Condition)
	}
	switch r.DocType {
	case arca.DocNone:
		if r.DocNumber != 0 || r.Condition != arca.ConditionFinalConsumer {
			return fmt.Errorf("%w: only a final consumer can go without a document", ErrInvalid)
		}
	case arca.DocDNI:
		if r.DocNumber < 100_000 || r.DocNumber > 99_999_999 {
			return fmt.Errorf("%w: %d is not a DNI", ErrInvalid, r.DocNumber)
		}
	case arca.DocCUIT:
		if !IsCUIT(strconv.FormatInt(r.DocNumber, 10)) {
			return fmt.Errorf("%w: %d is not a CUIT", ErrInvalid, r.DocNumber)
		}
	default:
		return fmt.Errorf("%w: unknown document %d", ErrInvalid, r.DocType)
	}
	if needsCUIT(r.Condition) && r.DocType != arca.DocCUIT {
		return fmt.Errorf("%w: that customer needs a CUIT", ErrInvalid)
	}
	if r.DocType != arca.DocNone && r.Name == "" {
		return fmt.Errorf("%w: the customer needs a name", ErrInvalid)
	}
	if utf8.RuneCountInString(r.Name) > maxTextChars || utf8.RuneCountInString(r.Address) > maxTextChars {
		return fmt.Errorf("%w: the name and the address can have up to %d characters", ErrInvalid, maxTextChars)
	}
	return nil
}

// findLive returns the ID of the invoice of a sale that is pending or authorized, or nothing. With an invoice, it is that
// of its credit note.
func findLive(ctx context.Context, queries *store.Queries, saleID string, isTest bool, credited *string) (string, error) {
	rows, err := queries.ListInvoicesOfSale(ctx, saleID)
	if err != nil {
		return "", err
	}
	for _, row := range rows {
		isSame := credited == nil && row.CreditedID == nil || credited != nil && row.CreditedID != nil && *credited == *row.CreditedID
		isLive := row.Status == string(StatusPending) || row.Status == string(StatusAuthorized)
		if isSame && isLive && row.IsTest == isTest {
			return row.ID, nil
		}
	}
	return "", nil
}

// RequestCredit asks for the credit note that undoes the invoice of a cancelled sale, and returns its ID. If there is one,
// it returns that one.
func (o *Office) RequestCredit(ctx context.Context, db *sql.DB, invoiceID string) (string, error) {
	var id string
	err := events.InTransaction(ctx, db, func(queries *store.Queries) error {
		row, request, err := find(ctx, queries, invoiceID)
		if err != nil {
			return err
		}
		if id, err = findLive(ctx, queries, row.SaleID, row.IsTest, &row.ID); err != nil || id != "" {
			return err
		}
		if row.Status != string(StatusAuthorized) || row.CreditedID != nil {
			return fmt.Errorf("%w: only an authorized invoice can be undone", ErrInvalid)
		}
		if err := checkSale(ctx, queries, row.SaleID); !errors.Is(err, ErrSaleCancelled) {
			if err == nil {
				err = ErrSaleNotCancelled
			}
			return err
		}
		settings, err := readSettings(ctx, queries)
		if err != nil {
			return err
		}
		state := o.keyring.State(row.IsTest)
		if !isReady(settings, state) || settings.CUIT != request.Issuer.CUIT {
			return ErrNotReady
		}
		id = uuid.NewString()
		request.ID, request.Type, request.PointOfSale = id, request.Type.Credit(), state.PointOfSale
		request.Credited = &credited{ID: row.ID, Type: arca.Type(row.Type), PointOfSale: row.PointOfSale, Number: *row.Number, Day: *row.Day}
		return record(ctx, queries, RequestedType, id, request)
	})
	if err != nil {
		return "", fmt.Errorf("ask for the credit note of invoice %s: %w", invoiceID, err)
	}
	o.Wake()
	return id, nil
}

// Discard gives up an invoice that was not sent. It returns ErrAlreadySent if it may have been.
func (o *Office) Discard(ctx context.Context, db *sql.DB, id string) error {
	err := events.InTransaction(ctx, db, func(queries *store.Queries) error {
		row, _, err := find(ctx, queries, id)
		if err != nil {
			return err
		}
		if row.Status == string(StatusDiscarded) {
			return nil
		}
		if row.Status != string(StatusPending) || row.Number != nil {
			return ErrAlreadySent
		}
		return record(ctx, queries, DiscardedType, id, discarded{ID: id})
	})
	if err != nil {
		return fmt.Errorf("discard invoice %s: %w", id, err)
	}
	return nil
}
