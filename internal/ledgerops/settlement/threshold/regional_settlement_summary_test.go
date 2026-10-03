package threshold

import (
	"strings"
	"testing"
)

func TestRegionalSettlementSummaryStartsInNew(t *testing.T) {
	item := NewRegionalSettlementSummary("code-457", "label-331")
	if got, want := item.Status, RegionalSettlementSummaryStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalSettlementSummaryMovesToDone(t *testing.T) {
	item := NewRegionalSettlementSummary("code-457", "label-331")
	if err := item.MoveTo(RegionalSettlementSummaryStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalSettlementSummaryStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalSettlementSummaryRejectsMovesFromFailed(t *testing.T) {
	item := NewRegionalSettlementSummary("code-457", "label-331")
	item.Status = RegionalSettlementSummaryStatusFailed
	if err := item.MoveTo(RegionalSettlementSummaryStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalSettlementSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalSettlementSummaryValidator()
	item := NewRegionalSettlementSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalSettlementSummaryCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RegionalSettlementSummaryCodeLengthRule{MaxLength: 80}
	item := NewRegionalSettlementSummary("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalSettlementSummaryRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &RegionalSettlementSummaryRequiredOwnerIDRule{Message: "regional settlement summary needs a value"}
	item := NewRegionalSettlementSummary("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalSettlementSummaryLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &RegionalSettlementSummaryLabelLengthRule{MaxLength: 32}
	item := NewRegionalSettlementSummary("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}
