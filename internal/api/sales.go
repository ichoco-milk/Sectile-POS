package api

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"slices"

	"pos/internal/api/contract"
	"pos/internal/invoices"
	"pos/internal/payments"
	"pos/internal/sales"
)

const maxSaleBytes = 1 << 20

func handleListSales(logger *slog.Logger, office *invoices.Office) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		page, err := requestedPage(r)
		if err != nil {
			writeInvalidRequest(w, err)
			return
		}
		day, err := sales.GetDay(r.Context(), db, r.URL.Query().Get("day"), page)
		if err != nil {
			writeSaleError(w, logger, err)
			return
		}
		ids := make([]string, len(day.Sales))
		for i, sale := range day.Sales {
			ids[i] = sale.ID
		}
		notInvoiced, err := office.ListNotInvoiced(r.Context(), db, ids)
		if err != nil {
			writeDatabaseUnavailable(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, newSalesResponse(day, notInvoiced))
	}
}

func newSalesResponse(day sales.Day, notInvoiced []string) contract.SalesResponse {
	response := contract.SalesResponse{
		Day:         day.Date,
		PreviousDay: day.Previous,
		NextDay:     day.Next,
		SaleCount:   day.SaleCount,
		Totals:      make([]contract.PaymentTotal, len(day.Totals)),
		Sales:       make([]contract.SaleSummary, len(day.Sales)),
		Page:        day.Page,
		PageCount:   day.PageCount,
	}
	for i, total := range day.Totals {
		response.Totals[i] = contract.PaymentTotal{Method: contract.PaymentMethod(total.Method), AmountCents: total.AmountCents}
	}
	for i, sale := range day.Sales {
		methods := make([]contract.PaymentMethod, len(sale.Methods))
		for j, method := range sale.Methods {
			methods[j] = contract.PaymentMethod(method)
		}
		response.Sales[i] = contract.SaleSummary{
			ID:           sale.ID,
			Ticket:       sale.Ticket,
			SoldAt:       sale.SoldAt,
			IsCancelled:  sale.IsCancelled,
			FirstItem:    sale.FirstItem,
			ItemCount:    sale.ItemCount,
			PaidCents:    sale.PaidCents,
			Methods:      methods,
			LacksInvoice: slices.Contains(notInvoiced, sale.ID),
		}
	}
	return response
}

func handleGetSale(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		sale, err := sales.Get(r.Context(), db, r.PathValue("id"))
		if err != nil {
			writeSaleError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, newSaleResponse(sale))
	}
}

func newSaleResponse(sale sales.Sale) contract.Sale {
	response := contract.Sale{
		ID:          sale.ID,
		Ticket:      sale.Ticket,
		SoldAt:      sale.SoldAt,
		CancelledAt: sale.CancelledAt,
		SaleInput: contract.SaleInput{
			Items:    make([]contract.SaleItem, len(sale.Items)),
			Payments: make([]contract.Payment, len(sale.Payments)),
		},
	}
	for i, item := range sale.Items {
		response.Items[i] = contract.SaleItem(item)
	}
	for i, payment := range sale.Payments {
		response.Payments[i] = contract.Payment{
			Method: contract.PaymentMethod(payment.Method), AmountCents: payment.AmountCents, ReceivedCents: payment.ReceivedCents,
			TransferID: payment.TransferID,
		}
	}
	return response
}

func handleSaveSale(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		var input contract.SaleInput
		if err := decodeJSON(w, r, maxSaleBytes, &input); err != nil {
			writeInvalidRequest(w, err)
			return
		}
		details := sales.Details{
			Items:    make([]sales.Item, len(input.Items)),
			Payments: make([]sales.Payment, len(input.Payments)),
		}
		for i, item := range input.Items {
			details.Items[i] = sales.Item(item)
		}
		for i, payment := range input.Payments {
			details.Payments[i] = sales.Payment{
				Method: payments.Method(payment.Method), AmountCents: payment.AmountCents, ReceivedCents: payment.ReceivedCents,
				TransferID: payment.TransferID,
			}
		}
		sale, err := sales.Save(r.Context(), db, r.PathValue("id"), details)
		if err != nil {
			writeSaleError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, newSaleResponse(sale))
	}
}

func handleCancelSale(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		if err := sales.Cancel(r.Context(), db, r.PathValue("id")); err != nil {
			writeSaleError(w, logger, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func writeSaleError(w http.ResponseWriter, logger *slog.Logger, err error) {
	switch {
	case errors.Is(err, sales.ErrInvalid):
		writeInvalidRequest(w, err)
	case errors.Is(err, sales.ErrIDTaken):
		writeError(w, http.StatusConflict, contract.ErrorCodeSaleExists, "Another sale has that ID.")
	case errors.Is(err, sales.ErrTransferUsed):
		writeError(w, http.StatusConflict, contract.ErrorCodeTransferUsed, "The transfer paid another sale.")
	case errors.Is(err, sales.ErrNotFound):
		writeError(w, http.StatusNotFound, contract.ErrorCodeNotFound, "The sale does not exist.")
	default:
		writeDatabaseUnavailable(w, logger, err)
	}
}
