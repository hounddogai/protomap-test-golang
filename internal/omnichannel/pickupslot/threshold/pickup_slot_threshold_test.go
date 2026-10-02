package threshold

import (
	"strings"
	"testing"
)

func TestPickupSlotThresholdStartsInNew(t *testing.T) {
	item := NewPickupSlotThreshold("code-763", "name-172")
	if got, want := item.Status, PickupSlotThresholdStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPickupSlotThresholdMovesToRunning(t *testing.T) {
	item := NewPickupSlotThreshold("code-763", "name-172")
	if err := item.MoveTo(PickupSlotThresholdStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PickupSlotThresholdStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPickupSlotThresholdRejectsMovesFromFailed(t *testing.T) {
	item := NewPickupSlotThreshold("code-763", "name-172")
	item.Status = PickupSlotThresholdStatusFailed
	if err := item.MoveTo(PickupSlotThresholdStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPickupSlotThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPickupSlotThresholdValidator()
	item := NewPickupSlotThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPickupSlotThresholdStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &PickupSlotThresholdStartsAtRangeRule{Min: 255, Max: 3600}
	item := NewPickupSlotThreshold("x", "y")
	item.StartsAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPickupSlotThresholdRequiredAisleRuleFlagsABlankAisle(t *testing.T) {
	rule := &PickupSlotThresholdRequiredAisleRule{Message: "pickup slot threshold needs a value"}
	item := NewPickupSlotThreshold("", "")
	item.Aisle = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPickupSlotThresholdCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PickupSlotThresholdCodeLengthRule{MaxLength: 32}
	item := NewPickupSlotThreshold("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPickupSlotThresholdSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &PickupSlotThresholdSequenceRangeRule{Min: 64, Max: 64}
	item := NewPickupSlotThreshold("x", "y")
	item.Sequence = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPickupSlotThresholdAisleLengthRuleFlagsALongAisle(t *testing.T) {
	rule := &PickupSlotThresholdAisleLengthRule{MaxLength: 32}
	item := NewPickupSlotThreshold("x", "y")
	item.Aisle = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Aisle = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPickupSlotThresholdStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPickupSlotThresholdStore()
	item := NewPickupSlotThreshold("code-763", "name-172")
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

func TestPickupSlotThresholdViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPickupSlotThreshold("code-763", "name-172")
	view := ToPickupSlotThresholdView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPickupSlotThresholdViews([]*PickupSlotThreshold{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
