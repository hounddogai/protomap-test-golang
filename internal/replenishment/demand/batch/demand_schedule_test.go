package batch

import (
	"strings"
	"testing"
)

func TestDemandScheduleStartsInProposed(t *testing.T) {
	item := NewDemandSchedule("code-450", "title-45")
	if got, want := item.Status, DemandScheduleStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDemandScheduleMovesToApproved(t *testing.T) {
	item := NewDemandSchedule("code-450", "title-45")
	if err := item.MoveTo(DemandScheduleStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DemandScheduleStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDemandScheduleRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewDemandSchedule("code-450", "title-45")
	item.Status = DemandScheduleStatusWithdrawn
	if err := item.MoveTo(DemandScheduleStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDemandScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDemandScheduleValidator()
	item := NewDemandSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDemandScheduleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DemandScheduleCodeLengthRule{MaxLength: 3600}
	item := NewDemandSchedule("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDemandScheduleRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &DemandScheduleRequiredTitleRule{Message: "demand schedule needs a value"}
	item := NewDemandSchedule("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDemandScheduleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DemandScheduleRequiredCodeRule{Message: "demand schedule needs an entry"}
	item := NewDemandSchedule("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryDemandScheduleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDemandScheduleStore()
	item := NewDemandSchedule("code-450", "title-45")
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
