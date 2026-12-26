package payments_test

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"pos/internal/database"
	"pos/internal/devices"
	"pos/internal/mercadopago"
	"pos/internal/mercadopago/mercadopagotest"
	"pos/internal/payments"
	"pos/internal/sales"
)

const price = 150_000

type shop struct {
	*testing.T
	server    *mercadopagotest.Server
	transfers *payments.Transfers
	db        *sql.DB
	dir       string
	identity  devices.Identity
}

// openShop returns one that is connected to its account.
func openShop(t *testing.T) shop {
	t.Helper()
	s := shop{T: t, server: mercadopagotest.New(t), dir: t.TempDir()}
	var err error
	if s.identity, err = devices.LoadIdentity(s.dir); err != nil {
		t.Fatal(err)
	}
	connection := database.NewConnection(filepath.Join(s.dir, "pos.db"), s.identity.ID)
	t.Cleanup(func() { connection.Close() })
	if s.db, err = connection.Get(t.Context()); err != nil {
		t.Fatal(err)
	}
	if s.transfers, err = payments.OpenTransfers(connection, s.dir, s.server.Client()); err != nil {
		t.Fatal(err)
	}
	if err := s.transfers.Connect(t.Context(), " "+mercadopagotest.Token+"\n"); err != nil {
		t.Fatal(err)
	}
	return s
}

// find checks which transfers are found, and returns when the cashier started to wait.
func (s shop) find(since time.Time, isSure bool, want ...string) time.Time {
	s.Helper()
	search, err := s.transfers.Find(s.Context(), price, since)
	if err != nil {
		s.Fatal(err)
	}
	var got []string
	for _, transfer := range search.Transfers {
		got = append(got, transfer.ID)
	}
	if !slices.Equal(got, want) || search.IsSure != isSure {
		s.Errorf("got %v, sure %t; want %v, sure %t", got, search.IsSure, want, isSure)
	}
	return search.Since
}

// sell charges a sale with a transfer, which the app did not see if it is empty.
func (s shop) sell(transferID string) (id string, err error) {
	payment := sales.Payment{Method: payments.MethodTransfer, AmountCents: price}
	if transferID != "" {
		payment.TransferID = &transferID
	}
	id = uuid.NewString()
	_, err = sales.Save(s.Context(), s.db, id, sales.Details{
		Items: []sales.Item{{ProductID: "p", Name: "Yerba", Quantity: 1, PriceCents: price}}, Payments: []sales.Payment{payment},
	})
	return id, err
}

func (s shop) mustSell(transferID string) string {
	s.Helper()
	id, err := s.sell(transferID)
	if err != nil {
		s.Fatal(err)
	}
	return id
}

func TestATransferThatArrivesWhileWaitingIsSure(t *testing.T) {
	s := openShop(t)
	since := s.find(time.Time{}, false)
	s.server.Wait(5 * time.Second)
	s.find(since, false)
	s.server.Add(1, 1500.01, nil)
	s.find(since, false)
	s.server.Add(2, 1500, nil)
	s.find(since, true, "2")
	// The time is that of Mercado Pago, so the cashier can come back to the same wait.
	s.server.Wait(5 * time.Second)
	s.find(since, true, "2")
}

func TestATransferPaysOnlyOneSale(t *testing.T) {
	s := openShop(t)
	since := s.find(time.Time{}, false)
	s.server.Add(1, 1500, nil)
	first := s.mustSell("1")
	s.find(since, false)
	if _, err := s.sell("1"); !errors.Is(err, sales.ErrTransferUsed) {
		t.Errorf("got %v, want ErrTransferUsed", err)
	}

	// The cashier made a mistake, and charges it again.
	if err := sales.Cancel(t.Context(), s.db, first); err != nil {
		t.Fatal(err)
	}
	s.server.Wait(time.Minute)
	s.find(time.Time{}, false, "1")
	s.mustSell("1")
}

func TestTheCashierSaysWhenItIsNotSure(t *testing.T) {
	t.Run("it arrived before", func(t *testing.T) {
		s := openShop(t)
		s.server.Add(1, 1500, nil)
		s.server.Wait(time.Minute)
		since := s.find(time.Time{}, false, "1")
		// Another one arrives, and any of them may be of this customer.
		s.server.Add(2, 1500, nil)
		s.find(since, false, "2", "1")
		s.server.Wait(time.Hour)
		s.find(time.Time{}, false)
	})
	t.Run("the one of the sale before may be late", func(t *testing.T) {
		s := openShop(t)
		s.mustSell("")
		since := s.find(time.Time{}, false)
		s.server.Add(1, 1500, nil)
		s.find(since, false, "1")
	})
	t.Run("there are other PCs", func(t *testing.T) {
		s := openShop(t)
		since := s.find(time.Time{}, false)
		s.server.Add(1, 1500, nil)
		s.find(since, true, "1")
		other, err := devices.LoadIdentity(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		if _, err := devices.Admit(t.Context(), s.db, s.identity, other.ID, "Caja 2"); err != nil {
			t.Fatal(err)
		}
		s.find(since, false, "1")
	})
}

func TestConnect(t *testing.T) {
	s := openShop(t)
	if name, isConnected := s.transfers.AccountName(); name != "KIOSCO" || !isConnected {
		t.Errorf("got %q, %t", name, isConnected)
	}
	for _, token := range []string{"", "corto", "TEST-1-122612-abcdefgh-42", "APP_USR-con espacios-122612", "APP_USR-1-122612-abc\r\nX: y"} {
		if err := s.transfers.Connect(t.Context(), token); !errors.Is(err, payments.ErrInvalidToken) {
			t.Errorf("%q: got %v, want ErrInvalidToken", token, err)
		}
	}
	// What does not work does not replace what does.
	if err := s.transfers.Connect(t.Context(), "APP_USR-1-122612-otro-42"); mercadopago.ReasonOf(err) != mercadopago.ReasonToken {
		t.Errorf("got %v, want that it does not accept the token", err)
	}
	s.find(time.Time{}, false)

	s.server.Add(1, 10, nil)
	if list, err := s.transfers.ListRecent(t.Context()); err != nil || len(list) != 1 || list[0].AmountCents != 1_000 {
		t.Errorf("got %v, %v", list, err)
	}
	s.server.Fail(http.StatusInternalServerError)
	if _, err := s.transfers.ListRecent(t.Context()); mercadopago.ReasonOf(err) != mercadopago.ReasonUnavailable {
		t.Errorf("got %v", err)
	}

	again, err := payments.OpenTransfers(nil, s.dir, s.server.Client())
	if err != nil {
		t.Fatal(err)
	}
	if name, isConnected := again.AccountName(); name != "KIOSCO" || !isConnected {
		t.Errorf("after opening it again: got %q, %t", name, isConnected)
	}
	if err := again.Disconnect(); err != nil {
		t.Fatal(err)
	}
	if _, err := again.Find(context.Background(), price, time.Time{}); !errors.Is(err, payments.ErrNotConnected) {
		t.Errorf("got %v, want ErrNotConnected", err)
	}
	content, err := os.ReadFile(filepath.Join(s.dir, "mercadopago.key"))
	if err != nil || bytes.Contains(content, []byte(mercadopagotest.Token)) {
		t.Errorf("the token is still in the file: %v", err)
	}
}
