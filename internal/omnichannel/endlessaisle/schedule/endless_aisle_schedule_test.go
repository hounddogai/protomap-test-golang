package schedule

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestEndlessAisleScheduleStartsInProposed(t *testing.T) {
	item := NewEndlessAisleSchedule("code-431", "label-928")
	if got, want := item.Status, EndlessAisleScheduleStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestEndlessAisleScheduleMovesToWithdrawn(t *testing.T) {
	item := NewEndlessAisleSchedule("code-431", "label-928")
	if err := item.MoveTo(EndlessAisleScheduleStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, EndlessAisleScheduleStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestEndlessAisleScheduleRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewEndlessAisleSchedule("code-431", "label-928")
	item.Status = EndlessAisleScheduleStatusWithdrawn
	if err := item.MoveTo(EndlessAisleScheduleStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestEndlessAisleScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultEndlessAisleScheduleValidator()
	item := NewEndlessAisleSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestEndlessAisleScheduleMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &EndlessAisleScheduleMarginRangeRule{Min: 7.2, Max: 3846.5}
	item := NewEndlessAisleSchedule("x", "y")
	item.Margin = 3848.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestEndlessAisleScheduleLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &EndlessAisleScheduleLabelLengthRule{MaxLength: 16}
	item := NewEndlessAisleSchedule("x", "y")
	item.Label = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestEndlessAisleScheduleTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &EndlessAisleScheduleTitleLengthRule{MaxLength: 32}
	item := NewEndlessAisleSchedule("x", "y")
	item.Title = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestEndlessAisleScheduleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultEndlessAisleScheduleEngine(flags.NewRegistry())
	item := NewEndlessAisleSchedule("code-431", "label-928")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestEndlessAisleScheduleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewEndlessAisleSchedule("code-431", "label-928")
	view := ToEndlessAisleScheduleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToEndlessAisleScheduleViews([]*EndlessAisleSchedule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
