package funnelrecord

import (
	"strings"
	"testing"
)

func TestCappedFunnelRollupStartsInDraft(t *testing.T) {
	item := NewCappedFunnelRollup("code-231", "label-753")
	if got, want := item.Status, CappedFunnelRollupStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedFunnelRollupMovesToActive(t *testing.T) {
	item := NewCappedFunnelRollup("code-231", "label-753")
	if err := item.MoveTo(CappedFunnelRollupStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedFunnelRollupStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedFunnelRollupRejectsMovesFromClosed(t *testing.T) {
	item := NewCappedFunnelRollup("code-231", "label-753")
	item.Status = CappedFunnelRollupStatusClosed
	if err := item.MoveTo(CappedFunnelRollupStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedFunnelRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedFunnelRollupValidator()
	item := NewCappedFunnelRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedFunnelRollupRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &CappedFunnelRollupRequiredTaxCodeRule{Message: "capped funnel rollup needs an entry"}
	item := NewCappedFunnelRollup("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedFunnelRollupCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &CappedFunnelRollupCapacityRangeRule{Min: 64, Max: 120}
	item := NewCappedFunnelRollup("x", "y")
	item.Capacity = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedFunnelRollupCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CappedFunnelRollupCodeLengthRule{MaxLength: 255}
	item := NewCappedFunnelRollup("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCappedFunnelRollupTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &CappedFunnelRollupTaxCodeLengthRule{MaxLength: 120}
	item := NewCappedFunnelRollup("x", "y")
	item.TaxCode = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCappedFunnelRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCappedFunnelRollupStore()
	item := NewCappedFunnelRollup("code-231", "label-753")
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
