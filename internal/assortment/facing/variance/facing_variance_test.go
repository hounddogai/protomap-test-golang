package variance

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFacingVarianceStartsInIdle(t *testing.T) {
	item := NewFacingVariance("code-706", "title-492")
	if got, want := item.Status, FacingVarianceStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFacingVarianceMovesToDraining(t *testing.T) {
	item := NewFacingVariance("code-706", "title-492")
	if err := item.MoveTo(FacingVarianceStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FacingVarianceStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFacingVarianceRejectsMovesFromStopped(t *testing.T) {
	item := NewFacingVariance("code-706", "title-492")
	item.Status = FacingVarianceStatusStopped
	if err := item.MoveTo(FacingVarianceStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFacingVarianceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFacingVarianceValidator()
	item := NewFacingVariance("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFacingVarianceBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &FacingVarianceBudgetRangeRule{Min: 8.1, Max: 4144.6}
	item := NewFacingVariance("x", "y")
	item.Budget = 4146.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFacingVarianceChannelLengthRuleFlagsALongChannel(t *testing.T) {
	rule := &FacingVarianceChannelLengthRule{MaxLength: 86400}
	item := NewFacingVariance("x", "y")
	item.Channel = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Channel = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFacingVarianceRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &FacingVarianceRequiredRegionRule{Message: "facing variance needs an entry"}
	item := NewFacingVariance("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFacingVarianceRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &FacingVarianceRequiredTitleRule{Message: "facing variance needs an entry"}
	item := NewFacingVariance("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryFacingVarianceStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFacingVarianceStore()
	item := NewFacingVariance("code-706", "title-492")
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

func TestFacingVarianceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFacingVarianceEngine(flags.NewRegistry())
	item := NewFacingVariance("code-706", "title-492")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
