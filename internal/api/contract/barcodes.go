package contract

// BarcodeProductsResponse says which products of the inventory have a barcode.
type BarcodeProductsResponse struct {
	// Barcode is how it is saved. That of a QR of GS1 is only the number of the product.
	Barcode string `json:"barcode"`
	// Products start with the newest. There is more than one only if two PCs used the barcode without
	// knowing.
	Products []Product `json:"products"`
}

// PendingSitesResponse says how the search of a barcode on the internet is going.
type PendingSitesResponse struct {
	// Sites are those that did not answer yet, by preference. It is empty if nobody is searching.
	Sites []string `json:"sites"`
}

// OffersResponse is what a store sells of what was searched. It is empty if it sells nothing.
type OffersResponse struct {
	Offers []Offer `json:"offers"`
}

// Offer is at what price a store sells a product today.
type Offer struct {
	Name       string `json:"name"`
	Barcode    string `json:"barcode"`
	PriceCents int64  `json:"priceCents"`
	// URL is the page of the product. It is empty if it has none.
	URL string `json:"url"`
	// ChainCount is how many chains the price is the median of, or 0 if it is that of the store.
	ChainCount int64 `json:"chainCount"`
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
