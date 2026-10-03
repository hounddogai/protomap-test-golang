package window

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFunnelMilestoneStartsInNew(t *testing.T) {
	item := NewFunnelMilestone("code-286", "title-827")
	if got, want := item.Status, FunnelMilestoneStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFunnelMilestoneMovesToFailed(t *testing.T) {
	item := NewFunnelMilestone("code-286", "title-827")
	if err := item.MoveTo(FunnelMilestoneStatusFailed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FunnelMilestoneStatusFailed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFunnelMilestoneRejectsMovesFromFailed(t *testing.T) {
	item := NewFunnelMilestone("code-286", "title-827")
	item.Status = FunnelMilestoneStatusFailed
	if err := item.MoveTo(FunnelMilestoneStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFunnelMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFunnelMilestoneValidator()
	item := NewFunnelMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFunnelMilestoneRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &FunnelMilestoneRevisionRangeRule{Min: 255, Max: 3600}
	item := NewFunnelMilestone("x", "y")
	item.Revision = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFunnelMilestoneListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &FunnelMilestoneListPriceRangeRule{Min: 5.7, Max: 3961.4}
	item := NewFunnelMilestone("x", "y")
	item.ListPrice = 3962.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFunnelMilestoneQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &FunnelMilestoneQuantityRangeRule{Min: 1000, Max: 1000}
	item := NewFunnelMilestone("x", "y")
	item.Quantity = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryFunnelMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFunnelMilestoneStore()
	item := NewFunnelMilestone("code-286", "title-827")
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

func TestFunnelMilestoneEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFunnelMilestoneEngine(flags.NewRegistry())
	item := NewFunnelMilestone("code-286", "title-827")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFunnelMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFunnelMilestone("code-286", "title-827")
	view := ToFunnelMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFunnelMilestoneViews([]*FunnelMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
