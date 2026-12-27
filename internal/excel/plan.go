package excel

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"iter"
	"maps"
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"pos/internal/barcodes"
	"pos/internal/formula"
	"pos/internal/products"
	"pos/internal/store"
	"pos/internal/variables"
	"pos/internal/xlsx"
)

// Choices are what the user says about a file.
type Choices struct {
	// Sheet is empty to use the one that looks like a list of products.
	Sheet string
	// Columns is nil to use what the titles say.
	Columns Columns
	// SameNames is for the products without a barcode to tell them by. It is empty until the user answers.
	SameNames SameNames
	// CountsStock takes the quantities of a file that the POS did not make for a count of what there is. Otherwise only the new
	// products have them.
	CountsStock bool
}

// check returns ErrInvalid if the app could not have asked for these.
func (c Choices) check() error {
	if !slices.Contains([]SameNames{"", SameNamesUpdate, SameNamesCreate, SameNamesSkip}, c.SameNames) {
		return fmt.Errorf("%w: unknown answer %q", ErrInvalid, c.SameNames)
	}
	used := make(map[int]bool)
	for field, column := range c.Columns {
		if !slices.Contains(Fields, field) || column < 0 || used[column] {
			return fmt.Errorf("%w: %q cannot be column %d", ErrInvalid, field, column)
		}
		used[column] = true
	}
	return nil
}

// SameNames says what to do with a row whose product is only known by its name.
type SameNames string

const (
	SameNamesUpdate SameNames = "update"
	SameNamesCreate SameNames = "create"
	SameNamesSkip   SameNames = "skip"
)

// Plan is what an import does. Nothing is saved until Import.
type Plan struct {
	Sheets  []string
	Sheet   string
	Columns []Column
	Chosen  Columns
	// IsExported tells whether the POS made the file, so it is known which cells the user changed.
	IsExported bool
	// Rows are those that do something, or that have a problem, but at most RowLimit of each kind. Those with a warning come
	// first when they do not all fit.
	Rows []Row
	// Counts has how many there are of each kind.
	Counts map[Kind]int
	// SameCount is how many products stay as they are.
	SameCount int
	// SameNameCount is how many rows wait for SameNames, or had to.
	SameNameCount int
	// OtherStockCount is how many products have another quantity in a file that the POS did not make.
	OtherStockCount int
	// ChangedVariables are the names of those that have another value in the file. They are not imported.
	ChangedVariables []string
	// Digest changes if anything of what the user sees here does.
	Digest string
}

// RowLimit is how many rows of each kind a plan has, so that a long file is not in memory.
const RowLimit = 200

type Kind string

const (
	KindNew     Kind = "new"
	KindChanged Kind = "changed"
	// KindQuestion is for a row that waits for SameNames.
	KindQuestion Kind = "question"
	// KindProblem is for one that is not imported.
	KindProblem Kind = "problem"
)

// Row is what the import does with one of the file.
type Row struct {
	// File is the place of its file among those that were chosen.
	File int
	// Number is the one that Excel shows.
	Number int
	Kind   Kind
	// Before is nil for a new product.
	Before *State
	// After is as much as it could be read, if there is a problem.
	After    State
	Problem  *Problem
	Warnings []Warning

	productID string
	details   products.Details
}

// State is how a product is before or after the import.
type State struct {
	Name       string
	Barcode    string
	CostCents  *int64
	Formula    string
	PriceCents *int64
	Quantity   int64
}

// Problem is why a row is not imported.
type Problem struct {
	Code ProblemCode
	// Text is what is wrong, or the name of the other product. It may be empty.
	Text string
	// FormulaCode is only for ProblemFormula.
	FormulaCode formula.ErrorCode
	// File and Row are those of the other one, for ProblemRepeated.
	File, Row int
}

type ProblemCode string

const (
	ProblemNameMissing     ProblemCode = "name_missing"
	ProblemNameLong        ProblemCode = "name_long"
	ProblemNameAmbiguous   ProblemCode = "name_ambiguous"
	ProblemBarcodeDamaged  ProblemCode = "barcode_damaged"
	ProblemBarcodeTaken    ProblemCode = "barcode_taken"
	ProblemBarcodeRepeated ProblemCode = "barcode_repeated"
	ProblemCost            ProblemCode = "cost"
	ProblemPriceMissing    ProblemCode = "price_missing"
	ProblemPrice           ProblemCode = "price"
	ProblemFormula         ProblemCode = "formula"
	ProblemQuantity        ProblemCode = "quantity"
	ProblemQuantityLow     ProblemCode = "quantity_low"
	ProblemDeleted         ProblemCode = "deleted"
	ProblemRepeated        ProblemCode = "repeated"
)

