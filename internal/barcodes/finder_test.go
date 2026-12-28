package barcodes

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

const (
	barcode       = "7790040147720"
	openFoodFacts = "world.openfoodfacts.org"
	barrasAR      = "barras-ar.vercel.app"
	jpeg          = "\xFF\xD8\xFF fake photo"
)

var storeHosts = []string{
	"www.carrefour.com.ar", "diaonline.supermercadosdia.com.ar", "www.masonline.com.ar", "www.jumbo.com.ar",
}

// web answers instead of the internet, by host. Those that it lacks cannot be reached.
type web map[string]http.HandlerFunc

func (w web) RoundTrip(request *http.Request) (*http.Response, error) {
	handler, ok := w[request.URL.Host]
	if !ok {
		return nil, errors.New("no such host")
	}
	recorder := httptest.NewRecorder()
	handler(recorder, request)
	if err := request.Context().Err(); err != nil {
		return nil, err
	}
	return recorder.Result(), nil
}

// newWeb returns a web where every site answers that it does not know the barcode.
func newWeb() web {
	unknown := web{openFoodFacts: http.NotFound, barrasAR: http.NotFound}
	for _, store := range storeHosts {
		unknown[store] = answering("[]")
	}
	return unknown
}

func answering(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) }
}

func hanging(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }

func failing(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTooManyRequests) }

func notExpected(t *testing.T) http.HandlerFunc {
	return func(_ http.ResponseWriter, r *http.Request) { t.Errorf("unexpected request to %s", r.URL) }
}

func find(t *testing.T, web web, barcode string) (Match, error) {
	t.Helper()
	return NewFinder(&http.Client{Transport: web}, slog.New(slog.DiscardHandler)).Find(t.Context(), barcode)
}

func checkMatch(t *testing.T, web web, wantName, wantNameSource, wantImageSource string) {
	t.Helper()
	web = maps.Clone(web) // What it does not wait for may still be asking when the test changes the web.
	match, err := find(t, web, barcode)
	if err != nil {
		t.Fatal(err)
	}
	if match.Name != wantName || match.NameSource != wantNameSource {
		t.Errorf("name = %q of %q, want %q of %q", match.Name, match.NameSource, wantName, wantNameSource)
	}
	if match.ImageSource != wantImageSource || (match.Image != nil) != (wantImageSource != "") {
		t.Errorf("%d bytes of photo of %q, want those of %q", len(match.Image), match.ImageSource, wantImageSource)
	}
}

const (
	storeAnswer = `[{"productName": " Galletitas  surtidas Bagley 400 g. ", "brand": "Bagley", "items": [
		{"ean": "7790040147737", "images": [{"imageUrl": "https://photos.test/other.jpg"}]},
		{"ean": "7790040147720", "images": [{"imageUrl": "https://photos.test/arquivos/ids/123/surtido.jpg?v=1"}]}]}]`
	storeAnswerWithoutPhoto = `[{"productName": "Galletitas", "items": [{"ean": "7790040147720", "images": []}]}]`
	factsAnswer             = `{"status": "success", "product": {"product_name": "Biscuits", "product_name_es": "Surtido",
		"brands": "Bagley,Arcor", "quantity": "400 g", "image_front_url": "https://photos.test/facts.jpg"}}`
	barrasAnswer = `{"ean": "7790040147720", "description": "GALLETITAS SURTIDO BAGLEY", "brand": "BAGLEY"}`
)

func TestFindStopsAtTheFirstRoundThatCompletesIt(t *testing.T) {
	web := newWeb()
	web["www.masonline.com.ar"] = answering(storeAnswer)
	web["photos.test"] = func(w http.ResponseWriter, r *http.Request) {
		if want := "/arquivos/ids/123-512-auto/surtido.jpg?v=1"; r.URL.String() != "https://photos.test"+want {
			t.Errorf("photo = %s, want %s", r.URL, want)
		}
		if agent := r.UserAgent(); agent != userAgent {
			t.Errorf("user agent = %q", agent)
		}
		_, _ = w.Write([]byte(jpeg))
	}
	web[openFoodFacts] = notExpected(t)
	web[barrasAR] = notExpected(t)
	checkMatch(t, web, "Galletitas surtidas Bagley 400 g", "ChangoMás", "ChangoMás")
}

func TestFindJoinsWhatEachSiteKnows(t *testing.T) {
	web := newWeb()
	web["www.jumbo.com.ar"] = answering(storeAnswerWithoutPhoto)
	web[openFoodFacts] = answering(factsAnswer)
	web["photos.test"] = answering(jpeg)
	checkMatch(t, web, "Galletitas", "Jumbo", "Open Food Facts")

	web["www.jumbo.com.ar"] = answering("[]")
	checkMatch(t, web, "Surtido Bagley 400 g", "Open Food Facts", "Open Food Facts")

	web[openFoodFacts] = http.NotFound
	web[barrasAR] = answering(barrasAnswer)
	checkMatch(t, web, "GALLETITAS SURTIDO BAGLEY", "Precios Claros", "")

	web[barrasAR] = http.NotFound
	checkMatch(t, web, "", "", "")
}

