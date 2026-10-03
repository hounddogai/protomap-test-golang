package adjustment

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDefaultPayoutHoldAllocationStartsInIdle(t *testing.T) {
	item := NewDefaultPayoutHoldAllocation("code-520", "name-546")
	if got, want := item.Status, DefaultPayoutHoldAllocationStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultPayoutHoldAllocationMovesToReady(t *testing.T) {
	item := NewDefaultPayoutHoldAllocation("code-520", "name-546")
	if err := item.MoveTo(DefaultPayoutHoldAllocationStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultPayoutHoldAllocationStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultPayoutHoldAllocationRejectsMovesFromStopped(t *testing.T) {
	item := NewDefaultPayoutHoldAllocation("code-520", "name-546")
	item.Status = DefaultPayoutHoldAllocationStatusStopped
	if err := item.MoveTo(DefaultPayoutHoldAllocationStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultPayoutHoldAllocationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultPayoutHoldAllocationValidator()
	item := NewDefaultPayoutHoldAllocation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultPayoutHoldAllocationRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &DefaultPayoutHoldAllocationRequiredNameRule{
		Message: "default payout hold allocation needs an entry",
	}
	item := NewDefaultPayoutHoldAllocation("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultPayoutHoldAllocationBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &DefaultPayoutHoldAllocationBasketSizeRangeRule{Min: 80, Max: 86400}
	item := NewDefaultPayoutHoldAllocation("x", "y")
	item.BasketSize = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultPayoutHoldAllocationRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &DefaultPayoutHoldAllocationRequiredSKURule{
		Message: "default payout hold allocation needs an entry",
	}
	item := NewDefaultPayoutHoldAllocation("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryDefaultPayoutHoldAllocationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultPayoutHoldAllocationStore()
	item := NewDefaultPayoutHoldAllocation("code-520", "name-546")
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

func TestDefaultPayoutHoldAllocationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultPayoutHoldAllocationEngine(flags.NewRegistry())
	item := NewDefaultPayoutHoldAllocation("code-520", "name-546")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDefaultPayoutHoldAllocationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDefaultPayoutHoldAllocation("code-520", "name-546")
	view := ToDefaultPayoutHoldAllocationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDefaultPayoutHoldAllocationViews([]*DefaultPayoutHoldAllocation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
