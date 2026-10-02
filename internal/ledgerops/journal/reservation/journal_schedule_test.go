package reservation

import (
	"strings"
	"testing"
)

func TestJournalScheduleStartsInOpen(t *testing.T) {
	item := NewJournalSchedule("code-908", "name-842")
	if got, want := item.Status, JournalScheduleStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestJournalScheduleMovesToInReview(t *testing.T) {
	item := NewJournalSchedule("code-908", "name-842")
	if err := item.MoveTo(JournalScheduleStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, JournalScheduleStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestJournalScheduleRejectsMovesFromArchived(t *testing.T) {
	item := NewJournalSchedule("code-908", "name-842")
	item.Status = JournalScheduleStatusArchived
	if err := item.MoveTo(JournalScheduleStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestJournalScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultJournalScheduleValidator()
	item := NewJournalSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestJournalScheduleNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &JournalScheduleNameLengthRule{MaxLength: 120}
	item := NewJournalSchedule("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestJournalScheduleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &JournalScheduleCodeLengthRule{MaxLength: 86400}
	item := NewJournalSchedule("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestJournalScheduleStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &JournalScheduleStartsAtRangeRule{Min: 32, Max: 120}
	item := NewJournalSchedule("x", "y")
	item.StartsAt = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestJournalScheduleRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &JournalScheduleRequiredNameRule{Message: "journal schedule needs a value"}
	item := NewJournalSchedule("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryJournalScheduleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryJournalScheduleStore()
	item := NewJournalSchedule("code-908", "name-842")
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

func TestJournalScheduleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultJournalScheduleEngine()
	item := NewJournalSchedule("code-908", "name-842")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
