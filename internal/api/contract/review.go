package contract

import "time"

// ReviewResponse is what somebody has to decide, because several PCs did it without seeing each other. Until then, all
// of them show the same.
type ReviewResponse struct {
	// Variables come first, because each one changes the prices of many products.
	Variables []VariableConflict `json:"variables"`
	Products  []ProductConflict  `json:"products"`
	// HasMore tells whether there are more products than those.
	HasMore bool `json:"hasMore"`
}

// ProductConflict is a product of which several PCs said different things or, if there are two, those that may be the
// same one.
type ProductConflict struct {
	Products []Product `json:"products"`
	// Revision is what ProductDecision asks for.
	Revision string `json:"revision"`
	// Sides are at least two. If there are two products, the first two are of them, in the same order.
	Sides []ProductSide `json:"sides"`
}

// ProductSide is what a PC said or, if two products are compared, what one of them has. What is null is the same for
// all, or was not said by this one.
type ProductSide struct {
	SideAuthor `tstype:",extends"`
	Name       *Option[string]      `json:"name" tstype:"Option<string> | null,required"`
	Barcode    *Option[string]      `json:"barcode" tstype:"Option<string> | null,required"`
	Price      *Option[OptionPrice] `json:"price" tstype:"Option<OptionPrice> | null,required"`
	// ImageURL is empty while the image is still to come from another PC.
	ImageURL *Option[string] `json:"imageUrl" tstype:"Option<string> | null,required"`
	// Quantity has no default if there are two products: they may be the same units, or not.
	Quantity  *Option[int64] `json:"quantity" tstype:"Option<number> | null,required"`
	IsDeleted *Option[bool]  `json:"isDeleted" tstype:"Option<boolean> | null,required"`
}

// SideAuthor is who said the last thing of a side.
type SideAuthor struct {
	// DeviceID may be that of a PC that is no longer in the network.
	DeviceID string    `json:"deviceId"`
	SaidAt   time.Time `json:"saidAt"`
}

// Option is one of the things that the user can choose.
type Option[T any] struct {
	Value T `json:"value"`
	// Version is what the decision asks for. The quantity, and whether it is deleted, go by their value.
	Version string `json:"version"`
	// IsDefault tells whether it is what stays if the user does not choose. If a field has none, they have to.
	IsDefault bool `json:"isDefault"`
}

// OptionPrice is a price, with what it comes from.
type OptionPrice struct {
	ProductPrice `tstype:",extends"`
	// PriceCents is as in Product.
	PriceCents *int64 `json:"priceCents" tstype:"number | null,required"`
}

// ProductDecision is the body that settles a ProductConflict. What the user did not have to choose is null.
type ProductDecision struct {
	Revision string `json:"revision"`
	// These are the versions of the options.
	Name    *string `json:"name" tstype:"string | null,required"`
	Barcode *string `json:"barcode" tstype:"string | null,required"`
	Price   *string `json:"price" tstype:"string | null,required"`
	Image   *string `json:"image" tstype:"string | null,required"`
	// Quantity is how many units there are. If it is null, those of the two products are added.
	Quantity  *int64 `json:"quantity" tstype:"number | null,required"`
	IsDeleted *bool  `json:"isDeleted" tstype:"boolean | null,required"`
}

// ProductJoin is the body that makes a product one with another.
type ProductJoin struct {
	OtherID         string `json:"otherId"`
	ProductDecision `tstype:",extends"`
}

// ProductDistinction is the body that says that a product is not the same as another.
type ProductDistinction struct {
	OtherID string `json:"otherId"`
}

// VariableConflict is a variable of which several PCs said different things or, if there are two, those that have the
// same name.
type VariableConflict struct {
	Variables []Variable `json:"variables"`
	// Revision is what VariableDecision and VariableJoin ask for.
	Revision string `json:"revision"`
	// Sides are at least two. If there are two variables, they are of them, in the same order.
	Sides []VariableSide `json:"sides"`
}

// VariableSide is like ProductSide.
type VariableSide struct {
	SideAuthor `tstype:",extends"`
	Name       *Option[string] `json:"name" tstype:"Option<string> | null,required"`
	// Definition has no version if there are two variables. Then VariableJoin says which one stays.
	Definition *Option[VariableDefinition] `json:"definition" tstype:"Option<VariableDefinition> | null,required"`
	IsDeleted  *Option[bool]               `json:"isDeleted" tstype:"Option<boolean> | null,required"`
}

// VariableDecision is the body that settles a VariableConflict. What the user did not have to choose is null.
type VariableDecision struct {
	Revision string `json:"revision"`
	// These are the versions of the options.
	Name       *string `json:"name" tstype:"string | null,required"`
	Definition *string `json:"definition" tstype:"string | null,required"`
	IsDeleted  *bool   `json:"isDeleted" tstype:"boolean | null,required"`
}

// VariableJoin is the body that makes another variable one with this one, which stays as it is.
type VariableJoin struct {
	OtherID  string `json:"otherId"`
	Revision string `json:"revision"`
}
