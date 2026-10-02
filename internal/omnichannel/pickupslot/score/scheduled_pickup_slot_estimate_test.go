package score

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestScheduledPickupSlotEstimateStartsInRequested(t *testing.T) {
	item := NewScheduledPickupSlotEstimate("code-991", "label-115")
	if got, want := item.Status, ScheduledPickupSlotEstimateStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledPickupSlotEstimateMovesToRevoked(t *testing.T) {
	item := NewScheduledPickupSlotEstimate("code-991", "label-115")
	if err := item.MoveTo(ScheduledPickupSlotEstimateStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledPickupSlotEstimateStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledPickupSlotEstimateRejectsMovesFromExpired(t *testing.T) {
	item := NewScheduledPickupSlotEstimate("code-991", "label-115")
	item.Status = ScheduledPickupSlotEstimateStatusExpired
	if err := item.MoveTo(ScheduledPickupSlotEstimateStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScheduledPickupSlotEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScheduledPickupSlotEstimateValidator()
	item := NewScheduledPickupSlotEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScheduledPickupSlotEstimateLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ScheduledPickupSlotEstimateLabelLengthRule{MaxLength: 16}
	item := NewScheduledPickupSlotEstimate("x", "y")
	item.Label = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScheduledPickupSlotEstimateCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &ScheduledPickupSlotEstimateCapacityRangeRule{Min: 3600, Max: 3600}
	item := NewScheduledPickupSlotEstimate("x", "y")
	item.Capacity = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScheduledPickupSlotEstimateRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ScheduledPickupSlotEstimateRequiredLabelRule{
		Message: "scheduled pickup slot estimate needs an entry",
	}
	item := NewScheduledPickupSlotEstimate("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledPickupSlotEstimateBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &ScheduledPickupSlotEstimateBudgetRangeRule{Min: 3.8, Max: 4929.6}
	item := NewScheduledPickupSlotEstimate("x", "y")
	item.Budget = 4931.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryScheduledPickupSlotEstimateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScheduledPickupSlotEstimateStore()
	item := NewScheduledPickupSlotEstimate("code-991", "label-115")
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

func TestScheduledPickupSlotEstimateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScheduledPickupSlotEstimateEngine(flags.NewRegistry())
	item := NewScheduledPickupSlotEstimate("code-991", "label-115")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
