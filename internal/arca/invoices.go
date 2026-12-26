package arca

import (
	"cmp"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

const namespace = "http://ar.gov.afip.dif.FEV1/"

// Type is what ARCA calls each kind of voucher.
type Type int64

const (
	InvoiceA Type = 1
	CreditA  Type = 3
	InvoiceB Type = 6
	CreditB  Type = 8
	InvoiceC Type = 11
	CreditC  Type = 13
)

// Credit returns the type of the credit note that undoes an invoice.
func (t Type) Credit() Type { return t + 2 }

// IsCredit tells whether it is a credit note.
func (t Type) IsCredit() bool { return t == CreditA || t == CreditB || t == CreditC }

// Letter is that of the voucher, as in "Factura B".
func (t Type) Letter() string {
	switch t {
	case InvoiceA, CreditA:
		return "A"
	case InvoiceB, CreditB:
		return "B"
	default:
		return "C"
	}
}

// DocType is how a customer is identified.
type DocType int64

const (
	DocCUIT DocType = 80
	DocDNI  DocType = 96
	// DocNone is that of a final consumer who did not say who they are.
	DocNone DocType = 99
)

// Condition is what the customer is for the IVA.
type Condition int64

const (
	ConditionRegistered       Condition = 1
	ConditionExempt           Condition = 4
	ConditionFinalConsumer    Condition = 5
	ConditionMonotributo      Condition = 6
	ConditionNotCategorized   Condition = 7
	ConditionSocialTaxpayer   Condition = 13
	ConditionNotReached       Condition = 15
	ConditionPromotedTaxpayer Condition = 16
)

// Rates are those of the IVA that ARCA knows, in basis points.
var Rates = map[int64]int64{0: 3, 250: 9, 500: 8, 1_050: 4, 2_100: 5, 2_700: 6}

// VAT is the IVA of what is sold with one rate.
type VAT struct {
	// BasisPoints is one of Rates.
	BasisPoints int64 `json:"basisPoints"`
	NetCents    int64 `json:"netCents"`
	Cents       int64 `json:"cents"`
}

// Voucher is an invoice, or a credit note, of products.
type Voucher struct {
	PointOfSale int64
	Type        Type
	Number      int64
	// Day is a date, as in "2026-12-25".
	Day         string
	DocType     DocType
	DocNumber   int64
	Condition   Condition
	TotalCents  int64
	NetCents    int64
	ExemptCents int64
	// VAT is empty in those of type C.
	VAT []VAT
	// Credited is the invoice that a credit note undoes, or nil.
	Credited *Credited
}

// Credited names the invoice that a credit note undoes.
type Credited struct {
	PointOfSale int64
	Type        Type
	Number      int64
	CUIT        string
	Day         string
}

// Authorization is what makes a voucher valid.
type Authorization struct {
	CAE string
	// DueDay is a date, as in "2026-12-25".
	DueDay string
	// Notes are what ARCA did not like of a voucher that it authorized anyway.
	Notes []Note
}

// Note is something that ARCA says about a voucher.
type Note struct {
	Code    int64  `json:"code"`
	Message string `json:"message"`
}

func (n Note) String() string { return fmt.Sprintf("%d: %s", n.Code, n.Message) }

// Rejection is the error of a voucher that ARCA did not authorize, so that its number is still free.
type Rejection struct{ Notes []Note }

func (r *Rejection) Error() string {
	texts := make([]string, len(r.Notes))
	for i, note := range r.Notes {
		texts[i] = note.String()
	}
	return "ARCA rejected the voucher: " + strings.Join(texts, "; ")
}

// codeNumberTaken is that of a voucher whose number is not the next one, or whose date is before that of the last one.
const codeNumberTaken = 10016

// IsNumberTaken tells whether another number may do.
func (r *Rejection) IsNumberTaken() bool {
	return slices.ContainsFunc(r.Notes, func(note Note) bool { return note.Code == codeNumberTaken })
}

// ErrNotFound means that ARCA has no voucher with a number.
var ErrNotFound = errors.New("the voucher does not exist in ARCA")

// Access is what each request about invoices starts with.
type Access struct {
	Ticket Ticket
	CUIT   string
}

type auth struct {
	Token string `xml:"Token"`
	Sign  string `xml:"Sign"`
	CUIT  string `xml:"Cuit"`
}

func (a Access) encode() auth { return auth{a.Ticket.Token, a.Ticket.Sign, a.CUIT} }

type codedMessage struct {
	Code    int64  `xml:"Code"`
	Message string `xml:"Msg"`
}

func newNotes(list []codedMessage) []Note {
	var notes []Note
	for _, item := range list {
		notes = append(notes, Note{item.Code, strings.TrimSpace(item.Message)})
	}
	return notes
}

// newError returns the one that a list of errors is about, or nil if it is empty.
func newError(list []codedMessage) error {
	if len(list) == 0 {
		return nil
	}
	notes := newNotes(list)
	reason := reasonOfCode(notes[0].Code)
	if reason == ReasonTicket && strings.Contains(notes[0].Message, "relaciones") {
		// The same code says that the ticket is right, but not for that CUIT.
		reason = ReasonNotLinked
	}
	return &Error{Reason: reason, Code: strconv.FormatInt(notes[0].Code, 10), Message: notes[0].Message}
}

func reasonOfCode(code int64) Reason {
	switch code {
	case 500, 501, 502:
		return ReasonUnavailable
	case 600:
		return ReasonTicket
	case 601:
		return ReasonNotLinked
	default:
		return ReasonRefused
	}
}

type dummyRequest struct {
	XMLName xml.Name `xml:"http://ar.gov.afip.dif.FEV1/ FEDummy"`
}

type dummyResponse struct {
	App  string `xml:"FEDummyResult>AppServer"`
	DB   string `xml:"FEDummyResult>DbServer"`
	Auth string `xml:"FEDummyResult>AuthServer"`
}

// CheckStatus returns an error if the service does not work now. It needs no ticket.
func (c *Client) CheckStatus(ctx context.Context) error {
	var answer dummyResponse
	if err := c.call(ctx, c.invoicesURL, namespace+"FEDummy", dummyRequest{}, &answer); err != nil {
		return fmt.Errorf("ask ARCA whether it works: %w", err)
	}
	if answer.App != "OK" || answer.DB != "OK" || answer.Auth != "OK" {
		return &Error{Reason: ReasonUnavailable, Code: fmt.Sprintf("app %s, db %s, auth %s", answer.App, answer.DB, answer.Auth)}
	}
	return nil
}

type lastRequest struct {
	XMLName     xml.Name `xml:"http://ar.gov.afip.dif.FEV1/ FECompUltimoAutorizado"`
	Auth        auth     `xml:"Auth"`
	PointOfSale int64    `xml:"PtoVta"`
	Type        Type     `xml:"CbteTipo"`
}

type lastResponse struct {
	Number *int64         `xml:"FECompUltimoAutorizadoResult>CbteNro"`
	Errors []codedMessage `xml:"FECompUltimoAutorizadoResult>Errors>Err"`
}

// LastNumber returns that of the last voucher of a type and a point of sale, or 0 if there is none.
func (c *Client) LastNumber(ctx context.Context, access Access, pointOfSale int64, kind Type) (int64, error) {
	var answer lastResponse
	request := lastRequest{Auth: access.encode(), PointOfSale: pointOfSale, Type: kind}
	err := c.call(ctx, c.invoicesURL, namespace+"FECompUltimoAutorizado", request, &answer)
	if err == nil {
		err = newError(answer.Errors)
	}
	if err == nil && answer.Number == nil {
		err = &Error{Reason: ReasonUnavailable, Code: "answer"}
	}
	if err != nil {
		return 0, fmt.Errorf("ask for the last number: %w", err)
	}
	return *answer.Number, nil
}

type authorizeRequest struct {
	XMLName     xml.Name `xml:"http://ar.gov.afip.dif.FEV1/ FECAESolicitar"`
	Auth        auth     `xml:"Auth"`
	Count       int      `xml:"FeCAEReq>FeCabReq>CantReg"`
	PointOfSale int64    `xml:"FeCAEReq>FeCabReq>PtoVta"`
	Type        Type     `xml:"FeCAEReq>FeCabReq>CbteTipo"`
	Detail      detail   `xml:"FeCAEReq>FeDetReq>FECAEDetRequest"`
}

// detail has its fields in the order in which ARCA wants them.
type detail struct {
	Concept      int64         `xml:"Concepto"`
	DocType      DocType       `xml:"DocTipo"`
	DocNumber    int64         `xml:"DocNro"`
	From         int64         `xml:"CbteDesde"`
	To           int64         `xml:"CbteHasta"`
	Day          string        `xml:"CbteFch"`
	Total        amount        `xml:"ImpTotal"`
	Untaxed      amount        `xml:"ImpTotConc"`
	Net          amount        `xml:"ImpNeto"`
	Exempt       amount        `xml:"ImpOpEx"`
	Tributes     amount        `xml:"ImpTrib"`
	VATAmount    amount        `xml:"ImpIVA"`
	Currency     string        `xml:"MonId"`
	CurrencyRate int64         `xml:"MonCotiz"`
	Condition    Condition     `xml:"CondicionIVAReceptorId"`
	Credited     *creditedList `xml:"CbtesAsoc"`
	VAT          *vatList      `xml:"Iva"`
}

type creditedList struct {
	List []credited `xml:"CbteAsoc"`
}

type credited struct {
	Type        Type   `xml:"Tipo"`
	PointOfSale int64  `xml:"PtoVta"`
	Number      int64  `xml:"Nro"`
	CUIT        string `xml:"Cuit"`
	Day         string `xml:"CbteFch"`
}

type vatList struct {
	List []vatRate `xml:"AlicIva"`
}

type vatRate struct {
	ID     int64  `xml:"Id"`
	Net    amount `xml:"BaseImp"`
	Amount amount `xml:"Importe"`
}

// amount is in cents. ARCA writes and reads it in pesos, as in "1234.50".
type amount int64

func (a amount) MarshalText() ([]byte, error) { return fmt.Appendf(nil, "%d.%02d", a/100, a%100), nil }

func (a *amount) UnmarshalText(text []byte) error {
	whole, decimals, _ := strings.Cut(strings.TrimSpace(string(text)), ".")
	// The rest can only be zeros.
	decimals = strings.TrimRight(decimals, "0")
	cents, err := strconv.ParseUint(whole+(decimals + "00")[:2], 10, 63)
	if err != nil || whole == "" || len(decimals) > 2 {
		return fmt.Errorf("read the amount %q: %w", text, cmp.Or(err, strconv.ErrSyntax))
	}
	*a = amount(cents)
	return nil
}

// compactDay is how ARCA writes a date.
const compactDay = "20060102"

func toCompactDay(day string) (string, error) {
	date, err := time.Parse(time.DateOnly, day)
	return date.Format(compactDay), err
}

func fromCompactDay(day string) (string, error) {
	date, err := time.Parse(compactDay, strings.TrimSpace(day))
	return date.Format(time.DateOnly), err
}

func newDetail(voucher Voucher) (detail, error) {
	day, err := toCompactDay(voucher.Day)
	if err != nil {
		return detail{}, fmt.Errorf("read the date of the voucher: %w", err)
	}
	result := detail{
		Concept:      1, // Products.
		DocType:      voucher.DocType,
		DocNumber:    voucher.DocNumber,
		From:         voucher.Number,
		To:           voucher.Number,
		Day:          day,
		Total:        amount(voucher.TotalCents),
		Net:          amount(voucher.NetCents),
		Exempt:       amount(voucher.ExemptCents),
		Currency:     "PES",
		CurrencyRate: 1,
		Condition:    voucher.Condition,
	}
	if len(voucher.VAT) > 0 {
		result.VAT = new(vatList)
	}
	for _, vat := range voucher.VAT {
		id, isKnown := Rates[vat.BasisPoints]
		if !isKnown {
			return detail{}, fmt.Errorf("ARCA has no rate of %d basis points", vat.BasisPoints)
		}
		result.VATAmount += amount(vat.Cents)
		result.VAT.List = append(result.VAT.List, vatRate{id, amount(vat.NetCents), amount(vat.Cents)})
	}
	if invoice := voucher.Credited; invoice != nil {
		day, err := toCompactDay(invoice.Day)
		if err != nil {
			return detail{}, fmt.Errorf("read the date of the invoice: %w", err)
		}
		result.Credited = &creditedList{[]credited{{invoice.Type, invoice.PointOfSale, invoice.Number, invoice.CUIT, day}}}
	}
	return result, nil
}

type authorizeResponse struct {
	Result struct {
		Detail struct {
			Result string         `xml:"Resultado"`
			CAE    string         `xml:"CAE"`
			DueDay string         `xml:"CAEFchVto"`
			Notes  []codedMessage `xml:"Observaciones>Obs"`
		} `xml:"FeDetResp>FECAEDetResponse"`
		Errors []codedMessage `xml:"Errors>Err"`
	} `xml:"FECAESolicitarResult"`
}

// Authorize asks for the CAE of a voucher. If the error is a Rejection, or an Error that is not one of the connection, ARCA
// did not authorize it. With any other one it may have, and Find tells.
func (c *Client) Authorize(ctx context.Context, access Access, voucher Voucher) (Authorization, error) {
	detail, err := newDetail(voucher)
	if err != nil {
		return Authorization{}, err
	}
	request := authorizeRequest{
		Auth: access.encode(), Count: 1, PointOfSale: voucher.PointOfSale, Type: voucher.Type, Detail: detail,
	}
	var answer authorizeResponse
	if err := c.call(ctx, c.invoicesURL, namespace+"FECAESolicitar", request, &answer); err != nil {
		return Authorization{}, fmt.Errorf("ask for the CAE: %w", err)
	}
	result := answer.Result
	if result.Detail.Result == "A" && result.Detail.CAE != "" {
		return newAuthorization(result.Detail.CAE, result.Detail.DueDay, result.Detail.Notes)
	}
	for _, problem := range result.Errors {
		if reasonOfCode(problem.Code) != ReasonRefused {
			return Authorization{}, fmt.Errorf("ask for the CAE: %w", newError([]codedMessage{problem}))
		}
	}
	notes := append(newNotes(result.Errors), newNotes(result.Detail.Notes)...)
	if result.Detail.Result != "R" && len(notes) == 0 {
		return Authorization{}, fmt.Errorf("ask for the CAE: %w", &Error{Reason: ReasonUnavailable, Code: "answer"})
	}
	return Authorization{}, &Rejection{notes}
}

func newAuthorization(cae, dueDay string, notes []codedMessage) (Authorization, error) {
	day, err := fromCompactDay(dueDay)
	if err != nil {
		return Authorization{}, fmt.Errorf("read until when the CAE is valid: %w", &Error{Reason: ReasonUnavailable, Code: "answer", cause: err})
	}
	return Authorization{CAE: strings.TrimSpace(cae), DueDay: day, Notes: newNotes(notes)}, nil
}

type findRequest struct {
	XMLName     xml.Name `xml:"http://ar.gov.afip.dif.FEV1/ FECompConsultar"`
	Auth        auth     `xml:"Auth"`
	Type        Type     `xml:"FeCompConsReq>CbteTipo"`
	Number      int64    `xml:"FeCompConsReq>CbteNro"`
	PointOfSale int64    `xml:"FeCompConsReq>PtoVta"`
}

type findResponse struct {
	Voucher struct {
		DocType   DocType        `xml:"DocTipo"`
		DocNumber int64          `xml:"DocNro"`
		Day       string         `xml:"CbteFch"`
		Total     amount         `xml:"ImpTotal"`
		CAE       string         `xml:"CodAutorizacion"`
		DueDay    string         `xml:"FchVto"`
		Notes     []codedMessage `xml:"Observaciones>Obs"`
	} `xml:"FECompConsultarResult>ResultGet"`
	Errors []codedMessage `xml:"FECompConsultarResult>Errors>Err"`
}

// Found is what tells whether a voucher that ARCA has is the one that somebody asked for.
type Found struct {
	DocType    DocType
	DocNumber  int64
	Day        string
	TotalCents int64
	Authorization
}

// codeNotFound is that of what ARCA does not have.
const codeNotFound = 602

// Find returns ErrNotFound if ARCA has no voucher with that number.
func (c *Client) Find(ctx context.Context, access Access, pointOfSale int64, kind Type, number int64) (Found, error) {
	request := findRequest{Auth: access.encode(), Type: kind, Number: number, PointOfSale: pointOfSale}
	var answer findResponse
	if err := c.call(ctx, c.invoicesURL, namespace+"FECompConsultar", request, &answer); err != nil {
		return Found{}, fmt.Errorf("ask for a voucher: %w", err)
	}
	if slices.ContainsFunc(answer.Errors, func(problem codedMessage) bool { return problem.Code == codeNotFound }) {
		return Found{}, ErrNotFound
	}
	if err := newError(answer.Errors); err != nil {
		return Found{}, fmt.Errorf("ask for a voucher: %w", err)
	}
	voucher := answer.Voucher
	day, err := fromCompactDay(voucher.Day)
	if err != nil || voucher.CAE == "" {
		return Found{}, fmt.Errorf("ask for a voucher: %w", &Error{Reason: ReasonUnavailable, Code: "answer", cause: err})
	}
	authorization, err := newAuthorization(voucher.CAE, voucher.DueDay, voucher.Notes)
	if err != nil {
		return Found{}, err
	}
	return Found{voucher.DocType, voucher.DocNumber, day, int64(voucher.Total), authorization}, nil
}

type pointsRequest struct {
	XMLName xml.Name `xml:"http://ar.gov.afip.dif.FEV1/ FEParamGetPtosVenta"`
	Auth    auth     `xml:"Auth"`
}

type pointsResponse struct {
	Points []struct {
		Number    int64  `xml:"Nro"`
		IsBlocked string `xml:"Bloqueado"`
		ClosedOn  string `xml:"FchBaja"`
	} `xml:"FEParamGetPtosVentaResult>ResultGet>PtoVenta"`
	Errors []codedMessage `xml:"FEParamGetPtosVentaResult>Errors>Err"`
}

// PointsOfSale returns those that can invoice from a program. The environment for tests may have none and invoice anyway.
func (c *Client) PointsOfSale(ctx context.Context, access Access) ([]int64, error) {
	var answer pointsResponse
	if err := c.call(ctx, c.invoicesURL, namespace+"FEParamGetPtosVenta", pointsRequest{Auth: access.encode()}, &answer); err != nil {
		return nil, fmt.Errorf("ask for the points of sale: %w", err)
	}
	if slices.ContainsFunc(answer.Errors, func(problem codedMessage) bool { return problem.Code == codeNotFound }) {
		return nil, nil
	}
	if err := newError(answer.Errors); err != nil {
		return nil, fmt.Errorf("ask for the points of sale: %w", err)
	}
	var list []int64
	for _, point := range answer.Points {
		isClosed := point.ClosedOn != "" && point.ClosedOn != "NULL"
		if point.IsBlocked != "S" && !isClosed {
			list = append(list, point.Number)
		}
	}
	slices.Sort(list)
	return list, nil
}
