package contract

import "encoding/json"

// ReceiptSettings are how the receipt of a sale looks. It is not an invoice.
type ReceiptSettings struct {
	Design ReceiptDesign `json:"design"`
	// Images are the data URLs of those that the design shows, by their ID, which is a UUID.
	Images map[string]string `json:"images"`
}

// ReceiptSettingsResponse has no design until somebody changes that of the app.
type ReceiptSettingsResponse struct {
	Design *ReceiptDesign    `json:"design" tstype:"ReceiptDesign | null,required"`
	Images map[string]string `json:"images"`
}

type ReceiptDesign struct {
	// PaperWidthMM is that of the roll. What the printer reaches is a bit less.
	PaperWidthMM int64       `json:"paperWidthMm"`
	TextSize     ReceiptSize `json:"textSize"`
	// Components go from the top to the bottom.
	Components []ReceiptComponent `json:"components"`
}

// ReceiptComponent is a part of a receipt. Its types and options are in features/receipts/components, and the backend keeps
// also those that this version does not know.
type ReceiptComponent struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	// Options that are missing have the value that the app gives them. The one called image is the ID of an image.
	Options map[string]json.RawMessage `json:"options" tstype:"{ [key: string]: unknown }"`
}

type ReceiptSize string

const (
	ReceiptSizeSmall  ReceiptSize = "small"
	ReceiptSizeMedium ReceiptSize = "medium"
	ReceiptSizeLarge  ReceiptSize = "large"
)
