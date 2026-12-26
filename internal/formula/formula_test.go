package formula

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// variables stands in for the database: the ID of each one is its name in lower case.
type variables map[string]string

func (v variables) find(name string) (string, bool) {
	id := strings.ToLower(name)
	_, ok := v[id]
	return id, ok
}

func (v variables) formula(id string) (Formula, bool) {
	text, ok := v[id]
	if !ok {
		return Formula{}, false
	}
	_, formula, err := Parse(text, v.find)
	return formula, err == nil
}

// price does the whole way, from the text to the cents.
func (v variables) price(text string, cost *int64) (int64, error) {
	_, formula, err := Parse(text, v.find)
	if err != nil {
		return 0, err
	}
	expanded, err := formula.Expand(v.formula)
	if err != nil {
		return 0, err
	}
	calculation, err := expanded.Calculate(cost)
	return calculation.PriceCents, err
}

func codeOf(err error) ErrorCode {
	var failure *Error
	if errors.As(err, &failure) {
		return failure.Code
	}
	return ""
}

var shop = variables{
	"lapices":      "30%",
	"iva":          "21%",
	"iva_lapices":  "21% + 1500",
	"de_lista":     "LAPICES + IVA",
	"oferta":       "-10%",
	"envío":        "200 + 50",
	"ganancia_2x1": "LAPICES + LAPICES",
}

func TestPrice(t *testing.T) {
	cost := int64(150_000) // $ 1500
	tests := []struct {
		text string
		want int64
	}{
		// Every way to write the same.
		{"25%", 187_500},
		{"%25", 187_500},
		{"  25 %  ", 187_500},
		{"+% 25", 187_500},
		{"25,00%", 187_500},

		// With a percentage it starts from the cost; only amounts are the price.
		{"0%", 150_000},
		{"0% + 100", 160_000},
		{"25% + 1000 + 500", 337_500},
		{"25%+1.500", 337_500},
		{"1000", 100_000},
		{"1000 + 25%", 287_500},
		{"1.000+%25", 287_500},
		{"-10% + 100", 145_000},
		{"-100 + 200", 10_000},

		{"100.56", 10_056},
		{"100,5", 10_050},
		{"1.234.567,89", 123_456_789},
		{"1,234,567.89", 123_456_789},
		{"0", 0},

		// Percentages apply one over the other, and amounts are added at the end.
		{"30% + 21%", 235_950},
		{"21% + 30%", 235_950},
		{"21% + 1500", 331_500},
		{"1500 + 21%", 331_500},
		{"0% + 1500 + 21%", 331_500},
		{"25% − 100", 177_500},
		{"-100%", 0},

		{"LAPICES + IVA", 235_950},
		{"DE_LISTA", 235_950},
		{"de_lista + 100", 245_950},
		{"IVA_LAPICES", 331_500},
		{"1000 + IVA_LAPICES", 431_500},
		{"GANANCIA_2X1", 253_500},
		{"OFERTA", 135_000},
		{"-OFERTA", 165_000},
		{"ENVÍO + 10%", 190_000},
		{"0% + ENVÍO", 175_000},
		{"0% - ENVÍO", 125_000}, // The whole variable, not only its first term.

		// It rounds once, at the end, and halves go up.
		{"999.999.999,99", MaxCents},
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			got, err := shop.price(tt.text, &cost)
			if err != nil || got != tt.want {
				t.Errorf("price = %d, %v; want %d", got, err, tt.want)
			}
		})
	}
}

func TestPriceRoundsOnce(t *testing.T) {
	tests := []struct {
		text string
		cost int64
		want int64
	}{
		{"50%", 1, 2},
		{"49,99%", 1, 1},
		{"10% + 10%", 105, 127}, // 127.05; rounding each step gives 128.
	}
	for _, tt := range tests {
		if got, err := shop.price(tt.text, &tt.cost); err != nil || got != tt.want {
			t.Errorf("%s of %d = %d, %v; want %d", tt.text, tt.cost, got, err, tt.want)
		}
	}
}

