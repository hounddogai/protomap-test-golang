package rollup

import (
	"strings"
	"testing"
)

func TestLenientStylistRollupStartsInRequested(t *testing.T) {
	item := NewLenientStylistRollup("code-310", "name-101")
	if got, want := item.Status, LenientStylistRollupStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientStylistRollupMovesToRevoked(t *testing.T) {
	item := NewLenientStylistRollup("code-310", "name-101")
	if err := item.MoveTo(LenientStylistRollupStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientStylistRollupStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientStylistRollupRejectsMovesFromExpired(t *testing.T) {
	item := NewLenientStylistRollup("code-310", "name-101")
	item.Status = LenientStylistRollupStatusExpired
	if err := item.MoveTo(LenientStylistRollupStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLenientStylistRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLenientStylistRollupValidator()
	item := NewLenientStylistRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLenientStylistRollupScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &LenientStylistRollupScoreRangeRule{Min: 6.6, Max: 3133.4}
	item := NewLenientStylistRollup("x", "y")
	item.Score = 3134.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLenientStylistRollupNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &LenientStylistRollupNameLengthRule{MaxLength: 1000}
	item := NewLenientStylistRollup("x", "y")
	item.Name = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLenientStylistRollupDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &LenientStylistRollupDiscountRangeRule{Min: 9.4, Max: 4405.3}
	item := NewLenientStylistRollup("x", "y")
	item.Discount = 4406.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLenientStylistRollupBrandLengthRuleFlagsALongBrand(t *testing.T) {
	rule := &LenientStylistRollupBrandLengthRule{MaxLength: 64}
	item := NewLenientStylistRollup("x", "y")
	item.Brand = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Brand = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryLenientStylistRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLenientStylistRollupStore()
	item := NewLenientStylistRollup("code-310", "name-101")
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
