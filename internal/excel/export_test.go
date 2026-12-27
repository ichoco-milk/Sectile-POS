package excel

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"pos/internal/payments"
	"pos/internal/sales"
	"pos/internal/xlsx"
)

func readRows(t *testing.T, file []byte, sheet string) []string {
	t.Helper()
	read, err := xlsx.Open(file)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := read.Rows(sheet)
	if err != nil {
		t.Fatal(err)
	}
	var list []string
	for _, row := range rows {
		text := ""
		for i, value := range row.Values {
			if i > 0 {
				text += "|"
			}
			if value.Formula != "" {
				text += "=" + value.Formula + "→"
			}
			text += value.Text
		}
		list = append(list, text)
	}
	return list
}

func TestTheSalesThatWereCancelledAreApart(t *testing.T) {
	s := newShop(t)
	agua := s.add("Agua", "0012", "1500")
	sell := func(quantity, paid int64) string {
		t.Helper()
		id := uuid.NewString()
		_, err := sales.Save(t.Context(), s.db, id, sales.Details{
			Items:    []sales.Item{{ProductID: agua, Name: "Agua", Quantity: quantity, PriceCents: 150_050}},
			Payments: []sales.Payment{{Method: payments.MethodCash, AmountCents: paid}},
		})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	sell(2, 300_000)
	if err := sales.Cancel(t.Context(), s.db, sell(1, 150_000)); err != nil {
		t.Fatal(err)
	}

	today := time.Now().Format(time.DateOnly)
	var file bytes.Buffer
	if err := WriteSales(t.Context(), s.db, Period{today, today}, &file); err != nil {
		t.Fatal(err)
	}
	withoutTime := func(rows []string) []string {
		for i, row := range rows[1:] {
			var day int
			var hour float64
			var rest string
			if _, err := fmt.Sscanf(row, "%d|%g|%s", &day, &hour, &rest); err != nil {
				t.Fatalf("%s: %v", row, err)
			}
			if got := firstDay.AddDate(0, 0, day).Format(time.DateOnly); got != today || hour < 0 || hour >= 1 {
				t.Errorf("%s: it is of %s", row, got)
			}
			rows[i+1] = rest
		}
		return rows
	}
	if got, want := withoutTime(readRows(t, file.Bytes(), "Ventas")), []string{
		"Fecha|Hora|Ticket|Cobrado|Efectivo|Transferencia|Descuento por redondeo", "A-0001|3000|3000|0|1",
	}; !slices.Equal(got, want) {
		t.Errorf("sales = %q, want %q", got, want)
	}
	if got, want := withoutTime(readRows(t, file.Bytes(), "Detalle")), []string{
		"Fecha|Hora|Ticket|Código de barras|Producto|Cantidad|Precio por unidad|Subtotal", "A-0001|0012|Agua|2|1500.50|3001",
	}; !slices.Equal(got, want) {
		t.Errorf("detail = %q, want %q", got, want)
	}
	if got := readRows(t, file.Bytes(), "Anuladas"); len(got) != 2 {
		t.Errorf("cancelled = %q, want one", got)
	}

	for _, period := range []Period{{"2026-12-25", "2026-12-24"}, {"", today}, {"25/12/2026", today}} {
		if err := WriteSales(t.Context(), s.db, period, &file); !errors.Is(err, ErrInvalid) {
			t.Errorf("%v: err = %v, want %v", period, err, ErrInvalid)
		}
	}
}

func TestTheVariablesAreInTheirSheet(t *testing.T) {
	s := newShop(t)
	s.add("Agua", "", "COMBO")
	got := readRows(t, s.export(), variablesSheet)
	for _, want := range []string{"COMBO|10% + 5% + 100|0.155|100||1", "ENVÍO|200 + 50||250||0", "IVA|21%|0.21||Sí|0", "OFERTA|-10%|-0.1|||0"} {
		if !slices.Contains(got, want) {
			t.Errorf("%q is not in %q", want, got)
		}
	}
}
