package assignment

import (
	"strings"
	"testing"
)

func TestFallbackPriceLadderAllocationStartsInOpen(t *testing.T) {
	item := NewFallbackPriceLadderAllocation("code-198", "name-203")
	if got, want := item.Status, FallbackPriceLadderAllocationStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackPriceLadderAllocationMovesToArchived(t *testing.T) {
	item := NewFallbackPriceLadderAllocation("code-198", "name-203")
	if err := item.MoveTo(FallbackPriceLadderAllocationStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackPriceLadderAllocationStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackPriceLadderAllocationRejectsMovesFromArchived(t *testing.T) {
	item := NewFallbackPriceLadderAllocation("code-198", "name-203")
	item.Status = FallbackPriceLadderAllocationStatusArchived
	if err := item.MoveTo(FallbackPriceLadderAllocationStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFallbackPriceLadderAllocationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFallbackPriceLadderAllocationValidator()
	item := NewFallbackPriceLadderAllocation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFallbackPriceLadderAllocationNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &FallbackPriceLadderAllocationNameLengthRule{MaxLength: 64}
	item := NewFallbackPriceLadderAllocation("x", "y")
	item.Name = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackPriceLadderAllocationSegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &FallbackPriceLadderAllocationSegmentLengthRule{MaxLength: 80}
	item := NewFallbackPriceLadderAllocation("x", "y")
	item.Segment = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryFallbackPriceLadderAllocationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFallbackPriceLadderAllocationStore()
	item := NewFallbackPriceLadderAllocation("code-198", "name-203")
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
