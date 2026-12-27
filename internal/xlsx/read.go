package xlsx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"iter"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var (
	// ErrInvalid means that it is not a file of Excel, or that it is damaged.
	ErrInvalid = errors.New("it is not an .xlsx file")
	// ErrOld means that it is of the format from before 2007, or that it has a password.
	ErrOld = errors.New("it is an .xls file, or it has a password")
	// ErrTooLarge means that it has more than what is read.
	ErrTooLarge = errors.New("the file is too large")
)

const (
	// These bound what a small file can grow to. The rows of a sheet pass one by one, but the texts that they share are all in
	// memory, because any of them can be in any cell.
	maxPartBytes = 400 << 20
	maxTextBytes = 100 << 20
	// MaxReadColumns are those that are read. What is in a later one is ignored.
	MaxReadColumns = 100
)

// oldFile is how a file of the old format starts. One of the new format with a password is inside one of those.
var oldFile = []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}

// File is one to read.
type File struct {
	parts  map[string]*zip.File
	sheets []sheetPart
	texts  []string
}

type sheetPart struct{ name, path string }

// Row is one that has something.
type Row struct {
	// Number is the one that Excel shows.
	Number int
	// Values are by column. The last ones may be missing.
	Values []Value
}

// Value is what a cell has.
type Value struct {
	Kind ValueKind
	// Text is as the user sees it only for a text. A number has a point for the decimals, and may have an exponent.
	Text string
	// Formula is without the =. It is empty if there is none.
	Formula string
}

type ValueKind int

const (
	// Empty may still have a formula, whose result the program that wrote the file did not calculate.
	Empty ValueKind = iota
	IsText
	IsNumber
	IsBool
	// IsError is as when dividing by 0.
	IsError
)

// Column returns an empty value for a cell that is not there.
func (r Row) Column(column int) Value {
	if column < 0 || column >= len(r.Values) {
		return Value{}
	}
	return r.Values[column]
}

// Open reads which sheets there are, and the texts that they share. The rest of the content is read later, so it has to stay
// there meanwhile.
func Open(content io.ReaderAt, size int64) (*File, error) {
	start := make([]byte, len(oldFile))
	if _, err := content.ReadAt(start, 0); err == nil && bytes.Equal(start, oldFile) {
		return nil, ErrOld
	}
	archive, err := zip.NewReader(content, size)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	file := &File{parts: make(map[string]*zip.File, len(archive.File))}
	for _, part := range archive.File {
		file.parts[strings.ToLower(strings.TrimPrefix(part.Name, "/"))] = part
	}
	if err := file.readSheets(); err != nil {
		return nil, err
	}
	return file, nil
}

type relation struct {
	ID     string `xml:"Id,attr"`
	Type   string `xml:"Type,attr"`
	Target string `xml:"Target,attr"`
}

// relations returns where the parts that another one uses are.
func (f *File) relations(part string) ([]relation, error) {
	var read struct {
		Relations []relation `xml:"Relationship"`
	}
	dir, name := path.Split(part)
	if err := f.decode(dir+"_rels/"+name+".rels", &read); err != nil {
		return nil, err
	}
	for i, found := range read.Relations {
		if strings.HasPrefix(found.Target, "/") {
			read.Relations[i].Target = strings.TrimPrefix(found.Target, "/")
		} else {
			read.Relations[i].Target = path.Join(dir, found.Target)
		}
	}
	return read.Relations, nil
}

func (f *File) readSheets() error {
	roots, err := f.relations("")
	if err != nil {
		return err
	}
	book := "xl/workbook.xml"
	for _, root := range roots {
		if strings.HasSuffix(root.Type, "/officeDocument") {
			book = root.Target
		}
	}
	var workbook struct {
		Sheets []struct {
			Name string `xml:"name,attr"`
			// The two formats of Excel have it in different namespaces.
			Attributes []xml.Attr `xml:",any,attr"`
		} `xml:"sheets>sheet"`
	}
	if err := f.decode(book, &workbook); err != nil {
		return err
	}
	relations, err := f.relations(book)
	if err != nil {
		return err
	}
	targets := make(map[string]string, len(relations))
	for _, found := range relations {
		switch {
		case strings.HasSuffix(found.Type, "/worksheet"):
			targets[found.ID] = found.Target
		case strings.HasSuffix(found.Type, "/sharedStrings"):
			if err := f.readTexts(found.Target); err != nil {
				return err
			}
		}
	}
	for _, sheet := range workbook.Sheets {
		for _, attribute := range sheet.Attributes {
			// One that only has a chart is not there.
			if target, isSheet := targets[attribute.Value]; attribute.Name.Local == "id" && isSheet {
				f.sheets = append(f.sheets, sheetPart{sheet.Name, target})
			}
		}
	}
	if len(f.sheets) == 0 {
		return fmt.Errorf("%w: it has no sheets", ErrInvalid)
	}
	return nil
}

