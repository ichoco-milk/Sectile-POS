package api

import (
	"database/sql"
	"errors"
	"log/slog"
	"net/http"

	"pos/internal/api/contract"
	"pos/internal/conflicts"
	"pos/internal/formula"
	"pos/internal/variables"
)

const maxVariableBytes = 8 << 10

func handleListVariables(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		list, err := variables.List(r.Context(), db)
		if err != nil {
			writeDatabaseUnavailable(w, logger, err)
			return
		}
		response := contract.VariablesResponse{Variables: make([]contract.Variable, len(list))}
		for i, variable := range list {
			response.Variables[i] = newVariableResponse(variable)
		}
		writeJSON(w, http.StatusOK, response)
	}
}

func newVariableResponse(variable variables.Variable) contract.Variable {
	return contract.Variable{
		ID:                 variable.ID,
		Name:               variable.Name,
		VariableDefinition: contract.VariableDefinition(variable.Definition),
		ProductCount:       variable.ProductCount,
		Revision:           variable.Revision,
	}
}

func handleCreateVariable(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		var input contract.VariableInput
		if err := decodeJSON(w, r, maxVariableBytes, &input); err != nil {
			writeInvalidRequest(w, err)
			return
		}
		id, err := variables.Create(r.Context(), db, variableDetails(input))
		if err != nil {
			writeVariableError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusCreated, contract.VariableCreatedResponse{ID: id})
	}
}

func handleUpdateVariable(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		var input contract.VariableInput
		if err := decodeJSON(w, r, maxVariableBytes, &input); err != nil {
			writeInvalidRequest(w, err)
			return
		}
		if err := variables.Update(r.Context(), db, r.PathValue("id"), input.Revision, variableDetails(input)); err != nil {
			writeVariableError(w, logger, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func variableDetails(input contract.VariableInput) variables.Details {
	return variables.Details{Name: input.Name, Definition: (*variables.Definition)(input.Definition)}
}

func handleDeleteVariable(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		if err := variables.Delete(r.Context(), db, r.PathValue("id")); err != nil {
			writeDatabaseUnavailable(w, logger, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

func writeVariableError(w http.ResponseWriter, logger *slog.Logger, err error) {
	var formulaErr *formula.Error
	switch {
	case errors.As(err, &formulaErr) && formulaErr.Code == formula.ErrorCycle:
		writeError(w, http.StatusConflict, contract.ErrorCodeVariableCycle, "The variable would lead back to itself.")
	case errors.Is(err, variables.ErrInvalidName), errors.Is(err, variables.ErrInvalidRevision),
		errors.Is(err, variables.ErrNothingChosen), errors.As(err, &formulaErr):
		writeInvalidRequest(w, err)
	case errors.Is(err, conflicts.ErrSettled):
		writeAlreadySettled(w)
	case errors.Is(err, variables.ErrNameTaken):
		writeError(w, http.StatusConflict, contract.ErrorCodeNameTaken, "Another variable has that name.")
	case errors.Is(err, variables.ErrTooMany):
		writeError(w, http.StatusConflict, contract.ErrorCodeLimitReached, "There are too many variables.")
	case errors.Is(err, variables.ErrNotFound):
		writeError(w, http.StatusNotFound, contract.ErrorCodeNotFound, "The variable does not exist.")
	default:
		writeDatabaseUnavailable(w, logger, err)
	}
}
