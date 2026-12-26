package barcodes

import (
	"errors"
	"log/slog"
	"net/http"
	"reflect"
	"slices"
	"testing"
	"testing/synctest"
	"time"
)

const offersAnswer = `[
	{"productName": "Galletitas surtidas.", "link": "https://www.jumbo.com.ar/galletitas/p", "items": [{"ean": "7790040147720",
		"sellers": [{"commertialOffer": {"Price": 1, "IsAvailable": false}},
			{"commertialOffer": {"Price": 2450.5, "ListPrice": 234876, "IsAvailable": true}}]}]},
	{"productName": "Lápices", "link": "https://evil.test/p", "items": [{"ean": "70330946446",
		"sellers": [{"commertialOffer": {"Price": 900, "IsAvailable": true}}]}]},
	{"productName": "Sin stock", "items": [{"ean": "7790387000016", "sellers": [{"commertialOffer": {"Price": 0, "IsAvailable": true}}]}]},
	{"productName": "Queso por kilo", "items": [{"ean": "2000001015001", "sellers": [{"commertialOffer": {"Price": 5, "IsAvailable": true}}]}]}]`

func newTestFinder(web web) *Finder {
	return NewFinder(&http.Client{Transport: web}, slog.New(slog.DiscardHandler))
}

func TestListOffers(t *testing.T) {
	cookies := Offer{Name: "Galletitas surtidas", Barcode: barcode, PriceCents: 245_050, URL: "https://www.jumbo.com.ar/galletitas/p"}
	pencils := Offer{Name: "Lápices", Barcode: "0070330946446", PriceCents: 90_000}
	tests := []struct {
		name, store string
		query       Query
		wantRequest string
		want        []Offer
	}{
		{"a barcode", "Jumbo", Query{Barcode: barcode, Text: "ignored"}, "fq=alternateIds_Ean:7790040147720", []Offer{cookies}},
		{"a name", "Jumbo", Query{Text: " 50% de galletitas & más/té "}, "ft=50%20de%20galletitas%20m%C3%A1s%20t%C3%A9&_from=0&_to=9",
			[]Offer{cookies, pencils}},
		{"the median of the chains", "Precios Claros", Query{Barcode: barcode}, "",
			[]Offer{{Name: "GALLETITAS", Barcode: barcode, PriceCents: 520_800, ChainCount: 12}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			web := web{
				"www.jumbo.com.ar": func(w http.ResponseWriter, r *http.Request) {
					if r.URL.RawQuery != tt.wantRequest {
						t.Errorf("asked for %s, want %s", r.URL.RawQuery, tt.wantRequest)
					}
					answering(offersAnswer)(w, r)
				},
				barrasAR: answering(`{"description": "GALLETITAS", "reference_price": {"median": 5208, "min": 1}, "chains": 12}`),
			}
			got, err := newTestFinder(web).ListOffers(t.Context(), tt.store, tt.query)
			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %+v, %v; want %+v", got, err, tt.want)
			}
		})
	}
}

func TestListOffersDoesNotAskForWhatNoStoreKnows(t *testing.T) {
	finder := newTestFinder(web{"www.jumbo.com.ar": notExpected(t), barrasAR: notExpected(t)})
	for _, query := range []Query{{}, {Text: " %/ "}, {Barcode: "LAP-001"}, {Barcode: "2000001015001"}} {
		if got, err := finder.ListOffers(t.Context(), "Jumbo", query); err != nil || len(got) > 0 {
			t.Errorf("%+v gives %+v, %v; want nothing", query, got, err)
		}
	}
	if got, err := finder.ListOffers(t.Context(), "Precios Claros", Query{Text: "yerba"}); err != nil || len(got) > 0 {
		t.Errorf("got %+v, %v; want nothing", got, err)
	}
}

func TestListOffersTellsWhyThereAreNone(t *testing.T) {
	finder := newTestFinder(web{"www.jumbo.com.ar": failing})
	if _, err := finder.ListOffers(t.Context(), "Jumbo", Query{Barcode: barcode}); !errors.Is(err, ErrUnreachable) {
		t.Errorf("err = %v, want ErrUnreachable", err)
	}
	if _, err := finder.ListOffers(t.Context(), "Otro", Query{Barcode: barcode}); !errors.Is(err, ErrUnknownStore) {
		t.Errorf("err = %v, want ErrUnknownStore", err)
	}
}

func TestListPending(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		web := newWeb()
		after := func(wait time.Duration) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) { time.Sleep(wait); answering("[]")(w, r) }
		}
		web["www.carrefour.com.ar"], web["www.jumbo.com.ar"] = after(2*time.Second), after(time.Second)
		web[barrasAR] = after(time.Second)
		web["www.masonline.com.ar"] = answering(storeAnswer)
		web["photos.test"] = after(time.Second)
		finder := newTestFinder(web)
		check := func(want ...string) {
			t.Helper()
			synctest.Wait()
			if got := finder.ListPending(barcode); !slices.Equal(got, want) {
				t.Errorf("pending = %v, want %v", got, want)
			}
		}
		check()
		go func() { _, _ = finder.Find(t.Context(), barcode) }()
		check("Carrefour", "Jumbo")
		time.Sleep(1500 * time.Millisecond)
		check("Carrefour")
		time.Sleep(time.Second)
		// The photo.
		check("ChangoMás")
		time.Sleep(time.Second)
		check("Precios Claros")
		time.Sleep(time.Second)
		check()
		if len(finder.pending) > 0 {
			t.Errorf("it still has %v", finder.pending)
		}
	})
}
