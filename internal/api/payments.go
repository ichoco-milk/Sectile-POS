package api

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"pos/internal/api/contract"
	"pos/internal/mercadopago"
	"pos/internal/payments"
)

const maxPaymentsBytes = 8 << 10

func handleGetPaymentSettings(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		settings, err := payments.Get(r.Context(), db)
		if err != nil {
			writeDatabaseUnavailable(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, contract.PaymentSettings(settings))
	}
}

func handleSavePaymentSettings(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		var input contract.PaymentSettings
		if err := decodeJSON(w, r, maxPaymentsBytes, &input); err != nil {
			writeInvalidRequest(w, err)
			return
		}
		err := payments.Save(r.Context(), db, payments.Settings(input))
		if errors.Is(err, payments.ErrInvalid) {
			writeInvalidRequest(w, err)
			return
		}
		if err != nil {
			writeDatabaseUnavailable(w, logger, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleGetPaymentAccount(transfers *payments.Transfers) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, newPaymentAccount(transfers))
	}
}

func newPaymentAccount(transfers *payments.Transfers) contract.PaymentAccount {
	name, isConnected := transfers.AccountName()
	return contract.PaymentAccount{IsConnected: isConnected, Name: name}
}

func handleConnectPayments(logger *slog.Logger, transfers *payments.Transfers) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var input contract.PaymentAccountInput
		if err := decodeJSON(w, r, maxPaymentsBytes, &input); err != nil {
			writeInvalidRequest(w, err)
			return
		}
		if err := transfers.Connect(r.Context(), input.Token); err != nil {
			writeTransfersError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, newPaymentAccount(transfers))
	}
}

func handleDisconnectPayments(logger *slog.Logger, transfers *payments.Transfers) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		if err := transfers.Disconnect(); err != nil {
			writeTransfersError(w, logger, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleListTransfers(logger *slog.Logger, transfers *payments.Transfers) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		list, err := transfers.ListRecent(r.Context())
		if err != nil {
			writeTransfersError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, contract.RecentTransfersResponse{Transfers: newTransfers(list)})
	}
}

func newTransfers(list []mercadopago.Transfer) []contract.Transfer {
	converted := make([]contract.Transfer, len(list))
	for i, transfer := range list {
		converted[i] = contract.Transfer(transfer)
	}
	return converted
}

func handleFindTransfer(logger *slog.Logger, transfers *payments.Transfers) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		amountCents, err := strconv.ParseInt(r.FormValue("amount"), 10, 64)
		if err != nil {
			writeInvalidRequest(w, err)
			return
		}
		// The first search has none.
		var since time.Time
		if text := r.FormValue("since"); text != "" {
			if since, err = time.Parse(time.RFC3339, text); err != nil {
				writeInvalidRequest(w, err)
				return
			}
		}
		search, err := transfers.Find(r.Context(), amountCents, since)
		if err != nil {
			writeTransfersError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, contract.TransferSearchResponse{
			Since: search.Since, Transfers: newTransfers(search.Transfers), IsSure: search.IsSure,
		})
	}
}

func writeTransfersError(w http.ResponseWriter, logger *slog.Logger, err error) {
	reason := mercadopago.ReasonOf(err)
	if reason != "" {
		logger.Warn("Mercado Pago did not answer as expected", "request_id", requestID(w), "error", err)
	}
	switch {
	case errors.Is(err, payments.ErrNotConnected):
		writeError(w, http.StatusConflict, contract.ErrorCodeMercadoPagoNotConnected, "This PC is not connected to Mercado Pago.")
	case errors.Is(err, payments.ErrInvalidToken), reason == mercadopago.ReasonToken:
		writeError(w, http.StatusUnprocessableEntity, contract.ErrorCodeMercadoPagoToken, "Mercado Pago does not accept the token.")
	case reason == mercadopago.ReasonOffline:
		writeError(w, http.StatusBadGateway, contract.ErrorCodeMercadoPagoOffline, "Mercado Pago does not answer.")
	case reason != "":
		writeError(w, http.StatusBadGateway, contract.ErrorCodeMercadoPagoUnavailable, "Mercado Pago cannot answer now.")
	default:
		logger.Error("transfers not seen", "request_id", requestID(w), "error", err)
		writeError(w, http.StatusInternalServerError, contract.ErrorCodeInternal, "The transfers cannot be seen.")
	}
}
