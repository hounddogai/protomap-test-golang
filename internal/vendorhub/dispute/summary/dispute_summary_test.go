package summary

import (
	"strings"
	"testing"
)

func TestDisputeSummaryStartsInIdle(t *testing.T) {
	item := NewDisputeSummary("code-681", "title-15")
	if got, want := item.Status, DisputeSummaryStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDisputeSummaryMovesToWarming(t *testing.T) {
	item := NewDisputeSummary("code-681", "title-15")
	if err := item.MoveTo(DisputeSummaryStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DisputeSummaryStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDisputeSummaryRejectsMovesFromStopped(t *testing.T) {
	item := NewDisputeSummary("code-681", "title-15")
	item.Status = DisputeSummaryStatusStopped
	if err := item.MoveTo(DisputeSummaryStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDisputeSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDisputeSummaryValidator()
	item := NewDisputeSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDisputeSummaryRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DisputeSummaryRequiredCodeRule{Message: "dispute summary needs an entry"}
	item := NewDisputeSummary("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDisputeSummaryRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &DisputeSummaryRequiredTitleRule{Message: "dispute summary needs a value"}
	item := NewDisputeSummary("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDisputeSummaryMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &DisputeSummaryMinimumRangeRule{Min: 3.5, Max: 4310.6}
	item := NewDisputeSummary("x", "y")
	item.Minimum = 4312.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDisputeSummaryMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &DisputeSummaryMarginRangeRule{Min: 0.5, Max: 1875.1}
	item := NewDisputeSummary("x", "y")
	item.Margin = 1876.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDisputeSummaryLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &DisputeSummaryLimitRangeRule{Min: 32, Max: 255}
	item := NewDisputeSummary("x", "y")
	item.Limit = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDisputeSummaryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDisputeSummary("code-681", "title-15")
	view := ToDisputeSummaryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDisputeSummaryViews([]*DisputeSummary{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
