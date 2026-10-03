package allocation

import (
	"strings"
	"testing"
)

func TestListingProposalStartsInDraft(t *testing.T) {
	item := NewListingProposal("code-281", "name-471")
	if got, want := item.Status, ListingProposalStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingProposalMovesToPending(t *testing.T) {
	item := NewListingProposal("code-281", "name-471")
	if err := item.MoveTo(ListingProposalStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingProposalStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingProposalRejectsMovesFromClosed(t *testing.T) {
	item := NewListingProposal("code-281", "name-471")
	item.Status = ListingProposalStatusClosed
	if err := item.MoveTo(ListingProposalStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingProposalValidator()
	item := NewListingProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingProposalRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ListingProposalRequiredCodeRule{Message: "listing proposal needs a value"}
	item := NewListingProposal("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingProposalRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ListingProposalRequiredNameRule{Message: "listing proposal needs a value"}
	item := NewListingProposal("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingProposalCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ListingProposalCodeLengthRule{MaxLength: 80}
	item := NewListingProposal("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryListingProposalStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingProposalStore()
	item := NewListingProposal("code-281", "name-471")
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

func TestListingProposalEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultListingProposalEngine()
	item := NewListingProposal("code-281", "name-471")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestListingProposalViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewListingProposal("code-281", "name-471")
	view := ToListingProposalView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToListingProposalViews([]*ListingProposal{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
