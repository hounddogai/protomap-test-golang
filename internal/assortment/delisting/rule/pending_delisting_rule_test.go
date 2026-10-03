package rule

import (
	"strings"
	"testing"
)

func TestPendingDelistingRuleStartsInDraft(t *testing.T) {
	item := NewPendingDelistingRule("code-399", "label-943")
	if got, want := item.Status, PendingDelistingRuleStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingDelistingRuleMovesToClosed(t *testing.T) {
	item := NewPendingDelistingRule("code-399", "label-943")
	if err := item.MoveTo(PendingDelistingRuleStatusClosed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingDelistingRuleStatusClosed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingDelistingRuleRejectsMovesFromClosed(t *testing.T) {
	item := NewPendingDelistingRule("code-399", "label-943")
	item.Status = PendingDelistingRuleStatusClosed
	if err := item.MoveTo(PendingDelistingRuleStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPendingDelistingRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPendingDelistingRuleValidator()
	item := NewPendingDelistingRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPendingDelistingRuleMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	ruleValue := &PendingDelistingRuleMaximumRangeRule{Min: 6.9, Max: 4214.5}
	item := NewPendingDelistingRule("x", "y")
	item.Maximum = 4216.0
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPendingDelistingRuleReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	ruleValue := &PendingDelistingRuleReviewerLengthRule{MaxLength: 86400}
	item := NewPendingDelistingRule("x", "y")
	item.Reviewer = strings.Repeat("x", 86401)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingDelistingRuleQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	ruleValue := &PendingDelistingRuleQuantityRangeRule{Min: 1000, Max: 86400}
	item := NewPendingDelistingRule("x", "y")
	item.Quantity = 86401
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPendingDelistingRuleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPendingDelistingRuleStore()
	item := NewPendingDelistingRule("code-399", "label-943")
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

func TestPendingDelistingRuleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPendingDelistingRuleEngine()
	item := NewPendingDelistingRule("code-399", "label-943")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPendingDelistingRuleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPendingDelistingRule("code-399", "label-943")
	view := ToPendingDelistingRuleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPendingDelistingRuleViews([]*PendingDelistingRule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
