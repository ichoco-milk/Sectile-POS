package api

import (
	"database/sql"
	"log/slog"
	"net/http"

	"pos/internal/api/contract"
	"pos/internal/merge"
	"pos/internal/network"
)

// withMerge gives a handler the data of both PCs together, in the place of those of this one.
func withMerge(logger *slog.Logger, node *network.Node, handler databaseHandler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := node.InMerge(r.Context(), func(db *sql.DB) { handler(w, r, db) }); err != nil {
			writeNetworkError(w, logger, err)
		}
	})
}

func handleGetMerge(logger *slog.Logger, node *network.Node) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		comparison, err := node.Compare(r.Context())
		if err != nil {
			writeNetworkError(w, logger, err)
			return
		}
		response := contract.MergeResponse{
			DeviceID:       comparison.OtherID,
			DeviceName:     comparison.OtherName,
			Variables:      make([]contract.VariableConflict, len(comparison.Variables)),
			OnlyHere:       comparison.OnlyHere,
			OnlyThere:      comparison.OnlyThere,
			Same:           comparison.Same,
			Different:      comparison.Different,
			Doubtful:       comparison.Doubtful,
			HasUnitsInBoth: comparison.HasUnitsInBoth,
		}
		for i, conflict := range comparison.Variables {
			response.Variables[i] = newVariableConflict(conflict)
		}
		writeJSON(w, http.StatusOK, response)
	}
}

func handleMerge(logger *slog.Logger, node *network.Node) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var input contract.MergeInput
		if err := decodeJSON(w, r, maxNetworkBytes, &input); err != nil {
			writeInvalidRequest(w, err)
			return
		}
		toReview, err := node.Merge(r.Context(), merge.Choices{Units: merge.Answer(input.Units), Details: merge.Answer(input.Details)})
		if err != nil {
			writeNetworkError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, contract.MergeResult{ToReview: toReview})
	}
}
