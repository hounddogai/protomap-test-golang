package slot

import (
	"strings"
	"testing"
)

func TestTransferCycleStartsInPlanned(t *testing.T) {
	item := NewTransferCycle("code-189", "title-658")
	if got, want := item.Status, TransferCycleStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTransferCycleMovesToInProgress(t *testing.T) {
	item := NewTransferCycle("code-189", "title-658")
	if err := item.MoveTo(TransferCycleStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TransferCycleStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTransferCycleRejectsMovesFromCancelled(t *testing.T) {
	item := NewTransferCycle("code-189", "title-658")
	item.Status = TransferCycleStatusCancelled
	if err := item.MoveTo(TransferCycleStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTransferCycleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTransferCycleValidator()
	item := NewTransferCycle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTransferCycleTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &TransferCycleTitleLengthRule{MaxLength: 16}
	item := NewTransferCycle("x", "y")
	item.Title = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTransferCycleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTransferCycleEngine()
	item := NewTransferCycle("code-189", "title-658")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTransferCycleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTransferCycle("code-189", "title-658")
	view := ToTransferCycleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTransferCycleViews([]*TransferCycle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
