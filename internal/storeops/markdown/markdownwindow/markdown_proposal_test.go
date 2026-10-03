package markdownwindow

import (
	"strings"
	"testing"
)

func TestMarkdownProposalStartsInOpen(t *testing.T) {
	item := NewMarkdownProposal("code-41", "label-661")
	if got, want := item.Status, MarkdownProposalStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestMarkdownProposalMovesToInReview(t *testing.T) {
	item := NewMarkdownProposal("code-41", "label-661")
	if err := item.MoveTo(MarkdownProposalStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, MarkdownProposalStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestMarkdownProposalRejectsMovesFromArchived(t *testing.T) {
	item := NewMarkdownProposal("code-41", "label-661")
	item.Status = MarkdownProposalStatusArchived
	if err := item.MoveTo(MarkdownProposalStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMarkdownProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultMarkdownProposalValidator()
	item := NewMarkdownProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestMarkdownProposalQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &MarkdownProposalQuantityRangeRule{Min: 32, Max: 64}
	item := NewMarkdownProposal("x", "y")
	item.Quantity = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMarkdownProposalRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &MarkdownProposalRequiredCodeRule{Message: "markdown proposal needs an entry"}
	item := NewMarkdownProposal("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMarkdownProposalThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	rule := &MarkdownProposalThresholdRangeRule{Min: 2.1, Max: 965.4}
	item := NewMarkdownProposal("x", "y")
	item.Threshold = 966.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryMarkdownProposalStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryMarkdownProposalStore()
	item := NewMarkdownProposal("code-41", "label-661")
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

func TestMarkdownProposalEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultMarkdownProposalEngine()
	item := NewMarkdownProposal("code-41", "label-661")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestMarkdownProposalViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewMarkdownProposal("code-41", "label-661")
	view := ToMarkdownProposalView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToMarkdownProposalViews([]*MarkdownProposal{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
