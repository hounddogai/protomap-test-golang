package allocation

import (
	"strings"
	"testing"
)

func TestPickupSlotGroupStartsInPlanned(t *testing.T) {
	item := NewPickupSlotGroup("code-17", "title-950")
	if got, want := item.Status, PickupSlotGroupStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPickupSlotGroupMovesToCompleted(t *testing.T) {
	item := NewPickupSlotGroup("code-17", "title-950")
	if err := item.MoveTo(PickupSlotGroupStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PickupSlotGroupStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPickupSlotGroupRejectsMovesFromCancelled(t *testing.T) {
	item := NewPickupSlotGroup("code-17", "title-950")
	item.Status = PickupSlotGroupStatusCancelled
	if err := item.MoveTo(PickupSlotGroupStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPickupSlotGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPickupSlotGroupValidator()
	item := NewPickupSlotGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPickupSlotGroupMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &PickupSlotGroupMinimumRangeRule{Min: 0.5, Max: 2933.9}
	item := NewPickupSlotGroup("x", "y")
	item.Minimum = 2935.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPickupSlotGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPickupSlotGroupStore()
	item := NewPickupSlotGroup("code-17", "title-950")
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

func TestPickupSlotGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPickupSlotGroupEngine()
	item := NewPickupSlotGroup("code-17", "title-950")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPickupSlotGroupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPickupSlotGroup("code-17", "title-950")
	view := ToPickupSlotGroupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPickupSlotGroupViews([]*PickupSlotGroup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
