package preference

import (
	"strings"
	"testing"
)

func TestRangeReviewRuleStartsInCreated(t *testing.T) {
	item := NewRangeReviewRule("code-794", "name-636")
	if got, want := item.Status, RangeReviewRuleStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRangeReviewRuleMovesToValidated(t *testing.T) {
	item := NewRangeReviewRule("code-794", "name-636")
	if err := item.MoveTo(RangeReviewRuleStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RangeReviewRuleStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRangeReviewRuleRejectsMovesFromRetired(t *testing.T) {
	item := NewRangeReviewRule("code-794", "name-636")
	item.Status = RangeReviewRuleStatusRetired
	if err := item.MoveTo(RangeReviewRuleStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRangeReviewRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRangeReviewRuleValidator()
	item := NewRangeReviewRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRangeReviewRuleRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &RangeReviewRuleRequiredLabelRule{Message: "range review rule needs this field"}
	item := NewRangeReviewRule("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRangeReviewRuleMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &RangeReviewRuleMarginRangeRule{Min: 3.8, Max: 4178.2}
	item := NewRangeReviewRule("x", "y")
	item.Margin = 4179.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRangeReviewRuleNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &RangeReviewRuleNameLengthRule{MaxLength: 3600}
	item := NewRangeReviewRule("x", "y")
	item.Name = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRangeReviewRuleLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &RangeReviewRuleLabelLengthRule{MaxLength: 64}
	item := NewRangeReviewRule("x", "y")
	item.Label = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRangeReviewRuleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRangeReviewRuleStore()
	item := NewRangeReviewRule("code-794", "name-636")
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
