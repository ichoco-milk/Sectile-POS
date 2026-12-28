package api

import (
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"pos/internal/database"
	"pos/internal/excel"
	"pos/internal/invoices"
)

var discardLogger = slog.New(slog.DiscardHandler)

// newDatabaseHandler returns the API over the database at path.
func newDatabaseHandler(t *testing.T, path string) http.Handler {
	t.Helper()
	connection := database.NewConnection(path, "pc")
	t.Cleanup(func() { connection.Close() })
	folder, err := excel.NewFolder(filepath.Join(filepath.Dir(path), "excel"))
	if err != nil {
		t.Fatal(err)
	}
	keyring, err := invoices.OpenKeyring(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// It is not started, so it asks ARCA nothing.
	office := invoices.NewOffice(connection, keyring, nil, discardLogger)
	return NewHandler(Dependencies{Logger: discardLogger, Database: connection, Excel: folder, Invoices: office})
}

func checkResponse(t *testing.T, response *httptest.ResponseRecorder, wantStatus int, wantBody string) {
	t.Helper()
	if response.Code != wantStatus {
		t.Errorf("status = %d, want %d", response.Code, wantStatus)
	}
	if body := strings.TrimSpace(response.Body.String()); body != wantBody {
		t.Errorf("body = %s, want %s", body, wantBody)
	}
	if response.Header().Get(requestIDHeader) == "" {
		t.Errorf("missing %s", requestIDHeader)
	}
}

func TestHealth(t *testing.T) {
	handler := newDatabaseHandler(t, filepath.Join(t.TempDir(), "pos.db"))
	checkResponse(t, send(handler, http.MethodGet, "/api/health", ""), http.StatusOK, `{"status":"ok"}`)
}

func TestUnknownRoute(t *testing.T) {
	handler := NewHandler(Dependencies{Logger: discardLogger})
	checkResponse(t, send(handler, http.MethodGet, "/api/nope", ""), http.StatusNotFound,
		`{"error":{"code":"not_found","message":"The route does not exist."}}`)
}

func TestAFullDiskIsToldApart(t *testing.T) {
	connection := database.NewConnection(filepath.Join(t.TempDir(), "pos.db"), "pc")
	t.Cleanup(func() { connection.Close() })
	handler := NewHandler(Dependencies{Logger: discardLogger, Database: connection})
	db, err := connection.Get(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	// The file cannot be larger than it is. This is only for the connection that runs it.
	db.SetMaxOpenConns(1)
	if _, err := db.Exec("PRAGMA max_page_count = 1"); err != nil {
		t.Fatal(err)
	}
	product := fmt.Sprintf(`{"name":"Lápiz","price":{"formula":"1000 %s"}}`, strings.Repeat("+ 1", 60))
	for range 100 {
		response := send(handler, http.MethodPost, "/api/products", product)
		if response.Code == http.StatusCreated {
			continue
		}
		checkResponse(t, response, http.StatusServiceUnavailable,
			`{"error":{"code":"disk_full","message":"The database cannot be used right now."}}`)
		checkResponse(t, send(handler, http.MethodGet, "/api/health", ""), http.StatusOK, `{"status":"ok"}`)
		return
	}
	t.Error("the file went on growing")
}

func TestRoutesReportAnUnavailableDatabaseWithoutItsCause(t *testing.T) {
	handler := newDatabaseHandler(t, filepath.Join(t.TempDir(), "missing", "pos.db"))
	routes := []struct{ method, path string }{
		{http.MethodGet, "/api/health"},
		{http.MethodGet, "/api/products"},
		{http.MethodGet, "/api/products/1"},
		{http.MethodGet, "/api/variables"},
		{http.MethodGet, "/api/review"},
		{http.MethodGet, "/api/formulas/price"},
		{http.MethodDelete, "/api/products/1"},
		{http.MethodPost, "/api/products/1/restore"},
		{http.MethodGet, "/api/products/deleted"},
		{http.MethodGet, "/api/images/1"},
		{http.MethodGet, "/api/barcodes/1/products"},
		{http.MethodGet, "/api/sales"},
		{http.MethodGet, "/api/sales/1"},
		{http.MethodPost, "/api/sales/1/cancel"},
		{http.MethodGet, "/api/payments/settings"},
		{http.MethodGet, "/api/sales/1/invoices"},
		{http.MethodGet, "/api/invoices"},
		{http.MethodGet, "/api/invoices/1"},
		{http.MethodGet, "/api/invoices/settings"},
		{http.MethodPost, "/api/invoices/1/credit"},
		{http.MethodGet, "/api/backup"},
		{http.MethodGet, "/api/network"},
		{http.MethodGet, "/api/excel/products"},
		{http.MethodGet, "/api/excel/sales"},
	}
	for _, route := range routes {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			checkResponse(t, send(handler, route.method, route.path, ""), http.StatusServiceUnavailable,
				`{"error":{"code":"database_unavailable","message":"The database cannot be used right now."}}`)
		})
	}
}

func TestPanicIsContained(t *testing.T) {
	handler := observe(discardLogger, http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") }))
	checkResponse(t, send(handler, http.MethodGet, "/api/health", ""), http.StatusInternalServerError,
		`{"error":{"code":"internal","message":"Unexpected error."}}`)
}

func TestTheUserKnowsWhyThereIsNoData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pos.db")
	create := func() {
		t.Helper()
		db, err := database.NewConnection(path, "pc").Get(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec("PRAGMA user_version = 9999"); err != nil {
			t.Fatal(err)
		}
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
	create()
	handler := newDatabaseHandler(t, path)
	checkHealth := func(code string) {
		t.Helper()
		checkResponse(t, send(handler, http.MethodGet, "/api/health", ""), http.StatusServiceUnavailable,
			`{"error":{"code":"`+code+`","message":"The database cannot be used right now."}}`)
	}
	checkHealth("database_newer")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	checkHealth("database_missing")
	if response := send(handler, http.MethodPost, "/api/database/start-over", ""); response.Code != http.StatusNoContent {
		t.Errorf("start over: got %d %s", response.Code, response.Body)
	}
	checkResponse(t, send(handler, http.MethodGet, "/api/health", ""), http.StatusOK, `{"status":"ok"}`)
}