func calculate(t *testing.T, text string, cost int64) Calculation {
	t.Helper()
	_, formula, err := Parse(text, shop.find)
	if err != nil {
		t.Fatal(err)
	}
	expanded, err := formula.Expand(shop.formula)
	if err != nil {
		t.Fatal(err)
	}
	calculation, err := expanded.Calculate(&cost)
	if err != nil {
		t.Fatal(err)
	}
	return calculation
}

func TestOrderDoesNotCount(t *testing.T) {
	terms := []string{"IVA_LAPICES", "17,35%", "-OFERTA", "1500,07", "-250"}
	price := func(terms []string) int64 {
		return calculate(t, strings.ReplaceAll(strings.Join(terms, "+"), "+-", "-"), 98_765).PriceCents
	}
	want := price(terms)
	var permute func(done, rest []string)
	permute = func(done, rest []string) {
		if len(rest) == 0 {
			if got := price(done); got != want {
				t.Errorf("%v = %d, want %d", done, got, want)
			}
		}
		for i, next := range rest {
			permute(append(slices.Clone(done), next), slices.Concat(rest[:i], rest[i+1:]))
		}
	}
	permute(nil, terms)
}

func TestSteps(t *testing.T) {
	// The variables of the formula itself name their steps, not those inside them.
	got := calculate(t, "100 + DE_LISTA + 20% - IVA_LAPICES", 300_000)
	want := []Step{
		{"de_lista", "30%", 300_000, 90_000},
		{"de_lista", "21%", 390_000, 81_900},
		{"", "20%", 471_900, 94_380},
		{"iva_lapices", "21%", 566_280, -118_919},
		{"", "", 447_361, 10_000},
		{"iva_lapices", "", 457_361, -150_000},
	}
	if !slices.Equal(got.Steps, want) || got.CostCents == nil || *got.CostCents != 300_000 {
		t.Errorf("got %+v\nwant %+v", got.Steps, want)
	}
	if fixed := calculate(t, "1500", 300_000); fixed.CostCents != nil || fixed.PriceCents != 150_000 {
		t.Errorf("fixed price = %+v", fixed)
	}
	// Each step is rounded so that together they are exactly the price.
	total := int64(105)
	for _, step := range calculate(t, "10% + 10% + 0,33%", 105).Steps {
		total += step.Cents
	}
	if price := calculate(t, "10% + 10% + 0,33%", 105).PriceCents; total != price {
		t.Errorf("the steps add up to %d, want %d", total, price)
	}
}

func TestErrors(t *testing.T) {
	broken := variables{
		"itself": "10% + ITSELF",
		"a":      "B + 1", "b": "C + 1", "c": "A + 1",
		"x0": "1 + 1", "x1": "X0 + X0 + X0 + X0", "x2": "X1 + X1 + X1 + X1", "x3": "X2 + X2 + X2 + X2",
	}
	tests := []struct {
		text     string
		want     ErrorCode
		wantText string
	}{
		{"", ErrorEmpty, ""},
		{"   ", ErrorEmpty, ""},
		{"10% + LAPISES", ErrorUnknownVariable, "LAPISES"},
		{"10% + ", ErrorMissingTerm, "+"},
		{"-", ErrorMissingTerm, "-"},
		{"5 + + 10%", ErrorMissingTerm, "+"},
		{"5 10%", ErrorMissingOperator, "10%"},
		{"21X0", ErrorMissingOperator, "X0"},
		{"25%25", ErrorMissingOperator, "25"},
		{"5 * 2", ErrorUnexpected, "*"},
		{"(5)", ErrorUnexpected, "("},
		{"5 + %", ErrorUnexpected, "%"},
		{"%25%", ErrorUnexpected, "%"},
		{"{a}", ErrorUnexpected, "{"},
		{"1,2345", ErrorInvalidNumber, "1,2345"},
		{"1.50.000", ErrorInvalidNumber, "1.50.000"},
		{"1500,", ErrorInvalidNumber, "1500,"},
		{"99999999999999999999", ErrorInvalidNumber, "99999999999999999999"},
		{"5 + 1001%", ErrorInvalidNumber, "1001%"},
		{strings.Repeat(" ", maxTextChars+1), ErrorTooLong, ""},
		{"1" + strings.Repeat("+1", maxTerms), ErrorTooLong, ""},

		{"30%", ErrorNeedsCost, ""},
		{"10 - 20", ErrorNegative, ""},
		{"999.999.999,99 + 1", ErrorTooLarge, ""},

		{"ITSELF", ErrorCycle, ""},
		{"1 + A", ErrorCycle, ""},
		{"X3", ErrorTooLong, ""},
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			_, err := broken.price(tt.text, nil)
			var failure *Error
			if !errors.As(err, &failure) {
				t.Fatalf("err = %v, want %s", err, tt.want)
			}
			if failure.Code != tt.want || failure.Text != tt.wantText {
				t.Errorf("got %s at %q, want %s at %q", failure.Code, failure.Text, tt.want, tt.wantText)
			}
		})
	}
}

