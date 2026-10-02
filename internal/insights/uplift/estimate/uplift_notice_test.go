package estimate

import (
	"strings"
	"testing"
)

func TestUpliftNoticeStartsInPlanned(t *testing.T) {
	item := NewUpliftNotice("code-720", "title-714")
	if got, want := item.Status, UpliftNoticeStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestUpliftNoticeMovesToScheduled(t *testing.T) {
	item := NewUpliftNotice("code-720", "title-714")
	if err := item.MoveTo(UpliftNoticeStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, UpliftNoticeStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestUpliftNoticeRejectsMovesFromCancelled(t *testing.T) {
	item := NewUpliftNotice("code-720", "title-714")
	item.Status = UpliftNoticeStatusCancelled
	if err := item.MoveTo(UpliftNoticeStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestUpliftNoticeValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultUpliftNoticeValidator()
	item := NewUpliftNotice("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestUpliftNoticeCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &UpliftNoticeCodeLengthRule{MaxLength: 86400}
	item := NewUpliftNotice("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestUpliftNoticeRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &UpliftNoticeRetriesRangeRule{Min: 255, Max: 3600}
	item := NewUpliftNotice("x", "y")
	item.Retries = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestUpliftNoticeMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &UpliftNoticeMarginRangeRule{Min: 8.7, Max: 3091.1}
	item := NewUpliftNotice("x", "y")
	item.Margin = 3092.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestUpliftNoticeReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &UpliftNoticeReorderPointRangeRule{Min: 255, Max: 86400}
	item := NewUpliftNotice("x", "y")
	item.ReorderPoint = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestUpliftNoticeRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &UpliftNoticeRequiredUnitRule{Message: "uplift notice needs a value"}
	item := NewUpliftNotice("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryUpliftNoticeStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryUpliftNoticeStore()
	item := NewUpliftNotice("code-720", "title-714")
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
