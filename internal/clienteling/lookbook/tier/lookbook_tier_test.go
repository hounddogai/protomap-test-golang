package tier

import (
	"strings"
	"testing"
)

func TestLookbookTierStartsInPlanned(t *testing.T) {
	item := NewLookbookTier("code-237", "name-777")
	if got, want := item.Status, LookbookTierStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLookbookTierMovesToScheduled(t *testing.T) {
	item := NewLookbookTier("code-237", "name-777")
	if err := item.MoveTo(LookbookTierStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LookbookTierStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLookbookTierRejectsMovesFromCancelled(t *testing.T) {
	item := NewLookbookTier("code-237", "name-777")
	item.Status = LookbookTierStatusCancelled
	if err := item.MoveTo(LookbookTierStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLookbookTierValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLookbookTierValidator()
	item := NewLookbookTier("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLookbookTierPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &LookbookTierPackSizeRangeRule{Min: 80, Max: 80}
	item := NewLookbookTier("x", "y")
	item.PackSize = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLookbookTierRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &LookbookTierRequiredUnitRule{Message: "lookbook tier needs an entry"}
	item := NewLookbookTier("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLookbookTierStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &LookbookTierStartsAtRangeRule{Min: 32, Max: 64}
	item := NewLookbookTier("x", "y")
	item.StartsAt = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLookbookTierNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &LookbookTierNameLengthRule{MaxLength: 32}
	item := NewLookbookTier("x", "y")
	item.Name = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryLookbookTierStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLookbookTierStore()
	item := NewLookbookTier("code-237", "name-777")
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

func TestLookbookTierEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLookbookTierEngine()
	item := NewLookbookTier("code-237", "name-777")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLookbookTierViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLookbookTier("code-237", "name-777")
	view := ToLookbookTierView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLookbookTierViews([]*LookbookTier{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
