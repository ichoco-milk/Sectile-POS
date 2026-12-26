package payments

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"pos/internal/database"
	"pos/internal/mercadopago"
	"pos/internal/secrets"
	"pos/internal/store"
)

const (
	// earlyTime is how long before the cashier starts to wait a transfer may have arrived, because the customer already
	// knew how much it was.
	earlyTime = 15 * time.Minute
	// unseenTime is for how long the transfer of a sale that was charged without seeing it can still arrive, and be
	// taken for that of the next customer.
	unseenTime = 30 * time.Minute
	// maxRecent is how many transfers ListRecent returns.
	maxRecent = 5
)

var (
	// ErrInvalidToken means that the text is not one that can see the transfers.
	ErrInvalidToken = errors.New("invalid token of Mercado Pago")
	// ErrNotConnected means that this PC has no token.
	ErrNotConnected = errors.New("Mercado Pago is not connected in this PC")
)

// Transfers sees the transfers that arrive to the account of the shop in Mercado Pago. Its token is in a file that only
// this user of this PC can read, and never goes to the database, the log nor the screen.
type Transfers struct {
	connection *database.Connection
	client     *mercadopago.Client
	path       string

	mu     sync.Mutex
	access access
}

type access struct {
	Token   string              `json:"token"`
	Account mercadopago.Account `json:"account"`
}

// OpenTransfers returns that of the folder of the data. If there is an error it is not connected.
func OpenTransfers(connection *database.Connection, dir string, client *mercadopago.Client) (*Transfers, error) {
	path := filepath.Join(dir, "mercadopago.key")
	saved, err := secrets.Load[access](path)
	if err != nil {
		err = fmt.Errorf("open the token of Mercado Pago: %w", err)
	}
	return &Transfers{connection: connection, client: client, path: path, access: saved}, err
}

func (t *Transfers) get() access {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.access
}

func (t *Transfers) set(changed access) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if err := secrets.Save(t.path, changed); err != nil {
		return fmt.Errorf("save the token of Mercado Pago: %w", err)
	}
	t.access = changed
	return nil
}

// AccountName returns that of the account that this PC is connected to, and whether there is one.
func (t *Transfers) AccountName() (string, bool) {
	current := t.get()
	return current.Account.Name, current.Token != ""
}

// validToken is what can go in a header. Those that start with TEST only see payments that are not real.
var validToken = regexp.MustCompile(`^[a-zA-Z0-9_-]{20,300}$`)

// Connect keeps a token once it has seen that it works.
func (t *Transfers) Connect(ctx context.Context, token string) error {
	token = strings.TrimSpace(token)
	if !validToken.MatchString(token) || strings.HasPrefix(token, "TEST-") {
		return ErrInvalidToken
	}
	account, err := t.client.GetAccount(ctx, token)
	if err != nil {
		return err
	}
	if _, _, err := t.client.ListTransfers(ctx, token, account); err != nil {
		return err
	}
	return t.set(access{token, account})
}

// Disconnect forgets the token. It still works until the owner renews it in Mercado Pago.
func (t *Transfers) Disconnect() error { return t.set(access{}) }

func (t *Transfers) list(ctx context.Context) ([]mercadopago.Transfer, time.Time, error) {
	current := t.get()
	if current.Token == "" {
		return nil, time.Time{}, ErrNotConnected
	}
	return t.client.ListTransfers(ctx, current.Token, current.Account)
}

// ListRecent returns the last ones, whatever they paid, so that the user sees that they are seen.
func (t *Transfers) ListRecent(ctx context.Context) ([]mercadopago.Transfer, error) {
	list, _, err := t.list(ctx)
	return list[:min(len(list), maxRecent)], err
}

// Search is what a customer may have paid with.
type Search struct {
	// Since is when the cashier started to wait, by the clock of Mercado Pago. The next search needs it.
	Since time.Time
	// Transfers are of the exact amount, and paid no sale. The last one is first.
	Transfers []mercadopago.Transfer
	// IsSure tells that the only one of Transfers has to be of this customer.
	IsSure bool
}

// Find looks for the transfer of a customer who has to pay an amount. The first time since is zero. Mercado Pago does not say
// who sent each one, so only the amount and the time tell whose it is.
func (t *Transfers) Find(ctx context.Context, amountCents int64, since time.Time) (Search, error) {
	list, now, err := t.list(ctx)
	if err != nil {
		return Search{}, err
	}
	search := Search{Since: since}
	if since.IsZero() {
		search.Since = now
	}
	var problem error
	// Only now, because nothing should hold the database while it waits for the internet.
	err = t.connection.Use(ctx, func(db *sql.DB) {
		queries := store.New(db)
		for _, transfer := range list {
			if transfer.AmountCents != amountCents || transfer.ArrivedAt.Before(search.Since.Add(-earlyTime)) {
				continue
			}
			isUsed, err := queries.IsTransferUsed(ctx, transfer.ID)
			if err != nil {
				problem = err
				return
			}
			if !isUsed {
				search.Transfers = append(search.Transfers, transfer)
			}
		}
		if len(search.Transfers) == 1 && !search.Transfers[0].ArrivedAt.Before(search.Since) {
			search.IsSure, problem = t.isAlone(ctx, queries, amountCents)
		}
	})
	if err := errors.Join(err, problem); err != nil {
		return Search{}, fmt.Errorf("look for the sales of the transfers: %w", err)
	}
	return search, nil
}

// isAlone tells whether nobody else can be waiting for a transfer of an amount.
func (t *Transfers) isAlone(ctx context.Context, queries *store.Queries, amountCents int64) (bool, error) {
	// This PC does not know what the others are charging now.
	pcs, err := queries.CountPCsWith(ctx, t.connection.DeviceID())
	if err != nil || pcs > 1 {
		return false, err
	}
	since := time.Now().Add(-unseenTime)
	hasUnseen, err := queries.HasUnseenTransfer(ctx, store.HasUnseenTransferParams{
		// The day of the shop may be the one before.
		Day: since.AddDate(0, 0, -1).Format(time.DateOnly), Since: since.UnixMilli(), AmountCents: amountCents,
	})
	return !hasUnseen, err
}
