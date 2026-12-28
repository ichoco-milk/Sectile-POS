package merge

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"pos/internal/conflicts"
	"pos/internal/database"
	"pos/internal/products"
	"pos/internal/replication"
	"pos/internal/variables"
)

// pc is one that was never linked with any other.
type pc struct {
	t          *testing.T
	connection *database.Connection
	id, folder string
}

func newPC(t *testing.T, id string) *pc {
	t.Helper()
	folder := t.TempDir()
	p := &pc{t: t, id: id, folder: folder, connection: database.NewConnection(filepath.Join(folder, "pos.db"), id)}
	t.Cleanup(func() { p.check(p.connection.Close()) })
	return p
}

func (p *pc) check(err error) {
	p.t.Helper()
	if err != nil {
		p.t.Fatalf("%s: %v", p.id, err)
	}
}

func (p *pc) db() *sql.DB {
	p.t.Helper()
	db, err := p.connection.Get(p.t.Context())
	p.check(err)
	return db
}

func (p *pc) addProduct(name, barcode, formula string, quantity int64) string {
	p.t.Helper()
	id, err := products.Create(p.t.Context(), p.db(), "", products.Details{
		Name: &name, Barcode: &barcode, Price: &products.Price{CostCents: new(int64(1000)), Formula: formula},
		Quantity: &products.QuantityChange{Kind: products.QuantityCount, Amount: quantity},
	}, nil)
	p.check(err)
	return id
}

func (p *pc) addVariable(name, formula string) string {
	p.t.Helper()
	id, err := variables.Create(p.t.Context(), p.db(), variables.Details{Name: &name, Definition: &variables.Definition{Formula: formula}})
	p.check(err)
	return id
}

func (p *pc) updateTax(formula string) {
	p.t.Helper()
	list, err := variables.List(p.t.Context(), p.db())
	p.check(err)
	p.check(variables.Update(p.t.Context(), p.db(), list[0].ID, "", variables.Details{Definition: &variables.Definition{Formula: formula, IsTax: true}}))
}

// startWith starts a merge with all that the other PC has.
func (p *pc) startWith(other *pc) *Merge {
	p.t.Helper()
	p.check(variables.StateStart(p.t.Context(), other.db()))
	m, err := Start(p.t.Context(), p.connection)
	p.check(err)
	p.t.Cleanup(func() { p.check(m.Discard()) })
	_, err = replication.Copy(p.t.Context(), other.db(), m.db, 0)
	p.check(err)
	return m
}

func (p *pc) compare(m *Merge) Summary {
	p.t.Helper()
	summary, err := m.Compare(p.t.Context())
	p.check(err)
	return summary
}

