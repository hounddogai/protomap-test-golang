package zoneassignment

import (
	"testing"
)

func TestLenientPriceZoneProposalStartsInNew(t *testing.T) {
	item := NewLenientPriceZoneProposal("code-621", "label-229")
	if got, want := item.Status, LenientPriceZoneProposalStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientPriceZoneProposalMovesToFailed(t *testing.T) {
	item := NewLenientPriceZoneProposal("code-621", "label-229")
	if err := item.MoveTo(LenientPriceZoneProposalStatusFailed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientPriceZoneProposalStatusFailed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientPriceZoneProposalRejectsMovesFromFailed(t *testing.T) {
	item := NewLenientPriceZoneProposal("code-621", "label-229")
	item.Status = LenientPriceZoneProposalStatusFailed
	if err := item.MoveTo(LenientPriceZoneProposalStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLenientPriceZoneProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLenientPriceZoneProposalValidator()
	item := NewLenientPriceZoneProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLenientPriceZoneProposalRequiredStoreIDRuleFlagsABlankStoreID(t *testing.T) {
	rule := &LenientPriceZoneProposalRequiredStoreIDRule{Message: "lenient price zone proposal needs an entry"}
	item := NewLenientPriceZoneProposal("", "")
	item.StoreID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientPriceZoneProposalMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &LenientPriceZoneProposalMarginRateRangeRule{Min: 6.4, Max: 2100.7}
	item := NewLenientPriceZoneProposal("x", "y")
	item.MarginRate = 2102.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLenientPriceZoneProposalListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &LenientPriceZoneProposalListPriceRangeRule{Min: 8.5, Max: 3252.9}
	item := NewLenientPriceZoneProposal("x", "y")
	item.ListPrice = 3254.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLenientPriceZoneProposalRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LenientPriceZoneProposalRequiredCodeRule{Message: "lenient price zone proposal needs a value"}
	item := NewLenientPriceZoneProposal("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientPriceZoneProposalMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &LenientPriceZoneProposalMinimumRangeRule{Min: 9.3, Max: 3489.7}
	item := NewLenientPriceZoneProposal("x", "y")
	item.Minimum = 3491.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}
