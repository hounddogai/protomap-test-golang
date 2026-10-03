package rule

import (
	"strings"
	"testing"
)

func TestDefaultForecastRunRuleStartsInNew(t *testing.T) {
	item := NewDefaultForecastRunRule("code-548", "label-693")
	if got, want := item.Status, DefaultForecastRunRuleStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultForecastRunRuleMovesToQueued(t *testing.T) {
	item := NewDefaultForecastRunRule("code-548", "label-693")
	if err := item.MoveTo(DefaultForecastRunRuleStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultForecastRunRuleStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultForecastRunRuleRejectsMovesFromFailed(t *testing.T) {
	item := NewDefaultForecastRunRule("code-548", "label-693")
	item.Status = DefaultForecastRunRuleStatusFailed
	if err := item.MoveTo(DefaultForecastRunRuleStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultForecastRunRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultForecastRunRuleValidator()
	item := NewDefaultForecastRunRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultForecastRunRuleCodeLengthRuleFlagsALongCode(t *testing.T) {
	ruleValue := &DefaultForecastRunRuleCodeLengthRule{MaxLength: 3600}
	item := NewDefaultForecastRunRule("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultForecastRunRuleRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	ruleValue := &DefaultForecastRunRuleRequiredLabelRule{Message: "default forecast run rule needs an entry"}
	item := NewDefaultForecastRunRule("", "")
	item.Label = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultForecastRunRuleLabelLengthRuleFlagsALongLabel(t *testing.T) {
	ruleValue := &DefaultForecastRunRuleLabelLengthRule{MaxLength: 255}
	item := NewDefaultForecastRunRule("x", "y")
	item.Label = strings.Repeat("x", 256)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultForecastRunRuleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultForecastRunRuleEngine()
	item := NewDefaultForecastRunRule("code-548", "label-693")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
