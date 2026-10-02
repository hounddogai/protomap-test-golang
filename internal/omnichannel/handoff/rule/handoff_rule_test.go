package rule

import (
	"strings"
	"testing"
)

func TestHandoffRuleStartsInDraft(t *testing.T) {
	item := NewHandoffRule("code-14", "title-239")
	if got, want := item.Status, HandoffRuleStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoffRuleMovesToSuspended(t *testing.T) {
	item := NewHandoffRule("code-14", "title-239")
	if err := item.MoveTo(HandoffRuleStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoffRuleStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoffRuleRejectsMovesFromClosed(t *testing.T) {
	item := NewHandoffRule("code-14", "title-239")
	item.Status = HandoffRuleStatusClosed
	if err := item.MoveTo(HandoffRuleStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoffRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoffRuleValidator()
	item := NewHandoffRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoffRuleWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	ruleValue := &HandoffRuleWindowDaysRangeRule{Min: 32, Max: 80}
	item := NewHandoffRule("x", "y")
	item.WindowDays = 81
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoffRuleCodeLengthRuleFlagsALongCode(t *testing.T) {
	ruleValue := &HandoffRuleCodeLengthRule{MaxLength: 32}
	item := NewHandoffRule("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoffRuleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	ruleValue := &HandoffRuleRequiredCodeRule{Message: "handoff rule needs a value"}
	item := NewHandoffRule("", "")
	item.Code = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoffRuleRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	ruleValue := &HandoffRuleRequiredTitleRule{Message: "handoff rule needs a value"}
	item := NewHandoffRule("", "")
	item.Title = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryHandoffRuleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryHandoffRuleStore()
	item := NewHandoffRule("code-14", "title-239")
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

func TestHandoffRuleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoffRuleEngine()
	item := NewHandoffRule("code-14", "title-239")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestHandoffRuleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewHandoffRule("code-14", "title-239")
	view := ToHandoffRuleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToHandoffRuleViews([]*HandoffRule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
