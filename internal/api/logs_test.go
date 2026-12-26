package api

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"pos/internal/api/contract"
	"pos/internal/applog"
)

func newLogsHandler(t *testing.T) http.Handler {
	t.Helper()
	logs := applog.New(filepath.Join(t.TempDir(), "pos.log"))
	t.Cleanup(func() { logs.Close() })
	logger := slog.New(slog.NewJSONHandler(logs, nil))
	return NewHandler(Dependencies{
		Logger:         logger.With(applog.SourceKey, applog.SourceBackend),
		FrontendLogger: logger.With(applog.SourceKey, applog.SourceFrontend),
		Logs:           logs,
	})
}

func send(handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func getEntries(t *testing.T, handler http.Handler, query string) []contract.LogEntry {
	t.Helper()
	response := send(handler, http.MethodGet, "/api/logs"+query, "")
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", response.Code, response.Body)
	}
	var body contract.LogsResponse
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body.Entries
}

func TestReportedErrorsAreListedUntilCleared(t *testing.T) {
	handler := newLogsHandler(t)

	report := `{"entries":[{"occurredAt":"2026-12-25T07:00:00Z","message":"boom","details":"at Home"}]}`
	if response := send(handler, http.MethodPost, "/api/logs", report); response.Code != http.StatusNoContent {
		t.Fatalf("report: status = %d: %s", response.Code, response.Body)
	}

	entries := getEntries(t, handler, "?source=frontend&level=error")
	if len(entries) != 1 || entries[0].Message != "boom" || entries[0].Details["details"] != "at Home" {
		t.Fatalf("entries = %+v, want the reported error", entries)
	}
	if entries := getEntries(t, handler, "?source=backend"); len(entries) != 0 {
		t.Errorf("backend entries = %+v, want none", entries)
	}

	if response := send(handler, http.MethodDelete, "/api/logs", ""); response.Code != http.StatusNoContent {
		t.Fatalf("clear: status = %d: %s", response.Code, response.Body)
	}
	entries = getEntries(t, handler, "")
	if len(entries) != 1 || entries[0].Message != "logs cleared" {
		t.Errorf("entries = %+v, want only the record of the clearing", entries)
	}
}

func TestLogsRejectInvalidRequests(t *testing.T) {
	entry := func(message string) string {
		return `{"occurredAt":"2026-12-25T07:00:00Z","message":"` + message + `"}`
	}
	tests := []struct{ name, method, path, body string }{
		{"unknown source", http.MethodGet, "/api/logs?source=printer", ""},
		{"unknown level", http.MethodGet, "/api/logs?level=loud", ""},
		{"not JSON", http.MethodPost, "/api/logs", "boom"},
		{"no entries", http.MethodPost, "/api/logs", `{"entries":[]}`},
		{"too many entries", http.MethodPost, "/api/logs",
			`{"entries":[` + strings.Repeat(entry("x")+",", contract.MaxReportEntries) + entry("x") + `]}`},
		{"empty message", http.MethodPost, "/api/logs", `{"entries":[` + entry("") + `]}`},
		{"long message", http.MethodPost, "/api/logs",
			`{"entries":[` + entry(strings.Repeat("x", contract.MaxReportMessageChars+1)) + `]}`},
		{"oversized body", http.MethodPost, "/api/logs",
			`{"entries":[` + entry(strings.Repeat("x", maxReportBytes)) + `]}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := newLogsHandler(t)
			response := send(handler, tt.method, tt.path, tt.body)
			if response.Code != http.StatusBadRequest || !strings.Contains(response.Body.String(), `"code":"invalid_request"`) {
				t.Errorf("got %d %s, want 400 invalid_request", response.Code, response.Body)
			}
			if entries := getEntries(t, handler, ""); len(entries) != 0 {
				t.Errorf("entries = %+v, want none", entries)
			}
		})
	}
}

func TestReportRejectsFormContentType(t *testing.T) {
	request := httptest.NewRequest(http.MethodPost, "/api/logs", strings.NewReader(`{}`))
	request.Header.Set("Content-Type", "text/plain")
	response := httptest.NewRecorder()
	newLogsHandler(t).ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", response.Code)
	}
}
