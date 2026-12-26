package api

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"testing"

	"pos/internal/api/contract"
)

// createProduct returns the ID that the API gave to a new product.
func createProduct(t *testing.T, handler http.Handler, body string) string {
	t.Helper()
	response := send(handler, http.MethodPost, "/api/products", body)
	var created contract.ProductCreatedResponse
	if err := json.Unmarshal(response.Body.Bytes(), &created); err != nil || response.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s, want an ID", response.Code, response.Body)
	}
	return created.ID
}

// checkProduct returns the revision that comes with the product.
func checkProduct(t *testing.T, handler http.Handler, id, want string) string {
	t.Helper()
	got := getBody[contract.ProductToChange](t, handler, "/api/products/"+id)
	encoded, err := json.Marshal(got.Product)
	if err != nil {
		t.Fatal(err)
	}
	if string(encoded) != want {
		t.Errorf("got  %s\nwant %s", encoded, want)
	}
	return got.Revision
}

func TestProductLifecycle(t *testing.T) {
	handler := newDatabaseHandler(t, filepath.Join(t.TempDir(), "pos.db"))
	const (
		empty    = `{"products":[],"page":1,"pageCount":1}`
		notFound = `{"error":{"code":"not_found","message":"The product does not exist."}}`
		taken    = `{"error":{"code":"barcode_taken","message":"Another product has that barcode."}}`
	)
	checkResponse(t, send(handler, http.MethodGet, "/api/products", ""), http.StatusOK, empty)

	png := base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\n"))
	const imageURL = "/api/images/4c4b6a3be1314ab86138bef4314dde022e600960d8689a2c8f8631802d20dab6"
	id := createProduct(t, handler, `{"name":"Goma","barcode":"036000291452","price":{"costCents":10000,"formula":"30% + IVA"},`+
		`"quantity":{"kind":"count","amount":12},"image":"`+png+`"}`)
	product := `{"id":"` + id + `","name":"Goma","barcode":"0036000291452","costCents":10000,"formula":"30% + IVA","quantity":12,` +
		`"usesCost":true,"priceCents":15730,"profitCents":3000,"imageUrl":"` + imageURL + `"}`
	revision := checkProduct(t, handler, id, product)
	checkResponse(t, send(handler, http.MethodGet, "/api/products?page=1", ""), http.StatusOK,
		`{"products":[`+product+`],"page":1,"pageCount":1}`)

	checkResponse(t, send(handler, http.MethodGet, "/api/barcodes/036000291452/products", ""), http.StatusOK,
		`{"barcode":"0036000291452","products":[`+product+`]}`)
	checkResponse(t, send(handler, http.MethodGet, "/api/barcodes/https:%2F%2Fexample.com%2F01%2F00036000291452%3F17=271231/products", ""),
		http.StatusOK, `{"barcode":"0036000291452","products":[`+product+`]}`)
	checkResponse(t, send(handler, http.MethodGet, "/api/barcodes/A%2F1/products", ""), http.StatusOK, `{"barcode":"A/1","products":[]}`)
	checkResponse(t, send(handler, http.MethodPost, "/api/products",
		`{"name":"Otra","barcode":"0036000291452","price":{"formula":"1"}}`), http.StatusConflict, taken)

	image := send(handler, http.MethodGet, imageURL, "")
	if image.Code != http.StatusOK || image.Header().Get("Content-Type") != "image/png" || image.Body.Len() == 0 {
		t.Errorf("image: status %d, type %q, %d bytes", image.Code, image.Header().Get("Content-Type"), image.Body.Len())
	}
	checkResponse(t, send(handler, http.MethodGet, "/api/images/other", ""), http.StatusNotFound,
		`{"error":{"code":"not_found","message":"The image does not exist."}}`)

	update := func(revision, body string, want int) {
		t.Helper()
		checkResponse(t, send(handler, http.MethodPut, "/api/products/"+id,
			fmt.Sprintf(`{"revision":%q,%s}`, revision, body)), http.StatusNoContent, "")
		product = fmt.Sprintf(`{"id":"%s","name":"Goma","barcode":"","costCents":null,"formula":"100,56","quantity":%d,"usesCost":false,`+
			`"priceCents":10056,"profitCents":null,"imageUrl":"%s"}`, id, want, imageURL)
		if checkProduct(t, handler, id, product) == revision {
			t.Error("the revision is the same after a change")
		}
	}
	update("", `"barcode":"","price":{"formula":"100.56"}`, 12)
	update("", `"quantity":{"kind":"move","amount":-2}`, 10)
	// Whoever opened the form before those two units were gone counts them.
	update(revision, `"quantity":{"kind":"count","amount":5}`, 3)

	for _, attempt := range []string{"first", "repeated"} {
		t.Run(attempt+" delete", func(t *testing.T) {
			checkResponse(t, send(handler, http.MethodDelete, "/api/products/"+id, ""), http.StatusNoContent, "")
		})
	}
	checkResponse(t, send(handler, http.MethodGet, "/api/products", ""), http.StatusOK, empty)
	checkResponse(t, send(handler, http.MethodGet, "/api/products/"+id, ""), http.StatusNotFound, notFound)
	checkResponse(t, send(handler, http.MethodPut, "/api/products/"+id, `{"name":"Goma"}`), http.StatusNotFound, notFound)

	checkResponse(t, send(handler, http.MethodGet, "/api/products/deleted?page=1&search=goma", ""), http.StatusOK,
		`{"products":[`+product+`],"page":1,"pageCount":1}`)
	checkResponse(t, send(handler, http.MethodPost, "/api/products/"+id+"/restore", ""), http.StatusNoContent, "")
	checkProduct(t, handler, id, product)
	checkResponse(t, send(handler, http.MethodGet, "/api/products/deleted", ""), http.StatusOK, empty)
	checkResponse(t, send(handler, http.MethodPost, "/api/products/other/restore", ""), http.StatusNotFound, notFound)
}

