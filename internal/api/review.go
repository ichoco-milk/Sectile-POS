package api

import (
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"pos/internal/api/contract"
	"pos/internal/conflicts"
	"pos/internal/events"
	"pos/internal/products"
	"pos/internal/variables"
)

const (
	maxDecisionBytes = 64 << 10
	// maxReviewedProducts is as many as somebody may decide about at once.
	maxReviewedProducts = 100
)

func handleGetReview(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		aboutVariables, err := variables.ListConflicts(r.Context(), db)
		if err != nil {
			writeDatabaseUnavailable(w, logger, err)
			return
		}
		aboutProducts, hasMore, err := products.ListConflicts(r.Context(), db, maxReviewedProducts)
		if err != nil {
			writeDatabaseUnavailable(w, logger, err)
			return
		}
		response := contract.ReviewResponse{
			Variables: make([]contract.VariableConflict, len(aboutVariables)),
			Products:  make([]contract.ProductConflict, len(aboutProducts)),
			HasMore:   hasMore,
		}
		for i, conflict := range aboutVariables {
			response.Variables[i] = newVariableConflict(conflict)
		}
		for i, conflict := range aboutProducts {
			response.Products[i] = contract.ProductConflict{
				Products: newProductList(conflict.Products),
				Revision: conflict.Revision,
				Sides:    make([]contract.ProductSide, len(conflict.Sides)),
			}
			for j, side := range conflict.Sides {
				response.Products[i].Sides[j] = newProductSide(side)
			}
		}
		writeJSON(w, http.StatusOK, response)
	}
}

func newVariableConflict(conflict variables.Conflict) contract.VariableConflict {
	response := contract.VariableConflict{
		Variables: make([]contract.Variable, len(conflict.Variables)),
		Revision:  conflict.Revision,
		Sides:     make([]contract.VariableSide, len(conflict.Sides)),
	}
	for i, variable := range conflict.Variables {
		response.Variables[i] = newVariableResponse(variable)
	}
	for i, side := range conflict.Sides {
		response.Sides[i] = contract.VariableSide{
			SideAuthor: newSideAuthor(side),
			Name:       newOption(side.Said.Name, same),
			Definition: newOption(side.Said.Definition, func(definition variables.Definition) contract.VariableDefinition {
				return contract.VariableDefinition(definition)
			}),
			IsDeleted: newOption(side.Said.IsDeleted, same),
		}
	}
	return response
}

func newProductSide(side conflicts.Side[products.Said]) contract.ProductSide {
	return contract.ProductSide{
		SideAuthor: newSideAuthor(side),
		Name:       newOption(side.Said.Name, same),
		Barcode:    newOption(side.Said.Barcode, same),
		Price: newOption(side.Said.Price, func(price products.PriceOption) contract.OptionPrice {
			return contract.OptionPrice{ProductPrice: contract.ProductPrice(price.Price), PriceCents: price.PriceCents}
		}),
		ImageURL: newOption(side.Said.Image, func(hash string) string {
			if hash == "" {
				return ""
			}
			return imageURL(hash)
		}),
		Quantity:  newOption(side.Said.Quantity, same),
		IsDeleted: newOption(side.Said.IsDeleted, same),
	}
}

func newSideAuthor[S any](side conflicts.Side[S]) contract.SideAuthor {
	return contract.SideAuthor{DeviceID: side.DeviceID, SaidAt: time.UnixMilli(side.SaidAt)}
}

func same[T any](value T) T { return value }

// newOption returns nil for one that there is not.
func newOption[T, V any](option *conflicts.Option[T], convert func(T) V) *contract.Option[V] {
	if option == nil {
		return nil
	}
	response := contract.Option[V]{Value: convert(option.Value), IsDefault: option.IsDefault}
	if option.Version != (events.Version{}) {
		response.Version = option.Version.String()
	}
	return &response
}

func handleSettleProduct(logger *slog.Logger) databaseHandler {
	return handleDecision(logger, writeProductError, func(r *http.Request, db *sql.DB, input contract.ProductDecision) error {
		choices, err := decodeProductChoices(input)
		if err != nil {
			return err
		}
		return products.Settle(r.Context(), db, r.PathValue("id"), input.Revision, choices)
	})
}

func handleJoinProducts(logger *slog.Logger) databaseHandler {
	return handleDecision(logger, writeProductError, func(r *http.Request, db *sql.DB, input contract.ProductJoin) error {
		choices, err := decodeProductChoices(input.ProductDecision)
		if err != nil {
			return err
		}
		return products.Join(r.Context(), db, r.PathValue("id"), input.OtherID, input.Revision, choices)
	})
}

func handleDistinguishProducts(logger *slog.Logger) databaseHandler {
	return handleDecision(logger, writeProductError, func(r *http.Request, db *sql.DB, input contract.ProductDistinction) error {
		return products.Distinguish(r.Context(), db, r.PathValue("id"), input.OtherID)
	})
}

func handleSettleVariable(logger *slog.Logger) databaseHandler {
	return handleDecision(logger, writeVariableError, func(r *http.Request, db *sql.DB, input contract.VariableDecision) error {
		choices := variables.Choices{IsDeleted: input.IsDeleted}
		if err := errors.Join(decodeVersion(input.Name, &choices.Name), decodeVersion(input.Definition, &choices.Definition)); err != nil {
			return fmt.Errorf("%w: %w", variables.ErrInvalidRevision, err)
		}
		return variables.Settle(r.Context(), db, r.PathValue("id"), input.Revision, choices)
	})
}

func handleJoinVariables(logger *slog.Logger) databaseHandler {
	return handleDecision(logger, writeVariableError, func(r *http.Request, db *sql.DB, input contract.VariableJoin) error {
		return variables.Join(r.Context(), db, r.PathValue("id"), input.OtherID, input.Revision)
	})
}

// handleDecision returns the handler of something that the user decided, whose body is an Input.
func handleDecision[Input any](
	logger *slog.Logger,
	writeFailure func(http.ResponseWriter, *slog.Logger, error),
	decide func(r *http.Request, db *sql.DB, input Input) error,
) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		var input Input
		if err := decodeJSON(w, r, maxDecisionBytes, &input); err != nil {
			writeInvalidRequest(w, err)
			return
		}
		if err := decide(r, db, input); err != nil {
			writeFailure(w, logger, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func decodeProductChoices(input contract.ProductDecision) (products.Choices, error) {
	choices := products.Choices{Quantity: input.Quantity, IsDeleted: input.IsDeleted}
	err := errors.Join(
		decodeVersion(input.Name, &choices.Name),
		decodeVersion(input.Barcode, &choices.Barcode),
		decodeVersion(input.Price, &choices.Price),
		decodeVersion(input.Image, &choices.Image),
	)
	if err != nil {
		return products.Choices{}, fmt.Errorf("%w: %w", products.ErrInvalid, err)
	}
	return choices, nil
}

// decodeVersion reads the one that the user chose into target, which stays nil if they did not have to choose.
func decodeVersion(text *string, target **events.Version) error {
	if text == nil {
		return nil
	}
	var version events.Version
	if err := version.UnmarshalText([]byte(*text)); err != nil {
		return err
	}
	*target = &version
	return nil
}
