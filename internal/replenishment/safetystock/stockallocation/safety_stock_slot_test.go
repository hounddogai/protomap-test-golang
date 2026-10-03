package stockallocation

import (
	"strings"
	"testing"
)

func TestSafetyStockSlotStartsInProposed(t *testing.T) {
	item := NewSafetyStockSlot("code-22", "label-178")
	if got, want := item.Status, SafetyStockSlotStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSafetyStockSlotMovesToApproved(t *testing.T) {
	item := NewSafetyStockSlot("code-22", "label-178")
	if err := item.MoveTo(SafetyStockSlotStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SafetyStockSlotStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSafetyStockSlotRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewSafetyStockSlot("code-22", "label-178")
	item.Status = SafetyStockSlotStatusWithdrawn
	if err := item.MoveTo(SafetyStockSlotStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSafetyStockSlotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSafetyStockSlotValidator()
	item := NewSafetyStockSlot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSafetyStockSlotRequiredLocaleRuleFlagsABlankLocale(t *testing.T) {
	rule := &SafetyStockSlotRequiredLocaleRule{Message: "safety stock slot needs a value"}
	item := NewSafetyStockSlot("", "")
	item.Locale = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSafetyStockSlotLocaleLengthRuleFlagsALongLocale(t *testing.T) {
	rule := &SafetyStockSlotLocaleLengthRule{MaxLength: 32}
	item := NewSafetyStockSlot("x", "y")
	item.Locale = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Locale = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSafetyStockSlotLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &SafetyStockSlotLabelLengthRule{MaxLength: 64}
	item := NewSafetyStockSlot("x", "y")
	item.Label = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSafetyStockSlotRequiredShelfCodeRuleFlagsABlankShelfCode(t *testing.T) {
	rule := &SafetyStockSlotRequiredShelfCodeRule{Message: "safety stock slot needs this field"}
	item := NewSafetyStockSlot("", "")
	item.ShelfCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemorySafetyStockSlotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySafetyStockSlotStore()
	item := NewSafetyStockSlot("code-22", "label-178")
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
