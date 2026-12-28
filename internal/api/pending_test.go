package api

import (
	"net/http"
	"path/filepath"
	"testing"
)

func TestPendingProducts(t *testing.T) {
	handler := newDatabaseHandler(t, filepath.Join(t.TempDir(), "pos.db"))
	const (
		path   = "/api/pending-products"
		bread  = "00000000-0000-4000-8000-000000000001"
		candle = "00000000-0000-4000-8000-000000000002"
		empty  = `{"products":[]}`
	)
	checkResponse(t, send(handler, http.MethodGet, path, ""), http.StatusOK, empty)
	response := send(handler, http.MethodPut, "/api/sales/"+saleID, `{"items":[`+
		`{"productId":"`+bread+`","name":"Pan","quantity":2,"priceCents":80000,"isUnlisted":true,"barcode":"77900001"},`+
		`{"productId":"`+candle+`","name":"Vela","quantity":1,"priceCents":50000,"isUnlisted":true}],`+
		`"payments":[{"method":"transfer","amountCents":210000}]}`)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body)
	}
	checkResponse(t, send(handler, http.MethodGet, path, ""), http.StatusOK, `{"products":[`+
		`{"id":"`+bread+`","name":"Pan","priceCents":80000,"barcode":"77900001","units":2},`+
		`{"id":"`+candle+`","name":"Vela","priceCents":50000,"barcode":"","units":1}]}`)

	checkResponse(t, send(handler, http.MethodPost, path+"/"+bread, `{"name":""}`), http.StatusBadRequest,
		`{"error":{"code":"invalid_request","message":"add the pending product `+bread+`: invalid product: the name must have 1 to 200 characters"}}`)
	const product = `{"name":"Pan","price":{"formula":"900"},"quantity":{"kind":"count","amount":4}}`
	checkResponse(t, send(handler, http.MethodPost, path+"/"+bread, product), http.StatusNoContent, "")
	// Another PC may have been faster.
	if response := send(handler, http.MethodPost, path+"/"+bread, product); response.Code != http.StatusConflict {
		t.Errorf("status = %d, body = %s; want a conflict", response.Code, response.Body)
	}
	for range 2 {
		checkResponse(t, send(handler, http.MethodDelete, path+"/"+candle, ""), http.StatusNoContent, "")
	}
	checkResponse(t, send(handler, http.MethodGet, path, ""), http.StatusOK, empty)
}
