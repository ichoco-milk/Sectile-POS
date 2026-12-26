package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pos/internal/api/contract"
	"pos/internal/arca"
	"pos/internal/arca/arcatest"
	"pos/internal/database"
	"pos/internal/invoices"
)

// newInvoicingHandler returns the API of a PC that sends its invoices to server.
func newInvoicingHandler(t *testing.T, server *arcatest.Server) http.Handler {
	t.Helper()
	dir := t.TempDir()
	connection := database.NewConnection(filepath.Join(dir, "pos.db"), "pc")
	t.Cleanup(func() { connection.Close() })
	keyring, err := invoices.OpenKeyring(dir)
	if err != nil {
		t.Fatal(err)
	}
	office := invoices.NewOffice(connection, keyring, func(bool) *arca.Client { return server.Client() }, discardLogger)
	t.Cleanup(office.Start())
	return NewHandler(Dependencies{Logger: discardLogger, Database: connection, Invoices: office})
}

const (
	invoiceSettings = `{"condition":"registered","cuit":"20123456786","name":"Kiosco","address":"Mitre 1","grossIncome":"901-1",` +
		`"startedOn":"2020-03-01","identifyFromCents":1000000000,"defaultVatBasisPoints":2100}`
	anyCustomer     = `{"docType":99,"docNumber":0,"condition":5,"name":"","address":""}`
	saleOfYerba     = `{"items":[{"productId":"p","name":"Yerba","quantity":1,"priceCents":12100}],"payments":[{"method":"transfer","amountCents":12100}]}`
	invoicesOfASale = "/api/sales/" + saleID + "/invoices"
)

func checkStatus(t *testing.T, response *httptest.ResponseRecorder, want int) {
	t.Helper()
	if response.Code != want {
		t.Fatalf("status = %d, want %d: %s", response.Code, want, response.Body)
	}
}

