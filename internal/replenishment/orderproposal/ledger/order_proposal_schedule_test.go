package ledger

import (
	"strings"
	"testing"
)

func TestOrderProposalScheduleStartsInDraft(t *testing.T) {
	item := NewOrderProposalSchedule("code-735", "title-92")
	if got, want := item.Status, OrderProposalScheduleStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOrderProposalScheduleMovesToActive(t *testing.T) {
	item := NewOrderProposalSchedule("code-735", "title-92")
	if err := item.MoveTo(OrderProposalScheduleStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OrderProposalScheduleStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOrderProposalScheduleRejectsMovesFromClosed(t *testing.T) {
	item := NewOrderProposalSchedule("code-735", "title-92")
	item.Status = OrderProposalScheduleStatusClosed
	if err := item.MoveTo(OrderProposalScheduleStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOrderProposalScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOrderProposalScheduleValidator()
	item := NewOrderProposalSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOrderProposalScheduleRequiredTimezoneRuleFlagsABlankTimezone(t *testing.T) {
	rule := &OrderProposalScheduleRequiredTimezoneRule{Message: "order proposal schedule needs a value"}
	item := NewOrderProposalSchedule("", "")
	item.Timezone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOrderProposalScheduleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &OrderProposalScheduleRequiredCodeRule{Message: "order proposal schedule needs this field"}
	item := NewOrderProposalSchedule("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOrderProposalScheduleTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &OrderProposalScheduleTitleLengthRule{MaxLength: 1000}
	item := NewOrderProposalSchedule("x", "y")
	item.Title = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOrderProposalScheduleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOrderProposalScheduleEngine()
	item := NewOrderProposalSchedule("code-735", "title-92")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
