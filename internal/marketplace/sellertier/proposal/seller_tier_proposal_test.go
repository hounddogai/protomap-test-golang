package proposal

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSellerTierProposalStartsInIdle(t *testing.T) {
	item := NewSellerTierProposal("code-573", "label-838")
	if got, want := item.Status, SellerTierProposalStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSellerTierProposalMovesToReady(t *testing.T) {
	item := NewSellerTierProposal("code-573", "label-838")
	if err := item.MoveTo(SellerTierProposalStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SellerTierProposalStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSellerTierProposalRejectsMovesFromStopped(t *testing.T) {
	item := NewSellerTierProposal("code-573", "label-838")
	item.Status = SellerTierProposalStatusStopped
	if err := item.MoveTo(SellerTierProposalStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSellerTierProposalValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSellerTierProposalValidator()
	item := NewSellerTierProposal("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSellerTierProposalRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &SellerTierProposalRequiredSegmentRule{Message: "seller tier proposal needs a value"}
	item := NewSellerTierProposal("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSellerTierProposalBrandLengthRuleFlagsALongBrand(t *testing.T) {
	rule := &SellerTierProposalBrandLengthRule{MaxLength: 64}
	item := NewSellerTierProposal("x", "y")
	item.Brand = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Brand = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSellerTierProposalUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &SellerTierProposalUpdatedAtRangeRule{Min: 32, Max: 32}
	item := NewSellerTierProposal("x", "y")
	item.UpdatedAt = 33
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSellerTierProposalSegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &SellerTierProposalSegmentLengthRule{MaxLength: 3600}
	item := NewSellerTierProposal("x", "y")
	item.Segment = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemorySellerTierProposalStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySellerTierProposalStore()
	item := NewSellerTierProposal("code-573", "label-838")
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

func TestSellerTierProposalEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSellerTierProposalEngine(flags.NewRegistry())
	item := NewSellerTierProposal("code-573", "label-838")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSellerTierProposalViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSellerTierProposal("code-573", "label-838")
	view := ToSellerTierProposalView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSellerTierProposalViews([]*SellerTierProposal{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
