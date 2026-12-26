package events

import (
	"database/sql"
	"encoding/json"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"pos/internal/database"
	"pos/internal/store"
)

func openDatabase(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := database.Open(t.Context(), path, "pc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// testData is of an event about a record with fields that hold a number.
type testData struct {
	ID      string                  `json:"id"`
	Changes map[string]*Change[int] `json:"changes"`
}

func recordChange(t *testing.T, db *sql.DB, id string, replaced map[string][]Version) Version {
	t.Helper()
	data := testData{ID: id, Changes: map[string]*Change[int]{}}
	for field, versions := range replaced {
		data.Changes[field] = NewChange(1, versions)
	}
	event, err := Record(t.Context(), store.New(db), "test", data)
	if err != nil {
		t.Fatal(err)
	}
	return event.Version
}

func checkVersions(t *testing.T, db *sql.DB, id string, want map[string][]Version) {
	t.Helper()
	got, err := ReadVersions(t.Context(), store.New(db), id)
	if err != nil {
		t.Fatal(err)
	}
	if !maps.EqualFunc(got[id], want, slices.Equal) {
		t.Errorf("versions of %s:\n got %v\nwant %v", id, got[id], want)
	}
}

func TestEachChangeBecomesTheVersionOfItsFields(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pos.db")
	db := openDatabase(t, path)
	first := recordChange(t, db, "a", map[string][]Version{"name": nil, "price": nil})
	second := recordChange(t, db, "a", map[string][]Version{"price": {first}})
	other := recordChange(t, db, "b", map[string][]Version{"name": nil})
	if want := []int64{1, 2, 3}; !slices.Equal([]int64{first.Number, second.Number, other.Number}, want) || first.RunID != other.RunID {
		t.Errorf("got %v, %v and %v, want the numbers %v of a run", first, second, other, want)
	}
	checkVersions(t, db, "a", map[string][]Version{"name": {first}, "price": {second}})
	checkVersions(t, db, "b", map[string][]Version{"name": {other}})
	checkVersions(t, db, "c", nil)

	// Another opening is another run, which goes on from the same versions.
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db = openDatabase(t, path)
	third := recordChange(t, db, "a", map[string][]Version{"name": {first}})
	if third.RunID == first.RunID || third.Number != 1 {
		t.Errorf("got %v after %v, want the number 1 of another run", third, first)
	}
	checkVersions(t, db, "a", map[string][]Version{"name": {third}, "price": {second}})
}

// Two PCs can change a field without seeing what the other one did. Neither change is lost
// until one replaces both.
func TestChangesThatDoNotKnowEachOtherAreBothKept(t *testing.T) {
	db := openDatabase(t, filepath.Join(t.TempDir(), "pos.db"))
	first := recordChange(t, db, "a", map[string][]Version{"name": nil})
	mine := recordChange(t, db, "a", map[string][]Version{"name": {first}})
	theirs := recordChange(t, db, "a", map[string][]Version{"name": {first}})
	checkVersions(t, db, "a", map[string][]Version{"name": {mine, theirs}})

	last := recordChange(t, db, "a", map[string][]Version{"name": {mine, theirs}})
	checkVersions(t, db, "a", map[string][]Version{"name": {last}})
}

// A form can have versions that are gone, if an old copy was restored while it was open.
func TestVersionsOfEventsThatAreNotHereAreLeftOut(t *testing.T) {
	db := openDatabase(t, filepath.Join(t.TempDir(), "pos.db"))
	first := recordChange(t, db, "a", map[string][]Version{"name": nil})
	got, err := Versions{
		"name":  {first, {RunID: first.RunID, Number: 2}, {RunID: "lost", Number: 1}},
		"price": {{RunID: "lost", Number: 1}},
	}.Known(t.Context(), store.New(db))
	if want := (Versions{"name": {first}}); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, %v; want %v", got, err, want)
	}
}

func TestEventsAreWrittenAsTheyWillTravel(t *testing.T) {
	replaced := []Version{{RunID: "run-1", Number: 12}, {RunID: "run-2", Number: 3}}
	want := testData{ID: "a", Changes: map[string]*Change[int]{"new": NewChange(5, nil), "old": NewChange(6, replaced)}}
	encoded, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	const text = `{"id":"a","changes":{"new":{"value":5,"replaces":[]},"old":{"value":6,"replaces":["run-1:12","run-2:3"]}}}`
	if string(encoded) != text {
		t.Errorf("got  %s\nwant %s", encoded, text)
	}
	var got testData
	if err := json.Unmarshal(encoded, &got); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("read %+v, %v; want %+v", got, err, want)
	}

	for _, wrong := range []string{`"run-1"`, `":1"`, `"run-1:"`, `"run-1:x"`, `"run-1:0"`, `""`} {
		var version Version
		if err := json.Unmarshal([]byte(wrong), &version); err == nil {
			t.Errorf("%s was read as %v", wrong, version)
		}
	}
}
