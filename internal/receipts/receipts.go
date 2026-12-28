// Package receipts keeps the design of the receipt of a sale. It is what the customer takes, and is not an invoice: see
// internal/invoices.
//
// A design is a list of components. What each type of them can be asked for, and how it looks, is only in the frontend
// (features/receipts/components). This package keeps what it does not know as it is, because it may come from a PC with a newer
// version.
package receipts

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"

	"github.com/google/uuid"

	"pos/internal/events"
	"pos/internal/store"
)

const (
	maxComponents = 60
	maxImages     = 5
	// maxDesignBytes is far more than what fits in a receipt.
	maxDesignBytes = 64 << 10
	// MaxImageBytes is little, because an image is inside the event that adds it, and stays there for ever.
	MaxImageBytes = 128 << 10
	// MaxBytes is what a design and its images can take together.
	MaxBytes = maxDesignBytes + maxImages*MaxImageBytes

	// The printers of receipts are between these. Almost all of them use paper of 58 or 80 mm.
	minPaperWidthMM = 40
	maxPaperWidthMM = 120
)

// The types of components that this package has to know.
const (
	typeItems = "items"
	typeTotal = "total"
	// typeNotice says that the receipt is not an invoice.
	typeNotice = "notice"
)

// neededTypes are once in every design. Without the last one, somebody could take the receipt for an invoice.
var neededTypes = []string{typeItems, typeTotal, typeNotice}

// The options of components that this package has to know.
const (
	// optionImage is the ID of an image, in any type of component.
	optionImage = "image"
	optionText  = "text"
)

// ErrInvalid means that the settings break a rule, which the message explains.
var ErrInvalid = errors.New("invalid settings of receipts")

// Settings are the same in every PC of the shop.
type Settings struct {
	// Design is nil until somebody changes the one of the app.
	Design *Design
	// Images are those that the design shows, by their ID. One that has not arrived from another PC yet is missing.
	Images map[string][]byte
}

// Design is how the receipts look. The events keep it, so what is here never gets another name nor meaning.
type Design struct {
	// PaperWidthMM is that of the roll. What the printer reaches is a bit less.
	PaperWidthMM int64 `json:"paperWidthMm"`
	// TextSize is that of the whole receipt. The components can be larger or smaller than it.
	TextSize Size `json:"textSize"`
	// Components go from the top to the bottom.
	Components []Component `json:"components"`
}

// Component is a part of a receipt.
type Component struct {
	// ID tells it from the others of its type.
	ID   string `json:"id"`
	Type string `json:"type"`
	// Options that are missing have the value that the app gives them.
	Options map[string]json.RawMessage `json:"options"`
}

type Size string

const (
	SizeSmall  Size = "small"
	SizeMedium Size = "medium"
	SizeLarge  Size = "large"
)

// Get returns those of the shop. A design that cannot be read is as if there were none, because a sale always needs its receipt.
func Get(ctx context.Context, db *sql.DB) (Settings, error) {
	queries := store.New(db)
	text, err := queries.GetReceiptDesign(ctx)
	if err != nil {
		return Settings{}, fmt.Errorf("read the design of the receipts: %w", err)
	}
	if text == "" {
		return Settings{}, nil
	}
	var design Design
	if err := json.Unmarshal([]byte(text), &design); err != nil {
		slog.Error("the design of the receipts cannot be read, so they have that of the app", "error", err)
		return Settings{}, nil
	}
	ids, err := json.Marshal(design.imageIDs())
	if err != nil {
		return Settings{}, fmt.Errorf("encode the IDs of the images: %w", err)
	}
	rows, err := queries.ListReceiptImages(ctx, string(ids))
	if err != nil {
		return Settings{}, fmt.Errorf("read the images of the receipts: %w", err)
	}
	settings := Settings{Design: &design, Images: make(map[string][]byte)}
	for _, row := range rows {
		settings.Images[row.ID] = row.Content
	}
	return settings, nil
}

