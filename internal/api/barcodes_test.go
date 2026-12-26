package api

import (
	"errors"
	"io"
	"net/http"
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
