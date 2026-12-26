// Package mercadopago looks at the money that arrives to an account of Mercado Pago. It only reads, and uses nothing but
// the standard library: who writes this code sees the token of the account.
package mercadopago

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	// Address is that of the API.
	Address = "https://api.mercadopago.com"
	// timeout is less than that of the frontend, which has to know what happened.
	timeout = 8 * time.Second
	// maxAnswerBytes is far more than what maxPayments take.
	maxAnswerBytes = 8 << 20
	// maxPayments are the last ones that it asks for, of any kind.
	maxPayments = 50
)

// Reason is why Mercado Pago did not answer what was asked.
type Reason string

const (
	// ReasonOffline means that there was no answer.
	ReasonOffline Reason = "offline"
	// ReasonToken means that it does not accept the token.
	ReasonToken Reason = "token"
	// ReasonUnavailable is any other one.
	ReasonUnavailable Reason = "unavailable"
)

// Error is why Mercado Pago did not answer what was asked. It never has the token.
type Error struct {
	Reason Reason
	cause  error
}

func (e *Error) Error() string { return fmt.Sprintf("Mercado Pago: %s: %v", e.Reason, e.cause) }

func (e *Error) Unwrap() error { return e.cause }

// ReasonOf returns that of an error, or an empty one if it does not come from Mercado Pago.
func ReasonOf(err error) Reason {
	if problem, ok := errors.AsType[*Error](err); ok {
		return problem.Reason
	}
	return ""
}

// Client asks the API with the token of an account.
type Client struct {
	http    *http.Client
	address string
}

// NewClient returns one for the API at an address, which is Address except in the tests.
func NewClient(address string) *Client {
	return &Client{address: address, http: &http.Client{
		Timeout: timeout,
		// The API has none, and the token must not go anywhere else.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// Account is whose a token is.
type Account struct {
	ID int64 `json:"id"`
	// Name is what the owner knows it by.
	Name string `json:"nickname"`
}

func (c *Client) GetAccount(ctx context.Context, token string) (Account, error) {
	var account Account
	if _, err := c.get(ctx, token, "/users/me", &account); err != nil {
		return Account{}, fmt.Errorf("read the account: %w", err)
	}
	if account.ID == 0 {
		return Account{}, fmt.Errorf("read the account: %w", &Error{ReasonUnavailable, errors.New("it has no ID")})
	}
	return account, nil
}

// Transfer is money that somebody sent to the account.
type Transfer struct {
	ID          string
	AmountCents int64
	ArrivedAt   time.Time
}

// payment is what the API says of any movement that it takes for one. Not all of what is needed to tell the transfers is
// in its documentation: those to an alias were looked at in real accounts by other people.
type payment struct {
	ID            int64  `json:"id"`
	Status        string `json:"status"`
	OperationType string `json:"operation_type"`
	PaymentType   string `json:"payment_type_id"`
	Currency      string `json:"currency_id"`
	CollectorID   int64  `json:"collector_id"`
	// Amount is a number, or a text in some examples.
	Amount     json.Number `json:"transaction_amount"`
	CreatedAt  time.Time   `json:"date_created"`
	ApprovedAt *time.Time  `json:"date_approved"`
}

// ListTransfers returns those that arrived in the last day, the last one first, and what time it is for Mercado Pago. The
// clock of this PC may be wrong.
func (c *Client) ListTransfers(ctx context.Context, token string, account Account) (list []Transfer, now time.Time, err error) {
	query := url.Values{
		"sort": {"date_created"}, "criteria": {"desc"}, "range": {"date_created"},
		"begin_date": {"NOW-1DAYS"}, "end_date": {"NOW"}, "limit": {strconv.Itoa(maxPayments)},
	}
	// One that cannot be read must not hide the others.
	var answer struct {
		Results []json.RawMessage `json:"results"`
	}
	now, err = c.get(ctx, token, "/v1/payments/search?"+query.Encode(), &answer)
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("list the transfers: %w", err)
	}
	for _, result := range answer.Results {
		var found payment
		if json.Unmarshal(result, &found) != nil || !found.isTransferTo(account) {
			continue
		}
		cents, ok := parseCents(found.Amount.String())
		if !ok {
			continue
		}
		arrivedAt := found.CreatedAt
		if found.ApprovedAt != nil {
			arrivedAt = *found.ApprovedAt
		}
		list = append(list, Transfer{ID: strconv.FormatInt(found.ID, 10), AmountCents: cents, ArrivedAt: arrivedAt})
	}
	return list, now, nil
}

func (p payment) isTransferTo(account Account) bool {
	if p.ID == 0 || p.Status != "approved" || p.Currency != "ARS" {
		return false
	}
	switch p.OperationType {
	case "account_fund":
		// From a bank or another wallet. The owner can also put cash in the account, or use a card.
		return p.PaymentType == "bank_transfer"
	case "money_transfer":
		// From another account of Mercado Pago. Those that the owner sends are in the same list.
		return p.CollectorID == account.ID
	default:
		return false
	}
}

// parseCents reads an amount in pesos, as in "1234.5", without going through a float.
func parseCents(text string) (int64, bool) {
	pesos, decimals, _ := strings.Cut(text, ".")
	decimals = strings.TrimRight(decimals, "0")
	if len(decimals) > 2 {
		return 0, false
	}
	cents, err := strconv.ParseInt(pesos+decimals+strings.Repeat("0", 2-len(decimals)), 10, 64)
	return cents, err == nil && cents > 0
}

// get reads the answer into target, and returns when it was made.
func (c *Client) get(ctx context.Context, token, path string, target any) (time.Time, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.address+path, nil)
	if err != nil {
		return time.Time{}, fmt.Errorf("prepare the request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("User-Agent", "POS/1.0")
	response, err := c.http.Do(request)
	if err != nil {
		return time.Time{}, &Error{ReasonOffline, err}
	}
	defer response.Body.Close()
	switch response.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized, http.StatusForbidden:
		return time.Time{}, &Error{ReasonToken, errors.New(response.Status)}
	default:
		return time.Time{}, &Error{ReasonUnavailable, errors.New(response.Status)}
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, maxAnswerBytes)).Decode(target); err != nil {
		return time.Time{}, &Error{ReasonUnavailable, fmt.Errorf("read the answer: %w", err)}
	}
	now, err := http.ParseTime(response.Header.Get("Date"))
	if err != nil {
		now = time.Now()
	}
	return now, nil
}
