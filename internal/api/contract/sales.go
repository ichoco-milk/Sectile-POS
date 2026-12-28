package contract

import "time"

// SalesResponse is what was sold in a day, one page at a time.
type SalesResponse struct {
	// Day is a date, as in "2026-12-25".
	Day string `json:"day"`
	// PreviousDay and NextDay are the closest ones to go to, which are those with sales and today.
	// They are empty if there are none.
	PreviousDay string `json:"previousDay"`
	NextDay     string `json:"nextDay"`
	// SaleCount and Totals are of the whole day, without the sales that were cancelled.
	SaleCount int64          `json:"saleCount"`
	Totals    []PaymentTotal `json:"totals"`
	// Sales start with the last one.
	Sales []SaleSummary `json:"sales"`
	// Page is the page returned: the last one if the request went past it.
	Page      int64 `json:"page"`
	PageCount int64 `json:"pageCount"`
}

// PaymentTotal is what was paid with a method.
type PaymentTotal struct {
	Method      PaymentMethod `json:"method"`
	AmountCents int64         `json:"amountCents"`
}

// SaleSummary is what it takes to tell a sale from the others.
type SaleSummary struct {
	ID string `json:"id"`
	// Ticket is what people call it by, as in "A-0012".
	Ticket      string    `json:"ticket"`
	SoldAt      time.Time `json:"soldAt"`
	IsCancelled bool      `json:"isCancelled"`
	// FirstItem is the name of the first thing that it sold, of ItemCount.
	FirstItem string          `json:"firstItem"`
	ItemCount int64           `json:"itemCount"`
	PaidCents int64           `json:"paidCents"`
	Methods   []PaymentMethod `json:"methods"`
	// LacksInvoice tells that this PC could still invoice it. It is always false in one that does not invoice.
	LacksInvoice bool `json:"lacksInvoice"`
}

type Sale struct {
	ID string `json:"id"`
	// Ticket is what people call it by, as in "A-0012".
	Ticket string    `json:"ticket"`
	SoldAt time.Time `json:"soldAt"`
	// CancelledAt is null unless it was cancelled.
	CancelledAt *time.Time `json:"cancelledAt" tstype:"string | null,required"`
	SaleInput   `tstype:",extends"`
}

// SaleInput is the body that saves a sale. Its ID is in the address, and the frontend makes it:
// to ask again after losing the answer is safe, because the same sale is saved once.
type SaleInput struct {
	Items    []SaleItem `json:"items"`
	Payments []Payment  `json:"payments"`
}

// SaleItem has the name and the price that the customer saw.
type SaleItem struct {
	ProductID string `json:"productId"`
	Name      string `json:"name"`
	Quantity  int64  `json:"quantity"`
	// PriceCents is that of each unit.
	PriceCents int64 `json:"priceCents"`
	// IsUnlisted tells that it was not in the inventory. Its ProductID is then a UUID that the frontend makes, or that of the
	// PendingProduct if it is the same thing.
	IsUnlisted bool `json:"isUnlisted"`
	// Barcode is what was scanned to sell something unlisted. It is empty in the rest.
	Barcode string `json:"barcode"`
}

// PendingProductsResponse has what was sold without being in the inventory and is still not there, with what was sold last at the
// end.
type PendingProductsResponse struct {
	Products []PendingProduct `json:"products"`
}

type PendingProduct struct {
	// ID is the one that the product will have.
	ID string `json:"id"`
	// Name and PriceCents are those of the last sale.
	Name       string `json:"name"`
	PriceCents int64  `json:"priceCents"`
	// Barcode is empty if nobody scanned it.
	Barcode string `json:"barcode"`
	// Units are all those that were sold.
	Units int64 `json:"units"`
}

type Payment struct {
	Method PaymentMethod `json:"method"`
	// AmountCents is what it pays of the sale. In cash it may be a bit less than what the items add
	// up to, because it is rounded.
	AmountCents int64 `json:"amountCents"`
	// ReceivedCents is what the customer handed over, whose rest is the change. It is null if nobody
	// wrote it.
	ReceivedCents *int64 `json:"receivedCents" tstype:"number | null,required"`
	// TransferID is that of the transfer that the app saw arrive. It is null if it saw none.
	TransferID *string `json:"transferId" tstype:"string | null,required"`
}
