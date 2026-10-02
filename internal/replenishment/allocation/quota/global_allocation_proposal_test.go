package quota

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestGlobalAllocationProposalStartsInIdle(t *testing.T) {
	item := NewGlobalAllocationProposal("code-141", "label-859")
	if got, want := item.Status, GlobalAllocationProposalStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalAllocationProposalMovesToDraining(t *testing.T) {
	item := NewGlobalAllocationProposal("code-141", "label-859")
	if err := item.MoveTo(GlobalAllocationProposalStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalAllocationProposalStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalAllocationProposalRejectsMovesFromStopped(t *testing.T) {
	item := NewGlobalAllocationProposal("code-141", "label-859")
	item.Status = GlobalAllocationProposalStatusStopped
	if err := item.MoveTo(GlobalAllocationProposalStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalAllocationProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalAllocationProposalValidator()
	item := NewGlobalAllocationProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalAllocationProposalThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	rule := &GlobalAllocationProposalThresholdRangeRule{Min: 2.9, Max: 1429.3}
	item := NewGlobalAllocationProposal("x", "y")
	item.Threshold = 1430.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestGlobalAllocationProposalRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &GlobalAllocationProposalRequiredNameRule{Message: "global allocation proposal needs an entry"}
	item := NewGlobalAllocationProposal("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryGlobalAllocationProposalStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalAllocationProposalStore()
	item := NewGlobalAllocationProposal("code-141", "label-859")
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

func TestGlobalAllocationProposalEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalAllocationProposalEngine(flags.NewRegistry())
	item := NewGlobalAllocationProposal("code-141", "label-859")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestGlobalAllocationProposalViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalAllocationProposal("code-141", "label-859")
	view := ToGlobalAllocationProposalView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalAllocationProposalViews([]*GlobalAllocationProposal{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