// Save keeps a design, and the images that this PC did not have. It returns ErrInvalid if something cannot be.
func Save(ctx context.Context, db *sql.DB, design Design, images map[string][]byte) error {
	encoded, err := json.Marshal(design)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if len(encoded) > maxDesignBytes {
		return fmt.Errorf("%w: the design can have up to %d bytes, got %d", ErrInvalid, maxDesignBytes, len(encoded))
	}
	if err := errors.Join(design.check(), checkImages(images)); err != nil {
		return err
	}
	err = events.InTransaction(ctx, db, func(queries *store.Queries) error {
		known, err := queries.ListReceiptImageIDs(ctx)
		if err != nil {
			return fmt.Errorf("list the images: %w", err)
		}
		// A design comes after its images, so no PC shows it without them.
		for _, id := range design.imageIDs() {
			if content, isSent := images[id]; isSent && !slices.Contains(known, id) {
				if err := recordImage(ctx, queries, image{ID: id, Content: content}); err != nil {
					return err
				}
				known = append(known, id)
			}
		}
		current, err := queries.GetReceiptDesign(ctx)
		if err != nil {
			return fmt.Errorf("read the design: %w", err)
		}
		if current == string(encoded) {
			return nil
		}
		versions, err := events.ReadVersions(ctx, queries, recordID)
		if err != nil {
			return err
		}
		return record(ctx, queries, change{ID: recordID, Changes: changes{Design: events.NewChange(design, versions[recordID]["design"])}})
	})
	if err != nil {
		return fmt.Errorf("save the design of the receipts: %w", err)
	}
	return nil
}

func (d Design) check() error {
	if d.PaperWidthMM < minPaperWidthMM || d.PaperWidthMM > maxPaperWidthMM {
		return fmt.Errorf("%w: the paper must be %d to %d mm wide, got %d", ErrInvalid, minPaperWidthMM, maxPaperWidthMM, d.PaperWidthMM)
	}
	if !slices.Contains([]Size{SizeSmall, SizeMedium, SizeLarge}, d.TextSize) {
		return fmt.Errorf("%w: unknown size of the text %q", ErrInvalid, d.TextSize)
	}
	if len(d.Components) > maxComponents {
		return fmt.Errorf("%w: it can have up to %d components, got %d", ErrInvalid, maxComponents, len(d.Components))
	}
	if images := d.imageIDs(); len(images) > maxImages {
		return fmt.Errorf("%w: it can have up to %d images, got %d", ErrInvalid, maxImages, len(images))
	}
	ids, count := make(map[string]bool), make(map[string]int)
	for _, component := range d.Components {
		if component.ID == "" || component.Type == "" || ids[component.ID] {
			return fmt.Errorf("%w: a component needs a type and an ID of its own, got %q and %q", ErrInvalid, component.Type, component.ID)
		}
		ids[component.ID] = true
		count[component.Type]++
		if text, isSet := component.text(optionText); component.Type == typeNotice && isSet && strings.TrimSpace(text) == "" {
			return fmt.Errorf("%w: the notice that it is not an invoice cannot be empty", ErrInvalid)
		}
	}
	for _, needed := range neededTypes {
		if count[needed] != 1 {
			return fmt.Errorf("%w: it must have one component %q, got %d", ErrInvalid, needed, count[needed])
		}
	}
	return nil
}

// imageIDs are those of the images that it shows, once each.
func (d Design) imageIDs() []string {
	ids := []string{}
	for _, component := range d.Components {
		if id, _ := component.text(optionImage); id != "" && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids
}

// text returns an option. One that is set and is not a text is as an empty one.
func (c Component) text(option string) (text string, isSet bool) {
	raw, isSet := c.Options[option]
	if !isSet || json.Unmarshal(raw, &text) != nil {
		return "", isSet
	}
	return text, true
}

func checkImages(images map[string][]byte) error {
	for id, content := range images {
		if uuid.Validate(id) != nil {
			return fmt.Errorf("%w: the ID of an image must be a UUID, got %q", ErrInvalid, id)
		}
		if len(content) > MaxImageBytes {
			return fmt.Errorf("%w: an image can have up to %d bytes, got %d", ErrInvalid, MaxImageBytes, len(content))
		}
		if mediaType := ImageType(content); !slices.Contains([]string{"image/jpeg", "image/png", "image/webp"}, mediaType) {
			return fmt.Errorf("%w: an image must be JPEG, PNG or WebP, got %s", ErrInvalid, mediaType)
		}
	}
	return nil
}

// ImageType recognizes the type of an image by its content.
func ImageType(content []byte) string { return http.DetectContentType(content) }
