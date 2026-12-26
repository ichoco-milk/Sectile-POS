package contract

import "time"

// InvoicesResponse has the last invoices, one page at a time, and those that need somebody.
type InvoicesResponse struct {
	// ToCheck is empty except in the first page.
	ToCheck []InvoiceSummary `json:"toCheck"`
	// Invoices start with the last one.
	Invoices []InvoiceSummary `json:"invoices"`
	// Page is the page returned: the last one if the request went past it.
	Page      int64 `json:"page"`
	PageCount int64 `json:"pageCount"`
}

// SaleInvoicesResponse has the invoices of a sale, the last one first.
type SaleInvoicesResponse struct {
	Invoices []InvoiceSummary `json:"invoices"`
}

// InvoiceOverview is how the invoices are, in the environment of ARCA that this PC uses.
type InvoiceOverview struct {
	// IsReady tells whether this PC can invoice.
	IsReady bool `json:"isReady"`
	// IsTest tells that what this PC invoices is worth nothing.
	IsTest bool `json:"isTest"`
	// PendingCount is of all the PCs. PendingSince is when the oldest one was asked for, or null.
	PendingCount int64      `json:"pendingCount"`
	PendingSince *time.Time `json:"pendingSince" tstype:"string | null,required"`
	ToCheckCount int64      `json:"toCheckCount"`
	// CertificateEndsAt is null if there is no certificate.
	CertificateEndsAt *time.Time `json:"certificateEndsAt" tstype:"string | null,required"`
	// Problem is why this PC could not send its invoices, or null.
	Problem *InvoiceProblem `json:"problem" tstype:"InvoiceProblem | null,required"`
}

// InvoiceProblem is why ARCA did not do something.
type InvoiceProblem struct {
	// Code says it as in an error.
	Code ErrorCode `json:"code"`
	// Detail is what ARCA said, in Spanish. It can be empty.
	Detail string `json:"detail"`
}

type InvoiceStatus string

const (
	// InvoiceStatusPending means that ARCA did not answer yet.
	InvoiceStatusPending    InvoiceStatus = "pending"
	InvoiceStatusAuthorized InvoiceStatus = "authorized"
	InvoiceStatusRejected   InvoiceStatus = "rejected"
	InvoiceStatusDiscarded  InvoiceStatus = "discarded"
)

type InvoiceNeed string

const (
	InvoiceNeedNothing InvoiceNeed = ""
	// InvoiceNeedRetry means that it was rejected, and there is no other one.
	InvoiceNeedRetry InvoiceNeed = "retry"
	// InvoiceNeedCredit means that its sale was cancelled, but there is no credit note.
	InvoiceNeedCredit InvoiceNeed = "credit"
)

// InvoiceSummary is what it takes to tell an invoice, or a credit note, from the others.
type InvoiceSummary struct {
	ID     string `json:"id"`
	SaleID string `json:"saleId"`
	// Ticket is that of the sale. It is empty if the sale is not in this PC.
	Ticket string `json:"ticket"`
	IsTest bool   `json:"isTest"`
	// Letter is A, B or C.
	Letter   string `json:"letter"`
	IsCredit bool   `json:"isCredit"`
	// Number is as in "00005-00000012". It is empty until ARCA authorizes it.
	Number      string        `json:"number"`
	RequestedAt time.Time     `json:"requestedAt"`
	Receiver    string        `json:"receiver"`
	TotalCents  int64         `json:"totalCents"`
	Status      InvoiceStatus `json:"status"`
	Needs       InvoiceNeed   `json:"needs"`
	// Notes are what ARCA said about it, in Spanish.
	Notes []string `json:"notes"`
	// CanDiscard tells that it was not sent yet.
	CanDiscard bool `json:"canDiscard"`
	// DeviceName is the PC that has to send it, if it is another one. It is empty if it is this one, or if it has no name.
	DeviceName string `json:"deviceName"`
	IsHere     bool   `json:"isHere"`
}

// Invoice is all that one says.
type Invoice struct {
	InvoiceSummary `tstype:",extends"`
	// TypeCode is the number that ARCA gives to its type, as in "06".
	TypeCode string `json:"typeCode"`
	// Day is a date, as in "2026-12-25". It is empty until ARCA is asked about it.
	Day      string          `json:"day"`
	Issuer   InvoiceIssuer   `json:"issuer"`
	Customer InvoiceCustomer `json:"customer"`
	Items    []InvoiceItem   `json:"items"`
	// NetCents and ExemptCents, with the IVA, are what the total adds up to.
	NetCents    int64        `json:"netCents"`
	ExemptCents int64        `json:"exemptCents"`
	VAT         []InvoiceVAT `json:"vat"`
	// Credited is the invoice that a credit note undoes, as in "B 00005-00000012". It is empty in the others.
	Credited string `json:"credited"`
	// CAE is empty unless it is authorized, and CAEDue is until when it is valid.
	CAE    string `json:"cae"`
	CAEDue string `json:"caeDue"`
	// QR is null unless it is authorized.
	QR *QRCode `json:"qr" tstype:"QRCode | null,required"`
}

