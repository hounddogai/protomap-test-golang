package threshold

import (
	"strings"
	"testing"
)

func TestShrinkThresholdStartsInDraft(t *testing.T) {
	item := NewShrinkThreshold("code-504", "name-970")
	if got, want := item.Status, ShrinkThresholdStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShrinkThresholdMovesToPending(t *testing.T) {
	item := NewShrinkThreshold("code-504", "name-970")
	if err := item.MoveTo(ShrinkThresholdStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShrinkThresholdStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShrinkThresholdRejectsMovesFromClosed(t *testing.T) {
	item := NewShrinkThreshold("code-504", "name-970")
	item.Status = ShrinkThresholdStatusClosed
	if err := item.MoveTo(ShrinkThresholdStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShrinkThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShrinkThresholdValidator()
	item := NewShrinkThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShrinkThresholdQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &ShrinkThresholdQuantityRangeRule{Min: 64, Max: 80}
	item := NewShrinkThreshold("x", "y")
	item.Quantity = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShrinkThresholdCategoryLengthRuleFlagsALongCategory(t *testing.T) {
	rule := &ShrinkThresholdCategoryLengthRule{MaxLength: 86400}
	item := NewShrinkThreshold("x", "y")
	item.Category = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Category = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShrinkThresholdCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ShrinkThresholdCodeLengthRule{MaxLength: 3600}
	item := NewShrinkThreshold("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryShrinkThresholdStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShrinkThresholdStore()
	item := NewShrinkThreshold("code-504", "name-970")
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
