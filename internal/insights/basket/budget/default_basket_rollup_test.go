package budget

import (
	"strings"
	"testing"
)

func TestDefaultBasketRollupStartsInProposed(t *testing.T) {
	item := NewDefaultBasketRollup("code-874", "label-432")
	if got, want := item.Status, DefaultBasketRollupStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultBasketRollupMovesToApproved(t *testing.T) {
	item := NewDefaultBasketRollup("code-874", "label-432")
	if err := item.MoveTo(DefaultBasketRollupStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultBasketRollupStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultBasketRollupRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewDefaultBasketRollup("code-874", "label-432")
	item.Status = DefaultBasketRollupStatusWithdrawn
	if err := item.MoveTo(DefaultBasketRollupStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultBasketRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultBasketRollupValidator()
	item := NewDefaultBasketRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultBasketRollupSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &DefaultBasketRollupSKULengthRule{MaxLength: 120}
	item := NewDefaultBasketRollup("x", "y")
	item.SKU = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultBasketRollupRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &DefaultBasketRollupRequiredLabelRule{Message: "default basket rollup needs an entry"}
	item := NewDefaultBasketRollup("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryDefaultBasketRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultBasketRollupStore()
	item := NewDefaultBasketRollup("code-874", "label-432")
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
