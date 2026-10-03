package table

import (
	"testing"
)

func TestRejectsRowsOfTheWrongWidth(t *testing.T) {
	grid := NewTable("Totals", []string{"region", "total"})
	if err := grid.AddRow([]string{"north"}); err == nil {
		t.Errorf("expected short row to fail")
	}
	if err := grid.AddRow([]string{"north", "12"}); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := grid.CSV(), "region,total\nnorth,12"; got != want {
		t.Errorf("csv: got %v, want %v", got, want)
	}
}
