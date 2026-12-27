package xlsx

import (
	"archive/zip"
	"bufio"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	xmlHeader     = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"
	mainNamespace = "http://schemas.openxmlformats.org/spreadsheetml/2006/main"
	relationships = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	packageTypes  = "http://schemas.openxmlformats.org/package/2006"
)

// headerStyle is the one after those of the formats, in styles.
const headerStyle = int(Time) + 1

// styles has a style for each Format, in the same order, and then that of the titles. The numbers from 164 on are of this
// file, and the others are those that Excel shows in the way of each country.
const styles = xmlHeader + `<styleSheet xmlns="` + mainNamespace + `">` +
	`<numFmts count="1"><numFmt numFmtId="164" formatCode="&quot;$&quot;\ #,##0.00"/></numFmts>` +
	`<fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts>` +
	`<fills count="3"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill>` +
	`<fill><patternFill patternType="solid"><fgColor rgb="FFDCE9E1"/><bgColor indexed="64"/></patternFill></fill></fills>` +
	`<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>` +
	`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
	`<cellXfs count="8">` +
	`<xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/>` +
	`<xf numFmtId="49" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>` +
	`<xf numFmtId="3" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>` +
	`<xf numFmtId="164" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>` +
	`<xf numFmtId="10" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>` +
	`<xf numFmtId="14" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>` +
	`<xf numFmtId="20" fontId="0" fillId="0" borderId="0" xfId="0" applyNumberFormat="1"/>` +
	`<xf numFmtId="0" fontId="1" fillId="2" borderId="0" xfId="0" applyFont="1" applyFill="1"/>` +
	`</cellXfs>` +
	`<cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles>` +
	`</styleSheet>`

// Write writes a file. If it fails, what is already in the target is not one.
func Write(target io.Writer, book Workbook) error {
	archive := zip.NewWriter(target)
	parts := []struct{ path, content string }{
		{"[Content_Types].xml", contentTypes(len(book.Sheets))},
		{"_rels/.rels", xmlHeader + `<Relationships xmlns="` + packageTypes + `/relationships">` +
			`<Relationship Id="rId1" Type="` + relationships + `/officeDocument" Target="xl/workbook.xml"/></Relationships>`},
		{"xl/workbook.xml", workbookPart(book)},
		{"xl/_rels/workbook.xml.rels", workbookRelations(len(book.Sheets))},
		{"xl/styles.xml", styles},
	}
	for _, part := range parts {
		file, err := archive.Create(part.path)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(file, part.content); err != nil {
			return err
		}
	}
	for i, sheet := range book.Sheets {
		if sheet.RowCount >= MaxRows {
			return fmt.Errorf("%d rows do not fit in the sheet %s", sheet.RowCount, sheet.Name)
		}
		file, err := archive.Create(fmt.Sprintf("xl/worksheets/sheet%d.xml", i+1))
		if err != nil {
			return err
		}
		buffered := bufio.NewWriter(file)
		if err := errors.Join(writeSheet(buffered, sheet, i == 0), buffered.Flush()); err != nil {
			return fmt.Errorf("write the sheet %s: %w", sheet.Name, err)
		}
	}
	return archive.Close()
}

func contentTypes(sheetCount int) string {
	var text strings.Builder
	text.WriteString(xmlHeader + `<Types xmlns="` + packageTypes + `/content-types">` +
		`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
		`<Default Extension="xml" ContentType="application/xml"/>`)
	const spreadsheet = "application/vnd.openxmlformats-officedocument.spreadsheetml."
	fmt.Fprintf(&text, `<Override PartName="/xl/workbook.xml" ContentType="%ssheet.main+xml"/>`, spreadsheet)
	fmt.Fprintf(&text, `<Override PartName="/xl/styles.xml" ContentType="%sstyles+xml"/>`, spreadsheet)
	for i := range sheetCount {
		fmt.Fprintf(&text, `<Override PartName="/xl/worksheets/sheet%d.xml" ContentType="%sworksheet+xml"/>`, i+1, spreadsheet)
	}
	text.WriteString(`</Types>`)
	return text.String()
}

func workbookPart(book Workbook) string {
	var text strings.Builder
	text.WriteString(xmlHeader + `<workbook xmlns="` + mainNamespace + `" xmlns:r="` + relationships + `"><sheets>`)
	for i, sheet := range book.Sheets {
		fmt.Fprintf(&text, `<sheet name="%s" sheetId="%d" r:id="rId%d"/>`, escape(sheet.Name), i+1, i+1)
	}
	text.WriteString(`</sheets><definedNames>`)
	for i, sheet := range book.Sheets {
		// Excel needs it for the filter to be complete.
		fmt.Fprintf(&text, `<definedName name="_xlnm._FilterDatabase" localSheetId="%d" hidden="1">'%s'!%s</definedName>`,
			i, escape(strings.ReplaceAll(sheet.Name, "'", "''")), sheet.area("$"))
	}
	for _, name := range book.Names {
		fmt.Fprintf(&text, `<definedName name="%s">%s</definedName>`, escape(name.Name), escape(name.Refers))
	}
	text.WriteString(`</definedNames></workbook>`)
	return text.String()
}

