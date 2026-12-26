package api

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"pos/internal/api/contract"
	"pos/internal/arca"
	"pos/internal/invoices"
	"pos/internal/qr"
	"pos/internal/sales"
)

const (
	maxInvoiceBytes = 64 << 10
	// invoiceCheckTimeout is less than what the frontend waits.
	invoiceCheckTimeout = 60 * time.Second
)

func handleListInvoices(logger *slog.Logger, office *invoices.Office) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		requested, err := requestedPage(r)
		if err != nil {
			writeInvalidRequest(w, err)
			return
		}
		page, err := office.List(r.Context(), db, requested)
		if err != nil {
			writeDatabaseUnavailable(w, logger, err)
			return
		}
		var toCheck []invoices.Summary
		if page.Number == 1 {
			if toCheck, err = office.ListToCheck(r.Context(), db); err != nil {
				writeDatabaseUnavailable(w, logger, err)
				return
			}
		}
		writeJSON(w, http.StatusOK, contract.InvoicesResponse{
			ToCheck: newInvoiceSummaries(toCheck), Invoices: newInvoiceSummaries(page.Invoices), Page: page.Number, PageCount: page.Count,
		})
	}
}

func handleListSaleInvoices(logger *slog.Logger, office *invoices.Office) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		writeSaleInvoices(w, r, db, logger, office, r.PathValue("id"))
	}
}

func writeSaleInvoices(w http.ResponseWriter, r *http.Request, db *sql.DB, logger *slog.Logger, office *invoices.Office, saleID string) {
	list, err := office.ListOfSale(r.Context(), db, saleID)
	if err != nil {
		writeDatabaseUnavailable(w, logger, err)
		return
	}
	writeJSON(w, http.StatusOK, contract.SaleInvoicesResponse{Invoices: newInvoiceSummaries(list)})
}

func newInvoiceSummaries(list []invoices.Summary) []contract.InvoiceSummary {
	summaries := make([]contract.InvoiceSummary, len(list))
	for i, invoice := range list {
		summaries[i] = newInvoiceSummary(invoice)
	}
	return summaries
}

func newInvoiceSummary(invoice invoices.Summary) contract.InvoiceSummary {
	summary := contract.InvoiceSummary{
		ID: invoice.ID, SaleID: invoice.SaleID, Ticket: invoice.Ticket, IsTest: invoice.IsTest,
		Letter: invoice.Type.Letter(), IsCredit: invoice.Type.IsCredit(), RequestedAt: invoice.RequestedAt,
		Receiver: invoice.Receiver, TotalCents: invoice.TotalCents, Status: contract.InvoiceStatus(invoice.Status),
		Needs: contract.InvoiceNeed(invoice.Needs), Notes: make([]string, len(invoice.Notes)),
		CanDiscard: invoice.Status == invoices.StatusPending && invoice.Number == 0,
		DeviceName: invoice.DeviceName, IsHere: invoice.IsHere,
	}
	if invoice.IsHere {
		summary.DeviceName = ""
	}
	if invoice.Status == invoices.StatusAuthorized {
		summary.Number = formatInvoiceNumber(invoice.PointOfSale, invoice.Number)
	}
	for i, note := range invoice.Notes {
		summary.Notes[i] = note.Message
	}
	return summary
}

// formatInvoiceNumber writes it as ARCA does.
func formatInvoiceNumber(pointOfSale, number int64) string {
	return fmt.Sprintf("%05d-%08d", pointOfSale, number)
}

func handleGetInvoice(logger *slog.Logger, office *invoices.Office) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		invoice, err := office.Get(r.Context(), db, r.PathValue("id"))
		if err != nil {
			writeInvoiceError(w, logger, err)
			return
		}
		response, err := newInvoiceResponse(invoice)
		if err != nil {
			logger.Error("invoice not drawn", "request_id", requestID(w), "error", err)
			writeError(w, http.StatusInternalServerError, contract.ErrorCodeInternal, "The invoice cannot be drawn.")
			return
		}
		writeJSON(w, http.StatusOK, response)
	}
}

