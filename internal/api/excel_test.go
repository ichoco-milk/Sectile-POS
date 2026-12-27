package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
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
	input := contract.ExcelInput{File: file}
	seen := preview(t, second, input)
	if seen.NewCount != 2 || seen.ProblemCount != 0 || !seen.IsExported || seen.Sheet != "Productos" || len(seen.Rows) != 2 {
		t.Errorf("preview = %+v", seen)
	}
	if got, want := encode(t, seen.Rows[0]), `{"number":2,"kind":"new","before":null,"after":{"name":"Pan","barcode":"","costCents":null,`+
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
	input := contract.ExcelInput{File: exportProducts(t, handler), SameNames: new(contract.ExcelSameNamesCreate)}
	// With these columns, it is as if another program had made it.
	input.Columns = map[contract.ExcelField]int{contract.ExcelFieldName: 1, contract.ExcelFieldPrice: 2}
	if seen := preview(t, handler, input); seen.ProblemCount+seen.NewCount+seen.ChangedCount != 1 {
		t.Errorf("preview = %+v", seen)
	}

	other := newDatabaseHandler(t, filepath.Join(t.TempDir(), "pos.db"))
	createProduct(t, other, `{"name":"Pan","price":{"formula":"900"}}`)
	input = contract.ExcelInput{File: exportProducts(t, other)}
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
	file := exportProducts(t, handler)
	tests := map[string]struct {
		input contract.ExcelInput
		code  contract.ErrorCode
	}{
		"csv":           {contract.ExcelInput{File: []byte("Nombre;Precio")}, contract.ErrorCodeExcelInvalid},
		"xls":           {contract.ExcelInput{File: []byte("\xD0\xCF\x11\xE0\xA1\xB1\x1A\xE1 more")}, contract.ErrorCodeExcelOld},
		"too large":     {contract.ExcelInput{File: make([]byte, maxExcelBytes)}, contract.ErrorCodeExcelTooLarge},
		"other sheet":   {contract.ExcelInput{File: file, Sheet: "Hoja 9"}, contract.ErrorCodeInvalidRequest},
		"other answer":  {contract.ExcelInput{File: file, SameNames: new(contract.ExcelSameNames("all"))}, contract.ErrorCodeInvalidRequest},
		"other field":   {contract.ExcelInput{File: file, Columns: map[contract.ExcelField]int{"color": 1}}, contract.ErrorCodeInvalidRequest},
		"one column":    {contract.ExcelInput{File: file, Columns: map[contract.ExcelField]int{"name": 1, "cost": 1}}, contract.ErrorCodeInvalidRequest},
		"column before": {contract.ExcelInput{File: file, Columns: map[contract.ExcelField]int{"name": -1}}, contract.ErrorCodeInvalidRequest},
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