func TestUsingAVariableTwiceIsNotACycle(t *testing.T) {
	diamond := variables{"top": "LEFT + RIGHT", "left": "BASE", "right": "BASE", "base": "10"}
	if got, err := diamond.price("TOP + BASE", nil); err != nil || got != 3000 {
		t.Errorf("price = %d, %v; want 3000", got, err)
	}
}

func TestTokens(t *testing.T) {
	tokens, _, err := Parse("5 +Lápises−iva + 1.500 *%5", shop.find)
	if codeOf(err) != ErrorUnknownVariable {
		t.Errorf("err = %v, want the first one", err)
	}
	want := []Token{
		{Text: "5", Kind: TokenAmount},
		{Text: " ", Kind: TokenSpace},
		{Text: "+", Kind: TokenOperator},
		{Text: "Lápises", Kind: TokenUnknown},
		{Text: "−", Kind: TokenOperator},
		{Text: "iva", Kind: TokenVariable, VariableID: "iva"},
		{Text: " ", Kind: TokenSpace},
		{Text: "+", Kind: TokenOperator},
		{Text: " ", Kind: TokenSpace},
		{Text: "1.500", Kind: TokenAmount},
		{Text: " ", Kind: TokenSpace},
		{Text: "*", Kind: TokenInvalid},
		{Text: "%5", Kind: TokenPercent},
	}
	if !slices.Equal(tokens, want) {
		t.Errorf("tokens = %+v\nwant     %+v", tokens, want)
	}
}

func TestTextIsWrittenTheSameWay(t *testing.T) {
	for text, want := range map[string]string{
		"iva+%20.5-1.500,05": "iva + 20,5% - 1500,05",
		"-lapices + 3":       "-lapices + 3",
	} {
		_, formula, err := Parse(text, shop.find)
		if err != nil {
			t.Fatal(err)
		}
		if got := formula.Text(func(id string) string { return id }); got != want {
			t.Errorf("text of %q = %q, want %q", text, got, want)
		}
	}
}

func TestEncode(t *testing.T) {
	_, formula, err := Parse("LAPICES + 21% - 1500", shop.find)
	if err != nil {
		t.Fatal(err)
	}
	const want = "+{lapices} +2100bp -150000c"
	if got := formula.Encode(); got != want {
		t.Errorf("encoded = %q, want %q", got, want)
	}
	for _, corrupt := range []string{"", "5c", "+", "+5", "+-5c", "+{}", "+{a", "+cost", "+99999999999999999999c"} {
		if _, err := Decode(corrupt); err == nil {
			t.Errorf("Decode(%q) succeeded", corrupt)
		}
	}
}

func TestReplaceKeepsThePrice(t *testing.T) {
	cost := int64(1_500_000)
	for _, text := range []string{"IVA_LAPICES", "5% - IVA_LAPICES", "IVA_LAPICES + 1000 + IVA_LAPICES"} {
		before, err := shop.price(text, &cost)
		if err != nil {
			t.Fatal(err)
		}
		_, formula, _ := Parse(text, shop.find)
		value, _ := shop.formula("iva_lapices")
		replaced := formula.Replace("iva_lapices", value)
		if replaced.Uses("iva_lapices") {
			t.Errorf("%s still uses the variable", text)
		}
		calculation, err := replaced.Calculate(&cost)
		if after := calculation.PriceCents; err != nil || after != before {
			t.Errorf("%s: price = %d, %v; want %d", text, after, err, before)
		}
	}
}