func (p *Problem) Error() string { return fmt.Sprintf("%s: %q", p.Code, p.Text) }

// Warning is what the user should look at before importing a row.
type Warning struct {
	Code WarningCode
	// Text is the formula, for WarningFormulaLost and WarningFormulaUnknown.
	Text string
	// Cents is the price of the file, for WarningOtherPrice.
	Cents int64
}

type WarningCode string

const (
	// WarningFormulaLost is for a formula that a fixed price replaces.
	WarningFormulaLost WarningCode = "formula_lost"
	// WarningFormulaUnknown is for one of Excel that the POS cannot have, so only its result is kept.
	WarningFormulaUnknown WarningCode = "formula_unknown"
	// WarningOtherPrice is for a formula that gives another price in the POS than in the file.
	WarningOtherPrice WarningCode = "other_price"
	// WarningChangedMeanwhile is for what somebody also changed in the POS after making the file.
	WarningChangedMeanwhile WarningCode = "changed_meanwhile"
)

// MaxImportRows is how many rows can be imported together. More of them would leave the shop waiting for minutes.
const MaxImportRows = 200_000

// source is what the user chose, already looked at. The rows are read again each time that they are needed.
type source struct {
	parts []sourcePart
	// columns are the same in all the parts.
	columns Columns
}

type sourcePart struct {
	name  string
	file  *xlsx.File
	sheet string
	table table
}

func readSource(files []Part, choices Choices) (source, error) {
	if err := choices.check(); err != nil {
		return source{}, err
	}
	var read source
	left := MaxImportRows
	for i, file := range files {
		part, err := readPart(file, choices.Sheet, i == 0, left)
		if err != nil {
			return source{}, fmt.Errorf("%s: %w", file.Name, err)
		}
		left -= part.table.rowCount
		if i > 0 && len(part.table.chosen) < 2 && !part.table.hasTitlesOf(read.parts[0].table) {
			// It was cut out of a longer list, so what looks like its titles is a product.
			part.table.titlesAt = 0
		}
		read.parts = append(read.parts, part)
		first := read.parts[0].table
		isOther := part.table.titlesAt > 0 && !maps.Equal(part.table.chosen, first.chosen)
		if isOther || (part.table.exportedColumn >= 0) != (first.exportedColumn >= 0) {
			return source{}, fmt.Errorf("%s: %w", file.Name, ErrPartsDiffer)
		}
	}
	if len(read.parts) == 0 {
		return source{}, fmt.Errorf("%w: there are no files", ErrInvalid)
	}
	read.columns = read.parts[0].table.chosen
	if choices.Columns != nil {
		read.columns = choices.Columns
	}
	return read, nil
}

// readPart uses the sheet that the user chose, which the first file must have.
func readPart(from Part, sheet string, isFirst bool, maxRows int) (sourcePart, error) {
	file, err := xlsx.Open(from.Content, from.Size)
	if err != nil {
		return sourcePart{}, err
	}
	part := sourcePart{name: from.Name, file: file, sheet: sheet}
	if hasSheet := slices.Contains(file.Sheets(), sheet); sheet == "" || !hasSheet && !isFirst {
		if part.sheet, err = chooseSheet(file); err != nil {
			return sourcePart{}, err
		}
	} else if !hasSheet {
		return sourcePart{}, fmt.Errorf("%w: there is no sheet %q", ErrInvalid, sheet)
	}
	part.table, err = readTable(file.Rows(part.sheet), maxRows)
	return part, err
}

// rows reads those with the products, one by one, each with the place where it is.
func (s source) rows() iter.Seq2[place, error] {
	return func(yield func(place, error) bool) {
		for i, part := range s.parts {
			for row, err := range part.file.Rows(part.sheet) {
				if err == nil && row.Number <= part.table.titlesAt {
					continue
				}
				if !yield(place{i, row}, err) {
					return
				}
			}
		}
	}
}

// place is a row of one of the files.
type place struct {
	file int
	row  xlsx.Row
}

// rowID names a row among those of all the files.
type rowID struct{ file, number int }

func (p place) id() rowID { return rowID{p.file, p.row.Number} }

// planner decides what to do with each row. It only reads.
type planner struct {
	source
	choices Choices
	set     variables.Set
	names   names
	// queries finds the products that were deleted or joined.
	queries   *store.Queries
	byID      map[string]products.Product
	byBarcode map[string][]products.Product
	// byShortBarcode is without the zeros at the start, which a number of Excel loses.
	byShortBarcode map[string][]products.Product
	byName         map[string][]products.Product
	// usedIn and barcodeIn are the rows that already have a product, or a barcode.
	usedIn    map[string]rowID
	barcodeIn map[string]rowID
	plan      Plan
	kept      map[Kind]*keptRows
	digest    hash.Hash
}

