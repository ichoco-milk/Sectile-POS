package replication

import (
	"cmp"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"pos/internal/database"
)

// releasedFormats has a file for each version that was released, with the formats that its data have. They are never written again.
const releasedFormats = "testdata/formats"

// formats are what the other PCs and the later versions have to go on understanding.
type formats struct {
	SchemaVersion int `json:"schemaVersion"`
	// Migrations have a hash of the content of each file.
	Migrations map[string]string `json:"migrations"`
	// Events have what each field of each type is, such as "items[].quantity": "int64".
	Events map[string]map[string]string `json:"events"`
}

func currentFormats(t *testing.T) formats {
	t.Helper()
	current := formats{database.SchemaVersion(), make(map[string]string), make(map[string]map[string]string)}
	const migrations = "../database/migrations"
	entries, err := os.ReadDir(migrations)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		content, err := os.ReadFile(filepath.Join(migrations, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		// Git may write the ends of the lines in another way.
		content = []byte(strings.ReplaceAll(string(content), "\r\n", "\n"))
		current.Migrations[entry.Name()] = fmt.Sprintf("%x", sha256.Sum256(content))
	}
	for _, applier := range appliers {
		fields := map[string]string{"": "event"} // For those without fields.
		addFields(fields, "", applier.Data, nil)
		current.Events[applier.Type] = fields
	}
	return current
}

// addFields goes through a type as encoding/json does. Parents are the types that it is inside of.
func addFields(fields map[string]string, path string, data reflect.Type, parents []reflect.Type) {
	for data.Kind() == reflect.Pointer {
		data = data.Elem()
	}
	writesItself := data.Implements(reflect.TypeFor[json.Marshaler]()) || reflect.PointerTo(data).Implements(reflect.TypeFor[json.Marshaler]())
	switch {
	case writesItself || slices.Contains(parents, data):
		fields[path] = data.Name()
	case data.Kind() == reflect.Struct:
		for _, field := range reflect.VisibleFields(data) {
			name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			if !field.IsExported() || name == "-" || (field.Anonymous && name == "") {
				continue
			}
			addFields(fields, strings.TrimPrefix(path+"."+cmp.Or(name, field.Name), "."), field.Type, append(slices.Clone(parents), data))
		}
	case data.Kind() == reflect.Slice && data.Elem().Kind() == reflect.Uint8:
		fields[path] = "bytes"
	case data.Kind() == reflect.Slice || data.Kind() == reflect.Array:
		addFields(fields, path+"[]", data.Elem(), parents)
	case data.Kind() == reflect.Map:
		addFields(fields, path+"{}", data.Elem(), parents)
	default:
		fields[path] = data.Kind().String()
	}
}

// problemsWith returns why some formats cannot follow those of the versions that were released, which are in order.
func problemsWith(current formats, released []formats) (problems []string) {
	for _, before := range released {
		for name, hash := range before.Migrations {
			if current.Migrations[name] != hash {
				problems = append(problems, name+" was released, so the databases that there are would not get the change. Add another migration")
			}
		}
		for eventType, fields := range before.Events {
			for field, kind := range fields {
				if got := current.Events[eventType][field]; got != kind {
					problems = append(problems, fmt.Sprintf("%q of the events %s was released as %s, and now it is %q. Leave it, and add another one", field, eventType, kind, got))
				}
			}
		}
	}
	if last := released[len(released)-1]; current.SchemaVersion <= last.SchemaVersion {
		for eventType, fields := range current.Events {
			for field := range fields {
				if _, isKnown := last.Events[eventType][field]; !isKnown {
					problems = append(problems, fmt.Sprintf("%q of the events %s is new, but there is no new migration. A PC that got one before it was updated would not try it again", field, eventType))
				}
			}
		}
	}
	slices.Sort(problems)
	return slices.Compact(problems)
}

func readReleasedFormats(t *testing.T) (released []formats) {
	t.Helper()
	names, err := filepath.Glob(filepath.Join(releasedFormats, "*.json"))
	if err != nil || len(names) == 0 {
		t.Fatalf("got the files %q, %v", names, err)
	}
	slices.SortFunc(names, func(a, b string) int {
		return cmp.Or(slices.Compare(versionOf(a), versionOf(b)), strings.Compare(strings.TrimSuffix(a, ".json"), strings.TrimSuffix(b, ".json")))
	})
	for _, name := range names {
		content, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		var one formats
		if err := json.Unmarshal(content, &one); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		released = append(released, one)
	}
	return released
}

// versionOf returns the numbers of a file such as 1.0.10.json, or 1.0.2+abc.json.
func versionOf(path string) (numbers []int) {
	version, _, _ := strings.Cut(strings.TrimSuffix(filepath.Base(path), ".json"), "+")
	for part := range strings.SplitSeq(version, ".") {
		number, _ := strconv.Atoi(part)
		numbers = append(numbers, number)
	}
	return numbers
}

func TestTheFormatsOfTheReleasesAreStillUnderstood(t *testing.T) {
	for _, problem := range problemsWith(currentFormats(t), readReleasedFormats(t)) {
		t.Error(problem)
	}
}

func TestDangerousChangesOfFormatAreNoticed(t *testing.T) {
	released := formats{2, map[string]string{"0001_a.sql": "a", "0002_b.sql": "b"}, map[string]map[string]string{"sold": {"id": "string", "units": "int64"}}}
	tests := map[string]struct {
		change       func(*formats)
		wantProblems int
	}{
		"nothing":                     {func(*formats) {}, 0},
		"a migration that changed":    {func(f *formats) { f.Migrations["0001_a.sql"] = "x" }, 1},
		"a migration that is gone":    {func(f *formats) { delete(f.Migrations, "0002_b.sql") }, 1},
		"a new migration":             {func(f *formats) { f.SchemaVersion, f.Migrations["0003_c.sql"] = 3, "c" }, 0},
		"a field that is gone":        {func(f *formats) { delete(f.Events["sold"], "units") }, 1},
		"a field of another type":     {func(f *formats) { f.Events["sold"]["units"] = "string" }, 1},
		"a type that is gone":         {func(f *formats) { delete(f.Events, "sold") }, 2},
		"a field without a migration": {func(f *formats) { f.Events["sold"]["price"] = "int64" }, 1},
		"a type without a migration":  {func(f *formats) { f.Events["bought"] = map[string]string{"id": "string"} }, 1},
		"a field with a migration":    {func(f *formats) { f.SchemaVersion, f.Events["sold"]["price"] = 3, "int64" }, 0},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			current := formats{released.SchemaVersion, maps.Clone(released.Migrations), map[string]map[string]string{"sold": maps.Clone(released.Events["sold"])}}
			test.change(&current)
			if got := problemsWith(current, []formats{released}); len(got) != test.wantProblems {
				t.Errorf("got %q, want %d", got, test.wantProblems)
			}
		})
	}
}

// TestWriteRelease writes the file of a version that is about to be released. Only the release runs it: see Taskfile.yml.
func TestWriteRelease(t *testing.T) {
	version := os.Getenv("POS_RELEASE")
	if version == "" {
		t.Skip("POS_RELEASE has no version")
	}
	encoded, err := json.MarshalIndent(currentFormats(t), "", " ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(releasedFormats, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(releasedFormats, version+".json"), append(encoded, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}
