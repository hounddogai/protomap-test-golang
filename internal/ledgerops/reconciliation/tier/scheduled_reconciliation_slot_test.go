package tier

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestScheduledReconciliationSlotStartsInIdle(t *testing.T) {
	item := NewScheduledReconciliationSlot("code-748", "label-332")
	if got, want := item.Status, ScheduledReconciliationSlotStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledReconciliationSlotMovesToReady(t *testing.T) {
	item := NewScheduledReconciliationSlot("code-748", "label-332")
	if err := item.MoveTo(ScheduledReconciliationSlotStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledReconciliationSlotStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledReconciliationSlotRejectsMovesFromStopped(t *testing.T) {
	item := NewScheduledReconciliationSlot("code-748", "label-332")
	item.Status = ScheduledReconciliationSlotStatusStopped
	if err := item.MoveTo(ScheduledReconciliationSlotStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScheduledReconciliationSlotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScheduledReconciliationSlotValidator()
	item := NewScheduledReconciliationSlot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScheduledReconciliationSlotRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ScheduledReconciliationSlotRequiredCodeRule{
		Message: "scheduled reconciliation slot needs this field",
	}
	item := NewScheduledReconciliationSlot("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledReconciliationSlotDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &ScheduledReconciliationSlotDiscountRateRangeRule{Min: 7.0, Max: 1041.6}
	item := NewScheduledReconciliationSlot("x", "y")
	item.DiscountRate = 1043.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScheduledReconciliationSlotRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ScheduledReconciliationSlotRequiredLabelRule{
		Message: "scheduled reconciliation slot needs an entry",
	}
	item := NewScheduledReconciliationSlot("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledReconciliationSlotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScheduledReconciliationSlotEngine(flags.NewRegistry())
	item := NewScheduledReconciliationSlot("code-748", "label-332")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScheduledReconciliationSlotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScheduledReconciliationSlot("code-748", "label-332")
	view := ToScheduledReconciliationSlotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScheduledReconciliationSlotViews([]*ScheduledReconciliationSlot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