// keptRows are those that the user sees of a kind.
type keptRows struct{ withWarnings, others []Row }

// newPlan calls use with each row that does something, if it is not nil. What use does to the database has to be only that.
func newPlan(ctx context.Context, queries *store.Queries, read source, choices Choices, use func(Row) error) (Plan, error) {
	set, err := variables.Load(ctx, queries)
	if err != nil {
		return Plan{}, err
	}
	first := read.parts[0]
	p := &planner{
		source: read, choices: choices, set: set, queries: queries,
		byID: make(map[string]products.Product), byBarcode: make(map[string][]products.Product),
		byShortBarcode: make(map[string][]products.Product), byName: make(map[string][]products.Product),
		usedIn: make(map[string]rowID), barcodeIn: make(map[string]rowID),
		kept: make(map[Kind]*keptRows), digest: sha256.New(),
		plan: Plan{
			Sheets: first.file.Sheets(), Sheet: first.sheet, Columns: first.table.columns, Chosen: read.columns,
			IsExported: first.table.exportedColumn >= 0, Counts: make(map[Kind]int),
		},
	}
	p.names, _ = newNames(set)
	for product, err := range products.All(ctx, queries) {
		if err != nil {
			return Plan{}, err
		}
		p.byID[product.ID] = product
		if product.Barcode != "" {
			p.byBarcode[product.Barcode] = append(p.byBarcode[product.Barcode], product)
			short := strings.TrimLeft(product.Barcode, "0")
			p.byShortBarcode[short] = append(p.byShortBarcode[short], product)
		}
		name := products.Searchable(product.Name)
		p.byName[name] = append(p.byName[name], product)
	}
	if p.plan.ChangedVariables, err = p.changedVariables(); err != nil {
		return Plan{}, err
	}
	owners, err := p.findOwners()
	if err != nil {
		return Plan{}, err
	}
	for at, err := range read.rows() {
		if err != nil {
			return Plan{}, err
		}
		previous := p.readExported(at)
		if previous != nil && owners[previous.ID].rowID != at.id() {
			previous = nil
		}
		if err := p.addRow(ctx, at, previous, use); err != nil {
			return Plan{}, err
		}
	}
	for _, rows := range p.kept {
		p.plan.Rows = append(p.plan.Rows, rows.withWarnings...)
		p.plan.Rows = append(p.plan.Rows, rows.others[:min(len(rows.others), RowLimit-len(rows.withWarnings))]...)
	}
	slices.SortFunc(p.plan.Rows, func(a, b Row) int { return cmp.Or(a.File-b.File, a.Number-b.Number) })
	p.plan.Digest = fmt.Sprintf("%x", p.digest.Sum(nil))
	return p.plan, nil
}

// readExported returns what a row had when the file was made, or nil.
func (p *planner) readExported(at place) *exported {
	column := p.parts[at.file].table.exportedColumn
	if column < 0 {
		return nil
	}
	var read exported
	if json.Unmarshal([]byte(at.row.Column(column).Text), &read) != nil || read.ID == "" {
		return nil
	}
	return &read
}

type owner struct {
	rowID
	isAsExported bool
}

// findOwners returns the row of each product that was exported. If somebody copied a row to make another one, only that of the
// product counts.
func (p *planner) findOwners() (map[string]owner, error) {
	owners := make(map[string]owner)
	if p.parts[0].table.exportedColumn < 0 {
		return owners, nil
	}
	for at, err := range p.rows() {
		if err != nil {
			return nil, err
		}
		read := p.readExported(at)
		if read == nil {
			continue
		}
		found := owner{at.id(), p.isAsExported(at.row, *read)}
		if first, isRepeated := owners[read.ID]; !isRepeated || found.isAsExported && !first.isAsExported {
			owners[read.ID] = found
		}
	}
	return owners, nil
}

func (p *planner) isAsExported(row xlsx.Row, previous exported) bool {
	barcode, _ := p.readBarcode(p.cell(row, FieldBarcode), &previous)
	return barcode == previous.Barcode && readName(p.cell(row, FieldName)) == previous.Name
}

func (p *planner) has(field Field) bool {
	_, isChosen := p.columns[field]
	return isChosen
}

func (p *planner) cell(row xlsx.Row, field Field) xlsx.Value {
	column, isChosen := p.columns[field]
	if !isChosen {
		return xlsx.Value{}
	}
	return row.Column(column)
}

