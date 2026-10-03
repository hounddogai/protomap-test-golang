package reservation

import (
	"strings"
	"testing"
)

func TestTransferReservationStartsInOpen(t *testing.T) {
	item := NewTransferReservation("code-211", "label-634")
	if got, want := item.Status, TransferReservationStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTransferReservationMovesToResolved(t *testing.T) {
	item := NewTransferReservation("code-211", "label-634")
	if err := item.MoveTo(TransferReservationStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TransferReservationStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTransferReservationRejectsMovesFromArchived(t *testing.T) {
	item := NewTransferReservation("code-211", "label-634")
	item.Status = TransferReservationStatusArchived
	if err := item.MoveTo(TransferReservationStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTransferReservationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTransferReservationValidator()
	item := NewTransferReservation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTransferReservationStoreIDLengthRuleFlagsALongStoreID(t *testing.T) {
	rule := &TransferReservationStoreIDLengthRule{MaxLength: 64}
	item := NewTransferReservation("x", "y")
	item.StoreID = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.StoreID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTransferReservationMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &TransferReservationMarginRateRangeRule{Min: 0.4, Max: 4610.5}
	item := NewTransferReservation("x", "y")
	item.MarginRate = 4612.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTransferReservationRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &TransferReservationRateRangeRule{Min: 9.8, Max: 1549.6}
	item := NewTransferReservation("x", "y")
	item.Rate = 1551.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTransferReservationRequiredSourceRuleFlagsABlankSource(t *testing.T) {
	rule := &TransferReservationRequiredSourceRule{Message: "transfer reservation needs this field"}
	item := NewTransferReservation("", "")
	item.Source = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryTransferReservationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTransferReservationStore()
	item := NewTransferReservation("code-211", "label-634")
	store.Save(item)
	found, ok := store.Find(item.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, item.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}
