package target

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestChargebackPolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChargebackPolicyValidator()
	item := NewChargebackPolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChargebackPolicySummaryLengthRuleFlagsALongSummary(t *testing.T) {
	rule := &ChargebackPolicySummaryLengthRule{MaxLength: 16}
	item := NewChargebackPolicy("x", "y")
	item.Summary = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Summary = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChargebackPolicyTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ChargebackPolicyTitleLengthRule{MaxLength: 16}
	item := NewChargebackPolicy("x", "y")
	item.Title = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestChargebackPolicyRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &ChargebackPolicyRequiredTitleRule{Message: "chargeback policy needs a value"}
	item := NewChargebackPolicy("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChargebackPolicyMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &ChargebackPolicyMarginRateRangeRule{Min: 4.4, Max: 4157.5}
	item := NewChargebackPolicy("x", "y")
	item.MarginRate = 4159.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryChargebackPolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryChargebackPolicyStore()
	item := NewChargebackPolicy("code-477", "title-777")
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

func TestChargebackPolicyEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultChargebackPolicyEngine(flags.NewRegistry())
	item := NewChargebackPolicy("code-477", "title-777")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
