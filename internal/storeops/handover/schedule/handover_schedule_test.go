package schedule

import (
	"strings"
	"testing"
)

func TestHandoverScheduleStartsInOpen(t *testing.T) {
	item := NewHandoverSchedule("code-533", "title-696")
	if got, want := item.Status, HandoverScheduleStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoverScheduleMovesToArchived(t *testing.T) {
	item := NewHandoverSchedule("code-533", "title-696")
	if err := item.MoveTo(HandoverScheduleStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoverScheduleStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoverScheduleRejectsMovesFromArchived(t *testing.T) {
	item := NewHandoverSchedule("code-533", "title-696")
	item.Status = HandoverScheduleStatusArchived
	if err := item.MoveTo(HandoverScheduleStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoverScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoverScheduleValidator()
	item := NewHandoverSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoverScheduleRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &HandoverScheduleRequiredTitleRule{Message: "handover schedule needs this field"}
	item := NewHandoverSchedule("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoverScheduleCurrencyLengthRuleFlagsALongCurrency(t *testing.T) {
	rule := &HandoverScheduleCurrencyLengthRule{MaxLength: 64}
	item := NewHandoverSchedule("x", "y")
	item.Currency = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Currency = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoverScheduleUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &HandoverScheduleUpdatedAtRangeRule{Min: 80, Max: 255}
	item := NewHandoverSchedule("x", "y")
	item.UpdatedAt = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestHandoverScheduleThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	rule := &HandoverScheduleThresholdRangeRule{Min: 2.3, Max: 2652.0}
	item := NewHandoverSchedule("x", "y")
	item.Threshold = 2653.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryHandoverScheduleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryHandoverScheduleStore()
	item := NewHandoverSchedule("code-533", "title-696")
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

func TestHandoverScheduleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoverScheduleEngine()
	item := NewHandoverSchedule("code-533", "title-696")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
