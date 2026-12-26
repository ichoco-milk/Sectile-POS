package contract

import "time"

type PaymentMethod string

const (
	PaymentMethodCash     PaymentMethod = "cash"
	PaymentMethodTransfer PaymentMethod = "transfer"
)

// PaymentSettings are how the shop charges.
type PaymentSettings struct {
	// CashStepCents is what the total is rounded down to a multiple of when it is paid in cash. With
	// 1 it is not rounded.
	CashStepCents int64 `json:"cashStepCents"`
	// TransferAlias is what the customers transfer to: an alias, or the 22 digits of a CBU or CVU. It is
	// empty until somebody writes it.
	TransferAlias string `json:"transferAlias"`
}

// PaymentAccount is the one of Mercado Pago where this PC sees the transfers arrive.
type PaymentAccount struct {
	IsConnected bool `json:"isConnected"`
	// Name is what its owner knows it by.
	Name string `json:"name"`
}

// PaymentAccountInput connects this PC. The token is never sent back.
type PaymentAccountInput struct {
	Token string `json:"token"`
}

// Transfer is money that arrived to the account.
type Transfer struct {
	ID          string    `json:"id"`
	AmountCents int64     `json:"amountCents"`
	ArrivedAt   time.Time `json:"arrivedAt"`
}

// RecentTransfersResponse has the last ones that arrived today, whatever they paid.
type RecentTransfersResponse struct {
	Transfers []Transfer `json:"transfers"`
}

// TransferSearchResponse is what a customer may have paid with.
type TransferSearchResponse struct {
	// Since is when the cashier started to wait, for Mercado Pago. The next search sends it.
	Since time.Time `json:"since"`
	// Transfers are of the exact amount, and paid no sale.
	Transfers []Transfer `json:"transfers"`
	// IsSure tells that the only one of Transfers has to be of this customer. Otherwise the cashier says.
	IsSure bool `json:"isSure"`
}
