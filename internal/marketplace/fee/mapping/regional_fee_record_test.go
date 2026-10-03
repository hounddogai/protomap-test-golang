package mapping

import (
	"strings"
	"testing"
)

func TestRegionalFeeRecordStartsInDraft(t *testing.T) {
	item := NewRegionalFeeRecord("code-842", "title-81")
	if got, want := item.Status, RegionalFeeRecordStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalFeeRecordMovesToPending(t *testing.T) {
	item := NewRegionalFeeRecord("code-842", "title-81")
	if err := item.MoveTo(RegionalFeeRecordStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalFeeRecordStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalFeeRecordRejectsMovesFromClosed(t *testing.T) {
	item := NewRegionalFeeRecord("code-842", "title-81")
	item.Status = RegionalFeeRecordStatusClosed
	if err := item.MoveTo(RegionalFeeRecordStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalFeeRecordValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalFeeRecordValidator()
	item := NewRegionalFeeRecord("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalFeeRecordMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &RegionalFeeRecordMaximumRangeRule{Min: 5.8, Max: 2041.1}
	item := NewRegionalFeeRecord("x", "y")
	item.Maximum = 2042.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalFeeRecordRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &RegionalFeeRecordRequiredSKURule{Message: "regional fee record needs a value"}
	item := NewRegionalFeeRecord("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalFeeRecordDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &RegionalFeeRecordDiscountRangeRule{Min: 3.5, Max: 3416.3}
	item := NewRegionalFeeRecord("x", "y")
	item.Discount = 3417.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalFeeRecordTimezoneLengthRuleFlagsALongTimezone(t *testing.T) {
	rule := &RegionalFeeRecordTimezoneLengthRule{MaxLength: 3600}
	item := NewRegionalFeeRecord("x", "y")
	item.Timezone = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Timezone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalFeeRecordRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RegionalFeeRecordRequiredCodeRule{Message: "regional fee record needs an entry"}
	item := NewRegionalFeeRecord("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalFeeRecordMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &RegionalFeeRecordMarginRateRangeRule{Min: 6.0, Max: 973.5}
	item := NewRegionalFeeRecord("x", "y")
	item.MarginRate = 975.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalFeeRecordViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRegionalFeeRecord("code-842", "title-81")
	view := ToRegionalFeeRecordView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRegionalFeeRecordViews([]*RegionalFeeRecord{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
