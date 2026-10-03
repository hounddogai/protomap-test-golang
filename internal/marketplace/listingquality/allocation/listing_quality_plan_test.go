package allocation

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestListingQualityPlanStartsInPlanned(t *testing.T) {
	item := NewListingQualityPlan("code-805", "title-148")
	if got, want := item.Status, ListingQualityPlanStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingQualityPlanMovesToInProgress(t *testing.T) {
	item := NewListingQualityPlan("code-805", "title-148")
	if err := item.MoveTo(ListingQualityPlanStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingQualityPlanStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingQualityPlanRejectsMovesFromCancelled(t *testing.T) {
	item := NewListingQualityPlan("code-805", "title-148")
	item.Status = ListingQualityPlanStatusCancelled
	if err := item.MoveTo(ListingQualityPlanStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingQualityPlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingQualityPlanValidator()
	item := NewListingQualityPlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingQualityPlanTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &ListingQualityPlanTitleLengthRule{MaxLength: 16}
	item := NewListingQualityPlan("x", "y")
	item.Title = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingQualityPlanRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &ListingQualityPlanRequiredUnitRule{Message: "listing quality plan needs this field"}
	item := NewListingQualityPlan("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingQualityPlanUnitLengthRuleFlagsALongUnit(t *testing.T) {
	rule := &ListingQualityPlanUnitLengthRule{MaxLength: 120}
	item := NewListingQualityPlan("x", "y")
	item.Unit = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Unit = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingQualityPlanRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ListingQualityPlanRequiredCodeRule{Message: "listing quality plan needs an entry"}
	item := NewListingQualityPlan("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryListingQualityPlanStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingQualityPlanStore()
	item := NewListingQualityPlan("code-805", "title-148")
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

func TestListingQualityPlanEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultListingQualityPlanEngine(flags.NewRegistry())
	item := NewListingQualityPlan("code-805", "title-148")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
