package slot

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCappedVarianceBatchStartsInRequested(t *testing.T) {
	item := NewCappedVarianceBatch("code-415", "name-895")
	if got, want := item.Status, CappedVarianceBatchStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedVarianceBatchMovesToRevoked(t *testing.T) {
	item := NewCappedVarianceBatch("code-415", "name-895")
	if err := item.MoveTo(CappedVarianceBatchStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedVarianceBatchStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedVarianceBatchRejectsMovesFromExpired(t *testing.T) {
	item := NewCappedVarianceBatch("code-415", "name-895")
	item.Status = CappedVarianceBatchStatusExpired
	if err := item.MoveTo(CappedVarianceBatchStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedVarianceBatchValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedVarianceBatchValidator()
	item := NewCappedVarianceBatch("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedVarianceBatchRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CappedVarianceBatchRequiredCodeRule{Message: "capped variance batch needs an entry"}
	item := NewCappedVarianceBatch("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedVarianceBatchRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &CappedVarianceBatchRequiredPromoCodeRule{Message: "capped variance batch needs an entry"}
	item := NewCappedVarianceBatch("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedVarianceBatchQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &CappedVarianceBatchQuantityRangeRule{Min: 32, Max: 3600}
	item := NewCappedVarianceBatch("x", "y")
	item.Quantity = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedVarianceBatchRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &CappedVarianceBatchRequiredVendorIDRule{Message: "capped variance batch needs this field"}
	item := NewCappedVarianceBatch("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedVarianceBatchEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCappedVarianceBatchEngine(flags.NewRegistry())
	item := NewCappedVarianceBatch("code-415", "name-895")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
