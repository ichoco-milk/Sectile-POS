package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"testing"

	"pos/internal/api/contract"
)

func createVariable(t *testing.T, handler http.Handler, name, formula string) {
	t.Helper()
	body := fmt.Sprintf(`{"name":%q,"definition":{"formula":%q}}`, name, formula)
	if response := send(handler, http.MethodPost, "/api/variables", body); response.Code != http.StatusCreated {
		t.Fatalf("create the variable: %s", response.Body)
	}
}

// startMerge writes in a PC the code of the one at an address, when both have data.
func startMerge(t *testing.T, pc, other http.Handler, otherAddress string) {
	t.Helper()
	response := send(pc, http.MethodPost, "/api/network/nearby", fmt.Sprintf(`{"address":%q}`, otherAddress))
	var found contract.NearbyDevice
	if err := json.Unmarshal(response.Body.Bytes(), &found); err != nil {
		t.Fatal(err)
	}
	checkResponse(t, send(pc, http.MethodPost, "/api/network/pairing", fmt.Sprintf(`{"deviceId":%q}`, found.ID)), http.StatusNoContent, "")
	request := getNetwork(t, other).PairingRequest
	if request == nil || request.IsMerging {
		t.Fatalf("got the request %+v, want one that waits for the code", request)
	}
	checkResponse(t, send(pc, http.MethodPost, "/api/network/pairing/code", fmt.Sprintf(`{"code":%q}`, request.Code)), http.StatusOK,
		`{"isLinked":false}`)
	if request = getNetwork(t, other).PairingRequest; request == nil || !request.IsMerging {
		t.Fatalf("got the request %+v, want one that waits for what the other PC decides", request)
	}
}

func TestMerge(t *testing.T) {
	first, address := newPC(t)
	second, _ := newPC(t)
	for i, pc := range []http.Handler{first, second} {
		createVariable(t, pc, "LAPICES", fmt.Sprintf("%d%%", 30+10*i))
		createVariable(t, pc, "GOMAS", fmt.Sprintf("%d%%", 50+10*i))
		createProduct(t, pc, `{"name":"Goma","price":{"costCents":10000,"formula":"LAPICES"},"quantity":{"kind":"count","amount":5}}`)
		createProduct(t, pc, fmt.Sprintf(`{"name":"Lapicera %d","barcode":"7891360612551","price":{"formula":"500"}}`, i+1))
	}
	createProduct(t, first, `{"name":"Regla","price":{"formula":"100"}}`)
	iva := getBody[contract.VariablesResponse](t, second, "/api/variables").Variables[1]
	checkResponse(t, send(second, http.MethodPut, "/api/variables/"+iva.ID, `{"definition":{"formula":"10.5%","isTax":true}}`), http.StatusNoContent, "")
	startMerge(t, second, first, address)

	const mergePath = "/api/network/merge"
	merge := getBody[contract.MergeResponse](t, second, mergePath)
	if merge.DeviceID != getNetwork(t, first).Devices[0].ID || merge.DeviceName == "" || len(merge.Variables) != 3 {
		t.Fatalf("got %+v, want three variables of the first PC and of this one", merge)
	}
	for _, conflict := range merge.Variables {
		variable, there := conflict.Variables[0], conflict.Sides[0]
		path := mergePath + "/variables/" + variable.ID
		switch variable.Name {
		case "IVA":
			decide(t, second, path+"/settle", contract.VariableDecision{Revision: conflict.Revision, Definition: &there.Definition.Version})
		case "LAPICES":
			decide(t, second, path+"/join", contract.VariableJoin{OtherID: conflict.Variables[1].ID, Revision: conflict.Revision})
		case "GOMAS":
			body := fmt.Sprintf(`{"revision":%q,"name":"GOMAS_2"}`, conflict.Variables[1].Revision)
			checkResponse(t, send(second, http.MethodPut, mergePath+"/variables/"+conflict.Variables[1].ID, body), http.StatusNoContent, "")
		}
	}
	merge.Variables = []contract.VariableConflict{}
	merge.OnlyThere, merge.Same, merge.Different, merge.HasUnitsInBoth = 1, 1, 1, true
	if got := getBody[contract.MergeResponse](t, second, mergePath); !reflect.DeepEqual(got, merge) {
		t.Errorf("got %+v, want %+v", got, merge)
	}
	if got := getBody[contract.ProductsResponse](t, second, "/api/products"); len(got.Products) != 2 {
		t.Errorf("before saying that they want to go on: got %+v, want only the products of this PC", got)
	}

	checkResponse(t, send(second, http.MethodPost, mergePath, `{"units":"both","details":"there"}`), http.StatusBadRequest,
		`{"error":{"code":"invalid_request","message":"the answer is not one of those that there are"}}`)
	checkResponse(t, send(second, http.MethodPost, mergePath, `{"units":"neither","details":"there"}`), http.StatusOK, `{"toReview":0}`)
	got := getBody[contract.ProductsResponse](t, second, "/api/products")
	names := map[string]int64{}
	for _, product := range got.Products {
		names[product.Name] = product.Quantity
	}
	if want := map[string]int64{"Goma": 10, "Lapicera 1": 0, "Regla": 0}; !reflect.DeepEqual(names, want) {
		t.Errorf("got the units %v, want %v", names, want)
	}
	if !getNetwork(t, second).IsJoined || !getNetwork(t, first).IsJoined {
		t.Error("the PCs are not in the same network")
	}
}

func TestMergeWithoutAnotherPC(t *testing.T) {
	pc, _ := newPC(t)
	const expired = `{"error":{"code":"code_expired","message":"the code can no longer be used"}}`
	for _, request := range []struct{ method, path, body string }{
		{http.MethodGet, "/api/network/merge", ""},
		{http.MethodPost, "/api/network/merge", `{"units":"neither","details":"neither"}`},
		{http.MethodPut, "/api/network/merge/variables/iva", `{"name":"IVA_2"}`},
		{http.MethodPost, "/api/network/merge/variables/iva/settle", `{}`},
		{http.MethodPost, "/api/network/merge/variables/iva/join", `{}`},
	} {
		checkResponse(t, send(pc, request.method, request.path, request.body), http.StatusConflict, expired)
	}
}
