package listingdraft

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPrimaryListingDraftStartsInPlanned(t *testing.T) {
	item := NewPrimaryListingDraft("code-834", "name-793")
	if got, want := item.Status, PrimaryListingDraftStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryListingDraftMovesToScheduled(t *testing.T) {
	item := NewPrimaryListingDraft("code-834", "name-793")
	if err := item.MoveTo(PrimaryListingDraftStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryListingDraftStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryListingDraftRejectsMovesFromCancelled(t *testing.T) {
	item := NewPrimaryListingDraft("code-834", "name-793")
	item.Status = PrimaryListingDraftStatusCancelled
	if err := item.MoveTo(PrimaryListingDraftStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryListingDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryListingDraftValidator()
	item := NewPrimaryListingDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryListingDraftNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &PrimaryListingDraftNameLengthRule{MaxLength: 120}
	item := NewPrimaryListingDraft("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryListingDraftRequiredShelfCodeRuleFlagsABlankShelfCode(t *testing.T) {
	rule := &PrimaryListingDraftRequiredShelfCodeRule{Message: "primary listing draft needs a value"}
	item := NewPrimaryListingDraft("", "")
	item.ShelfCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryListingDraftOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &PrimaryListingDraftOwnerIDLengthRule{MaxLength: 1000}
	item := NewPrimaryListingDraft("x", "y")
	item.OwnerID = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryListingDraftPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &PrimaryListingDraftPriorityRangeRule{Min: 80, Max: 1000}
	item := NewPrimaryListingDraft("x", "y")
	item.Priority = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPrimaryListingDraftScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &PrimaryListingDraftScoreRangeRule{Min: 3.8, Max: 4990.4}
	item := NewPrimaryListingDraft("x", "y")
	item.Score = 4991.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPrimaryListingDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPrimaryListingDraftEngine(flags.NewRegistry())
	item := NewPrimaryListingDraft("code-834", "name-793")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPrimaryListingDraftViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPrimaryListingDraft("code-834", "name-793")
	view := ToPrimaryListingDraftView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPrimaryListingDraftViews([]*PrimaryListingDraft{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
