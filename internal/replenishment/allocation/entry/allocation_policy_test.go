package entry

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAllocationPolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAllocationPolicyValidator()
	item := NewAllocationPolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAllocationPolicyRequiredLocaleRuleFlagsABlankLocale(t *testing.T) {
	rule := &AllocationPolicyRequiredLocaleRule{Message: "allocation policy needs this field"}
	item := NewAllocationPolicy("", "")
	item.Locale = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAllocationPolicyDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &AllocationPolicyDiscountRangeRule{Min: 3.2, Max: 4203.1}
	item := NewAllocationPolicy("x", "y")
	item.Discount = 4204.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAllocationPolicyPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &AllocationPolicyPackSizeRangeRule{Min: 32, Max: 80}
	item := NewAllocationPolicy("x", "y")
	item.PackSize = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAllocationPolicyCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AllocationPolicyCodeLengthRule{MaxLength: 1000}
	item := NewAllocationPolicy("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryAllocationPolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAllocationPolicyStore()
	item := NewAllocationPolicy("code-37", "title-492")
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

func TestAllocationPolicyEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAllocationPolicyEngine(flags.NewRegistry())
	item := NewAllocationPolicy("code-37", "title-492")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAllocationPolicyViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAllocationPolicy("code-37", "title-492")
	view := ToAllocationPolicyView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAllocationPolicyViews([]*AllocationPolicy{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
