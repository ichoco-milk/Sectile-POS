package api

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"time"

	"pos/internal/api/contract"
	"pos/internal/database"
	"pos/internal/excel"
	"pos/internal/xlsx"
)

const (
	// maxUploadBytes is far more than what a list of products needs.
	maxUploadBytes = 50 << 20
	// maxExcelInputBytes is for the answers of the user, without the files.
	maxExcelInputBytes = 64 << 10
	// excelTimeout is less than what the frontend waits. The user can cancel an export, and an import has to end.
	excelTimeout     = 10 * time.Minute
	excelContentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	// uploadContentType is one that browsers cannot send to another origin without permission, as in decodeJSON.
	uploadContentType = "application/octet-stream"
	// importBackup is the reason of the copy that is made before an import.
	importBackup = "before-import"
)

// withDatabaseForExcel is withDatabase for what reads or writes everything that there is.
func withDatabaseForExcel(logger *slog.Logger, connection *database.Connection, next databaseHandler) http.Handler {
	return withDatabaseFor(excelTimeout, logger, connection, next)
}

func handleExportProducts(logger *slog.Logger, folder *excel.Folder) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		split, err := requestedSplit(r)
		if err != nil {
			writeInvalidRequest(w, err)
			return
		}
		sendExport(w, logger, folder, func(file io.Writer) (bool, error) {
			return excel.WriteProducts(r.Context(), db, split, file)
		})
	}
}

func handleExportSales(logger *slog.Logger, folder *excel.Folder) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		split, err := requestedSplit(r)
		if err != nil {
			writeInvalidRequest(w, err)
			return
		}
		query := r.URL.Query()
		period := excel.Period{First: query.Get("first"), Last: query.Get("last")}
		sendExport(w, logger, folder, func(file io.Writer) (bool, error) {
			return excel.WriteSales(r.Context(), db, period, split, file)
		})
	}
}

// requestedSplit returns how a request asks to divide what it exports, which is in one file if it does not say.
func requestedSplit(r *http.Request) (excel.Split, error) {
	query := r.URL.Query()
	split := excel.Split{ByMonth: query.Get("byMonth") == "true"}
	if value := query.Get("rowsPerFile"); value != "" {
		rows, err := strconv.Atoi(value)
		if err != nil {
			return excel.Split{}, fmt.Errorf("rowsPerFile must be a number, got %q", value)
		}
		split.Rows = rows
	}
	return split, nil
}

// sendExport writes to the disk first. So nothing is sent if something fails, and a long export is never whole in memory.
func sendExport(w http.ResponseWriter, logger *slog.Logger, folder *excel.Folder, write func(io.Writer) (isZip bool, err error)) {
	file, closeAndDelete, err := folder.Create()
	if err != nil {
		writeExcelError(w, logger, err)
		return
	}
	defer closeAndDelete()
	isZip, err := write(file)
	if err != nil {
		writeExcelError(w, logger, err)
		return
	}
	size, err := file.Seek(0, io.SeekCurrent)
	if err == nil {
		_, err = file.Seek(0, io.SeekStart)
	}
	if err != nil {
		writeExcelError(w, logger, err)
		return
	}
	contentType := excelContentType
	if isZip {
		contentType = "application/zip"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	// A write error only means that the client left.
	_, _ = io.Copy(w, file)
}

func handleUploadExcel(logger *slog.Logger, folder *excel.Folder) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mediaType != uploadContentType {
			writeInvalidRequest(w, errors.New("Content-Type must be "+uploadContentType))
			return
		}
		uploads, err := folder.Add(r.URL.Query().Get("name"), http.MaxBytesReader(w, r.Body, maxUploadBytes))
		if tooLarge := (*http.MaxBytesError)(nil); errors.As(err, &tooLarge) {
			err = xlsx.ErrTooLarge
		}
		if err != nil {
			writeExcelError(w, logger, err)
			return
		}
		response := contract.ExcelUploadResponse{Files: make([]contract.ExcelUpload, len(uploads))}
		for i, upload := range uploads {
			response.Files[i] = contract.ExcelUpload(upload)
		}
		writeJSON(w, http.StatusCreated, response)
	}
}

