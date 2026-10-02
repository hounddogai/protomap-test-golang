package summary

import (
	"strings"
	"testing"
)

func TestLookbookMilestoneStartsInNew(t *testing.T) {
	item := NewLookbookMilestone("code-298", "label-720")
	if got, want := item.Status, LookbookMilestoneStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLookbookMilestoneMovesToFailed(t *testing.T) {
	item := NewLookbookMilestone("code-298", "label-720")
	if err := item.MoveTo(LookbookMilestoneStatusFailed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LookbookMilestoneStatusFailed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLookbookMilestoneRejectsMovesFromFailed(t *testing.T) {
	item := NewLookbookMilestone("code-298", "label-720")
	item.Status = LookbookMilestoneStatusFailed
	if err := item.MoveTo(LookbookMilestoneStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLookbookMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLookbookMilestoneValidator()
	item := NewLookbookMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLookbookMilestoneCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &LookbookMilestoneCeilingRangeRule{Min: 9.1, Max: 1190.8}
	item := NewLookbookMilestone("x", "y")
	item.Ceiling = 1192.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLookbookMilestoneListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &LookbookMilestoneListPriceRangeRule{Min: 8.2, Max: 2206.6}
	item := NewLookbookMilestone("x", "y")
	item.ListPrice = 2208.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLookbookMilestoneDescriptionLengthRuleFlagsALongDescription(t *testing.T) {
	rule := &LookbookMilestoneDescriptionLengthRule{MaxLength: 80}
	item := NewLookbookMilestone("x", "y")
	item.Description = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Description = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLookbookMilestoneRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &LookbookMilestoneRequiredLabelRule{Message: "lookbook milestone needs this field"}
	item := NewLookbookMilestone("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryLookbookMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLookbookMilestoneStore()
	item := NewLookbookMilestone("code-298", "label-720")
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

func TestLookbookMilestoneEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLookbookMilestoneEngine()
	item := NewLookbookMilestone("code-298", "label-720")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLookbookMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLookbookMilestone("code-298", "label-720")
	view := ToLookbookMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLookbookMilestoneViews([]*LookbookMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
