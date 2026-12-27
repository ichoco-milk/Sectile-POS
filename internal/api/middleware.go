package api

import (
	"context"
	"crypto/rand"
	"database/sql"
	"log/slog"
	"net/http"
	"time"

	"pos/internal/api/contract"
	"pos/internal/database"
)

const (
	databaseTimeout = 4 * time.Second // Less than the frontend's own timeout.
	slowRequest     = 500 * time.Millisecond
	requestIDHeader = "X-Request-ID"
)

// databaseHandler is a handler that needs the database.
type databaseHandler func(w http.ResponseWriter, r *http.Request, db *sql.DB)

// withDatabase answers with an error if the database cannot be opened, and bounds how
// long the handler may use it.
func withDatabase(logger *slog.Logger, connection *database.Connection, next databaseHandler) http.Handler {
	return withDatabaseFor(databaseTimeout, logger, connection, next)
}

func withDatabaseFor(timeout time.Duration, logger *slog.Logger, connection *database.Connection, next databaseHandler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()

		err := connection.Use(ctx, func(db *sql.DB) { next(w, r.WithContext(ctx), db) })
		if err != nil {
			writeDatabaseUnavailable(w, logger, err)
		}
	})
}

// observe tags each request with an ID, logs it, and turns a panic into
// an error response so that one broken route cannot take the app down.
func observe(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := rand.Text()
		w.Header().Set(requestIDHeader, id)
		start := time.Now()
		defer func() {
			if cause := recover(); cause != nil {
				logger.Error("request panicked", "request_id", id, "path", r.URL.Path, "cause", cause)
				writeError(w, http.StatusInternalServerError, contract.ErrorCodeInternal, "Unexpected error.")
			}
			duration := time.Since(start)
			if isRoutine(r, duration) {
				return
			}
			logger.Info("request", "request_id", id, "method", r.Method, "path", r.URL.Path, "duration", duration)
		}()
		next.ServeHTTP(w, r)
	})
}

// isRoutine reports whether logging the request would only bury what matters: a page
// of products alone makes one request per image, and a customer who pays with a transfer one
// every few seconds. Handlers log their own failures.
func isRoutine(r *http.Request, duration time.Duration) bool {
	return r.URL.Path == "/api/logs" || r.URL.Path == "/api/payments/transfers/search" || (r.Method == http.MethodGet && duration < slowRequest)
}

// requestID returns the ID that observe gave to the request being answered by w.
func requestID(w http.ResponseWriter) string { return w.Header().Get(requestIDHeader) }
