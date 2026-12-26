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
