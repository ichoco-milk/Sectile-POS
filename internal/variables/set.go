package variables

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"pos/internal/formula"
	"pos/internal/store"
)

// Set holds every variable, which is what it takes to read and calculate a formula.
//
// A deleted variable is only a formula: whatever used it still needs what it stands for, as if
// it were written there. For everything else it does not exist.
type Set struct {
	formulas map[string]formula.Formula
	// names are those of the variables that were not deleted. No two are the same.
	names map[string]string
	// ids is by name, which is always in capitals.
	ids map[string]string
	// taxes are the IDs of those that are a tax.
	taxes map[string]bool
	// joined are the IDs that were left without a variable of their own, because it was joined with another
	// one, with the ID of that one. The formulas still have them, so they are in the rest of the maps too.
	joined map[string]string
}

// Load reads the variables. To save something that depends on them, load them in the
// same transaction.
func Load(ctx context.Context, queries *store.Queries) (Set, error) {
	rows, err := queries.ListVariables(ctx)
	if err != nil {
		return Set{}, fmt.Errorf("load variables: %w", err)
	}
	set := Set{
		formulas: make(map[string]formula.Formula, len(rows)),
		names:    make(map[string]string, len(rows)),
		ids:      make(map[string]string, len(rows)),
		taxes:    make(map[string]bool),
		joined:   make(map[string]string),
	}
	var repeated []store.Variable
	for _, row := range rows {
		value, err := formula.Decode(row.Formula)
		if err != nil {
			return Set{}, fmt.Errorf("load variable %s: %w", row.ID, err)
		}
		set.formulas[row.ID] = value
		if row.DeletedAt != nil {
			continue
		}
		set.taxes[row.ID] = row.IsTax
		if _, isTaken := set.ids[row.Name]; isTaken {
			repeated = append(repeated, row)
		} else {
			set.names[row.ID], set.ids[row.Name] = row.Name, row.ID
		}
	}
	// Two PCs can give the same name without knowing. A formula is read by the names, so all but one
	// show a number. They come by ID, so that it is the same one in every PC.
	for _, row := range repeated {
		name := set.freeName(row.Name)
		set.names[row.ID], set.ids[name] = name, row.ID
	}

	joined, err := queries.ListJoinedVariables(ctx)
	if err != nil {
		return Set{}, fmt.Errorf("load the variables that were joined: %w", err)
	}
	for _, row := range joined {
		set.joined[row.RecordID] = row.RootID
		set.formulas[row.RecordID], set.taxes[row.RecordID] = set.formulas[row.RootID], set.taxes[row.RootID]
		if name, exists := set.names[row.RootID]; exists {
			set.names[row.RecordID] = name
		}
	}
	return set, nil
}

// currentID returns the ID that the table has for a variable, which is another one if it was joined.
func (s Set) currentID(id string) string { return cmp.Or(s.joined[id], id) }

func (s Set) freeName(repeated string) string {
	for number := 2; ; number++ {
		name := fmt.Sprintf("%s_%d", repeated, number)
		if _, isTaken := s.ids[name]; !isTaken {
			return name
		}
	}
}

func (s Set) idOf(name string) (string, bool) {
	id, ok := s.ids[strings.ToUpper(name)]
	return id, ok
}

func (s Set) formulaOf(id string) (formula.Formula, bool) {
	value, ok := s.formulas[id]
	if s.taxes[id] {
		value = value.AsTax(id)
	}
	return value, ok
}

// Text writes a formula with the current names, and what the deleted variables stand for.
func (s Set) Text(value formula.Formula) string {
	return s.withoutDeleted(value, nil).Text(func(id string) string { return s.names[id] })
}

// withoutDeleted leaves out a variable that leads back to itself, which are those of the path. That can
// only happen if two PCs changed them without knowing, and then there is no price either.
func (s Set) withoutDeleted(value formula.Formula, path []string) formula.Formula {
	for _, id := range value.VariableIDs() {
		if _, exists := s.names[id]; exists {
			continue
		}
		var meaning formula.Formula
		if !slices.Contains(path, id) {
			// Clip, so that two variables of the same formula never share the array.
			meaning = s.withoutDeleted(s.formulas[id], append(slices.Clip(path), id))
		}
		value = value.Replace(id, meaning)
	}
	return value
}

// UsesCost tells whether a price depends on the cost of the product.
func (s Set) UsesCost(value formula.Formula) bool {
	expanded, err := value.Expand(s.formulaOf)
	return err == nil && expanded.UsesCost()
}

// Price calculates a formula. The cost is nil when it is unknown.
func (s Set) Price(value formula.Formula, costCents *int64) (formula.Calculation, error) {
	expanded, err := value.Expand(s.formulaOf)
	if err != nil {
		return formula.Calculation{}, err
	}
	return expanded.Calculate(costCents)
}

// Tax is one that the price of a product has in it. It is either a percentage or an amount,
// and the other one is 0.
type Tax struct {
	Name        string
	BasisPoints int64
	Cents       int64
}

// Taxes returns those that a price has in it. A formula that gives no price has none.
func (s Set) Taxes(value formula.Formula) []Tax {
	expanded, err := value.Expand(s.formulaOf)
	if err != nil {
		return nil
	}
	var taxes []Tax
	for _, tax := range expanded.Taxes() {
		taxes = append(taxes, Tax{Name: s.names[tax.VariableID], BasisPoints: tax.BasisPoints, Cents: tax.Cents})
	}
	return taxes
}

