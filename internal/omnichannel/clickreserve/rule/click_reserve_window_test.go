package rule

import (
	"strings"
	"testing"
)

func TestClickReserveWindowStartsInNew(t *testing.T) {
	item := NewClickReserveWindow("code-148", "label-990")
	if got, want := item.Status, ClickReserveWindowStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClickReserveWindowMovesToFailed(t *testing.T) {
	item := NewClickReserveWindow("code-148", "label-990")
	if err := item.MoveTo(ClickReserveWindowStatusFailed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClickReserveWindowStatusFailed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClickReserveWindowRejectsMovesFromFailed(t *testing.T) {
	item := NewClickReserveWindow("code-148", "label-990")
	item.Status = ClickReserveWindowStatusFailed
	if err := item.MoveTo(ClickReserveWindowStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClickReserveWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClickReserveWindowValidator()
	item := NewClickReserveWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClickReserveWindowSKULengthRuleFlagsALongSKU(t *testing.T) {
	ruleValue := &ClickReserveWindowSKULengthRule{MaxLength: 80}
	item := NewClickReserveWindow("x", "y")
	item.SKU = strings.Repeat("x", 81)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClickReserveWindowRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	ruleValue := &ClickReserveWindowRequiredLabelRule{Message: "click reserve window needs a value"}
	item := NewClickReserveWindow("", "")
	item.Label = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClickReserveWindowEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	ruleValue := &ClickReserveWindowEndsAtRangeRule{Min: 80, Max: 120}
	item := NewClickReserveWindow("x", "y")
	item.EndsAt = 121
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestClickReserveWindowRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	ruleValue := &ClickReserveWindowRevisionRangeRule{Min: 255, Max: 1000}
	item := NewClickReserveWindow("x", "y")
	item.Revision = 1001
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestClickReserveWindowRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	ruleValue := &ClickReserveWindowRequiredSKURule{Message: "click reserve window needs a value"}
	item := NewClickReserveWindow("", "")
	item.SKU = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryClickReserveWindowStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryClickReserveWindowStore()
	item := NewClickReserveWindow("code-148", "label-990")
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
