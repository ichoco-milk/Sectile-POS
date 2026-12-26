package contract

// FormulaAnalysis explains a formula while it is being written.
type FormulaAnalysis struct {
	// Tokens are the whole text, piece by piece, even if there is an error.
	Tokens []FormulaToken `json:"tokens"`
	// Expanded is the formula without variables. It is empty if there is an error.
	Expanded string `json:"expanded"`
	// Calculation is null for the formula of a variable, or if there is an error.
	Calculation *PriceCalculation `json:"calculation" tstype:"PriceCalculation | null,required"`
	// Error is null if the formula is right.
	Error *FormulaError `json:"error" tstype:"FormulaError | null,required"`
}

// PriceCalculation is how a price is reached. The cost, if it is used, plus every step
// is exactly the price.
type PriceCalculation struct {
	// CostCents is null for a fixed price, which does not use the cost.
	CostCents  *int64      `json:"costCents" tstype:"number | null,required"`
	Steps      []PriceStep `json:"steps"`
	PriceCents int64       `json:"priceCents"`
	// TaxCents is the part of the price that is for taxes. It is null if the formula has
	// none.
	TaxCents *int64 `json:"taxCents" tstype:"number | null,required"`
}

// PriceStep is what a percentage or an amount adds to the price.
type PriceStep struct {
	// Name is that of the variable that it comes from. It is empty without one.
	Name string `json:"name"`
	// Percent is as in "21%". It is empty for an amount.
	Percent string `json:"percent"`
	// BaseCents is the total before the step, which is what a percentage is of.
	BaseCents int64 `json:"baseCents"`
	// Cents is negative if it is subtracted.
	Cents int64 `json:"cents"`
}

type FormulaToken struct {
	Text string           `json:"text"`
	Kind FormulaTokenKind `json:"kind"`
	// Value is what a variable stands for. It is empty for the rest.
	Value string `json:"value"`
}

type FormulaTokenKind string

const (
	FormulaTokenKindSpace    FormulaTokenKind = "space"
	FormulaTokenKindOperator FormulaTokenKind = "operator"
	FormulaTokenKindAmount   FormulaTokenKind = "amount"
	FormulaTokenKindPercent  FormulaTokenKind = "percent"
	FormulaTokenKindVariable FormulaTokenKind = "variable"
	FormulaTokenKindUnknown  FormulaTokenKind = "unknown"
	FormulaTokenKindInvalid  FormulaTokenKind = "invalid"
)

type FormulaError struct {
	Code FormulaErrorCode `json:"code"`
	// Text is the part of the formula that is wrong. It is empty if it is not a part.
	Text string `json:"text"`
}

type FormulaErrorCode string

const (
	FormulaErrorCodeEmpty           FormulaErrorCode = "empty"
	FormulaErrorCodeUnexpected      FormulaErrorCode = "unexpected"
	FormulaErrorCodeInvalidNumber   FormulaErrorCode = "invalid_number"
	FormulaErrorCodeUnknownVariable FormulaErrorCode = "unknown_variable"
	FormulaErrorCodeMissingOperator FormulaErrorCode = "missing_operator"
	FormulaErrorCodeMissingTerm     FormulaErrorCode = "missing_term"
	FormulaErrorCodeTooLong         FormulaErrorCode = "too_long"
	FormulaErrorCodeCycle           FormulaErrorCode = "cycle"
	FormulaErrorCodeNeedsCost       FormulaErrorCode = "needs_cost"
	FormulaErrorCodeNegative        FormulaErrorCode = "negative"
	FormulaErrorCodeTooLarge        FormulaErrorCode = "too_large"
)
