// Package mercadopagotest is a Mercado Pago for the tests.
package mercadopagotest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"time"

	"pos/internal/mercadopago"
)

const (
	Token     = "APP_USR-1-122612-abc-42"
	AccountID = 42
)

// Server has one account, whose token is Token.
type Server struct {
	*httptest.Server

	mu       sync.Mutex
	now      time.Time
	status   int
	payments []map[string]any
}

// New returns one that ends with the test.
func New(t interface{ Cleanup(func()) }) *Server {
	s := &Server{now: time.Date(2026, 12, 26, 21, 0, 0, 0, time.UTC), status: http.StatusOK}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /users/me", s.answer(func() any { return map[string]any{"id": AccountID, "nickname": "KIOSCO"} }))
	mux.HandleFunc("GET /v1/payments/search", s.answer(func() any { return map[string]any{"results": s.payments} }))
	s.Server = httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s
}

// Client returns one that asks this server.
func (s *Server) Client() *mercadopago.Client { return mercadopago.NewClient(s.URL) }

func (s *Server) answer(body func() any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		w.Header().Set("Date", s.now.Format(http.TimeFormat))
		status := s.status
		if r.Header.Get("Authorization") != "Bearer "+Token {
			status = http.StatusUnauthorized
		}
		w.WriteHeader(status)
		if status == http.StatusOK {
			_ = json.NewEncoder(w).Encode(body())
		}
	}
}

// Fail makes it answer with a status from now on.
func (s *Server) Fail(status int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status = status
}

// Wait moves its clock.
func (s *Server) Wait(d time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.now = s.now.Add(d)
}

// Add adds a payment, the last one first, as a transfer from a bank that arrives now. The fields replace its own.
func (s *Server) Add(id int64, pesos any, fields map[string]any) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now.In(time.FixedZone("", -4*60*60)).Format("2006-01-02T15:04:05.000-07:00")
	payment := map[string]any{
		"id": id, "status": "approved", "operation_type": "account_fund", "payment_type_id": "bank_transfer", "payment_method_id": "cvu",
		"currency_id": "ARS", "collector_id": AccountID, "transaction_amount": pesos, "date_created": now, "date_approved": now,
	}
	for name, value := range fields {
		payment[name] = value
	}
	s.payments = append([]map[string]any{payment}, s.payments...)
}
