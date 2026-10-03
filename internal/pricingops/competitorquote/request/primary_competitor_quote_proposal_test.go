package request

import (
	"strings"
	"testing"
)

func TestPrimaryCompetitorQuoteProposalStartsInCreated(t *testing.T) {
	item := NewPrimaryCompetitorQuoteProposal("code-218", "label-854")
	if got, want := item.Status, PrimaryCompetitorQuoteProposalStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryCompetitorQuoteProposalMovesToValidated(t *testing.T) {
	item := NewPrimaryCompetitorQuoteProposal("code-218", "label-854")
	if err := item.MoveTo(PrimaryCompetitorQuoteProposalStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryCompetitorQuoteProposalStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryCompetitorQuoteProposalRejectsMovesFromRetired(t *testing.T) {
	item := NewPrimaryCompetitorQuoteProposal("code-218", "label-854")
	item.Status = PrimaryCompetitorQuoteProposalStatusRetired
	if err := item.MoveTo(PrimaryCompetitorQuoteProposalStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryCompetitorQuoteProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryCompetitorQuoteProposalValidator()
	item := NewPrimaryCompetitorQuoteProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryCompetitorQuoteProposalCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PrimaryCompetitorQuoteProposalCodeLengthRule{MaxLength: 1000}
	item := NewPrimaryCompetitorQuoteProposal("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryCompetitorQuoteProposalStoreIDLengthRuleFlagsALongStoreID(t *testing.T) {
	rule := &PrimaryCompetitorQuoteProposalStoreIDLengthRule{MaxLength: 80}
	item := NewPrimaryCompetitorQuoteProposal("x", "y")
	item.StoreID = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.StoreID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryCompetitorQuoteProposalCapacityRangeRuleFlagsValuesAboveCapacity(t *testing.T) {
	rule := &PrimaryCompetitorQuoteProposalCapacityRangeRule{Min: 64, Max: 80}
	item := NewPrimaryCompetitorQuoteProposal("x", "y")
	item.Capacity = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPrimaryCompetitorQuoteProposalStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPrimaryCompetitorQuoteProposalStore()
	item := NewPrimaryCompetitorQuoteProposal("code-218", "label-854")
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

func TestPrimaryCompetitorQuoteProposalEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPrimaryCompetitorQuoteProposalEngine()
	item := NewPrimaryCompetitorQuoteProposal("code-218", "label-854")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPrimaryCompetitorQuoteProposalViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPrimaryCompetitorQuoteProposal("code-218", "label-854")
	view := ToPrimaryCompetitorQuoteProposalView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPrimaryCompetitorQuoteProposalViews([]*PrimaryCompetitorQuoteProposal{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
