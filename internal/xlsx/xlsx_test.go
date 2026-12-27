package xlsx

import (
	"archive/zip"
	"bytes"
	"errors"
	"iter"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func open(content []byte) (*File, error) { return Open(bytes.NewReader(content), int64(len(content))) }

func collect(file *File, sheet string) ([]Row, error) {
	var rows []Row
	for row, err := range file.Rows(sheet) {
		if err != nil {
			return nil, err
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func rowsOf(cells ...[]Cell) iter.Seq2[[]Cell, error] {
	return func(yield func([]Cell, error) bool) {
		for _, row := range cells {
			if !yield(row, nil) {
				return
			}
		}
	}
}

func pack(t *testing.T, parts map[string]string) []byte {
	t.Helper()
	var file bytes.Buffer
	archive := zip.NewWriter(&file)
	for name, content := range parts {
		part, err := archive.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return file.Bytes()
}

// byExcel has the parts of a file as Excel writes them, with this inside its only sheet.
func byExcel(sheet string) map[string]string {
	return map[string]string{
		"_rels/.rels": `<Relationships><Relationship Id="rId1" Type="http://x/officeDocument" Target="xl/workbook.xml"/></Relationships>`,
		"xl/workbook.xml": `<workbook xmlns:r="http://r"><sheets><sheet name="Gráfico" sheetId="2" r:id="rId3"/>` +
			`<sheet name="Hoja &amp; 1" sheetId="1" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels": `<Relationships><Relationship Id="rId1" Type="http://x/worksheet" Target="/xl/worksheets/sheet1.xml"/>` +
			`<Relationship Id="rId2" Type="http://x/sharedStrings" Target="sharedStrings.xml"/>` +
			`<Relationship Id="rId3" Type="http://x/chartsheet" Target="chartsheets/sheet1.xml"/></Relationships>`,
		"xl/sharedStrings.xml": `<sst><si><t>Yerba</t></si><si><r><t>Caf</t></r><r><rPr><b/></rPr><t xml:space="preserve">é </t></r><rPh><t>no</t></rPh></si>` +
			`<si><t>a_x000D_b_x005F_x0041_</t></si></sst>`,
		"xl/worksheets/sheet1.xml": `<worksheet><sheetData>` + sheet + `</sheetData></worksheet>`,
	}
}

func TestReadsWhatExcelWrites(t *testing.T) {
	file, err := open(pack(t, byExcel(
		`<row r="2"><c r="A2" t="s"><v>0</v></c><c r="B2" t="s"><v>1</v></c><c r="D2" s="3"/><c r="E2"><v>1.5E3</v></c></row>`+
			`<row r="3" spans="1:2"/>`+
			`<row r="5"><c r="A5" t="s"><v>2</v></c><c r="B5"><f t="shared" ref="B5:C6" si="0">A5*$A$1+Hoja2!B5+LOG10(3)+"A5"</f><v>7</v></c>`+
			`<c r="C5" t="e"><f t="shared" si="0"/><v>#DIV/0!</v></c></row>`+
			`<row><c><f>A1</f></c><c t="b"><v>1</v></c><c t="str"><f>A1&amp;"x"</f><v>x</v></c></row>`)))
	if err != nil {
		t.Fatal(err)
	}
	if got := file.Sheets(); !slices.Equal(got, []string{"Hoja & 1"}) {
		t.Errorf("sheets = %q", got)
	}
	rows, err := collect(file, "Hoja & 1")
	if err != nil {
		t.Fatal(err)
	}
	want := []Row{
		{2, []Value{{IsText, "Yerba", ""}, {IsText, "Café ", ""}, {}, {}, {IsNumber, "1.5E3", ""}}},
		{5, []Value{
			{IsText, "a\rb_x0041_", ""},
			{IsNumber, "7", `A5*$A$1+Hoja2!B5+LOG10(3)+"A5"`},
			{IsError, "#DIV/0!", `B5*$A$1+Hoja2!C5+LOG10(3)+"A5"`},
		}},
		{6, []Value{{Empty, "", "A1"}, {IsBool, "1", ""}, {IsText, "x", `A1&"x"`}}},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("got  %+v\nwant %+v", rows, want)
	}
}

func TestRejectsWhatItCannotRead(t *testing.T) {
	without := func(name string) []byte {
		parts := byExcel("")
		delete(parts, name)
		return pack(t, parts)
	}
	tests := map[string]struct {
		content []byte
		want    error
	}{
		"empty":         {nil, ErrInvalid},
		"csv":           {[]byte("Nombre;Precio\nYerba;1500\n"), ErrInvalid},
		"another zip":   {pack(t, map[string]string{"a.txt": "a"}), ErrInvalid},
		"without texts": {without("xl/sharedStrings.xml"), ErrInvalid},
		"without sheet": {without("xl/workbook.xml"), ErrInvalid},
		"old":           {append(slices.Clone(oldFile), 1, 2, 3), ErrOld},
	}
	for name, tt := range tests {
		if _, err := open(tt.content); !errors.Is(err, tt.want) {
			t.Errorf("%s: err = %v, want %v", name, err, tt.want)
		}
	}
	for name, sheet := range map[string]string{
		"a cell that is not one": `<row r="1"><c r="ÑÑ1"><v>1</v></c></row>`,
		"a text that is not":     `<row r="1"><c r="A1" t="s"><v>99</v></c></row>`,
		"cut":                    `<row r="1"><c`,
	} {
		file, err := open(pack(t, byExcel(sheet)))
		if err == nil {
			_, err = collect(file, "Hoja & 1")
		}
		if !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v, want %v", name, err, ErrInvalid)
		}
	}
}

func TestASmallFileCannotFillTheMemory(t *testing.T) {
	parts := byExcel("")
	parts["xl/sharedStrings.xml"] = "<sst>" + strings.Repeat(" ", maxTextBytes+1) + "</sst>"
	if _, err := open(pack(t, parts)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("err = %v, want %v", err, ErrTooLarge)
	}
}

func TestReadsNoMoreThanWhatIsAskedFor(t *testing.T) {
	file, err := open(pack(t, byExcel(`<row><c><v>1</v></c></row><row><c><v>2</v></c></row><row><c r="ÑÑ1"/></row>`)))
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, err := range file.Rows("Hoja & 1") {
		if err != nil {
			t.Fatal(err)
		}
		if count++; count == 2 {
			break
		}
	}
	if _, err := collect(file, "Hoja & 1"); !errors.Is(err, ErrInvalid) {
		t.Errorf("err = %v, want that of the last row", err)
	}
}

func TestDoesNotWriteAFileThatLacksSomething(t *testing.T) {
	failed := errors.New("no database")
	columns := []Column{{Title: "A", Width: 9}}
	tests := map[string]Sheet{
		"fewer rows": {Name: "Hoja", Columns: columns, RowCount: 2, Rows: rowsOf([]Cell{Number("1")})},
		"an error": {Name: "Hoja", Columns: columns, RowCount: 1, Rows: func(yield func([]Cell, error) bool) {
			yield(nil, failed)
		}},
	}
	for name, sheet := range tests {
		if err := Write(&bytes.Buffer{}, Workbook{Sheets: []Sheet{sheet}}); err == nil {
			t.Errorf("%s: it was written", name)
		}
	}
	if err := Write(&bytes.Buffer{}, Workbook{Sheets: []Sheet{tests["an error"]}}); !errors.Is(err, failed) {
		t.Errorf("err = %v, want %v", err, failed)
	}
}

func TestReadsWhatItWrites(t *testing.T) {
	cells := [][]Cell{{Text("=1+1"), Number("-1.5"), Formula(`A1&"<"`, "3")}, {{}, Text(" _x0041_\x01 "), {}}}
	var written bytes.Buffer
	err := Write(&written, Workbook{Sheets: []Sheet{{
		Name: "D'Artagnan & Cía", Columns: []Column{{Title: "A", Width: 9}, {Title: "B", Width: 9, Format: AsText}, {Title: "C", Width: 9}},
		RowCount: 2, Rows: rowsOf(cells...), Note: "nota", IsLocked: true,
	}}})
	if err != nil {
		t.Fatal(err)
	}
	file, err := open(written.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	rows, err := collect(file, "D'Artagnan & Cía")
	if err != nil {
		t.Fatal(err)
	}
	want := []Row{
		{1, []Value{{IsText, "A", ""}, {IsText, "B", ""}, {IsText, "C", ""}}},
		{2, []Value{{IsText, "=1+1", ""}, {IsNumber, "-1.5", ""}, {IsNumber, "3", `A1&"<"`}}},
		{3, []Value{{}, {IsText, " _x0041_\uFFFD ", ""}}},
		{5, []Value{{IsText, "nota", ""}}},
	}
	if !reflect.DeepEqual(rows, want) {
		t.Errorf("got  %+v\nwant %+v", rows, want)
	}
}

func TestColumnLetters(t *testing.T) {
	for number, letters := range map[int]string{0: "A", 25: "Z", 26: "AA", 701: "ZZ", 702: "AAA", 16383: "XFD"} {
		back, isRight := columnNumber(letters)
		if got := ColumnLetters(number); got != letters || back != number || !isRight {
			t.Errorf("%d is %s, and %s is %d", number, got, letters, back)
		}
	}
}

func FuzzOpen(f *testing.F) {
	f.Add([]byte("PK"))
	f.Fuzz(func(t *testing.T, content []byte) {
		if file, err := open(content); err == nil {
			for _, sheet := range file.Sheets() {
				_, _ = collect(file, sheet)
			}
		}
	})
}
