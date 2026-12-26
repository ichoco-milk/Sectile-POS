package products

import (
	"testing"

	"pos/internal/events"
)

// Each count comes after those of its left, and says how many units had moved until then of all that was counted.
func TestUnitsAfterCounting(t *testing.T) {
	alone := func(id string, quantity, moved int64) events.Value[count] {
		return events.Value[count]{RecordID: id, Value: count{Quantity: quantity, Moved: moved}}
	}
	together := func(quantity, moved int64, ids ...string) events.Value[count] {
		return events.Value[count]{RecordID: ids[0], Value: count{Quantity: quantity, Moved: moved, Of: ids}}
	}
	moved := moves{"a": 5, "b": -2}
	tests := []struct {
		name   string
		counts []events.Value[count]
		want   int64
	}{
		{"nothing was counted", nil, 5 - 2},
		{"what moved before the count is in it", []events.Value[count]{alone("a", 10, 1), alone("b", 4, -2)}, (10 + 4) + 4},
		{"only one was counted", []events.Value[count]{alone("b", 4, 0)}, 4 - 2 + 5},
		{"two PCs counted the same", []events.Value[count]{alone("a", 10, 5), alone("a", 7, 5), alone("b", 4, -2)}, 7 + 4},
		{"both were counted together", []events.Value[count]{together(20, 3, "a", "b")}, 20},
		{"one was counted before without knowing", []events.Value[count]{alone("a", 10, 5), together(20, 2, "a", "b")}, 20 + 1},
		{"what is only in a count that was left out is not known", []events.Value[count]{together(9, 0, "b", "c"), together(20, 3, "a", "b")}, 20},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := moved.after(tt.counts); got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}