// addRow returns an error only if the database cannot be read.
func (p *planner) addRow(ctx context.Context, at place, previous *exported, use func(Row) error) error {
	row := at.row
	isEmpty := true
	for _, field := range Fields {
		isEmpty = isEmpty && p.cell(row, field) == (xlsx.Value{})
	}
	if isEmpty {
		return nil
	}
	planned := Row{File: at.file, Number: row.Number, After: State{Name: readName(p.cell(row, FieldName))}}
	err := p.decide(ctx, row, previous, &planned)
	var problem *Problem
	switch {
	case errors.As(err, &problem):
		planned.Kind, planned.Problem, planned.Warnings = KindProblem, problem, nil
	case err != nil:
		return err
	case planned.Kind == "":
		p.plan.SameCount++
		return nil
	}
	p.plan.Counts[planned.Kind]++
	kept := p.kept[planned.Kind]
	if kept == nil {
		kept = &keptRows{}
		p.kept[planned.Kind] = kept
	}
	if list := &kept.others; len(planned.Warnings) > 0 {
		list = &kept.withWarnings
		if len(*list) < RowLimit {
			*list = append(*list, planned)
		}
	} else if len(*list) < RowLimit {
		*list = append(*list, planned)
	}
	if err := p.sumUp(planned); err != nil {
		return err
	}
	if use == nil || planned.Kind != KindNew && planned.Kind != KindChanged {
		return nil
	}
	return use(planned)
}

// decide leaves the row without a kind if there is nothing to do.
func (p *planner) decide(ctx context.Context, row xlsx.Row, previous *exported, planned *Row) error {
	current, previous, err := p.findExported(ctx, previous)
	isDeleted := false
	if problem := (*Problem)(nil); errors.As(err, &problem) {
		// It is only a problem if the user changed something in it.
		isDeleted = true
	} else if err != nil {
		return err
	}
	barcode, isRight := p.readBarcode(p.cell(row, FieldBarcode), previous)
	if !isRight {
		return &Problem{Code: ProblemBarcodeDamaged, Text: p.cell(row, FieldBarcode).Text}
	}
	if isDeleted {
		if p.isUntouched(row, previous) {
			return nil
		}
		return &Problem{Code: ProblemDeleted, Text: previous.Name}
	}
	if current == nil {
		current, err = p.find(barcode, planned.After.Name)
		if err != nil {
			return err
		}
		if current != nil && (barcode == "" || current.Barcode != barcode) {
			p.plan.SameNameCount++
			switch p.choices.SameNames {
			case SameNamesUpdate:
			case SameNamesCreate:
				current = nil
			case SameNamesSkip:
				return nil
			default:
				planned.Kind, planned.Before = KindQuestion, stateOf(*current)
				planned.After = *stateOf(*current)
				return nil
			}
		}
	}
	if current == nil {
		return p.create(row, barcode, planned)
	}
	if other, isUsed := p.usedIn[current.ID]; isUsed {
		return &Problem{Code: ProblemRepeated, Text: current.Name, File: other.file, Row: other.number}
	}
	p.usedIn[current.ID] = rowID{planned.File, row.Number}
	return p.update(row, barcode, *current, previous, planned)
}

func stateOf(product products.Product) *State {
	return &State{
		Name: product.Name, Barcode: product.Barcode, CostCents: product.CostCents, Formula: product.Formula,
		PriceCents: product.PriceCents, Quantity: product.Quantity,
	}
}

// findExported returns the product of a row that the POS wrote. If it is of another shop, what the row had says nothing here, and
// it returns nil for both. A product that was deleted since then is a ProblemDeleted.
func (p *planner) findExported(ctx context.Context, previous *exported) (*products.Product, *exported, error) {
	if previous == nil {
		return nil, nil, nil
	}
	if product, exists := p.byID[previous.ID]; exists {
		return &product, previous, nil
	}
	id, isDeleted, err := products.CurrentID(ctx, p.queries, previous.ID)
	switch {
	case errors.Is(err, products.ErrNotFound):
		return nil, nil, nil
	case err != nil:
		return nil, nil, err
	case isDeleted:
		return nil, previous, &Problem{Code: ProblemDeleted}
	}
	product := p.byID[id]
	return &product, previous, nil
}

// find returns the product of a row by its barcode or, without another way, by its name. It is nil if there is none.
func (p *planner) find(barcode, name string) (*products.Product, error) {
	if barcode != "" {
		switch found := p.byBarcode[barcode]; len(found) {
		case 0:
		case 1:
			return &found[0], nil
		default:
			return nil, &Problem{Code: ProblemBarcodeRepeated, Text: barcode}
		}
	}
	var found []products.Product
	for _, product := range p.byName[products.Searchable(name)] {
		// Two different barcodes are two different products.
		if barcode == "" || product.Barcode == "" {
			found = append(found, product)
		}
	}
	switch {
	case len(found) == 0 || name == "":
		return nil, nil
	case len(found) == 1:
		return &found[0], nil
	default:
		return nil, &Problem{Code: ProblemNameAmbiguous, Text: name}
	}
}

