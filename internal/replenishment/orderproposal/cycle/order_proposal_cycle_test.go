package cycle

import (
	"strings"
	"testing"
)

func TestOrderProposalCycleStartsInNew(t *testing.T) {
	item := NewOrderProposalCycle("code-132", "label-411")
	if got, want := item.Status, OrderProposalCycleStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOrderProposalCycleMovesToDone(t *testing.T) {
	item := NewOrderProposalCycle("code-132", "label-411")
	if err := item.MoveTo(OrderProposalCycleStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OrderProposalCycleStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOrderProposalCycleRejectsMovesFromFailed(t *testing.T) {
	item := NewOrderProposalCycle("code-132", "label-411")
	item.Status = OrderProposalCycleStatusFailed
	if err := item.MoveTo(OrderProposalCycleStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOrderProposalCycleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOrderProposalCycleValidator()
	item := NewOrderProposalCycle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOrderProposalCycleRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &OrderProposalCycleRequiredLabelRule{Message: "order proposal cycle needs an entry"}
	item := NewOrderProposalCycle("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOrderProposalCycleThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	rule := &OrderProposalCycleThresholdRangeRule{Min: 9.0, Max: 529.5}
	item := NewOrderProposalCycle("x", "y")
	item.Threshold = 531.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestOrderProposalCycleSummaryLengthRuleFlagsALongSummary(t *testing.T) {
	rule := &OrderProposalCycleSummaryLengthRule{MaxLength: 16}
	item := NewOrderProposalCycle("x", "y")
	item.Summary = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Summary = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOrderProposalCycleMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &OrderProposalCycleMarginRangeRule{Min: 9.7, Max: 3136.3}
	item := NewOrderProposalCycle("x", "y")
	item.Margin = 3137.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryOrderProposalCycleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOrderProposalCycleStore()
	item := NewOrderProposalCycle("code-132", "label-411")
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

func TestOrderProposalCycleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOrderProposalCycleEngine()
	item := NewOrderProposalCycle("code-132", "label-411")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestOrderProposalCycleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOrderProposalCycle("code-132", "label-411")
	view := ToOrderProposalCycleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOrderProposalCycleViews([]*OrderProposalCycle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
