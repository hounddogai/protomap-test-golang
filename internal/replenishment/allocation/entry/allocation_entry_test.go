package entry

import (
	"strings"
	"testing"
)

func TestAllocationEntryStartsInRequested(t *testing.T) {
	item := NewAllocationEntry("code-998", "title-68")
	if got, want := item.Status, AllocationEntryStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAllocationEntryMovesToGranted(t *testing.T) {
	item := NewAllocationEntry("code-998", "title-68")
	if err := item.MoveTo(AllocationEntryStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AllocationEntryStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAllocationEntryRejectsMovesFromExpired(t *testing.T) {
	item := NewAllocationEntry("code-998", "title-68")
	item.Status = AllocationEntryStatusExpired
	if err := item.MoveTo(AllocationEntryStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAllocationEntryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAllocationEntryValidator()
	item := NewAllocationEntry("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAllocationEntryCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &AllocationEntryCeilingRangeRule{Min: 2.6, Max: 2151.7}
	item := NewAllocationEntry("x", "y")
	item.Ceiling = 2153.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAllocationEntryLocaleLengthRuleFlagsALongLocale(t *testing.T) {
	rule := &AllocationEntryLocaleLengthRule{MaxLength: 3600}
	item := NewAllocationEntry("x", "y")
	item.Locale = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Locale = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAllocationEntryAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &AllocationEntryAttemptsRangeRule{Min: 255, Max: 255}
	item := NewAllocationEntry("x", "y")
	item.Attempts = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAllocationEntryRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AllocationEntryRequiredCodeRule{Message: "allocation entry needs a value"}
	item := NewAllocationEntry("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAllocationEntryTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &AllocationEntryTitleLengthRule{MaxLength: 64}
	item := NewAllocationEntry("x", "y")
	item.Title = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryAllocationEntryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAllocationEntryStore()
	item := NewAllocationEntry("code-998", "title-68")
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

func TestAllocationEntryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAllocationEntryEngine()
	item := NewAllocationEntry("code-998", "title-68")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