func newInvoiceResponse(invoice invoices.Invoice) (contract.Invoice, error) {
	response := contract.Invoice{
		InvoiceSummary: newInvoiceSummary(invoice.Summary),
		TypeCode:       fmt.Sprintf("%02d", invoice.Type),
		Day:            invoice.Day,
		Issuer:         newInvoiceIssuer(invoice.Issuer),
		Customer: contract.InvoiceCustomer{
			DocType: int64(invoice.Customer.DocType), DocNumber: invoice.Customer.DocNumber,
			Condition: int64(invoice.Customer.Condition), Name: invoice.Customer.Name, Address: invoice.Customer.Address,
		},
		Items:       make([]contract.InvoiceItem, len(invoice.Items)),
		NetCents:    invoice.NetCents,
		ExemptCents: invoice.ExemptCents,
		VAT:         make([]contract.InvoiceVAT, len(invoice.VAT)),
		CAE:         invoice.CAE,
		CAEDue:      invoice.CAEDue,
	}
	for i, item := range invoice.Items {
		response.Items[i] = contract.InvoiceItem(item)
	}
	for i, vat := range invoice.VAT {
		response.VAT[i] = contract.InvoiceVAT(vat)
	}
	if credited := invoice.Credited; credited != nil {
		response.Credited = credited.Type.Letter() + " " + formatInvoiceNumber(credited.PointOfSale, credited.Number)
	}
	if invoice.Status != invoices.StatusAuthorized {
		return response, nil
	}
	url, err := invoice.VerifyURL()
	if err != nil {
		return contract.Invoice{}, err
	}
	code, err := qr.New(url)
	if err != nil {
		return contract.Invoice{}, err
	}
	response.QR = &contract.QRCode{Size: code.Size, Path: code.Path()}
	return response, nil
}

func newInvoiceIssuer(issuer invoices.Issuer) contract.InvoiceIssuer {
	return contract.InvoiceIssuer{
		Condition: contract.IssuerCondition(issuer.Condition), CUIT: issuer.CUIT, Name: issuer.Name, Address: issuer.Address,
		GrossIncome: issuer.GrossIncome, StartedOn: issuer.StartedOn,
	}
}

func handleRequestInvoice(logger *slog.Logger, office *invoices.Office) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		var input contract.InvoiceCustomer
		if err := decodeJSON(w, r, maxInvoiceBytes, &input); err != nil {
			writeInvalidRequest(w, err)
			return
		}
		_, err := office.Request(r.Context(), db, r.PathValue("id"), invoices.Receiver{
			DocType: arca.DocType(input.DocType), DocNumber: input.DocNumber, Condition: arca.Condition(input.Condition),
			Name: input.Name, Address: input.Address,
		})
		if err != nil {
			writeInvoiceError(w, logger, err)
			return
		}
		writeSaleInvoices(w, r, db, logger, office, r.PathValue("id"))
	}
}

