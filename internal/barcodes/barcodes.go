// Package barcodes reads the codes of products, and finds on the internet what they
// identify.
package barcodes

import (
	"regexp"
	"strings"
)

// Normalize returns a barcode as it is stored and compared. It accepts whatever a scanner
// can read, since shops also print codes of their own.
func Normalize(text string) string {
	barcode := strings.Join(strings.Fields(text), "")
	if match := digitalLink.FindStringSubmatch(barcode); match != nil && hasCheckDigit(match[1]) {
		return fromGTIN(match[1])
	}
	// The codes of North America are those of 13 digits that start with 0, which some
	// scanners leave out.
	if len(barcode) == 12 && hasCheckDigit(barcode) {
		return "0" + barcode
	}
	return barcode
}

// digitalLink matches what the QR codes of GS1 have, which is a link with the number of the product after 01, as in
// https://example.com/01/07790040147720/10/LOT?17=271231. Data of that unit, such as its lot, may follow.
// https://ref.gs1.org/standards/digital-link/uri-syntax/
//
// A scanner writes as a keyboard of the United States. With one in Spanish, Windows takes its : for Ñ and its / for -.
var digitalLink = regexp.MustCompile(`(?i)^https?[:Ñ][/-]{2}.+?[/-]01[/-]([0-9]{14})(?:[^0-9]|$)`)

// fromGTIN returns the barcode with the same number as one of 14 digits, which has zeros in front of the shorter ones.
func fromGTIN(gtin string) string {
	if short, isShort := strings.CutPrefix(gtin, "000000"); isShort {
		return short
	}
	// The one of a box of several has another first digit.
	return strings.TrimPrefix(gtin, "0")
}

// IsGlobal reports whether a normalized barcode identifies the same product in every
// shop, as an EAN or a UPC does.
func IsGlobal(barcode string) bool {
	if (len(barcode) != 8 && len(barcode) != 13) || !hasCheckDigit(barcode) {
		return false
	}
	// Each shop gives these to what it weighs or packs itself.
	for _, prefix := range []string{"2", "02", "04"} {
		if strings.HasPrefix(barcode, prefix) {
			return false
		}
	}
	return true
}

// hasCheckDigit reports whether a text has only digits and the last one confirms the
// rest. From the right, they count one and three times, and add up to a multiple of ten.
func hasCheckDigit(barcode string) bool {
	sum := 0
	for i := range len(barcode) {
		digit := int(barcode[len(barcode)-1-i] - '0')
		if digit < 0 || digit > 9 {
			return false
		}
		if i%2 == 1 {
			digit *= 3
		}
		sum += digit
	}
	return sum%10 == 0
}
