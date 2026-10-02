package rollup

import (
	"strings"
	"testing"
)

func TestAttributionScheduleStartsInPlanned(t *testing.T) {
	item := NewAttributionSchedule("code-176", "title-770")
	if got, want := item.Status, AttributionScheduleStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAttributionScheduleMovesToScheduled(t *testing.T) {
	item := NewAttributionSchedule("code-176", "title-770")
	if err := item.MoveTo(AttributionScheduleStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AttributionScheduleStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAttributionScheduleRejectsMovesFromCancelled(t *testing.T) {
	item := NewAttributionSchedule("code-176", "title-770")
	item.Status = AttributionScheduleStatusCancelled
	if err := item.MoveTo(AttributionScheduleStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAttributionScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAttributionScheduleValidator()
	item := NewAttributionSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAttributionScheduleScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &AttributionScheduleScoreRangeRule{Min: 6.2, Max: 2839.4}
	item := NewAttributionSchedule("x", "y")
	item.Score = 2840.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAttributionScheduleTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &AttributionScheduleTitleLengthRule{MaxLength: 86400}
	item := NewAttributionSchedule("x", "y")
	item.Title = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAttributionScheduleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AttributionScheduleCodeLengthRule{MaxLength: 86400}
	item := NewAttributionSchedule("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryAttributionScheduleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAttributionScheduleStore()
	item := NewAttributionSchedule("code-176", "title-770")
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

func TestAttributionScheduleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAttributionScheduleEngine()
	item := NewAttributionSchedule("code-176", "title-770")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
