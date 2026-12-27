package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"pos/internal/api/contract"
)

func exportProducts(t *testing.T, handler http.Handler) []byte {
	t.Helper()
	response := send(handler, http.MethodGet, "/api/excel/products", "")
	if response.Code != http.StatusOK || response.Header().Get("Content-Type") != excelContentType {
		t.Fatalf("status = %d, body = %.200s", response.Code, response.Body)
	}
	return response.Body.Bytes()
}

func upload(t *testing.T, handler http.Handler, content []byte) []string {
	t.Helper()
	response := sendFile(handler, uploadContentType, content)
	var body contract.ExcelUploadResponse
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || response.Code != http.StatusCreated {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body)
	}
	var ids []string
	for _, file := range body.Files {
		ids = append(ids, file.ID)
	}
	return ids
}

func sendFile(handler http.Handler, contentType string, content []byte) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/api/excel/uploads?name=lista.xlsx", bytes.NewReader(content))
	request.Header.Set("Content-Type", contentType)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	return response
}

func encode(t *testing.T, value any) string {
	t.Helper()
	text, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

func preview(t *testing.T, handler http.Handler, input contract.ExcelInput) contract.ExcelPreview {
	t.Helper()
	response := send(handler, http.MethodPost, "/api/excel/products/preview", encode(t, input))
	var body contract.ExcelPreview
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || response.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", response.Code, response.Body)
	}
	return body
}

func TestImportsInAnotherShopWhatOneExports(t *testing.T) {
	first := newDatabaseHandler(t, filepath.Join(t.TempDir(), "pos.db"))
	for _, body := range []string{
		`{"name":"Yerba","barcode":"7790387000016","price":{"costCents":100000,"formula":"30%"},"quantity":{"kind":"count","amount":5}}`,
		`{"name":"Pan","price":{"formula":"800"}}`,
	} {
		createProduct(t, first, body)
	}
	file := exportProducts(t, first)

	dir := t.TempDir()
	second := newDatabaseHandler(t, filepath.Join(dir, "pos.db"))
	input := contract.ExcelInput{Files: upload(t, second, file)}
	seen := preview(t, second, input)
	if seen.NewCount != 2 || seen.ProblemCount != 0 || !seen.IsExported || seen.Sheet != "Productos" || len(seen.Rows) != 2 {
		t.Errorf("preview = %+v", seen)
	}
	if got, want := encode(t, seen.Rows[0]), `{"file":0,"number":2,"kind":"new","before":null,"after":{"name":"Pan","barcode":"","costCents":null,`+
		`"formula":"800","priceCents":80000,"quantity":0},"problem":null,"warnings":[]}`; got != want {
		t.Errorf("row = %s, want %s", got, want)
	}

	const path = "/api/excel/products/import"
	stale := encode(t, contract.ExcelImportInput{ExcelInput: input, Digest: "another"})
	if response := send(second, http.MethodPost, path, stale); response.Code != http.StatusConflict {
		t.Errorf("status = %d, body = %s", response.Code, response.Body)
	}
	right := encode(t, contract.ExcelImportInput{ExcelInput: input, Digest: seen.Digest})
	checkResponse(t, send(second, http.MethodPost, path, right), http.StatusOK, `{"created":2,"changed":0}`)
	copies, err := filepath.Glob(filepath.Join(dir, "backups", "pos-before-import-*.db"))
	if err != nil || len(copies) != 1 {
		t.Errorf("copies = %v, err = %v, want one", copies, err)
	}
	// Now all of them are there.
	if again := preview(t, second, input); again.SameCount != 1 || again.QuestionCount != 1 || again.Rows[0].Before == nil {
		t.Errorf("preview = %+v", again)
	}
	answered := input
	answered.SameNames = new(contract.ExcelSameNamesUpdate)
	if again := preview(t, second, answered); again.SameCount != 2 || again.SameNameCount != 1 || len(again.Rows) != 0 {
		t.Errorf("preview = %+v", again)
	}
}

