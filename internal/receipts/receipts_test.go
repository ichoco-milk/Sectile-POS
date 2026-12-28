package receipts

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"pos/internal/database"
)

const (
	logoID  = "00000000-0000-4000-8000-000000000001"
	otherID = "00000000-0000-4000-8000-000000000002"
)

var logo = []byte("\x89PNG\r\n\x1a\n")

func openDatabase(t *testing.T) *sql.DB {
	t.Helper()
	db, err := database.Open(t.Context(), filepath.Join(t.TempDir(), "pos.db"), "pc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func options(pairs ...string) map[string]json.RawMessage {
	options := make(map[string]json.RawMessage)
	for i := 0; i < len(pairs); i += 2 {
		options[pairs[i]] = json.RawMessage(strconv.Quote(pairs[i+1]))
	}
	return options
}

func newDesign() Design {
	return Design{PaperWidthMM: 80, TextSize: SizeMedium, Components: []Component{
		{ID: "a", Type: "image", Options: options("image", logoID)},
		{ID: "b", Type: "title", Options: options("text", "Kiosco")},
		{ID: "c", Type: typeItems, Options: options()},
		{ID: "d", Type: typeTotal, Options: options()},
		{ID: "e", Type: typeNotice, Options: options("text", "No es factura")},
	}}
}

func save(t *testing.T, db *sql.DB, design Design, images map[string][]byte) {
	t.Helper()
	if err := Save(t.Context(), db, design, images); err != nil {
		t.Fatal(err)
	}
}

func checkSettings(t *testing.T, db *sql.DB, want Settings) {
	t.Helper()
	if got, err := Get(t.Context(), db); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, %v; want %+v", got, err, want)
	}
}

func checkEvents(t *testing.T, db *sql.DB, eventType string, want int) {
	t.Helper()
	var got int
	if err := db.QueryRow("SELECT count(*) FROM events WHERE type = ?", eventType).Scan(&got); err != nil || got != want {
		t.Errorf("got %d events %s, %v; want %d", got, eventType, err, want)
	}
}

func TestDesign(t *testing.T) {
	db := openDatabase(t)
	checkSettings(t, db, Settings{})

	design := newDesign()
	// What this version does not know stays as it is.
	design.Components = append(design.Components, Component{ID: "f", Type: "of_tomorrow", Options: map[string]json.RawMessage{
		"list": json.RawMessage(`[1,{"a":null}]`),
	}})
	design.Components[1].Options["of_tomorrow"] = json.RawMessage(`true`)
	images := map[string][]byte{logoID: logo}
	// An image that nothing shows is not kept.
	save(t, db, design, map[string][]byte{logoID: logo, otherID: logo})
	checkSettings(t, db, Settings{Design: &design, Images: images})
	save(t, db, design, images)
	checkEvents(t, db, ChangeType, 1)
	checkEvents(t, db, AddImageType, 1)

	// A change of the design does not add the images again, nor needs them.
	design.PaperWidthMM = 58
	slices.Reverse(design.Components)
	save(t, db, design, nil)
	checkSettings(t, db, Settings{Design: &design, Images: images})
	checkEvents(t, db, ChangeType, 2)
	checkEvents(t, db, AddImageType, 1)
}

// Each file has a design as some version saved it. When the format gets something new, add another file, and never change these:
// the shops have designs like them.
func TestOldDesignsAreStillRead(t *testing.T) {
	files, err := filepath.Glob("testdata/*.json")
	if err != nil || len(files) == 0 {
		t.Fatalf("got no designs, %v", err)
	}
	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			db := openDatabase(t)
			text, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec("UPDATE receipt_design SET design = ?", string(text)); err != nil {
				t.Fatal(err)
			}
			settings, err := Get(t.Context(), db)
			if err != nil || settings.Design == nil {
				t.Fatalf("got %+v, %v", settings, err)
			}
			save(t, db, *settings.Design, map[string][]byte{logoID: logo})
			var before, after any
			saved, err := json.Marshal(settings.Design)
			if err := errors.Join(err, json.Unmarshal(text, &before), json.Unmarshal(saved, &after)); err != nil || !reflect.DeepEqual(before, after) {
				t.Errorf("got %s, %v; want %s", saved, err, text)
			}
		})
	}
}

func TestADesignThatCannotBeReadIsAsIfThereWereNone(t *testing.T) {
	db := openDatabase(t)
	for _, text := range []string{"{", "[]", `{"components":{}}`} {
		if _, err := db.Exec("UPDATE receipt_design SET design = ?", text); err != nil {
			t.Fatal(err)
		}
		checkSettings(t, db, Settings{})
	}
	design := newDesign()
	save(t, db, design, map[string][]byte{logoID: logo})
	checkSettings(t, db, Settings{Design: &design, Images: map[string][]byte{logoID: logo}})
}

func TestSaveRejectsWhatCannotBe(t *testing.T) {
	db := openDatabase(t)
	tests := map[string]func(*Design, map[string][]byte){
		"a narrow paper":        func(d *Design, _ map[string][]byte) { d.PaperWidthMM = minPaperWidthMM - 1 },
		"a wide paper":          func(d *Design, _ map[string][]byte) { d.PaperWidthMM = maxPaperWidthMM + 1 },
		"an unknown size":       func(d *Design, _ map[string][]byte) { d.TextSize = "huge" },
		"no components":         func(d *Design, _ map[string][]byte) { d.Components = nil },
		"no notice":             func(d *Design, _ map[string][]byte) { d.Components = d.Components[:4] },
		"an empty notice":       func(d *Design, _ map[string][]byte) { d.Components[4].Options = options("text", " ") },
		"a notice of a number":  func(d *Design, _ map[string][]byte) { d.Components[4].Options["text"] = json.RawMessage("1") },
		"two totals":            func(d *Design, _ map[string][]byte) { d.Components[1].Type = typeTotal },
		"a repeated ID":         func(d *Design, _ map[string][]byte) { d.Components[1].ID = "a" },
		"no ID":                 func(d *Design, _ map[string][]byte) { d.Components[1].ID = "" },
		"no type":               func(d *Design, _ map[string][]byte) { d.Components[1].Type = "" },
		"options that are none": func(d *Design, _ map[string][]byte) { d.Components[1].Options["text"] = json.RawMessage("{") },
		"a long text": func(d *Design, _ map[string][]byte) {
			d.Components[1].Options = options("text", strings.Repeat("a", maxDesignBytes))
		},
		"many components": func(d *Design, _ map[string][]byte) {
			for i := range maxComponents {
				d.Components = append(d.Components, Component{ID: strconv.Itoa(i), Type: "line"})
			}
		},
		"many images": func(d *Design, _ map[string][]byte) {
			for i := range maxImages {
				d.Components = append(d.Components, Component{ID: strconv.Itoa(i), Type: "image", Options: options("image", strconv.Itoa(i))})
			}
		},
		"an image without a UUID": func(_ *Design, images map[string][]byte) { images["a"] = logo },
		"what is not an image":    func(_ *Design, images map[string][]byte) { images[logoID] = []byte("nothing") },
		"a large image": func(_ *Design, images map[string][]byte) {
			images[logoID] = append(slices.Clone(logo), make([]byte, MaxImageBytes)...)
		},
	}
	for name, spoil := range tests {
		t.Run(name, func(t *testing.T) {
			design, images := newDesign(), map[string][]byte{logoID: logo}
			spoil(&design, images)
			if err := Save(t.Context(), db, design, images); !errors.Is(err, ErrInvalid) {
				t.Errorf("got %v, want %v", err, ErrInvalid)
			}
		})
	}
	checkSettings(t, db, Settings{})
}
