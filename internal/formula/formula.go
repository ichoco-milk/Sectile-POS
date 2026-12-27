// Package formula reads and calculates the formulas of prices, such as
// "LAPICES + IVA + 100". It knows nothing about the database or the screen.
//
// A formula is a list of terms, whose order does not change the price:
//
//   - With any percentage, the price is the cost of the product with each percentage
//     applied over the one before, plus the amounts. With a cost of 1000, both
//     20% + 3000 and 3000 + 20% are 4200.
//   - With only amounts, they are the price, whatever the cost.
//
// A variable stands for its own terms, as if they were written in its place.
//
// Values are whole numbers: money is in cents, and percentages in basis points, so 21%
// is 2100.
package formula

import (
	"fmt"
	"math/big"
	"slices"
	"strconv"
	"strings"
)

const (
	// MaxCents is the limit of amounts and prices.
	MaxCents       = 99_999_999_999
	maxBasisPoints = 100_000
	// maxTerms bounds what a few variables that use each other can grow to.
	maxTerms = 100

	wholeInBasisPoints = 10_000
)

type termKind int

const (
	amountTerm termKind = iota
	percentTerm
	variableTerm
)

type term struct {
	kind     termKind
	negative bool
	// value is in cents or in basis points, and is never negative.
	value      int64
	variableID string
	// origin is the variable of the formula that an expanded term comes from, if any.
	origin string
	// taxID is the variable that makes the term a tax, if it is one.
	taxID string
}

// Formula is a valid formula. It refers to variables by their ID, not by their name.
type Formula struct{ terms []term }

// Term is a piece of a formula, for whoever writes it in another way.
type Term struct {
	IsNegative bool
	// VariableID is empty for a percentage or an amount.
	VariableID string
	// BasisPoints is only for a percentage, and Cents for an amount. None of them is negative.
	BasisPoints int64
	Cents       int64
	IsPercent   bool
}

// Terms returns the pieces of the formula, in the order in which they were written.
func (f Formula) Terms() []Term {
	terms := make([]Term, len(f.terms))
	for i, t := range f.terms {
		terms[i] = Term{IsNegative: t.negative, VariableID: t.variableID}
		switch t.kind {
		case percentTerm:
			terms[i].IsPercent, terms[i].BasisPoints = true, t.value
		case amountTerm:
			terms[i].Cents = t.value
		}
	}
	return terms
}

// FormatHundredths writes cents or basis points as in a formula, such as "1500,5" for 150050. Whoever uses it for a
// percentage adds the %.
func FormatHundredths(value int64) string { return formatHundredths(value) }

// Uses reports whether the formula mentions the variable itself, not through another.
func (f Formula) Uses(variableID string) bool {
	return slices.ContainsFunc(f.terms, func(t term) bool { return t.kind == variableTerm && t.variableID == variableID })
}

// VariableIDs returns the variables that the formula mentions itself.
func (f Formula) VariableIDs() []string {
	var ids []string
	for _, t := range f.terms {
		if t.kind == variableTerm {
			ids = append(ids, t.variableID)
		}
	}
	return ids
}

// Replace writes the terms of a variable in the place of each mention of it. The result
// of the formula stays the same.
func (f Formula) Replace(variableID string, value Formula) Formula {
	var terms []term
	for _, t := range f.terms {
		if t.kind == variableTerm && t.variableID == variableID {
			terms = append(terms, value.signed(t.negative).terms...)
		} else {
			terms = append(terms, t)
		}
	}
	return Formula{terms}
}

// signed returns the formula or, to subtract it, the one with every sign changed.
func (f Formula) signed(negative bool) Formula {
	terms := slices.Clone(f.terms)
	for i := range terms {
		terms[i].negative = terms[i].negative != negative
	}
	return Formula{terms}
}

// AsTax returns the formula of a variable that is a tax.
func (f Formula) AsTax(variableID string) Formula {
	terms := slices.Clone(f.terms)
	for i := range terms {
		terms[i].taxID = variableID
	}
	return Formula{terms}
}

// Expand replaces every variable, however deep, until none is left. The terms remember
// which variable of this formula they come from. find returns the
// formula of a variable.
func (f Formula) Expand(find func(variableID string) (Formula, bool)) (Formula, error) {
	return f.expand(find, nil)
}

