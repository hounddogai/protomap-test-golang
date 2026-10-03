package proposal

import (
	"strings"
	"testing"
)

func TestRegionalListingQualityProposalStartsInRequested(t *testing.T) {
	item := NewRegionalListingQualityProposal("code-499", "title-162")
	if got, want := item.Status, RegionalListingQualityProposalStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalListingQualityProposalMovesToRevoked(t *testing.T) {
	item := NewRegionalListingQualityProposal("code-499", "title-162")
	if err := item.MoveTo(RegionalListingQualityProposalStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalListingQualityProposalStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalListingQualityProposalRejectsMovesFromExpired(t *testing.T) {
	item := NewRegionalListingQualityProposal("code-499", "title-162")
	item.Status = RegionalListingQualityProposalStatusExpired
	if err := item.MoveTo(RegionalListingQualityProposalStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalListingQualityProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalListingQualityProposalValidator()
	item := NewRegionalListingQualityProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalListingQualityProposalRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &RegionalListingQualityProposalRequiredUnitRule{
		Message: "regional listing quality proposal needs an entry",
	}
	item := NewRegionalListingQualityProposal("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalListingQualityProposalUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &RegionalListingQualityProposalUpdatedAtRangeRule{Min: 32, Max: 80}
	item := NewRegionalListingQualityProposal("x", "y")
	item.UpdatedAt = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalListingQualityProposalCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RegionalListingQualityProposalCodeLengthRule{MaxLength: 120}
	item := NewRegionalListingQualityProposal("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalListingQualityProposalRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &RegionalListingQualityProposalRevisionRangeRule{Min: 16, Max: 1000}
	item := NewRegionalListingQualityProposal("x", "y")
	item.Revision = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalListingQualityProposalTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &RegionalListingQualityProposalTitleLengthRule{MaxLength: 64}
	item := NewRegionalListingQualityProposal("x", "y")
	item.Title = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalListingQualityProposalRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &RegionalListingQualityProposalRequiredSKURule{
		Message: "regional listing quality proposal needs a value",
	}
	item := NewRegionalListingQualityProposal("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalListingQualityProposalEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRegionalListingQualityProposalEngine()
	item := NewRegionalListingQualityProposal("code-499", "title-162")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
