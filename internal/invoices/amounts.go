package invoices

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"pos/internal/arca"
	"pos/internal/sales"
	"pos/internal/variables"
)

// Item is something that the invoice charges, at the price that the customer saw.
type Item struct {
	Name     string `json:"name"`
	Quantity int64  `json:"quantity"`
	// PriceCents is that of each unit, with its IVA.
	PriceCents int64 `json:"priceCents"`
	// VATBasisPoints is its IVA, or NoVAT.
	VATBasisPoints int64 `json:"vatBasisPoints"`
}

// Amounts are what the invoice adds up to. The total is what the customer paid, which can be a bit less than what the items
// add up to, because cash is rounded.
type Amounts struct {
	TotalCents  int64 `json:"totalCents"`
	NetCents    int64 `json:"netCents"`
	ExemptCents int64 `json:"exemptCents"`
	// VAT is empty in an invoice C, which does not tell it.
	VAT []VAT `json:"vat"`
}

// VAT is the IVA of what was sold with one rate.
type VAT struct {
	BasisPoints int64 `json:"basisPoints"`
	NetCents    int64 `json:"netCents"`
	Cents       int64 `json:"cents"`
}

// newItems returns those of a sale. In an invoice C none has an IVA.
func newItems(sold []sales.Sold, settings Settings) ([]Item, error) {
	items := make([]Item, len(sold))
	for i, one := range sold {
		vat := int64(NoVAT)
		if settings.Condition == IssuerRegistered {
			var err error
			if vat, err = vatOf(one.Taxes, settings.DefaultVAT); err != nil {
				return nil, fmt.Errorf("find the IVA of %q: %w", one.Name, err)
			}
		}
		items[i] = Item{Name: one.Name, Quantity: one.Quantity, PriceCents: one.PriceCents, VATBasisPoints: vat}
	}
	return items, nil
}

// vatOf finds the IVA among the taxes in a price, which are what the user called them.
func vatOf(taxes []variables.Tax, missing int64) (int64, error) {
	vat, isFound := missing, false
	for _, tax := range taxes {
		isExempt := startsWithWord(tax.Name, "EXENTO")
		if !isExempt && !startsWithWord(tax.Name, "IVA") {
			continue
		}
		rate := tax.BasisPoints
		if isExempt {
			rate = NoVAT
		} else if _, isKnown := arca.Rates[rate]; !isKnown || tax.Cents != 0 {
			return 0, fmt.Errorf("%w: %s is of %d basis points and %d cents", ErrUnknownVAT, tax.Name, tax.BasisPoints, tax.Cents)
		}
		if isFound && rate != vat {
			return 0, fmt.Errorf("%w: it has more than one", ErrUnknownVAT)
		}
		vat, isFound = rate, true
	}
	return vat, nil
}

func startsWithWord(text, word string) bool {
	rest, hasPrefix := strings.CutPrefix(strings.ToUpper(text), word)
	next, _ := utf8.DecodeRuneInString(rest)
	return hasPrefix && !unicode.IsLetter(next)
}

// newAmounts splits what was paid between the rates of the items.
func newAmounts(items []Item, paidCents int64, condition IssuerCondition) Amounts {
	amounts := Amounts{TotalCents: paidCents, VAT: []VAT{}}
	if condition == IssuerMonotributo {
		amounts.NetCents = paidCents
		return amounts
	}
	for _, part := range splitByRate(items, paidCents) {
		if part.rate == NoVAT {
			amounts.ExemptCents = part.cents
			continue
		}
		// The price has the IVA in it.
		net := divideRounding(part.cents*10_000, 10_000+part.rate)
		amounts.NetCents += net
		amounts.VAT = append(amounts.VAT, VAT{BasisPoints: part.rate, NetCents: net, Cents: part.cents - net})
	}
	return amounts
}

type ratePart struct{ rate, cents, left int64 }

// splitByRate returns how much of what was paid is of each rate. What the rounding of the cash took is spread among all.
func splitByRate(items []Item, paidCents int64) []ratePart {
	var parts []ratePart
	var all int64
	for _, item := range items {
		cents := item.Quantity * item.PriceCents
		if cents == 0 {
			continue
		}
		all += cents
		i := slices.IndexFunc(parts, func(part ratePart) bool { return part.rate == item.VATBasisPoints })
		if i < 0 {
			i, parts = len(parts), append(parts, ratePart{rate: item.VATBasisPoints})
		}
		parts[i].cents += cents
	}
	missing := paidCents
	for i := range parts {
		// Without floats, and without going over what an int64 can hold.
		exact := parts[i].cents
		taken := divideCeiling((all-paidCents)*exact, all)
		parts[i].cents = exact - taken
		parts[i].left = taken*all - (all-paidCents)*exact
		missing -= parts[i].cents
	}
	// Those that lost the most get the cents that are left.
	slices.SortFunc(parts, func(a, b ratePart) int { return cmp.Or(cmp.Compare(b.left, a.left), cmp.Compare(a.rate, b.rate)) })
	for i := range parts {
		if missing == 0 {
			break
		}
		parts[i].cents++
		missing--
	}
	slices.SortFunc(parts, func(a, b ratePart) int { return cmp.Compare(a.rate, b.rate) })
	return slices.DeleteFunc(parts, func(part ratePart) bool { return part.cents == 0 })
}

func divideRounding(value, divisor int64) int64 { return (value + divisor/2) / divisor }

func divideCeiling(value, divisor int64) int64 { return (value + divisor - 1) / divisor }
