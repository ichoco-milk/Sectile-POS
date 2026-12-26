package api

import (
	"database/sql"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"

	"pos/internal/api/contract"
	"pos/internal/store"
	"pos/internal/variables"
)

// The two routes below explain a formula while it is being written. A formula that is
// wrong is a normal answer, not an error of the request.

func handleAnalyzePrice(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		query := r.URL.Query()
		var cost *int64
		if text := query.Get("costCents"); text != "" {
			value, err := strconv.ParseInt(text, 10, 64)
			if err != nil {
				writeInvalidRequest(w, fmt.Errorf("costCents must be a whole number, got %q", text))
				return
			}
			cost = &value
		}
		set, err := variables.Load(r.Context(), store.New(db))
		if err != nil {
			writeDatabaseUnavailable(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, newFormulaAnalysis(set.AnalyzePrice(query.Get("text"), cost)))
	}
}

func handleAnalyzeVariable(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		set, err := variables.Load(r.Context(), store.New(db))
		if err != nil {
			writeDatabaseUnavailable(w, logger, err)
			return
		}
		query := r.URL.Query()
		writeJSON(w, http.StatusOK, newFormulaAnalysis(set.AnalyzeVariable(query.Get("id"), query.Get("text"))))
	}
}

func newFormulaAnalysis(analysis variables.Analysis) contract.FormulaAnalysis {
	response := contract.FormulaAnalysis{
		Tokens:   make([]contract.FormulaToken, len(analysis.Tokens)),
		Expanded: analysis.Expanded,
	}
	for i, token := range analysis.Tokens {
		response.Tokens[i] = contract.FormulaToken{
			Text: token.Text, Kind: contract.FormulaTokenKind(token.Kind), Value: token.Value,
		}
	}
	if calculation := analysis.Calculation; calculation != nil {
		steps := make([]contract.PriceStep, len(calculation.Steps))
		for i, step := range calculation.Steps {
			steps[i] = contract.PriceStep{
				Name: calculation.Names[i], Percent: step.Percent, BaseCents: step.BaseCents, Cents: step.Cents,
			}
		}
		response.Calculation = &contract.PriceCalculation{
			CostCents: calculation.CostCents, Steps: steps, PriceCents: calculation.PriceCents,
			TaxCents: calculation.TaxCents,
		}
	}
	if analysis.Err != nil {
		response.Error = &contract.FormulaError{
			Code: contract.FormulaErrorCode(analysis.Err.Code), Text: analysis.Err.Text,
		}
	}
	return response
}