func TestRestoringAProductWhoseBarcodeWasUsedAgain(t *testing.T) {
	handler := newDatabaseHandler(t, filepath.Join(t.TempDir(), "pos.db"))
	const body = `{"name":"Goma","barcode":"A-1","price":{"formula":"1"}}`
	id := createProduct(t, handler, body)
	checkResponse(t, send(handler, http.MethodDelete, "/api/products/"+id, ""), http.StatusNoContent, "")
	createProduct(t, handler, body)
	checkResponse(t, send(handler, http.MethodPost, "/api/products/"+id+"/restore", ""), http.StatusConflict,
		`{"error":{"code":"barcode_taken","message":"Another product has that barcode."}}`)
}

func TestProductsRejectInvalidRequests(t *testing.T) {
	handler := newDatabaseHandler(t, filepath.Join(t.TempDir(), "pos.db"))
	script := base64.StdEncoding.EncodeToString([]byte("<svg onload='alert(1)'/>"))
	tests := []struct{ name, method, path, body, wantMessage string }{
		{"page", http.MethodGet, "/api/products?page=two", "", `page must be a number, got \"two\"`},
		{"name", http.MethodPost, "/api/products", `{"price":{"formula":"1"}}`,
			"create product: invalid product: the name must have 1 to 200 characters"},
		{"formula", http.MethodPost, "/api/products", `{"name":"Goma","price":{"formula":"1 + X"}}`,
			`create product: formula: unknown_variable at \"X\"`},
		{"quantity", http.MethodPost, "/api/products", `{"name":"Goma","price":{"formula":"1"},"quantity":{"kind":"move","amount":-1}}`,
			"create product: invalid product: the quantity must be between 0 and 1000000000"},
		{"image", http.MethodPost, "/api/products", `{"name":"Goma","image":"` + script + `"}`,
			"invalid product: the image must be JPEG, PNG or WebP, got text/plain; charset=utf-8"},
		{"price", http.MethodGet, "/api/formulas/price?costCents=1.5", "", `costCents must be a whole number, got \"1.5\"`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checkResponse(t, send(handler, tt.method, tt.path, tt.body), http.StatusBadRequest,
				`{"error":{"code":"invalid_request","message":"`+tt.wantMessage+`"}}`)
		})
	}
}

func TestExampleProducts(t *testing.T) {
	handler := newDatabaseHandler(t, filepath.Join(t.TempDir(), "pos.db"))
	checkResponse(t, send(handler, http.MethodPost, "/api/products/examples", `{"count":2}`), http.StatusNoContent, "")
	var page contract.ProductsResponse
	response := send(handler, http.MethodGet, "/api/products", "")
	if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil || len(page.Products) != 2 {
		t.Errorf("got %s, want 2 examples", response.Body)
	}
	checkResponse(t, send(handler, http.MethodDelete, "/api/products/examples", ""), http.StatusNoContent, "")
	checkResponse(t, send(handler, http.MethodGet, "/api/products", ""), http.StatusOK,
		`{"products":[],"page":1,"pageCount":1}`)
	checkResponse(t, send(handler, http.MethodPost, "/api/products/examples", `{"count":0}`), http.StatusBadRequest,
		`{"error":{"code":"invalid_request","message":"invalid product: there must be 1 to 1000 examples, got 0"}}`)
}
