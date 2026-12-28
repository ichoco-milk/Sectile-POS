package api

import (
	"database/sql"
	"log/slog"
	"net/http"

	"pos/internal/api/contract"
	"pos/internal/database"
)

func handleHealth(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		if err := database.Check(r.Context(), db); err != nil {
			writeDatabaseUnavailable(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, contract.HealthResponse{Status: "ok"})
	}
}

// handleStartOver lets the user go on without the data that they had, if its file is gone.
func handleStartOver(logger *slog.Logger, connection *database.Connection) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := connection.StartOver(r.Context()); err != nil {
			writeDatabaseUnavailable(w, logger, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
