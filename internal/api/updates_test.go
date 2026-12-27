package api

import (
	"net/http"
	"testing"

	"pos/internal/updates"
)

func TestWithoutUpdates(t *testing.T) {
	updater, err := updates.New("0.9.0", nil, discardLogger)
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(Dependencies{Logger: discardLogger, Updates: updater})
	checkResponse(t, send(handler, http.MethodGet, "/api/update", ""), http.StatusOK, `{"update":null}`)
	checkResponse(t, send(handler, http.MethodPost, "/api/update", ""), http.StatusNotFound,
		`{"error":{"code":"not_found","message":"There is no update to install."}}`)
}
