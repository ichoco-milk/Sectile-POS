package api

import (
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

	"pos/internal/api/contract"
	"pos/internal/receipts"
)

// maxReceiptBytes leaves room for the images, which base64 makes a third larger.
const maxReceiptBytes = 3 * receipts.MaxBytes / 2

func handleGetReceiptSettings(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		settings, err := receipts.Get(r.Context(), db)
		if err != nil {
			writeDatabaseUnavailable(w, logger, err)
			return
		}
		response := contract.ReceiptSettingsResponse{Images: make(map[string]string, len(settings.Images))}
		if design := settings.Design; design != nil {
			response.Design = &contract.ReceiptDesign{
				PaperWidthMM: design.PaperWidthMM, TextSize: contract.ReceiptSize(design.TextSize),
				Components: make([]contract.ReceiptComponent, len(design.Components)),
			}
			for i, component := range design.Components {
				response.Design.Components[i] = contract.ReceiptComponent(component)
			}
		}
		for id, content := range settings.Images {
			response.Images[id] = "data:" + receipts.ImageType(content) + ";base64," + base64.StdEncoding.EncodeToString(content)
		}
		writeJSON(w, http.StatusOK, response)
	}
}

func handleSaveReceiptSettings(logger *slog.Logger) databaseHandler {
	return func(w http.ResponseWriter, r *http.Request, db *sql.DB) {
		var input contract.ReceiptSettings
		if err := decodeJSON(w, r, maxReceiptBytes, &input); err != nil {
			writeInvalidRequest(w, err)
			return
		}
		design := receipts.Design{
			PaperWidthMM: input.Design.PaperWidthMM, TextSize: receipts.Size(input.Design.TextSize),
			Components: make([]receipts.Component, len(input.Design.Components)),
		}
		for i, component := range input.Design.Components {
			design.Components[i] = receipts.Component(component)
		}
		images := make(map[string][]byte, len(input.Images))
		for id, url := range input.Images {
			content, err := decodeDataURL(url)
			if err != nil {
				writeInvalidRequest(w, err)
				return
			}
			images[id] = content
		}
		err := receipts.Save(r.Context(), db, design, images)
		if errors.Is(err, receipts.ErrInvalid) {
			writeInvalidRequest(w, err)
			return
		}
		if err != nil {
			writeDatabaseUnavailable(w, logger, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}

// decodeDataURL returns the content of one in base64, whose type is recognized later.
func decodeDataURL(text string) ([]byte, error) {
	_, encoded, isDataURL := strings.Cut(text, ";base64,")
	if !isDataURL {
		return nil, errors.New("an image must be a data URL in base64")
	}
	content, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("read an image: %w", err)
	}
	return content, nil
}
