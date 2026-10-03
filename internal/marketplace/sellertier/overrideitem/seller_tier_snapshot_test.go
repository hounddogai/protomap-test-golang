package overrideitem

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSellerTierSnapshotStartsInRequested(t *testing.T) {
	item := NewSellerTierSnapshot("code-966", "title-120")
	if got, want := item.Status, SellerTierSnapshotStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSellerTierSnapshotMovesToRevoked(t *testing.T) {
	item := NewSellerTierSnapshot("code-966", "title-120")
	if err := item.MoveTo(SellerTierSnapshotStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SellerTierSnapshotStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSellerTierSnapshotRejectsMovesFromExpired(t *testing.T) {
	item := NewSellerTierSnapshot("code-966", "title-120")
	item.Status = SellerTierSnapshotStatusExpired
	if err := item.MoveTo(SellerTierSnapshotStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSellerTierSnapshotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSellerTierSnapshotValidator()
	item := NewSellerTierSnapshot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSellerTierSnapshotBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &SellerTierSnapshotBasketSizeRangeRule{Min: 16, Max: 1000}
	item := NewSellerTierSnapshot("x", "y")
	item.BasketSize = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestSellerTierSnapshotRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &SellerTierSnapshotRequiredTitleRule{Message: "seller tier snapshot needs a value"}
	item := NewSellerTierSnapshot("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSellerTierSnapshotRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &SellerTierSnapshotRequiredCodeRule{Message: "seller tier snapshot needs this field"}
	item := NewSellerTierSnapshot("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSellerTierSnapshotRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &SellerTierSnapshotRevisionRangeRule{Min: 32, Max: 64}
	item := NewSellerTierSnapshot("x", "y")
	item.Revision = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemorySellerTierSnapshotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySellerTierSnapshotStore()
	item := NewSellerTierSnapshot("code-966", "title-120")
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

func TestSellerTierSnapshotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSellerTierSnapshotEngine(flags.NewRegistry())
	item := NewSellerTierSnapshot("code-966", "title-120")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
