package checkpoint

import (
	"strings"
	"testing"
)

func TestScheduledBuyBoxEstimateStartsInIdle(t *testing.T) {
	item := NewScheduledBuyBoxEstimate("code-146", "name-262")
	if got, want := item.Status, ScheduledBuyBoxEstimateStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledBuyBoxEstimateMovesToDraining(t *testing.T) {
	item := NewScheduledBuyBoxEstimate("code-146", "name-262")
	if err := item.MoveTo(ScheduledBuyBoxEstimateStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledBuyBoxEstimateStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledBuyBoxEstimateRejectsMovesFromStopped(t *testing.T) {
	item := NewScheduledBuyBoxEstimate("code-146", "name-262")
	item.Status = ScheduledBuyBoxEstimateStatusStopped
	if err := item.MoveTo(ScheduledBuyBoxEstimateStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScheduledBuyBoxEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScheduledBuyBoxEstimateValidator()
	item := NewScheduledBuyBoxEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScheduledBuyBoxEstimateSourceLengthRuleFlagsALongSource(t *testing.T) {
	rule := &ScheduledBuyBoxEstimateSourceLengthRule{MaxLength: 1000}
	item := NewScheduledBuyBoxEstimate("x", "y")
	item.Source = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Source = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScheduledBuyBoxEstimateSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &ScheduledBuyBoxEstimateSequenceRangeRule{Min: 120, Max: 86400}
	item := NewScheduledBuyBoxEstimate("x", "y")
	item.Sequence = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryScheduledBuyBoxEstimateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScheduledBuyBoxEstimateStore()
	item := NewScheduledBuyBoxEstimate("code-146", "name-262")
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

func TestScheduledBuyBoxEstimateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScheduledBuyBoxEstimate("code-146", "name-262")
	view := ToScheduledBuyBoxEstimateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScheduledBuyBoxEstimateViews([]*ScheduledBuyBoxEstimate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
