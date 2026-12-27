package contract

// ExcelUpload is a file that the user chose to import. The backend keeps it until it is deleted, or the app is closed.
type ExcelUpload struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ExcelUploadResponse has one for each file of Excel, because a .zip may have several.
type ExcelUploadResponse struct {
	Files []ExcelUpload `json:"files"`
}

// ExcelInput is one file of Excel with products, or the parts of a long list, and what the user says about them.
type ExcelInput struct {
	// Files are the IDs of the uploads. They are read as if they were one after the other.
	Files []string `json:"files"`
	// Sheet is empty to use the one that looks like a list of products.
	Sheet string `json:"sheet"`
	// Columns says where each detail is. It is null to go by the titles.
	Columns map[ExcelField]int `json:"columns" tstype:"{ [field in ExcelField]?: number } | null"`
	// SameNames is null until the user answers.
	SameNames *ExcelSameNames `json:"sameNames" tstype:"ExcelSameNames | null,required"`
	// CountsStock takes the quantities of a file that the POS did not make for a count of what there is. Otherwise only the
	// new products have them.
	CountsStock bool `json:"countsStock"`
}

// ExcelField is a detail of a product that has a column.
type ExcelField string

const (
	ExcelFieldBarcode  ExcelField = "barcode"
	ExcelFieldName     ExcelField = "name"
	ExcelFieldCost     ExcelField = "cost"
	ExcelFieldPrice    ExcelField = "price"
	ExcelFieldQuantity ExcelField = "quantity"
)

// ExcelSameNames is what to do with the rows whose product is only known by its name, because one of the two has no barcode.
type ExcelSameNames string

const (
	ExcelSameNamesUpdate ExcelSameNames = "update"
	ExcelSameNamesCreate ExcelSameNames = "create"
	ExcelSameNamesSkip   ExcelSameNames = "skip"
)

// ExcelPreview is what importing a file does. Nothing is saved until an ExcelImportInput.
type ExcelPreview struct {
	Sheets  []string      `json:"sheets"`
	Sheet   string        `json:"sheet"`
	Columns []ExcelColumn `json:"columns"`
	// Chosen is where each detail is. Those that are nowhere are not here.
	Chosen map[ExcelField]int `json:"chosen" tstype:"{ [field in ExcelField]?: number }"`
	// IsExported tells whether the POS made the file. Then only the cells that the user changed count.
	IsExported bool `json:"isExported"`
	// Rows are at most 200 of each kind. If there are more, those with warnings are there first. The counts have them all.
	Rows          []ExcelRow `json:"rows"`
	NewCount      int        `json:"newCount"`
	ChangedCount  int        `json:"changedCount"`
	ProblemCount  int        `json:"problemCount"`
	QuestionCount int        `json:"questionCount"`
	// SameCount is how many products stay as they are.
	SameCount int `json:"sameCount"`
	// SameNameCount is how many rows need SameNames, answered or not.
	SameNameCount int `json:"sameNameCount"`
	// OtherStockCount is how many products have another quantity in a file that the POS did not make.
	OtherStockCount int `json:"otherStockCount"`
	// ChangedVariables are those that have another value in the file. They are not imported.
	ChangedVariables []string `json:"changedVariables"`
	// Digest is what ExcelImportInput asks for. It is another one if this would be.
	Digest string `json:"digest"`
}

// ExcelColumn is a column of the sheet, for the user to say what it has.
type ExcelColumn struct {
	Index int `json:"index"`
	// Letters are its name in Excel, such as "B".
	Letters string `json:"letters"`
	// Title is empty if it has none.
	Title string `json:"title"`
	// Example is the first value that it has.
	Example string `json:"example"`
}

// ExcelRow is what the import does with a row.
type ExcelRow struct {
	// File is the place of its file in those of the input.
	File int `json:"file"`
	// Number is the one that Excel shows.
	Number int          `json:"number"`
	Kind   ExcelRowKind `json:"kind"`
	// Before is null for a new product.
	Before *ExcelProduct `json:"before" tstype:"ExcelProduct | null,required"`
	// After only has the name for sure if there is a problem.
	After ExcelProduct `json:"after"`
	// Problem is why it is not imported, or null.
	Problem  *ExcelProblem  `json:"problem" tstype:"ExcelProblem | null,required"`
	Warnings []ExcelWarning `json:"warnings"`
}

type ExcelRowKind string

