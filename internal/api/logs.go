package api

import (
	"fmt"
	"log/slog"
	"net/http"
	"unicode/utf8"

	"pos/internal/api/contract"
	"pos/internal/applog"
)

const (
	maxLogEntriesReturned = 500
	maxReportBytes        = 512 << 10
)

func validateReport(report contract.ErrorReport) error {
	if len(report.Entries) == 0 || len(report.Entries) > contract.MaxReportEntries {
		return fmt.Errorf("expected 1 to %d entries, got %d", contract.MaxReportEntries, len(report.Entries))
	}
	for i, entry := range report.Entries {
		if entry.Message == "" || utf8.RuneCountInString(entry.Message) > contract.MaxReportMessageChars {
			return fmt.Errorf("entry %d: message must have 1 to %d characters", i, contract.MaxReportMessageChars)
		}
		if utf8.RuneCountInString(entry.Details) > contract.MaxReportDetailsChars {
			return fmt.Errorf("entry %d: details must have at most %d characters", i, contract.MaxReportDetailsChars)
		}
	}
	return nil
}

func handleGetLogs(logger *slog.Logger, logs *applog.Log) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		filter, err := parseLogFilter(r)
		if err != nil {
			writeInvalidRequest(w, err)
			return
		}
		entries, err := logs.Recent(filter, maxLogEntriesReturned)
		if err != nil {
			writeLogsUnavailable(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, newLogsResponse(entries))
	}
}

func parseLogFilter(r *http.Request) (applog.Filter, error) {
	query := r.URL.Query()
	source, level := query.Get("source"), query.Get("level")
	switch source {
	case "", applog.SourceBackend, applog.SourceFrontend:
	default:
		return applog.Filter{}, fmt.Errorf("unknown source %q", source)
	}
	if level != "" && level != "error" {
		return applog.Filter{}, fmt.Errorf("unknown level %q", level)
	}
	return applog.Filter{Source: source, OnlyErrors: level == "error"}, nil
}

func newLogsResponse(entries []applog.Entry) contract.LogsResponse {
	response := contract.LogsResponse{Entries: make([]contract.LogEntry, len(entries)), Limit: maxLogEntriesReturned}
	for i, entry := range entries {
		response.Entries[i] = contract.LogEntry{
			Level:   entry.Level,
			Source:  contract.LogSource(entry.Source),
			Message: entry.Message,
			Details: entry.Details,
		}
		if !entry.Time.IsZero() {
			response.Entries[i].Time = &entry.Time
		}
	}
	return response
}

func handleReportErrors(frontendLogger *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		report, err := decodeReport(w, r)
		if err != nil {
			writeInvalidRequest(w, err)
			return
		}
		for _, entry := range report.Entries {
			frontendLogger.Error(entry.Message, "occurred_at", entry.OccurredAt, "details", entry.Details)
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func decodeReport(w http.ResponseWriter, r *http.Request) (contract.ErrorReport, error) {
	var report contract.ErrorReport
	if err := decodeJSON(w, r, maxReportBytes, &report); err != nil {
		return contract.ErrorReport{}, err
	}
	return report, validateReport(report)
}

func handleClearLogs(logger *slog.Logger, logs *applog.Log) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := logs.Clear(); err != nil {
			writeLogsUnavailable(w, logger, err)
			return
		}
		logger.Info("logs cleared", "request_id", requestID(w))
		w.WriteHeader(http.StatusNoContent)
	}
}

func writeLogsUnavailable(w http.ResponseWriter, logger *slog.Logger, err error) {
	logger.Error("logs unavailable", "request_id", requestID(w), "error", err)
	writeError(w, http.StatusServiceUnavailable, contract.ErrorCodeLogsUnavailable, "The log cannot be used right now.")
}
