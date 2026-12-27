package api

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"time"

	"pos/internal/api/contract"
	"pos/internal/database"
	"pos/internal/excel"
	"pos/internal/xlsx"
)

const (
	// maxExcelBytes is for a file of 20 MB, which base64 makes a third larger.
	maxExcelBytes = 28 << 20
	// excelTimeout is less than what the frontend waits. Thousands of products take some seconds.
	excelTimeout     = 60 * time.Second
	excelContentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	// importBackup is the reason of the copy that is made before an import.
	importBackup = "before-import"
)

// withDatabaseForExcel is withDatabase for what reads or writes everything that there is.
func withDatabaseForExcel(logger *slog.Logger, connection *database.Connection, next databaseHandler) http.Handler {
	return withDatabaseFor(excelTimeout, logger, connection, next)
}

func handleExportProducts(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		var file bytes.Buffer
		if err := excel.WriteProducts(r.Context(), db, &file); err != nil {
			writeExcelError(w, logger, err)
			return
		}
		writeExcelFile(w, file.Bytes())
	}
}

func handleExportSales(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		query := r.URL.Query()
		var file bytes.Buffer
		err := excel.WriteSales(r.Context(), db, excel.Period{First: query.Get("first"), Last: query.Get("last")}, &file)
		if err != nil {
			writeExcelError(w, logger, err)
			return
		}
		writeExcelFile(w, file.Bytes())
	}
}

func writeExcelFile(w http.ResponseWriter, content []byte) {
	w.Header().Set("Content-Type", excelContentType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	// A write error only means that the client left.
	_, _ = w.Write(content)
}

func handlePreviewImport(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		var input contract.ExcelInput
		if err := decodeJSON(w, r, maxExcelBytes, &input); err != nil {
			writeExcelRequestError(w, err)
			return
		}
		plan, err := excel.Preview(r.Context(), db, input.File, newExcelChoices(input))
		if err != nil {
			writeExcelError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, newExcelPreview(plan))
	}
}

func handleImport(logger *slog.Logger, connection *database.Connection) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		var input contract.ExcelImportInput
		if err := decodeJSON(w, r, maxExcelBytes, &input); err != nil {
			writeExcelRequestError(w, err)
			return
		}
		// If the user closes the window meanwhile, it still ends.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), excelTimeout)
		defer cancel()
		result, err := excel.Import(ctx, db, input.File, newExcelChoices(input.ExcelInput), input.Digest, func() error {
			return connection.BackUp(ctx, importBackup)
		})
		if err != nil {
			writeExcelError(w, logger, err)
			return
		}
		logger.Info("products imported", "request_id", requestID(w), "created", result.Created, "changed", result.Changed)
		writeJSON(w, http.StatusOK, contract.ExcelImportResult(result))
	}
}

func newExcelChoices(input contract.ExcelInput) excel.Choices {
	choices := excel.Choices{Sheet: input.Sheet, CountsStock: input.CountsStock}
	if input.SameNames != nil {
		choices.SameNames = excel.SameNames(*input.SameNames)
	}
	if input.Columns != nil {
		choices.Columns = make(excel.Columns, len(input.Columns))
		for field, column := range input.Columns {
			choices.Columns[excel.Field(field)] = column
		}
	}
	return choices
}

