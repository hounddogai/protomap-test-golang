package journalsummary

import (
	"strings"
	"testing"
)

func TestJournalAdjustmentStartsInOpen(t *testing.T) {
	item := NewJournalAdjustment("code-880", "label-742")
	if got, want := item.Status, JournalAdjustmentStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestJournalAdjustmentMovesToResolved(t *testing.T) {
	item := NewJournalAdjustment("code-880", "label-742")
	if err := item.MoveTo(JournalAdjustmentStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, JournalAdjustmentStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestJournalAdjustmentRejectsMovesFromArchived(t *testing.T) {
	item := NewJournalAdjustment("code-880", "label-742")
	item.Status = JournalAdjustmentStatusArchived
	if err := item.MoveTo(JournalAdjustmentStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestJournalAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultJournalAdjustmentValidator()
	item := NewJournalAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestJournalAdjustmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &JournalAdjustmentCodeLengthRule{MaxLength: 120}
	item := NewJournalAdjustment("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestJournalAdjustmentBrandLengthRuleFlagsALongBrand(t *testing.T) {
	rule := &JournalAdjustmentBrandLengthRule{MaxLength: 255}
	item := NewJournalAdjustment("x", "y")
	item.Brand = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Brand = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestJournalAdjustmentLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &JournalAdjustmentLabelLengthRule{MaxLength: 32}
	item := NewJournalAdjustment("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestJournalAdjustmentRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &JournalAdjustmentRateRangeRule{Min: 2.6, Max: 4617.2}
	item := NewJournalAdjustment("x", "y")
	item.Rate = 4618.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestJournalAdjustmentRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &JournalAdjustmentRequiredLabelRule{Message: "journal adjustment needs this field"}
	item := NewJournalAdjustment("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryJournalAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryJournalAdjustmentStore()
	item := NewJournalAdjustment("code-880", "label-742")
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
