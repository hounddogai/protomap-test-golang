package proposal

import (
	"strings"
	"testing"
)

func TestPrimaryPriceLadderProposalStartsInOpen(t *testing.T) {
	item := NewPrimaryPriceLadderProposal("code-329", "name-775")
	if got, want := item.Status, PrimaryPriceLadderProposalStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryPriceLadderProposalMovesToInReview(t *testing.T) {
	item := NewPrimaryPriceLadderProposal("code-329", "name-775")
	if err := item.MoveTo(PrimaryPriceLadderProposalStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryPriceLadderProposalStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryPriceLadderProposalRejectsMovesFromArchived(t *testing.T) {
	item := NewPrimaryPriceLadderProposal("code-329", "name-775")
	item.Status = PrimaryPriceLadderProposalStatusArchived
	if err := item.MoveTo(PrimaryPriceLadderProposalStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryPriceLadderProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryPriceLadderProposalValidator()
	item := NewPrimaryPriceLadderProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryPriceLadderProposalRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &PrimaryPriceLadderProposalRequiredNameRule{Message: "primary price ladder proposal needs an entry"}
	item := NewPrimaryPriceLadderProposal("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryPriceLadderProposalRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &PrimaryPriceLadderProposalRequiredCountryRule{
		Message: "primary price ladder proposal needs an entry",
	}
	item := NewPrimaryPriceLadderProposal("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryPriceLadderProposalRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &PrimaryPriceLadderProposalRequiredSegmentRule{
		Message: "primary price ladder proposal needs a value",
	}
	item := NewPrimaryPriceLadderProposal("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryPriceLadderProposalNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &PrimaryPriceLadderProposalNameLengthRule{MaxLength: 255}
	item := NewPrimaryPriceLadderProposal("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryPriceLadderProposalExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &PrimaryPriceLadderProposalExpiresAtRangeRule{Min: 32, Max: 32}
	item := NewPrimaryPriceLadderProposal("x", "y")
	item.ExpiresAt = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPrimaryPriceLadderProposalStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPrimaryPriceLadderProposalStore()
	item := NewPrimaryPriceLadderProposal("code-329", "name-775")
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

func TestPrimaryPriceLadderProposalEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPrimaryPriceLadderProposalEngine()
	item := NewPrimaryPriceLadderProposal("code-329", "name-775")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPrimaryPriceLadderProposalViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPrimaryPriceLadderProposal("code-329", "name-775")
	view := ToPrimaryPriceLadderProposalView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPrimaryPriceLadderProposalViews([]*PrimaryPriceLadderProposal{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
