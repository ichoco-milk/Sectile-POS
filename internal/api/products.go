package api

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"

	"pos/internal/api/contract"
	"pos/internal/conflicts"
	"pos/internal/formula"
	"pos/internal/products"
	"pos/internal/sales"
)

// maxProductBytes leaves room for an image, which base64 makes a third larger.
const maxProductBytes = 3 << 20

func newProductList(list []products.Product) []contract.Product {
	response := make([]contract.Product, len(list))
	for i, product := range list {
		response[i] = newProductResponse(product)
	}
	return response
}

func newProductResponse(product products.Product) contract.Product {
	response := contract.Product{
		ID:           product.ID,
		Name:         product.Name,
		Barcode:      product.Barcode,
		ProductPrice: contract.ProductPrice{CostCents: product.CostCents, Formula: product.Formula},
		Quantity:     product.Quantity,
		UsesCost:     product.UsesCost,
		PriceCents:   product.PriceCents,
		ProfitCents:  product.ProfitCents,
	}
	if product.ImageHash != "" {
		response.ImageURL = new(imageURL(product.ImageHash))
	}
	return response
}

func imageURL(hash string) string { return "/api/images/" + hash }

type listFunc func(ctx context.Context, db *sql.DB, search string, page int64) (products.Page, error)

func handleListProducts(logger *slog.Logger, list listFunc) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		number, err := requestedPage(r)
		if err != nil {
			writeInvalidRequest(w, err)
			return
		}
		page, err := list(r.Context(), db, r.URL.Query().Get("search"), number)
		if err != nil {
			writeProductError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, contract.ProductsResponse{
			Products: newProductList(page.Products), Page: page.Number, PageCount: page.Count,
		})
	}
}

func handleGetProduct(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		product, revision, err := products.GetToChange(r.Context(), db, r.PathValue("id"))
		if err != nil {
			writeProductError(w, logger, err)
			return
		}
		canSeparate, err := products.CanSeparate(r.Context(), db, product.ID)
		if err != nil {
			writeProductError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, contract.ProductToChange{
			Product: newProductResponse(product), Revision: revision, CanSeparate: canSeparate,
		})
	}
}

func handleCreateProduct(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		_, details, image, err := decodeProduct(w, r)
		if err != nil {
			writeInvalidRequest(w, err)
			return
		}
		id, err := products.Create(r.Context(), db, details, image)
		if err != nil {
			writeProductError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusCreated, contract.ProductCreatedResponse{ID: id})
	}
}

func handleUpdateProduct(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		revision, details, image, err := decodeProduct(w, r)
		if err != nil {
			writeInvalidRequest(w, err)
			return
		}
		if err := products.Update(r.Context(), db, r.PathValue("id"), revision, details, image); err != nil {
			writeProductError(w, logger, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// decodeProduct returns a nil image if the request has none.
func decodeProduct(w http.ResponseWriter, r *http.Request) (revision string, details products.Details, image *products.Image, err error) {
	var input contract.ProductInput
	if err := decodeJSON(w, r, maxProductBytes, &input); err != nil {
		return "", products.Details{}, nil, err
	}
	details = products.Details{Name: input.Name, Barcode: input.Barcode, Price: (*products.Price)(input.Price)}
	if input.Quantity != nil {
		details.Quantity = &products.QuantityChange{
			Kind: products.QuantityChangeKind(input.Quantity.Kind), Amount: input.Quantity.Amount,
		}
	}
	if input.Image != nil {
		read, err := products.NewImage(input.Image)
		if err != nil {
			return "", products.Details{}, nil, err
		}
		image = &read
	}
	return input.Revision, details, image, nil
}

func writeProductError(w http.ResponseWriter, logger *slog.Logger, err error) {
	var formulaErr *formula.Error
	switch {
	case errors.Is(err, products.ErrInvalid), errors.As(err, &formulaErr):
		writeInvalidRequest(w, err)
	case errors.Is(err, products.ErrBarcodeTaken):
		writeError(w, http.StatusConflict, contract.ErrorCodeBarcodeTaken, "Another product has that barcode.")
	case errors.Is(err, conflicts.ErrSettled):
		writeAlreadySettled(w)
	case errors.Is(err, products.ErrNotFound):
		writeError(w, http.StatusNotFound, contract.ErrorCodeNotFound, "The product does not exist.")
	default:
		writeDatabaseUnavailable(w, logger, err)
	}
}

func handleDeleteProduct(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		if err := products.Delete(r.Context(), db, r.PathValue("id")); err != nil {
			writeDatabaseUnavailable(w, logger, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleRestoreProduct(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		if err := products.Restore(r.Context(), db, r.PathValue("id")); err != nil {
			writeProductError(w, logger, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleListSeparations(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		list, revision, err := products.ListSeparations(r.Context(), db, r.PathValue("id"))
		if err != nil {
			writeProductError(w, logger, err)
			return
		}
		response := contract.SeparationsResponse{Revision: revision, Separations: make([]contract.Separation, len(list))}
		for i, separation := range list {
			response.Separations[i] = contract.Separation{
				RecordID:  separation.RecordID,
				Kept:      newProductResponse(separation.Kept),
				Separated: newProductResponse(separation.Separated),
			}
		}
		writeJSON(w, http.StatusOK, response)
	}
}

func handleSeparateProduct(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		var input contract.SeparationInput
		if err := decodeJSON(w, r, maxDecisionBytes, &input); err != nil {
			writeInvalidRequest(w, err)
			return
		}
		id, err := products.Separate(r.Context(), db, r.PathValue("id"), input.Revision, products.SeparationChoice{
			RecordID: input.RecordID, Kept: input.KeptQuantity, Separated: input.SeparatedQuantity,
		})
		if err != nil {
			writeProductError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusCreated, contract.ProductCreatedResponse{ID: id})
	}
}

func handleCreateExamples(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		var input contract.ExamplesInput
		if err := decodeJSON(w, r, maxProductBytes, &input); err != nil {
			writeInvalidRequest(w, err)
			return
		}
		if err := products.CreateExamples(r.Context(), db, input.Count); err != nil {
			writeProductError(w, logger, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleDeleteExamples(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		err := sales.DeleteExamples(r.Context(), db)
		if err == nil {
			err = products.DeleteExamples(r.Context(), db)
		}
		if err != nil {
			writeDatabaseUnavailable(w, logger, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func handleGetImage(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		image, err := products.GetImage(r.Context(), db, r.PathValue("hash"))
		if errors.Is(err, products.ErrNoImage) {
			writeError(w, http.StatusNotFound, contract.ErrorCodeNotFound, "The image does not exist.")
			return
		}
		if err != nil {
			writeDatabaseUnavailable(w, logger, err)
			return
		}
		w.Header().Set("Content-Type", image.MediaType)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		// The address is the hash of the content, so what it has never changes.
		w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
		// A write error only means that the client left.
		_, _ = w.Write(image.Content)
	}
}
