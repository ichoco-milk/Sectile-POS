package excel

import (
	"math/big"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/text/unicode/norm"

	"pos/internal/formula"
	"pos/internal/variables"
	"pos/internal/xlsx"
)

const wholeInBasisPoints = 10_000

// The variables with percentages and amounts need a name for each part, because the first ones multiply and the others are added.
// No variable has a point in its name.
const (
	fixedSuffix = ".FIJO"
	// minusSuffix is for one that is subtracted and has several percentages: -10% twice is not the opposite of +10% twice.
	minusSuffix = ".MENOS"
)

// variable is one of the POS, as the file has it.
type variable struct {
	variables.Meaning
	// name is that of the file.
	name string
	// percentCount and amountCount are how many of each it stands for.
	percentCount, amountCount int
	// factor is what adding it multiplies the cost by, and minus what subtracting it does.
	factor, minus *big.Rat
	cents         int64
}

// names are the variables by their name in the file, in capitals.
type names map[string]*variable

func newNames(set variables.Set) (names, []*variable) {
	byName := make(names)
	var list []*variable
	for _, meaning := range set.Meanings() {
		read := &variable{Meaning: meaning, name: nameInExcel(meaning.Name), factor: big.NewRat(1, 1), minus: big.NewRat(1, 1)}
		for _, term := range meaning.Terms {
			if term.IsPercent {
				read.percentCount++
				read.factor.Mul(read.factor, factorOf(term, false))
				read.minus.Mul(read.minus, factorOf(term, true))
				continue
			}
			read.amountCount++
			if term.IsNegative {
				read.cents -= term.Cents
			} else {
				read.cents += term.Cents
			}
		}
		byName[strings.ToUpper(read.name)] = read
		list = append(list, read)
	}
	return byName, list
}

// factorOf returns what a percentage multiplies by, or the opposite one.
func factorOf(term formula.Term, isOpposite bool) *big.Rat {
	points := term.BasisPoints
	if term.IsNegative != isOpposite {
		points = -points
	}
	return big.NewRat(wholeInBasisPoints+points, wholeInBasisPoints)
}

// takenName matches the names that Excel takes for something else: a cell such as IVA21, a row or a column (R1C1, also as other
// languages write it), or a value.
var takenName = regexp.MustCompile(`^(?:[A-Z]{1,3}[0-9]+|[RFLZ]?[0-9]*[CKS]?[0-9]*|TRUE|FALSE|VERDADERO|FALSO)$`)

// nameInExcel returns a name that Excel accepts. Those that had to change end in _, and so does the one of a variable that already
// did, so that no two are the same.
func nameInExcel(name string) string {
	name = norm.NFC.String(name)
	if takenName.MatchString(name) || strings.HasSuffix(name, "_") {
		name += "_"
	}
	return name
}

// formulaForExcel writes a price as a formula of Excel. The cost is its cell. It returns false if a variable has no value.
func (n names) formulaForExcel(price formula.Formula, cost string) (string, bool) {
	factors, amounts := []string{cost}, ""
	add := func(isNegative bool, amount string) {
		if isNegative {
			amounts += "-" + amount
		} else {
			amounts += "+" + amount
		}
	}
	for _, term := range price.Terms() {
		switch {
		case term.VariableID != "":
			used := n.byID(term.VariableID)
			if used == nil || len(used.Terms) == 0 {
				return "", false
			}
			name := used.name
			switch {
			case used.percentCount == 0:
			case !term.IsNegative:
				factors = append(factors, "(1+"+name+")")
			case used.percentCount == 1:
				factors = append(factors, "(1-"+name+")")
			default:
				factors = append(factors, "(1+"+name+minusSuffix+")")
			}
			if used.amountCount > 0 {
				if used.percentCount > 0 {
					name += fixedSuffix
				}
				add(term.IsNegative, name)
			}
		case term.IsPercent:
			sign := "+"
			if term.IsNegative {
				sign = "-"
			}
			factors = append(factors, "(1"+sign+hundredths(term.BasisPoints)+"%)")
		default:
			add(term.IsNegative, hundredths(term.Cents))
		}
	}
	if len(factors) == 1 {
		return strings.TrimPrefix(amounts, "+"), true
	}
	return "ROUND(" + strings.Join(factors, "*") + amounts + ",2)", true
}

func (n names) byID(id string) *variable {
	for _, found := range n {
		if found.ID == id {
			return found
		}
	}
	return nil
}

// hundredths writes a number as the files have it, with a point.
func hundredths(value int64) string {
	return strings.Replace(formula.FormatHundredths(value), ",", ".", 1)
}