func TestFindIgnoresWhatIsNotThatProduct(t *testing.T) {
	web := newWeb()
	web["www.carrefour.com.ar"] = answering(`[{"productName": "Otra cosa", "items": [{"ean": "7790040147737"}]}]`)
	web[openFoodFacts] = answering(`{"product": {"product_name": "", "brands": "Bagley", "quantity": "400 g"}}`)
	checkMatch(t, web, "", "", "")
}

func TestFindSurvivesTheSitesThatFail(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		web := newWeb()
		web["www.carrefour.com.ar"] = hanging
		web["www.masonline.com.ar"] = failing
		web["diaonline.supermercadosdia.com.ar"] = answering("<html>")
		web["www.jumbo.com.ar"] = answering(storeAnswer)
		web["photos.test"] = answering("<html>")
		web[openFoodFacts] = answering(strings.ReplaceAll(factsAnswer, "photos.test", "facts.test"))
		web["facts.test"] = answering(jpeg)
		start := time.Now()
		checkMatch(t, web, "Galletitas surtidas Bagley 400 g", "Jumbo", "Open Food Facts")
		if elapsed := time.Since(start); elapsed != requestTimeout {
			t.Errorf("took %s, want the %s that a hanging site can use", elapsed, requestTimeout)
		}
	})
}

func TestFindPrefersTheFirstSitesToTheFastest(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		web := newWeb()
		web["www.carrefour.com.ar"] = func(w http.ResponseWriter, r *http.Request) {
			time.Sleep(time.Second)
			answering(storeAnswer)(w, r)
		}
		web["diaonline.supermercadosdia.com.ar"] = answering(storeAnswerWithoutPhoto)
		web["www.jumbo.com.ar"] = hanging
		web["photos.test"] = answering(jpeg)
		start := time.Now()
		checkMatch(t, web, "Galletitas surtidas Bagley 400 g", "Carrefour", "Carrefour")
		if elapsed := time.Since(start); elapsed != time.Second {
			t.Errorf("took %s, want only what the first site needs", elapsed)
		}
	})
}

func TestFindGivesUpInTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		web := web{openFoodFacts: hanging, barrasAR: hanging, "photos.test": hanging}
		for _, store := range storeHosts {
			web[store] = hanging
		}
		start := time.Now()
		if _, err := find(t, web, barcode); !errors.Is(err, ErrUnreachable) || !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("err = %v, want ErrUnreachable for the deadline", err)
		}
		if elapsed, want := time.Since(start), 2*requestTimeout; elapsed != want {
			t.Errorf("took %s, want the %s of two rounds", elapsed, want)
		}

		for _, store := range storeHosts {
			web[store] = answering(storeAnswer)
		}
		start = time.Now()
		checkMatch(t, web, "Galletitas surtidas Bagley 400 g", "Carrefour", "")
		if elapsed := time.Since(start); elapsed != findTimeout {
			t.Errorf("took %s looking for a photo, want %s", elapsed, findTimeout)
		}
	})
}

func TestFindAsksTheStoresForANumber(t *testing.T) {
	const upc = "070330946446"
	for _, stored := range []string{"70330946446", "0070330946446"} {
		web := newWeb()
		web["www.jumbo.com.ar"] = func(w http.ResponseWriter, r *http.Request) {
			if got, want := r.URL.Query().Get("fq"), "alternateIds_Ean:70330946446"; got != want {
				t.Errorf("fq = %q, want %q", got, want)
			}
			answering(`[{"productName": "Lápices", "items": [{"ean": "`+stored+`"}]}]`)(w, r)
		}
		if match, err := find(t, web, upc); err != nil || match.Name != "Lápices" {
			t.Errorf("stored as %s: got %q, %v", stored, match.Name, err)
		}
	}
}

func TestFindTellsNoInternetFromNoProduct(t *testing.T) {
	if _, err := find(t, web{}, barcode); !errors.Is(err, ErrUnreachable) {
		t.Errorf("err = %v, want ErrUnreachable", err)
	}
	// One answer is enough to know that there is internet.
	if match, err := find(t, web{barrasAR: http.NotFound}, barcode); err != nil || match.Name != "" {
		t.Errorf("got %q, %v; want nothing", match.Name, err)
	}
}

func TestFindDoesNotAskForTheCodesOfAShop(t *testing.T) {
	web := newWeb()
	for host := range web {
		web[host] = notExpected(t)
	}
	for _, own := range []string{"", "LAP-001", "2000001015001", "7790040147721"} {
		if match, err := find(t, web, own); err != nil || match.Name != "" {
			t.Errorf("%q gives %q, %v; want nothing", own, match.Name, err)
		}
	}
}