// Sheets returns the names of those that there are, which is at least one.
func (f *File) Sheets() []string {
	names := make([]string, len(f.sheets))
	for i, sheet := range f.sheets {
		names[i] = sheet.name
	}
	return names
}

// open returns the decoder of a part, which counts what it reads.
func (f *File) open(name string, maxBytes int64) (*xml.Decoder, func() error, error) {
	part := f.parts[strings.ToLower(name)]
	if part == nil {
		return nil, nil, fmt.Errorf("%w: it lacks %s", ErrInvalid, name)
	}
	reader, err := part.Open()
	if err != nil {
		return nil, nil, fmt.Errorf("%w: open %s: %w", ErrInvalid, name, err)
	}
	return xml.NewDecoder(&bounded{reader: reader, left: maxBytes}), reader.Close, nil
}

type bounded struct {
	reader io.Reader
	left   int64
}

func (b *bounded) Read(buffer []byte) (int, error) {
	count, err := b.reader.Read(buffer)
	b.left -= int64(count)
	if b.left < 0 {
		return 0, ErrTooLarge
	}
	return count, err
}

func (f *File) decode(name string, target any) error {
	decoder, closePart, err := f.open(name, maxTextBytes)
	if err != nil {
		return err
	}
	defer closePart()
	if err := decoder.Decode(target); err != nil {
		return invalid(name, err)
	}
	return nil
}

func invalid(name string, err error) error {
	if errors.Is(err, ErrTooLarge) {
		return err
	}
	return fmt.Errorf("%w: read %s: %w", ErrInvalid, name, err)
}

// textPart is a text, which may be in pieces with different formats. What tells how it is pronounced is left out.
type textPart struct {
	Text  string `xml:"t"`
	Parts []struct {
		Text string `xml:"t"`
	} `xml:"r"`
}

func (t textPart) String() string {
	text := t.Text
	for _, part := range t.Parts {
		text += part.Text
	}
	return unescapeCodes(text)
}

func (f *File) readTexts(name string) error {
	return f.each(name, "si", maxTextBytes, func(decoder *xml.Decoder, start xml.StartElement) error {
		var text textPart
		if err := decoder.DecodeElement(&text, &start); err != nil {
			return err
		}
		f.texts = append(f.texts, text.String())
		return nil
	})
}

// each reads the elements with a name, one at a time.
func (f *File) each(name, element string, maxBytes int64, read func(*xml.Decoder, xml.StartElement) error) error {
	decoder, closePart, err := f.open(name, maxBytes)
	if err != nil {
		return err
	}
	defer closePart()
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if start, isStart := token.(xml.StartElement); err == nil && isStart && start.Name.Local == element {
			err = read(decoder, start)
		}
		if errors.Is(err, errStopped) {
			return nil
		}
		if err != nil {
			return invalid(name, err)
		}
	}
}

// errStopped means that whoever asked for the rows has enough.
var errStopped = errors.New("stopped")

type rowPart struct {
	Number int        `xml:"r,attr"`
	Cells  []cellPart `xml:"c"`
}

type cellPart struct {
	Reference string   `xml:"r,attr"`
	Type      string   `xml:"t,attr"`
	Value     *string  `xml:"v"`
	Inline    textPart `xml:"is"`
	Formula   *struct {
		Text  string `xml:",chardata"`
		Type  string `xml:"t,attr"`
		Group string `xml:"si,attr"`
	} `xml:"f"`
}

// sharedFormula is written only in the first of the cells that have it.
type sharedFormula struct {
	text        string
	column, row int
}

