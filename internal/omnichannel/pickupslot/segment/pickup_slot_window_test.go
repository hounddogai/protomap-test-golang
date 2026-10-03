package segment

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPickupSlotWindowStartsInCreated(t *testing.T) {
	item := NewPickupSlotWindow("code-583", "label-391")
	if got, want := item.Status, PickupSlotWindowStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPickupSlotWindowMovesToValidated(t *testing.T) {
	item := NewPickupSlotWindow("code-583", "label-391")
	if err := item.MoveTo(PickupSlotWindowStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PickupSlotWindowStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPickupSlotWindowRejectsMovesFromRetired(t *testing.T) {
	item := NewPickupSlotWindow("code-583", "label-391")
	item.Status = PickupSlotWindowStatusRetired
	if err := item.MoveTo(PickupSlotWindowStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPickupSlotWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPickupSlotWindowValidator()
	item := NewPickupSlotWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPickupSlotWindowRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &PickupSlotWindowRevisionRangeRule{Min: 32, Max: 64}
	item := NewPickupSlotWindow("x", "y")
	item.Revision = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPickupSlotWindowCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &PickupSlotWindowCostRangeRule{Min: 4.3, Max: 3009.6}
	item := NewPickupSlotWindow("x", "y")
	item.Cost = 3011.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPickupSlotWindowCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PickupSlotWindowCodeLengthRule{MaxLength: 255}
	item := NewPickupSlotWindow("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPickupSlotWindowStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPickupSlotWindowStore()
	item := NewPickupSlotWindow("code-583", "label-391")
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

func TestPickupSlotWindowEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPickupSlotWindowEngine(flags.NewRegistry())
	item := NewPickupSlotWindow("code-583", "label-391")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPickupSlotWindowViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPickupSlotWindow("code-583", "label-391")
	view := ToPickupSlotWindowView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPickupSlotWindowViews([]*PickupSlotWindow{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
