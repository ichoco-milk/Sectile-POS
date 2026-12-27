package api

import (
	"errors"
	"log/slog"
	"net/http"

	"pos/internal/api/contract"
	"pos/internal/updates"
)

func handleGetUpdate(updater *updates.Updater) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var response contract.UpdateResponse
		if found := updater.Find(r.Context()); found != nil {
			update := contract.Update(*found)
			response.Update = &update
		}
		writeJSON(w, http.StatusOK, response)
	}
}

// handleInstallUpdate answers once the installer is open. It waits for the app, so the frontend has to close it.
func handleInstallUpdate(logger *slog.Logger, updater *updates.Updater) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		err := updater.Install(r.Context())
		switch {
		case err == nil:
			w.WriteHeader(http.StatusNoContent)
		case errors.Is(err, updates.ErrNone):
			writeError(w, http.StatusNotFound, contract.ErrorCodeNotFound, "There is no update to install.")
		case errors.Is(err, updates.ErrRefused):
			writeError(w, http.StatusConflict, contract.ErrorCodeUpdateRefused, "The user did not let the installer run.")
		default:
			logger.Error("update not installed", "request_id", requestID(w), "error", err)
			writeError(w, http.StatusServiceUnavailable, contract.ErrorCodeUpdateFailed, "The update could not be installed.")
		}
	}
}
