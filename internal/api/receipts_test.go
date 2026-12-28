package api

import (
	"net/http"
	"path/filepath"
	"testing"
)

func TestReceiptSettings(t *testing.T) {
	handler := newDatabaseHandler(t, filepath.Join(t.TempDir(), "pos.db"))
	const path = "/api/receipts/settings"
	checkResponse(t, send(handler, http.MethodGet, path, ""), http.StatusOK, `{"design":null,"images":{}}`)

	const (
		design = `{"paperWidthMm":58,"textSize":"small","components":[` +
			`{"id":"a","type":"image","options":{"image":"00000000-0000-4000-8000-000000000001"}},` +
			`{"id":"b","type":"items","options":{}},{"id":"c","type":"total","options":{}},` +
			`{"id":"d","type":"notice","options":{"of_tomorrow":[1]}}]}`
		saved = `{"design":` + design + `,"images":{"00000000-0000-4000-8000-000000000001":"data:image/png;base64,iVBORw0KGgo="}}`
	)
	checkResponse(t, send(handler, http.MethodPut, path, saved), http.StatusNoContent, "")
	checkResponse(t, send(handler, http.MethodGet, path, ""), http.StatusOK, saved)

	for _, url := range []string{"", "nothing", "data:image/png;base64,?"} {
		body := `{"design":` + design + `,"images":{"00000000-0000-4000-8000-000000000001":"` + url + `"}}`
		checkStatus(t, send(handler, http.MethodPut, path, body), http.StatusBadRequest)
	}
	checkResponse(t, send(handler, http.MethodPut, path, `{"design":{"paperWidthMm":5}}`), http.StatusBadRequest,
		`{"error":{"code":"invalid_request","message":"invalid settings of receipts: the paper must be 40 to 120 mm wide, got 5"}}`)
}
