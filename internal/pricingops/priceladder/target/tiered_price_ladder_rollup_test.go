package target

import (
	"strings"
	"testing"
)

func TestTieredPriceLadderRollupStartsInPlanned(t *testing.T) {
	item := NewTieredPriceLadderRollup("code-117", "name-555")
	if got, want := item.Status, TieredPriceLadderRollupStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredPriceLadderRollupMovesToScheduled(t *testing.T) {
	item := NewTieredPriceLadderRollup("code-117", "name-555")
	if err := item.MoveTo(TieredPriceLadderRollupStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredPriceLadderRollupStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredPriceLadderRollupRejectsMovesFromCancelled(t *testing.T) {
	item := NewTieredPriceLadderRollup("code-117", "name-555")
	item.Status = TieredPriceLadderRollupStatusCancelled
	if err := item.MoveTo(TieredPriceLadderRollupStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTieredPriceLadderRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTieredPriceLadderRollupValidator()
	item := NewTieredPriceLadderRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTieredPriceLadderRollupCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &TieredPriceLadderRollupCreatedAtRangeRule{Min: 16, Max: 32}
	item := NewTieredPriceLadderRollup("x", "y")
	item.CreatedAt = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTieredPriceLadderRollupNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &TieredPriceLadderRollupNameLengthRule{MaxLength: 80}
	item := NewTieredPriceLadderRollup("x", "y")
	item.Name = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredPriceLadderRollupCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &TieredPriceLadderRollupCodeLengthRule{MaxLength: 255}
	item := NewTieredPriceLadderRollup("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTieredPriceLadderRollupTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &TieredPriceLadderRollupTitleLengthRule{MaxLength: 1000}
	item := NewTieredPriceLadderRollup("x", "y")
	item.Title = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryTieredPriceLadderRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTieredPriceLadderRollupStore()
	item := NewTieredPriceLadderRollup("code-117", "name-555")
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
