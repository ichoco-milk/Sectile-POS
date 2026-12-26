package api

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/http"

	"pos/internal/api/contract"
	"pos/internal/payments"
)

const maxPaymentSettingsBytes = 8 << 10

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
		if err := decodeJSON(w, r, maxPaymentSettingsBytes, &input); err != nil {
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
