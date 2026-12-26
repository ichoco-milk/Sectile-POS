package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"strconv"
)

// decodeJSON reads the body of a request into target. It rejects one over maxBytes.
func decodeJSON(w http.ResponseWriter, r *http.Request, maxBytes int64, target any) error {
	// Browsers cannot send this type to another origin without permission, which
	// keeps other websites from writing here.
	if mediaType, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type")); mediaType != "application/json" {
		return errors.New("Content-Type must be application/json")
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBytes)).Decode(target); err != nil {
		return fmt.Errorf("invalid JSON: %w", err)
	}
	return nil
}

// requestedPage returns the page that a request asks for, which is the first one if it does not
// say.
func requestedPage(r *http.Request) (int64, error) {
	value := r.URL.Query().Get("page")
	if value == "" {
		return 1, nil
	}
	number, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("page must be a number, got %q", value)
	}
	return number, nil
}
