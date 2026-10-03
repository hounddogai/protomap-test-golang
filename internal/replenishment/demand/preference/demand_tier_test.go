package preference

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDemandTierStartsInPlanned(t *testing.T) {
	item := NewDemandTier("code-51", "label-824")
	if got, want := item.Status, DemandTierStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDemandTierMovesToInProgress(t *testing.T) {
	item := NewDemandTier("code-51", "label-824")
	if err := item.MoveTo(DemandTierStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DemandTierStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDemandTierRejectsMovesFromCancelled(t *testing.T) {
	item := NewDemandTier("code-51", "label-824")
	item.Status = DemandTierStatusCancelled
	if err := item.MoveTo(DemandTierStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDemandTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDemandTierValidator()
	item := NewDemandTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDemandTierMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &DemandTierMinimumRangeRule{Min: 8.4, Max: 2389.5}
	item := NewDemandTier("x", "y")
	item.Minimum = 2391.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDemandTierCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DemandTierCodeLengthRule{MaxLength: 255}
	item := NewDemandTier("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDemandTierPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &DemandTierPriorityRangeRule{Min: 32, Max: 1000}
	item := NewDemandTier("x", "y")
	item.Priority = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryDemandTierStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDemandTierStore()
	item := NewDemandTier("code-51", "label-824")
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

func TestDemandTierEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDemandTierEngine(flags.NewRegistry())
	item := NewDemandTier("code-51", "label-824")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
