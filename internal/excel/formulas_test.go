package excel

import (
	"database/sql"
	"path/filepath"
	"testing"

	"pos/internal/database"
	"pos/internal/store"
	"pos/internal/variables"
	"pos/internal/xlsx"
)

func openDatabase(t *testing.T) *sql.DB {
	t.Helper()
	db, err := database.Open(t.Context(), filepath.Join(t.TempDir(), "pos.db"), "pc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func createVariables(t *testing.T, db *sql.DB, formulas ...[2]string) variables.Set {
	t.Helper()
	for _, variable := range formulas {
		details := variables.Details{Name: &variable[0], Definition: &variables.Definition{Formula: variable[1]}}
		if _, err := variables.Create(t.Context(), db, details); err != nil {
			t.Fatalf("%s: %v", variable[0], err)
		}
	}
	set, err := variables.Load(t.Context(), store.New(db))
	if err != nil {
		t.Fatal(err)
	}
	return set
}

var shopVariables = [][2]string{
	{"LAPICES", "30%"}, {"ENVÍO", "200 + 50"}, {"COMBO", "10% + 5% + 100"}, {"OFERTA", "-10%"},
	{"IVA21", "21%"}, {"C", "5%"}, {"R1C1", "6%"}, {"FIN_", "7%"}, {"FIN", "8%"},
}

func TestAFormulaGoesToExcelAndBack(t *testing.T) {
	set := createVariables(t, openDatabase(t), shopVariables...)
	named, _ := newNames(set)
	for text, want := range map[string]string{
		"LAPICES + IVA":                 "ROUND(C7*(1+LAPICES)*(1+IVA),2)",
		"20% + 3000":                    "ROUND(C7*(1+20%)+3000,2)",
		"3000 + 20,5% - 0,25":           "ROUND(C7*(1+20.5%)+3000-0.25,2)",
		"0% + 100":                      "ROUND(C7*(1+0%)+100,2)",
		"-10% + ENVÍO":                  "ROUND(C7*(1-10%)+ENVÍO,2)",
		"-100 + 200":                    "-100+200",
		"1500 + ENVÍO":                  "1500+ENVÍO",
		"1500 - ENVÍO + 3":              "1500-ENVÍO+3",
		"COMBO":                         "ROUND(C7*(1+COMBO)+COMBO.FIJO,2)",
		"50% - COMBO":                   "ROUND(C7*(1+50%)*(1+COMBO.MENOS)-COMBO.FIJO,2)",
		"OFERTA - OFERTA":               "ROUND(C7*(1+OFERTA)*(1-OFERTA),2)",
		"IVA21 + C + R1C1 + FIN_ + FIN": "ROUND(C7*(1+IVA21_)*(1+C_)*(1+R1C1_)*(1+FIN__)*(1+FIN),2)",
	} {
		parsed, err := set.Parse(text)
		if err != nil {
			t.Fatal(err)
		}
		got, isWritten := named.formulaForExcel(parsed, "C7")
		if !isWritten || got != want {
			t.Errorf("%s in Excel = %s, want %s", text, got, want)
		}
		back, isRead := named.formulaForPOS(got, costAt, 7)
		if !isRead {
			t.Errorf("%s was not read back", got)
			continue
		}
		again, err := set.Parse(back)
		if err != nil {
			t.Fatalf("%s back is %s: %v", text, back, err)
		}
		cost := int64(98_765)
		before, _ := set.Price(parsed, &cost)
		after, err := set.Price(again, &cost)
		if err != nil || before.PriceCents != after.PriceCents || set.UsesCost(parsed) != set.UsesCost(again) {
			t.Errorf("%s back is %s: %d, %v; want %d", text, back, after.PriceCents, err, before.PriceCents)
		}
	}
}

func TestReadsWhatPeopleWriteInExcel(t *testing.T) {
	named, _ := newNames(createVariables(t, openDatabase(t), shopVariables...))
	for text, want := range map[string]string{
		"C7*1.3":                      "30%",
		"C7 * 1.3 * 1.21":             "30% + 21%",
		"1.21*C7":                     "21%",
		"(1+30%)*(1+IVA)*C7":          "30% + IVA",
		"$C$7*(1+0.3)+500":            "30% + 500",
		"C7+C7*30%":                   "30%",
		"C7*30%+C7":                   "30%",
		"C7+C7*IVA":                   "IVA",
		"C7-C7*IVA":                   "-IVA",
		"C7*1.3+C7*1.3*21%":           "30% + 21%",
		"C7-C7*10%":                   "-10%",
		"(C7+100)*1.5":                "50% + 150",
		"C7+500":                      "0% + 500",
		"+C7":                         "0%",
		"C7*2":                        "100%",
		"C7/2":                        "-50%",
		"ROUND(C7*(1+iva)+ENVÍO, 2)":  "IVA + ENVÍO",
		"1000+200":                    "1000 + 200",
		"1000*1.21":                   "1210",
		"1000/3":                      "333,33",
		"-(100-300)":                  "-100 + 300",
		"C7*(1+COMBO)+COMBO.FIJO+100": "COMBO + 100",
	} {
		if got, isRead := named.formulaForPOS(text, costAt, 7); !isRead || got != want {
			t.Errorf("%s = %q, %v; want %q", text, got, isRead, want)
		}
	}
	for _, text := range []string{
		"C8*1.3", "Hoja2!C7*1.3", "D7*1.3", "ROUNDUP(C7*1.3,-2)", "ROUND(C7*1.3,0)", "C7/0.7", "C7*C7", "C7^2", "C7*IVA", "C7+IVA",
		"C7*(1+COMBO)", "C7*(1-COMBO)", "C7*(1+NADA)", "IF(C7>0,C7*2,0)", "C7*", "(C7", "", "C7/0", "C7*-1", `"a"`, "C7*(1+IVA+10%)", "1e99*C7", "C7 1",
	} {
		if got, isRead := named.formulaForPOS(text, costAt, 7); isRead {
			t.Errorf("%s = %q, want nothing", text, got)
		}
	}
}

func TestACellIsTheSameInAnotherRowAndProgram(t *testing.T) {
	key := cellKey(xlsx.Value{Formula: "ROUND(C2*(1+IVA)+100,2)"}, costAt, 2)
	if got := cellKey(xlsx.Value{Formula: "ROUND( $C9 * (1+Iva) + 100, 2 )"}, costAt, 9); got != key {
		t.Errorf("got %s, want %s", got, key)
	}
	if got := cellKey(xlsx.Value{Formula: "ROUND(C2*(1+IVA)+100,2)"}, costAt, 9); got == key {
		t.Error("the cost of another product is taken for its own")
	}
}

func FuzzFormulaForPOS(f *testing.F) {
	for _, text := range []string{"ROUND(C7*(1+IVA)+100,2)", "C7+C7*30%", "-(1.2.3%%)/C7", "((((", "-A0", "1E+99", "1E+999999999", "IVA*C7%/3-ENV.FIJO", "$A$1!C7"} {
		f.Add(text)
	}
	f.Fuzz(func(t *testing.T, text string) {
		names{"IVA": {}, "ENV": {}}.formulaForPOS(text, costAt, 7)
		xlsx.Move(text, 3, -5)
	})
}