func decode[T any](t *testing.T, response *httptest.ResponseRecorder) T {
	t.Helper()
	checkStatus(t, response, http.StatusOK)
	var body T
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

// prepareInvoicing does what the user does in the settings.
func prepareInvoicing(t *testing.T, handler http.Handler, server *arcatest.Server) {
	t.Helper()
	const access = "/api/invoices/access/test"
	checkStatus(t, send(handler, http.MethodPut, "/api/invoices/settings", invoiceSettings), http.StatusNoContent)
	request := decode[contract.InvoiceCertificateRequest](t, send(handler, http.MethodPost, access+"/request", ""))
	certificate, err := server.Issue([]byte(request.Content), time.Now().AddDate(2, 0, 0))
	if err != nil {
		t.Fatal(err)
	}
	checkStatus(t, send(handler, http.MethodPut, access+"/certificate",
		toJSON(t, contract.InvoiceCertificateInput{Content: string(certificate)})), http.StatusNoContent)
	checkStatus(t, send(handler, http.MethodPut, access+"/point", `{"pointOfSale":5}`), http.StatusNoContent)
	if check := decode[contract.InvoiceCheckResponse](t, send(handler, http.MethodPost, access+"/check", "")); check.Problem != nil {
		t.Fatalf("got the problem %+v", *check.Problem)
	}
}

// waitForInvoice returns the last invoice of the sale when it has a status.
func waitForInvoice(t *testing.T, handler http.Handler, status contract.InvoiceStatus) contract.InvoiceSummary {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		list := getBody[contract.SaleInvoicesResponse](t, handler, invoicesOfASale).Invoices
		if len(list) > 0 && list[0].Status == status {
			return list[0]
		}
		if time.Now().After(deadline) {
			t.Fatalf("no invoice became %s: %+v", status, list)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestASaleIsInvoicedAndUndone(t *testing.T) {
	server := arcatest.New(t)
	handler := newInvoicingHandler(t, server)
	if overview := getBody[contract.InvoiceOverview](t, handler, "/api/invoices/overview"); overview.IsReady || !overview.IsTest {
		t.Errorf("a new PC says %+v, want it for tests and not ready", overview)
	}
	checkStatus(t, send(handler, http.MethodPut, "/api/sales/"+saleID, saleOfYerba), http.StatusOK)
	checkResponse(t, send(handler, http.MethodPost, invoicesOfASale, anyCustomer), http.StatusConflict,
		`{"error":{"code":"invoice_not_ready","message":"This PC is not ready to invoice."}}`)

	prepareInvoicing(t, handler, server)
	access := send(handler, http.MethodGet, "/api/invoices/access", "")
	checkStatus(t, access, http.StatusOK)
	if strings.Contains(access.Body.String(), "KEY") {
		t.Error("the key of ARCA left the backend")
	}

	checkStatus(t, send(handler, http.MethodPost, invoicesOfASale, anyCustomer), http.StatusOK)
	summary := waitForInvoice(t, handler, contract.InvoiceStatusAuthorized)
	if summary.Number != "00005-00000001" || summary.Letter != "B" || summary.TotalCents != 12100 || summary.Needs != contract.InvoiceNeedNothing {
		t.Errorf("got %+v", summary)
	}
	invoice := getBody[contract.Invoice](t, handler, "/api/invoices/"+summary.ID)
	if invoice.CAE == "" || invoice.QR == nil || invoice.QR.Path == "" || invoice.TypeCode != "06" || invoice.NetCents != 10000 {
		t.Errorf("got %+v", invoice)
	}
	checkStatus(t, send(handler, http.MethodPost, "/api/invoices/"+summary.ID+"/credit", ""), http.StatusBadRequest)

	checkStatus(t, send(handler, http.MethodPost, "/api/sales/"+saleID+"/cancel", ""), http.StatusNoContent)
	if overview := getBody[contract.InvoiceOverview](t, handler, "/api/invoices/overview"); overview.ToCheckCount != 1 {
		t.Errorf("got %+v, want one to check", overview)
	}
	checkStatus(t, send(handler, http.MethodPost, "/api/invoices/"+summary.ID+"/credit", ""), http.StatusNoContent)
	if credit := waitForInvoice(t, handler, contract.InvoiceStatusAuthorized); !credit.IsCredit {
		t.Errorf("got %+v, want a credit note", credit)
	}
	if list := getBody[contract.InvoicesResponse](t, handler, "/api/invoices"); len(list.Invoices) != 2 || len(list.ToCheck) != 0 {
		t.Errorf("got %+v, want two and nothing to check", list)
	}
}

func TestInvoicesReportWhatARCASays(t *testing.T) {
	server := arcatest.New(t)
	handler := newInvoicingHandler(t, server)
	prepareInvoicing(t, handler, server)
	server.Fail = func(operation string) *arcatest.Failure {
		if operation == "FECAESolicitar" {
			return &arcatest.Failure{Code: 10015, Message: "El DNI no existe"}
		}
		return nil
	}
	checkStatus(t, send(handler, http.MethodPut, "/api/sales/"+saleID, saleOfYerba), http.StatusOK)
	checkStatus(t, send(handler, http.MethodPost, invoicesOfASale, anyCustomer), http.StatusOK)
	rejected := waitForInvoice(t, handler, contract.InvoiceStatusRejected)
	if len(rejected.Notes) != 1 || rejected.Notes[0] != "El DNI no existe" || rejected.Needs != contract.InvoiceNeedRetry {
		t.Errorf("got %+v", rejected)
	}
}

func TestInvoicesRejectInvalidRequests(t *testing.T) {
	handler := newInvoicingHandler(t, arcatest.New(t))
	tests := []struct {
		name, method, path, body string
		wantStatus               int
		wantCode                 contract.ErrorCode
	}{
		{"environment", http.MethodPut, "/api/invoices/access/other/point", `{"pointOfSale":5}`, http.StatusBadRequest, contract.ErrorCodeInvalidRequest},
		{"point of sale", http.MethodPut, "/api/invoices/access/test/point", `{"pointOfSale":0}`, http.StatusBadRequest, contract.ErrorCodeInvalidRequest},
		{"CUIT", http.MethodPut, "/api/invoices/settings", strings.Replace(invoiceSettings, "20123456786", "20123456780", 1),
			http.StatusBadRequest, contract.ErrorCodeInvalidRequest},
		{"certificate", http.MethodPut, "/api/invoices/access/test/certificate", `{"content":"nothing"}`,
			http.StatusConflict, contract.ErrorCodeCertificateInvalid},
		{"invoice", http.MethodGet, "/api/invoices/other", "", http.StatusNotFound, contract.ErrorCodeNotFound},
		{"page", http.MethodGet, "/api/invoices?page=two", "", http.StatusBadRequest, contract.ErrorCodeInvalidRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := send(handler, tt.method, tt.path, tt.body)
			checkStatus(t, response, tt.wantStatus)
			if !strings.Contains(response.Body.String(), `"code":"`+string(tt.wantCode)+`"`) {
				t.Errorf("got %s, want the code %s", response.Body, tt.wantCode)
			}
		})
	}
}
