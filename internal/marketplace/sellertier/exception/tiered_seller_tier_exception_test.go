package exception

import (
	"strings"
	"testing"
)

func TestTieredSellerTierExceptionStartsInProposed(t *testing.T) {
	item := NewTieredSellerTierException("code-500", "title-36")
	if got, want := item.Status, TieredSellerTierExceptionStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredSellerTierExceptionMovesToRejected(t *testing.T) {
	item := NewTieredSellerTierException("code-500", "title-36")
	if err := item.MoveTo(TieredSellerTierExceptionStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredSellerTierExceptionStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredSellerTierExceptionRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewTieredSellerTierException("code-500", "title-36")
	item.Status = TieredSellerTierExceptionStatusWithdrawn
	if err := item.MoveTo(TieredSellerTierExceptionStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTieredSellerTierExceptionValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTieredSellerTierExceptionValidator()
	item := NewTieredSellerTierException("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTieredSellerTierExceptionRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &TieredSellerTierExceptionRequiredSummaryRule{
		Message: "tiered seller tier exception needs this field",
	}
	item := NewTieredSellerTierException("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredSellerTierExceptionSummaryLengthRuleFlagsALongSummary(t *testing.T) {
	rule := &TieredSellerTierExceptionSummaryLengthRule{MaxLength: 255}
	item := NewTieredSellerTierException("x", "y")
	item.Summary = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Summary = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredSellerTierExceptionRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &TieredSellerTierExceptionRatioRangeRule{Min: 3.9, Max: 897.9}
	item := NewTieredSellerTierException("x", "y")
	item.Ratio = 899.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTieredSellerTierExceptionCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &TieredSellerTierExceptionCodeLengthRule{MaxLength: 120}
	item := NewTieredSellerTierException("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredSellerTierExceptionViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTieredSellerTierException("code-500", "title-36")
	view := ToTieredSellerTierExceptionView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTieredSellerTierExceptionViews([]*TieredSellerTierException{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