func handleDeleteUpload(folder *excel.Folder) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		folder.Remove(r.PathValue("id"))
		w.WriteHeader(http.StatusNoContent)
	}
}

func handlePreviewImport(logger *slog.Logger, folder *excel.Folder) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		var input contract.ExcelInput
		if err := decodeJSON(w, r, maxExcelInputBytes, &input); err != nil {
			writeInvalidRequest(w, err)
			return
		}
		parts, closeAll, err := folder.Open(input.Files)
		if err != nil {
			writeExcelError(w, logger, err)
			return
		}
		defer closeAll()
		plan, err := excel.Preview(r.Context(), db, parts, newExcelChoices(input))
		if err != nil {
			writeExcelError(w, logger, err)
			return
		}
		writeJSON(w, http.StatusOK, newExcelPreview(plan))
	}
}

func handleImport(logger *slog.Logger, connection *database.Connection, folder *excel.Folder) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		var input contract.ExcelImportInput
		if err := decodeJSON(w, r, maxExcelInputBytes, &input); err != nil {
			writeInvalidRequest(w, err)
			return
		}
		parts, closeAll, err := folder.Open(input.Files)
		if err != nil {
			writeExcelError(w, logger, err)
			return
		}
		defer closeAll()
		// If the user closes the window meanwhile, it still ends.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), excelTimeout)
		defer cancel()
		result, err := excel.Import(ctx, db, parts, newExcelChoices(input.ExcelInput), input.Digest, func() error {
			return connection.BackUp(ctx, importBackup)
		})
		if err != nil {
			writeExcelError(w, logger, err)
			return
		}
		logger.Info("products imported", "request_id", requestID(w), "files", len(parts), "created", result.Created, "changed", result.Changed)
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
		IsExported: plan.IsExported, Rows: make([]contract.ExcelRow, len(plan.Rows)),
		NewCount: plan.Counts[excel.KindNew], ChangedCount: plan.Counts[excel.KindChanged],
		ProblemCount: plan.Counts[excel.KindProblem], QuestionCount: plan.Counts[excel.KindQuestion],
		SameCount: plan.SameCount, SameNameCount: plan.SameNameCount, OtherStockCount: plan.OtherStockCount,
		ChangedVariables: append([]string{}, plan.ChangedVariables...), Digest: plan.Digest,
	}
	for i, column := range plan.Columns {
		preview.Columns[i] = contract.ExcelColumn(column)
	}
	for field, column := range plan.Chosen {
		preview.Chosen[contract.ExcelField(field)] = column
	}
	for i, row := range plan.Rows {
		preview.Rows[i] = newExcelRow(row)
	}
	return preview
}

func newExcelRow(row excel.Row) contract.ExcelRow {
	response := contract.ExcelRow{
		File: row.File, Number: row.Number, Kind: contract.ExcelRowKind(row.Kind), After: contract.ExcelProduct(row.After),
		Warnings: make([]contract.ExcelWarning, len(row.Warnings)),
	}
	if row.Before != nil {
		response.Before = new(contract.ExcelProduct(*row.Before))
	}
	if problem := row.Problem; problem != nil {
		response.Problem = &contract.ExcelProblem{Code: contract.ExcelProblemCode(problem.Code), Text: problem.Text, File: problem.File, Row: problem.Row}
		if problem.FormulaCode != "" {
			response.Problem.FormulaCode = new(contract.FormulaErrorCode(problem.FormulaCode))
		}
	}
	for i, warning := range row.Warnings {
		response.Warnings[i] = contract.ExcelWarning{Code: contract.ExcelWarningCode(warning.Code), Text: warning.Text, Cents: warning.Cents}
	}
	return response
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
	case errors.Is(err, excel.ErrPartsDiffer):
		writeError(w, http.StatusUnprocessableEntity, contract.ErrorCodeExcelPartsDiffer, "The files do not have the same columns.")
	case errors.Is(err, excel.ErrGone):
		writeError(w, http.StatusGone, contract.ErrorCodeExcelGone, "The file has to be uploaded again.")
	default:
		writeDatabaseUnavailable(w, logger, err)
	}
}