// isUntouched tells whether a row is still as the POS wrote it.
func (p *planner) isUntouched(row xlsx.Row, previous *exported) bool {
	if !p.isAsExported(row, *previous) || p.has(FieldPrice) && p.isPriceChanged(row, previous) {
		return false
	}
	if cost, err := p.readCost(p.cell(row, FieldCost)); p.has(FieldCost) && (err != nil || !equal(cost, previous.CostCents)) {
		return false
	}
	quantity, err := readQuantity(p.cell(row, FieldQuantity))
	return !p.has(FieldQuantity) || err == nil && (quantity == nil || *quantity == previous.Quantity)
}

func (p *planner) create(row xlsx.Row, barcode string, planned *Row) error {
	planned.Kind = KindNew
	after := &planned.After
	if err := checkName(after.Name); err != nil {
		return err
	}
	if err := p.takeBarcode(barcode, "", rowID{planned.File, row.Number}); err != nil {
		return err
	}
	after.Barcode = barcode
	cost, err := p.readCost(p.cell(row, FieldCost))
	if err != nil {
		return err
	}
	after.CostCents = cost
	price := p.cell(row, FieldPrice)
	if price == (xlsx.Value{}) {
		return &Problem{Code: ProblemPriceMissing}
	}
	if _, err := p.setPrice(row, planned); err != nil {
		return err
	}
	quantity, err := readQuantity(p.cell(row, FieldQuantity))
	if err != nil {
		return err
	}
	if quantity != nil {
		if *quantity < 0 {
			return &Problem{Code: ProblemQuantityLow, Text: strconv.FormatInt(*quantity, 10)}
		}
		after.Quantity = *quantity
	}
	planned.details = products.Details{
		Name: &after.Name, Barcode: &after.Barcode, Price: &products.Price{CostCents: cost, Formula: after.Formula},
		Quantity: &products.QuantityChange{Kind: products.QuantityCount, Amount: after.Quantity},
	}
	return nil
}

// update changes only what the user did in the file, because the product may have changed in the POS since then. In a file that the
// POS did not make, that is what is different, and an empty cell says nothing.
func (p *planner) update(row xlsx.Row, barcode string, current products.Product, previous *exported, planned *Row) error {
	planned.productID, planned.Before = current.ID, stateOf(current)
	name := planned.After.Name
	planned.After = *planned.Before
	after := &planned.After
	wasChanged := false

	if p.has(FieldName) && (previous != nil && name != previous.Name || previous == nil && name != "") {
		if err := checkName(name); err != nil {
			return err
		}
		if after.Name = name; name != current.Name {
			planned.details.Name = &after.Name
			wasChanged = previous != nil && current.Name != previous.Name
		}
	}
	if p.has(FieldBarcode) && (previous != nil && barcode != previous.Barcode || previous == nil && barcode != "") && barcode != current.Barcode {
		if err := p.takeBarcode(barcode, current.ID, rowID{planned.File, row.Number}); err != nil {
			return err
		}
		after.Barcode, planned.details.Barcode = barcode, &barcode
		wasChanged = wasChanged || previous != nil && current.Barcode != previous.Barcode
	}
	hasNewPrice, err := p.updatePrice(row, current, previous, planned)
	if err != nil {
		return err
	}
	wasChanged = wasChanged || hasNewPrice && previous != nil && !p.isPriceAsExported(current, previous)
	if err := p.updateQuantity(row, current, previous, planned); err != nil {
		return err
	}
	if planned.details == (products.Details{}) {
		return nil
	}
	planned.Kind = KindChanged
	if wasChanged {
		planned.Warnings = append(planned.Warnings, Warning{Code: WarningChangedMeanwhile})
	}
	return nil
}

