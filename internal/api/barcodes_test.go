package api

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"pos/internal/barcodes"
)

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(request *http.Request) (*http.Response, error) { return f(request) }

func TestMatchBarcode(t *testing.T) {
	answer := func(body string) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	}
	tests := []struct {
		name       string
		internet   roundTripper
		wantStatus int
		wantBody   string
	}{
		{"known", func(r *http.Request) (*http.Response, error) {
			if r.URL.Path == "/photo.jpg" {
				return answer("\xFF\xD8\xFF")
			}
			if r.URL.Host != "www.jumbo.com.ar" {
				return answer("[]")
			}
			return answer(`[{"productName":"Goma","items":[{"ean":"7790040147720","images":[{"imageUrl":"https://a.test/photo.jpg"}]}]}]`)
		}, http.StatusOK, `{"name":"Goma","nameSource":"Jumbo","imageUrl":"data:image/jpeg;base64,/9j/","imageSource":"Jumbo"}`},
		{"unknown", func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusNotFound, Body: http.NoBody}, nil
		}, http.StatusOK, `{"name":"","nameSource":"","imageUrl":null,"imageSource":""}`},
		{"offline", func(r *http.Request) (*http.Response, error) {
			return nil, errors.New("no such host")
		}, http.StatusServiceUnavailable, `{"error":{"code":"internet_unavailable","message":"No site answered."}}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			finder := barcodes.NewFinder(&http.Client{Transport: tt.internet}, discardLogger)
			handler := NewHandler(Dependencies{Logger: discardLogger, BarcodeFinder: finder})
			checkResponse(t, send(handler, http.MethodGet, "/api/barcodes/7790040147720/match", ""), tt.wantStatus, tt.wantBody)
		})
	}
}

func TestListOffers(t *testing.T) {
	internet := roundTripper(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "www.jumbo.com.ar" {
			return nil, errors.New("no such host")
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`[{"productName":"Goma",
			"items":[{"ean":"7790040147720","sellers":[{"commertialOffer":{"Price":1500,"IsAvailable":true}}]}]}]`))}, nil
	})
	handler := NewHandler(Dependencies{Logger: discardLogger, BarcodeFinder: barcodes.NewFinder(&http.Client{Transport: internet}, discardLogger)})
	get := func(path string) *httptest.ResponseRecorder { return send(handler, http.MethodGet, path, "") }
	const goma = `{"offers":[{"name":"Goma","barcode":"7790040147720","priceCents":150000,"url":"","chainCount":0}]}`
	checkResponse(t, get("/api/prices/Jumbo?barcode=7790040147720"), http.StatusOK, goma)
	checkResponse(t, get("/api/prices/Jumbo?text=goma"), http.StatusOK, goma)
	checkResponse(t, get("/api/prices/Jumbo"), http.StatusOK, `{"offers":[]}`)
	checkResponse(t, get("/api/prices/D%C3%ADa?text=goma"), http.StatusServiceUnavailable,
		`{"error":{"code":"internet_unavailable","message":"The store did not answer."}}`)
	checkResponse(t, get("/api/prices/other?text=goma"), http.StatusNotFound,
		`{"error":{"code":"not_found","message":"The store does not exist."}}`)
	checkResponse(t, get("/api/barcodes/7790040147720/match/pending"), http.StatusOK, `{"sites":[]}`)
}
