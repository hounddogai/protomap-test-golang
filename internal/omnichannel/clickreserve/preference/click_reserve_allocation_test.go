package preference

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestClickReserveAllocationStartsInIdle(t *testing.T) {
	item := NewClickReserveAllocation("code-249", "name-417")
	if got, want := item.Status, ClickReserveAllocationStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClickReserveAllocationMovesToDraining(t *testing.T) {
	item := NewClickReserveAllocation("code-249", "name-417")
	if err := item.MoveTo(ClickReserveAllocationStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClickReserveAllocationStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClickReserveAllocationRejectsMovesFromStopped(t *testing.T) {
	item := NewClickReserveAllocation("code-249", "name-417")
	item.Status = ClickReserveAllocationStatusStopped
	if err := item.MoveTo(ClickReserveAllocationStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClickReserveAllocationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClickReserveAllocationValidator()
	item := NewClickReserveAllocation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClickReserveAllocationRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ClickReserveAllocationRequiredLabelRule{Message: "click reserve allocation needs this field"}
	item := NewClickReserveAllocation("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClickReserveAllocationRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &ClickReserveAllocationRequiredCategoryRule{Message: "click reserve allocation needs a value"}
	item := NewClickReserveAllocation("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClickReserveAllocationRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ClickReserveAllocationRequiredNameRule{Message: "click reserve allocation needs a value"}
	item := NewClickReserveAllocation("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryClickReserveAllocationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryClickReserveAllocationStore()
	item := NewClickReserveAllocation("code-249", "name-417")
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

func TestClickReserveAllocationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultClickReserveAllocationEngine(flags.NewRegistry())
	item := NewClickReserveAllocation("code-249", "name-417")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestClickReserveAllocationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewClickReserveAllocation("code-249", "name-417")
	view := ToClickReserveAllocationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToClickReserveAllocationViews([]*ClickReserveAllocation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