func workbookRelations(sheetCount int) string {
	var text strings.Builder
	text.WriteString(xmlHeader + `<Relationships xmlns="` + packageTypes + `/relationships">`)
	for i := range sheetCount {
		fmt.Fprintf(&text, `<Relationship Id="rId%d" Type="%s/worksheet" Target="worksheets/sheet%d.xml"/>`, i+1, relationships, i+1)
	}
	fmt.Fprintf(&text, `<Relationship Id="rId%d" Type="%s/styles" Target="styles.xml"/></Relationships>`, sheetCount+1, relationships)
	return text.String()
}

// area is that of the titles and the rows. The hidden columns are in it too, so that sorting moves whole rows.
func (s Sheet) area(fixed string) string {
	return fmt.Sprintf("%sA%s1:%s%s%s%d", fixed, fixed, fixed, ColumnLetters(len(s.Columns)-1), fixed, s.RowCount+1)
}

// writeSheet returns only the errors of the rows. Those of writing are left to the last Flush.
func writeSheet(out *bufio.Writer, sheet Sheet, isFirst bool) error {
	fmt.Fprint(out, xmlHeader, `<worksheet xmlns="`, mainNamespace, `"><sheetViews><sheetView `)
	if isFirst {
		fmt.Fprint(out, `tabSelected="1" `)
	}
	fmt.Fprint(out, `workbookViewId="0"><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/>`,
		`<selection pane="bottomLeft" activeCell="A2" sqref="A2"/></sheetView></sheetViews><cols>`)
	for i, column := range sheet.Columns {
		fmt.Fprintf(out, `<col min="%d" max="%d" width="%d" style="%d" customWidth="1"`, i+1, i+1, column.Width, column.Format)
		if column.IsHidden {
			fmt.Fprint(out, ` hidden="1"`)
		}
		fmt.Fprint(out, `/>`)
	}
	fmt.Fprint(out, `</cols><sheetData><row r="1">`)
	for i, column := range sheet.Columns {
		writeCell(out, i, 1, headerStyle, Text(column.Title))
	}
	fmt.Fprint(out, `</row>`)
	number := 1
	for row, err := range sheet.Rows {
		if err != nil {
			return err
		}
		number++
		fmt.Fprintf(out, `<row r="%d">`, number)
		for i, cell := range row {
			writeCell(out, i, number, int(sheet.Columns[i].Format), cell)
		}
		fmt.Fprint(out, `</row>`)
	}
	if number-1 != sheet.RowCount {
		return fmt.Errorf("it has %d rows, and there were %d", number-1, sheet.RowCount)
	}
	if sheet.Note != "" {
		fmt.Fprintf(out, `<row r="%d">`, number+2)
		writeCell(out, 0, number+2, int(General), Text(sheet.Note))
		fmt.Fprint(out, `</row>`)
	}
	fmt.Fprint(out, `</sheetData>`)
	if sheet.IsLocked {
		fmt.Fprint(out, `<sheetProtection sheet="1" objects="1" scenarios="1" formatColumns="0" sort="0" autoFilter="0"/>`)
	}
	fmt.Fprintf(out, `<autoFilter ref="%s"/>`, sheet.area(""))
	for i, column := range sheet.Columns {
		if column.Format == AsText && sheet.RowCount > 0 {
			// Without this Excel marks each barcode as a mistake.
			letters := ColumnLetters(i)
			fmt.Fprintf(out, `<ignoredErrors><ignoredError sqref="%s2:%s%d" numberStoredAsText="1"/></ignoredErrors>`,
				letters, letters, sheet.RowCount+1)
			break
		}
	}
	fmt.Fprint(out, `</worksheet>`)
	return nil
}

func writeCell(out *bufio.Writer, column, row, style int, cell Cell) {
	if cell == (Cell{}) {
		return
	}
	fmt.Fprintf(out, `<c r="%s%d" s="%d"`, ColumnLetters(column), row, style)
	if cell.text != nil {
		// A text is never a formula, even if it starts with =.
		fmt.Fprintf(out, ` t="inlineStr"><is><t xml:space="preserve">%s</t></is></c>`, escape(cut(*cell.text)))
		return
	}
	fmt.Fprint(out, `>`)
	if cell.formula != "" {
		fmt.Fprintf(out, `<f>%s</f>`, escape(cell.formula))
	}
	if cell.value != "" {
		fmt.Fprintf(out, `<v>%s</v>`, escape(cell.value))
	}
	fmt.Fprint(out, `</c>`)
}

func cut(text string) string {
	if utf8.RuneCountInString(text) <= MaxTextChars {
		return text
	}
	return string([]rune(text)[:MaxTextChars])
}

func escape(text string) string {
	var escaped strings.Builder
	// It never fails, and changes what XML cannot have.
	_ = xml.EscapeText(&escaped, []byte(escapeCodes(text)))
	return escaped.String()
}

// escapeCodes changes a text that looks like a code of Excel, such as _x0041_, which it would show as an A.
func escapeCodes(text string) string {
	return code.ReplaceAllStringFunc(text, func(found string) string { return "_x005F" + found })
}

// Cents writes an amount of money for a Number.
func Cents(cents int64) string {
	sign := ""
	if cents < 0 {
		sign, cents = "-", -cents
	}
	if cents%100 == 0 {
		return sign + strconv.FormatInt(cents/100, 10)
	}
	return fmt.Sprintf("%s%d.%02d", sign, cents/100, cents%100)
}
