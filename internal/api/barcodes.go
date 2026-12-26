package api

import (
	"database/sql"
	"encoding/base64"
	"log/slog"
	"net/http"

	"pos/internal/api/contract"
	"pos/internal/barcodes"
	"pos/internal/products"
)

// handleListBarcodeProducts looks for a barcode in the inventory.
func handleListBarcodeProducts(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		barcode := barcodes.Normalize(r.PathValue("barcode"))
		list, err := products.ListByBarcode(r.Context(), db, barcode)
		if err != nil {
			writeProductError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, contract.BarcodeProductsResponse{Barcode: barcode, Products: newProductList(list)})
	}
}

// handleMatchBarcode looks for a barcode on the internet.
func handleMatchBarcode(logger *slog.Logger, finder *barcodes.Finder) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		match, err := finder.Find(r.Context(), r.PathValue("barcode"))
		if err != nil {
			logger.Warn("internet unavailable", "request_id", requestID(w), "error", err)
			writeError(w, http.StatusServiceUnavailable, contract.ErrorCodeInternetUnavailable, "No site answered.")
			return
		}
		response := contract.BarcodeMatch{
			Name: match.Name, NameSource: match.NameSource, ImageSource: match.ImageSource,
		}
		if match.Image != nil {
			response.ImageURL = new("data:" + http.DetectContentType(match.Image) + ";base64," +
				base64.StdEncoding.EncodeToString(match.Image))
		}
		writeJSON(w, http.StatusOK, response)
	}
}
