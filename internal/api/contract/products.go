package contract

type ProductsResponse struct {
	Products []Product `json:"products"`
	// Page is the page returned: the last one if the request went past it.
	Page      int64 `json:"page"`
	PageCount int64 `json:"pageCount"`
}

type Product struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Barcode is empty if the product has none.
	Barcode      string `json:"barcode"`
	ProductPrice `tstype:",extends"`
	// Quantity is how many units there are.
	Quantity int64 `json:"quantity"`
	// UsesCost tells whether the price depends on the cost, or is a fixed one.
	UsesCost bool `json:"usesCost"`
	// PriceCents is what the formula gives, in cents. It is null if the product has no
	// formula, or if a change to a variable left it without a result.
	PriceCents *int64 `json:"priceCents" tstype:"number | null,required"`
	// ProfitCents is what is left of the price after its taxes and the cost, in cents. It
	// is negative for a loss, and null if the price or the cost are unknown.
	ProfitCents *int64 `json:"profitCents" tstype:"number | null,required"`
	// ImageURL is null for a product without an image, or whose image is still to come from another PC.
	// Another image has another address.
	ImageURL *string `json:"imageUrl" tstype:"string | null,required"`
}

// ProductPrice is what the price of a product comes from.
type ProductPrice struct {
	// CostCents is in cents. It is null when it is unknown.
	CostCents *int64 `json:"costCents" tstype:"number | null,required"`
	// Formula is as the user writes it, such as "LAPICES + 21%". It is empty in the
	// products from before there were prices.
	Formula string `json:"formula"`
}

// ProductToChange is a product for a form.
type ProductToChange struct {
	Product `tstype:",extends"`
	// Revision is what ProductInput asks for. If it is another one, the product changed.
	Revision string `json:"revision"`
	// CanSeparate tells whether it was joined with another one, and there are ways to separate them.
	CanSeparate bool `json:"canSeparate"`
}

// SeparationsResponse has the ways to separate a product that was joined with others, because they are not the same one.
type SeparationsResponse struct {
	// Revision is what SeparationInput asks for.
	Revision string `json:"revision"`
	// Separations have the most likely one first. There are none if somebody already separated it.
	Separations []Separation `json:"separations"`
}

// Separation is how two products are left.
type Separation struct {
	// RecordID is what SeparationInput asks for.
	RecordID string `json:"recordId"`
	// Kept is the one that goes on being the product. It has all the units until they are counted.
	Kept Product `json:"kept"`
	// Separated is the other one, as it was before they were joined. It has no ID yet.
	Separated Product `json:"separated"`
}

// SeparationInput is the body that separates a product. The answer is a ProductCreatedResponse.
type SeparationInput struct {
	Revision string `json:"revision"`
	RecordID string `json:"recordId"`
	// These are how many units there are of each one.
	KeptQuantity      int64 `json:"keptQuantity"`
	SeparatedQuantity int64 `json:"separatedQuantity"`
}

// ProductInput is the body that creates a product, or changes it. What the user left as it was is
// null, so that saving does not undo what another PC did meanwhile. A new product needs a name and a
// price.
type ProductInput struct {
	// ID is the one that a new product gets. Each form has its own, so that saving again after an answer that did not arrive does
	// not make another product.
	ID string `json:"id,omitempty"`
	// Revision is that of the product when the user began. It is empty for a new one.
	Revision string  `json:"revision"`
	Name     *string `json:"name" tstype:"string | null,required"`
	// Barcode is empty to have none.
	Barcode  *string         `json:"barcode" tstype:"string | null,required"`
	Price    *ProductPrice   `json:"price" tstype:"ProductPrice | null,required"`
	Quantity *QuantityChange `json:"quantity" tstype:"QuantityChange | null,required"`
	// Image is a JPEG, PNG or WebP file in base64.
	Image []byte `json:"image" tstype:"string | null"`
}

// QuantityChange is what the user did with the units, instead of how many there are in the
// end. What was sold meanwhile is not lost.
type QuantityChange struct {
	Kind QuantityChangeKind `json:"kind"`
	// Amount is how many there are, for a count. For a move, it is how many came in or, if
	// it is negative, went out.
	Amount int64 `json:"amount"`
}

type QuantityChangeKind string

const (
	QuantityChangeKindCount QuantityChangeKind = "count"
	QuantityChangeKindMove  QuantityChangeKind = "move"
)

type ProductCreatedResponse struct {
	ID string `json:"id"`
}

// ExamplesInput is the body that adds made up products, to try the app with many.
type ExamplesInput struct {
	Count int `json:"count"`
}
