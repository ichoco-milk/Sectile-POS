package api

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/http"

	"pos/internal/api/contract"
	"pos/internal/sales"
)

func handleListPendingProducts(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		pending, err := sales.ListPending(r.Context(), db)
		if err != nil {
			writeDatabaseUnavailable(w, logger, err)
			return
		}
		response := contract.PendingProductsResponse{Products: make([]contract.PendingProduct, len(pending))}
		for i, product := range pending {
			response.Products[i] = contract.PendingProduct(product)
		}
		writeJSON(w, http.StatusOK, response)
	}
}

func handleAddPendingProduct(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		_, details, image, err := decodeProduct(w, r)
		if err != nil {
			writeInvalidRequest(w, err)
			return
		}
		err = sales.AddPending(r.Context(), db, r.PathValue("id"), details, image)
		if errors.Is(err, sales.ErrNotPending) {
			writeAlreadySettled(w)
			return
		}
		if err != nil {
			writeProductError(w, logger, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleDismissPendingProduct(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		if err := sales.DismissPending(r.Context(), db, r.PathValue("id")); err != nil {
			writeDatabaseUnavailable(w, logger, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
