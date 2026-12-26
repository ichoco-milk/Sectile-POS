package api

import (
	"database/sql"
	"encoding/base64"
	"errors"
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

func handleListPendingSites(finder *barcodes.Finder) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sites := append([]string{}, finder.ListPending(r.PathValue("barcode"))...)
		writeJSON(w, http.StatusOK, contract.PendingSitesResponse{Sites: sites})
	}
}

// handleListOffers asks one store for the price of a barcode or of a name.
func handleListOffers(logger *slog.Logger, finder *barcodes.Finder) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		query := barcodes.Query{Barcode: r.URL.Query().Get("barcode"), Text: r.URL.Query().Get("text")}
		offers, err := finder.ListOffers(r.Context(), r.PathValue("store"), query)
		if errors.Is(err, barcodes.ErrUnknownStore) {
			writeError(w, http.StatusNotFound, contract.ErrorCodeNotFound, "The store does not exist.")
			return
		}
		if err != nil {
			logger.Warn("prices not found", "request_id", requestID(w), "error", err)
			writeError(w, http.StatusServiceUnavailable, contract.ErrorCodeInternetUnavailable, "The store did not answer.")
			return
		}
		response := contract.OffersResponse{Offers: make([]contract.Offer, len(offers))}
		for i, offer := range offers {
			response.Offers[i] = contract.Offer(offer)
		}
		writeJSON(w, http.StatusOK, response)
	}
}
