package barcodes

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strings"
	"unicode"
)

const (
	// maxOffers is how many products a store gives for a name.
	maxOffers = 10
	// maxPriceCents leaves out what is not a price, as some stores have.
	maxPriceCents = 100_000_000_000
	maxTextChars  = 100
)

// ErrUnknownStore means that there is no store with that ID.
var ErrUnknownStore = errors.New("unknown store")

// Offer is at what price a store sells a product today.
type Offer struct {
	Name       string
	Barcode    string
	PriceCents int64
	// URL is the page of the product, or empty if it has none.
	URL string
	// ChainCount is how many chains the price is the median of, or 0 if it is that of one store.
	ChainCount int64
}

// Query is what to look for: a product by its barcode or, if it is empty, those with a name.
type Query struct{ Barcode, Text string }

type store func(ctx context.Context, client *http.Client, query Query) ([]Offer, error)

// stores tell their prices, by the name that sites.go gives them.
var stores = map[string]store{
	"Carrefour":      vtexOffers("www.carrefour.com.ar"),
	"Día":            vtexOffers("diaonline.supermercadosdia.com.ar"),
	"ChangoMás":      vtexOffers("www.masonline.com.ar"),
	"Jumbo":          vtexOffers("www.jumbo.com.ar"),
	"Precios Claros": findMedian,
}

// ListOffers asks one store, so that whoever asks several knows which ones are still pending. It returns
// ErrUnreachable if the store does not answer.
func (f *Finder) ListOffers(ctx context.Context, storeName string, query Query) ([]Offer, error) {
	ask, ok := stores[storeName]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownStore, storeName)
	}
	query.Barcode, query.Text = Normalize(query.Barcode), searchable(query.Text)
	if query.Barcode != "" && !IsGlobal(query.Barcode) || query.Barcode == "" && query.Text == "" {
		return nil, nil
	}
	offers, err := ask(ctx, f.client, query)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrUnreachable, storeName, err)
	}
	return offers, nil
}

// searchable leaves only the letters and the numbers of a text, because the stores reject some of the others.
func searchable(text string) string {
	runes := []rune(text)
	words := strings.FieldsFunc(string(runes[:min(len(runes), maxTextChars)]), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	return strings.Join(words, " ")
}

func vtexOffers(host string) store {
	return func(ctx context.Context, client *http.Client, query Query) ([]Offer, error) {
		filter := "fq=alternateIds_Ean:" + withoutZeros(query.Barcode)
		if query.Barcode == "" {
			filter = fmt.Sprintf("ft=%s&_from=0&_to=%d", url.PathEscape(query.Text), maxOffers-1)
		}
		products, err := searchVTEX(ctx, client, host, filter)
		if err != nil {
			return nil, err
		}
		var offers []Offer
		for _, product := range products {
			for _, item := range product.Items {
				barcode := normalizeEAN(item.EAN)
				// What has no barcode of its own is sold by weight, or packed by the store.
				if !IsGlobal(barcode) || query.Barcode != "" && barcode != query.Barcode {
					continue
				}
				if cents, isSold := item.priceCents(); isSold {
					offer := Offer{Name: cleanName(product.ProductName), Barcode: barcode, PriceCents: cents}
					if strings.HasPrefix(product.Link, "https://"+host+"/") {
						offer.URL = product.Link
					}
					offers = append(offers, offer)
				}
			}
		}
		return offers, nil
	}
}

// normalizeEAN gives back the zeros that some stores take out, because they keep it as a number.
func normalizeEAN(ean string) string {
	digits := withoutZeros(ean)
	if len(digits) > 8 && len(digits) < 13 {
		return strings.Repeat("0", 13-len(digits)) + digits
	}
	if len(digits) > 0 && len(digits) < 8 {
		return strings.Repeat("0", 8-len(digits)) + digits
	}
	return digits
}

func withoutZeros(barcode string) string { return strings.TrimLeft(barcode, "0") }

// priceCents returns what it costs today, with its discount. The price of the list is not used: that of some stores is wrong.
func (i vtexItem) priceCents() (cents int64, isSold bool) {
	for _, seller := range i.Sellers {
		if offer := seller.CommertialOffer; offer.IsAvailable {
			return toCents(offer.Price)
		}
	}
	return 0, false
}

func toCents(price float64) (cents int64, isValid bool) {
	value := math.Round(price * 100)
	if !(value > 0 && value <= maxPriceCents) {
		return 0, false
	}
	return int64(value), true
}

// findMedian gives the one of the chains that report their prices to the government, which only are by barcode.
func findMedian(ctx context.Context, client *http.Client, query Query) ([]Offer, error) {
	if query.Barcode == "" {
		return nil, nil
	}
	product, err := fetchFromBarrasAR(ctx, client, query.Barcode)
	if err != nil {
		return nil, err
	}
	cents, isSold := toCents(product.ReferencePrice.Median)
	if !isSold {
		return nil, nil
	}
	return []Offer{{Name: cleanName(product.Description), Barcode: query.Barcode, PriceCents: cents, ChainCount: product.Chains}}, nil
}
