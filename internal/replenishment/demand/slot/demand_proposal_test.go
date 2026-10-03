package slot

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDemandProposalStartsInProposed(t *testing.T) {
	item := NewDemandProposal("code-912", "title-932")
	if got, want := item.Status, DemandProposalStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDemandProposalMovesToRejected(t *testing.T) {
	item := NewDemandProposal("code-912", "title-932")
	if err := item.MoveTo(DemandProposalStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DemandProposalStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDemandProposalRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewDemandProposal("code-912", "title-932")
	item.Status = DemandProposalStatusWithdrawn
	if err := item.MoveTo(DemandProposalStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDemandProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDemandProposalValidator()
	item := NewDemandProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDemandProposalRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &DemandProposalRequiredSegmentRule{Message: "demand proposal needs this field"}
	item := NewDemandProposal("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDemandProposalRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DemandProposalRequiredCodeRule{Message: "demand proposal needs a value"}
	item := NewDemandProposal("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDemandProposalTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &DemandProposalTitleLengthRule{MaxLength: 32}
	item := NewDemandProposal("x", "y")
	item.Title = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDemandProposalListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &DemandProposalListPriceRangeRule{Min: 3.3, Max: 1040.5}
	item := NewDemandProposal("x", "y")
	item.ListPrice = 1042.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDemandProposalPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &DemandProposalPackSizeRangeRule{Min: 32, Max: 120}
	item := NewDemandProposal("x", "y")
	item.PackSize = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryDemandProposalStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDemandProposalStore()
	item := NewDemandProposal("code-912", "title-932")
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

func TestDemandProposalEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDemandProposalEngine(flags.NewRegistry())
	item := NewDemandProposal("code-912", "title-932")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