// token is a piece of a formula of Excel. A function has its parenthesis.
var token = regexp.MustCompile(`\s+|"[^"]*"|'[^']*'!?|[0-9]+\.?[0-9]*(?:[eE][+-]?[0-9]+)?|\.[0-9]+|\$?[A-Za-z]{1,3}\$?[0-9]+\b[(!]?|[\p{L}_][\p{L}\p{N}\p{Mn}_.]*[(!]?|.`)

var cellReference = regexp.MustCompile(`^\$?([A-Za-z]{1,3})\$?([0-9]+)$`)

// costToken takes the place of the cell with the cost.
const costToken = "[COSTO]"

// tokensOf leaves out the spaces, and says where the cost of that row is.
func tokensOf(text string, costColumn, row int) []string {
	var tokens []string
	for _, piece := range token.FindAllString(text, -1) {
		if strings.TrimSpace(piece) == "" {
			continue
		}
		piece = strings.ToUpper(piece)
		if parts := cellReference.FindStringSubmatch(piece); parts != nil {
			// After the name of another sheet it is of that one.
			isHere := len(tokens) == 0 || !strings.HasSuffix(tokens[len(tokens)-1], "!")
			if isHere && costColumn >= 0 && parts[1] == xlsx.ColumnLetters(costColumn) && parts[2] == strconv.Itoa(row) {
				piece = costToken
			}
		}
		tokens = append(tokens, piece)
	}
	return tokens
}

func normalizeFormula(text string, costColumn, row int) string {
	return strings.Join(tokensOf(text, costColumn, row), "")
}

// formulaForPOS turns a formula of Excel into the text of one of the POS. It returns false for one that does what those cannot,
// such as rounding to hundreds or using the cell of another product.
func (n names) formulaForPOS(text string, costColumn, row int) (string, bool) {
	tokens := tokensOf(text, costColumn, row)
	// The prices of the POS are always rounded to the cent.
	if end := len(tokens) - 3; end > 1 && tokens[0] == "ROUND(" && slices.Equal(tokens[end:], []string{",", "2", ")"}) {
		tokens = tokens[1:end]
	}
	reader := &formulaReader{names: n, tokens: tokens}
	read, isRight := reader.sum()
	if !isRight || len(reader.tokens) > 0 {
		return "", false
	}
	return read.text()
}

// linear is a cost that is multiplied, plus some amounts. It is all that a price of the POS can be.
type linear struct {
	hasCost bool
	// factors are what multiplies the cost.
	factors []factor
	amounts []amount
}

// factor is a number or, with a variable, 1 plus or minus its percentage. If isBare, it is the percentage alone, as in C2*IVA.
type factor struct {
	number     *big.Rat
	variable   *variable
	isNegative bool
	isBare     bool
	isMinus    bool
}

// amount is a number or a variable.
type amount struct {
	number     *big.Rat
	variable   *variable
	isNegative bool
	part       string
}

func constant(number *big.Rat) linear { return linear{amounts: []amount{{number: number}}} }

// value returns the number that it is, unless it depends on something.
func (l linear) value() (*big.Rat, bool) {
	total := new(big.Rat)
	for _, added := range l.amounts {
		if added.variable != nil {
			return nil, false
		}
		total.Add(total, added.number)
	}
	return total, !l.hasCost
}

func (l linear) negated() linear {
	opposite := linear{hasCost: l.hasCost, factors: slices.Clone(l.factors)}
	if l.hasCost {
		opposite.factors = append(opposite.factors, factor{number: big.NewRat(-1, 1)})
	}
	for _, added := range l.amounts {
		if added.variable == nil {
			added.number = new(big.Rat).Neg(added.number)
		} else {
			added.isNegative = !added.isNegative
		}
		opposite.amounts = append(opposite.amounts, added)
	}
	return opposite
}

func (l linear) plus(other linear) (linear, bool) {
	total := linear{
		hasCost: l.hasCost || other.hasCost, factors: slices.Concat(l.factors, other.factors), amounts: slices.Concat(l.amounts, other.amounts),
	}
	if !l.hasCost || !other.hasCost {
		return total, true
	}
	// As in C2 + C2*30%, which is C2*(1+30%).
	short, long := l.factors, other.factors
	if len(short) > len(long) {
		short, long = long, short
	}
	if !slices.EqualFunc(short, long[:len(short)], factor.equal) {
		return linear{}, false
	}
	extra, isRight := addedToOne(long[len(short):])
	total.factors = append(slices.Clone(short), extra)
	return total, isRight
}