func (p *pc) checkSummary(m *Merge, want Summary) {
	p.t.Helper()
	got := p.compare(m)
	if fmt.Sprintf("%+v", got) != fmt.Sprintf("%+v", want) {
		p.t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

// describe has a line for each product, by name.
func describe(ctx context.Context, t *testing.T, db *sql.DB) string {
	t.Helper()
	page, err := products.List(ctx, db, "", 1)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, product := range page.Products {
		lines = append(lines, fmt.Sprintf("%s %s %s=%d x%d", product.Name, product.Barcode, product.Formula, *product.PriceCents, product.Quantity))
	}
	slices.Sort(lines)
	return strings.Join(lines, "\n")
}

// These are of two makers, and the others are ones that a shop made up.
const (
	penCode   = "7791234567898"
	glueCode  = "7790895000997"
	ownCode   = "0001"
	otherCode = "0002"
)

// twoShops returns two PCs with a product of each kind.
func twoShops(t *testing.T) (here, there *pc) {
	here, there = newPC(t, "here"), newPC(t, "there")
	for _, p := range []*pc{here, there} {
		p.addVariable("LISTA", "30%")
		p.addVariable("PAPEL", "LISTA + 5")
	}
	here.addProduct("Goma", "", "PAPEL", 3)
	there.addProduct("GOMA", "", "PAPEL", 4)
	here.addProduct("Lapicera", penCode, "LISTA", 10)
	there.addProduct("Lapicera azul", penCode, "LISTA", 8)
	here.addProduct("Voligoma", glueCode, "40%", 0)
	there.addProduct("Voligoma", glueCode, "50%", 6)
	here.addProduct("Regla", ownCode, "10%", 1)
	there.addProduct("Tijera", ownCode, "20%", 1)
	here.addProduct("Cuaderno", "", "30%", 2)
	there.addProduct("Cuaderno", otherCode, "30%", 0)
	here.addProduct("Mochila", "", "30%", 1)
	// Whoever has it twice in one PC knows why.
	there.addProduct("Afiche", "", "30%", 1)
	there.addProduct("Afiche", "", "30%", 1)
	deleted := there.addProduct("Mochila", "", "30%", 1)
	there.check(products.Delete(t.Context(), there.db(), deleted))
	return here, there
}

func TestHowTwoPCsWouldBeTogether(t *testing.T) {
	here, there := twoShops(t)
	before := describe(t.Context(), t, here.db())
	m := here.startWith(there)
	want := Summary{OnlyHere: 1, OnlyThere: 2, Same: 1, Different: 3, Doubtful: 1, HasUnitsInBoth: true}
	here.checkSummary(m, want)
	// It can be asked again.
	here.checkSummary(m, want)

	here.check(m.Discard())
	if after := describe(t.Context(), t, here.db()); after != before {
		t.Errorf("this PC changed from\n%s\nto\n%s", before, after)
	}
	checkFiles(t, here)
}

// checkFiles tells whether there is nothing but the database, and as many backups as it says.
func checkFiles(t *testing.T, p *pc, backups ...string) {
	t.Helper()
	var got []string
	entries, err := os.ReadDir(p.folder)
	p.check(err)
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), "pos.db") && entry.Name() != "backups" {
			got = append(got, entry.Name())
		}
	}
	entries, _ = os.ReadDir(filepath.Join(p.folder, "backups"))
	for _, entry := range entries {
		// Without the date.
		got = append(got, entry.Name()[:strings.LastIndex(entry.Name(), "-")-9])
	}
	if !slices.Equal(got, backups) {
		t.Errorf("%s: got the files %q, want %q", p.id, got, backups)
	}
}

func TestJoinTheProductsOfTwoPCs(t *testing.T) {
	// What does not depend on the choices.
	const rest = "Afiche  30%=1300 x1\nAfiche  30%=1300 x1\n"
	const last = "Mochila  30%=1300 x1\nRegla 0001 10%=1100 x1\nTijera 0001 20%=1200 x1\n"
	for _, test := range []struct {
		Choices
		want     string
		toReview int
	}{
		{
			Choices{Units: Neither, Details: Neither},
			rest + "Cuaderno  30%=1300 x2\nCuaderno 0002 30%=1300 x0\nGOMA  PAPEL=1800 x7\nLapicera 7791234567898 LISTA=1300 x10\n" +
				"Lapicera azul 7791234567898 LISTA=1300 x8\n" + last + "Voligoma 7790895000997 40%=1400 x0\nVoligoma 7790895000997 50%=1500 x6",
			4,
		},
		{
			Choices{Units: Here, Details: Here},
			rest + "Cuaderno 0002 30%=1300 x2\nGOMA  PAPEL=1800 x3\nLapicera 7791234567898 LISTA=1300 x10\n" + last +
				"Voligoma 7790895000997 40%=1400 x6",
			1,
		},
		{
			Choices{Units: There, Details: There},
			rest + "Cuaderno 0002 30%=1300 x2\nGOMA  PAPEL=1800 x4\nLapicera azul 7791234567898 LISTA=1300 x8\n" + last +
				"Voligoma 7790895000997 50%=1500 x6",
			1,
		},
		{
			Choices{Units: Neither, Details: Here},
			rest + "Cuaderno 0002 30%=1300 x2\nGOMA  PAPEL=1800 x7\nLapicera 7791234567898 LISTA=1300 x18\n" + last +
				"Voligoma 7790895000997 40%=1400 x6",
			1,
		},
	} {
		t.Run(fmt.Sprintf("units %s, details %s", test.Units, test.Details), func(t *testing.T) {
			here, there := twoShops(t)
			m := here.startWith(there)
			here.compare(m)
			toReview, err := m.Join(t.Context(), test.Choices)
			here.check(err)
			if toReview != test.toReview {
				t.Errorf("got %d to review, want %d", toReview, test.toReview)
			}
			if got := describe(t.Context(), t, m.Database()); got != test.want {
				t.Errorf("got\n%s\nwant\n%s", got, test.want)
			}
		})
	}
}

