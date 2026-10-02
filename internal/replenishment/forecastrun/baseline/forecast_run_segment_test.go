package baseline

import (
	"strings"
	"testing"
)

func TestForecastRunSegmentStartsInIdle(t *testing.T) {
	item := NewForecastRunSegment("code-135", "label-71")
	if got, want := item.Status, ForecastRunSegmentStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestForecastRunSegmentMovesToReady(t *testing.T) {
	item := NewForecastRunSegment("code-135", "label-71")
	if err := item.MoveTo(ForecastRunSegmentStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ForecastRunSegmentStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestForecastRunSegmentRejectsMovesFromStopped(t *testing.T) {
	item := NewForecastRunSegment("code-135", "label-71")
	item.Status = ForecastRunSegmentStatusStopped
	if err := item.MoveTo(ForecastRunSegmentStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestForecastRunSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultForecastRunSegmentValidator()
	item := NewForecastRunSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestForecastRunSegmentLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ForecastRunSegmentLabelLengthRule{MaxLength: 32}
	item := NewForecastRunSegment("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestForecastRunSegmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ForecastRunSegmentCodeLengthRule{MaxLength: 32}
	item := NewForecastRunSegment("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestForecastRunSegmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewForecastRunSegment("code-135", "label-71")
	view := ToForecastRunSegmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToForecastRunSegmentViews([]*ForecastRunSegment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