func (f Formula) expand(find func(string) (Formula, bool), path []string) (Formula, error) {
	var terms []term
	for _, t := range f.terms {
		if t.kind != variableTerm {
			terms = append(terms, t)
		} else {
			if slices.Contains(path, t.variableID) {
				return Formula{}, &Error{Code: ErrorCycle}
			}
			value, ok := find(t.variableID)
			if !ok {
				return Formula{}, &Error{Code: ErrorUnknownVariable}
			}
			// Clip, so that two variables of the same formula never share the array.
			expanded, err := value.expand(find, append(slices.Clip(path), t.variableID))
			if err != nil {
				return Formula{}, err
			}
			for _, inner := range expanded.signed(t.negative).terms {
				inner.origin = t.variableID
				if inner.taxID == "" {
					inner.taxID = t.taxID
				}
				terms = append(terms, inner)
			}
		}
		if len(terms) > maxTerms {
			return Formula{}, &Error{Code: ErrorTooLong}
		}
	}
	return Formula{terms}, nil
}

// Calculation is how a price is reached. The cost, if it is used, plus every step is
// exactly the price.
type Calculation struct {
	// CostCents is nil if the formula does not use the cost.
	CostCents *int64
	// Steps are the percentages, with the taxes last, and then the amounts.
	Steps      []Step
	PriceCents int64
	// TaxCents is the part of the price that is for taxes. It is nil if the formula has
	// none.
	TaxCents *int64
}

// Step is what a term adds to the price.
type Step struct {
	// VariableID is the variable that it comes from. It is empty for what is written in
	// the formula itself.
	VariableID string
	// Percent is as in "21%". It is empty for an amount.
	Percent string
	// BaseCents is the total before the step, which is what a percentage is of.
	BaseCents int64
	// Cents is negative if it is subtracted.
	Cents int64
}

// UsesCost tells whether an expanded formula applies to the cost of the product.
func (f Formula) UsesCost() bool {
	return slices.ContainsFunc(f.terms, func(t term) bool { return t.kind == percentTerm })
}

// Calculate calculates the price of an expanded formula. The cost is nil when it is
// unknown. The exact total is never rounded, only what is shown of it, so the steps do
// not accumulate errors.
func (f Formula) Calculate(costCents *int64) (Calculation, error) {
	var calculation Calculation
	exact := new(big.Rat)
	if f.UsesCost() {
		if costCents == nil {
			return Calculation{}, &Error{Code: ErrorNeedsCost}
		}
		calculation.CostCents = costCents
		calculation.PriceCents = *costCents
		exact.SetInt64(*costCents)
	}
	for _, isTurn := range []func(term) bool{
		func(t term) bool { return t.kind == percentTerm && t.taxID == "" },
		func(t term) bool { return t.kind == percentTerm && t.taxID != "" },
		func(t term) bool { return t.kind == amountTerm },
	} {
		for _, t := range f.terms {
			if !isTurn(t) {
				continue
			}
			step := Step{VariableID: t.origin, BaseCents: calculation.PriceCents}
			value := t.value
			if t.negative {
				value = -value
			}
			if t.kind == percentTerm {
				step.Percent = formatHundredths(t.value) + "%"
				exact.Mul(exact, big.NewRat(wholeInBasisPoints+value, wholeInBasisPoints))
			} else {
				exact.Add(exact, new(big.Rat).SetInt64(value))
			}
			total := roundHalfUp(exact)
			if total.CmpAbs(big.NewInt(MaxCents)) > 0 {
				return Calculation{}, &Error{Code: ErrorTooLarge}
			}
			step.Cents = total.Int64() - calculation.PriceCents
			calculation.PriceCents = total.Int64()
			calculation.Steps = append(calculation.Steps, step)
		}
	}
	if exact.Sign() < 0 {
		return Calculation{}, &Error{Code: ErrorNegative}
	}
	calculation.TaxCents = f.taxIn(exact)
	return calculation, nil
}

// Tax is one that a price has in it. It is either a percentage or an amount, and the other
// one is 0.
type Tax struct {
	VariableID  string
	BasisPoints int64
	Cents       int64
}

// Taxes returns those of an expanded formula. Subtracting a tax is only a discount.
func (f Formula) Taxes() []Tax {
	var taxes []Tax
	for _, t := range f.terms {
		switch {
		case t.taxID == "" || t.negative:
		case t.kind == percentTerm:
			taxes = append(taxes, Tax{VariableID: t.taxID, BasisPoints: t.value})
		default:
			taxes = append(taxes, Tax{VariableID: t.taxID, Cents: t.value})
		}
	}
	return taxes
}