func handleRequestCredit(logger *slog.Logger, office *invoices.Office) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		if _, err := office.RequestCredit(r.Context(), db, r.PathValue("id")); err != nil {
			writeInvoiceError(w, logger, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleDiscardInvoice(logger *slog.Logger, office *invoices.Office) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		if err := office.Discard(r.Context(), db, r.PathValue("id")); err != nil {
			writeInvoiceError(w, logger, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleSendInvoices(office *invoices.Office) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		office.Wake()
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleGetInvoiceOverview(logger *slog.Logger, office *invoices.Office) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		overview, err := office.GetOverview(r.Context(), db)
		if err != nil {
			writeDatabaseUnavailable(w, logger, err)
			return
		}
		response := contract.InvoiceOverview{
			IsReady: overview.IsReady, IsTest: overview.IsTest, PendingCount: overview.PendingCount,
			PendingSince: timeOrNull(overview.PendingSince), ToCheckCount: overview.ToCheckCount,
			CertificateEndsAt: timeOrNull(overview.CertificateEndsAt),
		}
		if problem := overview.Problem; problem != nil {
			response.Problem = &contract.InvoiceProblem{Code: arcaErrorCode(problem.Reason), Detail: problem.Message}
		}
		writeJSON(w, http.StatusOK, response)
	}
}

func timeOrNull(value time.Time) *time.Time {
	if value.IsZero() {
		return nil
	}
	return &value
}

func arcaErrorCode(reason arca.Reason) contract.ErrorCode {
	switch reason {
	case arca.ReasonOffline:
		return contract.ErrorCodeArcaOffline
	case arca.ReasonClock:
		return contract.ErrorCodeArcaClock
	case arca.ReasonCertificate:
		return contract.ErrorCodeArcaCertificate
	case arca.ReasonNotLinked:
		return contract.ErrorCodeArcaNotLinked
	case arca.ReasonLoggedIn:
		return contract.ErrorCodeArcaLoggedIn
	case arca.ReasonRefused:
		return contract.ErrorCodeArcaRefused
	default:
		return contract.ErrorCodeArcaUnavailable
	}
}

func handleGetInvoiceSettings(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		settings, err := invoices.GetSettings(r.Context(), db)
		if err != nil {
			writeDatabaseUnavailable(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, contract.InvoiceSettings{
			InvoiceIssuer:         newInvoiceIssuer(settings.Issuer),
			IdentifyFromCents:     settings.IdentifyFromCents,
			DefaultVATBasisPoints: settings.DefaultVAT,
		})
	}
}

func handleSaveInvoiceSettings(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		var input contract.InvoiceSettings
		if err := decodeJSON(w, r, maxInvoiceBytes, &input); err != nil {
			writeInvalidRequest(w, err)
			return
		}
		err := invoices.SaveSettings(r.Context(), db, invoices.Settings{
			Issuer: invoices.Issuer{
				Condition: invoices.IssuerCondition(input.Condition), CUIT: input.CUIT, Name: input.Name, Address: input.Address,
				GrossIncome: input.GrossIncome, StartedOn: input.StartedOn,
			},
			IdentifyFromCents: input.IdentifyFromCents,
			DefaultVAT:        input.DefaultVATBasisPoints,
		})
		if err != nil {
			writeInvoiceError(w, logger, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleGetInvoiceAccess(office *invoices.Office) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		keyring := office.Keyring()
		writeJSON(w, http.StatusOK, contract.InvoiceAccessResponse{
			IsTest: keyring.IsTest(), Test: newInvoiceAccess(keyring.State(true)), Production: newInvoiceAccess(keyring.State(false)),
		})
	}
}

func newInvoiceAccess(state invoices.AccessState) contract.InvoiceAccess {
	return contract.InvoiceAccess{CertificateEndsAt: timeOrNull(state.CertificateEndsAt), PointOfSale: state.PointOfSale}
}

func handleChooseInvoiceEnvironment(logger *slog.Logger, office *invoices.Office) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var input contract.InvoiceEnvironmentInput
		if err := decodeJSON(w, r, maxInvoiceBytes, &input); err != nil {
			writeInvalidRequest(w, err)
			return
		}
		if err := office.Keyring().SetTest(input.IsTest); err != nil {
			writeInvoiceKeyError(w, logger, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// requestedEnvironment tells whether a request is about the one for tests.
func requestedEnvironment(r *http.Request) (isTest bool, err error) {
	switch environment := r.PathValue("environment"); environment {
	case "test":
		return true, nil
	case "production":
		return false, nil
	default:
		return false, fmt.Errorf("unknown environment %q", environment)
	}
}

func handleRequestCertificate(logger *slog.Logger, office *invoices.Office) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		isTest, err := requestedEnvironment(r)
		if err != nil {
			writeInvalidRequest(w, err)
			return
		}
		settings, err := invoices.GetSettings(r.Context(), db)
		if err != nil {
			writeDatabaseUnavailable(w, logger, err)
			return
		}
		content, err := office.Keyring().NewRequest(isTest, settings.Issuer)
		if err != nil {
			writeInvoiceKeyError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, contract.InvoiceCertificateRequest{Content: string(content)})
	}
}

func handleSaveCertificate(logger *slog.Logger, office *invoices.Office) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		isTest, err := requestedEnvironment(r)
		if err != nil {
			writeInvalidRequest(w, err)
			return
		}
		var input contract.InvoiceCertificateInput
		if err := decodeJSON(w, r, maxInvoiceBytes, &input); err != nil {
			writeInvalidRequest(w, err)
			return
		}
		settings, err := invoices.GetSettings(r.Context(), db)
		if err != nil {
			writeDatabaseUnavailable(w, logger, err)
			return
		}
		if err := office.Keyring().SetCertificate(isTest, []byte(input.Content), settings.CUIT); err != nil {
			writeInvoiceKeyError(w, logger, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleSavePointOfSale(logger *slog.Logger, office *invoices.Office) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		isTest, err := requestedEnvironment(r)
		if err != nil {
			writeInvalidRequest(w, err)
			return
		}
		var input contract.InvoicePointInput
		if err := decodeJSON(w, r, maxInvoiceBytes, &input); err != nil {
			writeInvalidRequest(w, err)
			return
		}
		if err := office.SetPointOfSale(r.Context(), db, isTest, input.PointOfSale); err != nil {
			writeInvoiceKeyError(w, logger, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleCheckInvoiceAccess(logger *slog.Logger, office *invoices.Office) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		isTest, err := requestedEnvironment(r)
		if err != nil {
			writeInvalidRequest(w, err)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), invoiceCheckTimeout)
		defer cancel()
		points, err := office.Check(ctx, isTest)
		response := contract.InvoiceCheckResponse{PointsOfSale: append([]int64{}, points...)}
		if problem, ok := errors.AsType[*arca.Error](err); ok {
			logger.Warn("ARCA did not answer as expected", "request_id", requestID(w), "error", err)
			response.Problem = &contract.InvoiceProblem{Code: arcaErrorCode(problem.Reason), Detail: problem.Message}
		} else if err != nil {
			writeInvoiceError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, response)
	}
}

func writeInvoiceError(w http.ResponseWriter, logger *slog.Logger, err error) {
	if !writeKnownInvoiceError(w, err) {
		writeDatabaseUnavailable(w, logger, err)
	}
}

// writeInvoiceKeyError is for what does not need the database, but the file of the key.
func writeInvoiceKeyError(w http.ResponseWriter, logger *slog.Logger, err error) {
	if !writeKnownInvoiceError(w, err) {
		logger.Error("key of ARCA not saved", "request_id", requestID(w), "error", err)
		writeError(w, http.StatusInternalServerError, contract.ErrorCodeInternal, "The key of ARCA cannot be saved.")
	}
}

func writeKnownInvoiceError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, invoices.ErrInvalid):
		writeInvalidRequest(w, err)
	case errors.Is(err, invoices.ErrNotFound), errors.Is(err, sales.ErrNotFound):
		writeError(w, http.StatusNotFound, contract.ErrorCodeNotFound, "The invoice or its sale does not exist.")
	case errors.Is(err, invoices.ErrNotReady):
		writeError(w, http.StatusConflict, contract.ErrorCodeInvoiceNotReady, "This PC is not ready to invoice.")
	case errors.Is(err, arca.ErrNotCertificate):
		writeError(w, http.StatusConflict, contract.ErrorCodeCertificateInvalid, "The file is not a certificate.")
	case errors.Is(err, invoices.ErrWrongCertificate):
		writeError(w, http.StatusConflict, contract.ErrorCodeCertificateOther, err.Error())
	case errors.Is(err, invoices.ErrPointTaken):
		writeError(w, http.StatusConflict, contract.ErrorCodePointTaken, "Another PC uses that point of sale.")
	case errors.Is(err, invoices.ErrNothingToInvoice):
		writeError(w, http.StatusConflict, contract.ErrorCodeInvoiceEmpty, "The sale has nothing to invoice.")
	case errors.Is(err, invoices.ErrSaleCancelled):
		writeError(w, http.StatusConflict, contract.ErrorCodeSaleCancelled, "The sale was cancelled.")
	case errors.Is(err, invoices.ErrSaleNotCancelled):
		writeInvalidRequest(w, err)
	case errors.Is(err, invoices.ErrMustIdentify):
		writeError(w, http.StatusConflict, contract.ErrorCodeCustomerUnidentified, "The customer has to be identified.")
	case errors.Is(err, invoices.ErrUnknownVAT):
		writeError(w, http.StatusConflict, contract.ErrorCodeVATUnknown, err.Error())
	case errors.Is(err, invoices.ErrAlreadySent):
		writeError(w, http.StatusConflict, contract.ErrorCodeInvoiceSent, "ARCA may have the invoice.")
	default:
		return false
	}
	return true
}