func newExcelPreview(plan excel.Plan) contract.ExcelPreview {
	preview := contract.ExcelPreview{
		Sheets: plan.Sheets, Sheet: plan.Sheet,
		Columns:    make([]contract.ExcelColumn, len(plan.Columns)),
		Chosen:     make(map[contract.ExcelField]int, len(plan.Chosen)),
		IsExported: plan.IsExported, Rows: []contract.ExcelRow{},
		SameCount: plan.SameCount, SameNameCount: plan.SameNameCount, OtherStockCount: plan.OtherStockCount,
		ChangedVariables: append([]string{}, plan.ChangedVariables...), Digest: plan.Digest,
	}
	for i, column := range plan.Columns {
		preview.Columns[i] = contract.ExcelColumn(column)
	}
	for field, column := range plan.Chosen {
		preview.Chosen[contract.ExcelField(field)] = column
	}
	byKind := make(map[excel.Kind][]excel.Row)
	for _, row := range plan.Rows {
		byKind[row.Kind] = append(byKind[row.Kind], row)
	}
	preview.NewCount, preview.ChangedCount = len(byKind[excel.KindNew]), len(byKind[excel.KindChanged])
	preview.ProblemCount, preview.QuestionCount = len(byKind[excel.KindProblem]), len(byKind[excel.KindQuestion])
	for _, kind := range []excel.Kind{excel.KindProblem, excel.KindQuestion, excel.KindChanged, excel.KindNew} {
		rows := byKind[kind]
		slices.SortStableFunc(rows, func(a, b excel.Row) int { return min(len(b.Warnings), 1) - min(len(a.Warnings), 1) })
		for _, row := range rows[:min(len(rows), contract.ExcelRowLimit)] {
			preview.Rows = append(preview.Rows, newExcelRow(row))
		}
	}
	return preview
}

func newExcelRow(row excel.Row) contract.ExcelRow {
	response := contract.ExcelRow{
		Number: row.Number, Kind: contract.ExcelRowKind(row.Kind), After: contract.ExcelProduct(row.After),
		Warnings: make([]contract.ExcelWarning, len(row.Warnings)),
	}
	if row.Before != nil {
		response.Before = new(contract.ExcelProduct(*row.Before))
	}
	if problem := row.Problem; problem != nil {
		response.Problem = &contract.ExcelProblem{Code: contract.ExcelProblemCode(problem.Code), Text: problem.Text, Row: problem.Row}
		if problem.FormulaCode != "" {
			response.Problem.FormulaCode = new(contract.FormulaErrorCode(problem.FormulaCode))
		}
	}
	for i, warning := range row.Warnings {
		response.Warnings[i] = contract.ExcelWarning{Code: contract.ExcelWarningCode(warning.Code), Text: warning.Text, Cents: warning.Cents}
	}
	return response
}

func writeExcelRequestError(w http.ResponseWriter, err error) {
	if tooLarge := (*http.MaxBytesError)(nil); errors.As(err, &tooLarge) {
		err = xlsx.ErrTooLarge
		writeError(w, http.StatusRequestEntityTooLarge, contract.ErrorCodeExcelTooLarge, err.Error())
		return
	}
	writeInvalidRequest(w, err)
}

func writeExcelError(w http.ResponseWriter, logger *slog.Logger, err error) {
	switch {
	case errors.Is(err, excel.ErrInvalid):
		writeInvalidRequest(w, err)
	case errors.Is(err, xlsx.ErrInvalid):
		// Only this says what is wrong with the file.
		logger.Warn("file of Excel not read", "request_id", requestID(w), "error", err)
		writeError(w, http.StatusUnprocessableEntity, contract.ErrorCodeExcelInvalid, "The file is not one of Excel, or is damaged.")
	case errors.Is(err, xlsx.ErrOld):
		writeError(w, http.StatusUnprocessableEntity, contract.ErrorCodeExcelOld, "The file is an .xls, or has a password.")
	case errors.Is(err, xlsx.ErrTooLarge):
		writeError(w, http.StatusUnprocessableEntity, contract.ErrorCodeExcelTooLarge, "The file has too much.")
	case errors.Is(err, excel.ErrChanged):
		writeError(w, http.StatusConflict, contract.ErrorCodeImportChanged, "Something changed since the preview.")
	case errors.Is(err, excel.ErrTooManySales):
		writeError(w, http.StatusUnprocessableEntity, contract.ErrorCodeLimitReached, "The sales do not fit in a sheet.")
	default:
		writeDatabaseUnavailable(w, logger, err)
	}
}
