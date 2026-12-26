package contract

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
}