// updatePrice tells whether the cost or the price are others.
func (p *planner) updatePrice(row xlsx.Row, current products.Product, previous *exported, planned *Row) (bool, error) {
	cost := current.CostCents
	if p.has(FieldCost) {
		read, err := p.readCost(p.cell(row, FieldCost))
		if err != nil {
			return false, err
		}
		if previous != nil && !equal(read, previous.CostCents) || previous == nil && read != nil {
			cost = read
		}
	}
	after := &planned.After
	after.CostCents = cost
	switch price := p.cell(row, FieldPrice); {
	case p.has(FieldPrice) && p.isPriceChanged(row, previous):
		if price == (xlsx.Value{}) {
			return false, &Problem{Code: ProblemPriceMissing}
		}
		isFixed, err := p.setPrice(row, planned)
		if err != nil {
			return false, err
		}
		if !isFixed {
			break
		}
		if equal(after.PriceCents, current.PriceCents) {
			// It is what the formula already gives.
			after.Formula, planned.Warnings = current.Formula, nil
			planned.warnOtherPrice(price)
		} else if len(planned.Warnings) == 0 && p.isCalculated(current.Formula) {
			planned.Warnings = append(planned.Warnings, Warning{Code: WarningFormulaLost, Text: current.Formula})
		}
	case price.Kind == xlsx.IsNumber:
		planned.warnOtherPrice(price)
	}
	if equal(cost, current.CostCents) && after.Formula == current.Formula {
		planned.Warnings = nil
		return false, nil
	}
	if after.Formula == "" {
		// It is from before there were prices, and still has none.
		return false, &Problem{Code: ProblemPriceMissing}
	}
	if err := p.calculate(after); err != nil {
		return false, err
	}
	planned.checkOtherPrice()
	planned.details.Price = &products.Price{CostCents: cost, Formula: after.Formula}
	return true, nil
}

// warnOtherPrice keeps the price of the file until checkOtherPrice knows that of the POS.
func (r *Row) warnOtherPrice(price xlsx.Value) {
	if cents, isRight := readCents(price.Text); isRight {
		r.Warnings = append(r.Warnings, Warning{Code: WarningOtherPrice, Cents: cents})
	}
}

// checkOtherPrice takes the warning out if both prices are the same. Excel may round a cent in another way.
func (r *Row) checkOtherPrice() {
	r.Warnings = slices.DeleteFunc(r.Warnings, func(w Warning) bool {
		if w.Code != WarningOtherPrice || r.After.PriceCents == nil {
			return false
		}
		difference := w.Cents - *r.After.PriceCents
		return difference >= -1 && difference <= 1
	})
}

// isPriceChanged tells whether the user wrote another thing in the cell of the price. Without what it had, everything counts.
func (p *planner) isPriceChanged(row xlsx.Row, previous *exported) bool {
	price := p.cell(row, FieldPrice)
	if previous == nil {
		return price != (xlsx.Value{})
	}
	if cellKey(price, p.costColumn(), row.Number) == previous.Price {
		return false
	}
	// Somebody pasted the values over the formulas, and the price is still the same.
	cents, isNumber := readCents(price.Text)
	return price.Formula != "" || !isNumber || !equal(&cents, previous.PriceCents)
}

// isPriceAsExported tells whether nobody changed the cost nor the price in the POS since the file was made.
func (p *planner) isPriceAsExported(current products.Product, previous *exported) bool {
	_, key, err := priceCell(current, p.set, p.names, 1)
	return err == nil && equal(current.CostCents, previous.CostCents) && key == previous.Price
}

func (p *planner) costColumn() int {
	if column, isChosen := p.columns[FieldCost]; isChosen {
		return column
	}
	return -1
}

// setPrice reads the cell of the price, and calculates what it gives with the cost of the state. It tells whether it is only a
// number, and not a formula.
func (p *planner) setPrice(row xlsx.Row, planned *Row) (isFixed bool, err error) {
	price := p.cell(row, FieldPrice)
	after := &planned.After
	if price.Formula != "" {
		if text, isRight := p.names.formulaForPOS(price.Formula, p.costColumn(), row.Number); isRight {
			after.Formula = text
			if err := p.calculate(after); err != nil {
				return false, err
			}
			planned.warnOtherPrice(price)
			planned.checkOtherPrice()
			return false, nil
		}
		if price.Kind == xlsx.IsNumber {
			planned.Warnings = append(planned.Warnings, Warning{Code: WarningFormulaUnknown, Text: "=" + price.Formula})
		}
	}
	switch price.Kind {
	case xlsx.IsNumber:
		cents, isRight := readCents(price.Text)
		if !isRight || cents < 0 || cents > formula.MaxCents {
			return false, &Problem{Code: ProblemPrice, Text: numberText(price.Text)}
		}
		after.Formula = formula.FormatHundredths(cents)
		return true, p.calculate(after)
	case xlsx.IsText:
		after.Formula = withoutCurrency(price.Text)
		return false, p.calculate(after)
	default:
		return false, &Problem{Code: ProblemPrice, Text: cmp.Or(price.Text, "="+price.Formula)}
	}
}

// isCalculated tells whether a formula is more than some amounts.
func (p *planner) isCalculated(text string) bool {
	parsed, err := p.set.Parse(text)
	return err == nil && slices.ContainsFunc(parsed.Terms(), func(t formula.Term) bool { return t.IsPercent || t.VariableID != "" })
}

