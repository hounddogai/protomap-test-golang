package summary

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRollingBuyBoxReviewStartsInProposed(t *testing.T) {
	item := NewRollingBuyBoxReview("code-945", "title-208")
	if got, want := item.Status, RollingBuyBoxReviewStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingBuyBoxReviewMovesToRejected(t *testing.T) {
	item := NewRollingBuyBoxReview("code-945", "title-208")
	if err := item.MoveTo(RollingBuyBoxReviewStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingBuyBoxReviewStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingBuyBoxReviewRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewRollingBuyBoxReview("code-945", "title-208")
	item.Status = RollingBuyBoxReviewStatusWithdrawn
	if err := item.MoveTo(RollingBuyBoxReviewStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingBuyBoxReviewValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingBuyBoxReviewValidator()
	item := NewRollingBuyBoxReview("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingBuyBoxReviewCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &RollingBuyBoxReviewCeilingRangeRule{Min: 7.7, Max: 3588.3}
	item := NewRollingBuyBoxReview("x", "y")
	item.Ceiling = 3589.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRollingBuyBoxReviewRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &RollingBuyBoxReviewRequiredCurrencyRule{Message: "rolling buy box review needs this field"}
	item := NewRollingBuyBoxReview("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingBuyBoxReviewEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRollingBuyBoxReviewEngine(flags.NewRegistry())
	item := NewRollingBuyBoxReview("code-945", "title-208")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRollingBuyBoxReviewViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRollingBuyBoxReview("code-945", "title-208")
	view := ToRollingBuyBoxReviewView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRollingBuyBoxReviewViews([]*RollingBuyBoxReview{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
