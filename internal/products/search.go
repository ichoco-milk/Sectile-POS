package products

import (
	"encoding/json"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Searchable writes a text in the way that names are searched: in lower case and without
// accents. It is stored with each product, so a change to it needs a migration.
func Searchable(text string) string {
	return strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return unicode.ToLower(r)
	}, norm.NFD.String(text))
}

// searchWords returns the words that a name must have, in any order, as a JSON list.
func searchWords(search string) (string, error) {
	if utf8.RuneCountInString(search) > MaxNameChars {
		return "", fmt.Errorf("%w: the search must have up to %d characters", ErrInvalid, MaxNameChars)
	}
	words, err := json.Marshal(append([]string{}, strings.Fields(Searchable(search))...))
	if err != nil {
		return "", fmt.Errorf("encode the search: %w", err)
	}
	return string(words), nil
}
