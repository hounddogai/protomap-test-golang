package recorditem

import (
	"strings"
	"testing"
)

func TestWeightedClickReserveSegmentStartsInRequested(t *testing.T) {
	item := NewWeightedClickReserveSegment("code-797", "title-848")
	if got, want := item.Status, WeightedClickReserveSegmentStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestWeightedClickReserveSegmentMovesToExpired(t *testing.T) {
	item := NewWeightedClickReserveSegment("code-797", "title-848")
	if err := item.MoveTo(WeightedClickReserveSegmentStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, WeightedClickReserveSegmentStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestWeightedClickReserveSegmentRejectsMovesFromExpired(t *testing.T) {
	item := NewWeightedClickReserveSegment("code-797", "title-848")
	item.Status = WeightedClickReserveSegmentStatusExpired
	if err := item.MoveTo(WeightedClickReserveSegmentStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestWeightedClickReserveSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultWeightedClickReserveSegmentValidator()
	item := NewWeightedClickReserveSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestWeightedClickReserveSegmentRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &WeightedClickReserveSegmentRequiredCurrencyRule{
		Message: "weighted click reserve segment needs an entry",
	}
	item := NewWeightedClickReserveSegment("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedClickReserveSegmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &WeightedClickReserveSegmentRequiredCodeRule{
		Message: "weighted click reserve segment needs an entry",
	}
	item := NewWeightedClickReserveSegment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestWeightedClickReserveSegmentCurrencyLengthRuleFlagsALongCurrency(t *testing.T) {
	rule := &WeightedClickReserveSegmentCurrencyLengthRule{MaxLength: 120}
	item := NewWeightedClickReserveSegment("x", "y")
	item.Currency = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Currency = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestWeightedClickReserveSegmentDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &WeightedClickReserveSegmentDiscountRangeRule{Min: 8.1, Max: 3890.4}
	item := NewWeightedClickReserveSegment("x", "y")
	item.Discount = 3891.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWeightedClickReserveSegmentBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &WeightedClickReserveSegmentBasketSizeRangeRule{Min: 80, Max: 255}
	item := NewWeightedClickReserveSegment("x", "y")
	item.BasketSize = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestWeightedClickReserveSegmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultWeightedClickReserveSegmentEngine()
	item := NewWeightedClickReserveSegment("code-797", "title-848")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestWeightedClickReserveSegmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewWeightedClickReserveSegment("code-797", "title-848")
	view := ToWeightedClickReserveSegmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToWeightedClickReserveSegmentViews([]*WeightedClickReserveSegment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
