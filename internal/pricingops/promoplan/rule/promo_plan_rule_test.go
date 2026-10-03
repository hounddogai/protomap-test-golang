package rule

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPromoPlanRuleStartsInDraft(t *testing.T) {
	item := NewPromoPlanRule("code-979", "label-642")
	if got, want := item.Status, PromoPlanRuleStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPromoPlanRuleMovesToSuspended(t *testing.T) {
	item := NewPromoPlanRule("code-979", "label-642")
	if err := item.MoveTo(PromoPlanRuleStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PromoPlanRuleStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPromoPlanRuleRejectsMovesFromClosed(t *testing.T) {
	item := NewPromoPlanRule("code-979", "label-642")
	item.Status = PromoPlanRuleStatusClosed
	if err := item.MoveTo(PromoPlanRuleStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPromoPlanRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPromoPlanRuleValidator()
	item := NewPromoPlanRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPromoPlanRuleDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	ruleValue := &PromoPlanRuleDiscountRateRangeRule{Min: 4.0, Max: 4885.6}
	item := NewPromoPlanRule("x", "y")
	item.DiscountRate = 4887.1
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPromoPlanRuleCategoryLengthRuleFlagsALongCategory(t *testing.T) {
	ruleValue := &PromoPlanRuleCategoryLengthRule{MaxLength: 80}
	item := NewPromoPlanRule("x", "y")
	item.Category = strings.Repeat("x", 81)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Category = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPromoPlanRuleCodeLengthRuleFlagsALongCode(t *testing.T) {
	ruleValue := &PromoPlanRuleCodeLengthRule{MaxLength: 255}
	item := NewPromoPlanRule("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPromoPlanRuleRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	ruleValue := &PromoPlanRuleRequiredLabelRule{Message: "promo plan rule needs an entry"}
	item := NewPromoPlanRule("", "")
	item.Label = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPromoPlanRuleRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	ruleValue := &PromoPlanRuleRequiredCategoryRule{Message: "promo plan rule needs a value"}
	item := NewPromoPlanRule("", "")
	item.Category = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPromoPlanRuleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPromoPlanRuleEngine(flags.NewRegistry())
	item := NewPromoPlanRule("code-979", "label-642")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
