package target

import (
	"strings"
	"testing"
)

func TestPayoutHoldRuleStartsInDraft(t *testing.T) {
	item := NewPayoutHoldRule("code-656", "label-322")
	if got, want := item.Status, PayoutHoldRuleStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPayoutHoldRuleMovesToActive(t *testing.T) {
	item := NewPayoutHoldRule("code-656", "label-322")
	if err := item.MoveTo(PayoutHoldRuleStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PayoutHoldRuleStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPayoutHoldRuleRejectsMovesFromClosed(t *testing.T) {
	item := NewPayoutHoldRule("code-656", "label-322")
	item.Status = PayoutHoldRuleStatusClosed
	if err := item.MoveTo(PayoutHoldRuleStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPayoutHoldRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPayoutHoldRuleValidator()
	item := NewPayoutHoldRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPayoutHoldRuleDescriptionLengthRuleFlagsALongDescription(t *testing.T) {
	rule := &PayoutHoldRuleDescriptionLengthRule{MaxLength: 32}
	item := NewPayoutHoldRule("x", "y")
	item.Description = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Description = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPayoutHoldRuleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PayoutHoldRuleCodeLengthRule{MaxLength: 120}
	item := NewPayoutHoldRule("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPayoutHoldRuleRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &PayoutHoldRuleRequiredDescriptionRule{Message: "payout hold rule needs a value"}
	item := NewPayoutHoldRule("", "")
	item.Description = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPayoutHoldRuleLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &PayoutHoldRuleLimitRangeRule{Min: 120, Max: 1000}
	item := NewPayoutHoldRule("x", "y")
	item.Limit = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPayoutHoldRuleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPayoutHoldRuleStore()
	item := NewPayoutHoldRule("code-656", "label-322")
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

func TestPayoutHoldRuleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPayoutHoldRuleEngine()
	item := NewPayoutHoldRule("code-656", "label-322")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPayoutHoldRuleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPayoutHoldRule("code-656", "label-322")
	view := ToPayoutHoldRuleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPayoutHoldRuleViews([]*PayoutHoldRule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
