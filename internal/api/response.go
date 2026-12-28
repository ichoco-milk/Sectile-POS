package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"pos/internal/api/contract"
	"pos/internal/database"
)

func writeInvalidRequest(w http.ResponseWriter, err error) {
	writeError(w, http.StatusBadRequest, contract.ErrorCodeInvalidRequest, err.Error())
}

func writeDatabaseUnavailable(w http.ResponseWriter, logger *slog.Logger, err error) {
	logger.Error("database unavailable", "request_id", requestID(w), "error", err)
	code := contract.ErrorCodeDatabaseUnavailable
	switch {
	case database.IsDamaged(err):
		code = contract.ErrorCodeDatabaseDamaged
	case errors.Is(err, database.ErrMissing):
		code = contract.ErrorCodeDatabaseMissing
	case errors.Is(err, database.ErrNewer):
		code = contract.ErrorCodeDatabaseNewer
	case errors.Is(err, database.ErrBusy):
		code = contract.ErrorCodeDatabaseBusy
	case database.IsFull(err):
		code = contract.ErrorCodeDiskFull
	}
	writeError(w, http.StatusServiceUnavailable, code, "The database cannot be used right now.")
}

func writeAlreadySettled(w http.ResponseWriter) {
	writeError(w, http.StatusConflict, contract.ErrorCodeAlreadySettled, "Somebody else already decided about it.")
}

func writeError(w http.ResponseWriter, status int, code contract.ErrorCode, message string) {
	writeJSON(w, status, contract.ErrorResponse{Error: contract.ErrorBody{Code: code, Message: message}})
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	// Encoding our own types cannot fail, so an error here means the client left.
	_ = json.NewEncoder(w).Encode(body)
}