func TestAnImportWithoutACopyChangesNothing(t *testing.T) {
	dir := t.TempDir()
	handler := newDatabaseHandler(t, filepath.Join(dir, "pos.db"))
	createProduct(t, handler, `{"name":"Yerba","price":{"formula":"800"}}`)
	input := contract.ExcelInput{Files: upload(t, handler, exportProducts(t, handler)), SameNames: new(contract.ExcelSameNamesCreate)}
	// With these columns, it is as if another program had made it.
	input.Columns = map[contract.ExcelField]int{contract.ExcelFieldName: 1, contract.ExcelFieldPrice: 2}
	if seen := preview(t, handler, input); seen.ProblemCount+seen.NewCount+seen.ChangedCount != 1 {
		t.Errorf("preview = %+v", seen)
	}

	other := newDatabaseHandler(t, filepath.Join(t.TempDir(), "pos.db"))
	createProduct(t, other, `{"name":"Pan","price":{"formula":"900"}}`)
	input = contract.ExcelInput{Files: upload(t, handler, exportProducts(t, other))}
	seen := preview(t, handler, input)
	// A file in the place of the folder.
	if err := os.WriteFile(filepath.Join(dir, "backups"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	body := encode(t, contract.ExcelImportInput{ExcelInput: input, Digest: seen.Digest})
	if response := send(handler, http.MethodPost, "/api/excel/products/import", body); response.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d, body = %s", response.Code, response.Body)
	}
	if again := preview(t, handler, input); again.NewCount != 1 {
		t.Errorf("preview = %+v", again)
	}
}

func TestSaysWhatIsWrongWithAFileOfExcel(t *testing.T) {
	handler := newDatabaseHandler(t, filepath.Join(t.TempDir(), "pos.db"))
	file := upload(t, handler, exportProducts(t, handler))
	foreign := contract.ExcelInput{Files: slices.Concat(file, upload(t, handler, []byte("Nombre;Precio")))}
	tests := map[string]struct {
		input contract.ExcelInput
		code  contract.ErrorCode
	}{
		"csv":           {contract.ExcelInput{Files: upload(t, handler, []byte("Nombre;Precio"))}, contract.ErrorCodeExcelInvalid},
		"csv as a part": {foreign, contract.ErrorCodeExcelInvalid},
		"xls":           {contract.ExcelInput{Files: upload(t, handler, []byte("\xD0\xCF\x11\xE0\xA1\xB1\x1A\xE1 more"))}, contract.ErrorCodeExcelOld},
		"no file":       {contract.ExcelInput{}, contract.ErrorCodeInvalidRequest},
		"a path":        {contract.ExcelInput{Files: []string{"../pos.db"}}, contract.ErrorCodeExcelGone},
		"other sheet":   {contract.ExcelInput{Files: file, Sheet: "Hoja 9"}, contract.ErrorCodeInvalidRequest},
		"other answer":  {contract.ExcelInput{Files: file, SameNames: new(contract.ExcelSameNames("all"))}, contract.ErrorCodeInvalidRequest},
		"other field":   {contract.ExcelInput{Files: file, Columns: map[contract.ExcelField]int{"color": 1}}, contract.ErrorCodeInvalidRequest},
		"one column":    {contract.ExcelInput{Files: file, Columns: map[contract.ExcelField]int{"name": 1, "cost": 1}}, contract.ErrorCodeInvalidRequest},
		"column before": {contract.ExcelInput{Files: file, Columns: map[contract.ExcelField]int{"name": -1}}, contract.ErrorCodeInvalidRequest},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			response := send(handler, http.MethodPost, "/api/excel/products/preview", encode(t, tt.input))
			if want := `{"error":{"code":"` + string(tt.code) + `"`; !strings.HasPrefix(response.Body.String(), want) {
				t.Errorf("status = %d, body = %s, want %s", response.Code, response.Body, want)
			}
		})
	}
}

func TestUploads(t *testing.T) {
	dir := t.TempDir()
	handler := newDatabaseHandler(t, filepath.Join(dir, "pos.db"))
	if response := sendFile(handler, "text/plain", []byte("a")); response.Code != http.StatusBadRequest {
		t.Errorf("status = %d, body = %s, want it refused as from another website", response.Code, response.Body)
	}
	if response := sendFile(handler, uploadContentType, make([]byte, maxUploadBytes+1)); !strings.Contains(response.Body.String(), string(contract.ErrorCodeExcelTooLarge)) {
		t.Errorf("status = %d, body = %s", response.Code, response.Body)
	}
	ids := upload(t, handler, exportProducts(t, handler))
	send(handler, http.MethodDelete, "/api/excel/uploads/"+ids[0], "")
	response := send(handler, http.MethodPost, "/api/excel/products/preview", encode(t, contract.ExcelInput{Files: ids}))
	if response.Code != http.StatusGone {
		t.Errorf("status = %d, body = %s", response.Code, response.Body)
	}
	if left, err := os.ReadDir(filepath.Join(dir, "excel")); err != nil || len(left) != 0 {
		t.Errorf("left = %v, err = %v, want nothing", left, err)
	}
}

func TestWhatIsExportedInPartsIsImportedAtOnce(t *testing.T) {
	first := newDatabaseHandler(t, filepath.Join(t.TempDir(), "pos.db"))
	for i := range 101 {
		createProduct(t, first, fmt.Sprintf(`{"name":"P%03d","price":{"formula":"800"}}`, i))
	}
	response := send(first, http.MethodGet, "/api/excel/products?rowsPerFile=100", "")
	if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "application/zip" {
		t.Fatalf("status = %d, body = %.200s", response.Code, response.Body)
	}
	second := newDatabaseHandler(t, filepath.Join(t.TempDir(), "pos.db"))
	ids := upload(t, second, response.Body.Bytes())
	if seen := preview(t, second, contract.ExcelInput{Files: ids}); len(ids) != 2 || seen.NewCount != 101 || seen.ProblemCount != 0 {
		t.Errorf("%d files, preview = %+v", len(ids), seen)
	}
	for _, query := range []string{"rowsPerFile=1", "rowsPerFile=many", "byMonth=true"} {
		if response := send(first, http.MethodGet, "/api/excel/products?"+query, ""); response.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d", query, response.Code)
		}
	}
}

func TestExportsTheSalesOfSomeDays(t *testing.T) {
	handler := newDatabaseHandler(t, filepath.Join(t.TempDir(), "pos.db"))
	response := send(handler, http.MethodGet, "/api/excel/sales?first=2026-12-01&last=2026-12-31", "")
	if response.Code != http.StatusOK || !strings.HasPrefix(response.Body.String(), "PK") {
		t.Errorf("status = %d, body = %.200s", response.Code, response.Body)
	}
	for _, query := range []string{"", "?first=2026-12-31&last=2026-12-01", "?first=ayer&last=hoy"} {
		if response := send(handler, http.MethodGet, "/api/excel/sales"+query, ""); response.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, body = %.200s", query, response.Code, response.Body)
		}
	}
}