func (f factor) equal(other factor) bool {
	if f.number == nil || other.number == nil {
		return f == other
	}
	return f.number.Cmp(other.number) == 0
}

// addedToOne returns the factor that is 1 plus the product of others.
func addedToOne(factors []factor) (factor, bool) {
	number := big.NewRat(1, 1)
	var bare []factor
	for _, f := range factors {
		if f.number != nil {
			number.Mul(number, f.number)
		} else {
			bare = append(bare, f)
		}
	}
	switch {
	case len(bare) == 0:
		return factor{number: number.Add(number, big.NewRat(1, 1))}, true
	case len(bare) == 1 && bare[0].isBare && number.IsInt() && number.Num().IsInt64() && (number.Num().Int64() == 1 || number.Num().Int64() == -1):
		result := bare[0]
		result.isBare, result.isNegative = false, result.isNegative != (number.Sign() < 0)
		return result, true
	default:
		return factor{}, false
	}
}

// asFactor returns what it multiplies by.
func (l linear) asFactor() (factor, bool) {
	if number, isNumber := l.value(); isNumber {
		return factor{number: number}, true
	}
	if l.hasCost {
		return factor{}, false
	}
	rest := new(big.Rat)
	var found *amount
	for i, added := range l.amounts {
		switch {
		case added.variable == nil:
			rest.Add(rest, added.number)
		case found == nil && added.part != fixedSuffix:
			found = &l.amounts[i]
		default:
			return factor{}, false
		}
	}
	isOne := rest.Cmp(big.NewRat(1, 1)) == 0
	if found == nil || !isOne && rest.Sign() != 0 {
		return factor{}, false
	}
	return factor{variable: found.variable, isNegative: found.isNegative, isBare: !isOne, isMinus: found.part == minusSuffix}, true
}

// times returns false if there is no way to write the result, such as when it multiplies the amount of a variable.
func (l linear) times(by factor) (linear, bool) {
	if by.number != nil && by.number.Cmp(big.NewRat(1, 1)) == 0 {
		return l, true
	}
	result := linear{hasCost: l.hasCost, factors: slices.Clone(l.factors)}
	if l.hasCost {
		result.factors = append(result.factors, by)
	}
	for _, added := range l.amounts {
		if added.variable != nil || by.number == nil {
			return linear{}, false
		}
		result.amounts = append(result.amounts, amount{number: new(big.Rat).Mul(added.number, by.number)})
	}
	return result, true
}

// text writes it as a formula of the POS.
func (l linear) text() (string, bool) {
	var parts []string
	add := func(isNegative bool, part string) {
		switch {
		case isNegative && len(parts) == 0:
			parts = append(parts, "-"+part)
		case isNegative:
			parts = append(parts, "- "+part)
		case len(parts) == 0:
			parts = append(parts, part)
		default:
			parts = append(parts, "+ "+part)
		}
	}
	amounts := slices.Clone(l.amounts)
	for _, f := range l.factors {
		if f.isBare {
			return "", false
		}
		if f.variable == nil {
			points := new(big.Rat).Mul(new(big.Rat).Sub(f.number, big.NewRat(1, 1)), big.NewRat(wholeInBasisPoints, 1))
			if !points.IsInt() || !points.Num().IsInt64() || f.number.Sign() < 0 {
				return "", false
			}
			if value := points.Num().Int64(); value != 0 {
				add(value < 0, formula.FormatHundredths(max(value, -value))+"%")
			}
			continue
		}
		isNegative := f.isNegative
		if f.isMinus {
			if isNegative {
				return "", false
			}
			isNegative = true
		} else if isNegative && f.variable.percentCount > 1 {
			return "", false
		}
		if f.variable.amountCount > 0 {
			// Its two parts go together.
			at := slices.IndexFunc(amounts, func(a amount) bool {
				return a.variable == f.variable && a.isNegative == isNegative && a.part == fixedSuffix
			})
			if at < 0 {
				return "", false
			}
			amounts = slices.Delete(amounts, at, at+1)
		}
		add(isNegative, f.variable.Name)
	}
	if l.hasCost && len(parts) == 0 {
		// Otherwise it would be a fixed price.
		parts = append(parts, "0%")
	}
	if total, isNumber := (linear{amounts: amounts}).value(); isNumber && !l.hasCost {
		if !slices.ContainsFunc(amounts, func(a amount) bool { return !isWholeCents(a.number) }) && len(amounts) > 0 {
			return writeAmounts(amounts, add, &parts), true
		}
		cents, isRight := toCents(total)
		add(cents < 0, formula.FormatHundredths(max(cents, -cents)))
		return strings.Join(parts, " "), isRight
	}
	for _, added := range amounts {
		if added.variable == nil && !isWholeCents(added.number) || added.variable != nil && (added.part != "" || added.variable.percentCount > 0) {
			return "", false
		}
	}
	return writeAmounts(amounts, add, &parts), true
}

