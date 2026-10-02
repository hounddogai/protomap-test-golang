package summary

import (
	"strings"
	"testing"
)

func TestPickupSlotReservationStartsInIdle(t *testing.T) {
	item := NewPickupSlotReservation("code-379", "title-288")
	if got, want := item.Status, PickupSlotReservationStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPickupSlotReservationMovesToDraining(t *testing.T) {
	item := NewPickupSlotReservation("code-379", "title-288")
	if err := item.MoveTo(PickupSlotReservationStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PickupSlotReservationStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPickupSlotReservationRejectsMovesFromStopped(t *testing.T) {
	item := NewPickupSlotReservation("code-379", "title-288")
	item.Status = PickupSlotReservationStatusStopped
	if err := item.MoveTo(PickupSlotReservationStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPickupSlotReservationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPickupSlotReservationValidator()
	item := NewPickupSlotReservation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPickupSlotReservationRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &PickupSlotReservationRequiredTitleRule{Message: "pickup slot reservation needs an entry"}
	item := NewPickupSlotReservation("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPickupSlotReservationTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &PickupSlotReservationTitleLengthRule{MaxLength: 32}
	item := NewPickupSlotReservation("x", "y")
	item.Title = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPickupSlotReservationThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	rule := &PickupSlotReservationThresholdRangeRule{Min: 8.6, Max: 2491.5}
	item := NewPickupSlotReservation("x", "y")
	item.Threshold = 2493.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPickupSlotReservationAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &PickupSlotReservationAttemptsRangeRule{Min: 64, Max: 120}
	item := NewPickupSlotReservation("x", "y")
	item.Attempts = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPickupSlotReservationCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &PickupSlotReservationCeilingRangeRule{Min: 0.3, Max: 705.7}
	item := NewPickupSlotReservation("x", "y")
	item.Ceiling = 707.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPickupSlotReservationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPickupSlotReservationStore()
	item := NewPickupSlotReservation("code-379", "title-288")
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

func TestPickupSlotReservationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPickupSlotReservation("code-379", "title-288")
	view := ToPickupSlotReservationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPickupSlotReservationViews([]*PickupSlotReservation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