const (
	ExcelRowKindNew     ExcelRowKind = "new"
	ExcelRowKindChanged ExcelRowKind = "changed"
	// ExcelRowKindQuestion is for a row that waits for SameNames.
	ExcelRowKindQuestion ExcelRowKind = "question"
	ExcelRowKindProblem  ExcelRowKind = "problem"
)

// ExcelProduct is how a product is before or after an import.
type ExcelProduct struct {
	Name    string `json:"name"`
	Barcode string `json:"barcode"`
	// CostCents is null when it is unknown.
	CostCents *int64 `json:"costCents" tstype:"number | null,required"`
	Formula   string `json:"formula"`
	// PriceCents is null if there is none.
	PriceCents *int64 `json:"priceCents" tstype:"number | null,required"`
	Quantity   int64  `json:"quantity"`
}

type ExcelProblem struct {
	Code ExcelProblemCode `json:"code"`
	// Text is what the cell has, or the name of the other product. It may be empty.
	Text string `json:"text"`
	// FormulaCode is only for "formula".
	FormulaCode *FormulaErrorCode `json:"formulaCode" tstype:"FormulaErrorCode | null,required"`
	// File and Row are those of the other one, for "repeated".
	File int `json:"file"`
	Row  int `json:"row"`
}

type ExcelProblemCode string

const (
	ExcelProblemCodeNameMissing ExcelProblemCode = "name_missing"
	ExcelProblemCodeNameLong    ExcelProblemCode = "name_long"
	// ExcelProblemCodeNameAmbiguous is for a name that several products have.
	ExcelProblemCodeNameAmbiguous ExcelProblemCode = "name_ambiguous"
	// ExcelProblemCodeBarcodeDamaged is for one that Excel turned into a rounded number.
	ExcelProblemCodeBarcodeDamaged ExcelProblemCode = "barcode_damaged"
	ExcelProblemCodeBarcodeTaken   ExcelProblemCode = "barcode_taken"
	// ExcelProblemCodeBarcodeRepeated is for one that several products of the POS have.
	ExcelProblemCodeBarcodeRepeated ExcelProblemCode = "barcode_repeated"
	ExcelProblemCodeCost            ExcelProblemCode = "cost"
	ExcelProblemCodePriceMissing    ExcelProblemCode = "price_missing"
	ExcelProblemCodePrice           ExcelProblemCode = "price"
	ExcelProblemCodeFormula         ExcelProblemCode = "formula"
	ExcelProblemCodeQuantity        ExcelProblemCode = "quantity"
	// ExcelProblemCodeQuantityLow is for one that leaves less than nothing, or too much.
	ExcelProblemCodeQuantityLow ExcelProblemCode = "quantity_low"
	// ExcelProblemCodeDeleted is for a product that was deleted after making the file.
	ExcelProblemCodeDeleted ExcelProblemCode = "deleted"
	// ExcelProblemCodeRepeated is for a product or a barcode that another row already has.
	ExcelProblemCodeRepeated ExcelProblemCode = "repeated"
)

// ExcelWarning is what the user should look at before importing a row.
type ExcelWarning struct {
	Code ExcelWarningCode `json:"code"`
	// Text is the formula, for "formula_lost" and "formula_unknown".
	Text string `json:"text"`
	// Cents is the price that the file shows, for "other_price".
	Cents int64 `json:"cents"`
}

type ExcelWarningCode string

const (
	// ExcelWarningCodeFormulaLost is for a formula that a fixed price replaces.
	ExcelWarningCodeFormulaLost ExcelWarningCode = "formula_lost"
	// ExcelWarningCodeFormulaUnknown is for one that the POS cannot have, so only its result is kept.
	ExcelWarningCodeFormulaUnknown ExcelWarningCode = "formula_unknown"
	ExcelWarningCodeOtherPrice     ExcelWarningCode = "other_price"
	// ExcelWarningCodeChangedMeanwhile is for what also changed in the POS after making the file.
	ExcelWarningCodeChangedMeanwhile ExcelWarningCode = "changed_meanwhile"
)

// ExcelImportInput imports what an ExcelPreview says. The files and the answers are the same.
type ExcelImportInput struct {
	ExcelInput `tstype:",extends"`
	Digest     string `json:"digest"`
}

// ExcelImportResult is how many products an import touched.
type ExcelImportResult struct {
	Created int `json:"created"`
	Changed int `json:"changed"`
}
