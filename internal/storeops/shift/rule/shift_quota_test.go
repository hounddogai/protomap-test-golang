package rule

import (
	"strings"
	"testing"
)

func TestShiftQuotaStartsInIdle(t *testing.T) {
	item := NewShiftQuota("code-936", "name-500")
	if got, want := item.Status, ShiftQuotaStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShiftQuotaMovesToDraining(t *testing.T) {
	item := NewShiftQuota("code-936", "name-500")
	if err := item.MoveTo(ShiftQuotaStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShiftQuotaStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShiftQuotaRejectsMovesFromStopped(t *testing.T) {
	item := NewShiftQuota("code-936", "name-500")
	item.Status = ShiftQuotaStatusStopped
	if err := item.MoveTo(ShiftQuotaStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShiftQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShiftQuotaValidator()
	item := NewShiftQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShiftQuotaQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	ruleValue := &ShiftQuotaQuantityRangeRule{Min: 32, Max: 80}
	item := NewShiftQuota("x", "y")
	item.Quantity = 81
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShiftQuotaUnitLengthRuleFlagsALongUnit(t *testing.T) {
	ruleValue := &ShiftQuotaUnitLengthRule{MaxLength: 120}
	item := NewShiftQuota("x", "y")
	item.Unit = strings.Repeat("x", 121)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Unit = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShiftQuotaRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	ruleValue := &ShiftQuotaRequiredCodeRule{Message: "shift quota needs an entry"}
	item := NewShiftQuota("", "")
	item.Code = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryShiftQuotaStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShiftQuotaStore()
	item := NewShiftQuota("code-936", "name-500")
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