func writeAmounts(amounts []amount, add func(isNegative bool, part string), parts *[]string) string {
	for _, added := range amounts {
		if added.variable != nil {
			add(added.isNegative, added.variable.Name)
			continue
		}
		cents, _ := toCents(added.number)
		add(cents < 0, formula.FormatHundredths(max(cents, -cents)))
	}
	return strings.Join(*parts, " ")
}

func isWholeCents(number *big.Rat) bool {
	cents := new(big.Rat).Mul(number, big.NewRat(100, 1))
	return cents.IsInt() && cents.Num().IsInt64() && cents.Num().CmpAbs(big.NewInt(formula.MaxCents)) <= 0
}

// formulaReader reads the operations that a price of the POS can have. Any other one makes it return false.
type formulaReader struct {
	names  names
	tokens []string
	depth  int
}

// maxDepth is far more than what anybody writes by hand.
const maxDepth = 50

// next takes the next token if it is one of those.
func (r *formulaReader) next(options ...string) string {
	if len(r.tokens) == 0 || !slices.Contains(options, r.tokens[0]) {
		return ""
	}
	taken := r.tokens[0]
	r.tokens = r.tokens[1:]
	return taken
}

func (r *formulaReader) sum() (linear, bool) {
	total, isRight := r.product()
	for isRight {
		sign := r.next("+", "-")
		if sign == "" {
			return total, true
		}
		var added linear
		if added, isRight = r.product(); !isRight {
			break
		}
		if sign == "-" {
			added = added.negated()
		}
		total, isRight = total.plus(added)
	}
	return linear{}, false
}

func (r *formulaReader) product() (linear, bool) {
	first, isRight := r.signed()
	operands := []linear{first}
	for isRight {
		sign := r.next("*", "/")
		if sign == "" {
			return multiply(operands)
		}
		var operand linear
		if operand, isRight = r.signed(); !isRight {
			break
		}
		if sign == "/" {
			number, isNumber := operand.value()
			if !isNumber || number.Sign() == 0 {
				return linear{}, false
			}
			operand = constant(new(big.Rat).Inv(number))
		}
		operands = append(operands, operand)
	}
	return linear{}, false
}

// multiply starts from the cost, wherever it is, or else from the first one.
func multiply(operands []linear) (linear, bool) {
	at := max(0, slices.IndexFunc(operands, func(l linear) bool { return l.hasCost }))
	result := operands[at]
	for i, operand := range operands {
		if i == at {
			continue
		}
		by, isRight := operand.asFactor()
		if isRight {
			result, isRight = result.times(by)
		}
		if !isRight {
			return linear{}, false
		}
	}
	return result, true
}

func (r *formulaReader) signed() (linear, bool) {
	r.depth++
	defer func() { r.depth-- }()
	if r.depth > maxDepth {
		return linear{}, false
	}
	switch r.next("+", "-") {
	case "+":
		return r.signed()
	case "-":
		read, isRight := r.signed()
		if !isRight {
			return linear{}, false
		}
		return read.negated(), true
	}
	read, isRight := r.primary()
	for isRight && r.next("%") != "" {
		number, isNumber := read.value()
		if !isNumber {
			return linear{}, false
		}
		read = constant(new(big.Rat).Quo(number, big.NewRat(100, 1)))
	}
	return read, isRight
}

func (r *formulaReader) primary() (linear, bool) {
	if len(r.tokens) == 0 {
		return linear{}, false
	}
	if r.next("(") != "" {
		read, isRight := r.sum()
		return read, isRight && r.next(")") != ""
	}
	taken := r.tokens[0]
	r.tokens = r.tokens[1:]
	if taken == costToken {
		return linear{hasCost: true}, true
	}
	if number, isNumber := readNumber(strings.TrimSuffix(taken, ".")); isNumber {
		return constant(number), true
	}
	part := ""
	for _, suffix := range []string{fixedSuffix, minusSuffix} {
		if rest, isPart := strings.CutSuffix(taken, suffix); isPart {
			taken, part = rest, suffix
		}
	}
	found := r.names[norm.NFC.String(taken)]
	return linear{amounts: []amount{{variable: found, part: part}}}, found != nil
}
