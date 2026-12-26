package mercadopago_test

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"pos/internal/mercadopago"
	"pos/internal/mercadopago/mercadopagotest"
)

var account = mercadopago.Account{ID: mercadopagotest.AccountID, Name: "KIOSCO"}

func TestListTransfersLeavesOutTheRest(t *testing.T) {
	server := mercadopagotest.New(t)
	server.Add(1, 1000, nil)
	server.Add(2, 4350.5, map[string]any{"operation_type": "money_transfer", "payment_type_id": "account_money"})
	server.Add(3, "0.10", nil)
	for i, fields := range []map[string]any{
		{"operation_type": "money_transfer", "collector_id": 7}, // The owner sent it.
		{"operation_type": "regular_payment"},                   // A QR.
		{"payment_type_id": "ticket"},                           // Cash that the owner put in.
		{"status": "pending"},
		{"status": "rejected"},
		{"currency_id": "USD"},
		{"transaction_amount": 0},
		{"transaction_amount": 1.234},
		{"transaction_amount": nil},
		{"id": "x"},
	} {
		server.Add(int64(10+i), 1000, fields)
	}

	got, now, err := server.Client().ListTransfers(t.Context(), mercadopagotest.Token, account)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 12, 26, 21, 0, 0, 0, time.UTC)
	want := []mercadopago.Transfer{{"3", 10, at}, {"2", 435_050, at}, {"1", 100_000, at}}
	isSame := func(a, b mercadopago.Transfer) bool {
		return a.ID == b.ID && a.AmountCents == b.AmountCents && a.ArrivedAt.Equal(b.ArrivedAt)
	}
	if !slices.EqualFunc(got, want, isSame) || !now.Equal(at) {
		t.Errorf("got %v at %v, want %v at %v", got, now, want, at)
	}
}

func TestReasons(t *testing.T) {
	server := mercadopagotest.New(t)
	client := server.Client()
	if got, err := client.GetAccount(t.Context(), mercadopagotest.Token); err != nil || got != account {
		t.Errorf("got %+v, %v", got, err)
	}
	check := func(token string, want mercadopago.Reason) {
		t.Helper()
		_, err := client.GetAccount(t.Context(), token)
		_, _, listErr := client.ListTransfers(t.Context(), token, account)
		for _, err := range []error{err, listErr} {
			if mercadopago.ReasonOf(err) != want {
				t.Errorf("got %v, want the reason %q", err, want)
			} else if strings.Contains(err.Error(), token) {
				t.Errorf("the token is in the error %v", err)
			}
		}
	}
	check("otro", mercadopago.ReasonToken)
	server.Fail(http.StatusTooManyRequests)
	check(mercadopagotest.Token, mercadopago.ReasonUnavailable)
	server.Close()
	check(mercadopagotest.Token, mercadopago.ReasonOffline)
}

func TestTheTokenGoesNowhereElse(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { t.Error("it followed the redirect") }))
	defer other.Close()
	server := httptest.NewServer(http.RedirectHandler(other.URL, http.StatusFound))
	defer server.Close()
	_, err := mercadopago.NewClient(server.URL).GetAccount(t.Context(), mercadopagotest.Token)
	if mercadopago.ReasonOf(err) != mercadopago.ReasonUnavailable {
		t.Errorf("got %v", err)
	}
}
