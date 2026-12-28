package api

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"pos/internal/api/contract"
)

const saleID = "7f0c2b1e-5d3a-4c8e-9b6f-1a2d3c4b5e6f"

func TestSaleLifecycle(t *testing.T) {
	handler := newDatabaseHandler(t, filepath.Join(t.TempDir(), "pos.db"))
	product := createProduct(t, handler, `{"name":"Yerba","price":{"formula":"157.35"},"quantity":{"kind":"count","amount":5}}`)
	const path = "/api/sales/" + saleID
	body := `{"items":[{"productId":"` + product + `","name":"Yerba","quantity":2,"priceCents":15735,"isUnlisted":false,"barcode":""}],` +
		`"payments":[{"method":"cash","amountCents":31000,"receivedCents":50000,"transferId":null}]}`

	var sale contract.Sale
	response := send(handler, http.MethodPut, path, body)
	if err := json.Unmarshal(response.Body.Bytes(), &sale); err != nil || response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body)
	}
	soldAt, err := sale.SoldAt.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	start, rest := `{"id":"`+saleID+`","ticket":"A-0001","soldAt":`+string(soldAt)+`,`, body[1:]
	want := start + `"cancelledAt":null,` + rest
	// Asking again gives the same, because the first answer may have been lost.
	checkResponse(t, send(handler, http.MethodPut, path, body), http.StatusOK, want)
	checkResponse(t, send(handler, http.MethodGet, path, ""), http.StatusOK, want)
	checkResponse(t, send(handler, http.MethodPut, path,
		`{"items":[{"productId":"other","name":"Pan","quantity":1,"priceCents":100}],"payments":[{"method":"transfer","amountCents":100}]}`),
		http.StatusConflict, `{"error":{"code":"sale_exists","message":"Another sale has that ID."}}`)

	day := `{"day":"` + time.Now().Format(time.DateOnly) + `","previousDay":"","nextDay":"",`
	summary := `"sales":[{"id":"` + saleID + `","ticket":"A-0001","soldAt":` + string(soldAt)
	const end = `"firstItem":"Yerba","itemCount":1,"paidCents":31000,"methods":["cash"],"lacksInvoice":false}],"page":1,"pageCount":1}`
	checkResponse(t, send(handler, http.MethodGet, "/api/sales?page=9", ""), http.StatusOK,
		day+`"saleCount":1,"totals":[{"method":"cash","amountCents":31000}],`+summary+`,"isCancelled":false,`+end)

	for range 2 {
		checkResponse(t, send(handler, http.MethodPost, path+"/cancel", ""), http.StatusNoContent, "")
	}
	checkResponse(t, send(handler, http.MethodGet, "/api/sales", ""), http.StatusOK,
		day+`"saleCount":0,"totals":[],`+summary+`,"isCancelled":true,`+end)
	if err := json.Unmarshal(send(handler, http.MethodGet, path, "").Body.Bytes(), &sale); err != nil || sale.CancelledAt == nil {
		t.Errorf("got %+v, %v; want it cancelled", sale, err)
	}
	checkResponse(t, send(handler, http.MethodGet, "/api/sales?day=2020-01-01", ""), http.StatusOK,
		`{"day":"2020-01-01","previousDay":"","nextDay":"`+time.Now().Format(time.DateOnly)+`","saleCount":0,"totals":[],"sales":[],"page":1,"pageCount":1}`)

	const notFound = `{"error":{"code":"not_found","message":"The sale does not exist."}}`
	checkResponse(t, send(handler, http.MethodGet, "/api/sales/other", ""), http.StatusNotFound, notFound)
	checkResponse(t, send(handler, http.MethodPost, "/api/sales/other/cancel", ""), http.StatusNotFound, notFound)
}

func TestSalesRejectInvalidRequests(t *testing.T) {
	handler := newDatabaseHandler(t, filepath.Join(t.TempDir(), "pos.db"))
	tests := []struct{ name, method, path, body, wantMessage string }{
		{"page", http.MethodGet, "/api/sales?page=two", "", `page must be a number, got \"two\"`},
		{"day", http.MethodGet, "/api/sales?day=ayer", "", `invalid sale: the day must be a date, as in 2026-12-25, got \"ayer\"`},
		{"ID", http.MethodPut, "/api/sales/1",
			`{"items":[{"productId":"a","name":"Pan","quantity":1,"priceCents":1}],"payments":[{"method":"transfer","amountCents":1}]}`,
			`invalid sale: the ID must be a UUID, got \"1\"`},
		{"items", http.MethodPut, "/api/sales/" + saleID, `{"items":[],"payments":[]}`,
			"invalid sale: it must have 1 to 500 products, got 0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkResponse(t, send(handler, tt.method, tt.path, tt.body), http.StatusBadRequest,
				`{"error":{"code":"invalid_request","message":"`+tt.wantMessage+`"}}`)
		})
	}
}

func TestSalesOfExamplesAreDeletedWithThem(t *testing.T) {
	handler := newDatabaseHandler(t, filepath.Join(t.TempDir(), "pos.db"))
	checkResponse(t, send(handler, http.MethodPost, "/api/products/examples", `{"count":1}`), http.StatusNoContent, "")
	var page contract.ProductsResponse
	if err := json.Unmarshal(send(handler, http.MethodGet, "/api/products", "").Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	const path = "/api/sales/" + saleID
	response := send(handler, http.MethodPut, path, `{"items":[{"productId":"`+page.Products[0].ID+`","name":"Pan","quantity":1,"priceCents":1}],`+
		`"payments":[{"method":"transfer","amountCents":1}]}`)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body)
	}
	checkResponse(t, send(handler, http.MethodDelete, "/api/products/examples", ""), http.StatusNoContent, "")
	checkResponse(t, send(handler, http.MethodGet, path, ""), http.StatusNotFound,
		`{"error":{"code":"not_found","message":"The sale does not exist."}}`)
}

func TestPaymentSettings(t *testing.T) {
	handler := newDatabaseHandler(t, filepath.Join(t.TempDir(), "pos.db"))
	const path = "/api/payments/settings"
	checkResponse(t, send(handler, http.MethodGet, path, ""), http.StatusOK, `{"cashStepCents":1000,"transferAlias":""}`)
	checkResponse(t, send(handler, http.MethodPut, path, `{"cashStepCents":1,"transferAlias":"kiosco.mp"}`), http.StatusNoContent, "")
	checkResponse(t, send(handler, http.MethodGet, path, ""), http.StatusOK, `{"cashStepCents":1,"transferAlias":"kiosco.mp"}`)
	checkResponse(t, send(handler, http.MethodPut, path, `{"cashStepCents":3}`), http.StatusBadRequest,
		`{"error":{"code":"invalid_request","message":"invalid settings of payments: cash can be rounded to one of [1 1000 5000 10000] cents, got 3"}}`)
}
