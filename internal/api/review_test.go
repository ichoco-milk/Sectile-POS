package api

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"pos/internal/api/contract"
	"pos/internal/database"
	"pos/internal/replication"
)

// reviewer is a PC whose data is copied to another one without a network.
type reviewer struct {
	http.Handler
	*sql.DB
}

// newReviewer returns a PC with that ID.
func newReviewer(t *testing.T, id string) reviewer {
	t.Helper()
	connection := database.NewConnection(filepath.Join(t.TempDir(), "pos.db"), id)
	t.Cleanup(func() { connection.Close() })
	db, err := connection.Get(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return reviewer{NewHandler(Dependencies{Logger: discardLogger, Database: connection}), db}
}

// copyTo gives everything that the PC has to another one.
func (r reviewer) copyTo(t *testing.T, other reviewer) {
	t.Helper()
	batch, _, err := replication.Next(t.Context(), r.DB, replication.Progress{}, 0)
	if err == nil {
		_, err = replication.Receive(t.Context(), other.DB, batch)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func getReview(t *testing.T, handler http.Handler) contract.ReviewResponse {
	t.Helper()
	return getBody[contract.ReviewResponse](t, handler, "/api/review")
}

// decide sends a decision that has to be accepted.
func decide(t *testing.T, handler http.Handler, path string, decision any) {
	t.Helper()
	checkResponse(t, send(handler, http.MethodPost, path, toJSON(t, decision)), http.StatusNoContent, "")
}

func TestReviewOfProducts(t *testing.T) {
	a, b := newReviewer(t, "a"), newReviewer(t, "b")
	checkResponse(t, send(a, http.MethodGet, "/api/review", ""), http.StatusOK, `{"variables":[],"products":[],"hasMore":false}`)

	const png = `"image":"iVBORw0KGgo="`
	createProduct(t, a, `{"name":"Goma","barcode":"A-1","price":{"costCents":10000,"formula":"30%"},"quantity":{"kind":"count","amount":10}}`)
	// So that it is the last one also by the clock.
	time.Sleep(2 * time.Millisecond)
	inB := createProduct(t, b, `{"name":"Goma blanca","barcode":"A-1","price":{"formula":"200"},"quantity":{"kind":"count","amount":8},`+png+`}`)
	b.copyTo(t, a)

	review := getReview(t, a)
	if len(review.Products) != 1 || len(review.Products[0].Products) != 2 || len(review.Products[0].Sides) != 2 {
		t.Fatalf("got %+v, want one pair of products", review)
	}
	conflict := review.Products[0]
	first, second := conflict.Sides[0], conflict.Sides[1]
	if conflict.Products[0].ID == inB {
		t.Fatalf("got the newest product first: %+v", conflict.Products)
	}
	if first.DeviceID != "a" || first.Name.Value != "Goma" || first.Name.IsDefault || first.Name.Version == "" ||
		*first.Price.Value.PriceCents != 13000 || first.Quantity.Value != 10 || first.Quantity.IsDefault || first.Barcode != nil {
		t.Errorf("got the first side %+v", first)
	}
	if second.DeviceID != "b" || !second.Name.IsDefault || second.Quantity.Value != 8 || second.IsDeleted != nil {
		t.Errorf("got the second side %+v", second)
	}
	// Only one of them has a photo, so there is nothing to choose.
	if first.ImageURL != nil || second.ImageURL != nil {
		t.Errorf("got the photos %+v and %+v", first.ImageURL, second.ImageURL)
	}

	path := "/api/products/" + conflict.Products[0].ID
	decision := contract.ProductJoin{OtherID: inB, ProductDecision: contract.ProductDecision{
		Revision: conflict.Revision, Name: &first.Name.Version, Quantity: new(int64(18)),
	}}
	decide(t, a, path+"/join", decision)
	joined := getBody[contract.ProductToChange](t, a, "/api/products/"+inB)
	if joined.Name != "Goma" || joined.Formula != "200" || joined.Quantity != 18 {
		t.Errorf("got %+v", joined.Product)
	}
	if review := getReview(t, a); len(review.Products) != 0 {
		t.Errorf("got %+v, want nothing to review", review)
	}
	const settled = `{"error":{"code":"already_settled","message":"Somebody else already decided about it."}}`
	checkResponse(t, send(a, http.MethodPost, path+"/join", toJSON(t, decision)), http.StatusConflict, settled)
	checkResponse(t, send(a, http.MethodPost, path+"/distinct", toJSON(t, contract.ProductDistinction{OtherID: inB})), http.StatusConflict, settled)

	// Both change it again without seeing each other.
	a.copyTo(t, b)
	for i, pc := range []reviewer{a, b} {
		current := getBody[contract.ProductToChange](t, pc, "/api/products/"+inB)
		checkResponse(t, send(pc, http.MethodPut, "/api/products/"+inB, fmt.Sprintf(`{"revision":%q,"name":"Goma %d"}`, current.Revision, i+1)),
			http.StatusNoContent, "")
	}
	b.copyTo(t, a)
	conflict = getReview(t, a).Products[0]
	last := conflict.Sides[len(conflict.Sides)-1]
	if len(conflict.Products) != 1 || len(conflict.Sides) != 2 || last.Name == nil || last.Quantity != nil {
		t.Fatalf("got %+v, want two names", conflict)
	}
	path = "/api/products/" + conflict.Products[0].ID + "/settle"
	decide(t, a, path, contract.ProductDecision{Revision: conflict.Revision, Name: &last.Name.Version})
	if got := getBody[contract.ProductToChange](t, a, "/api/products/"+inB); got.Name != last.Name.Value {
		t.Errorf("got the name %q, want %q", got.Name, last.Name.Value)
	}
	checkResponse(t, send(a, http.MethodPost, path, toJSON(t, contract.ProductDecision{Revision: conflict.Revision, Name: new("x")})),
		http.StatusBadRequest, `{"error":{"code":"invalid_request","message":"invalid product: \"x\" does not name an event"}}`)
}

func TestReviewOfProductsThatAreNotTheSame(t *testing.T) {
	a, b := newReviewer(t, "a"), newReviewer(t, "b")
	for _, pc := range []reviewer{a, b} {
		createProduct(t, pc, `{"name":"Goma","price":{"formula":"200"}}`)
	}
	b.copyTo(t, a)
	conflict := getReview(t, a).Products[0]
	decide(t, a, "/api/products/"+conflict.Products[0].ID+"/distinct", contract.ProductDistinction{OtherID: conflict.Products[1].ID})
	if review := getReview(t, a); len(review.Products) != 0 {
		t.Errorf("got %+v, want nothing to review", review)
	}
}

func TestSeparateProducts(t *testing.T) {
	a, b := newReviewer(t, "a"), newReviewer(t, "b")
	inA := createProduct(t, a, `{"name":"Goma","price":{"formula":"100"},"quantity":{"kind":"count","amount":10}}`)
	time.Sleep(2 * time.Millisecond)
	createProduct(t, b, `{"name":"Goma","barcode":"B-1","price":{"formula":"200"},"quantity":{"kind":"count","amount":8}}`)
	b.copyTo(t, a)
	path := "/api/products/" + inA
	if product := getBody[contract.ProductToChange](t, a, path); product.CanSeparate {
		t.Error("it can be separated before it is joined")
	}
	conflict := getReview(t, a).Products[0]
	decide(t, a, path+"/join", contract.ProductJoin{
		OtherID:         conflict.Products[1].ID,
		ProductDecision: contract.ProductDecision{Revision: conflict.Revision, Price: &conflict.Sides[0].Price.Version},
	})
	if product := getBody[contract.ProductToChange](t, a, path); !product.CanSeparate || product.Barcode != "B-1" {
		t.Errorf("got %+v, want one that can be separated", product)
	}

	response := getBody[contract.SeparationsResponse](t, a, path+"/separations")
	if len(response.Separations) != 2 {
		t.Fatalf("got %+v, want two ways", response)
	}
	way := response.Separations[0]
	if way.Kept.Quantity != 18 || way.Kept.Barcode != "" || *way.Kept.PriceCents != 100_00 ||
		way.Separated.Barcode != "B-1" || *way.Separated.PriceCents != 200_00 || way.Separated.ID != "" {
		t.Errorf("got %+v, want the barcode and the price of each one", way)
	}
	input := contract.SeparationInput{Revision: response.Revision, RecordID: way.RecordID, KeptQuantity: -1}
	checkResponse(t, send(a, http.MethodPost, path+"/separate", toJSON(t, input)), http.StatusBadRequest,
		`{"error":{"code":"invalid_request","message":"separate product `+inA+`: invalid product: the quantity must be between 0 and 1000000000"}}`)
	input.KeptQuantity, input.SeparatedQuantity = 7, 11
	created := send(a, http.MethodPost, path+"/separate", toJSON(t, input))
	if created.Code != http.StatusCreated {
		t.Fatalf("separate them: %d %s", created.Code, created.Body)
	}
	var separated contract.ProductCreatedResponse
	if err := json.Unmarshal(created.Body.Bytes(), &separated); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]int64{inA: 7, separated.ID: 11} {
		if product := getBody[contract.ProductToChange](t, a, "/api/products/"+id); product.Quantity != want || product.CanSeparate {
			t.Errorf("got %+v, want %d units of one that cannot be separated", product, want)
		}
	}
	if review := getReview(t, a); len(review.Products) != 0 {
		t.Errorf("got %+v, want nothing to review", review)
	}
	if again := getBody[contract.SeparationsResponse](t, a, path+"/separations"); len(again.Separations) != 0 {
		t.Errorf("got %+v, want nothing to separate", again)
	}
	checkResponse(t, send(a, http.MethodPost, path+"/separate", toJSON(t, input)), http.StatusConflict,
		`{"error":{"code":"already_settled","message":"Somebody else already decided about it."}}`)
	checkResponse(t, send(a, http.MethodGet, "/api/products/x/separations", ""), http.StatusNotFound,
		`{"error":{"code":"not_found","message":"The product does not exist."}}`)
}

func TestReviewOfVariables(t *testing.T) {
	a, b := newReviewer(t, "a"), newReviewer(t, "b")
	for i, pc := range []reviewer{a, b} {
		body := fmt.Sprintf(`{"name":"LAPICES","definition":{"formula":"%d%%"}}`, 30+10*i)
		if response := send(pc, http.MethodPost, "/api/variables", body); response.Code != http.StatusCreated {
			t.Fatalf("create the variable: %s", response.Body)
		}
	}
	b.copyTo(t, a)
	conflict := getReview(t, a).Variables[0]
	kept, other := conflict.Variables[0], conflict.Variables[1]
	if conflict.Sides[0].Definition.Value != kept.VariableDefinition || conflict.Sides[1].Definition.Value != other.VariableDefinition {
		t.Errorf("got the sides %+v of %+v", conflict.Sides, conflict.Variables)
	}
	decide(t, a, "/api/variables/"+kept.ID+"/join", contract.VariableJoin{OtherID: other.ID, Revision: conflict.Revision})

	// Both change it without seeing each other.
	a.copyTo(t, b)
	for i, pc := range []reviewer{a, b} {
		current := getBody[contract.VariablesResponse](t, pc, "/api/variables").Variables[1]
		body := fmt.Sprintf(`{"revision":%q,"definition":{"formula":"%d%%"}}`, current.Revision, 50+10*i)
		checkResponse(t, send(pc, http.MethodPut, "/api/variables/"+other.ID, body), http.StatusNoContent, "")
	}
	b.copyTo(t, a)
	conflict = getReview(t, a).Variables[0]
	chosen := conflict.Sides[1].Definition
	if len(conflict.Variables) != 1 || chosen == nil || chosen.Version == "" || chosen.IsDefault == conflict.Sides[0].Definition.IsDefault {
		t.Fatalf("got %+v, want two definitions", conflict)
	}
	path := "/api/variables/" + kept.ID + "/settle"
	decide(t, a, path, contract.VariableDecision{Revision: conflict.Revision, Definition: &chosen.Version})
	if got := getBody[contract.VariablesResponse](t, a, "/api/variables").Variables; len(got) != 2 || got[1].VariableDefinition != chosen.Value {
		t.Errorf("got %+v, want %+v", got, chosen.Value)
	}
	checkResponse(t, send(a, http.MethodPost, path, `{"revision":"{}"}`), http.StatusBadRequest,
		`{"error":{"code":"invalid_request","message":"settle variable `+kept.ID+`: nothing was chosen"}}`)
	checkResponse(t, send(a, http.MethodPost, path, `{"revision":"{}","name":"x"}`), http.StatusBadRequest,
		`{"error":{"code":"invalid_request","message":"the revision cannot be read: \"x\" does not name an event"}}`)
}
