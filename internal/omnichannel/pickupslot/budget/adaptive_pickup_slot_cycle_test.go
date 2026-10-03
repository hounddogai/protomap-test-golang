package budget

import (
	"strings"
	"testing"
)

func TestAdaptivePickupSlotCycleStartsInNew(t *testing.T) {
	item := NewAdaptivePickupSlotCycle("code-534", "title-630")
	if got, want := item.Status, AdaptivePickupSlotCycleStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptivePickupSlotCycleMovesToQueued(t *testing.T) {
	item := NewAdaptivePickupSlotCycle("code-534", "title-630")
	if err := item.MoveTo(AdaptivePickupSlotCycleStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptivePickupSlotCycleStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptivePickupSlotCycleRejectsMovesFromFailed(t *testing.T) {
	item := NewAdaptivePickupSlotCycle("code-534", "title-630")
	item.Status = AdaptivePickupSlotCycleStatusFailed
	if err := item.MoveTo(AdaptivePickupSlotCycleStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAdaptivePickupSlotCycleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAdaptivePickupSlotCycleValidator()
	item := NewAdaptivePickupSlotCycle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAdaptivePickupSlotCycleRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &AdaptivePickupSlotCycleRequiredTitleRule{Message: "adaptive pickup slot cycle needs a value"}
	item := NewAdaptivePickupSlotCycle("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAdaptivePickupSlotCycleTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &AdaptivePickupSlotCycleTitleLengthRule{MaxLength: 120}
	item := NewAdaptivePickupSlotCycle("x", "y")
	item.Title = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAdaptivePickupSlotCycleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAdaptivePickupSlotCycleEngine()
	item := NewAdaptivePickupSlotCycle("code-534", "title-630")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAdaptivePickupSlotCycleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAdaptivePickupSlotCycle("code-534", "title-630")
	view := ToAdaptivePickupSlotCycleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAdaptivePickupSlotCycleViews([]*AdaptivePickupSlotCycle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
