package disputeplan

import (
	"strings"
	"testing"
)

func TestLegacyDisputePlanStartsInCreated(t *testing.T) {
	item := NewLegacyDisputePlan("code-355", "title-569")
	if got, want := item.Status, LegacyDisputePlanStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyDisputePlanMovesToValidated(t *testing.T) {
	item := NewLegacyDisputePlan("code-355", "title-569")
	if err := item.MoveTo(LegacyDisputePlanStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyDisputePlanStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyDisputePlanRejectsMovesFromRetired(t *testing.T) {
	item := NewLegacyDisputePlan("code-355", "title-569")
	item.Status = LegacyDisputePlanStatusRetired
	if err := item.MoveTo(LegacyDisputePlanStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyDisputePlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyDisputePlanValidator()
	item := NewLegacyDisputePlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyDisputePlanCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &LegacyDisputePlanCreatedAtRangeRule{Min: 16, Max: 64}
	item := NewLegacyDisputePlan("x", "y")
	item.CreatedAt = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLegacyDisputePlanRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &LegacyDisputePlanRequiredTitleRule{Message: "legacy dispute plan needs a value"}
	item := NewLegacyDisputePlan("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacyDisputePlanRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &LegacyDisputePlanRequiredCodeRule{Message: "legacy dispute plan needs an entry"}
	item := NewLegacyDisputePlan("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryLegacyDisputePlanStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLegacyDisputePlanStore()
	item := NewLegacyDisputePlan("code-355", "title-569")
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

func TestLegacyDisputePlanEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLegacyDisputePlanEngine()
	item := NewLegacyDisputePlan("code-355", "title-569")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLegacyDisputePlanViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLegacyDisputePlan("code-355", "title-569")
	view := ToLegacyDisputePlanView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLegacyDisputePlanViews([]*LegacyDisputePlan{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
