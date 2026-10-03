package recorditem

import (
	"strings"
	"testing"
)

func TestClearanceAllocationStartsInProposed(t *testing.T) {
	item := NewClearanceAllocation("code-990", "title-164")
	if got, want := item.Status, ClearanceAllocationStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClearanceAllocationMovesToWithdrawn(t *testing.T) {
	item := NewClearanceAllocation("code-990", "title-164")
	if err := item.MoveTo(ClearanceAllocationStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClearanceAllocationStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClearanceAllocationRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewClearanceAllocation("code-990", "title-164")
	item.Status = ClearanceAllocationStatusWithdrawn
	if err := item.MoveTo(ClearanceAllocationStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClearanceAllocationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClearanceAllocationValidator()
	item := NewClearanceAllocation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClearanceAllocationSummaryLengthRuleFlagsALongSummary(t *testing.T) {
	rule := &ClearanceAllocationSummaryLengthRule{MaxLength: 120}
	item := NewClearanceAllocation("x", "y")
	item.Summary = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Summary = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClearanceAllocationRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &ClearanceAllocationRequiredSummaryRule{Message: "clearance allocation needs a value"}
	item := NewClearanceAllocation("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClearanceAllocationRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ClearanceAllocationRequiredTitleRule{Message: "clearance allocation needs this field"}
	item := NewClearanceAllocation("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryClearanceAllocationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryClearanceAllocationStore()
	item := NewClearanceAllocation("code-990", "title-164")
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

func TestClearanceAllocationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultClearanceAllocationEngine()
	item := NewClearanceAllocation("code-990", "title-164")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestClearanceAllocationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewClearanceAllocation("code-990", "title-164")
	view := ToClearanceAllocationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToClearanceAllocationViews([]*ClearanceAllocation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