type InvoiceItem struct {
	Name     string `json:"name"`
	Quantity int64  `json:"quantity"`
	// PriceCents is that of each unit, with its IVA.
	PriceCents int64 `json:"priceCents"`
	// VATBasisPoints is -1 if it is exempt, and in an invoice C.
	VATBasisPoints int64 `json:"vatBasisPoints"`
}

// InvoiceVAT is the IVA of what was sold with one rate.
type InvoiceVAT struct {
	BasisPoints int64 `json:"basisPoints"`
	NetCents    int64 `json:"netCents"`
	Cents       int64 `json:"cents"`
}

// QRCode is a drawing for an SVG, in which each module measures 1.
type QRCode struct {
	Size int    `json:"size"`
	Path string `json:"path"`
}

type IssuerCondition string

const (
	// IssuerConditionUnknown is that of a shop that has not said it yet.
	IssuerConditionUnknown     IssuerCondition = ""
	IssuerConditionMonotributo IssuerCondition = "monotributo"
	// IssuerConditionRegistered is a responsable inscripto.
	IssuerConditionRegistered IssuerCondition = "registered"
)

// InvoiceIssuer is who invoices.
type InvoiceIssuer struct {
	Condition IssuerCondition `json:"condition"`
	// CUIT has 11 digits.
	CUIT        string `json:"cuit"`
	Name        string `json:"name"`
	Address     string `json:"address"`
	GrossIncome string `json:"grossIncome"`
	// StartedOn is a date, as in "2026-12-25".
	StartedOn string `json:"startedOn"`
}

// InvoiceCustomer is who an invoice is for.
type InvoiceCustomer struct {
	// DocType is that of ARCA: 80 is a CUIT, 96 a DNI, and 99 nobody in particular.
	DocType   int64 `json:"docType"`
	DocNumber int64 `json:"docNumber"`
	// Condition is that of ARCA: 1 is a responsable inscripto, 4 exempt, 5 a final consumer, and 6 a monotributista.
	Condition int64  `json:"condition"`
	Name      string `json:"name"`
	Address   string `json:"address"`
}

// InvoiceSettings are the same in every PC of the shop.
type InvoiceSettings struct {
	InvoiceIssuer `tstype:",extends"`
	// IdentifyFromCents is from which total on a final consumer has to say who they are.
	IdentifyFromCents int64 `json:"identifyFromCents"`
	// DefaultVATBasisPoints is that of what was sold without one in its price, or -1 if it is exempt.
	DefaultVATBasisPoints int64 `json:"defaultVatBasisPoints"`
}

// InvoiceAccessResponse is what lets this PC invoice. The key is never here.
type InvoiceAccessResponse struct {
	// IsTest tells which one this PC uses.
	IsTest     bool          `json:"isTest"`
	Test       InvoiceAccess `json:"test"`
	Production InvoiceAccess `json:"production"`
}

type InvoiceAccess struct {
	// CertificateEndsAt is null if there is no certificate.
	CertificateEndsAt *time.Time `json:"certificateEndsAt" tstype:"string | null,required"`
	// PointOfSale is 0 until somebody says it.
	PointOfSale int64 `json:"pointOfSale"`
}

// InvoiceEnvironmentInput chooses where this PC invoices.
type InvoiceEnvironmentInput struct {
	IsTest bool `json:"isTest"`
}

// InvoiceCertificateRequest is the file that ARCA asks for to make a certificate.
type InvoiceCertificateRequest struct {
	Content string `json:"content"`
}

// InvoiceCertificateInput is the file that ARCA gives.
type InvoiceCertificateInput struct {
	Content string `json:"content"`
}

type InvoicePointInput struct {
	PointOfSale int64 `json:"pointOfSale"`
}

// InvoiceCheckResponse is what ARCA answered to this PC.
type InvoiceCheckResponse struct {
	// Problem is null if this PC can invoice.
	Problem *InvoiceProblem `json:"problem" tstype:"InvoiceProblem | null,required"`
	// PointsOfSale are those that there are for a program. There can be none in the environment for tests.
	PointsOfSale []int64 `json:"pointsOfSale"`
}