// ParsePrice reads the formula of a price, and checks that it gives one. It takes the place
// of a stored formula, which is nil if there was none.
func (s Set) ParsePrice(text string, costCents *int64, stored *string) (formula.Formula, error) {
	var current formula.Formula
	if stored != nil {
		var err error
		if current, err = formula.Decode(*stored); err != nil {
			return formula.Formula{}, err
		}
	}
	value, err := s.parse(text, current)
	if err != nil {
		return formula.Formula{}, err
	}
	_, err = s.Price(value, costCents)
	return value, err
}

// ParseVariable reads the formula of a variable. The ID is empty for a new one. A
// variable may use others, unless that leads back to itself.
func (s Set) ParseVariable(id, text string) (formula.Formula, error) {
	value, err := s.parse(text, s.formulas[id])
	if err != nil {
		return formula.Formula{}, err
	}
	_, err = s.expandAs(id, value)
	return value, err
}

// Parse reads a formula without checking that it gives a price.
func (s Set) Parse(text string) (formula.Formula, error) {
	_, value, err := formula.Parse(text, s.idOf)
	return value, err
}

// Meaning is a variable with what it stands for, without other variables in it.
type Meaning struct {
	ID   string
	Name string
	Definition
	// Terms is empty if it leads back to itself, because two PCs changed it without knowing.
	Terms []formula.Term
}

// Meanings returns every variable, by name.
func (s Set) Meanings() []Meaning {
	list := make([]Meaning, 0, len(s.ids))
	for name, id := range s.ids {
		meaning := Meaning{ID: id, Name: name, Definition: s.definitionOf(id)}
		if expanded, err := s.formulas[id].Expand(s.formulaOf); err == nil {
			meaning.Terms = expanded.Terms()
		}
		list = append(list, meaning)
	}
	slices.SortFunc(list, func(a, b Meaning) int { return strings.Compare(a.Name, b.Name) })
	return list
}

// parse reads a formula that takes the place of the current one, which has no terms if there
// is none. With the same text it is the same formula, even if it uses deleted variables. The
// text does not name them, so reading it again would change what the user did not touch.
func (s Set) parse(text string, current formula.Formula) (formula.Formula, error) {
	if len(current.VariableIDs()) > 0 && text == s.Text(current) {
		return current, nil
	}
	_, value, err := formula.Parse(text, s.idOf)
	return value, err
}

// expandAs expands a formula as if the variable already had it.
func (s Set) expandAs(id string, value formula.Formula) (formula.Formula, error) {
	return value.Expand(func(used string) (formula.Formula, bool) {
		if s.currentID(used) == id {
			return value, true
		}
		return s.formulaOf(used)
	})
}

// Analysis explains the text of a formula, for whoever is writing it.
type Analysis struct {
	Tokens []AnalyzedToken
	// Expanded is the formula without variables. It is empty if there is an error.
	Expanded string
	// Calculation is nil for a variable, or if there is an error.
	Calculation *Calculation
	// Err is nil if the formula is right.
	Err *formula.Error
}

type Calculation struct {
	formula.Calculation
	// Names are those of the variables of each step, or empty.
	Names []string
}

type AnalyzedToken struct {
	formula.Token
	// Value is what a variable stands for, without other variables in it. It is empty
	// for the rest.
	Value string
}

// AnalyzePrice explains the formula of a price.
func (s Set) AnalyzePrice(text string, costCents *int64) Analysis {
	analysis, expanded, err := s.analyze(text, "")
	var calculation formula.Calculation
	if err == nil {
		calculation, err = expanded.Calculate(costCents)
	}
	if err != nil {
		return analysis.failed(err)
	}
	names := make([]string, len(calculation.Steps))
	for i, step := range calculation.Steps {
		names[i] = s.names[step.VariableID]
	}
	analysis.Expanded = s.Text(expanded)
	analysis.Calculation = &Calculation{Calculation: calculation, Names: names}
	return analysis
}

// AnalyzeVariable explains the formula of a variable. The ID is empty for a new one.
func (s Set) AnalyzeVariable(id, text string) Analysis {
	analysis, expanded, err := s.analyze(text, id)
	if err != nil {
		return analysis.failed(err)
	}
	analysis.Expanded = s.Text(expanded)
	return analysis
}

func (s Set) analyze(text, id string) (Analysis, formula.Formula, error) {
	tokens, value, err := formula.Parse(text, s.idOf)
	analysis := Analysis{Tokens: make([]AnalyzedToken, len(tokens))}
	for i, token := range tokens {
		analysis.Tokens[i] = AnalyzedToken{Token: token, Value: s.valueOf(token.VariableID)}
	}
	if err != nil {
		return analysis, formula.Formula{}, err
	}
	expanded, err := s.expandAs(id, value)
	return analysis, expanded, err
}

func (a Analysis) failed(err error) Analysis {
	// Reading and calculating fail in no other way.
	errors.As(err, &a.Err)
	return a
}

func (s Set) valueOf(id string) string {
	value, ok := s.formulas[id]
	if !ok {
		return ""
	}
	expanded, err := value.Expand(s.formulaOf)
	if err != nil {
		return ""
	}
	return s.Text(expanded)
}