func TestAnswersThatThereAreNot(t *testing.T) {
	here, there := twoShops(t)
	m := here.startWith(there)
	for _, choices := range []Choices{{}, {Units: Here}, {Units: "x", Details: There}} {
		if _, err := m.Join(t.Context(), choices); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v: got %v, want ErrInvalid", choices, err)
		}
	}
}

func TestVariablesThatAreDifferentAreSettledFirst(t *testing.T) {
	here, there := newPC(t, "here"), newPC(t, "there")
	here.addVariable("LISTA", "30%")
	there.addVariable("LISTA", "50%")
	for _, p := range []*pc{here, there} {
		p.addVariable("PAPEL", "LISTA + 5")
		p.addProduct("Goma", "", "PAPEL", 1)
		p.addProduct("Regla", "", "IVA", 1)
	}
	// Only one of the PCs changed it, so the prices of the other one would change on their own.
	there.updateTax("10,5%")
	m := here.startWith(there)
	summary := here.compare(m)
	var names []string
	for _, conflict := range summary.Variables {
		text := conflict.Variables[0].Name
		for _, side := range conflict.Sides {
			text += fmt.Sprintf(" %s=%s", side.DeviceID, side.Said.Definition.Value.Formula)
		}
		names = append(names, text)
	}
	slices.Sort(names)
	if len(names) != 3 || !strings.HasPrefix(names[0], "IVA ") || !strings.Contains(names[0], "here=21%") || !strings.Contains(names[0], "there=10,5%") {
		t.Fatalf("got the conflicts %q", names)
	}
	if summary.Same != 1 || summary.Different != 1 {
		t.Errorf("got %+v, want the prices that use the list to be different", summary)
	}

	for _, conflict := range summary.Variables {
		switch conflict.Variables[0].Name {
		case "IVA":
			i := slices.IndexFunc(conflict.Sides, func(side conflicts.Side[variables.Said]) bool { return side.DeviceID == "here" })
			version := conflict.Sides[i].Said.Definition.Version
			here.check(variables.Settle(t.Context(), m.Database(), conflict.Variables[0].ID, conflict.Revision, variables.Choices{Definition: &version}))
		case "LISTA":
			here.check(variables.Join(t.Context(), m.Database(), conflict.Variables[0].ID, conflict.Variables[1].ID, conflict.Revision))
		}
	}
	// What uses the list is the same on its own.
	here.checkSummary(m, Summary{Same: 2, HasUnitsInBoth: true})
	if _, err := m.Join(t.Context(), Choices{Units: Neither, Details: Neither}); err != nil {
		t.Fatal(err)
	}
	if got := describe(t.Context(), t, m.Database()); !strings.Contains(got, "Regla  IVA=1210 x2") {
		t.Errorf("got\n%s", got)
	}
}

func TestUseTheMergedData(t *testing.T) {
	here, there := twoShops(t)
	m := here.startWith(there)
	here.compare(m)
	if _, err := m.Join(t.Context(), Choices{Units: Neither, Details: There}); err != nil {
		t.Fatal(err)
	}
	// This is done while the user decides.
	here.addProduct("Compás", "", "30%", 5)
	want := describe(t.Context(), t, m.Database()) + "\nCompás  30%=1300 x5"
	here.check(m.Use(t.Context(), here.connection))
	here.check(m.Discard())
	lines := strings.Split(want, "\n")
	slices.Sort(lines)
	if got := describe(t.Context(), t, here.db()); got != strings.Join(lines, "\n") {
		t.Errorf("got\n%s\nwant\n%s", got, strings.Join(lines, "\n"))
	}
	checkFiles(t, here, "pos-replaced")
	here.addProduct("Birome", "", "30%", 1)
}

// The copy of a merge that a power failure cut is not used by the next one.
func TestAMergeThatDidNotEnd(t *testing.T) {
	here, there := newPC(t, "here"), newPC(t, "there")
	here.addProduct("Goma", "", "30%", 1)
	there.addProduct("Regla", "", "30%", 1)
	for _, suffix := range []string{"", "-wal", "-shm"} {
		here.check(os.WriteFile(filepath.Join(here.folder, "merging.db"+suffix), []byte("half"), 0o600))
	}
	m := here.startWith(there)
	here.checkSummary(m, Summary{OnlyHere: 1, OnlyThere: 1})
	here.check(m.Discard())
	here.check(m.Discard())
	checkFiles(t, here)
}