// taxIn returns the part of a price that is for taxes. They are charged on the whole
// price, also on what is added at the end: with 21%, it is 21 of every 121.
func (f Formula) taxIn(price *big.Rat) *int64 {
	taxes := f.Taxes()
	if len(taxes) == 0 {
		return nil
	}
	factor, amounts := big.NewRat(1, 1), new(big.Rat)
	for _, tax := range taxes {
		factor.Mul(factor, big.NewRat(wholeInBasisPoints+tax.BasisPoints, wholeInBasisPoints))
		amounts.Add(amounts, new(big.Rat).SetInt64(tax.Cents))
	}
	rest := new(big.Rat).Sub(price, amounts)
	untaxed := rest.Quo(rest, factor)
	cents := roundHalfUp(new(big.Rat).Sub(price, untaxed)).Int64()
	return &cents
}

func roundHalfUp(value *big.Rat) *big.Int {
	doubled := new(big.Int).Lsh(value.Num(), 1)
	doubled.Add(doubled, value.Denom())
	// Div rounds down, also below zero.
	return doubled.Div(doubled, new(big.Int).Lsh(value.Denom(), 1))
}

// Text writes the formula for the user. nameOf returns the name of a variable.
func (f Formula) Text(nameOf func(variableID string) string) string {
	var text strings.Builder
	for i, t := range f.terms {
		switch {
		case i > 0 && t.negative:
			text.WriteString(" - ")
		case i > 0:
			text.WriteString(" + ")
		case t.negative:
			text.WriteString("-")
		}
		switch t.kind {
		case amountTerm:
			text.WriteString(formatHundredths(t.value))
		case percentTerm:
			text.WriteString(formatHundredths(t.value) + "%")
		case variableTerm:
			text.WriteString(nameOf(t.variableID))
		}
	}
	return text.String()
}

// formatHundredths uses a comma, as Spanish does. Parse accepts it in any language.
func formatHundredths(value int64) string {
	whole, decimals := strconv.FormatInt(value/100, 10), value%100
	switch {
	case decimals == 0:
		return whole
	case decimals%10 == 0:
		return fmt.Sprintf("%s,%d", whole, decimals/10)
	default:
		return fmt.Sprintf("%s,%02d", whole, decimals)
	}
}

// Encode writes the formula for the database, as in "+{ID of LAPICES} +2100bp
// -150000c". Migrations write this format too.
func (f Formula) Encode() string {
	words := make([]string, len(f.terms))
	for i, t := range f.terms {
		sign := "+"
		if t.negative {
			sign = "-"
		}
		switch t.kind {
		case amountTerm:
			words[i] = fmt.Sprintf("%s%dc", sign, t.value)
		case percentTerm:
			words[i] = fmt.Sprintf("%s%dbp", sign, t.value)
		case variableTerm:
			words[i] = fmt.Sprintf("%s{%s}", sign, t.variableID)
		}
	}
	return strings.Join(words, " ")
}

// Decode reads what Encode wrote.
func Decode(encoded string) (Formula, error) {
	words := strings.Fields(encoded)
	if len(words) == 0 {
		return Formula{}, fmt.Errorf("decode formula: it is empty")
	}
	terms := make([]term, len(words))
	for i, word := range words {
		t, ok := decodeTerm(word)
		if !ok {
			return Formula{}, fmt.Errorf("decode formula %q: unexpected %q", encoded, word)
		}
		terms[i] = t
	}
	return Formula{terms}, nil
}

func decodeTerm(word string) (term, bool) {
	t := term{negative: word[0] == '-'}
	if word[0] != '-' && word[0] != '+' {
		return t, false
	}
	body := word[1:]
	if id, ok := strings.CutPrefix(body, "{"); ok {
		t.kind = variableTerm
		t.variableID, ok = strings.CutSuffix(id, "}")
		return t, ok && t.variableID != ""
	}
	digits, isPercent := strings.CutSuffix(body, "bp")
	if isPercent {
		t.kind = percentTerm
	} else if digits, isPercent = strings.CutSuffix(body, "c"); !isPercent {
		return t, false
	}
	value, err := strconv.ParseUint(digits, 10, 63)
	t.value = int64(value)
	return t, err == nil
}
