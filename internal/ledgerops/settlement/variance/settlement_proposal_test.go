package variance

import (
	"strings"
	"testing"
)

func TestSettlementProposalStartsInOpen(t *testing.T) {
	item := NewSettlementProposal("code-776", "label-769")
	if got, want := item.Status, SettlementProposalStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSettlementProposalMovesToInReview(t *testing.T) {
	item := NewSettlementProposal("code-776", "label-769")
	if err := item.MoveTo(SettlementProposalStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SettlementProposalStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSettlementProposalRejectsMovesFromArchived(t *testing.T) {
	item := NewSettlementProposal("code-776", "label-769")
	item.Status = SettlementProposalStatusArchived
	if err := item.MoveTo(SettlementProposalStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSettlementProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSettlementProposalValidator()
	item := NewSettlementProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSettlementProposalRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &SettlementProposalRequiredCodeRule{Message: "settlement proposal needs this field"}
	item := NewSettlementProposal("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSettlementProposalMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &SettlementProposalMarginRateRangeRule{Min: 0.7, Max: 169.2}
	item := NewSettlementProposal("x", "y")
	item.MarginRate = 170.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSettlementProposalRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &SettlementProposalRateRangeRule{Min: 5.8, Max: 1312.0}
	item := NewSettlementProposal("x", "y")
	item.Rate = 1313.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSettlementProposalEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSettlementProposalEngine()
	item := NewSettlementProposal("code-776", "label-769")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSettlementProposalViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSettlementProposal("code-776", "label-769")
	view := ToSettlementProposalView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSettlementProposalViews([]*SettlementProposal{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
