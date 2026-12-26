package invoices

import (
	"errors"
	"math/rand/v2"
	"reflect"
	"testing"

	"pos/internal/variables"
)

func TestTheIVAIsFoundAmongTheTaxes(t *testing.T) {
	percent := func(name string, basisPoints int64) variables.Tax {
		return variables.Tax{Name: name, BasisPoints: basisPoints}
	}
	for _, test := range []struct {
		taxes []variables.Tax
		want  int64
	}{
		{nil, 2_100},
		{[]variables.Tax{percent("IVA", 1_050)}, 1_050},
		{[]variables.Tax{percent("INTERNOS", 800), percent("Iva_reducido", 1_050)}, 1_050},
		{[]variables.Tax{percent("IVA 27", 2_700)}, 2_700},
		{[]variables.Tax{percent("IVANA", 300)}, 2_100},
		{[]variables.Tax{percent("EXENTO", 0)}, NoVAT},
		{[]variables.Tax{percent("IVA", 2_100), percent("IVA2", 2_100)}, 2_100},
	} {
		if got, err := vatOf(test.taxes, 2_100); err != nil || got != test.want {
			t.Errorf("%v: got %d, %v; want %d", test.taxes, got, err, test.want)
		}
	}
	for _, taxes := range [][]variables.Tax{
		{percent("IVA", 2_200)},
		{{Name: "IVA", Cents: 500}},
		{percent("IVA", 2_100), percent("IVA_REDUCIDO", 1_050)},
		{percent("IVA", 2_100), percent("EXENTO", 0)},
	} {
		if got, err := vatOf(taxes, 2_100); !errors.Is(err, ErrUnknownVAT) {
			t.Errorf("%v: got %d, %v; want ErrUnknownVAT", taxes, got, err)
		}
	}
}

func TestTheIVAComesOutOfThePrice(t *testing.T) {
	items := []Item{{"Yerba", 2, 60_500, 2_100}, {"Pan", 1, 11_050, 1_050}, {"Libro", 1, 5_000, NoVAT}, {"Bolsa", 1, 0, 2_700}}
	got := newAmounts(items, 137_050, IssuerRegistered)
	want := Amounts{
		TotalCents: 137_050, NetCents: 110_000, ExemptCents: 5_000,
		VAT: []VAT{{1_050, 10_000, 1_050}, {2_100, 100_000, 21_000}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}

	got = newAmounts(items, 137_050, IssuerMonotributo)
	if want := (Amounts{TotalCents: 137_050, NetCents: 137_050, VAT: []VAT{}}); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

// ARCA rejects what does not add up.
func TestTheAmountsAlwaysAddUp(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	rates := []int64{NoVAT, 0, 250, 500, 1_050, 2_100, 2_700}
	for range 20_000 {
		var items []Item
		var total int64
		for range 1 + random.IntN(6) {
			item := Item{Quantity: 1 + random.Int64N(9), PriceCents: 1 + random.Int64N(500_000), VATBasisPoints: rates[random.IntN(len(rates))]}
			if random.IntN(5) == 0 {
				item.PriceCents = 1 + random.Int64N(9)
			}
			items = append(items, item)
			total += item.Quantity * item.PriceCents
		}
		paid := max(1, total-random.Int64N(10_000))
		amounts := newAmounts(items, paid, IssuerRegistered)
		sum, net := amounts.NetCents+amounts.ExemptCents, int64(0)
		for _, vat := range amounts.VAT {
			sum, net = sum+vat.Cents, net+vat.NetCents
			if difference := vat.NetCents*vat.BasisPoints - vat.Cents*10_000; difference > 10_000 || difference < -10_000 {
				t.Fatalf("%v of %d: the IVA is not that of its net: %+v", items, paid, vat)
			}
			if vat.NetCents < 0 || vat.Cents < 0 {
				t.Fatalf("%v of %d: got %+v", items, paid, amounts)
			}
		}
		if sum != paid || net != amounts.NetCents || amounts.TotalCents != paid {
			t.Fatalf("%v of %d: got %+v", items, paid, amounts)
		}
	}
}

func TestACUITHasItsDigit(t *testing.T) {
	for _, text := range []string{"20123456786", "30500010912", "33693450239"} {
		if !IsCUIT(text) {
			t.Errorf("%s was not taken for a CUIT", text)
		}
	}
	for _, text := range []string{"", "20123456785", "2012345678", "20-12345678-6", "2012345678a", "201234567866"} {
		if IsCUIT(text) {
			t.Errorf("%s was taken for a CUIT", text)
		}
	}
}
