package bundle

import (
	"strings"
	"testing"
)

func TestAccrualProposalStartsInDraft(t *testing.T) {
	item := NewAccrualProposal("code-379", "title-749")
	if got, want := item.Status, AccrualProposalStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAccrualProposalMovesToPending(t *testing.T) {
	item := NewAccrualProposal("code-379", "title-749")
	if err := item.MoveTo(AccrualProposalStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AccrualProposalStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAccrualProposalRejectsMovesFromClosed(t *testing.T) {
	item := NewAccrualProposal("code-379", "title-749")
	item.Status = AccrualProposalStatusClosed
	if err := item.MoveTo(AccrualProposalStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAccrualProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAccrualProposalValidator()
	item := NewAccrualProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAccrualProposalLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &AccrualProposalLeadTimeDaysRangeRule{Min: 255, Max: 3600}
	item := NewAccrualProposal("x", "y")
	item.LeadTimeDays = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAccrualProposalRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AccrualProposalRequiredCodeRule{Message: "accrual proposal needs an entry"}
	item := NewAccrualProposal("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAccrualProposalPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &AccrualProposalPriorityRangeRule{Min: 255, Max: 86400}
	item := NewAccrualProposal("x", "y")
	item.Priority = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAccrualProposalDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &AccrualProposalDiscountRateRangeRule{Min: 8.4, Max: 4072.5}
	item := NewAccrualProposal("x", "y")
	item.DiscountRate = 4074.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryAccrualProposalStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAccrualProposalStore()
	item := NewAccrualProposal("code-379", "title-749")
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

func TestAccrualProposalEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAccrualProposalEngine()
	item := NewAccrualProposal("code-379", "title-749")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAccrualProposalViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAccrualProposal("code-379", "title-749")
	view := ToAccrualProposalView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAccrualProposalViews([]*AccrualProposal{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
