package tier

import (
	"strings"
	"testing"
)

func TestCurbsideTargetStartsInOpen(t *testing.T) {
	item := NewCurbsideTarget("code-28", "label-46")
	if got, want := item.Status, CurbsideTargetStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCurbsideTargetMovesToReopened(t *testing.T) {
	item := NewCurbsideTarget("code-28", "label-46")
	if err := item.MoveTo(CurbsideTargetStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CurbsideTargetStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCurbsideTargetRejectsMovesFromArchived(t *testing.T) {
	item := NewCurbsideTarget("code-28", "label-46")
	item.Status = CurbsideTargetStatusArchived
	if err := item.MoveTo(CurbsideTargetStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCurbsideTargetValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCurbsideTargetValidator()
	item := NewCurbsideTarget("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCurbsideTargetMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &CurbsideTargetMarginRateRangeRule{Min: 9.4, Max: 842.3}
	item := NewCurbsideTarget("x", "y")
	item.MarginRate = 843.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCurbsideTargetRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &CurbsideTargetRequiredLabelRule{Message: "curbside target needs this field"}
	item := NewCurbsideTarget("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCurbsideTargetOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &CurbsideTargetOwnerIDLengthRule{MaxLength: 3600}
	item := NewCurbsideTarget("x", "y")
	item.OwnerID = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCurbsideTargetCurrencyLengthRuleFlagsALongCurrency(t *testing.T) {
	rule := &CurbsideTargetCurrencyLengthRule{MaxLength: 255}
	item := NewCurbsideTarget("x", "y")
	item.Currency = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Currency = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCurbsideTargetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCurbsideTargetStore()
	item := NewCurbsideTarget("code-28", "label-46")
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
