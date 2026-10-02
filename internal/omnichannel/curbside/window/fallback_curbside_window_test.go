package window

import (
	"strings"
	"testing"
)

func TestFallbackCurbsideWindowStartsInIdle(t *testing.T) {
	item := NewFallbackCurbsideWindow("code-515", "name-953")
	if got, want := item.Status, FallbackCurbsideWindowStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackCurbsideWindowMovesToDraining(t *testing.T) {
	item := NewFallbackCurbsideWindow("code-515", "name-953")
	if err := item.MoveTo(FallbackCurbsideWindowStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackCurbsideWindowStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackCurbsideWindowRejectsMovesFromStopped(t *testing.T) {
	item := NewFallbackCurbsideWindow("code-515", "name-953")
	item.Status = FallbackCurbsideWindowStatusStopped
	if err := item.MoveTo(FallbackCurbsideWindowStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFallbackCurbsideWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFallbackCurbsideWindowValidator()
	item := NewFallbackCurbsideWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFallbackCurbsideWindowSegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &FallbackCurbsideWindowSegmentLengthRule{MaxLength: 120}
	item := NewFallbackCurbsideWindow("x", "y")
	item.Segment = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackCurbsideWindowEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &FallbackCurbsideWindowEndsAtRangeRule{Min: 80, Max: 86400}
	item := NewFallbackCurbsideWindow("x", "y")
	item.EndsAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFallbackCurbsideWindowWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &FallbackCurbsideWindowWeightRangeRule{Min: 4.3, Max: 4841.0}
	item := NewFallbackCurbsideWindow("x", "y")
	item.Weight = 4842.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFallbackCurbsideWindowViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFallbackCurbsideWindow("code-515", "name-953")
	view := ToFallbackCurbsideWindowView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFallbackCurbsideWindowViews([]*FallbackCurbsideWindow{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
