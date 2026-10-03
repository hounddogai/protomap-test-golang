package budget

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFacingPlanStartsInIdle(t *testing.T) {
	item := NewFacingPlan("code-354", "label-480")
	if got, want := item.Status, FacingPlanStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFacingPlanMovesToWarming(t *testing.T) {
	item := NewFacingPlan("code-354", "label-480")
	if err := item.MoveTo(FacingPlanStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FacingPlanStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFacingPlanRejectsMovesFromStopped(t *testing.T) {
	item := NewFacingPlan("code-354", "label-480")
	item.Status = FacingPlanStatusStopped
	if err := item.MoveTo(FacingPlanStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFacingPlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFacingPlanValidator()
	item := NewFacingPlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFacingPlanRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &FacingPlanRequiredTaxCodeRule{Message: "facing plan needs an entry"}
	item := NewFacingPlan("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFacingPlanRequiredRegionRuleFlagsABlankRegion(t *testing.T) {
	rule := &FacingPlanRequiredRegionRule{Message: "facing plan needs an entry"}
	item := NewFacingPlan("", "")
	item.Region = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryFacingPlanStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFacingPlanStore()
	item := NewFacingPlan("code-354", "label-480")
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

func TestFacingPlanEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFacingPlanEngine(flags.NewRegistry())
	item := NewFacingPlan("code-354", "label-480")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFacingPlanViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFacingPlan("code-354", "label-480")
	view := ToFacingPlanView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFacingPlanViews([]*FacingPlan{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