// calculate reads the formula of a state, and writes it as the POS does.
func (p *planner) calculate(state *State) error {
	parsed, err := p.set.ParsePrice(state.Formula, state.CostCents, nil)
	var wrong *formula.Error
	if errors.As(err, &wrong) {
		return &Problem{Code: ProblemFormula, Text: wrong.Text, FormulaCode: wrong.Code}
	}
	if err != nil {
		return err
	}
	calculation, err := p.set.Price(parsed, state.CostCents)
	if err != nil {
		return err
	}
	state.Formula, state.PriceCents = p.set.Text(parsed), &calculation.PriceCents
	return nil
}

func (p *planner) updateQuantity(row xlsx.Row, current products.Product, previous *exported, planned *Row) error {
	quantity, err := readQuantity(p.cell(row, FieldQuantity))
	if previous == nil {
		if err == nil && quantity != nil && *quantity != current.Quantity {
			p.plan.OtherStockCount++
		}
		if !p.choices.CountsStock {
			return nil
		}
	}
	if err != nil || quantity == nil {
		return err
	}
	if previous == nil {
		if *quantity == current.Quantity {
			return nil
		}
		if *quantity < 0 {
			return &Problem{Code: ProblemQuantityLow, Text: strconv.FormatInt(*quantity, 10)}
		}
		planned.After.Quantity = *quantity
		planned.details.Quantity = &products.QuantityChange{Kind: products.QuantityCount, Amount: *quantity}
		return nil
	}
	// What was sold since the file was made is not in it, so what counts is how many the user added or took out.
	moved := *quantity - previous.Quantity
	if moved == 0 {
		return nil
	}
	after := current.Quantity + moved
	if after < min(0, current.Quantity) || after > products.MaxQuantity {
		return &Problem{Code: ProblemQuantityLow, Text: strconv.FormatInt(after, 10)}
	}
	planned.After.Quantity = after
	planned.details.Quantity = &products.QuantityChange{Kind: products.QuantityMove, Amount: moved}
	return nil
}

// takeBarcode checks that no other product has the barcode, neither in the POS nor in the file.
func (p *planner) takeBarcode(barcode, productID string, row rowID) error {
	if barcode == "" {
		return nil
	}
	for _, owner := range p.byBarcode[barcode] {
		if owner.ID != productID {
			return &Problem{Code: ProblemBarcodeTaken, Text: owner.Name}
		}
	}
	if other, isUsed := p.barcodeIn[barcode]; isUsed {
		return &Problem{Code: ProblemRepeated, Text: barcode, File: other.file, Row: other.number}
	}
	p.barcodeIn[barcode] = row
	return nil
}

func checkName(name string) error {
	switch {
	case name == "":
		return &Problem{Code: ProblemNameMissing}
	case utf8.RuneCountInString(name) > products.MaxNameChars:
		return &Problem{Code: ProblemNameLong}
	default:
		return nil
	}
}

// readName also joins the lines that a cell may have.
func readName(value xlsx.Value) string {
	if value.Kind == xlsx.IsError {
		return ""
	}
	if value.Kind == xlsx.IsNumber {
		return numberText(value.Text)
	}
	return strings.Join(strings.Fields(value.Text), " ")
}

// numberText writes a number as anybody would, without an exponent.
func numberText(text string) string {
	number, isRight := readNumber(strings.TrimSpace(text))
	if !isRight {
		return text
	}
	if number.IsInt() {
		return number.Num().String()
	}
	return strings.Replace(strings.TrimRight(number.FloatString(6), "0"), ".", ",", 1)
}

// roundedBarcode matches a barcode that Excel turned into something like 7,79E+12, whose digits are lost.
var roundedBarcode = regexp.MustCompile(`^[0-9](?:[.,][0-9]+)?[eE]\+[0-9]+$`)

// exactDigits is how many digits a number of Excel keeps.
const exactDigits = 15

// readBarcode returns false for one that Excel damaged. As a number it lost the zeros at the start.
func (p *planner) readBarcode(value xlsx.Value, previous *exported) (string, bool) {
	text := strings.TrimSpace(value.Text)
	switch {
	case value.Kind == xlsx.IsError || roundedBarcode.MatchString(text) && value.Kind == xlsx.IsText:
		return "", false
	case value.Kind != xlsx.IsNumber:
		barcode := barcodes.Normalize(text)
		return barcode, utf8.RuneCountInString(barcode) <= products.MaxBarcodeChars
	}
	number, isRight := readNumber(text)
	if !isRight || !number.IsInt() || number.Sign() < 0 || len(number.Num().String()) > exactDigits {
		return "", false
	}
	digits := number.Num().String()
	if previous != nil && strings.TrimLeft(previous.Barcode, "0") == digits {
		return previous.Barcode, true
	}
	barcode := barcodes.Normalize(digits)
	if len(p.byBarcode[barcode]) == 0 {
		if found := p.byShortBarcode[digits]; len(found) == 1 {
			return found[0].Barcode, true
		}
		// The one of a product of North America that starts with 0.
		if padded := "00" + digits; len(digits) == 11 && barcodes.IsGlobal(padded) {
			return padded, true
		}
	}
	return barcode, true
}

