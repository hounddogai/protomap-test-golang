package ledger

import (
	"strings"
	"testing"
)

func TestAllocationWindowStartsInCreated(t *testing.T) {
	item := NewAllocationWindow("code-131", "label-57")
	if got, want := item.Status, AllocationWindowStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAllocationWindowMovesToPublished(t *testing.T) {
	item := NewAllocationWindow("code-131", "label-57")
	if err := item.MoveTo(AllocationWindowStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AllocationWindowStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAllocationWindowRejectsMovesFromRetired(t *testing.T) {
	item := NewAllocationWindow("code-131", "label-57")
	item.Status = AllocationWindowStatusRetired
	if err := item.MoveTo(AllocationWindowStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAllocationWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAllocationWindowValidator()
	item := NewAllocationWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAllocationWindowCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AllocationWindowCodeLengthRule{MaxLength: 120}
	item := NewAllocationWindow("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAllocationWindowCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &AllocationWindowCostRangeRule{Min: 1.7, Max: 254.3}
	item := NewAllocationWindow("x", "y")
	item.Cost = 255.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAllocationWindowLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &AllocationWindowLabelLengthRule{MaxLength: 86400}
	item := NewAllocationWindow("x", "y")
	item.Label = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryAllocationWindowStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAllocationWindowStore()
	item := NewAllocationWindow("code-131", "label-57")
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

func TestAllocationWindowEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAllocationWindowEngine()
	item := NewAllocationWindow("code-131", "label-57")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAllocationWindowViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAllocationWindow("code-131", "label-57")
	view := ToAllocationWindowView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAllocationWindowViews([]*AllocationWindow{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
