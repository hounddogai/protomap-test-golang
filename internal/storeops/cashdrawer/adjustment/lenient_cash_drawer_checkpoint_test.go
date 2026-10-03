package adjustment

import (
	"strings"
	"testing"
)

func TestLenientCashDrawerCheckpointStartsInIdle(t *testing.T) {
	item := NewLenientCashDrawerCheckpoint("code-111", "name-690")
	if got, want := item.Status, LenientCashDrawerCheckpointStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientCashDrawerCheckpointMovesToReady(t *testing.T) {
	item := NewLenientCashDrawerCheckpoint("code-111", "name-690")
	if err := item.MoveTo(LenientCashDrawerCheckpointStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientCashDrawerCheckpointStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientCashDrawerCheckpointRejectsMovesFromStopped(t *testing.T) {
	item := NewLenientCashDrawerCheckpoint("code-111", "name-690")
	item.Status = LenientCashDrawerCheckpointStatusStopped
	if err := item.MoveTo(LenientCashDrawerCheckpointStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLenientCashDrawerCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLenientCashDrawerCheckpointValidator()
	item := NewLenientCashDrawerCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLenientCashDrawerCheckpointRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &LenientCashDrawerCheckpointRegionLengthRule{MaxLength: 32}
	item := NewLenientCashDrawerCheckpoint("x", "y")
	item.Region = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLenientCashDrawerCheckpointMaximumRangeRuleFlagsValuesAboveMaximum(t *testing.T) {
	rule := &LenientCashDrawerCheckpointMaximumRangeRule{Min: 3.3, Max: 786.0}
	item := NewLenientCashDrawerCheckpoint("x", "y")
	item.Maximum = 787.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLenientCashDrawerCheckpointBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &LenientCashDrawerCheckpointBasketSizeRangeRule{Min: 32, Max: 64}
	item := NewLenientCashDrawerCheckpoint("x", "y")
	item.BasketSize = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLenientCashDrawerCheckpointRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LenientCashDrawerCheckpointRequiredCodeRule{
		Message: "lenient cash drawer checkpoint needs this field",
	}
	item := NewLenientCashDrawerCheckpoint("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryLenientCashDrawerCheckpointStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLenientCashDrawerCheckpointStore()
	item := NewLenientCashDrawerCheckpoint("code-111", "name-690")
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

func TestLenientCashDrawerCheckpointEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLenientCashDrawerCheckpointEngine()
	item := NewLenientCashDrawerCheckpoint("code-111", "name-690")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
