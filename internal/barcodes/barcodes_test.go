package barcodes

import "testing"

func TestNormalize(t *testing.T) {
	for text, want := range map[string]string{
		"":                  "",
		" \t":               "",
		"7790040147720":     "7790040147720",
		" 7 790040 147720 ": "7790040147720",
		"036000291452":      "0036000291452", // A UPC without its first zero.
		"036000291453":      "036000291453",  // Twelve digits, but not a UPC.
		"LAP-001/a":         "LAP-001/a",

		// The QR codes of GS1.
		"https://id.gs1.org/01/07790040147720":                            "7790040147720",
		"https://example.com/ar/01/07790040147720/10/L-01/21/9?17=271231": "7790040147720",
		"HTTP://EXAMPLE.COM/01/00036000291452":                            "0036000291452",
		"https://example.com/01/00000077903785?17=271231":                 "77903785",
		"https://example.com/01/17790040147727":                           "17790040147727", // A box of several.
		// With a keyboard in Spanish.
		"httpsÑ--my-shop.com-01-07790040147720-10-L1_17¿271231": "7790040147720",
		// Other links are codes like any other.
		"https://example.com/01/07790040147721":  "https://example.com/01/07790040147721",
		"https://example.com/01/077900401477201": "https://example.com/01/077900401477201",
		"https://example.com/promo":              "https://example.com/promo",
	} {
		if got := Normalize(text); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestIsGlobal(t *testing.T) {
	for barcode, want := range map[string]bool{
		"7790040147720":  true,
		"0036000291452":  true,
		"77903785":       true,
		"7790040147721":  false, // A digit written wrong.
		"77903786":       false,
		"2000001015001":  false, // Weighed by the shop.
		"0200000000004":  false,
		"20000004":       false,
		"17790040147727": false, // A box of several.
		"":               false,
		"LAP-001":        false,
		"77900401A7720":  false,
	} {
		if got := IsGlobal(barcode); got != want {
			t.Errorf("IsGlobal(%q) = %v, want %v", barcode, got, want)
		}
	}
}
