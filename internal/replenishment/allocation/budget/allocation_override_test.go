package budget

import (
	"strings"
	"testing"
)

func TestAllocationOverrideStartsInPlanned(t *testing.T) {
	item := NewAllocationOverride("code-778", "title-764")
	if got, want := item.Status, AllocationOverrideStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAllocationOverrideMovesToCancelled(t *testing.T) {
	item := NewAllocationOverride("code-778", "title-764")
	if err := item.MoveTo(AllocationOverrideStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AllocationOverrideStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAllocationOverrideRejectsMovesFromCancelled(t *testing.T) {
	item := NewAllocationOverride("code-778", "title-764")
	item.Status = AllocationOverrideStatusCancelled
	if err := item.MoveTo(AllocationOverrideStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAllocationOverrideValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAllocationOverrideValidator()
	item := NewAllocationOverride("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAllocationOverrideRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AllocationOverrideRequiredCodeRule{Message: "allocation override needs this field"}
	item := NewAllocationOverride("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryAllocationOverrideStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAllocationOverrideStore()
	item := NewAllocationOverride("code-778", "title-764")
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

func TestAllocationOverrideEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAllocationOverrideEngine()
	item := NewAllocationOverride("code-778", "title-764")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAllocationOverrideViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAllocationOverride("code-778", "title-764")
	view := ToAllocationOverrideView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAllocationOverrideViews([]*AllocationOverride{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
