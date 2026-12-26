package contract

// BarcodeProductsResponse says which products of the inventory have a barcode.
type BarcodeProductsResponse struct {
	// Barcode is how it is saved. That of a QR of GS1 is only the number of the product.
	Barcode string `json:"barcode"`
	// Products start with the newest. There is more than one only if two PCs used the barcode without
	// knowing.
	Products []Product `json:"products"`
}

// BarcodeMatch is what the internet knows about a barcode.
type BarcodeMatch struct {
	// Name is empty if it is unknown.
	Name string `json:"name"`
	// NameSource is the site that gave the name, which has to be credited.
	NameSource string `json:"nameSource"`
	// ImageURL is the photo itself, as a data URL. It is null if there is none.
	ImageURL    *string `json:"imageUrl" tstype:"string | null,required"`
	ImageSource string  `json:"imageSource"`
}
