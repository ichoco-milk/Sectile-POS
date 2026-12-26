package barcodes

import (
	"context"
	"net/http"
	"regexp"
	"strings"
)

// site is a website that can be asked for a barcode. The frontend has the icon of each name, in
// features/inventory/sites.ts.
type site struct {
	name string
	// find returns an empty finding if the site does not know the barcode.
	find func(ctx context.Context, client *http.Client, barcode string) (finding, error)
}

// finding is what a site knows about a barcode. What it does not know is empty.
type finding struct{ name, imageURL string }

// rounds has the sites in order of preference. Those of a round are asked at once, and
// the next round only if the name or the photo is still missing. To add a site, write its
// find function and choose its place.
var rounds = [][]site{
	// Most of what supermarkets sell in Argentina, stationery included. The first ones
	// write the best names.
	{
		{"Carrefour", vtexStore("www.carrefour.com.ar")},
		{"Día", vtexStore("diaonline.supermercadosdia.com.ar")},
		{"ChangoMás", vtexStore("www.masonline.com.ar")},
		{"Jumbo", vtexStore("www.jumbo.com.ar")},
	},
	{
		// Food from the whole world, and some of the rest.
		{"Open Food Facts", findInOpenFoodFacts},
		// The names, without photos, that supermarkets and wholesalers report to the
		// government. BarrasAR publishes them by barcode.
		{"Precios Claros", findInBarrasAR},
	},
}

var vtexImageID = regexp.MustCompile(`/arquivos/ids/(\d+)/`)

type vtexProduct struct {
	ProductName string
	Link        string
	Items       []vtexItem
}

type vtexItem struct {
	EAN     string
	Images  []struct{ ImageURL string }
	Sellers []struct {
		// The name is misspelled in VTEX.
		CommertialOffer struct {
			Price       float64
			IsAvailable bool
		}
	}
}

// searchVTEX searches the public catalog of a shop made with VTEX:
// https://developers.vtex.com/docs/api-reference/search-api
func searchVTEX(ctx context.Context, client *http.Client, host, filter string) (products []vtexProduct, err error) {
	err = fetchJSON(ctx, client, "https://"+host+"/api/catalog_system/pub/products/search?"+filter, &products)
	return products, err
}

func vtexStore(host string) func(context.Context, *http.Client, string) (finding, error) {
	return func(ctx context.Context, client *http.Client, barcode string) (finding, error) {
		// The stores keep it as a number.
		number := withoutZeros(barcode)
		products, err := searchVTEX(ctx, client, host, "fq=alternateIds_Ean:"+number)
		if err != nil {
			return finding{}, err
		}
		for _, product := range products {
			for _, item := range product.Items {
				if withoutZeros(item.EAN) != number {
					continue
				}
				found := finding{name: cleanName(product.ProductName)}
				if len(item.Images) > 0 {
					// The original may weigh megabytes.
					found.imageURL = vtexImageID.ReplaceAllString(item.Images[0].ImageURL, "/arquivos/ids/$1-512-auto/")
				}
				return found, nil
			}
		}
		return finding{}, nil
	}
}

// findInOpenFoodFacts also covers its sister projects, for beauty, pets and the rest:
// https://openfoodfacts.github.io/openfoodfacts-server/api/
func findInOpenFoodFacts(ctx context.Context, client *http.Client, barcode string) (finding, error) {
	var response struct {
		Product struct {
			Name        string `json:"product_name"`
			SpanishName string `json:"product_name_es"`
			Brands      string
			Quantity    string
			ImageURL    string `json:"image_front_url"`
		}
	}
	url := "https://world.openfoodfacts.org/api/v3/product/" + barcode +
		"?product_type=all&fields=product_name,product_name_es,brands,quantity,image_front_url"
	if err := fetchJSON(ctx, client, url, &response); err != nil {
		return finding{}, err
	}
	product := response.Product
	name := product.SpanishName
	if name == "" {
		name = product.Name
	}
	if name != "" {
		brand, _, _ := strings.Cut(product.Brands, ",")
		for _, part := range []string{brand, product.Quantity} {
			if !strings.Contains(strings.ToLower(name), strings.ToLower(part)) {
				name += " " + part
			}
		}
	}
	return finding{name: cleanName(name), imageURL: product.ImageURL}, nil
}

type barrasProduct struct {
	Description string
	// ReferencePrice is in pesos.
	ReferencePrice struct{ Median float64 } `json:"reference_price"`
	Chains         int64
}

// fetchFromBarrasAR: https://github.com/Juanbe7/barras-ar
func fetchFromBarrasAR(ctx context.Context, client *http.Client, barcode string) (product barrasProduct, err error) {
	err = fetchJSON(ctx, client, "https://barras-ar.vercel.app/products/"+barcode, &product)
	return product, err
}

func findInBarrasAR(ctx context.Context, client *http.Client, barcode string) (finding, error) {
	product, err := fetchFromBarrasAR(ctx, client, barcode)
	return finding{name: cleanName(product.Description)}, err
}

func cleanName(name string) string {
	return strings.TrimRight(strings.Join(strings.Fields(name), " "), ".")
}