// readCost returns nil for an empty cell. The cost is a number in the POS, so only the result of a formula is kept.
func (p *planner) readCost(value xlsx.Value) (*int64, error) {
	wrong := &Problem{Code: ProblemCost, Text: cmp.Or(value.Text, value.Formula)}
	switch {
	case value == (xlsx.Value{}):
		return nil, nil
	case value.Kind == xlsx.IsNumber:
		cents, isRight := readCents(value.Text)
		if !isRight || cents < 0 || cents > formula.MaxCents {
			return nil, wrong
		}
		return &cents, nil
	case value.Kind == xlsx.IsText:
		// It may be written as a formula of the POS, such as 1000 + ENVIO.
		parsed, err := p.set.Parse(withoutCurrency(value.Text))
		if err != nil {
			return nil, wrong
		}
		calculation, err := p.set.Price(parsed, nil)
		if err != nil {
			return nil, wrong
		}
		return &calculation.PriceCents, nil
	default:
		return nil, wrong
	}
}

// withoutCurrency leaves the number of a text such as "$ 1.500,50".
func withoutCurrency(text string) string {
	return strings.TrimSpace(strings.NewReplacer("$", "", "\u00a0", " ").Replace(text))
}

// readQuantity returns nil for an empty cell.
func readQuantity(value xlsx.Value) (*int64, error) {
	if value == (xlsx.Value{}) {
		return nil, nil
	}
	text := strings.TrimSpace(value.Text)
	number, isRight := readNumber(text)
	if value.Kind != xlsx.IsNumber && value.Kind != xlsx.IsText || !isRight || !number.IsInt() || number.Num().CmpAbs(big.NewInt(products.MaxQuantity)) > 0 {
		return nil, &Problem{Code: ProblemQuantity, Text: cmp.Or(showValue(value), value.Formula)}
	}
	return new(number.Num().Int64()), nil
}

// changedVariables compares the sheet of the variables with what they are now.
func (p *planner) changedVariables() ([]string, error) {
	var changed []string
	for _, part := range p.parts {
		if part.table.exportedColumn < 0 || !slices.Contains(part.file.Sheets(), variablesSheet) {
			continue
		}
		names, err := p.changedVariablesIn(part.file)
		if err != nil {
			return nil, err
		}
		changed = append(changed, names...)
	}
	slices.Sort(changed)
	return slices.Compact(changed), nil
}

func (p *planner) changedVariablesIn(file *xlsx.File) ([]string, error) {
	var changed []string
	for row, err := range file.Rows(variablesSheet) {
		if err != nil {
			return nil, err
		}
		current := p.names[strings.ToUpper(nameInExcel(row.Column(variableAt).Text))]
		if current == nil {
			continue
		}
		percent, hasPercent := readNumber(row.Column(percentAt).Text)
		amount, hasAmount := readCents(row.Column(amountAt).Text)
		// A number of Excel is not exact.
		isSame := hasPercent == (current.percentCount > 0) && hasAmount == (current.amountCount > 0) && amount == current.cents
		if isSame && hasPercent {
			difference := new(big.Rat).Sub(new(big.Rat).Add(percent, big.NewRat(1, 1)), current.factor)
			isSame = difference.Abs(difference).Cmp(big.NewRat(1, 1_000_000)) < 0
		}
		if !isSame {
			changed = append(changed, current.Name)
		}
	}
	return changed, nil
}

func equal(a, b *int64) bool { return a == b || a != nil && b != nil && *a == *b }

// sumUp adds a row to the digest: what the import does, and what it replaces. The units that there are do not count, because each
// sale changes them.
func (p *planner) sumUp(row Row) error {
	decision := struct {
		File, Number int
		Kind         Kind
		ProductID    string
		Details      products.Details
		Before       *State
		Price        *int64
	}{row.File, row.Number, row.Kind, row.productID, row.details, nil, row.After.PriceCents}
	if row.Before != nil {
		before := *row.Before
		before.Quantity = 0
		decision.Before = &before
	}
	if err := json.NewEncoder(p.digest).Encode(decision); err != nil {
		return fmt.Errorf("sum up the import: %w", err)
	}
	return nil
}
