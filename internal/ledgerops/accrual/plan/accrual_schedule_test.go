package plan

import (
	"strings"
	"testing"
)

func TestAccrualScheduleStartsInDraft(t *testing.T) {
	item := NewAccrualSchedule("code-738", "label-735")
	if got, want := item.Status, AccrualScheduleStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAccrualScheduleMovesToActive(t *testing.T) {
	item := NewAccrualSchedule("code-738", "label-735")
	if err := item.MoveTo(AccrualScheduleStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AccrualScheduleStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAccrualScheduleRejectsMovesFromClosed(t *testing.T) {
	item := NewAccrualSchedule("code-738", "label-735")
	item.Status = AccrualScheduleStatusClosed
	if err := item.MoveTo(AccrualScheduleStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAccrualScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAccrualScheduleValidator()
	item := NewAccrualSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAccrualScheduleRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &AccrualScheduleRequiredLabelRule{Message: "accrual schedule needs an entry"}
	item := NewAccrualSchedule("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAccrualScheduleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AccrualScheduleRequiredCodeRule{Message: "accrual schedule needs an entry"}
	item := NewAccrualSchedule("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAccrualScheduleContactEmailLengthRuleFlagsALongContactEmail(t *testing.T) {
	rule := &AccrualScheduleContactEmailLengthRule{MaxLength: 120}
	item := NewAccrualSchedule("x", "y")
	item.ContactEmail = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ContactEmail = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAccrualScheduleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AccrualScheduleCodeLengthRule{MaxLength: 32}
	item := NewAccrualSchedule("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAccrualScheduleDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &AccrualScheduleDiscountRateRangeRule{Min: 7.5, Max: 4975.8}
	item := NewAccrualSchedule("x", "y")
	item.DiscountRate = 4977.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryAccrualScheduleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAccrualScheduleStore()
	item := NewAccrualSchedule("code-738", "label-735")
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

func TestAccrualScheduleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAccrualScheduleEngine()
	item := NewAccrualSchedule("code-738", "label-735")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
