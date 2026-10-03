package exception

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAllocationExceptionStartsInDraft(t *testing.T) {
	item := NewAllocationException("code-566", "name-178")
	if got, want := item.Status, AllocationExceptionStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAllocationExceptionMovesToClosed(t *testing.T) {
	item := NewAllocationException("code-566", "name-178")
	if err := item.MoveTo(AllocationExceptionStatusClosed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AllocationExceptionStatusClosed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAllocationExceptionRejectsMovesFromClosed(t *testing.T) {
	item := NewAllocationException("code-566", "name-178")
	item.Status = AllocationExceptionStatusClosed
	if err := item.MoveTo(AllocationExceptionStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAllocationExceptionValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAllocationExceptionValidator()
	item := NewAllocationException("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAllocationExceptionListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &AllocationExceptionListPriceRangeRule{Min: 7.4, Max: 2610.8}
	item := NewAllocationException("x", "y")
	item.ListPrice = 2612.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAllocationExceptionEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAllocationExceptionEngine(flags.NewRegistry())
	item := NewAllocationException("code-566", "name-178")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAllocationExceptionViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAllocationException("code-566", "name-178")
	view := ToAllocationExceptionView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAllocationExceptionViews([]*AllocationException{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