// Rows reads those of a sheet that have something, one by one, so that they are never in memory together. After an error there
// are no more.
func (f *File) Rows(sheet string) iter.Seq2[Row, error] {
	return func(yield func(Row, error) bool) {
		at := slices.IndexFunc(f.sheets, func(part sheetPart) bool { return part.name == sheet })
		if at < 0 {
			yield(Row{}, fmt.Errorf("%w: it has no sheet %q", ErrInvalid, sheet))
			return
		}
		shared := make(map[string]sharedFormula)
		number := 0
		err := f.each(f.sheets[at].path, "row", maxPartBytes, func(decoder *xml.Decoder, start xml.StartElement) error {
			var part rowPart
			if err := decoder.DecodeElement(&part, &start); err != nil {
				return err
			}
			// The numbers may be missing, and then they are one after the other.
			number++
			if part.Number > 0 {
				number = part.Number
			}
			row, err := f.newRow(number, part.Cells, shared)
			if err != nil || len(row.Values) == 0 {
				return err
			}
			if !yield(row, nil) {
				return errStopped
			}
			return nil
		})
		if err != nil {
			yield(Row{}, err)
		}
	}
}

func (f *File) newRow(number int, cells []cellPart, shared map[string]sharedFormula) (Row, error) {
	row := Row{Number: number}
	column := -1
	for _, part := range cells {
		column++
		if part.Reference != "" {
			var isRight bool
			if column, isRight = columnNumber(strings.TrimRight(part.Reference, "0123456789")); !isRight {
				return Row{}, fmt.Errorf("unexpected cell %q", part.Reference)
			}
		}
		if column >= MaxReadColumns {
			continue
		}
		value, err := f.newValue(part)
		if err != nil {
			return Row{}, err
		}
		if formula := part.Formula; formula != nil {
			value.Formula = strings.TrimSpace(formula.Text)
			if formula.Type == "shared" && value.Formula != "" {
				shared[formula.Group] = sharedFormula{value.Formula, column, number}
			} else if first, exists := shared[formula.Group]; formula.Type == "shared" && exists {
				value.Formula = Move(first.text, column-first.column, number-first.row)
			}
		}
		if value == (Value{}) {
			continue
		}
		for len(row.Values) <= column {
			row.Values = append(row.Values, Value{})
		}
		row.Values[column] = value
	}
	return row, nil
}

func (f *File) newValue(part cellPart) (Value, error) {
	text := ""
	if part.Value != nil {
		text = *part.Value
	}
	switch part.Type {
	case "s":
		if part.Value == nil {
			return Value{}, nil
		}
		index, err := strconv.Atoi(strings.TrimSpace(text))
		if err != nil || index < 0 || index >= len(f.texts) {
			return Value{}, fmt.Errorf("there is no text %q", text)
		}
		return newText(f.texts[index]), nil
	case "inlineStr":
		return newText(part.Inline.String()), nil
	case "str", "d":
		return newText(unescapeCodes(text)), nil
	case "b":
		return Value{Kind: IsBool, Text: text}, nil
	case "e":
		return Value{Kind: IsError, Text: text}, nil
	default:
		if text = strings.TrimSpace(text); text == "" {
			return Value{}, nil
		}
		return Value{Kind: IsNumber, Text: text}, nil
	}
}

func newText(text string) Value {
	if strings.TrimSpace(text) == "" {
		return Value{}
	}
	return Value{Kind: IsText, Text: text}
}

// code is how Excel writes what XML cannot have, such as _x000D_.
var code = regexp.MustCompile(`_x[0-9A-Fa-f]{4}_`)

func unescapeCodes(text string) string {
	return code.ReplaceAllStringFunc(text, func(found string) string {
		value, _ := strconv.ParseUint(found[2:6], 16, 16)
		return string(rune(value))
	})
}

// piece matches what must not be taken for a reference, or one, such as $B12. The texts and the names of the sheets are
// between quotes.
var piece = regexp.MustCompile(`"[^"]*"|'[^']*'|[\p{L}_\\][\p{L}\p{N}_.\\]*\(|\$?[A-Za-z]{1,3}\$?[0-9]+\b|[\p{L}_\\$][\p{L}\p{N}_.\\$]*`)

var reference = regexp.MustCompile(`^(\$?)([A-Za-z]{1,3})(\$?)([0-9]+)$`)

// Move returns a formula as Excel writes it when it is copied to another cell, some columns and rows away. The references
// without a $ move with it.
func Move(formula string, columns, rows int) string {
	return piece.ReplaceAllStringFunc(formula, func(found string) string {
		parts := reference.FindStringSubmatch(found)
		if parts == nil {
			return found
		}
		column, isRight := columnNumber(parts[2])
		row, err := strconv.Atoi(parts[4])
		if !isRight || err != nil {
			return found
		}
		if parts[1] == "" {
			column += columns
		}
		if parts[3] == "" {
			row += rows
		}
		if column < 0 || row < 1 {
			return "#REF!"
		}
		return parts[1] + ColumnLetters(column) + parts[3] + strconv.Itoa(row)
	})
}
