package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"path/filepath"
	"testing"

	"pos/internal/api/contract"
)

func TestVariableLifecycle(t *testing.T) {
	handler := newDatabaseHandler(t, filepath.Join(t.TempDir(), "pos.db"))
	list := func() []contract.Variable {
		t.Helper()
		var body contract.VariablesResponse
		response := send(handler, http.MethodGet, "/api/variables", "")
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || response.Code != http.StatusOK {
			t.Fatalf("list: status %d, err %v", response.Code, err)
		}
		return body.Variables
	}
	if got := list(); len(got) != 1 || got[0].Name != "IVA" || got[0].Formula != "21%" || !got[0].IsTax {
		t.Errorf("a new database has %+v, want only IVA", got)
	}

	created := send(handler, http.MethodPost, "/api/variables", `{"name":"lapices","definition":{"formula":"iva + 1500","isTax":true}}`)
	var body contract.VariableCreatedResponse
	if err := json.Unmarshal(created.Body.Bytes(), &body); err != nil || created.Code != http.StatusCreated {
		t.Fatalf("create: status %d, err %v", created.Code, err)
	}
	want := contract.Variable{ID: body.ID, Name: "LAPICES", VariableDefinition: contract.VariableDefinition{Formula: "IVA + 1500", IsTax: true}}
	got := list()
	revision := got[len(got)-1].Revision
	want.Revision = revision
	if len(got) != 2 || got[1] != want || revision == "" {
		t.Errorf("got %+v, want IVA and %+v", got, want)
	}

	path := "/api/variables/" + body.ID
	checkResponse(t, send(handler, http.MethodPost, "/api/variables", `{"name":"lapices","definition":{"formula":"1"}}`),
		http.StatusConflict, `{"error":{"code":"name_taken","message":"Another variable has that name."}}`)
	checkResponse(t, send(handler, http.MethodPut, path, `{"definition":{"formula":"LAPICES + 1"}}`),
		http.StatusConflict, `{"error":{"code":"variable_cycle","message":"The variable would lead back to itself."}}`)
	checkResponse(t, send(handler, http.MethodPut, path, fmt.Sprintf(`{"revision":%q,"name":"GOMAS"}`, revision)), http.StatusNoContent, "")
	if got := list(); got[0].Name != "GOMAS" || got[0].Formula != "IVA + 1500" || got[0].Revision == revision {
		t.Errorf("got %+v, want only its name changed", got[0])
	}
	checkResponse(t, send(handler, http.MethodPut, path, `{"revision":"x","name":"GOMAS"}`), http.StatusBadRequest,
		`{"error":{"code":"invalid_request","message":"update variable `+body.ID+`: the revision cannot be read: invalid character 'x' looking for beginning of value"}}`)
	for _, attempt := range []string{"first", "repeated"} {
		t.Run(attempt+" delete", func(t *testing.T) {
			checkResponse(t, send(handler, http.MethodDelete, path, ""), http.StatusNoContent, "")
		})
	}
	checkResponse(t, send(handler, http.MethodPut, path, `{"name":"GOMAS"}`),
		http.StatusNotFound, `{"error":{"code":"not_found","message":"The variable does not exist."}}`)
}

func TestAnalyzeFormulas(t *testing.T) {
	handler := newDatabaseHandler(t, filepath.Join(t.TempDir(), "pos.db"))
	tests := []struct{ name, path, text, want string }{
		{"price", "/api/formulas/price?costCents=100000", "10%+iva",
			`{"tokens":[{"text":"10%","kind":"percent","value":""},{"text":"+","kind":"operator","value":""},` +
				`{"text":"iva","kind":"variable","value":"21%"}],"expanded":"10% + 21%","calculation":{"costCents":100000,"steps":[` +
				`{"name":"","percent":"10%","baseCents":100000,"cents":10000},{"name":"IVA","percent":"21%","baseCents":110000,"cents":23100}],"priceCents":133100,"taxCents":23100},"error":null}`},
		{"mistake", "/api/formulas/price?", "1+X",
			`{"tokens":[{"text":"1","kind":"amount","value":""},{"text":"+","kind":"operator","value":""},` +
				`{"text":"X","kind":"unknown","value":""}],"expanded":"","calculation":null,"error":{"code":"unknown_variable","text":"X"}}`},
		{"variable", "/api/formulas/variable?", "IVA",
			`{"tokens":[{"text":"IVA","kind":"variable","value":"21%"}],"expanded":"21%","calculation":null,"error":null}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := send(handler, http.MethodGet, tt.path+"&text="+url.QueryEscape(tt.text), "")
			checkResponse(t, response, http.StatusOK, tt.want)
		})
	}
}