func TestIsName(t *testing.T) {
	for name, want := range map[string]bool{
		"IVA_LAPICES": true, "Lápices2": true, "_x": true,
		"": false, "2X1": false, "IVA LAPICES": false, "A-B": false,
	} {
		if IsName(name) != want {
			t.Errorf("IsName(%q) = %v", name, !want)
		}
	}
}

// Whatever is written, reading it never fails in another way, no piece of the text is
// lost, and a valid formula survives being stored and being shown.
func FuzzParse(f *testing.F) {
	for _, seed := range []string{"25% + 5", "%25+1.500,5", "5 - iva_lapices", "−ñ%\xff", "1.,%", "é + 2"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, text string) {
		tokens, formula, err := Parse(text, shop.find)
		var joined strings.Builder
		for _, token := range tokens {
			joined.WriteString(token.Text)
		}
		if joined.String() != text {
			t.Fatalf("tokens join to %q, want %q", joined.String(), text)
		}
		if err != nil {
			if codeOf(err) == "" {
				t.Fatalf("err = %v, want an *Error", err)
			}
			return
		}
		decoded, err := Decode(formula.Encode())
		if err != nil || !slices.Equal(decoded.terms, formula.terms) {
			t.Fatalf("stored %q and read %+v, %v", formula.Encode(), decoded, err)
		}
		shown := formula.Text(func(id string) string { return id })
		_, again, err := Parse(shown, shop.find)
		if err != nil || !slices.Equal(again.terms, formula.terms) {
			t.Fatalf("%q was shown as %q, which reads %+v, %v", text, shown, again, err)
		}
		cost := int64(MaxCents)
		if price, err := shop.price(text, &cost); err == nil && (price < 0 || price > MaxCents) {
			t.Fatalf("price of %q = %d", text, price)
		}
	})
}

func TestTaxIsInThePrice(t *testing.T) {
	taxed := func(id string) (Formula, bool) {
		value, ok := shop.formula(id)
		if id == "iva" || id == "iva_lapices" {
			value = value.AsTax(id)
		}
		return value, ok
	}
	cents := func(value int64) *int64 { return &value }
	iva := Tax{VariableID: "iva", BasisPoints: 2100}
	tests := []struct {
		text  string
		price int64
		want  *int64
		taxes []Tax
	}{
		{"LAPICES + IVA", 157_300, cents(27_300), []Tax{iva}},
		{"IVA + LAPICES", 157_300, cents(27_300), []Tax{iva}}, // On the price with the markup, in any order.
		{"DE_LISTA", 157_300, cents(27_300), []Tax{iva}},      // It is known through another variable.
		{"IVA + 210", 142_000, cents(24_645), []Tax{iva}},     // Also on what is added at the end.
		{"IVA_LAPICES", 271_000, cents(171_000),
			[]Tax{{VariableID: "iva_lapices", BasisPoints: 2100}, {VariableID: "iva_lapices", Cents: 150_000}}},
		{"30% + 21%", 157_300, nil, nil},
		{"IVA - IVA", 95_590, cents(16_590), []Tax{iva}},
		{"1500", 150_000, nil, nil},
	}
	for _, tt := range tests {
		_, formula, err := Parse(tt.text, shop.find)
		if err != nil {
			t.Fatal(err)
		}
		expanded, err := formula.Expand(taxed)
		if err != nil {
			t.Fatal(err)
		}
		cost := int64(100_000)
		got, err := expanded.Calculate(&cost)
		if err != nil || got.PriceCents != tt.price {
			t.Errorf("%s = %d, %v; want %d", tt.text, got.PriceCents, err, tt.price)
		}
		if (got.TaxCents == nil) != (tt.want == nil) || got.TaxCents != nil && *got.TaxCents != *tt.want {
			t.Errorf("tax of %s = %v, want %v", tt.text, got.TaxCents, tt.want)
		}
		if taxes := expanded.Taxes(); !slices.Equal(taxes, tt.taxes) {
			t.Errorf("taxes of %s = %+v, want %+v", tt.text, taxes, tt.taxes)
		}
	}
}
