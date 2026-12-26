package api

import (
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"pos/internal/api/contract"
	"pos/internal/database"
	"pos/internal/mercadopago/mercadopagotest"
	"pos/internal/payments"
)

func TestTransfers(t *testing.T) {
	dir := t.TempDir()
	server := mercadopagotest.New(t)
	connection := database.NewConnection(filepath.Join(dir, "pos.db"), "pc")
	t.Cleanup(func() { connection.Close() })
	transfers, err := payments.OpenTransfers(connection, dir, server.Client())
	if err != nil {
		t.Fatal(err)
	}
	handler := NewHandler(Dependencies{Logger: discardLogger, Database: connection, Transfers: transfers})
	const account, search = "/api/payments/account", "/api/payments/transfers/search?amount=12100"
	checkError := func(method, path, body string, status int, code contract.ErrorCode) {
		t.Helper()
		response := send(handler, method, path, body)
		if got := response.Body.String(); response.Code != status || !strings.Contains(got, `"code":"`+string(code)+`"`) {
			t.Errorf("%s %s: got %d, %s; want %d, %s", method, path, response.Code, got, status, code)
		}
	}

	checkResponse(t, send(handler, http.MethodGet, account, ""), http.StatusOK, `{"isConnected":false,"name":""}`)
	checkError(http.MethodGet, search, "", http.StatusConflict, contract.ErrorCodeMercadoPagoNotConnected)
	checkError(http.MethodPut, account, `{"token":"APP_USR-1-122612-otro-42"}`, http.StatusUnprocessableEntity, contract.ErrorCodeMercadoPagoToken)
	checkResponse(t, send(handler, http.MethodPut, account, `{"token":"`+mercadopagotest.Token+`"}`), http.StatusOK,
		`{"isConnected":true,"name":"KIOSCO"}`)

	first := getBody[contract.TransferSearchResponse](t, handler, search)
	if len(first.Transfers) != 0 || first.Transfers == nil {
		t.Errorf("got %+v", first)
	}
	server.Add(987, 121, nil)
	since, err := first.Since.MarshalText()
	if err != nil {
		t.Fatal(err)
	}
	found := getBody[contract.TransferSearchResponse](t, handler, search+"&since="+string(since))
	if !found.IsSure || len(found.Transfers) != 1 || found.Transfers[0].ID != "987" {
		t.Errorf("got %+v", found)
	}
	const sale = `{"items":[{"productId":"p","name":"Yerba","quantity":1,"priceCents":12100}],` +
		`"payments":[{"method":"transfer","amountCents":12100,"receivedCents":null,"transferId":"987"}]}`
	checkStatus(t, send(handler, http.MethodPut, "/api/sales/"+saleID, sale), http.StatusOK)
	// The same sale again is not another one.
	checkStatus(t, send(handler, http.MethodPut, "/api/sales/"+saleID, sale), http.StatusOK)
	checkError(http.MethodPut, "/api/sales/6f0c2b1e-5d3a-4c8e-9b6f-1a2d3c4b5e6f", sale, http.StatusConflict, contract.ErrorCodeTransferUsed)
	if recent := getBody[contract.RecentTransfersResponse](t, handler, "/api/payments/transfers"); len(recent.Transfers) != 1 {
		t.Errorf("got %+v", recent)
	}

	checkError(http.MethodGet, "/api/payments/transfers/search?amount=x", "", http.StatusBadRequest, contract.ErrorCodeInvalidRequest)
	checkError(http.MethodGet, search+"&since=ayer", "", http.StatusBadRequest, contract.ErrorCodeInvalidRequest)
	server.Fail(http.StatusServiceUnavailable)
	checkError(http.MethodGet, search, "", http.StatusBadGateway, contract.ErrorCodeMercadoPagoUnavailable)
	server.Close()
	checkError(http.MethodGet, search, "", http.StatusBadGateway, contract.ErrorCodeMercadoPagoOffline)
	checkResponse(t, send(handler, http.MethodDelete, account, ""), http.StatusNoContent, "")
	checkResponse(t, send(handler, http.MethodGet, account, ""), http.StatusOK, `{"isConnected":false,"name":""}`)
}
