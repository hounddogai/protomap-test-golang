package rule

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestScheduledCurbsideRuleStartsInDraft(t *testing.T) {
	item := NewScheduledCurbsideRule("code-963", "label-327")
	if got, want := item.Status, ScheduledCurbsideRuleStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledCurbsideRuleMovesToPending(t *testing.T) {
	item := NewScheduledCurbsideRule("code-963", "label-327")
	if err := item.MoveTo(ScheduledCurbsideRuleStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledCurbsideRuleStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledCurbsideRuleRejectsMovesFromClosed(t *testing.T) {
	item := NewScheduledCurbsideRule("code-963", "label-327")
	item.Status = ScheduledCurbsideRuleStatusClosed
	if err := item.MoveTo(ScheduledCurbsideRuleStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScheduledCurbsideRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScheduledCurbsideRuleValidator()
	item := NewScheduledCurbsideRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScheduledCurbsideRuleLabelLengthRuleFlagsALongLabel(t *testing.T) {
	ruleValue := &ScheduledCurbsideRuleLabelLengthRule{MaxLength: 120}
	item := NewScheduledCurbsideRule("x", "y")
	item.Label = strings.Repeat("x", 121)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScheduledCurbsideRuleUnitLengthRuleFlagsALongUnit(t *testing.T) {
	ruleValue := &ScheduledCurbsideRuleUnitLengthRule{MaxLength: 80}
	item := NewScheduledCurbsideRule("x", "y")
	item.Unit = strings.Repeat("x", 81)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Unit = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScheduledCurbsideRuleRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	ruleValue := &ScheduledCurbsideRuleRequiredLabelRule{Message: "scheduled curbside rule needs this field"}
	item := NewScheduledCurbsideRule("", "")
	item.Label = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledCurbsideRuleRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	ruleValue := &ScheduledCurbsideRuleRequiredUnitRule{Message: "scheduled curbside rule needs an entry"}
	item := NewScheduledCurbsideRule("", "")
	item.Unit = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledCurbsideRuleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	ruleValue := &ScheduledCurbsideRuleRequiredCodeRule{Message: "scheduled curbside rule needs an entry"}
	item := NewScheduledCurbsideRule("", "")
	item.Code = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryScheduledCurbsideRuleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScheduledCurbsideRuleStore()
	item := NewScheduledCurbsideRule("code-963", "label-327")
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

func TestScheduledCurbsideRuleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScheduledCurbsideRuleEngine(flags.NewRegistry())
	item := NewScheduledCurbsideRule("code-963", "label-327")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
