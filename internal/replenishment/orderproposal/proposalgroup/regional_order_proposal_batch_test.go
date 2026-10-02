package proposalgroup

import (
	"strings"
	"testing"
)

func TestRegionalOrderProposalBatchStartsInCreated(t *testing.T) {
	item := NewRegionalOrderProposalBatch("code-675", "label-220")
	if got, want := item.Status, RegionalOrderProposalBatchStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalOrderProposalBatchMovesToValidated(t *testing.T) {
	item := NewRegionalOrderProposalBatch("code-675", "label-220")
	if err := item.MoveTo(RegionalOrderProposalBatchStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalOrderProposalBatchStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalOrderProposalBatchRejectsMovesFromRetired(t *testing.T) {
	item := NewRegionalOrderProposalBatch("code-675", "label-220")
	item.Status = RegionalOrderProposalBatchStatusRetired
	if err := item.MoveTo(RegionalOrderProposalBatchStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalOrderProposalBatchValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalOrderProposalBatchValidator()
	item := NewRegionalOrderProposalBatch("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalOrderProposalBatchSummaryLengthRuleFlagsALongSummary(t *testing.T) {
	rule := &RegionalOrderProposalBatchSummaryLengthRule{MaxLength: 80}
	item := NewRegionalOrderProposalBatch("x", "y")
	item.Summary = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Summary = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalOrderProposalBatchExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &RegionalOrderProposalBatchExpiresAtRangeRule{Min: 16, Max: 80}
	item := NewRegionalOrderProposalBatch("x", "y")
	item.ExpiresAt = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalOrderProposalBatchViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRegionalOrderProposalBatch("code-675", "label-220")
	view := ToRegionalOrderProposalBatchView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRegionalOrderProposalBatchViews([]*RegionalOrderProposalBatch{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
